// Small shared helpers: randomness, time, and formatting.
package utils

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// MaxBodyBytes caps JSON/HTTP request bodies (64 KiB).
const MaxBodyBytes = 64 << 10

func mustRand(b []byte) {
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
}

func RandBytes(n int) []byte {
	b := make([]byte, n)
	mustRand(b)
	return b
}

func RandHex(prefix string, nbytes int) string {
	return prefix + "_" + hex.EncodeToString(RandBytes(nbytes))
}

// Now returns the current unix time in seconds.
func Now() int64 { return time.Now().Unix() }

// Itoa renders a small non-negative int (HTTP status codes) without strconv.
func Itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
