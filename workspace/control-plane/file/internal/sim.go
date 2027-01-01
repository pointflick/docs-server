// Server-side simulator actors for the admin UI (docs/14): sim phones,
// workloads and rx/edge streams held in memory by the control-plane
// process. Private keys never leave the process; the UI only displays
// public keys, workload ids and actor state. Restarting the process
// forgets actor keys (workloads remain registered in BoltDB).
package controlplane

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pointflick/control-plane/client"
	"github.com/pointflick/control-plane/internal/admin"
	cryptoutil "github.com/pointflick/control-plane/internal/crypto"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

type simPhone struct {
	dev  *model.EnrollDevice
	priv ed25519.PrivateKey
}

type simRing struct {
	mu        sync.Mutex
	ephPriv   ed25519.PrivateKey
	ephPub    ed25519.PublicKey
	leaseID   uint64
	irKey     []byte
	nonce0    string
	requestID string
	pending   bool
	counter   uint64
}

func (r *simRing) applyLease(issPub ed25519.PublicKey, blobHex, nonce0Hex string) error {
	blob, err := hex.DecodeString(blobHex)
	if err != nil || len(blob) != 148 {
		return fmt.Errorf("lease blob len=%d want 148", len(blob))
	}
	payload, sig := blob[:84], blob[84:]
	if !ed25519.Verify(issPub, payload, sig) {
		return fmt.Errorf("lease iss_sig invalid")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !bytes.Equal(payload[20:52], r.ephPub) {
		return fmt.Errorf("lease eph_pub mismatch")
	}
	r.leaseID = binary.LittleEndian.Uint64(payload[12:20])
	r.irKey = append([]byte(nil), payload[52:84]...)
	r.nonce0 = nonce0Hex
	r.pending = true
	return nil
}

func (r *simRing) proofSig() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	n0, _ := hex.DecodeString(r.nonce0)
	return hex.EncodeToString(ed25519.Sign(r.ephPriv, cryptoutil.LeaseProofMessage(r.leaseID, n0)))
}

func (r *simRing) nextIR() (string, uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var cb [8]byte
	binary.LittleEndian.PutUint64(cb[:], r.counter)
	c := r.counter
	r.counter++
	m := hmac.New(sha256.New, r.irKey)
	m.Write(cb[:])
	return hex.EncodeToString(m.Sum(nil)[:8]), c
}

func (r *simRing) signChallenge(frame model.ChallengeFrame) (string, error) {
	leaseID, err := strconv.ParseUint(frame.LeaseID, 10, 64)
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if leaseID != r.leaseID {
		return "", fmt.Errorf("challenge lease_id %d != ring lease %d", leaseID, r.leaseID)
	}
	nonce, _ := hex.DecodeString(frame.Nonce)
	msg := cryptoutil.ChallengeMessage(nonce, frame.DeviceID, frame.Action, leaseID)
	return hex.EncodeToString(ed25519.Sign(r.ephPriv, msg)), nil
}

func (r *simRing) commandTag(sessionID string, seq, action int, arg []byte) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := cryptoutil.SessionKey(r.irKey, sessionID)
	return hex.EncodeToString(cryptoutil.CommandTag(key, sessionID, seq, action, arg))
}

type simNode struct {
	kind         string
	id           int
	label        string
	priv         ed25519.PrivateKey
	pubHex       string
	enrollmentID string
	status       string
	leaseID      string
	ring         *simRing
}

type simEdge struct {
	ws     *client.WSConn
	ring   *simRing
	ringID int
	ackCh  chan *model.LeaseAckFrame
	resCh  chan *model.CommandResultFrame
}

type simRx struct {
	ws  *client.WSConn
	mu  sync.Mutex
	seq int
}

type simSession struct {
	sessionID string
	rxID      int
	deviceID  int
}

type simManager struct {
	cp *ControlPlane

	mu       sync.Mutex
	base     string
	tlsCfg   *tls.Config
	phones   map[string]*simPhone
	nodes    map[string]*simNode
	edges    map[int]*simEdge
	rxs      map[int]*simRx
	sessions map[int]simSession
	seqs     map[int]int
}

func newSimManager(cp *ControlPlane) *simManager {
	return &simManager{
		cp:       cp,
		phones:   map[string]*simPhone{},
		nodes:    map[string]*simNode{},
		edges:    map[int]*simEdge{},
		rxs:      map[int]*simRx{},
		sessions: map[int]simSession{},
		seqs:     map[int]int{},
	}
}

// patchMeta merges simulator-observed state into the workload record.
func (m *simManager) patchMeta(kind string, id int, state map[string]model.StateValue) {
	if _, err := m.cp.PatchWorkloadMeta(kind, id, nil, nil, state, nil); err != nil {
		m.cp.Log.Warn("sim state patch failed", "kind", kind, "id", id, "err", err)
	}
}

// applySimAction maps a v0 action byte onto the target device state.
func applySimAction(state map[string]model.StateValue, action int, arg []byte) map[string]model.StateValue {
	out := map[string]model.StateValue{}
	setBool := func(k string, v bool) {
		if _, ok := state[k]; ok {
			out[k] = model.BoolState(v)
		}
	}
	setPower := func(v bool) {
		if _, ok := state["power"]; ok {
			out["power"] = model.BoolState(v)
		}
	}
	switch action {
	case model.ActionOn:
		setPower(true)
	case model.ActionOff:
		setPower(false)
	case model.ActionToggle:
		if cur, ok := state["power"].BoolVal(); ok {
			out["power"] = model.BoolState(!cur)
		} else if cur, ok := state["playing"].BoolVal(); ok {
			out["playing"] = model.BoolState(!cur)
		} else {
			out["power"] = model.BoolState(true)
		}
	case model.ActionDim:
		v := 50.0
		if len(arg) > 0 {
			v = float64(arg[0])
		}
		if v > 100 {
			v = 100
		}
		if _, ok := state["brightness"]; ok {
			out["brightness"] = model.NumState(v)
		} else if _, ok := state["volume"]; ok {
			out["volume"] = model.NumState(v)
		} else if _, ok := state["level"]; ok {
			out["level"] = model.NumState(v)
		} else if _, ok := state["fan_speed"]; ok {
			out["fan_speed"] = model.NumState(float64(int(v) * 3 / 100))
		}
	case model.ActionEnd:
		setBool("playing", false)
		setPower(false)
	}
	return out
}

func (m *simManager) configure(base string, tlsCfg *tls.Config) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.base = base
	m.tlsCfg = tlsCfg
}

func (m *simManager) dialClient() *client.Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := client.New(m.base, "")
	if m.tlsCfg != nil {
		c.SetTLSConfig(m.tlsCfg)
	}
	return c
}

// CreatePhone generates a simulator enrollment-device keypair and
// whitelists it through the core (steps: generate -> register -> store).
func (m *simManager) CreatePhone(label string, kinds []string) (*model.EnrollDevice, error) {
	if label == "" {
		label = "sim phone"
	}
	priv := ed25519.NewKeyFromSeed(utils.RandBytes(32))
	cred := base64.RawURLEncoding.EncodeToString(utils.RandBytes(18))
	rec, err := m.cp.CreateEnrollDeviceWithSource(label, cred,
		hex.EncodeToString(priv.Public().(ed25519.PublicKey)), kinds, model.EnrollSourceSimulator)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.phones[rec.ID] = &simPhone{dev: rec, priv: priv}
	m.mu.Unlock()
	return rec, nil
}

func (m *simManager) authorize(phone *simPhone, kind string, digest []byte) (nonce, proof string, err error) {
	ch, err := m.cp.EnrollChallenge(phone.dev.ID, kind, hex.EncodeToString(digest))
	if err != nil {
		return "", "", err
	}
	nonceBytes, _ := hex.DecodeString(ch.Nonce)
	proof = hex.EncodeToString(ed25519.Sign(phone.priv, append(nonceBytes, digest...)))
	return ch.Nonce, proof, nil
}

// EnrollNode creates one simulator workload through its phone proof.
// Rings stay pending until their edge activation completes the lease proof.
func (m *simManager) EnrollNode(req model.SimEnrollRequest) (*model.SimNodeResponse, error) {
	// Steps:
	//  1. Resolve the sim phone and validate kind/label.
	//  2. Generate the workload keypair (device kinds stay keyless).
	//  3. Challenge the phone over the canonical digest, sign proof.
	//  4. Submit signed enrollment through the core; apply ring lease.
	//  5. Store the actor (private key stays in process memory).
	m.mu.Lock()
	phone := m.phones[req.PhoneID]
	m.mu.Unlock()
	if phone == nil {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest,
			"unknown sim phone (create one first)")
	}
	if !model.IsValidKind(req.Kind) {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "unknown kind")
	}
	if req.Label == "" {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "label required")
	}
	var priv ed25519.PrivateKey
	var pubHex string
	var pubBytes []byte
	if req.Kind != model.KindDevice {
		priv = ed25519.NewKeyFromSeed(utils.RandBytes(32))
		pub := priv.Public().(ed25519.PublicKey)
		pubBytes = pub
		pubHex = hex.EncodeToString(pub)
	}
	scopes := model.DefaultScopes[req.Kind]
	idVal := 0
	if req.Kind == model.KindRing && req.RingID != nil {
		idVal = *req.RingID
	}
	digest := cryptoutil.EnrollmentDigest(req.Kind, idVal, req.Label, scopes, pubBytes)
	nonce, proof, err := m.authorize(phone, req.Kind, digest)
	if err != nil {
		return nil, err
	}
	sigHex := ""
	if req.Kind != model.KindDevice {
		sigHex = hex.EncodeToString(ed25519.Sign(priv,
			cryptoutil.CanonicalEnrollment(req.Kind, idVal, req.Label, scopes, pubBytes)))
	}
	var wantID *int
	if req.Kind == model.KindRing {
		wantID = req.RingID
	}
	// Placement/state: catalog defaults for the archetype, overridden by
	// any request-supplied position/state/schema (rides the enrollment).
	deviceType := req.DeviceType
	spec, hasSpec := admin.SpecFor(req.Kind, deviceType)
	if deviceType == "" && hasSpec {
		deviceType = spec.Type
	}
	schema := req.StateSchema
	if schema == nil && hasSpec {
		schema = spec.Schema
	}
	state := admin.DefaultState(spec, req.State)
	pos := req.Position
	if pos == nil && req.Kind != model.KindRing {
		m.mu.Lock()
		idx := 0
		for _, n := range m.nodes {
			if n.kind == req.Kind {
				idx++
			}
		}
		m.mu.Unlock()
		pos = admin.DefaultPosition(req.Kind, idx, spec)
	}
	resp, err := m.cp.SubmitEnroll(EnrollBody{
		Kind:           req.Kind,
		ID:             wantID,
		Label:          req.Label,
		Scopes:         scopes,
		PubHex:         pubHex,
		SigHex:         sigHex,
		EnrollDeviceID: phone.dev.ID,
		ProofNonce:     nonce,
		EnrollProof:    proof,
		Adapter:        req.Adapter,
		DeviceType:     deviceType,
		Position:       pos,
		State:          state,
		StateSchema:    schema,
	})
	if err != nil {
		return nil, err
	}
	node := &simNode{
		kind:         req.Kind,
		id:           resp.WorkloadID,
		label:        req.Label,
		priv:         priv,
		pubHex:       pubHex,
		enrollmentID: resp.EnrollmentID,
		status:       resp.Status,
		leaseID:      resp.LeaseID,
	}
	if req.Kind == model.KindRing {
		ring := &simRing{
			ephPriv:   priv,
			ephPub:    priv.Public().(ed25519.PublicKey),
			requestID: resp.RequestID,
		}
		if err := ring.applyLease(m.cp.IssPub, resp.LeaseBlob, resp.Nonce0); err != nil {
			return nil, utils.Newf(http.StatusInternalServerError, utils.ErrInternal,
				"apply sim lease: %s", err.Error())
		}
		node.ring = ring
	}
	m.mu.Lock()
	m.nodes[model.WorkloadKey(req.Kind, resp.WorkloadID)] = node
	m.mu.Unlock()
	return m.enrichNode(node), nil
}

// enrichNode overlays live core metadata (position/state/schema) on a node response.
func (m *simManager) enrichNode(n *simNode) *model.SimNodeResponse {
	resp := n.response()
	if w, err := m.cp.GetWorkload(n.kind, n.id); err == nil {
		resp.DeviceType = w.DeviceType
		resp.Position = w.Position
		resp.State = w.State
		resp.StateSchema = w.StateSchema
		if w.IDPub != "" {
			resp.PublicKey = w.IDPub
		}
		if n.ring == nil {
			resp.Status = w.Status
		}
	}
	if exp, _, ok := m.cp.LeaseExpiry(n.id); ok && n.kind == model.KindRing {
		resp.LeaseExpiresAt = &exp
	}
	return resp
}

func (n *simNode) response() *model.SimNodeResponse {
	out := &model.SimNodeResponse{
		Kind:         n.kind,
		WorkloadID:   n.id,
		Label:        n.label,
		PublicKey:    n.pubHex,
		EnrollmentID: n.enrollmentID,
		Status:       n.status,
		LeaseID:      n.leaseID,
	}
	if n.ring != nil {
		out.RequestID = n.ring.requestID
		if n.ring.pending {
			out.Status = model.StatusPending
		} else {
			out.Status = model.StatusActive
		}
	}
	return out
}

func (m *simManager) ListNodes() []model.SimNodeResponse {
	m.mu.Lock()
	nodes := make([]*simNode, 0, len(m.nodes))
	for _, n := range m.nodes {
		nodes = append(nodes, n)
	}
	m.mu.Unlock()
	out := []model.SimNodeResponse{}
	for _, n := range nodes {
		// Enrich with the live core record (position/state may have been
		// patched through the admin API or by command effects).
		out = append(out, *m.enrichNode(n))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].WorkloadID < out[j].WorkloadID
	})
	return out
}

func (m *simManager) node(kind string, id int) *simNode {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.nodes[model.WorkloadKey(kind, id)]
}

// Link wires an rx to a device (and optionally the device's on-select action).
func (m *simManager) Link(req model.SimLinkRequest) (*model.Workload, error) {
	// Steps:
	//  1. Link rx.device_id to the device.
	//  2. When on_select_action is set, patch it on the device (the action
	//     BeginSelect executes at bind lives on the device record).
	deviceID := req.DeviceID
	w, err := m.cp.PatchWorkload(model.KindRx, req.RxID, nil, nil, nil, false, false,
		&deviceID, true, nil)
	if err != nil {
		return nil, err
	}
	if req.OnSelectAction != nil {
		if _, err := m.cp.PatchWorkload(model.KindDevice, req.DeviceID, nil, nil, nil, false, false,
			nil, false, req.OnSelectAction); err != nil {
			return nil, err
		}
	}
	return w, nil
}

// RingIR returns the ring actor's next rolling-IR id.
func (m *simManager) RingIR(ringID int) (*model.SimIRResponse, error) {
	node := m.node(model.KindRing, ringID)
	if node == nil || node.ring == nil {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "unknown sim ring")
	}
	irID, counter := node.ring.nextIR()
	return &model.SimIRResponse{RingID: ringID, IRID: irID, Counter: counter}, nil
}

func mapFrame(m map[string]any, out any) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// ConnectEdge opens the sim edge stream for ringID, reports link stats and,
// when the ring lease proof is pending, completes it over the stream.
func (m *simManager) ConnectEdge(edgeID, ringID int) error {
	// Steps:
	//  1. Resolve edge and ring actors (keys held in memory).
	//  2. Dial the edge stream and run the signed handshake.
	//  3. Start the relay pump (challenge -> ring sign -> result).
	//  4. Report link stats; if the ring lease is pending, send its proof
	//     and await the lease_ack before returning.
	m.mu.Lock()
	base := m.base
	m.mu.Unlock()
	if base == "" {
		return utils.Newf(http.StatusInternalServerError, utils.ErrInternal,
			"simulator dial address not configured")
	}
	edgeNode := m.node(model.KindEdge, edgeID)
	if edgeNode == nil {
		return utils.Newf(http.StatusNotFound, utils.ErrNotFound, "unknown sim edge")
	}
	ringNode := m.node(model.KindRing, ringID)
	if ringNode == nil || ringNode.ring == nil {
		return utils.Newf(http.StatusNotFound, utils.ErrNotFound, "unknown sim ring")
	}
	api := m.dialClient()
	conn, err := api.DialWS(model.KindEdge)
	if err != nil {
		return err
	}
	if err := conn.Handshake(model.KindEdge, edgeID, edgeNode.priv); err != nil {
		_ = conn.Close()
		return err
	}
	actor := &simEdge{
		ws:     conn,
		ring:   ringNode.ring,
		ringID: ringID,
		ackCh:  make(chan *model.LeaseAckFrame, 4),
		resCh:  make(chan *model.CommandResultFrame, 16),
	}
	m.mu.Lock()
	m.edges[edgeID] = actor
	m.mu.Unlock()
	m.patchMeta(model.KindEdge, edgeID, map[string]model.StateValue{
		"connected": model.BoolState(true),
		"rssi_dbm":  model.NumState(-52),
	})
	utils.Go(m.cp.Log, "sim edge pump", func() { m.pumpEdge(actor) })
	_ = conn.Send(model.LinkStatsFrame{Type: model.FrameLinkStats, Links: []model.LinkStat{
		{RingID: ringID, RSSI: -52, Connected: true}}})
	ringNode.ring.mu.Lock()
	pending := ringNode.ring.pending
	reqID := ringNode.ring.requestID
	ringNode.ring.mu.Unlock()
	if pending {
		if err := conn.Send(model.LeaseProofFrame{Type: model.FrameLeaseProof,
			RequestID: reqID, ProofSig: ringNode.ring.proofSig()}); err != nil {
			return err
		}
		select {
		case ack := <-actor.ackCh:
			if ack.Status != model.StatusActive {
				return fmt.Errorf("lease_ack not active: %+v", ack)
			}
			ringNode.ring.mu.Lock()
			ringNode.ring.pending = false
			ringNode.ring.mu.Unlock()
			node := m.node(model.KindRing, ringID)
			node.status = model.StatusActive
			node.leaseID = ack.LeaseID
		case <-time.After(8 * time.Second):
			return fmt.Errorf("timeout waiting for lease_ack")
		}
	}
	return nil
}

func (m *simManager) pumpEdge(e *simEdge) {
	for {
		f, err := e.ws.RecvMap()
		if err != nil {
			return
		}
		switch f["type"] {
		case model.FrameChallenge:
			var ch model.ChallengeFrame
			if err := mapFrame(f, &ch); err != nil {
				m.cp.Log.Warn("sim edge challenge decode failed", "err", err)
				return
			}
			sig, err := e.ring.signChallenge(ch)
			if err != nil {
				m.cp.Log.Warn("sim edge challenge sign failed", "err", err)
				return
			}
			if err := e.ws.Send(model.ChallengeResultFrame{Type: model.FrameChallengeResult,
				ChallengeID: ch.ChallengeID, Status: model.StatusOK, Sig: sig}); err != nil {
				return
			}
		case model.FrameLeaseAck:
			var ack model.LeaseAckFrame
			if err := mapFrame(f, &ack); err == nil {
				e.ackCh <- &ack
			}
		case model.FrameCommandResult:
			var res model.CommandResultFrame
			if err := mapFrame(f, &res); err == nil {
				e.resCh <- &res
			}
		}
	}
}

// ConnectRx opens the sim rx stream for rxID.
func (m *simManager) ConnectRx(rxID int) error {
	m.mu.Lock()
	base := m.base
	m.mu.Unlock()
	if base == "" {
		return utils.Newf(http.StatusInternalServerError, utils.ErrInternal,
			"simulator dial address not configured")
	}
	node := m.node(model.KindRx, rxID)
	if node == nil {
		return utils.Newf(http.StatusNotFound, utils.ErrNotFound, "unknown sim rx")
	}
	api := m.dialClient()
	conn, err := api.DialWS(model.KindRx)
	if err != nil {
		return err
	}
	if err := conn.Handshake(model.KindRx, rxID, node.priv); err != nil {
		_ = conn.Close()
		return err
	}
	m.mu.Lock()
	m.rxs[rxID] = &simRx{ws: conn}
	m.mu.Unlock()
	m.patchMeta(model.KindRx, rxID, map[string]model.StateValue{
		"connected": model.BoolState(true),
	})
	return nil
}

// SelectBind generates the ring's next IR id and sends one rx ir_select,
// awaiting the bound result and remembering the session for commands.
func (m *simManager) SelectBind(rxID, ringID int) (*model.RxSelectResponse, error) {
	// Steps:
	//  1. Resolve rx/ring actors and generate the next rolling IR id.
	//  2. Send ir_select with the next rx seq over the rx stream.
	//  3. Await the matching select_result (skipping steady frames such as
	//     session_expired); remember session_id when bound.
	m.mu.Lock()
	rx := m.rxs[rxID]
	m.mu.Unlock()
	if rx == nil {
		return nil, utils.Newf(http.StatusConflict, utils.ErrIDTaken, "sim rx not connected")
	}
	ringNode := m.node(model.KindRing, ringID)
	if ringNode == nil || ringNode.ring == nil {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "unknown sim ring")
	}
	irID, _ := ringNode.ring.nextIR()
	rx.mu.Lock()
	rx.seq++
	seq := rx.seq
	sendErr := rx.ws.Send(model.IRSelectFrame{Type: model.FrameIRSelect, IRID: irID, Seq: seq})
	rx.mu.Unlock()
	if sendErr != nil {
		return nil, sendErr
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if err := rx.ws.SetReadDeadline(deadline); err != nil {
			return nil, err
		}
		var f model.SelectResultFrame
		if err := rx.ws.Recv(&f); err != nil {
			return nil, fmt.Errorf("read select_result: %w", err)
		}
		if f.Type == model.FrameSelectResult && f.Seq == seq {
			_ = rx.ws.SetReadDeadline(time.Time{})
			if f.Status == model.StatusBound {
				m.mu.Lock()
				m.sessions[ringID] = simSession{sessionID: f.SessionID, rxID: rxID, deviceID: f.DeviceID}
				m.mu.Unlock()
			}
			return &model.RxSelectResponse{
				Status:      f.Status,
				DeviceID:    f.DeviceID,
				SessionID:   f.SessionID,
				ChallengeID: f.ChallengeID,
			}, nil
		}
	}
}

// Command sends one bound command via the ring's sim edge and awaits its result.
func (m *simManager) Command(ringID, action int, argHex string) (*model.CommandResultFrame, error) {
	// Steps:
	//  1. Resolve the ring's edge actor and stored bound session.
	//  2. Tag the frame with the next per-ring seq using the ring actor.
	//  3. Send over the edge stream and await the matching result.
	m.mu.Lock()
	session := m.sessions[ringID]
	var edge *simEdge
	for _, e := range m.edges {
		if e.ringID == ringID {
			edge = e
			break
		}
	}
	m.mu.Unlock()
	if edge == nil {
		return nil, utils.Newf(http.StatusConflict, utils.ErrIDTaken, "sim edge not connected for ring")
	}
	if session.sessionID == "" {
		return nil, utils.Newf(http.StatusConflict, utils.ErrIDTaken, "ring has no bound session (run select first)")
	}
	sessionID := session.sessionID
	ringNode := m.node(model.KindRing, ringID)
	if ringNode == nil || ringNode.ring == nil {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "unknown sim ring")
	}
	arg, err := hex.DecodeString(strings.TrimSpace(argHex))
	if err != nil && argHex != "" {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "arg_hex must be hex")
	}
	m.mu.Lock()
	m.seqs[ringID]++
	seq := m.seqs[ringID]
	m.mu.Unlock()
	frame := model.CommandFrame{
		Type:      model.FrameCommand,
		SessionID: sessionID,
		Seq:       seq,
		Action:    action,
		Arg:       hex.EncodeToString(arg),
		Tag:       ringNode.ring.commandTag(sessionID, seq, action, arg),
	}
	if err := edge.ws.Send(frame); err != nil {
		return nil, err
	}
	for {
		select {
		case res := <-edge.resCh:
			if res.Seq == seq {
				if res.Status == model.StatusAuthorized && session.deviceID != 0 {
					if dev, err := m.cp.GetWorkload(model.KindDevice, session.deviceID); err == nil {
						if delta := applySimAction(dev.State, action, arg); len(delta) > 0 {
							m.patchMeta(model.KindDevice, session.deviceID, delta)
						}
					}
				}
				return res, nil
			}
		case <-time.After(8 * time.Second):
			return nil, fmt.Errorf("timeout waiting for command_result seq=%d", seq)
		}
	}
}
