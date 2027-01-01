// Package middleware contains the HTTP gin middleware for admin auth,
// approved enrollment-device/workload identity checks, and per-route
// token-bucket rate limiting (docs/09 Errors & limits, docs/12).
package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

// Directory is the identity lookup seam the middleware needs from the
// control-plane core (implemented by *controlplane.ControlPlane).
type Directory interface {
	EnrollDeviceActive(id string) bool
	WorkloadActive(kind string, id int) bool
}

const (
	ctxWorkloadID   = "middleware.workload_id"
	ctxEnrollDevice = "middleware.enroll_device_id"
)

// abortError writes the standard JSON error and stops the chain.
func abortError(c *gin.Context, status int, sentinel error, msg string) {
	slog.Warn("request denied", "status", status, "code", sentinel.Error(), "err", msg)
	c.AbortWithStatusJSON(status, model.ErrorResponse{
		Error: sentinel.Error(), Message: msg,
	})
}

// readBody reads (up to utils.MaxBodyBytes) and restores the request
// body so downstream bindJSON sees the same bytes.
func readBody(c *gin.Context) ([]byte, bool) {
	if c.Request.Body == nil || c.Request.ContentLength > utils.MaxBodyBytes {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, utils.MaxBodyBytes+1))
	if err != nil || len(data) == 0 || len(data) > utils.MaxBodyBytes {
		return nil, false
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(data))
	return data, true
}

// envelopeDeviceID pulls enroll_device_id from the JSON payload.
// parsed=false means the body is unreadable/malformed (leave the 400 to
// the handler); a valid payload with no device id returns ("", true).
func envelopeDeviceID(c *gin.Context) (id string, parsed bool) {
	data, ok := readBody(c)
	if !ok {
		return "", false
	}
	var req struct {
		EnrollDeviceID string `json:"enroll_device_id"`
	}
	if json.Unmarshal(data, &req) != nil {
		return "", false
	}
	return req.EnrollDeviceID, true
}

// RxSelectIdentity mirrors the rx select handler's identity precedence:
// body rx_id, overridden by an X-Rx-Id header when present. parsed=false
// means malformed/oversized body; the handler returns the 400.
func RxSelectIdentity(c *gin.Context) (rxID int, parsed bool) {
	data, ok := readBody(c)
	if !ok {
		return 0, false
	}
	var req model.RxSelectRequest
	if json.Unmarshal(data, &req) != nil {
		return 0, false
	}
	if req.RxID != nil {
		rxID = *req.RxID
	}
	if h := c.GetHeader("X-Rx-Id"); h != "" {
		rxID, _ = strconv.Atoi(h)
	}
	return rxID, true
}

// WorkloadIDFunc extracts a workload identity from the request.
type WorkloadIDFunc func(*gin.Context) (id int, parsed bool)

// EnrollDeviceID returns the active enrollment device id authenticated
// by EnrollDeviceRequired.
func EnrollDeviceID(c *gin.Context) string {
	if v, ok := c.Get(ctxEnrollDevice); ok {
		if id, ok := v.(string); ok {
			return id
		}
	}
	return ""
}

// WorkloadID returns the workload id authenticated by WorkloadAuth.
func WorkloadID(c *gin.Context) int {
	if v, ok := c.Get(ctxWorkloadID); ok {
		if id, ok := v.(int); ok {
			return id
		}
	}
	return 0
}

// WorkloadAuth authenticates a request by workload identity. extract
// returns parsed=false for malformed input so the handler can emit its
// 400; otherwise the workload must exist and be active.
func WorkloadAuth(dir Directory, kind string, extract WorkloadIDFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, parsed := extract(c)
		if !parsed {
			c.Next()
			return
		}
		if id == 0 || !dir.WorkloadActive(kind, id) {
			abortError(c, http.StatusUnauthorized, utils.ErrUnauthorized,
				"unknown "+kind+" identity")
			return
		}
		c.Set(ctxWorkloadID, id)
		c.Next()
	}
}

// adminOK checks X-Admin-Token or Authorization: Bearer <token> in
// constant time.
func adminOK(adminToken string, r *http.Request) bool {
	tok := r.Header.Get("X-Admin-Token")
	if a := r.Header.Get("Authorization"); hasBearer(a) {
		tok = a[7:]
	}
	return subtleEqual(tok, adminToken)
}

// AdminRequired gates a route behind the admin bearer token.
func AdminRequired(adminToken string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !adminOK(adminToken, c.Request) {
			abortError(c, http.StatusUnauthorized, utils.ErrUnauthorized, "admin auth required")
			return
		}
		c.Next()
	}
}

// TokenOK reports whether r carries the admin token (header/Bearer).
func TokenOK(adminToken string, r *http.Request) bool { return adminOK(adminToken, r) }

// HasVerifiedClientCert reports whether the TLS handshake presented a
// client certificate that verified against the configured ClientCAs.
func HasVerifiedClientCert(r *http.Request) bool {
	return r.TLS != nil && len(r.TLS.VerifiedChains) > 0
}

// AdminAuth gates a route behind either the admin bearer token or a
// verified mTLS client certificate (admin-ui process identity).
func AdminAuth(adminToken string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if HasVerifiedClientCert(c.Request) || adminOK(adminToken, c.Request) {
			c.Next()
			return
		}
		abortError(c, http.StatusUnauthorized, utils.ErrUnauthorized, "admin auth required")
	}
}

// EnrollDeviceRequired gates enrollment routes on an approved, active
// enrollment device id from the JSON payload. Malformed bodies pass
// through so bindJSON returns 400; unknown/inactive devices abort 403.
func EnrollDeviceRequired(dir Directory) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, parsed := envelopeDeviceID(c)
		if !parsed {
			c.Next()
			return
		}
		if id == "" || !dir.EnrollDeviceActive(id) {
			abortError(c, http.StatusForbidden, utils.ErrDeviceNotWhitelisted,
				"enrollment device not whitelisted")
			return
		}
		c.Set(ctxEnrollDevice, id)
		c.Next()
	}
}
