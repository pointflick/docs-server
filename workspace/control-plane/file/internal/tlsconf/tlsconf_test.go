package tlsconf_test

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/pointflick/control-plane/internal/tlsconf"
)

func TestEnsureBundleIdempotentAndVerifies(t *testing.T) {
	dir := t.TempDir()

	// Step 1: first Ensure generates CA + server + admin client certs.
	b1, err := tlsconf.Ensure(dir, []string{"localhost", "127.0.0.1"}, true)
	if err != nil {
		t.Fatalf("ensure bundle: %v", err)
	}
	if b1.Fingerprint == "" || !b1.MTLS {
		t.Fatalf("bundle identity: fp=%q mtls=%v", b1.Fingerprint, b1.MTLS)
	}
	for _, f := range []string{b1.CAFile, b1.ServerCertFile, b1.ClientCertFile} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("missing %s: %v", f, err)
		}
	}
	if runtime.GOOS != "windows" { // Windows reports 0666 regardless of chmod
		for _, f := range []string{b1.ServerKeyFile, b1.ClientKeyFile} {
			info, err := os.Stat(f)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o600 {
				t.Fatalf("key file %s mode=%o want 600", f, info.Mode().Perm())
			}
		}
	}
	t.Logf("step 1: generated bundle fingerprint=%s", b1.Fingerprint)

	// Step 2: second Ensure reuses the same certificates.
	b2, err := tlsconf.Ensure(dir, []string{"localhost", "127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if b2.Fingerprint != b1.Fingerprint {
		t.Fatalf("fingerprint changed: %s -> %s", b1.Fingerprint, b2.Fingerprint)
	}
	t.Log("step 2: bundle reused across restarts")

	// Step 3: mTLS handshake with the generated configs succeeds.
	srvCfg, err := b1.ServerTLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, "mtls-ok")
		}),
	}
	tlsLn := tls.NewListener(ln, srvCfg)
	go func() { _ = srv.Serve(tlsLn) }()
	defer func() { _ = srv.Close() }()
	clientCfg, err := b1.ClientTLSConfig("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{TLSClientConfig: clientCfg},
	}
	resp, err := client.Get("https://" + ln.Addr().String() + "/")
	if err != nil {
		t.Fatalf("mtls get: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "mtls-ok" {
		t.Fatalf("mtls response: %d %q", resp.StatusCode, body)
	}
	t.Log("step 3: mTLS handshake verified client certificate")
}
