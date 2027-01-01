package middleware

import (
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/ratelimit"
	"github.com/pointflick/control-plane/internal/utils"
)

// Configurable default HTTP token buckets (docs/09 Errors & limits).
const (
	rateEnrollChallengeBurst = 20
	rateEnrollChallengePerS  = 20.0 / 60
	rateEnrollSubmitBurst    = 10
	rateEnrollSubmitPerS     = 10.0 / 60
	rateIRSelectBurst        = 40
	rateIRSelectPerS         = 20
)

// RateLimit applies the matched route's per-identity token bucket before
// the handler. Routes with no bucket, or whose identity is missing or
// unauthorized, pass through so auth/handlers return the authoritative
// 400/401/403.
func RateLimit(limiter *ratelimit.RateLimiter, dir Directory) gin.HandlerFunc {
	return func(c *gin.Context) {
		key, burst, perS, msg, ok := httpRateLimitFor(c, dir)
		if !ok {
			c.Next()
			return
		}
		if !limiter.Allow(key, burst, perS) {
			c.Header("Retry-After", strconv.Itoa(retryAfterSeconds(perS)))
			abortError(c, http.StatusTooManyRequests, utils.ErrRateLimited, msg)
			return
		}
		c.Next()
	}
}

func retryAfterSeconds(perS float64) int {
	if perS <= 0 {
		return 1
	}
	secs := int(math.Ceil(1 / perS))
	if secs < 1 {
		return 1
	}
	return secs
}

func httpRateLimitFor(c *gin.Context, dir Directory) (key string, burst, perS float64, msg string, ok bool) {
	switch c.FullPath() {
	case "/v1/enroll/challenge":
		id, parsed := envelopeDeviceID(c)
		if !parsed || id == "" || !dir.EnrollDeviceActive(id) {
			return "", 0, 0, "", false
		}
		return "enroll-challenge:" + id + ":" + RemoteIP(c.Request),
			rateEnrollChallengeBurst, rateEnrollChallengePerS, "enroll challenge rate limited", true
	case "/v1/enroll":
		id, parsed := envelopeDeviceID(c)
		if !parsed || id == "" || !dir.EnrollDeviceActive(id) {
			return "", 0, 0, "", false
		}
		return "enroll:" + id + ":" + RemoteIP(c.Request),
			rateEnrollSubmitBurst, rateEnrollSubmitPerS, "enroll rate limited", true
	case "/v1/rx/select":
		rxID, parsed := RxSelectIdentity(c)
		if !parsed || rxID == 0 || !dir.WorkloadActive(model.KindRx, rxID) {
			return "", 0, 0, "", false
		}
		return "ir:" + strconv.Itoa(rxID),
			rateIRSelectBurst, rateIRSelectPerS, "rx select rate limited", true
	default:
		return "", 0, 0, "", false
	}
}
