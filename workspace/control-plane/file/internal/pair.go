// Phone-pairing enrollment (docs/14): the operator starts a pairing
// session in the Admin UI, the phone opens /pair (QR scan or link), and
// enrolls itself by signing a server nonce with its private key — proof
// of possession of the key it asks to whitelist, with nothing typed by
// hand. Sessions are short-lived (5m), single-use, and code-gated; the
// phone page holds no admin credential.
package controlplane

import (
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pointflick/control-plane/internal/adminui"
	"github.com/pointflick/control-plane/internal/middleware"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

const (
	pairTTL        = 5 * time.Minute
	pairCodeLen    = 8
	pairSignDomain = "pilOt-phone-pair:v1:"
)

// pairCodeAlphabet excludes visually ambiguous characters (0/O, 1/I/L).
const pairCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

type pairSession struct {
	id        string
	code      string
	nonce     string
	kinds     []string // admin-chosen authorized kinds (phone cannot widen)
	adminUI   bool     // admin-chosen Admin UI permission for this phone
	expiresAt time.Time
	consumed  bool
	enrollID  string
	label     string
}

type phoneLoginChallenge struct {
	nonce     string
	expiresAt time.Time
}

type pairManager struct {
	mu       sync.Mutex
	sessions map[string]*pairSession
	logins   map[string]*phoneLoginChallenge // enroll_device_id -> pending sign-in nonce
	datas    map[string]*phoneLoginChallenge // enroll_device_id -> pending own-data nonce
}

func newPairManager() *pairManager {
	return &pairManager{
		sessions: map[string]*pairSession{},
		logins:   map[string]*phoneLoginChallenge{},
		datas:    map[string]*phoneLoginChallenge{},
	}
}

func (m *pairManager) pruneLocked(now time.Time) {
	for id, s := range m.sessions {
		if now.After(s.expiresAt) {
			delete(m.sessions, id)
		}
	}
}

func randomCode(n int) string {
	raw := utils.RandBytes(n)
	out := make([]byte, n)
	for i, b := range raw {
		out[i] = pairCodeAlphabet[int(b)%len(pairCodeAlphabet)]
	}
	return string(out)
}

func (m *pairManager) start(kinds []string, adminUI bool) *pairSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	m.pruneLocked(now)
	for {
		code := randomCode(pairCodeLen)
		unique := true
		for _, s := range m.sessions {
			if s.code == code && !s.consumed {
				unique = false
				break
			}
		}
		if unique {
			s := &pairSession{
				id:        hex.EncodeToString(utils.RandBytes(16)),
				code:      code,
				nonce:     hex.EncodeToString(utils.RandBytes(32)),
				kinds:     append([]string(nil), kinds...),
				adminUI:   adminUI,
				expiresAt: now.Add(pairTTL),
			}
			m.sessions[s.id] = s
			return s
		}
	}
}

func (m *pairManager) byCode(code string) *pairSession {
	code = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked(time.Now())
	for _, s := range m.sessions {
		if subtle.ConstantTimeCompare([]byte(s.code), []byte(code)) == 1 {
			return s
		}
	}
	return nil
}

func (m *pairManager) byID(id string) *pairSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked(time.Now())
	return m.sessions[id]
}

func (m *pairManager) consume(id, enrollID, label string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil || s.consumed || time.Now().After(s.expiresAt) {
		return false
	}
	s.consumed = true
	s.enrollID = enrollID
	s.label = label
	return true
}

func (m *pairManager) cancel(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, id)
}

// pairMessage is the exact byte string the phone signs (shared with
// ui/js/pair.js): domain + nonce + session id.
func pairMessage(nonce, sessionID string) []byte {
	return []byte(pairSignDomain + nonce + ":" + sessionID)
}

func pairRateOK(s *Server, c *gin.Context, bucket string, burst float64, perMin float64) bool {
	return s.cp.rates.Allow(bucket+":"+middleware.RemoteIP(c.Request), burst, perMin/60)
}

// pairBaseURL builds the phone-facing base URL from the request host. A
// loopback host (127.0.0.1/localhost — how the operator usually opens the
// Admin UI) is unreachable from a phone, so it is rewritten to the first
// LAN IPv4 interface address, keeping the port.
func pairBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	host := c.Request.Host
	hostname, port, err := net.SplitHostPort(host)
	if err != nil {
		hostname = host
	}
	if ip := net.ParseIP(hostname); hostname == "localhost" || (ip != nil && ip.IsLoopback()) {
		if lan := firstLANIPv4(); lan != "" {
			hostname = lan
		}
	}
	if port != "" {
		host = net.JoinHostPort(hostname, port)
	} else {
		host = hostname
	}
	return scheme + "://" + host
}

func firstLANIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip != nil && ip.To4() != nil && !ip.IsLoopback() {
				return ip.String()
			}
		}
	}
	return ""
}

// uiPairStart: POST /ui-api/pair/start (admin) — mint a pairing session
// with the admin-chosen authorized kinds (the phone cannot widen them).
func (s *Server) uiPairStart(c *gin.Context) {
	var req model.PairStartRequest
	if c.Request.ContentLength > 0 && !bindJSON(c, &req) {
		return
	}
	if len(req.Kinds) > 0 && !model.KindsValid(req.Kinds) {
		writeErr(c, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "unknown kind in kinds"))
		return
	}
	sess := s.pair.start(req.Kinds, req.AdminUI)
	base := pairBaseURL(c)
	c.JSON(http.StatusOK, model.PairStartResponse{
		SessionID: sess.id,
		Code:      sess.code,
		URL:       base + "/pair?code=" + sess.code,
		ExpiresAt: sess.expiresAt.Unix(),
	})
}

// uiPairStatus: GET /ui-api/pair/status?session=<id> (admin poll).
func (s *Server) uiPairStatus(c *gin.Context) {
	sess := s.pair.byID(c.Query("session"))
	if sess == nil {
		c.JSON(http.StatusOK, model.PairStatusResponse{State: "expired"})
		return
	}
	if sess.consumed {
		resp := model.PairStatusResponse{
			State: "consumed", EnrollDeviceID: sess.enrollID, Label: sess.label}
		for _, dev := range s.cp.ListEnrollDevices() {
			if dev.ID == sess.enrollID {
				resp.Device = dev.Device
				resp.Kinds = dev.Kinds
				resp.AdminUI = dev.AdminUI
				break
			}
		}
		c.JSON(http.StatusOK, resp)
		return
	}
	c.JSON(http.StatusOK, model.PairStatusResponse{State: "pending"})
}

// uiPairCancel: POST /ui-api/pair/cancel (admin) — abandon a session.
func (s *Server) uiPairCancel(c *gin.Context) {
	var req struct {
		SessionID string `json:"session_id"`
	}
	if !bindJSON(c, &req) {
		return
	}
	s.pair.cancel(req.SessionID)
	c.JSON(http.StatusOK, model.PairStatusResponse{State: "expired"})
}

// pairChallenge: GET /ui-api/pair/challenge?code=XXXX (phone, public but
// code-gated + rate-limited) — hand the phone its signing nonce.
func (s *Server) pairChallenge(c *gin.Context) {
	if !pairRateOK(s, c, "pair-challenge", 10, 10) {
		writeErr(c, utils.Newf(http.StatusTooManyRequests, utils.ErrRateLimited, "pairing rate limited"))
		return
	}
	sess := s.pair.byCode(c.Query("code"))
	if sess == nil || sess.consumed {
		writeErr(c, utils.Newf(http.StatusUnauthorized, utils.ErrUnauthorized, "unknown or expired pairing code"))
		return
	}
	c.JSON(http.StatusOK, model.PairChallengeResponse{
		SessionID: sess.id, Nonce: sess.nonce, Kinds: sess.kinds, ExpiresAt: sess.expiresAt.Unix()})
}

// pairEnroll: POST /ui-api/pair/enroll (phone) — verify the Ed25519
// signature over the session nonce, then whitelist the phone's key.
// Steps:
//  1. Resolve the session by code (pending, unexpired).
//  2. Verify signature with the submitted public key (proof of possession).
//  3. CreateEnrollDevice (validates hex/kinds/duplicate credential) and
//     consume the session exactly once.
func (s *Server) pairEnroll(c *gin.Context) {
	if !pairRateOK(s, c, "pair-enroll", 5, 5) {
		writeErr(c, utils.Newf(http.StatusTooManyRequests, utils.ErrRateLimited, "pairing rate limited"))
		return
	}
	var req model.PairEnrollRequest
	if !bindJSON(c, &req) {
		return
	}
	sess := s.pair.byCode(req.Code)
	if sess == nil || sess.consumed || sess.id != req.SessionID {
		writeErr(c, utils.Newf(http.StatusUnauthorized, utils.ErrUnauthorized, "unknown or expired pairing code"))
		return
	}
	pub, err := hex.DecodeString(req.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		writeErr(c, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "public_key must be hex64"))
		return
	}
	sig, err := hex.DecodeString(req.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		writeErr(c, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "signature must be hex128"))
		return
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), pairMessage(sess.nonce, sess.id), sig) {
		writeErr(c, utils.Newf(http.StatusUnauthorized, utils.ErrUnauthorized, "signature verification failed"))
		return
	}
	label := req.Label
	if label == "" {
		label = "paired phone"
	}
	// Re-enroll is idempotent: an already-whitelisted active key returns
	// its existing record instead of creating a duplicate phone identity.
	var rec *model.EnrollDevice
	for _, dev := range s.cp.ListEnrollDevices() {
		if dev.Status == model.StatusActive && strings.EqualFold(dev.PubKey, req.PublicKey) {
			rec = dev
			break
		}
	}
	// Authorized kinds come from the pairing session (chosen by the admin
	// at start); any kinds submitted by the phone are ignored.
	if rec == nil {
		var err error
		rec, err = s.cp.CreateEnrollDeviceFull(label, req.CredentialID, req.PublicKey, sess.kinds, model.EnrollSourcePaired, sess.adminUI, req.Device)
		if err != nil {
			writeErr(c, err)
			return
		}
	} else {
		// Re-enroll applies the admin-chosen session kinds/Admin UI
		// permission to the existing record.
		kindsCopy := append([]string(nil), sess.kinds...)
		adminCopy := sess.adminUI
		if updated, err := s.cp.UpdateEnrollDevice(rec.ID, nil, &kindsCopy, &adminCopy); err == nil {
			rec = updated
		}
	}
	if rec.Device == nil && req.Device != nil {
		// Backfill device metadata on re-enroll when the record predates it.
		if updated, err := s.cp.SetEnrollDeviceInfo(rec.ID, req.Device); err == nil {
			rec = updated
		}
	}
	if !s.pair.consume(sess.id, rec.ID, rec.Label) {
		writeErr(c, utils.Newf(http.StatusUnauthorized, utils.ErrUnauthorized, "pairing session already used"))
		return
	}
	c.JSON(http.StatusCreated, model.PairEnrollResponse{
		EnrollDeviceID: rec.ID, Label: rec.Label, Kinds: rec.Kinds, AdminUI: rec.AdminUI, Device: rec.Device})
}

// phoneLoginMessage is the exact byte string the phone signs to enter
// the Admin UI (shared with pair.js / app.js phone sign-in).
func phoneLoginMessage(nonce, deviceID string) []byte {
	return []byte("pilOt-phone-login:v1:" + nonce + ":" + deviceID)
}

func (s *Server) phoneLoginDevice(id string) *model.EnrollDevice {
	for _, dev := range s.cp.ListEnrollDevices() {
		if dev.ID == id && dev.Status == model.StatusActive && dev.AdminUI {
			return dev
		}
	}
	return nil
}

// phoneLoginChallenge: POST /ui-api/phone-login/challenge (phone) — issue
// a single-use sign-in nonce for an Admin-UI-permitted phone.
func (s *Server) phoneLoginChallenge(c *gin.Context) {
	if !pairRateOK(s, c, "phone-login-challenge", 10, 10) {
		writeErr(c, utils.Newf(http.StatusTooManyRequests, utils.ErrRateLimited, "phone login rate limited"))
		return
	}
	var req model.PhoneLoginChallengeRequest
	if !bindJSON(c, &req) {
		return
	}
	if s.phoneLoginDevice(req.EnrollDeviceID) == nil {
		writeErr(c, utils.Newf(http.StatusForbidden, utils.ErrDeviceNotWhitelisted, "phone is not permitted to access the Admin UI"))
		return
	}
	ch := &phoneLoginChallenge{
		nonce:     hex.EncodeToString(utils.RandBytes(32)),
		expiresAt: time.Now().Add(pairTTL),
	}
	s.pair.mu.Lock()
	s.pair.logins[req.EnrollDeviceID] = ch
	s.pair.mu.Unlock()
	c.JSON(http.StatusOK, model.PhoneLoginChallengeResponse{
		Nonce: ch.nonce, ExpiresAt: ch.expiresAt.Unix()})
}

// phoneLogin: POST /ui-api/phone-login (phone) — verify the signature over
// the challenge nonce and issue the signed UI session cookie.
func (s *Server) phoneLogin(c *gin.Context) {
	if !pairRateOK(s, c, "phone-login", 5, 5) {
		writeErr(c, utils.Newf(http.StatusTooManyRequests, utils.ErrRateLimited, "phone login rate limited"))
		return
	}
	var req model.PhoneLoginRequest
	if !bindJSON(c, &req) {
		return
	}
	dev := s.phoneLoginDevice(req.EnrollDeviceID)
	if dev == nil {
		writeErr(c, utils.Newf(http.StatusForbidden, utils.ErrDeviceNotWhitelisted, "phone is not permitted to access the Admin UI"))
		return
	}
	s.pair.mu.Lock()
	ch := s.pair.logins[req.EnrollDeviceID]
	delete(s.pair.logins, req.EnrollDeviceID) // single-use
	s.pair.mu.Unlock()
	if ch == nil || time.Now().After(ch.expiresAt) {
		writeErr(c, utils.Newf(http.StatusUnauthorized, utils.ErrUnauthorized, "unknown or expired sign-in challenge"))
		return
	}
	pub, err1 := hex.DecodeString(dev.PubKey)
	sig, err2 := hex.DecodeString(req.Signature)
	if err1 != nil || err2 != nil || len(pub) != ed25519.PublicKeySize ||
		!ed25519.Verify(ed25519.PublicKey(pub), phoneLoginMessage(ch.nonce, dev.ID), sig) {
		writeErr(c, utils.Newf(http.StatusUnauthorized, utils.ErrUnauthorized, "signature verification failed"))
		return
	}
	s.setSessionCookie(c, s.uiNewSessionToken(), int(uiSessionTTL.Seconds()))
	c.JSON(http.StatusOK, model.UISessionResponse{Authenticated: true, Info: s.uiInfo()})
}

// uiPhoneQR: GET /ui-api/phone-qr[?device=<id>] (admin) — the scan-to-open
// URL for the phone webapp. Without a device it is the shared dashboard
// link: the QR carries no identity or secret (the phone proves who it is
// afterwards by signing), so every enrolled phone can share the same QR.
// With ?device=<id> the link additionally names that phone (the webapp
// then checks it against the browser's enrolled identity).
func (s *Server) uiPhoneQR(c *gin.Context) {
	id := c.Query("device")
	if id == "" {
		c.JSON(http.StatusOK, model.PhoneQRResponse{
			URL: pairBaseURL(c) + "/pair",
		})
		return
	}
	var dev *model.EnrollDevice
	for _, d := range s.cp.ListEnrollDevices() {
		if d.ID == id {
			dev = d
			break
		}
	}
	if dev == nil {
		writeErr(c, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "enrollment device not found"))
		return
	}
	c.JSON(http.StatusOK, model.PhoneQRResponse{
		URL:      pairBaseURL(c) + "/pair?device=" + dev.ID,
		DeviceID: dev.ID,
		Label:    dev.Label,
	})
}

func (s *Server) activeEnrollDevice(id string) *model.EnrollDevice {
	for _, dev := range s.cp.ListEnrollDevices() {
		if dev.ID == id && dev.Status == model.StatusActive {
			return dev
		}
	}
	return nil
}

func phoneDataMessage(nonce, deviceID string) []byte {
	return []byte("pilOt-phone-data:v1:" + nonce + ":" + deviceID)
}

// phoneDataChallenge: POST /ui-api/phone-data/challenge (phone) — issue a
// single-use nonce for reading the phone's own record (any active phone).
func (s *Server) phoneDataChallenge(c *gin.Context) {
	if !pairRateOK(s, c, "phone-data-challenge", 10, 10) {
		writeErr(c, utils.Newf(http.StatusTooManyRequests, utils.ErrRateLimited, "phone data rate limited"))
		return
	}
	var req model.PhoneLoginChallengeRequest
	if !bindJSON(c, &req) {
		return
	}
	if s.activeEnrollDevice(req.EnrollDeviceID) == nil {
		writeErr(c, utils.Newf(http.StatusForbidden, utils.ErrDeviceNotWhitelisted, "enrollment device not active"))
		return
	}
	ch := &phoneLoginChallenge{
		nonce:     hex.EncodeToString(utils.RandBytes(32)),
		expiresAt: time.Now().Add(pairTTL),
	}
	s.pair.mu.Lock()
	s.pair.datas[req.EnrollDeviceID] = ch
	s.pair.mu.Unlock()
	c.JSON(http.StatusOK, model.PhoneLoginChallengeResponse{
		Nonce: ch.nonce, ExpiresAt: ch.expiresAt.Unix()})
}

// phoneData: POST /ui-api/phone-data (phone) — verify the signature over
// the data challenge and return the phone's own enrollment record.
func (s *Server) phoneData(c *gin.Context) {
	if !pairRateOK(s, c, "phone-data", 10, 10) {
		writeErr(c, utils.Newf(http.StatusTooManyRequests, utils.ErrRateLimited, "phone data rate limited"))
		return
	}
	var req model.PhoneDataRequest
	if !bindJSON(c, &req) {
		return
	}
	dev := s.activeEnrollDevice(req.EnrollDeviceID)
	if dev == nil {
		writeErr(c, utils.Newf(http.StatusForbidden, utils.ErrDeviceNotWhitelisted, "enrollment device not active"))
		return
	}
	s.pair.mu.Lock()
	ch := s.pair.datas[req.EnrollDeviceID]
	delete(s.pair.datas, req.EnrollDeviceID) // single-use
	s.pair.mu.Unlock()
	if ch == nil || time.Now().After(ch.expiresAt) {
		writeErr(c, utils.Newf(http.StatusUnauthorized, utils.ErrUnauthorized, "unknown or expired data challenge"))
		return
	}
	pub, err1 := hex.DecodeString(dev.PubKey)
	sig, err2 := hex.DecodeString(req.Signature)
	if err1 != nil || err2 != nil || len(pub) != ed25519.PublicKeySize ||
		!ed25519.Verify(ed25519.PublicKey(pub), phoneDataMessage(ch.nonce, dev.ID), sig) {
		writeErr(c, utils.Newf(http.StatusUnauthorized, utils.ErrUnauthorized, "signature verification failed"))
		return
	}
	c.JSON(http.StatusOK, dev)
}

// pairPage serves the standalone phone page at GET /pair.
func pairPage(c *gin.Context) {
	adminui.PairHandler().ServeHTTP(c.Writer, c.Request)
}
