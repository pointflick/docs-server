package controlplane_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	controlplane "github.com/pointflick/control-plane/internal"
	"github.com/pointflick/control-plane/internal/model"
)

// TestUIMonitorEndpoint: the admin dashboard's self-monitoring snapshot —
// process identity, runtime/process stats, sample ring, flame tree; 401
// without admin auth.
func TestUIMonitorEndpoint(t *testing.T) {
	core := controlplane.NewControlPlane(testAdmin, make([]byte, 32), nil)
	ts := httptest.NewServer(controlplane.NewServer(core))
	defer ts.Close()

	get := func(path, token string) (int, model.MonitorResponse) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, ts.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out model.MonitorResponse
		if resp.StatusCode == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				t.Fatalf("decode monitor: %v", err)
			}
		}
		return resp.StatusCode, out
	}

	// Step 1: unauthenticated is gated.
	if st, _ := get("/ui-api/monitor?flame=1", ""); st != http.StatusUnauthorized {
		t.Fatalf("monitor without token: %d want 401", st)
	}
	t.Log("step 1: monitor gated without admin auth")

	// Step 2: authenticated snapshot has identity + live stats + flame.
	st, m := get("/ui-api/monitor?flame=300", testAdmin)
	if st != http.StatusOK {
		t.Fatalf("monitor: %d", st)
	}
	if m.Version == "" || m.PID <= 0 || m.GoVersion == "" || m.NumCPU <= 0 {
		t.Fatalf("monitor identity: %+v", m)
	}
	if m.Goroutines <= 0 || m.HeapSysMB <= 0 {
		t.Fatalf("monitor runtime stats: goroutines=%d heapSysMB=%v", m.Goroutines, m.HeapSysMB)
	}
	if m.Series == nil {
		t.Fatal("monitor series must be a (possibly empty) array, not null")
	}
	if m.Flame == nil || m.Flame.Value <= 0 || len(m.Flame.Children) == 0 {
		t.Fatalf("monitor flame: %+v", m.Flame)
	}
	if m.FlameSamples < 1 {
		t.Fatalf("windowed flame: samples=%d want >=1 (5s sampler ring)", m.FlameSamples)
	}
	// Step 3: instantaneous flame (?flame=1) carries no window metadata.
	if st, m1 := get("/ui-api/monitor?flame=1", testAdmin); st != http.StatusOK || m1.Flame == nil || m1.FlameSamples != 0 {
		t.Fatalf("instant flame: status=%d samples=%d", st, m1.FlameSamples)
	}
	t.Logf("step 2: pid=%d go=%s goroutines=%d heap=%.2fMB resident=%.2fMB flameRoot=%d series=%d flameSamples=%d covered=%ds",
		m.PID, m.GoVersion, m.Goroutines, m.HeapAllocMB, m.ResidentMB, m.Flame.Value, len(m.Series), m.FlameSamples, m.FlameWindowS)
}
