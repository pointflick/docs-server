package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIssuerSeedFilePersistsAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "issuer.seed")

	// Step 1: first start generates and persists a hex64 seed.
	seed1, created, err := loadOrCreateIssuerSeed(path)
	if err != nil {
		t.Fatalf("first start: %v", err)
	}
	if !created || len(seed1) != 32 {
		t.Fatalf("first start: created=%v len=%d", created, len(seed1))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seed file: %v", err)
	}
	if len(bytes.TrimSpace(raw)) != 64 {
		t.Fatalf("seed file wants hex64, got %d chars", len(bytes.TrimSpace(raw)))
	}
	if runtime.GOOS != "windows" {
		if mode := fileInfoMode(t, path); mode != 0o600 {
			t.Fatalf("seed file mode: got %o want 600", mode)
		}
	}
	t.Logf("step 1: generated seed at %s", path)

	// Step 2: second start reloads the same seed (iss_pub stays pinned).
	seed2, created, err := loadOrCreateIssuerSeed(path)
	if err != nil {
		t.Fatalf("second start: %v", err)
	}
	if created {
		t.Fatal("second start regenerated seed")
	}
	if !bytes.Equal(seed1, seed2) {
		t.Fatal("second start returned a different seed")
	}
	t.Logf("step 2: reloaded identical seed")
}

func TestIssuerSeedFileRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name string
		body string
	}{
		{
			name: "not hex",
			body: "not-a-seed",
		},
		{
			name: "wrong length",
			body: "00ff\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, "issuer.seed")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := loadOrCreateIssuerSeed(path); err == nil {
				t.Fatal("want invalid seed error")
			}
		})
	}
}

func TestDefaultIssuerSeedPath(t *testing.T) {
	if got, want := defaultIssuerSeedPath(""), "issuer.seed"; got != want {
		t.Fatalf("no db path: got %q want %q", got, want)
	}
	got := defaultIssuerSeedPath(filepath.Join("data", "controlplane.db"))
	want := filepath.Join("data", "issuer.seed")
	if got != want {
		t.Fatalf("db path: got %q want %q", got, want)
	}
}

func fileInfoMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info.Mode().Perm()
}
