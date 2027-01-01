package controlplane_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	controlplane "github.com/pointflick/control-plane/internal"
	cryptoutil "github.com/pointflick/control-plane/internal/crypto"
	"github.com/pointflick/control-plane/internal/model"
)

// TestPhonePairingFlow drives the scan-and-sign enrollment: admin starts a
// pairing session, the phone fetches the challenge by code, signs the
// nonce with its private key, and the server whitelists its public key
// only after verifying the signature. Replays and bad signatures fail.
func TestPhonePairingFlow(t *testing.T) {
	core := controlplane.NewControlPlane(testAdmin, make([]byte, 32), nil)
	ts := httptest.NewServer(controlplane.NewServer(core))
	defer ts.Close()

	call := func(method, path, token string, body any) (int, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			data, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rdr = bytes.NewReader(data)
		}
		req, err := http.NewRequest(method, ts.URL+path, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, data
	}

	// Step 1: phone page is served publicly; start is admin-gated.
	if st, body := call(http.MethodGet, "/pair", "", nil); st != http.StatusOK ||
		!strings.Contains(string(body), "Enroll this phone") {
		t.Fatalf("GET /pair: %d %q", st, string(body)[:120])
	}
	if st, _ := call(http.MethodPost, "/ui-api/pair/start", "", map[string]any{}); st != http.StatusUnauthorized {
		t.Fatalf("pair/start without token: %d want 401", st)
	}
	t.Log("step 1: phone page public, pair/start admin-gated")

	// Step 2: admin starts a session -> code + pair URL.
	st, body := call(http.MethodPost, "/ui-api/pair/start", testAdmin, model.PairStartRequest{Kinds: []string{model.KindRing}, AdminUI: true})
	if st != http.StatusOK {
		t.Fatalf("pair/start: %d %s", st, body)
	}
	var start model.PairStartResponse
	if err := json.Unmarshal(body, &start); err != nil {
		t.Fatal(err)
	}
	if start.SessionID == "" || len(start.Code) != 8 || !strings.Contains(start.URL, "/pair?code="+start.Code) {
		t.Fatalf("pair/start response: %+v", start)
	}
	t.Logf("step 2: session=%s code=%s url=%s", start.SessionID, start.Code, start.URL)

	// Step 3: phone challenge by code; wrong code rejected.
	if st, _ := call(http.MethodGet, "/ui-api/pair/challenge?code=ZZZZZZZZ", "", nil); st != http.StatusUnauthorized {
		t.Fatalf("challenge wrong code: %d want 401", st)
	}
	st, body = call(http.MethodGet, "/ui-api/pair/challenge?code="+start.Code, "", nil)
	if st != http.StatusOK {
		t.Fatalf("challenge: %d %s", st, body)
	}
	var ch model.PairChallengeResponse
	if err := json.Unmarshal(body, &ch); err != nil {
		t.Fatal(err)
	}
	if ch.SessionID != start.SessionID || ch.Nonce == "" {
		t.Fatalf("challenge response: %+v", ch)
	}
	// Wire format: the phone signs this exact domain-separated message.
	msg := []byte("pilOt-phone-pair:v1:" + ch.Nonce + ":" + ch.SessionID)

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enrollReq := func(signer ed25519.PrivateKey) model.PairEnrollRequest {
		return model.PairEnrollRequest{
			SessionID:    ch.SessionID,
			Code:         start.Code,
			Label:        "paired test phone",
			CredentialID: hex.EncodeToString(bytes.Repeat([]byte{0xab}, 16)),
			PublicKey:    hex.EncodeToString(pub),
			Kinds:        []string{model.KindRing, model.KindDevice},
			Device: &model.DeviceInfo{
				Model:    "Pixel 8",
				OS:       "Android 15",
				Browser:  "Chrome 131",
				Locale:   "en-SG",
				Timezone: "Asia/Singapore",
			},
			Signature: hex.EncodeToString(ed25519.Sign(signer, msg)),
		}
	}

	// Step 4: signature from the wrong key is rejected, session stays pending.
	_, wrongPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if st, body := call(http.MethodPost, "/ui-api/pair/enroll", "", enrollReq(wrongPriv)); st != http.StatusUnauthorized {
		t.Fatalf("enroll bad signature: %d %s want 401", st, body)
	}
	st, body = call(http.MethodPost, "/ui-api/pair/enroll", "", enrollReq(priv))
	if st != http.StatusCreated {
		t.Fatalf("enroll: %d %s", st, body)
	}
	var enrolled model.PairEnrollResponse
	if err := json.Unmarshal(body, &enrolled); err != nil {
		t.Fatal(err)
	}
	if enrolled.EnrollDeviceID == "" {
		t.Fatalf("enroll response: %+v", enrolled)
	}
	if enrolled.Device == nil || enrolled.Device.Model != "Pixel 8" || enrolled.Device.OS != "Android 15" {
		t.Fatalf("enroll device info: %+v", enrolled.Device)
	}
	t.Logf("step 4: bad signature rejected; enrolled phone %s", enrolled.EnrollDeviceID)

	// Step 5: status poll shows consumed; replaying the enrollment fails.
	st, body = call(http.MethodGet, "/ui-api/pair/status?session="+start.SessionID, testAdmin, nil)
	if st != http.StatusOK {
		t.Fatalf("pair/status: %d", st)
	}
	var status model.PairStatusResponse
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatal(err)
	}
	if status.State != "consumed" || status.EnrollDeviceID != enrolled.EnrollDeviceID {
		t.Fatalf("pair/status: %+v", status)
	}
	if status.Device == nil || status.Device.Model != "Pixel 8" {
		t.Fatalf("pair/status device info: %+v", status.Device)
	}
	if st, _ := call(http.MethodPost, "/ui-api/pair/enroll", "", enrollReq(priv)); st != http.StatusUnauthorized {
		t.Fatalf("enroll replay: %d want 401", st)
	}
	if st, _ := call(http.MethodGet, "/ui-api/pair/challenge?code="+start.Code, "", nil); st != http.StatusUnauthorized {
		t.Fatalf("challenge after consume: %d want 401", st)
	}
	t.Log("step 5: session consumed exactly once; replay and re-challenge rejected")

	// Step 6: re-enroll with a fresh session + same key is idempotent.
	st, body = call(http.MethodPost, "/ui-api/pair/start", testAdmin, model.PairStartRequest{Kinds: []string{model.KindRing}, AdminUI: true})
	if st != http.StatusOK {
		t.Fatalf("pair/start #2: %d", st)
	}
	var start2 model.PairStartResponse
	if err := json.Unmarshal(body, &start2); err != nil {
		t.Fatal(err)
	}
	st, body = call(http.MethodGet, "/ui-api/pair/challenge?code="+start2.Code, "", nil)
	if st != http.StatusOK {
		t.Fatalf("challenge #2: %d %s", st, body)
	}
	var ch2 model.PairChallengeResponse
	if err := json.Unmarshal(body, &ch2); err != nil {
		t.Fatal(err)
	}
	req2 := enrollReq(priv)
	req2.SessionID = ch2.SessionID
	req2.Code = start2.Code
	req2.Signature = hex.EncodeToString(ed25519.Sign(priv,
		[]byte("pilOt-phone-pair:v1:"+ch2.Nonce+":"+ch2.SessionID)))
	st, body = call(http.MethodPost, "/ui-api/pair/enroll", "", req2)
	if st != http.StatusCreated {
		t.Fatalf("re-enroll: %d %s", st, body)
	}
	var enrolled2 model.PairEnrollResponse
	if err := json.Unmarshal(body, &enrolled2); err != nil {
		t.Fatal(err)
	}
	if enrolled2.EnrollDeviceID != enrolled.EnrollDeviceID {
		t.Fatalf("re-enroll: got %s want existing %s", enrolled2.EnrollDeviceID, enrolled.EnrollDeviceID)
	}
	t.Logf("step 6: re-enroll returned existing phone %s (idempotent)", enrolled2.EnrollDeviceID)

	// Step 7: the record carries its durable source (paired) via the admin API.
	st, body = call(http.MethodGet, "/v1/admin/enroll-devices", testAdmin, nil)
	if st != http.StatusOK {
		t.Fatalf("list enroll devices: %d", st)
	}
	var list struct {
		Devices []model.EnrollDevice `json:"devices"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, dev := range list.Devices {
		if dev.ID == enrolled.EnrollDeviceID {
			found = true
			if dev.Source != model.EnrollSourcePaired {
				t.Fatalf("paired phone source: %q want %q", dev.Source, model.EnrollSourcePaired)
			}
			if !dev.AdminUI {
				t.Fatal("paired phone AdminUI = false, want admin-chosen true from pair start")
			}
			if dev.Device == nil || dev.Device.Model != "Pixel 8" || dev.Device.Timezone != "Asia/Singapore" {
				t.Fatalf("paired phone device info: %+v", dev.Device)
			}
			// The phone submitted kinds [ring device]; the admin-set session
			// kinds ([ring]) win.
			if len(dev.Kinds) != 1 || dev.Kinds[0] != model.KindRing {
				t.Fatalf("paired phone kinds: %v want [ring] (admin-set at pair start)", dev.Kinds)
			}
		}
	}
	if !found {
		t.Fatalf("paired phone %s not in enroll-devices list", enrolled.EnrollDeviceID)
	}
	t.Log("step 7: paired phone listed with source=paired")

	// Step 8: PATCH edits label/kinds (admin); invalid kind and unknown id fail.
	newLabel := "renamed phone"
	newKinds := []string{model.KindRx, model.KindEdge}
	st, body = call(http.MethodPatch, "/v1/admin/enroll-devices/"+enrolled.EnrollDeviceID, testAdmin,
		model.PatchEnrollDeviceRequest{Label: &newLabel, Kinds: &newKinds})
	if st != http.StatusOK {
		t.Fatalf("patch enroll device: %d %s", st, body)
	}
	var patched model.EnrollDevice
	if err := json.Unmarshal(body, &patched); err != nil {
		t.Fatal(err)
	}
	if patched.Label != "renamed phone" || len(patched.Kinds) != 2 || patched.Kinds[0] != model.KindRx {
		t.Fatalf("patched enroll device: %+v", patched)
	}
	badKinds := []string{"bogus"}
	if st, _ := call(http.MethodPatch, "/v1/admin/enroll-devices/"+enrolled.EnrollDeviceID, testAdmin,
		model.PatchEnrollDeviceRequest{Kinds: &badKinds}); st != http.StatusBadRequest {
		t.Fatalf("patch bad kind: %d want 400", st)
	}
	if st, _ := call(http.MethodPatch, "/v1/admin/enroll-devices/edv_nope", testAdmin,
		model.PatchEnrollDeviceRequest{Label: &newLabel}); st != http.StatusNotFound {
		t.Fatalf("patch unknown id: %d want 404", st)
	}
	t.Log("step 8: PATCH label/kinds works; bad kind 400, unknown id 404")

	// Step 9: phone sign-in — challenge + signature with the paired key
	// (AdminUI granted at pair start) issues a UI session cookie; a phone
	// without the permission is refused at the challenge.
	if !found {
		t.Fatal("step 9 needs the paired phone from step 7")
	}
	st, body = call(http.MethodPost, "/ui-api/phone-login/challenge", "",
		model.PhoneLoginChallengeRequest{EnrollDeviceID: enrolled.EnrollDeviceID})
	if st != http.StatusOK {
		t.Fatalf("phone-login challenge: %d %s", st, body)
	}
	var lch model.PhoneLoginChallengeResponse
	if err := json.Unmarshal(body, &lch); err != nil {
		t.Fatal(err)
	}
	loginMsg := []byte("pilOt-phone-login:v1:" + lch.Nonce + ":" + enrolled.EnrollDeviceID)
	loginReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/ui-api/phone-login",
		bytes.NewReader(mustJSON(model.PhoneLoginRequest{
			EnrollDeviceID: enrolled.EnrollDeviceID,
			Signature:      hex.EncodeToString(ed25519.Sign(priv, loginMsg)),
		})))
	loginReq.Header.Set("Content-Type", "application/json")
	loginResp, err := http.DefaultClient.Do(loginReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("phone-login: %d want 200", loginResp.StatusCode)
	}
	var sessionCookie string
	for _, ck := range loginResp.Cookies() {
		if ck.Name == "pilOt_admin_session" {
			sessionCookie = ck.Value
		}
	}
	if sessionCookie == "" {
		t.Fatal("phone-login did not set a session cookie")
	}
	sreq, _ := http.NewRequest(http.MethodGet, ts.URL+"/ui-api/session", nil)
	sreq.Header.Set("Cookie", "pilOt_admin_session="+sessionCookie)
	sresp, err := http.DefaultClient.Do(sreq)
	if err != nil {
		t.Fatal(err)
	}
	var sess model.UISessionResponse
	if err := json.NewDecoder(sresp.Body).Decode(&sess); err != nil {
		t.Fatal(err)
	}
	_ = sresp.Body.Close()
	if !sess.Authenticated {
		t.Fatal("step 9: phone-login cookie not authenticated on /ui-api/session")
	}
	// A manually created phone without AdminUI permission is refused.
	manualPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	st, body = call(http.MethodPost, "/v1/admin/enroll-devices", testAdmin, model.CreateEnrollDeviceRequest{
		Label:        "no-admin phone",
		CredentialID: "cred-no-admin",
		PublicKey:    hex.EncodeToString(manualPub),
	})
	if st != http.StatusCreated {
		t.Fatalf("create manual phone: %d %s", st, body)
	}
	var manual model.EnrollDevice
	if err := json.Unmarshal(body, &manual); err != nil {
		t.Fatal(err)
	}
	if st, _ := call(http.MethodPost, "/ui-api/phone-login/challenge", "",
		model.PhoneLoginChallengeRequest{EnrollDeviceID: manual.ID}); st != http.StatusForbidden {
		t.Fatalf("phone-login challenge without permission: %d want 403", st)
	}
	t.Log("step 9: phone-login issues session for permitted phone; non-permitted phone refused")

	// Step 10: phone-qr URL for the paired phone + signed own-data read.
	st, body = call(http.MethodGet, "/ui-api/phone-qr?device="+enrolled.EnrollDeviceID, testAdmin, nil)
	if st != http.StatusOK {
		t.Fatalf("phone-qr: %d %s", st, body)
	}
	var qr model.PhoneQRResponse
	if err := json.Unmarshal(body, &qr); err != nil {
		t.Fatal(err)
	}
	if qr.DeviceID != enrolled.EnrollDeviceID || !strings.Contains(qr.URL, "/pair?device="+enrolled.EnrollDeviceID) {
		t.Fatalf("phone-qr response: %+v", qr)
	}
	// Shared QR: no device param -> generic dashboard link (identity is
	// proven afterwards by signing, so the link carries none).
	st, body = call(http.MethodGet, "/ui-api/phone-qr", testAdmin, nil)
	if st != http.StatusOK {
		t.Fatalf("phone-qr generic: %d %s", st, body)
	}
	var qrShared model.PhoneQRResponse
	if err := json.Unmarshal(body, &qrShared); err != nil {
		t.Fatal(err)
	}
	if qrShared.DeviceID != "" || !strings.HasSuffix(qrShared.URL, "/pair") {
		t.Fatalf("phone-qr shared response: %+v", qrShared)
	}
	st, body = call(http.MethodPost, "/ui-api/phone-data/challenge", "",
		model.PhoneLoginChallengeRequest{EnrollDeviceID: enrolled.EnrollDeviceID})
	if st != http.StatusOK {
		t.Fatalf("phone-data challenge: %d %s", st, body)
	}
	var dch model.PhoneLoginChallengeResponse
	if err := json.Unmarshal(body, &dch); err != nil {
		t.Fatal(err)
	}
	dataMsg := []byte("pilOt-phone-data:v1:" + dch.Nonce + ":" + enrolled.EnrollDeviceID)
	st, body = call(http.MethodPost, "/ui-api/phone-data", "", model.PhoneDataRequest{
		EnrollDeviceID: enrolled.EnrollDeviceID,
		Signature:      hex.EncodeToString(ed25519.Sign(priv, dataMsg)),
	})
	if st != http.StatusOK {
		t.Fatalf("phone-data: %d %s", st, body)
	}
	var own model.EnrollDevice
	if err := json.Unmarshal(body, &own); err != nil {
		t.Fatal(err)
	}
	if own.ID != enrolled.EnrollDeviceID || own.Label != "renamed phone" || !own.AdminUI ||
		own.Device == nil || own.Device.Model != "Pixel 8" {
		t.Fatalf("phone-data record: %+v", own)
	}
	if st, _ := call(http.MethodPost, "/ui-api/phone-data/challenge", "",
		model.PhoneLoginChallengeRequest{EnrollDeviceID: "edv_nope"}); st != http.StatusForbidden {
		t.Fatalf("phone-data challenge unknown device: %d want 403", st)
	}
	t.Log("step 10: phone-qr URL issued; signed phone-data returns own record; unknown device refused")

	// Step 11: installable phone webapp assets are served.
	if st, body := call(http.MethodGet, "/pair.webmanifest", "", nil); st != http.StatusOK ||
		!strings.Contains(string(body), `"short_name": "pilOt"`) {
		t.Fatalf("GET /pair.webmanifest: %d %q", st, string(body)[:120])
	}
	if st, body := call(http.MethodGet, "/phone-icon.svg", "", nil); st != http.StatusOK ||
		!strings.Contains(string(body), "<svg") {
		t.Fatalf("GET /phone-icon.svg: %d", st)
	}
	t.Log("step 11: PWA manifest + icon served")

	// Step 12: the paired phone enrolls an rx peripheral over the real
	// protocol; the workload traces enroll_device_id, and a cascade
	// revoke of the phone revokes that workload too.
	rxPub, rxPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rxScopes := model.DefaultScopes[model.KindRx]
	rxDigest := cryptoutil.EnrollmentDigest(model.KindRx, 0, "Cascade Rx", rxScopes, rxPub)
	st, body = call(http.MethodPost, "/v1/enroll/challenge", "", model.EnrollChallengeRequest{
		EnrollDeviceID:   enrolled.EnrollDeviceID,
		Kind:             model.KindRx,
		SubmissionDigest: hex.EncodeToString(rxDigest),
	})
	if st != http.StatusOK {
		t.Fatalf("rx enroll challenge: %d %s", st, body)
	}
	var rxCh model.EnrollChallengeResponse
	if err := json.Unmarshal(body, &rxCh); err != nil {
		t.Fatal(err)
	}
	nonceBytes, _ := hex.DecodeString(rxCh.Nonce)
	rxProof := ed25519.Sign(priv, append(nonceBytes, rxDigest...))
	rxSig := ed25519.Sign(rxPriv, cryptoutil.CanonicalEnrollment(
		model.KindRx, 0, "Cascade Rx", rxScopes, rxPub))
	st, body = call(http.MethodPost, "/v1/enroll", "", model.EnrollRequest{
		Kind:           model.KindRx,
		Label:          "Cascade Rx",
		Scopes:         rxScopes,
		IDPub:          hex.EncodeToString(rxPub),
		Sig:            hex.EncodeToString(rxSig),
		EnrollDeviceID: enrolled.EnrollDeviceID,
		ProofNonce:     rxCh.Nonce,
		EnrollProof:    hex.EncodeToString(rxProof),
	})
	if st != http.StatusCreated {
		t.Fatalf("rx enroll: %d %s", st, body)
	}
	var rxResp model.EnrollResponse
	if err := json.Unmarshal(body, &rxResp); err != nil {
		t.Fatal(err)
	}
	st, body = call(http.MethodGet, "/v1/admin/workloads/rx/"+strconv.Itoa(rxResp.WorkloadID), testAdmin, nil)
	if st != http.StatusOK {
		t.Fatalf("get cascade rx: %d %s", st, body)
	}
	var rxWork model.Workload
	if err := json.Unmarshal(body, &rxWork); err != nil {
		t.Fatal(err)
	}
	if rxWork.EnrollDeviceID != enrolled.EnrollDeviceID {
		t.Fatalf("rx trace: %q want %q", rxWork.EnrollDeviceID, enrolled.EnrollDeviceID)
	}
	st, body = call(http.MethodDelete,
		"/v1/admin/enroll-devices/"+enrolled.EnrollDeviceID+"?revoke_workloads=true", testAdmin, nil)
	if st != http.StatusOK {
		t.Fatalf("cascade revoke: %d %s", st, body)
	}
	var rev model.EnrollDeviceRevokeResponse
	if err := json.Unmarshal(body, &rev); err != nil {
		t.Fatal(err)
	}
	if rev.RevokedWorkloads != 1 {
		t.Fatalf("cascade revoked_workloads: %d want 1 (%s)", rev.RevokedWorkloads, body)
	}
	st, body = call(http.MethodGet, "/v1/admin/workloads/rx/"+strconv.Itoa(rxResp.WorkloadID), testAdmin, nil)
	if st != http.StatusOK {
		t.Fatalf("get cascade rx after revoke: %d", st)
	}
	if err := json.Unmarshal(body, &rxWork); err != nil {
		t.Fatal(err)
	}
	if rxWork.Status != model.StatusRevoked {
		t.Fatalf("cascade rx status: %q want revoked", rxWork.Status)
	}
	t.Logf("step 12: rx #%d traced to phone %s; cascade revoke revoked it", rxResp.WorkloadID, enrolled.EnrollDeviceID)
}

func mustJSON(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}
