package controlplane_test

// Core-level flow test with interface fakes swapped into ControlPlane
// (no sockets): fake EdgeTransport captures bind challenges, fake
// RxNotifier records expirations, SimDevice sits behind the
// DeviceAdapter interface. Drives the docs/09 scenario end to end at
// the logic layer: EnrollChallenge -> enrollments -> ring lease ->
// rolling select/bind -> bound command -> FIN -> challenge timeout.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"testing"

	controlplane "github.com/pointflick/control-plane/internal"
	cryptoutil "github.com/pointflick/control-plane/internal/crypto"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

type fakeEdgeTransport struct {
	frames []model.ChallengeFrame
}

func (f *fakeEdgeTransport) SendChallenge(edgeID int, frame model.ChallengeFrame) bool {
	f.frames = append(f.frames, frame)
	return true
}

type fakeRxNotifier struct {
	events []string
}

func (f *fakeRxNotifier) SessionExpired(rxID int, reason string) {
	f.events = append(f.events, fmt.Sprintf("%d:%s", rxID, reason))
}

func mustKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		t.Fatal(err)
	}
	return ed25519.NewKeyFromSeed(seed)
}

func TestCoreFlowEnrollChallengeBindCommand(t *testing.T) {
	device := &SimDevice{}
	cp := controlplane.NewControlPlane(testAdmin, make([]byte, 32), nil)
	cp.RegisterAdapter(controlplane.FuncAdapter{Name: "wiz", Fn: device.Execute})
	edgeFake := &fakeEdgeTransport{}
	rxFake := &fakeRxNotifier{}
	cp.EdgeTransport = edgeFake
	cp.Notifier = rxFake

	// Step 1: unknown device cannot even get a challenge nonce.
	_, err := cp.EnrollChallenge("edv_missing", model.KindRx,
		hex.EncodeToString(make([]byte, 32)))
	if !errors.Is(err, utils.ErrDeviceNotWhitelisted) {
		t.Fatalf("step1 want ErrDeviceNotWhitelisted, got %v", err)
	}
	t.Log("=== STEP 1: unwhitelisted EnrollChallenge is rejected ===")
	t.Log("step 1: unwhitelisted challenge rejected")

	phonePriv := mustKey(t)
	phonePub := phonePriv.Public().(ed25519.PublicKey)
	phoneRec, err := cp.CreateEnrollDevice("core-test phone", "cred-1",
		hex.EncodeToString(phonePub), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("phone keypair: pubkey fp=%s cred_id=cred-1", pubFP(phonePub))
	authorize := func(kind string, digest []byte) (nonceHex, proofHex string) {
		ch, err := cp.EnrollChallenge(phoneRec.ID, kind, hex.EncodeToString(digest))
		if err != nil {
			t.Fatalf("challenge for %s: %v", kind, err)
		}
		nonce, _ := hex.DecodeString(ch.Nonce)
		sig := ed25519.Sign(phonePriv, append(nonce, digest...))
		t.Logf("  EnrollChallenge kind=%s -> nonce=%s… digest=%s… proof(sig)=%s…",
			kind, ch.Nonce[:16], hex.EncodeToString(digest)[:16], hex.EncodeToString(sig)[:16])
		return ch.Nonce, hex.EncodeToString(sig)
	}
	t.Logf("=== STEP 2: phone whitelisted as %s (fp=%s); EnrollChallenge called per submission ===",
		phoneRec.ID, pubFP(phonePub))

	// Step 2: enroll keyless device (proof only), rx + edge (signed).
	devDigest := cryptoutil.EnrollmentDigest(model.KindDevice, 0, "Hallway lamp",
		model.DefaultScopes[model.KindDevice], nil)
	nonce, proof := authorize(model.KindDevice, devDigest)
	devResp, err := cp.SubmitEnroll(EnrollBodyForTest(model.KindDevice, "Hallway lamp",
		"", nil, phoneRec.ID, nonce, proof, &model.Adapter{Driver: "wiz", Address: "192.168.1.50"}))
	if err != nil {
		t.Fatalf("step2 enroll device: %v", err)
	}
	deviceID := devResp.WorkloadID

	enrollSigned := func(kind, label string) (ed25519.PrivateKey, int) {
		priv := mustKey(t)
		pub := priv.Public().(ed25519.PublicKey)
		scopes := model.DefaultScopes[kind]
		digest := cryptoutil.EnrollmentDigest(kind, 0, label, scopes, pub)
		n, pr := authorize(kind, digest)
		sig := ed25519.Sign(priv, cryptoutil.CanonicalEnrollment(kind, 0, label, scopes, pub))
		resp, err := cp.SubmitEnroll(EnrollBodyForTest(kind, label, hex.EncodeToString(pub),
			sig, phoneRec.ID, n, pr, nil))
		if err != nil {
			t.Fatalf("step2 enroll %s: %v", kind, err)
		}
		t.Logf("step 2: enrolled %s #%d (%s) pubkey fp=%s", kind, resp.WorkloadID, label, pubFP(pub))
		return priv, resp.WorkloadID
	}
	_, rxID := enrollSigned(model.KindRx, "Hallway rx")
	_, edgeID := enrollSigned(model.KindEdge, "Hallway edge")

	// Step 3: proof is bound to the submission digest — wrong digest fails.
	badDigest := cryptoutil.EnrollmentDigest(model.KindDevice, 0, "Other lamp",
		model.DefaultScopes[model.KindDevice], nil)
	n2, p2 := authorize(model.KindDevice, badDigest)
	_, err = cp.SubmitEnroll(EnrollBodyForTest(model.KindDevice, "Hallway lamp",
		"", nil, phoneRec.ID, n2, p2, &model.Adapter{Driver: "wiz"}))
	if !errors.Is(err, utils.ErrProofInvalid) {
		t.Fatalf("step3 want ErrProofInvalid for mismatched digest, got %v", err)
	}
	t.Logf("step 3: digest-mismatched proof rejected (proof binds submission digest=%s… vs submitted %s…)",
		hex.EncodeToString(badDigest)[:16], hex.EncodeToString(devDigest)[:16])

	// Step 4: link rx -> device, on_select = toggle.
	if _, err := cp.PatchWorkload(model.KindRx, rxID, nil, nil, nil, false, false,
		&deviceID, true, nil); err != nil {
		t.Fatal(err)
	}
	onSelect := 3
	if _, err := cp.PatchWorkload(model.KindDevice, deviceID, nil, nil, nil, false, false,
		nil, false, &onSelect); err != nil {
		t.Fatal(err)
	}

	// Step 5: ring lease via LeaseRequest + LeaseProof.
	t.Log("=== STEP 5: ring lease (mint via edge LeaseRequest, BLE proof) ===")
	ring := NewRing(cp.IssPub)
	ring.NewLeaseKeys(t)
	t.Logf("ring ephemeral keypair: eph_pub fp=%s", pubFP(ring.ephPub))
	ringDigest := cryptoutil.EnrollmentDigest(model.KindRing, 7, "Alice ring 1",
		model.DefaultScopes[model.KindRing], ring.ephPub)
	rNonce, rProof := authorize(model.KindRing, ringDigest)
	leaseResp, err := cp.LeaseRequest(edgeID, controlplane.LeaseReqBody{
		RingID:         new(7),
		Label:          "Alice ring 1",
		EphPub:         hex.EncodeToString(ring.ephPub),
		EnrollDeviceID: phoneRec.ID,
		ProofNonce:     rNonce,
		EnrollProof:    rProof,
		RequestID:      "req-core-1",
	})
	if err != nil {
		t.Fatalf("step5 lease request: %v", err)
	}
	proofSig, err := ring.ApplyLease(leaseResp.LeaseBlob, leaseResp.Nonce0)
	if err != nil {
		t.Fatal(err)
	}
	ack := cp.LeaseProof("req-core-1", proofSig)
	if ack.Status != model.StatusActive {
		t.Fatalf("step5 lease proof: %+v", ack)
	}
	t.Logf("step 5: lease active lease_id=%s exp=%d (ring ir_key fp=%s)", ack.LeaseID, *ack.Exp, pubFP(ring.irKey))

	// Step 6: edge visibility + rolling select -> bind via fake transport.
	t.Log("=== STEP 6: rolling select -> bind challenge via fake EdgeTransport ===")
	cp.RecordLinkStats(edgeID, []model.LinkStat{{
		RingID:    7,
		RSSI:      -52,
		Connected: true,
	}})
	irID := ring.IrID()
	t.Logf("ring points at rx: ir_id=%s (counter consumed)", irID)
	pending, outcome, isPending := cp.BeginSelect(rxID, irID)
	if !isPending || pending == nil {
		t.Fatalf("step6 want pending bind, got outcome=%+v", outcome)
	}
	if len(edgeFake.frames) != 1 || edgeFake.frames[0].ChallengeID != pending.ChallengeID {
		t.Fatalf("step6 fake transport frames: %+v", edgeFake.frames)
	}
	ch := edgeFake.frames[0]
	t.Logf("challenge -> edge %d: id=%s session=%s lease=%s device=%d on_select_action=%d nonce=%s...",
		pending.EdgeID, ch.ChallengeID, ch.SessionID, ch.LeaseID, ch.DeviceID, ch.Action, ch.Nonce[:16])
	sig, err := ring.SignChallenge(ch)
	if err != nil {
		t.Fatal(err)
	}
	sigBytes, _ := hex.DecodeString(sig)
	t.Logf("ring signed challenge (eph_pub fp=%s, sig fp=%s)", pubFP(ring.ephPub), pubFP(sigBytes))
	bound := cp.CompleteChallenge(pending.ChallengeID, model.StatusOK, sig)
	if bound == nil || bound.Status != model.StatusBound {
		t.Fatalf("step6 complete challenge: %+v", bound)
	}
	if device.State != "on" {
		t.Fatalf("step6 on_select toggle: state=%q", device.State)
	}
	sessionID := bound.SessionID
	t.Logf("step 6: bound session=%s via fake EdgeTransport, on_select executed (device on)", sessionID)

	// Step 7: remote-style command sequence over the bound session, then
	// a duplicate replay. Names map to v0 actions: up/down = dim, left/
	// right = toggle, select = end.
	t.Log("=== STEP 7: command sequence up/down/left/right/select ===")
	type remoteCmd struct {
		name   string
		action int
		arg    []byte
	}
	seqCmds := []remoteCmd{
		{name: "power-on", action: model.ActionOn},
		{name: "up", action: model.ActionDim, arg: []byte{200}},
		{name: "down", action: model.ActionDim, arg: []byte{50}},
		{name: "left", action: model.ActionToggle},
		{name: "right", action: model.ActionToggle},
		{name: "select", action: model.ActionEnd},
	}
	var firstCmd model.CommandFrame
	for i, c := range seqCmds {
		seq := i + 1
		cmd := model.CommandFrame{
			Type:      model.FrameCommand,
			SessionID: sessionID,
			Seq:       seq,
			Action:    c.action,
			Arg:       hex.EncodeToString(c.arg),
			Tag:       ring.CommandTag(sessionID, seq, c.action, c.arg),
		}
		if i == 0 {
			firstCmd = cmd
		}
		res := cp.HandleCommand(cmd)
		t.Logf("  step 7.%d %-8s action=0x%02x arg=%x tag=%s... -> %s (device state=%s calls=%d)",
			seq, c.name, c.action, c.arg, cmd.Tag[:16], res.Status, device.State, device.Calls)
		if res.Status != model.StatusAuthorized {
			t.Fatalf("step7.%d %s command: %+v", seq, c.name, res)
		}
	}
	calls := device.Calls
	res2 := cp.HandleCommand(firstCmd)
	if res2.Status != model.StatusAuthorized || device.Calls != calls {
		t.Fatalf("step7 duplicate: %+v calls=%d want %d", res2, device.Calls, calls)
	}
	t.Logf("step 7: duplicate seq=1 replayed from record without re-executing (calls=%d)", device.Calls)

	// Step 8: FIN ends binding (notifier sees it); further commands denied.
	t.Log("=== STEP 8: FIN (EndBinding) + post-FIN command denied ===")
	cp.EndBinding(rxID, "fin")
	if len(rxFake.events) != 1 || rxFake.events[0] != fmt.Sprintf("%d:fin", rxID) {
		t.Fatalf("step8 notifier events: %v", rxFake.events)
	}
	cmd2 := model.CommandFrame{
		Type:      model.FrameCommand,
		SessionID: sessionID,
		Seq:       7,
		Action:    model.ActionToggle,
		Tag:       ring.CommandTag(sessionID, 7, model.ActionToggle, nil),
	}
	res3 := cp.HandleCommand(cmd2)
	if res3.Status != model.StatusDenied {
		t.Fatalf("step8 post-FIN command: %+v", res3)
	}
	t.Logf("step 8: FIN ended binding (notifier %v), post-FIN command denied", rxFake.events)

	// Step 9: expired challenge -> outcome expired, nothing executes.
	t.Log("=== STEP 9: expired challenge is discarded ===")
	pending2, _, isPending2 := cp.BeginSelect(rxID, ring.IrID())
	if !isPending2 || pending2 == nil {
		t.Fatalf("step9 want pending, got nil")
	}
	pending2.ExpiresAt = utils.Now() - 1
	sig2, err := ring.SignChallenge(edgeFake.frames[len(edgeFake.frames)-1])
	if err != nil {
		t.Fatal(err)
	}
	expired := cp.CompleteChallenge(pending2.ChallengeID, model.StatusOK, sig2)
	if expired == nil || expired.Status != model.StatusExpired {
		t.Fatalf("step9 expired challenge: %+v", expired)
	}
	t.Log("step 9: expired challenge correctly discarded")
}

// EnrollBodyForTest builds the core EnrollBody used by flow tests.
func EnrollBodyForTest(kind, label, pubHex string, sig []byte, edvID, nonce, proof string, adapter *model.Adapter) controlplane.EnrollBody {
	body := controlplane.EnrollBody{
		Kind:           kind,
		Label:          label,
		PubHex:         pubHex,
		EnrollDeviceID: edvID,
		ProofNonce:     nonce,
		EnrollProof:    proof,
		Adapter:        adapter,
	}
	if sig != nil {
		body.SigHex = hex.EncodeToString(sig)
	}
	if kind != model.KindDevice {
		body.Scopes = model.DefaultScopes[kind]
	}
	return body
}
