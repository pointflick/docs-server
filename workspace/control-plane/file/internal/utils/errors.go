// Typed API errors: HTTP status + stable error code (docs/09 Errors &
// limits), wrapped around sentinel errors so callers and tests compare
// with errors.Is(err, utils.ErrProofInvalid) instead of type assertions
// or string matching. Constructors take the sentinel; transport reads
// Status/Code/Message via errors.As.
package utils

import (
	"errors"
	"fmt"
	"net/http"
)

// Sentinel errors (wire codes are their Error() strings).
var (
	ErrBadRequest           = errors.New("bad_request")
	ErrNotFound             = errors.New("not_found")
	ErrUnauthorized         = errors.New("unauthorized")
	ErrProofInvalid         = errors.New("proof_invalid")
	ErrDeviceNotWhitelisted = errors.New("device_not_whitelisted")
	ErrKindNotAuthorized    = errors.New("kind_not_authorized")
	ErrIDTaken              = errors.New("id_taken")
	ErrRateLimited          = errors.New("rate_limited")
	ErrIdentityRevoked      = errors.New("identity_revoked")
	ErrEnrollmentClosed     = errors.New("enrollment_closed")
	ErrEnrollmentExpired    = errors.New("enrollment_expired")
	ErrInternal             = errors.New("internal")
	ErrBadFrame             = errors.New("bad_frame")
)

// All sentinels, for code->sentinel mapping (client errors, metrics).
var AllErrSentinels = []error{
	ErrBadRequest, ErrNotFound, ErrUnauthorized, ErrProofInvalid,
	ErrDeviceNotWhitelisted, ErrKindNotAuthorized, ErrIDTaken,
	ErrRateLimited, ErrIdentityRevoked, ErrEnrollmentClosed,
	ErrEnrollmentExpired, ErrInternal, ErrBadFrame,
}

// ErrByCode maps a wire code back to its sentinel (nil if unknown).
// Used by the client package to wrap server error codes.
func ErrByCode(code string) error {
	for _, s := range AllErrSentinels {
		if s.Error() == code {
			return s
		}
	}
	return nil
}

// StatusFor returns the canonical HTTP status for a sentinel
// (single mapping point; constructors usually pass it explicitly via
// the http.Status* constants at call sites).
func StatusFor(sentinel error) int {
	switch sentinel {
	case ErrBadRequest:
		return http.StatusBadRequest
	case ErrNotFound:
		return http.StatusNotFound
	case ErrUnauthorized:
		return http.StatusUnauthorized
	case ErrProofInvalid, ErrDeviceNotWhitelisted, ErrKindNotAuthorized, ErrIdentityRevoked:
		return http.StatusForbidden
	case ErrIDTaken, ErrEnrollmentClosed:
		return http.StatusConflict
	case ErrEnrollmentExpired:
		return http.StatusGone
	case ErrRateLimited:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

// Error is the wire-ready API error: HTTP status, stable code, human
// message, plus the wrapped sentinel for errors.Is comparisons.
type Error struct {
	Status  int
	Code    string
	Message string
	Err     error // sentinel (see Err* vars); accessed via Unwrap
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Unwrap returns the sentinel so errors.Is(err, utils.ErrX) works.
func (e *Error) Unwrap() error { return e.Err }

// Newf builds an *Error wrapping sentinel with a formatted message.
// Status is typically the matching net/http constant, e.g.
// Newf(http.StatusForbidden, ErrProofInvalid, "...").
func Newf(status int, sentinel error, format string, args ...any) *Error {
	msg := fmt.Sprintf(format, args...)
	return &Error{Status: status, Code: sentinel.Error(), Message: msg, Err: sentinel}
}

// Wrap is intentionally NOT provided here: use github.com/pkg/errors
// Wrap(err, message) at layer boundaries (standardized project-wide,
// see AGENTS.md). Sentinels above stay stdlib errors.New so
// errors.Is/As work across both.
