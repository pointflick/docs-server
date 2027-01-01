package middleware_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/pointflick/control-plane/internal/middleware"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/ratelimit"
)

type fakeDir struct {
	devices map[string]bool
	rx      map[int]bool
}

func (f *fakeDir) EnrollDeviceActive(id string) bool { return f.devices[id] }

func (f *fakeDir) WorkloadActive(kind string, id int) bool {
	return kind == model.KindRx && f.rx[id]
}

func newEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	return gin.New()
}

func doJSON(engine *gin.Engine, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestAdminRequired(t *testing.T) {
	engine := newEngine()
	engine.GET("/admin", middleware.AdminRequired("secret"), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	for _, tc := range []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{name: "x-admin-token", headers: map[string]string{"X-Admin-Token": "secret"}, want: 200},
		{name: "bearer", headers: map[string]string{"Authorization": "Bearer secret"}, want: 200},
		{name: "wrong", headers: map[string]string{"X-Admin-Token": "nope"}, want: 401},
		{name: "missing", headers: nil, want: 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := doJSON(engine, http.MethodGet, "/admin", "", tc.headers)
			if rec.Code != tc.want {
				t.Fatalf("status=%d want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestEnrollDeviceRequired(t *testing.T) {
	dir := &fakeDir{devices: map[string]bool{"edv_ok": true}}
	engine := newEngine()
	engine.POST("/enroll", middleware.EnrollDeviceRequired(dir), func(c *gin.Context) {
		var body model.EnrollChallengeRequest
		if err := c.ShouldBindJSON(&body); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		c.String(http.StatusOK, body.EnrollDeviceID)
	})

	rec := doJSON(engine, http.MethodPost, "/enroll",
		`{"enroll_device_id":"edv_ok"}`, nil)
	if rec.Code != 200 || rec.Body.String() != "edv_ok" {
		t.Fatalf("active device: %d %q", rec.Code, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodPost, "/enroll",
		`{"enroll_device_id":"edv_unknown"}`, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unknown device: status=%d want 403", rec.Code)
	}
	var er model.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &er); err != nil {
		t.Fatal(err)
	}
	if er.Error != "device_not_whitelisted" {
		t.Fatalf("error=%q want device_not_whitelisted", er.Error)
	}
	// malformed JSON is left to bindJSON (400), not auth (403).
	rec = doJSON(engine, http.MethodPost, "/enroll", `{bad`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed body: status=%d want 400", rec.Code)
	}
}

func TestWorkloadAuthRxSelect(t *testing.T) {
	dir := &fakeDir{rx: map[int]bool{5: true}}
	engine := newEngine()
	engine.POST("/rx/select",
		middleware.WorkloadAuth(dir, model.KindRx, middleware.RxSelectIdentity),
		func(c *gin.Context) {
			var req model.RxSelectRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.Status(http.StatusBadRequest)
				return
			}
			c.JSON(http.StatusOK, gin.H{"rx_id": middleware.WorkloadID(c), "ir_id": req.IRID})
		})

	rec := doJSON(engine, http.MethodPost, "/rx/select", `{"rx_id":5,"ir_id":"x"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("active rx: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodPost, "/rx/select", `{"rx_id":6,"ir_id":"x"}`, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown rx: status=%d want 401", rec.Code)
	}
	rec = doJSON(engine, http.MethodPost, "/rx/select", `{bad`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed body: status=%d want 400", rec.Code)
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	dir := &fakeDir{
		devices: map[string]bool{"edv_ok": true},
		rx:      map[int]bool{},
	}
	engine := newEngine()
	engine.Use(middleware.RateLimit(ratelimit.NewRateLimiter(), dir))
	engine.POST("/v1/enroll/challenge", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	body := `{"enroll_device_id":"edv_ok"}`
	for i := 0; i < 20; i++ {
		if rec := doJSON(engine, http.MethodPost, "/v1/enroll/challenge", body, nil); rec.Code != 200 {
			t.Fatalf("challenge %d: status=%d", i+1, rec.Code)
		}
	}
	rec := doJSON(engine, http.MethodPost, "/v1/enroll/challenge", body, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("21st challenge: status=%d want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 missing Retry-After")
	}
}
