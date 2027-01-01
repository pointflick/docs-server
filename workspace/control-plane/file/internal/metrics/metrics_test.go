package metrics_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	controlplane "github.com/pointflick/control-plane/internal"
)

const testAdmin = "test-admin-token"

// Observability endpoints: Prometheus /metrics + standard Go debug
// suite (/debug/pprof/*, /debug/vars), admin-gated.

func getRaw(t *testing.T, url, token string) (int, string) {
	t.Helper()
	req, err := http.NewRequest("GET", url, nil)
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
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func TestMetricsAndDebugEndpoints(t *testing.T) {
	core := controlplane.NewControlPlane(testAdmin, make([]byte, 32), nil)
	srv := httptest.NewServer(controlplane.NewServer(core))
	defer srv.Close()

	// generate one HTTP observation first
	if st, _ := getRaw(t, srv.URL+"/v1/health", ""); st != http.StatusOK {
		t.Fatalf("health: %d", st)
	}

	// unauthenticated: gated
	for _, path := range []string{"/metrics", "/debug/pprof/", "/debug/vars"} {
		if st, _ := getRaw(t, srv.URL+path, ""); st != http.StatusUnauthorized {
			t.Fatalf("%s without token: %d want 401", path, st)
		}
	}

	// Prometheus: pilot_* series + standard Go collector series
	st, body := getRaw(t, srv.URL+"/metrics", testAdmin)
	if st != http.StatusOK {
		t.Fatalf("/metrics: %d", st)
	}
	for _, needle := range []string{
		"pilot_http_requests_total",
		`endpoint="/v1/health"`,
		"pilot_http_request_duration_seconds",
		"go_goroutines",
		"process_resident_memory_bytes",
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("/metrics missing %q", needle)
		}
	}

	// pprof index + a named profile + expvar
	st, body = getRaw(t, srv.URL+"/debug/pprof/", testAdmin)
	if st != http.StatusOK || !strings.Contains(body, "goroutine") {
		t.Fatalf("/debug/pprof/: %d", st)
	}
	st, body = getRaw(t, srv.URL+"/debug/pprof/goroutine?debug=1", testAdmin)
	if st != http.StatusOK || !strings.Contains(body, "goroutine profile") {
		t.Fatalf("/debug/pprof/goroutine: %d", st)
	}
	st, body = getRaw(t, srv.URL+"/debug/vars", testAdmin)
	if st != http.StatusOK || !strings.Contains(body, "memstats") {
		t.Fatalf("/debug/vars: %d", st)
	}
	st, _ = getRaw(t, srv.URL+"/debug/pprof/cmdline", testAdmin)
	if st != http.StatusOK {
		t.Fatalf("/debug/pprof/cmdline: %d", st)
	}
}
