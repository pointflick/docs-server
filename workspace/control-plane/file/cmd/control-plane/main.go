// pilOt control-plane server (workshop implementation).
//
// Listens for the HTTP enrollment/operator API, the rx/edge WS streams
// and the embedded admin UI on one address, over TLS by default
// (auto-generated local CA/server/admin client certificates, docs/14);
// --tls=false serves plaintext for trusted LAN/localhost only.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	controlplane "github.com/pointflick/control-plane/internal"
	"github.com/pointflick/control-plane/internal/db"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/tlsconf"
	"github.com/pointflick/control-plane/internal/utils"
)

func main() { os.Exit(run()) }

func getenvOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

// loadTLSBundle resolves provided cert/key or ensures the local PKI bundle.
func loadTLSBundle(certFile, keyFile, caFile, dir, hostsCSV, dbPath string) (*tlsconf.Bundle, error) {
	if certFile != "" || keyFile != "" {
		if certFile == "" || keyFile == "" {
			return nil, fmt.Errorf("--tls-cert and --tls-key must be supplied together")
		}
		fp, notAfter, sans, err := tlsconf.CertInfoFromFile(certFile)
		if err != nil {
			return nil, err
		}
		return &tlsconf.Bundle{
			CAFile:         caFile,
			ServerCertFile: certFile,
			ServerKeyFile:  keyFile,
			Fingerprint:    fp,
			NotAfter:       notAfter,
			SANs:           sans,
			MTLS:           caFile != "",
		}, nil
	}
	if dir == "" {
		if dbPath != "" {
			dir = filepath.Join(filepath.Dir(filepath.Clean(dbPath)), "tls")
		} else {
			dir = filepath.Join(".", "tls")
		}
	}
	hosts := []string{}
	for _, h := range strings.Split(hostsCSV, ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	bundle, err := tlsconf.Ensure(dir, hosts, true)
	if err != nil {
		return nil, err
	}
	if caFile != "" {
		bundle.CAFile = caFile
	}
	return bundle, nil
}

// run returns the process exit code; defers (signal stop) always run.
func run() int {
	host := flag.String("host", "127.0.0.1", "bind host")
	port := flag.Int("port", 8765, "bind port")
	adminToken := flag.String("admin-token", os.Getenv("CP_ADMIN_TOKEN"), "admin token (generated if empty)")
	issSeedHex := flag.String("iss-seed", os.Getenv("CP_ISS_SEED"), "hex64 issuer seed (overrides --iss-seed-file; generated if both empty)")
	issSeedFile := flag.String("iss-seed-file", os.Getenv("CP_ISS_SEED_FILE"), "issuer seed file (default: <db-dir>/issuer.seed, else ./issuer.seed; generated 0600 if missing)")
	logLevel := flag.String("log-level", os.Getenv("CP_LOG_LEVEL"), "slog level: debug|info|warn|error (default info)")
	logPath := flag.String("log-path", os.Getenv("CP_LOG_PATH"), "log file path (default: stderr; parents created, append)")
	dbPath := flag.String("db-path", os.Getenv("CP_DB_PATH"), "BoltDB file path, e.g. /data/controlplane.db on the PVC (empty = in-memory only)")
	tlsEnabled := flag.Bool("tls", envBool("CP_TLS", true), "serve HTTPS/WSS with TLS (auto-generated local PKI when no cert supplied)")
	tlsDir := flag.String("tls-dir", os.Getenv("CP_TLS_DIR"), "TLS bundle dir (default: <db-dir>/tls, else ./tls)")
	tlsHosts := flag.String("tls-hosts", getenvOr("CP_TLS_HOSTS", "localhost,127.0.0.1"), "comma-separated SAN hosts for generated server cert")
	tlsCert := flag.String("tls-cert", os.Getenv("CP_TLS_CERT"), "server certificate PEM (overrides auto-generation)")
	tlsKey := flag.String("tls-key", os.Getenv("CP_TLS_KEY"), "server certificate key PEM")
	tlsCA := flag.String("tls-ca", os.Getenv("CP_TLS_CA"), "CA PEM verifying presented client certificates (mTLS)")
	flag.Parse()

	// Steps:
	//  1. Configure structured logging from --log-level / --log-path
	//     (stderr by default; a file when --log-path is set).
	//  2. Build core + transport; share the logger into the core.
	//  3. Listen, log startup identity, serve until signal shutdown.
	var lvl slog.Level
	switch strings.ToLower(*logLevel) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	logOut := io.Writer(os.Stderr)
	if *logPath != "" {
		if dir := filepath.Dir(*logPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o750); err != nil { // #nosec G703 -- path is the operator's own --log-path CLI flag
				slog.Error("create log dir failed", "path", *logPath, "err", err)
				return 1
			}
		}
		f, err := os.OpenFile(filepath.Clean(*logPath), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) // #nosec G703 -- operator-supplied --log-path CLI flag
		if err != nil {
			slog.Error("open log file failed", "path", *logPath, "err", err)
			return 1
		}
		defer func() { _ = f.Close() }()
		logOut = f
	}
	logger := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: lvl}))
	slog.SetDefault(logger)
	if *logPath != "" {
		slog.Info("logging to file", "path", *logPath)
	}

	var seed []byte
	if *issSeedHex != "" {
		var err error
		seed, err = parseIssuerSeed(*issSeedHex)
		if err != nil {
			slog.Error("invalid --iss-seed", "err", err)
			return 2
		}
		slog.Info("issuer seed from explicit flag/env")
	} else {
		seedPath := *issSeedFile
		if seedPath == "" {
			seedPath = defaultIssuerSeedPath(*dbPath)
		}
		var created bool
		var err error
		seed, created, err = loadOrCreateIssuerSeed(seedPath)
		if err != nil {
			slog.Error("issuer seed file failed", "path", seedPath, "err", err)
			return 1
		}
		if created {
			slog.Info("issuer seed generated", "path", seedPath)
		} else {
			slog.Info("issuer seed loaded", "path", seedPath)
		}
	}
	logAdapter := func(driver string) model.AdapterFunc {
		return func(action int, arg []byte) {
			slog.Info("device action (simulated adapter)", "driver", driver,
				"action", action, "arg_hex", hex.EncodeToString(arg))
		}
	}
	core := controlplane.NewControlPlane(*adminToken, seed, map[string]model.AdapterFunc{
		"wiz":  logAdapter("wiz"),
		"lifx": logAdapter("lifx"),
		"http": logAdapter("http"),
	})
	core.Log = logger
	if *adminToken == "" {
		// NewControlPlane generated an ephemeral token; without printing it
		// the operator can never sign in (no recovery path by design).
		slog.Warn("generated ephemeral admin token (pin --admin-token / CP_ADMIN_TOKEN to keep it)",
			"admin_token", core.AdminToken)
	}
	if *dbPath != "" {
		store, err := db.Open(*dbPath)
		if err != nil {
			slog.Error("open store failed", "path", *dbPath, "err", err)
			return 1
		}
		defer func() { _ = store.Close() }()
		if err := core.AttachStore(store); err != nil {
			slog.Error("attach store failed", "path", *dbPath, "err", err)
			return 1
		}
		slog.Info("durable store attached", "path", *dbPath)
	} else {
		slog.Warn("no --db-path set: in-memory only (state lost on restart)")
	}
	srv := controlplane.NewServer(core)

	// Steps (TLS):
	//  1. Provided cert/key -> load them (+ optional client CA).
	//  2. Otherwise ensure a local bundle (CA + server + admin client certs)
	//     in --tls-dir, generated once and reused across restarts.
	//  3. Publish fingerprint/identity to GET /ui-info for the admin UI.
	var tlsListenerCfg *tls.Config
	var tlsBundle *tlsconf.Bundle
	if *tlsEnabled {
		bundle, err := loadTLSBundle(*tlsCert, *tlsKey, *tlsCA, *tlsDir, *tlsHosts, *dbPath)
		if err != nil {
			slog.Error("tls setup failed", "err", err)
			return 1
		}
		tlsBundle = bundle
		cfg, err := bundle.ServerTLSConfig()
		if err != nil {
			slog.Error("tls config failed", "err", err)
			return 1
		}
		tlsListenerCfg = cfg
		srv.SetTLSInfo(model.UIInfoResponse{
			TLS:            true,
			MTLS:           bundle.MTLS,
			TLSFingerprint: bundle.Fingerprint,
			CertNotAfter:   bundle.NotAfter.Unix(),
			SANs:           bundle.SANs,
		})
		slog.Info("tls ready", "cert", bundle.ServerCertFile, "ca", bundle.CAFile,
			"admin_client_cert", bundle.ClientCertFile,
			"fingerprint_sha256", bundle.Fingerprint)
	} else {
		slog.Warn("tls disabled: plaintext listener (trusted LAN/localhost only)")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	utils.Go(logger, "expiry ticker", func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				utils.Recover(logger, "expire bindings", core.ExpireBindings)
			}
		}
	})

	ln, err := net.Listen("tcp", net.JoinHostPort(*host, strconv.Itoa(*port)))
	if err != nil {
		slog.Error("listen failed", "err", err)
		return 1
	}
	scheme := "http"
	if tlsListenerCfg != nil {
		scheme = "https"
	}
	slog.Info("control-plane listening", "addr", ln.Addr().String(), "scheme", scheme)
	slog.Info("admin ui", "url", scheme+"://"+ln.Addr().String()+"/admin/")
	// Simulator streams dial this listener on loopback (admin UI lab).
	{
		dialHost := *host
		if dialHost == "" || dialHost == "0.0.0.0" || dialHost == "::" {
			dialHost = "127.0.0.1"
		}
		base := scheme + "://" + net.JoinHostPort(dialHost, strconv.Itoa(*port))
		var simTLS *tls.Config
		if tlsBundle != nil {
			simTLS, _ = tlsBundle.ClientTLSConfig(dialHost)
		}
		srv.ConfigureSimulator(base, simTLS)
	}
	// The admin token is printed once at startup for the local operator
	// (workshop mode); production deployments inject it via env/secret.
	slog.Info("admin token", "token", core.AdminToken)
	slog.Info("issuer public key", "iss_pub", hex.EncodeToString(core.IssPub))

	httpSrv := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	errCh := make(chan error, 1)
	utils.Go(logger, "http server", func() {
		if tlsListenerCfg != nil {
			tlsLn := tls.NewListener(ln, tlsListenerCfg)
			errCh <- httpSrv.Serve(tlsLn)
			return
		}
		errCh <- httpSrv.Serve(ln)
	})
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			slog.Error("serve failed", "err", err)
			return 1
		}
	}
	return 0
}

// defaultIssuerSeedPath keeps the generated seed beside the BoltDB file
// (same PVC) so restarts reuse the pinned issuer key; without a store
// path it falls back to ./issuer.seed. The seed never enters BoltDB
// (docs/13 NFR-SEC-02) so database snapshots do not carry it.
func defaultIssuerSeedPath(dbPath string) string {
	if dbPath == "" {
		return "issuer.seed"
	}
	return filepath.Join(filepath.Dir(filepath.Clean(dbPath)), "issuer.seed")
}

// parseIssuerSeed decodes a hex64 Ed25519 issuer seed.
func parseIssuerSeed(raw string) ([]byte, error) {
	seed, err := hex.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("want hex64: %w", err)
	}
	if len(seed) != 32 {
		return nil, fmt.Errorf("want hex64 (got %d bytes)", len(seed))
	}
	return seed, nil
}

// loadOrCreateIssuerSeed reads a hex64 issuer seed file, generating and
// atomically persisting one with mode 0600 on first start. Steps:
//  1. Existing file: read + validate (never silently regenerate: a
//     changed iss_pub would invalidate every ring's pin).
//  2. Missing file: generate 32 random bytes, write hex64 to a temp
//     file in the same directory, sync, then rename into place.
func loadOrCreateIssuerSeed(path string) (seed []byte, created bool, err error) {
	path = filepath.Clean(path)
	if _, statErr := os.Stat(path); statErr == nil {
		data, readErr := os.ReadFile(path) // #nosec G304 -- operator-supplied --iss-seed-file path
		if readErr != nil {
			return nil, false, fmt.Errorf("read issuer seed file: %w", readErr)
		}
		seed, readErr = parseIssuerSeed(string(data))
		if readErr != nil {
			return nil, false, fmt.Errorf("invalid issuer seed file: %w", readErr)
		}
		return seed, false, nil
	} else if !os.IsNotExist(statErr) {
		return nil, false, fmt.Errorf("stat issuer seed file: %w", statErr)
	}

	seed = make([]byte, 32)
	if _, err = rand.Read(seed); err != nil {
		return nil, false, fmt.Errorf("generate issuer seed: %w", err)
	}
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err = os.MkdirAll(dir, 0o750); err != nil {
			return nil, false, fmt.Errorf("create issuer seed dir: %w", err)
		}
	}
	tmp, err := os.CreateTemp(dir, ".issuer.seed-*")
	if err != nil {
		return nil, false, fmt.Errorf("create issuer seed temp file: %w", err)
	}
	tmpName := tmp.Name()
	if err = tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return nil, false, fmt.Errorf("chmod issuer seed temp file: %w", err)
	}
	if _, err = tmp.WriteString(hex.EncodeToString(seed) + "\n"); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return nil, false, fmt.Errorf("write issuer seed temp file: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return nil, false, fmt.Errorf("sync issuer seed temp file: %w", err)
	}
	if err = tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return nil, false, fmt.Errorf("close issuer seed temp file: %w", err)
	}
	if err = os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return nil, false, fmt.Errorf("persist issuer seed file: %w", err)
	}
	return seed, true, nil
}
