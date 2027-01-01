// Package tlsconf owns workshop PKI generation/loading for the
// control-plane and admin-ui listeners: a local CA, server certificates
// and admin client certificates, persisted beside the BoltDB file like
// the issuer seed (docs/14-admin-ui).
package tlsconf

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// File names inside a TLS bundle directory.
const (
	CAFile       = "ca.pem"
	CAKeyFile    = "ca-key.pem"
	ServerCert   = "server.pem"
	ServerKey    = "server-key.pem"
	ClientCert   = "admin-client.pem"
	ClientKey    = "admin-client-key.pem"
	defaultYears = 2
)

// Bundle is a loaded or generated set of TLS files.
type Bundle struct {
	Dir            string
	CAFile         string
	ServerCertFile string
	ServerKeyFile  string
	ClientCertFile string
	ClientKeyFile  string
	Fingerprint    string
	NotAfter       time.Time
	SANs           []string
	MTLS           bool
}

func serial() *big.Int {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[0] &= 0x7f
	return new(big.Int).SetBytes(b)
}

func writeFile(path string, pemBytes []byte, perm os.FileMode) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("create tls dir: %w", err)
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tls-*")
	if err != nil {
		return fmt.Errorf("create temp tls file: %w", err)
	}
	name := tmp.Name()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if _, err := tmp.Write(pemBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

func parseCertFile(path string) (*x509.Certificate, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- operator-configured TLS paths
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("invalid certificate PEM: %s", path)
	}
	return x509.ParseCertificate(block.Bytes)
}

// CertInfoFromFile loads fingerprint, expiry and SANs from a PEM cert.
func CertInfoFromFile(path string) (fingerprint string, notAfter time.Time, sans []string, err error) {
	cert, err := parseCertFile(path)
	if err != nil {
		return "", time.Time{}, nil, err
	}
	return Fingerprint(cert), cert.NotAfter,
		append(append([]string{}, cert.DNSNames...), ipStrings(cert.IPAddresses)...), nil
}

// Fingerprint returns the SHA-256 fingerprint of a certificate (colon hex).
func Fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = strings.ToUpper(hex.EncodeToString([]byte{b}))
	}
	return strings.Join(parts, ":")
}

func loadKey(path string) (*ecdsa.PrivateKey, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- operator-configured TLS paths
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("invalid key PEM: %s", path)
	}
	if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	generic, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := generic.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("key is not ECDSA: %s", path)
	}
	return key, nil
}

func marshalKey(key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), nil
}

type loadedCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func ensureCA(dir string) (*loadedCA, error) {
	caPath := filepath.Join(dir, CAFile)
	keyPath := filepath.Join(dir, CAKeyFile)
	if _, err := os.Stat(caPath); err == nil {
		cert, err := parseCertFile(caPath)
		if err != nil {
			return nil, err
		}
		key, err := loadKey(keyPath)
		if err != nil {
			return nil, err
		}
		return &loadedCA{cert: cert, key: key}, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "pilOt Control Plane CA", Organization: []string{"pilOt"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(defaultYears, 0, 0),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	if err := writeFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return nil, err
	}
	keyPEM, err := marshalKey(key)
	if err != nil {
		return nil, err
	}
	if err := writeFile(keyPath, keyPEM, 0o600); err != nil {
		return nil, err
	}
	return &loadedCA{cert: cert, key: key}, nil
}

func sans(hosts []string) (dnsNames []string, ips []net.IP) {
	for _, h := range hosts {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if ip := net.ParseIP(h); ip != nil {
			ips = append(ips, ip)
		} else {
			dnsNames = append(dnsNames, h)
		}
	}
	if len(dnsNames) == 0 && len(ips) == 0 {
		dnsNames = append(dnsNames, "localhost")
		ips = append(ips, net.ParseIP("127.0.0.1"))
	}
	return dnsNames, ips
}

func issueCert(ca *loadedCA, cn string, isServer bool, hosts []string) (certPEM, keyPEM []byte, cert *x509.Certificate, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: cn, Organization: []string{"pilOt"}},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.AddDate(defaultYears, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
	}
	if isServer {
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		tmpl.DNSNames, tmpl.IPAddresses = sans(hosts)
	} else {
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
	}
	parent := ca.cert
	signer := any(ca.key)
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, signer)
	if err != nil {
		return nil, nil, nil, err
	}
	cert, err = x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, nil, err
	}
	keyPEM, err = marshalKey(key)
	if err != nil {
		return nil, nil, nil, err
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return certPEM, keyPEM, cert, nil
}

// Ensure loads or generates a CA-signed bundle in dir: server certificate
// for hosts and (when withClient) the admin mTLS client certificate.
func Ensure(dir string, hosts []string, withClient bool) (*Bundle, error) {
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create tls dir: %w", err)
	}
	ca, err := ensureCA(dir)
	if err != nil {
		return nil, err
	}
	b := &Bundle{
		Dir:            dir,
		CAFile:         filepath.Join(dir, CAFile),
		ServerCertFile: filepath.Join(dir, ServerCert),
		ServerKeyFile:  filepath.Join(dir, ServerKey),
		MTLS:           withClient,
	}
	if withClient {
		b.ClientCertFile = filepath.Join(dir, ClientCert)
		b.ClientKeyFile = filepath.Join(dir, ClientKey)
		if _, err := os.Stat(b.ClientCertFile); os.IsNotExist(err) {
			certPEM, keyPEM, _, err := issueCert(ca, "pilOt Admin UI", false, nil)
			if err != nil {
				return nil, err
			}
			if err := writeFile(b.ClientCertFile, certPEM, 0o644); err != nil {
				return nil, err
			}
			if err := writeFile(b.ClientKeyFile, keyPEM, 0o600); err != nil {
				return nil, err
			}
		}
	}
	if _, err := os.Stat(b.ServerCertFile); os.IsNotExist(err) {
		certPEM, keyPEM, _, err := issueCert(ca, "pilOt Control Plane", true, hosts)
		if err != nil {
			return nil, err
		}
		if err := writeFile(b.ServerCertFile, certPEM, 0o644); err != nil {
			return nil, err
		}
		if err := writeFile(b.ServerKeyFile, keyPEM, 0o600); err != nil {
			return nil, err
		}
	}
	cert, err := parseCertFile(b.ServerCertFile)
	if err != nil {
		return nil, err
	}
	b.Fingerprint = Fingerprint(cert)
	b.NotAfter = cert.NotAfter
	b.SANs = append(append([]string{}, cert.DNSNames...), ipStrings(cert.IPAddresses)...)
	return b, nil
}

// EnsureSelfSigned loads or generates a self-signed server certificate
// (used by the standalone admin-ui listener).
func EnsureSelfSigned(dir string, hosts []string, cn string) (*Bundle, error) {
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create tls dir: %w", err)
	}
	b := &Bundle{
		Dir:            dir,
		ServerCertFile: filepath.Join(dir, ServerCert),
		ServerKeyFile:  filepath.Join(dir, ServerKey),
	}
	if _, err := os.Stat(b.ServerCertFile); os.IsNotExist(err) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		now := time.Now()
		tmpl := &x509.Certificate{
			SerialNumber:          serial(),
			Subject:               pkix.Name{CommonName: cn, Organization: []string{"pilOt"}},
			NotBefore:             now.Add(-time.Hour),
			NotAfter:              now.AddDate(defaultYears, 0, 0),
			KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
			ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			BasicConstraintsValid: true,
		}
		tmpl.DNSNames, tmpl.IPAddresses = sans(hosts)
		der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
		if err != nil {
			return nil, err
		}
		keyPEM, err := marshalKey(key)
		if err != nil {
			return nil, err
		}
		if err := writeFile(b.ServerCertFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
			return nil, err
		}
		if err := writeFile(b.ServerKeyFile, keyPEM, 0o600); err != nil {
			return nil, err
		}
	}
	cert, err := parseCertFile(b.ServerCertFile)
	if err != nil {
		return nil, err
	}
	b.Fingerprint = Fingerprint(cert)
	b.NotAfter = cert.NotAfter
	b.SANs = append(append([]string{}, cert.DNSNames...), ipStrings(cert.IPAddresses)...)
	return b, nil
}

func ipStrings(ips []net.IP) []string {
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		out = append(out, ip.String())
	}
	return out
}

func certPool(path string) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	data, err := os.ReadFile(path) // #nosec G304 -- operator-configured TLS paths
	if err != nil {
		return nil, err
	}
	if !pool.AppendCertsFromPEM(data) {
		return nil, fmt.Errorf("invalid CA PEM: %s", path)
	}
	return pool, nil
}

// ServerTLSConfig builds the listener TLS config. When a CA file is set,
// presented client certificates are verified (VerifyClientCertIfGiven) so
// token/API/node clients keep working; per-route auth decides acceptance.
func (b *Bundle) ServerTLSConfig() (*tls.Config, error) {
	pair, err := tls.LoadX509KeyPair(b.ServerCertFile, b.ServerKeyFile)
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{
		Certificates: []tls.Certificate{pair},
		MinVersion:   tls.VersionTLS12,
	}
	if b.CAFile != "" {
		if _, err := os.Stat(b.CAFile); err == nil {
			pool, err := certPool(b.CAFile)
			if err != nil {
				return nil, err
			}
			cfg.ClientAuth = tls.VerifyClientCertIfGiven
			cfg.ClientCAs = pool
			b.MTLS = true
		}
	}
	return cfg, nil
}

// ClientTLSConfig builds the outbound mTLS config trusting caFile (or the
// bundle server certificate for self-signed bundles) and presenting the
// bundle client certificate when present.
func (b *Bundle) ClientTLSConfig(serverName string) (*tls.Config, error) {
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: serverName,
	}
	caPath := b.CAFile
	if caPath == "" {
		caPath = b.ServerCertFile
	}
	if caPath != "" {
		pool, err := certPool(caPath)
		if err != nil {
			return nil, err
		}
		cfg.RootCAs = pool
	}
	if b.ClientCertFile != "" {
		if pair, err := tls.LoadX509KeyPair(b.ClientCertFile, b.ClientKeyFile); err == nil {
			cfg.Certificates = []tls.Certificate{pair}
		}
	}
	return cfg, nil
}
