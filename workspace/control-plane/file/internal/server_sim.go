// Admin UI session + simulator handlers (docs/14): the embedded UI
// (/admin/) talks only to /ui-api/* here; simulator private keys stay in
// simManager memory inside this process and are never returned.
package controlplane

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pointflick/control-plane/internal/admin"
	"github.com/pointflick/control-plane/internal/middleware"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

const (
	uiCookieName = "pilOt_admin_session"
	// Sliding 7-day sessions: activity before the halfway point renews, so
	// an operator who uses the console daily effectively stays signed in.
	uiSessionTTL = 7 * 24 * time.Hour
)

func (s *Server) uiInfo() *model.UIInfoResponse {
	info := s.tlsInfo
	info.Version = "0.1.0-ws1"
	info.IssPub = hexissPub(s.cp)
	out := info
	return &out
}

// UI sessions are stateless signed tokens
// ("<expUnix>.<nonceHex>.<hmacHex>") keyed by a key derived from the
// persisted issuer seed, so they survive process restarts (the seed file
// is durable) while remaining revocable in-process via a denylist of
// logged-out nonces. Logout after a restart cannot resurrect-check the
// denylist (memory only), but the token still expires on schedule.

func deriveSessionKey(seed []byte) []byte {
	h := hmac.New(sha256.New, append([]byte("pilOt-ui-session:v1:"), seed...))
	return h.Sum(nil)
}

func (s *Server) uiNewSessionToken() string {
	exp := time.Now().Add(uiSessionTTL).Unix()
	payload := fmt.Sprintf("%d.%s", exp, hex.EncodeToString(utils.RandBytes(16)))
	mac := hmac.New(sha256.New, s.uiSignKey)
	mac.Write([]byte(payload))
	return payload + "." + hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) parseSessionToken(token string) (exp int64, nonce string, ok bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, "", false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, "", false
	}
	mac := hmac.New(sha256.New, s.uiSignKey)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	expected := hex.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(parts[2])) != 1 {
		return 0, "", false
	}
	return exp, parts[1], true
}

func (s *Server) setSessionCookie(c *gin.Context, value string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(uiCookieName, value, maxAge, "/", "", c.Request.TLS != nil, true)
}

func (s *Server) uiSessionValid(c *gin.Context) bool {
	cookie, err := c.Request.Cookie(uiCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	exp, nonce, ok := s.parseSessionToken(cookie.Value)
	if !ok {
		return false
	}
	now := time.Now()
	if exp <= now.Unix() {
		return false
	}
	s.uiMu.Lock()
	for n, e := range s.uiRevoked {
		if now.After(e) {
			delete(s.uiRevoked, n)
		}
	}
	_, revoked := s.uiRevoked[nonce]
	s.uiMu.Unlock()
	if revoked {
		return false
	}
	// Sliding renewal: re-issue once half the TTL has elapsed.
	if time.Until(time.Unix(exp, 0)) < uiSessionTTL/2 {
		s.setSessionCookie(c, s.uiNewSessionToken(), int(uiSessionTTL.Seconds()))
	}
	return true
}

func (s *Server) uiDestroySession(c *gin.Context) {
	cookie, err := c.Request.Cookie(uiCookieName)
	if err == nil && cookie.Value != "" {
		if exp, nonce, ok := s.parseSessionToken(cookie.Value); ok {
			s.uiMu.Lock()
			s.uiRevoked[nonce] = time.Unix(exp, 0)
			s.uiMu.Unlock()
		}
	}
	s.setSessionCookie(c, "", -1)
}

// uiAuthed reports an authenticated UI caller: httpOnly session cookie,
// verified mTLS client certificate, or admin token header.
func (s *Server) uiAuthed(c *gin.Context) bool {
	return s.uiSessionValid(c) ||
		middleware.HasVerifiedClientCert(c.Request) ||
		middleware.TokenOK(s.cp.AdminToken, c.Request)
}

func (s *Server) uiAuth(c *gin.Context) {
	if !s.uiAuthed(c) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, model.ErrorResponse{
			Error: utils.ErrUnauthorized.Error(), Message: "admin auth required"})
		return
	}
	c.Next()
}

func (s *Server) uiRoutes(r *gin.Engine) {
	ui := r.Group("/ui-api")
	ui.POST("/login", s.uiLogin)
	ui.POST("/logout", s.uiAuth, s.uiLogout)
	ui.GET("/session", func(c *gin.Context) {
		c.JSON(http.StatusOK, model.UISessionResponse{
			Authenticated: s.uiAuthed(c),
			Info:          s.uiInfo(),
		})
	})

	ui.GET("/device-types", s.uiAuth, s.simListDeviceTypes)
	ui.GET("/monitor", s.uiAuth, s.uiMonitor)

	// Phone pairing (docs/14): start/status/cancel are admin-gated; the
	// challenge/enroll pair is the phone-facing side, gated by the
	// single-use pairing code plus signature verification (pair.go).
	ui.POST("/pair/start", s.uiAuth, s.uiPairStart)
	ui.GET("/pair/status", s.uiAuth, s.uiPairStatus)
	ui.POST("/pair/cancel", s.uiAuth, s.uiPairCancel)
	ui.GET("/pair/challenge", s.pairChallenge)
	ui.POST("/pair/enroll", s.pairEnroll)
	ui.POST("/phone-login/challenge", s.phoneLoginChallenge)
	ui.POST("/phone-login", s.phoneLogin)
	ui.GET("/phone-qr", s.uiAuth, s.uiPhoneQR)
	ui.POST("/phone-data/challenge", s.phoneDataChallenge)
	ui.POST("/phone-data", s.phoneData)

	sim := ui.Group("/sim", s.uiAuth)
	sim.POST("/phones", s.simCreatePhone)
	sim.GET("/phones", s.simListPhones)
	sim.POST("/enroll", s.simEnroll)
	sim.GET("/nodes", s.simListNodes)
	sim.POST("/link", s.simLink)
	sim.POST("/edge/connect", s.simConnectEdge)
	sim.POST("/rx/connect", s.simConnectRx)
	sim.POST("/ring/ir", s.simRingIR)
	sim.POST("/rx/select", s.simSelect)
	sim.POST("/ring/command", s.simCommand)
}

func (s *Server) uiLogin(c *gin.Context) {
	if !s.cp.rates.Allow("ui-login:"+middleware.RemoteIP(c.Request), 5, 5.0/60) {
		writeErr(c, utils.Newf(http.StatusTooManyRequests, utils.ErrRateLimited, "login rate limited"))
		return
	}
	var req model.UILoginRequest
	if !bindJSON(c, &req) {
		return
	}
	if subtle.ConstantTimeCompare([]byte(req.Token), []byte(s.cp.AdminToken)) != 1 {
		writeErr(c, utils.Newf(http.StatusUnauthorized, utils.ErrUnauthorized, "invalid admin token"))
		return
	}
	s.setSessionCookie(c, s.uiNewSessionToken(), int(uiSessionTTL.Seconds()))
	c.JSON(http.StatusOK, model.UISessionResponse{Authenticated: true, Info: s.uiInfo()})
}

func (s *Server) simListDeviceTypes(c *gin.Context) {
	types := make([]model.DeviceTypeInfo, 0, len(admin.Types()))
	for _, name := range admin.Types() {
		spec := admin.DeviceTypes[name]
		types = append(types, model.DeviceTypeInfo{
			Type:    spec.Type,
			Label:   spec.Label,
			Icon:    spec.Icon,
			HeightZ: spec.HeightZ,
		})
	}
	c.JSON(http.StatusOK, model.ListDeviceTypesResponse{Types: types})
}

func (s *Server) uiLogout(c *gin.Context) {
	s.uiDestroySession(c)
	c.JSON(http.StatusOK, model.UISessionResponse{Authenticated: false, Info: s.uiInfo()})
}

func (s *Server) simCreatePhone(c *gin.Context) {
	var req model.SimCreatePhoneRequest
	if !bindJSON(c, &req) {
		return
	}
	rec, err := s.sim.CreatePhone(req.Label, req.Kinds)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, rec)
}

func (s *Server) simListPhones(c *gin.Context) {
	c.JSON(http.StatusOK, model.SimPhonesResponse{Phones: s.cp.ListEnrollDevices()})
}

func (s *Server) simEnroll(c *gin.Context) {
	var req model.SimEnrollRequest
	if !bindJSON(c, &req) {
		return
	}
	node, err := s.sim.EnrollNode(req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, node)
}

func (s *Server) simListNodes(c *gin.Context) {
	c.JSON(http.StatusOK, model.ListSimNodesResponse{Nodes: s.sim.ListNodes()})
}

func (s *Server) simLink(c *gin.Context) {
	var req model.SimLinkRequest
	if !bindJSON(c, &req) {
		return
	}
	w, err := s.sim.Link(req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, w)
}

func (s *Server) simConnectEdge(c *gin.Context) {
	var req model.SimConnectRequest
	if !bindJSON(c, &req) {
		return
	}
	if err := s.sim.ConnectEdge(req.WorkloadID, req.RingID); err != nil {
		writeErr(c, err)
		return
	}
	resp := model.SimConnectResponse{Connected: true, WorkloadID: req.WorkloadID, RingID: req.RingID}
	if n := s.sim.node(model.KindRing, req.RingID); n != nil {
		resp.LeaseID = n.leaseID
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) simConnectRx(c *gin.Context) {
	var req model.SimConnectRequest
	if !bindJSON(c, &req) {
		return
	}
	if err := s.sim.ConnectRx(req.WorkloadID); err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, model.SimConnectResponse{Connected: true, WorkloadID: req.WorkloadID})
}

func (s *Server) simRingIR(c *gin.Context) {
	var req model.SimIRRequest
	if !bindJSON(c, &req) {
		return
	}
	out, err := s.sim.RingIR(req.RingID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) simSelect(c *gin.Context) {
	var req model.SimSelectRequest
	if !bindJSON(c, &req) {
		return
	}
	out, err := s.sim.SelectBind(req.RxID, req.RingID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) simCommand(c *gin.Context) {
	var req model.SimCommandRequest
	if !bindJSON(c, &req) {
		return
	}
	out, err := s.sim.Command(req.RingID, req.Action, req.ArgHex)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
