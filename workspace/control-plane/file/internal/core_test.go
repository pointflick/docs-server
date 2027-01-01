package controlplane_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"net/http"
	"testing"

	controlplane "github.com/pointflick/control-plane/internal"
	cryptoutil "github.com/pointflick/control-plane/internal/crypto"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/ratelimit"
	"github.com/pointflick/control-plane/internal/utils"
)

func TestDigestAndTagDeterministic(t *testing.T) {
	pub := bytes.Repeat([]byte{0xAB}, 32)
	d1 := cryptoutil.EnrollmentDigest(model.KindRx, 7, "Hallway rx", []string{model.ScopeIRReport}, pub)
	d2 := cryptoutil.EnrollmentDigest(model.KindRx, 7, "Hallway rx", []string{model.ScopeIRReport}, pub)
	if !bytes.Equal(d1, d2) || len(d1) != 32 {
		t.Fatal("enrollment digest not deterministic/32B")
	}
	if bytes.Equal(d1, cryptoutil.EnrollmentDigest(model.KindRx, 8, "Hallway rx", []string{model.ScopeIRReport}, pub)) {
		t.Fatal("digest must bind the id")
	}
	irKey := bytes.Repeat([]byte{0x42}, 32)
	sk := cryptoutil.SessionKey(irKey, "ses_0123456789abcdef")
	if len(sk) != 32 {
		t.Fatalf("session key len=%d", len(sk))
	}
	tag := cryptoutil.CommandTag(sk, "ses_0123456789abcdef", 1, 3, nil)
	if len(tag) != 16 {
		t.Fatalf("tag len=%d want 16", len(tag))
	}
	if bytes.Equal(tag, cryptoutil.CommandTag(sk, "ses_0123456789abcdef", 2, 3, nil)) {
		t.Fatal("tag must bind seq")
	}
	_ = hex.EncodeToString(d1)
}

func TestRateLimiter(t *testing.T) {
	rl := ratelimit.NewRateLimiter()
	first, second := rl.Allow("k", 2, 0), rl.Allow("k", 2, 0)
	if !first || !second {
		t.Fatal("burst 2 should allow 2")
	}
	if rl.Allow("k", 2, 0) {
		t.Fatal("burst exhausted should deny")
	}
	if !rl.Allow("other", 2, 0) {
		t.Fatal("separate key should allow")
	}
}

func TestEnrollChallengeWhitelist(t *testing.T) {
	c := controlplane.NewControlPlane("admin", make([]byte, 32), nil)
	_, err := c.EnrollChallenge("edv_missing", model.KindRx, hex.EncodeToString(bytes.Repeat([]byte{1}, 32)))
	if err == nil {
		t.Fatal("unknown device must be rejected")
	}
	if !errors.Is(err, utils.ErrDeviceNotWhitelisted) {
		t.Fatalf("want errors.Is ErrDeviceNotWhitelisted, got %v", err)
	}
	var ce *utils.Error
	if !errors.As(err, &ce) || ce.Status != http.StatusForbidden {
		t.Fatalf("want status 403 via errors.As, got %v", err)
	}
}
