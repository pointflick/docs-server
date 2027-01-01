package middleware

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"
)

func subtleEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func hasBearer(a string) bool {
	return strings.HasPrefix(strings.ToLower(a), "bearer ")
}

// RemoteIP returns the peer host without the port (rate-limit bucket
// source component).
func RemoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
