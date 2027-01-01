// Per-key token-bucket rate limiter (docs/09 Errors & limits).
// Buckets are requirements; the rates are configurable defaults.
package ratelimit

import (
	"sync"
	"time"
)

type RateLimiter struct {
	mu sync.Mutex
	b  map[string]struct {
		tokens float64
		last   time.Time
	}
}

func NewRateLimiter() *RateLimiter {
	return &RateLimiter{b: map[string]struct {
		tokens float64
		last   time.Time
	}{}}
}

func (r *RateLimiter) Allow(key string, burst float64, perS float64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	e, ok := r.b[key]
	if !ok {
		e.tokens = burst
		e.last = now
	}
	e.tokens += now.Sub(e.last).Seconds() * perS
	if e.tokens > burst {
		e.tokens = burst
	}
	if e.tokens < 1 {
		e.last = now
		r.b[key] = e
		return false
	}
	e.tokens--
	e.last = now
	r.b[key] = e
	return true
}
