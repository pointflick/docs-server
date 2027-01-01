package controlplane_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pointflick/control-plane/client"
	controlplane "github.com/pointflick/control-plane/internal"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

func TestHTTPRateLimitEnrollChallenge(t *testing.T) {
	core := controlplane.NewControlPlane(testAdmin, make([]byte, 32), nil)
	srv := httptest.NewServer(controlplane.NewServer(core))
	defer srv.Close()
	api := client.New(srv.URL, "")

	priv := mustKey(t)
	phoneRec, err := core.CreateEnrollDevice("rate-limit phone", "cred-rl",
		hex.EncodeToString(priv.Public().(ed25519.PublicKey)), nil)
	if err != nil {
		t.Fatal(err)
	}
	digest := repeatedHex("11", 32)
	req := model.EnrollChallengeRequest{
		EnrollDeviceID:   phoneRec.ID,
		Kind:             model.KindRx,
		SubmissionDigest: digest,
	}

	// Step 1: burst of 20 challenges passes.
	for i := 0; i < 20; i++ {
		if _, err := api.EnrollChallenge(req); err != nil {
			t.Fatalf("challenge %d: %v", i+1, err)
		}
	}
	t.Log("step 1: 20 challenges accepted")

	// Step 2: 21st challenge is 429 rate_limited with Retry-After.
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(srv.URL+"/v1/enroll/challenge", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("21st challenge: status %d want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("429 missing Retry-After header")
	}
	var er model.ErrorResponse
	if err := json.NewDecoder(resp.Body).Decode(&er); err != nil {
		t.Fatal(err)
	}
	if er.Error != utils.ErrRateLimited.Error() {
		t.Fatalf("error code %q want %q", er.Error, utils.ErrRateLimited.Error())
	}
	t.Logf("step 2: 21st challenge rate limited (Retry-After=%s)", resp.Header.Get("Retry-After"))

	// Step 3: unknown enrollment-device ids skip the bucket (403 auth wins).
	for i := 0; i < 25; i++ {
		_, err := api.EnrollChallenge(model.EnrollChallengeRequest{
			EnrollDeviceID:   "edv_unknown",
			Kind:             model.KindRx,
			SubmissionDigest: digest,
		})
		if !errors.Is(err, utils.ErrDeviceNotWhitelisted) {
			t.Fatalf("unknown device call %d: want ErrDeviceNotWhitelisted, got %v", i+1, err)
		}
	}
	t.Log("step 3: unknown device never consumes a bucket (403 each time)")
}

func TestHTTPRateLimitRxSelect(t *testing.T) {
	core := controlplane.NewControlPlane(testAdmin, make([]byte, 32), nil)
	srv := httptest.NewServer(controlplane.NewServer(core))
	defer srv.Close()
	base := srv.URL
	phone := NewPhone(t, base, testAdmin, "rx-select rate phone")
	_, rx := enrollNode(t, phone, model.KindRx, "rate-limit rx", nil)
	rxID := rx.WorkloadID
	api := client.New(base, "")

	// Burst 40 passes through the bucket to BeginSelect (unknown ir denied).
	for i := 0; i < 40; i++ {
		if _, err := api.RxSelect(model.RxSelectRequest{
			IRID: "0000000000000000",
			RxID: &rxID,
		}); err != nil {
			t.Fatalf("rx select %d: %v", i+1, err)
		}
	}
	t.Log("step 1: 40 rx selects accepted")

	if _, err := api.RxSelect(model.RxSelectRequest{
		IRID: "0000000000000000",
		RxID: &rxID,
	}); !errors.Is(err, utils.ErrRateLimited) {
		t.Fatalf("41st rx select: want ErrRateLimited, got %v", err)
	}
	t.Log("step 2: 41st rx select rate limited")
}
