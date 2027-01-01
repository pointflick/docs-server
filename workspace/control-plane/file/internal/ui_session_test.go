package controlplane_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	controlplane "github.com/pointflick/control-plane/internal"
	"github.com/pointflick/control-plane/internal/model"
)

// TestUISessionSurvivesRestart: UI session cookies are signed stateless
// tokens keyed from the persisted issuer seed, so a login on one process
// instance stays valid after a restart with the same seed; tampered and
// expired tokens are rejected, and logout revokes in-process.
func TestUISessionSurvivesRestart(t *testing.T) {
	seed := make([]byte, 32)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	newCore := func() *controlplane.ControlPlane {
		return controlplane.NewControlPlane(testAdmin, seed, nil)
	}
	srv1 := httptest.NewServer(controlplane.NewServer(newCore()))
	defer srv1.Close()

	// Step 1: login on instance 1 and capture the session cookie.
	login := func(base string) string {
		t.Helper()
		data, _ := json.Marshal(model.UILoginRequest{Token: testAdmin})
		resp, err := http.Post(base+"/ui-api/login", "application/json", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("login: %d", resp.StatusCode)
		}
		for _, ck := range resp.Cookies() {
			if ck.Name == "pilOt_admin_session" {
				if !ck.HttpOnly {
					t.Fatal("session cookie must be httpOnly")
				}
				return ck.Value
			}
		}
		t.Fatal("no session cookie set")
		return ""
	}
	sessionAuthed := func(base, cookie string) bool {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, base+"/ui-api/session", nil)
		if err != nil {
			t.Fatal(err)
		}
		if cookie != "" {
			req.Header.Set("Cookie", "pilOt_admin_session="+cookie)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out model.UISessionResponse
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out.Authenticated
	}

	token := login(srv1.URL)
	if !sessionAuthed(srv1.URL, token) {
		t.Fatal("step 1: fresh cookie not authenticated")
	}
	t.Log("step 1: signed session cookie issued (httpOnly)")

	// Step 2: a fresh process with the same issuer seed accepts it.
	srv2 := httptest.NewServer(controlplane.NewServer(newCore()))
	defer srv2.Close()
	if !sessionAuthed(srv2.URL, token) {
		t.Fatal("step 2: cookie rejected after restart with same seed")
	}
	// Tampered signature (flip a hex digit).
	tampered := token[:len(token)-1] + "0"
	if strings.HasSuffix(token, "0") {
		tampered = token[:len(token)-1] + "1"
	}
	if sessionAuthed(srv2.URL, tampered) {
		t.Fatal("step 2: tampered token accepted")
	}
	if sessionAuthed(srv2.URL, "") {
		t.Fatal("step 2: empty cookie accepted")
	}
	t.Log("step 2: cookie survives restart; tampered/empty rejected")

	// Step 3: an expired-but-correctly-signed token is rejected.
	keyH := hmac.New(sha256.New, append([]byte("pilOt-ui-session:v1:"), seed...))
	signKey := keyH.Sum(nil)
	payload := fmt.Sprintf("%d.%s", time.Now().Add(-time.Hour).Unix(),
		hex.EncodeToString(bytes.Repeat([]byte{0x07}, 16)))
	mac := hmac.New(sha256.New, signKey)
	mac.Write([]byte(payload))
	expired := payload + "." + hex.EncodeToString(mac.Sum(nil))
	if sessionAuthed(srv2.URL, expired) {
		t.Fatal("step 3: expired token accepted")
	}
	t.Log("step 3: expired signed token rejected")

	// Step 3b: the session cookie alone (no Bearer) opens /v1/admin routes,
	// including the enrollment-device PATCH.
	preq, _ := http.NewRequest(http.MethodGet, srv2.URL+"/v1/admin/enroll-devices", nil)
	preq.Header.Set("Cookie", "pilOt_admin_session="+token)
	presp, err := http.DefaultClient.Do(preq)
	if err != nil {
		t.Fatal(err)
	}
	_ = presp.Body.Close()
	if presp.StatusCode != http.StatusOK {
		t.Fatalf("step 3b: cookie-only admin API: %d want 200", presp.StatusCode)
	}
	t.Log("step 3b: UI session cookie alone authorizes /v1/admin")

	// Step 4: logout revokes the nonce in-process.
	req, _ := http.NewRequest(http.MethodPost, srv2.URL+"/ui-api/logout", strings.NewReader("{}"))
	req.Header.Set("Cookie", "pilOt_admin_session="+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	if sessionAuthed(srv2.URL, token) {
		t.Fatal("step 4: logged-out token still accepted")
	}
	t.Log("step 4: logout revokes the session token")
}
