package controlplane_test

// Simulator actors for scenario tests: whitelisted enrollment phone,
// peripheral ring (lease, rolling IR ids, challenge signing, command
// tags), rx/edge WS clients, and a fake device adapter. Test-only code;
// the core and transport never import it. All HTTP/WS traffic goes
// through the shared client/ package. The edge performs the BLE-hop
// relay in-process by calling ring methods — the ring itself has no
// network stack, matching the real topology (docs/00).

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/pointflick/control-plane/client"
	cryptoutil "github.com/pointflick/control-plane/internal/crypto"
	"github.com/pointflick/control-plane/internal/model"
)

// Phone is the whitelisted enrollment device (passkey/device-key stand-in).
type Phone struct {
	seed     []byte
	priv     ed25519.PrivateKey
	DeviceID string
	api      *client.Client
}

func NewPhone(t *testing.T, base, adminToken, label string) *Phone {
	t.Helper()
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		t.Fatal(err)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	api := client.New(base, adminToken)
	cred := base64.RawURLEncoding.EncodeToString(randBytesN(18))
	rec, err := api.CreateEnrollDevice(model.CreateEnrollDeviceRequest{
		Label: label, CredentialID: cred,
		PublicKey: hex.EncodeToString(priv.Public().(ed25519.PublicKey))})
	if err != nil {
		t.Fatalf("whitelist phone: %v", err)
	}
	t.Logf("phone whitelisted as enrollment device %s", rec.ID)
	return &Phone{seed: seed, priv: priv, DeviceID: rec.ID, api: api}
}

func randBytesN(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}

func (p *Phone) AuthorizeDigest(t *testing.T, base, kind string, digest []byte) map[string]any {
	t.Helper()
	ch, err := p.api.EnrollChallenge(model.EnrollChallengeRequest{
		EnrollDeviceID: p.DeviceID, Kind: kind,
		SubmissionDigest: hex.EncodeToString(digest)})
	if err != nil {
		t.Fatalf("enroll challenge: %v", err)
	}
	nonce, _ := hex.DecodeString(ch.Nonce)
	proof := ed25519.Sign(p.priv, append(nonce, digest...))
	return map[string]any{"enroll_device_id": p.DeviceID,
		"proof_nonce": ch.Nonce, "enroll_proof": hex.EncodeToString(proof)}
}

// Ring is the peripheral simulator: ephemeral lease key, rolling IR ids,
// challenge signing. No network stack — the edge relays for it.
type Ring struct {
	issPub  ed25519.PublicKey
	ephPriv ed25519.PrivateKey
	ephPub  ed25519.PublicKey
	leaseID uint64
	irKey   []byte
	nonce0  string
	counter uint64
}

func NewRing(issPub ed25519.PublicKey) *Ring { return &Ring{issPub: issPub} }

func (r *Ring) NewLeaseKeys(t *testing.T) {
	t.Helper()
	seed := randBytesN(32)
	r.ephPriv = ed25519.NewKeyFromSeed(seed)
	r.ephPub = r.ephPriv.Public().(ed25519.PublicKey)
	r.counter = 0
}

func (r *Ring) ApplyLease(blobHex, nonce0Hex string) (string, error) {
	blob, _ := hex.DecodeString(blobHex)
	if len(blob) != 148 {
		return "", fmt.Errorf("lease blob len=%d want 148", len(blob))
	}
	payload, sig := blob[:84], blob[84:]
	if !ed25519.Verify(r.issPub, payload, sig) {
		return "", fmt.Errorf("lease iss_sig invalid")
	}
	if !bytes.Equal(payload[20:52], r.ephPub) {
		return "", fmt.Errorf("lease eph_pub mismatch")
	}
	r.leaseID = binary.LittleEndian.Uint64(payload[12:20])
	r.irKey = append([]byte(nil), payload[52:84]...)
	r.nonce0 = nonce0Hex
	return r.ProofSig(), nil
}

func (r *Ring) ProofSig() string {
	n0, _ := hex.DecodeString(r.nonce0)
	return hex.EncodeToString(ed25519.Sign(r.ephPriv, cryptoutil.LeaseProofMessage(r.leaseID, n0)))
}

func (r *Ring) IrID() string {
	var cb [8]byte
	binary.LittleEndian.PutUint64(cb[:], r.counter)
	r.counter++
	m := hmac.New(sha256.New, r.irKey)
	m.Write(cb[:])
	return hex.EncodeToString(m.Sum(nil)[:8])
}

func (r *Ring) SignChallenge(frame model.ChallengeFrame) (string, error) {
	leaseID, err := parseU64(frame.LeaseID)
	if err != nil {
		return "", err
	}
	if leaseID != r.leaseID {
		return "", fmt.Errorf("challenge lease_id %d != ring lease %d", leaseID, r.leaseID)
	}
	nonce, _ := hex.DecodeString(frame.Nonce)
	msg := cryptoutil.ChallengeMessage(nonce, frame.DeviceID, frame.Action, leaseID)
	return hex.EncodeToString(ed25519.Sign(r.ephPriv, msg)), nil
}

func parseU64(s string) (uint64, error) {
	var v uint64
	_, err := fmt.Sscan(s, &v)
	return v, err
}

func (r *Ring) CommandTag(sessionID string, seq, action int, arg []byte) string {
	key := cryptoutil.SessionKey(r.irKey, sessionID)
	return hex.EncodeToString(cryptoutil.CommandTag(key, sessionID, seq, action, arg))
}

// SimDevice is the fake device adapter (on/off/toggle/dim).
type SimDevice struct {
	mu    sync.Mutex
	State string
	Calls int
}

func (d *SimDevice) Execute(action int, arg []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Calls++
	switch action {
	case model.ActionOn:
		d.State = "on"
	case model.ActionOff:
		d.State = "off"
	case model.ActionToggle:
		if d.State == "on" {
			d.State = "off"
		} else {
			d.State = "on"
		}
	}
}

// pubFP renders a short public-key fingerprint for test logs:
// first 4 bytes of SHA-256(pub), hex (8 chars) — enough to tell keys apart.
func pubFP(pub []byte) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:4])
}

func enrollNode(t *testing.T, phone *Phone, kind, label string, adapter *model.Adapter) ([]byte, *model.EnrollResponse) {
	t.Helper()
	seed := randBytesN(32)
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	scopes := model.DefaultScopes[kind]
	var pubBytes []byte
	if kind != model.KindDevice {
		pubBytes = pub
	}
	digest := cryptoutil.EnrollmentDigest(kind, 0, label, scopes, pubBytes)
	proof := phone.AuthorizeDigest(t, phone.api.BaseURL, kind, digest)
	req := model.EnrollRequest{Kind: kind, Label: label, Scopes: scopes,
		EnrollDeviceID: proof["enroll_device_id"].(string),
		ProofNonce:     proof["proof_nonce"].(string),
		EnrollProof:    proof["enroll_proof"].(string),
		Adapter:        adapter}
	if kind != model.KindDevice {
		req.IDPub = hex.EncodeToString(pub)
		req.Sig = hex.EncodeToString(ed25519.Sign(priv,
			cryptoutil.CanonicalEnrollment(kind, 0, label, scopes, pub)))
	}
	resp, err := phone.api.SubmitEnroll(req)
	if err != nil {
		t.Fatalf("enroll %s: %v", kind, err)
	}
	t.Logf("enrolled %s #%d (%s) status=%s", kind, resp.WorkloadID, label, resp.Status)
	return seed, resp
}

// mapToFrame converts a demuxed map frame into its typed struct.
func mapToFrame(m map[string]any, out any) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// SimRx drives the rx stream.
type SimRx struct {
	conn *client.WSConn
	seq  int
}

func NewSimRx(t *testing.T, base string, seed []byte, nodeID int) *SimRx {
	t.Helper()
	api := client.New(base, "")
	conn, err := api.DialWS(model.KindRx)
	if err != nil {
		t.Fatalf("rx dial: %v", err)
	}
	if err := conn.Handshake(model.KindRx, nodeID, ed25519.NewKeyFromSeed(seed)); err != nil {
		t.Fatalf("rx handshake: %v", err)
	}
	t.Logf("rx stream established (node %d)", nodeID)
	return &SimRx{conn: conn}
}

func (r *SimRx) IrSelect(t *testing.T, irID string) *model.SelectResultFrame {
	t.Helper()
	r.seq++
	if err := r.conn.Send(model.IRSelectFrame{Type: model.FrameIRSelect, IRID: irID, Seq: r.seq}); err != nil {
		t.Fatal(err)
	}
	for {
		var f model.SelectResultFrame
		if err := r.conn.Recv(&f); err != nil {
			t.Fatalf("read select_result: %v", err)
		}
		if f.Type == model.FrameSelectResult && f.Seq == r.seq {
			t.Logf("ir_select seq=%d -> status=%s device=%d session=%s reason=%s",
				r.seq, f.Status, f.DeviceID, f.SessionID, f.Reason)
			return &f
		}
		t.Logf("rx steady frame while awaiting select_result: %+v", f)
	}
}

// NextExpired waits for a session_expired push (revoke/idle/...).
func (r *SimRx) NextExpired(t *testing.T, timeout time.Duration) *model.SessionExpiredFrame {
	t.Helper()
	if err := r.conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.conn.SetReadDeadline(time.Time{}) }()
	for {
		var f model.SessionExpiredFrame
		if err := r.conn.Recv(&f); err != nil {
			t.Fatalf("read session_expired: %v", err)
		}
		if f.Type == model.FrameSessionExpired {
			t.Logf("rx got session_expired reason=%s", f.Reason)
			return &f
		}
		t.Logf("rx frame while awaiting session_expired: %+v", f)
	}
}

func (r *SimRx) Close() { _ = r.conn.Close() }

// SimEdge drives the edge stream and relays lease/challenge frames to its ring.
type SimEdge struct {
	conn     *client.WSConn
	ring     *Ring
	ackCh    chan *model.LeaseAckFrame
	resultCh chan *model.CommandResultFrame
	errMu    sync.Mutex
	err      error
}

func (e *SimEdge) setErr(err error) {
	e.errMu.Lock()
	e.err = err
	e.errMu.Unlock()
}

func (e *SimEdge) Err() error {
	e.errMu.Lock()
	defer e.errMu.Unlock()
	return e.err
}

func NewSimEdge(t *testing.T, base string, seed []byte, nodeID int, ring *Ring) *SimEdge {
	t.Helper()
	api := client.New(base, "")
	conn, err := api.DialWS(model.KindEdge)
	if err != nil {
		t.Fatalf("edge dial: %v", err)
	}
	if err := conn.Handshake(model.KindEdge, nodeID, ed25519.NewKeyFromSeed(seed)); err != nil {
		t.Fatalf("edge handshake: %v", err)
	}
	t.Logf("edge stream established (node %d)", nodeID)
	e := &SimEdge{conn: conn, ring: ring, ackCh: make(chan *model.LeaseAckFrame, 4),
		resultCh: make(chan *model.CommandResultFrame, 16)}
	go e.pump(t)
	return e
}

func (e *SimEdge) pump(t *testing.T) {
	for {
		f, err := e.conn.RecvMap()
		if err != nil {
			return
		}
		t.Logf("edge <- %v", f["type"])
		switch f["type"] {
		case model.FrameChallenge:
			var ch model.ChallengeFrame
			if err := mapToFrame(f, &ch); err != nil {
				e.setErr(err)
				return
			}
			sig, err := e.ring.SignChallenge(ch)
			if err != nil {
				e.setErr(err)
				return
			}
			if err := e.conn.Send(model.ChallengeResultFrame{Type: model.FrameChallengeResult,
				ChallengeID: ch.ChallengeID, Status: model.StatusOK, Sig: sig}); err != nil {
				e.setErr(err)
				return
			}
		case model.FrameLeaseResponse:
			var lr model.LeaseResponseFrame
			if err := mapToFrame(f, &lr); err != nil {
				e.setErr(err)
				return
			}
			proof, err := e.ring.ApplyLease(lr.LeaseBlob, lr.Nonce0)
			if err != nil {
				e.setErr(err)
				return
			}
			if err := e.conn.Send(model.LeaseProofFrame{Type: model.FrameLeaseProof,
				RequestID: lr.RequestID, ProofSig: proof}); err != nil {
				e.setErr(err)
				return
			}
		case model.FrameLeaseAck:
			var ack model.LeaseAckFrame
			if err := mapToFrame(f, &ack); err != nil {
				e.setErr(err)
				return
			}
			e.ackCh <- &ack
		case model.FrameCommandResult:
			var res model.CommandResultFrame
			if err := mapToFrame(f, &res); err != nil {
				e.setErr(err)
				return
			}
			e.resultCh <- &res
		}
	}
}

func (e *SimEdge) LinkStats(ringID, rssi int, connected bool) {
	_ = e.conn.Send(model.LinkStatsFrame{Type: model.FrameLinkStats, Links: []model.LinkStat{
		{RingID: ringID, RSSI: rssi, Connected: connected}}})
}

func (e *SimEdge) LeaseRequest(t *testing.T, phone *Phone, ring *Ring, ringID int, label string) *model.LeaseAckFrame {
	t.Helper()
	e.ring = ring
	ring.NewLeaseKeys(t)
	digest := cryptoutil.EnrollmentDigest(model.KindRing, ringID, label, model.DefaultScopes[model.KindRing], ring.ephPub)
	proof := phone.AuthorizeDigest(t, phone.api.BaseURL, model.KindRing, digest)
	frame := model.LeaseRequestFrame{Type: model.FrameLeaseRequest, RequestID: randHexStr("req"),
		RingID: &ringID, Label: label, EphPub: hex.EncodeToString(ring.ephPub),
		EnrollDeviceID: proof["enroll_device_id"].(string),
		ProofNonce:     proof["proof_nonce"].(string),
		EnrollProof:    proof["enroll_proof"].(string)}
	t.Logf("edge -> lease_request ring=%d eph_pub=%s...", ringID, frame.EphPub[:16])
	if err := e.conn.Send(frame); err != nil {
		t.Fatal(err)
	}
	select {
	case ack := <-e.ackCh:
		if ack.Status != model.StatusActive {
			t.Fatalf("lease_ack not active: %+v", ack)
		}
		t.Logf("lease_ack active lease_id=%s exp=%v", ack.LeaseID, ack.Exp)
		return ack
	case <-time.After(10 * time.Second):
		if err := e.Err(); err != nil {
			t.Fatalf("edge relay failed: %v", err)
		}
		t.Fatal("timeout waiting for lease_ack")
		return nil
	}
}

func randHexStr(prefix string) string {
	return fmt.Sprintf("%s_%x", prefix, randBytesN(8))
}

func (e *SimEdge) Command(t *testing.T, ring *Ring, sessionID string, seq, action int, arg []byte) *model.CommandResultFrame {
	t.Helper()
	frame := model.CommandFrame{Type: model.FrameCommand, SessionID: sessionID, Seq: seq,
		Action: action, Arg: hex.EncodeToString(arg),
		Tag: ring.CommandTag(sessionID, seq, action, arg)}
	t.Logf("edge -> command seq=%d action=%d tag=%s...", seq, action, frame.Tag[:12])
	if err := e.conn.Send(frame); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case f := <-e.resultCh:
			if f.Seq == seq {
				t.Logf("command_result seq=%d status=%s reason=%s", seq, f.Status, f.Reason)
				return f
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("timeout waiting for command_result seq=%d", seq)
			return nil
		}
	}
}

func (e *SimEdge) Close() { _ = e.conn.Close() }
