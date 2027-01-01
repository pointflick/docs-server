// Package controlplane HTTP transport (gin): routing, operator/enrollment/workload
// endpoints, health, WS stream endpoints, Prometheus /metrics, and
// the admin-gated /debug suite (docs/09 HTTP API).
//
// Handlers bind typed model.* request structs, core methods return
// typed model.* responses, and writeErr is the single error exit:
// errors.As extracts the utils.Error (status/code/message), anything
// else is logged as internal. Sizes are capped (utils.MaxBodyBytes); the
// recovery middleware logs panics via slog and answers 500 JSON.
package controlplane

import (
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	rtdebug "runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pointflick/control-plane/internal/adminui"
	"github.com/pointflick/control-plane/internal/debug"
	"github.com/pointflick/control-plane/internal/middleware"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"

	"github.com/gin-gonic/gin"
	pkgerrors "github.com/pkg/errors"
)

// Server is the gin engine + connection registries + core handle.
type Server struct {
	cp        *ControlPlane
	mu        sync.Mutex
	rxConns   map[int]*Conn
	edgeConns map[int]*Conn
	start     time.Time
	engine    *gin.Engine

	tlsInfo model.UIInfoResponse
	pair    *pairManager
	sim     *simManager
	simMu   sync.Mutex
	simBase string
	simTLS  *tls.Config

	uiMu      sync.Mutex
	uiRevoked map[string]time.Time // logged-out session nonces -> token expiry
	uiSignKey []byte               // HMAC key derived from the issuer seed
}

// NewServer wires transport callbacks into the core and builds routes.
func NewServer(cp *ControlPlane) *Server {
	gin.SetMode(gin.ReleaseMode)
	s := &Server{cp: cp, rxConns: map[int]*Conn{}, edgeConns: map[int]*Conn{},
		start: time.Now(), uiRevoked: map[string]time.Time{},
		uiSignKey: deriveSessionKey(cp.IssSeed.Seed())}
	s.sim = newSimManager(cp)
	s.pair = newPairManager()
	startMonitorSampler(cp.Log, s.sampleProcess)
	cp.EdgeTransport = s
	cp.Notifier = s
	s.engine = s.routes()
	return s
}

// SetTLSInfo records the listener transport identity for GET /ui-info.
func (s *Server) SetTLSInfo(info model.UIInfoResponse) {
	s.tlsInfo = info
}

// ConfigureSimulator sets the loopback dial target simulator streams use
// to reach this server (called by cmd once the listener address is known).
func (s *Server) ConfigureSimulator(baseURL string, tlsCfg *tls.Config) {
	s.simMu.Lock()
	defer s.simMu.Unlock()
	s.simBase = strings.TrimRight(baseURL, "/")
	s.simTLS = tlsCfg
	if s.sim != nil {
		s.sim.configure(s.simBase, tlsCfg)
	}
}

func hexissPub(cp *ControlPlane) string { return hex.EncodeToString(cp.IssPub) }

// ServeHTTP makes Server an http.Handler (httptest + cmd listener).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.engine.ServeHTTP(w, r)
}

func (s *Server) sendEdge(edgeID int, frame any) bool {
	s.mu.Lock()
	c := s.edgeConns[edgeID]
	s.mu.Unlock()
	return c != nil && c.SendJSON(frame)
}

// SendChallenge implements EdgeTransport (conn.go).
func (s *Server) SendChallenge(edgeID int, frame model.ChallengeFrame) bool {
	return s.sendEdge(edgeID, frame)
}

// SessionExpired implements RxNotifier (conn.go).
func (s *Server) SessionExpired(rxID int, reason string) { s.onExpired(rxID, reason) }

func (s *Server) onExpired(rxID int, reason string) {
	s.mu.Lock()
	c := s.rxConns[rxID]
	s.mu.Unlock()
	if c != nil {
		c.SendJSON(model.SessionExpiredFrame{Type: model.FrameSessionExpired, Reason: reason})
	}
}

// --- middleware ---------------------------------------------------------------

// metricsObs records HTTP metrics (skips WS upgrades and the
// observability endpoints themselves to keep series clean).
func (s *Server) metricsObs(c *gin.Context) {
	start := time.Now()
	c.Next()
	path := c.FullPath()
	if strings.HasPrefix(path, "/v1/stream") || path == "/metrics" ||
		strings.HasPrefix(path, "/debug") {
		return
	}
	label := path
	if label == "" {
		label = "other"
	}
	s.cp.Metrics.ObserveHTTP(label, c.Request.Method, c.Writer.Status(),
		time.Since(start).Seconds())
}

// recovery turns panics into logged 500 JSON responses.
func recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic recovered", "panic", r, "path", c.Request.URL.Path,
					"stack", string(rtdebug.Stack()))
				c.AbortWithStatusJSON(http.StatusInternalServerError, model.ErrorResponse{
					Error: utils.ErrInternal.Error(), Message: "internal error"})
			}
		}()
		c.Next()
	}
}

func (s *Server) routes() *gin.Engine {
	r := gin.New()
	r.Use(recovery(), s.metricsObs, middleware.RateLimit(s.cp.rates, s.cp))
	// Admin gate: bearer token or mTLS cert (middleware.AdminAuth), plus a
	// valid signed UI session cookie so browser calls do not depend on a
	// token copy in sessionStorage.
	adminAuth := func(c *gin.Context) {
		if s.uiSessionValid(c) {
			c.Next()
			return
		}
		middleware.AdminAuth(s.cp.AdminToken)(c)
	}

	r.GET("/ui-info", func(c *gin.Context) {
		info := s.tlsInfo
		info.Version = "0.1.0-ws1"
		info.IssPub = hexissPub(s.cp)
		c.JSON(http.StatusOK, info)
	})
	r.GET("/admin", func(c *gin.Context) { c.Redirect(http.StatusFound, "/admin/") })
	r.Any("/admin/*path", gin.WrapH(adminui.Handler()))
	r.GET("/pair", pairPage)
	r.GET("/pair.webmanifest", gin.WrapH(adminui.ManifestHandler()))
	r.GET("/phone-icon.svg", gin.WrapH(adminui.IconHandler()))
	s.uiRoutes(r)

	r.GET("/metrics", adminAuth, func(c *gin.Context) {
		s.cp.Metrics.Handler().ServeHTTP(c.Writer, c.Request)
	})
	r.Any("/debug/*path", adminAuth, gin.WrapH(debug.Mux()))

	// Route groups (docs/09): /v1/enroll is device-proof authenticated,
	// everything privileged lives under /v1/admin (admin token required).
	v1 := r.Group("/v1")
	v1.GET("/health", s.health)
	v1.POST("/rx/select",
		middleware.WorkloadAuth(s.cp, model.KindRx, middleware.RxSelectIdentity),
		s.rxSelect)
	v1.GET("/stream/:kind", s.streamWS)

	enroll := v1.Group("/enroll", middleware.EnrollDeviceRequired(s.cp))
	enroll.POST("/challenge", s.enrollChallenge)
	enroll.POST("", s.enroll)

	admin := v1.Group("/admin", adminAuth)
	admin.POST("/enroll-devices", s.createEnrollDevice)
	admin.GET("/enroll-devices", s.listEnrollDevices)
	admin.PATCH("/enroll-devices/:id", s.patchEnrollDevice)
	admin.DELETE("/enroll-devices/:id", s.revokeEnrollDevice)
	admin.GET("/enroll/:id", s.getEnrollment)
	admin.GET("/workloads", s.listWorkloads)
	admin.GET("/workloads/:kind/:id", s.getWorkload)
	admin.PATCH("/workloads/:kind/:id", s.patchWorkload)
	admin.POST("/workloads/:kind/:id/revoke", s.revokeWorkload)
	return r
}

// --- helpers --------------------------------------------------------------------

// bindJSON decodes a size-capped JSON body into v (typed request model).
func bindJSON(c *gin.Context, v any) bool {
	if c.Request.ContentLength > utils.MaxBodyBytes {
		writeErr(c, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "body too large"))
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, utils.MaxBodyBytes)
	if err := c.ShouldBindJSON(v); err != nil {
		writeErr(c, pkgerrors.Wrap(utils.Newf(http.StatusBadRequest, utils.ErrBadRequest,
			"invalid JSON body"), "bind JSON body"))
		return false
	}
	return true
}

// writeErr is the single HTTP error exit (errors.As -> utils.Error).
func writeErr(c *gin.Context, e error) {
	if ce, ok := errors.AsType[*utils.Error](e); ok {
		if ce.Status >= http.StatusInternalServerError {
			slog.Error("request failed", "status", ce.Status, "code", ce.Code, "err", ce.Message)
		} else {
			slog.Warn("request denied", "status", ce.Status, "code", ce.Code, "err", ce.Message)
		}
		c.JSON(ce.Status, model.ErrorResponse{Error: ce.Code, Message: ce.Message})
		return
	}
	slog.Error("internal error", "err", e)
	c.JSON(http.StatusInternalServerError, model.ErrorResponse{
		Error: utils.ErrInternal.Error(), Message: e.Error()})
}

func parseID(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		writeErr(c, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "id must be int"))
		return 0, false
	}
	return id, true
}

// --- handlers -------------------------------------------------------------------

func (s *Server) health(c *gin.Context) {
	counts, _ := s.cp.Health()
	s.mu.Lock()
	nrx, nedge := len(s.rxConns), len(s.edgeConns)
	s.mu.Unlock()
	c.JSON(http.StatusOK, model.HealthResponse{
		OK:        true,
		Version:   "0.1.0-ws1",
		UptimeS:   int64(time.Since(s.start).Seconds()),
		Workloads: counts,
		Streams: model.StreamCounts{
			Rx:   nrx,
			Edge: nedge,
		},
	})
}

func (s *Server) createEnrollDevice(c *gin.Context) {
	var req model.CreateEnrollDeviceRequest
	if !bindJSON(c, &req) {
		return
	}
	rec, err := s.cp.CreateEnrollDeviceFull(req.Label, req.CredentialID, req.PublicKey, req.Kinds, model.EnrollSourceManual, req.AdminUI, req.Device)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, rec)
}

func (s *Server) listEnrollDevices(c *gin.Context) {
	c.JSON(http.StatusOK, model.ListEnrollDevicesResponse{Devices: s.cp.ListEnrollDevices()})
}

func (s *Server) patchEnrollDevice(c *gin.Context) {
	var req model.PatchEnrollDeviceRequest
	if !bindJSON(c, &req) {
		return
	}
	rec, err := s.cp.UpdateEnrollDevice(c.Param("id"), req.Label, req.Kinds, req.AdminUI)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, rec)
}

func (s *Server) revokeEnrollDevice(c *gin.Context) {
	res, err := s.cp.RevokeEnrollDevice(c.Param("id"), c.Query("revoke_workloads") == "true")
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (s *Server) enrollChallenge(c *gin.Context) {
	var req model.EnrollChallengeRequest
	if !bindJSON(c, &req) {
		return
	}
	res, err := s.cp.EnrollChallenge(req.EnrollDeviceID, req.Kind, req.SubmissionDigest)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (s *Server) enroll(c *gin.Context) {
	var req model.EnrollRequest
	if !bindJSON(c, &req) {
		return
	}
	pub := req.IDPub
	if pub == "" {
		pub = req.EphPub
	}
	res, err := s.cp.SubmitEnroll(EnrollBody{
		Kind:           req.Kind,
		ID:             req.ID,
		Label:          req.Label,
		Scopes:         req.Scopes,
		PubHex:         pub,
		SigHex:         req.Sig,
		EnrollDeviceID: req.EnrollDeviceID,
		ProofNonce:     req.ProofNonce,
		EnrollProof:    req.EnrollProof,
		Adapter:        req.Adapter,
		DeviceType:     req.DeviceType,
		Position:       req.Position,
		State:          req.State,
		StateSchema:    req.StateSchema,
	})
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

func (s *Server) getEnrollment(c *gin.Context) {
	e, err := s.cp.GetEnrollment(c.Param("id"))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, e)
}

// enrichLease attaches transient lease facts (ring only) to a copy.
func (s *Server) enrichLease(w *model.Workload) {
	if w.Kind != model.KindRing {
		return
	}
	if exp, leaseID, ok := s.cp.LeaseExpiry(w.ID); ok {
		w.LeaseExpiresAt = &exp
		w.LeaseID = leaseID
	}
}

func (s *Server) listWorkloads(c *gin.Context) {
	list := s.cp.ListWorkloads(c.Query("kind"))
	for _, w := range list {
		s.enrichLease(w)
	}
	c.JSON(http.StatusOK, model.ListWorkloadsResponse{Workloads: list})
}

func (s *Server) getWorkload(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	w, err := s.cp.GetWorkload(c.Param("kind"), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	s.enrichLease(w)
	c.JSON(http.StatusOK, w)
}

func (s *Server) patchWorkload(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	// Raw body is read once for key-presence (null vs absent), then decoded typed.
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, utils.MaxBodyBytes))
	if err != nil {
		writeErr(c, pkgerrors.Wrap(utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "read body"), "patch workload"))
		return
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(data, &raw)
	var req model.PatchWorkloadRequest
	if err := json.Unmarshal(data, &req); err != nil {
		writeErr(c, pkgerrors.Wrap(utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "invalid JSON body"), "patch workload"))
		return
	}
	_, hasDev := raw["device_id"]
	_, hasAD := raw["allowed_devices"]
	_, hasAA := raw["allowed_actions"]
	var ads, aas []int
	if req.AllowedDevices != nil {
		ads = *req.AllowedDevices
	}
	if req.AllowedActions != nil {
		aas = *req.AllowedActions
	}
	w, err := s.cp.PatchWorkload(c.Param("kind"), id, req.Label, ads, aas, hasAD, hasAA,
		req.DeviceID, hasDev, req.OnSelectAction)
	if err != nil {
		writeErr(c, err)
		return
	}
	// Placement/state metadata rides the same PATCH when present.
	if _, hasPos := raw["position"]; hasPos {
		w, err = s.cp.PatchWorkloadMeta(c.Param("kind"), id, req.Position, req.DeviceType, req.State, req.StateSchema)
	} else if _, hasDT := raw["device_type"]; hasDT {
		w, err = s.cp.PatchWorkloadMeta(c.Param("kind"), id, nil, req.DeviceType, req.State, req.StateSchema)
	} else if _, hasState := raw["state"]; hasState {
		w, err = s.cp.PatchWorkloadMeta(c.Param("kind"), id, nil, nil, req.State, req.StateSchema)
	} else if _, hasSchema := raw["state_schema"]; hasSchema {
		w, err = s.cp.PatchWorkloadMeta(c.Param("kind"), id, nil, nil, nil, req.StateSchema)
	}
	if err != nil {
		writeErr(c, err)
		return
	}
	s.enrichLease(w)
	c.JSON(http.StatusOK, w)
}

func (s *Server) revokeWorkload(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := s.cp.RevokeWorkload(c.Param("kind"), id)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func outcomeToRxSelect(o *model.BindOutcome) model.RxSelectResponse {
	if o == nil {
		return model.RxSelectResponse{Status: model.StatusTimeout}
	}
	return model.RxSelectResponse{Status: o.Status, DeviceID: o.DeviceID,
		SessionID: o.SessionID, ChallengeID: o.ChallengeID}
}

func (s *Server) rxSelect(c *gin.Context) {
	var req model.RxSelectRequest
	if !bindJSON(c, &req) {
		return
	}
	rxID := middleware.WorkloadID(c)
	if rxID == 0 {
		writeErr(c, utils.Newf(http.StatusUnauthorized, utils.ErrUnauthorized, "unknown rx identity"))
		return
	}
	pending, res, isPending := s.cp.BeginSelect(rxID, req.IRID)
	if !isPending {
		c.JSON(http.StatusOK, outcomeToRxSelect(res))
		return
	}
	if s.cp.EdgeTransport == nil && !s.sendEdge(pending.EdgeID, pending.Frame) {
		s.cp.CancelBind(pending.ChallengeID)
		c.JSON(http.StatusOK, model.RxSelectResponse{
			Status: model.StatusDenied, DeviceID: pending.DeviceID})
		return
	}
	select {
	case <-pending.Done:
		c.JSON(http.StatusOK, outcomeToRxSelect(pending.Result))
	case <-time.After(time.Duration(max(1, int(pending.ExpiresAt-utils.Now())+1)) * time.Second):
		s.cp.CancelBind(pending.ChallengeID)
		c.JSON(http.StatusOK, model.RxSelectResponse{
			Status: model.StatusTimeout, DeviceID: pending.DeviceID})
	}
}
