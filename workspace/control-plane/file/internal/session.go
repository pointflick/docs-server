// Rolling-IR selection, bind challenge, bound sessions and commands
// (docs/01 §2, docs/12 §4-§7). Revocation also lives here because it ends
// bindings and cancels pending binds.
package controlplane

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"sort"

	cryptoutil "github.com/pointflick/control-plane/internal/crypto"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

func (cp *ControlPlane) RevokeWorkload(kind string, id int) (*model.RevokeResponse, error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	w, ok := cp.workloads[model.WorkloadKey(kind, id)]
	if !ok {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "workload not found")
	}
	cp.revokeWorkloadLocked(w)
	return &model.RevokeResponse{OK: true, Kind: kind, ID: id,
		Epoch: w.Epoch, Status: model.StatusRevoked}, nil
}

// revokeWorkloadLocked revokes w (caller holds cp.mu): status + ring lease
// teardown, pending-bind cancellation, and binding termination.
func (cp *ControlPlane) revokeWorkloadLocked(w *model.Workload) {
	kind, id := w.Kind, w.ID
	w.Status = model.StatusRevoked
	cp.Log.Warn("workload revoked", "kind", kind, "id", id, "epoch", w.Epoch)
	cp.persistWorkload(w)
	if kind == model.KindRing {
		w.Epoch++
		cp.persistWorkload(w)
		delete(cp.leases, id)
		cp.persistDeleteLease(id)
		for rid, m := range cp.pendingLeases {
			if m.RingID == id {
				delete(cp.pendingLeases, rid)
			}
		}
		for _, p := range cp.pendingBinds {
			if p.RingID == id {
				cp.cancelPendingLocked(p, model.StatusExpired)
			}
		}
		for rxID, b := range cp.bindings {
			if b.RingID == id {
				cp.endBindingLocked(rxID, model.StatusRevoked)
			}
		}
	}
	if kind == model.KindRx {
		cp.endBindingLocked(id, model.StatusRevoked)
	}
}

func (cp *ControlPlane) endBindingLocked(rxID int, reason string) *model.Binding {
	b, ok := cp.bindings[rxID]
	if !ok {
		return nil
	}
	delete(cp.bindings, rxID)
	delete(cp.bySession, b.SessionID)
	cp.Metrics.SetBindings(len(cp.bindings))
	if cp.Notifier != nil {
		cp.Notifier.SessionExpired(rxID, reason)
	}
	return b
}

func (cp *ControlPlane) EndBinding(rxID int, reason string) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	cp.endBindingLocked(rxID, reason)
}

func (cp *ControlPlane) ExpireBindings() {
	now := utils.Now()
	cp.mu.Lock()
	defer cp.mu.Unlock()
	for rxID, b := range cp.bindings {
		lease := cp.leases[b.RingID]
		ring := cp.workloads[model.WorkloadKey(model.KindRing, b.RingID)]
		stale := now-b.LastActivity > cp.BindIdleS || !ringLeaseLive(lease, ring, now)
		if stale {
			cp.Log.Info("binding expired", "rx_id", rxID, "ring_id", b.RingID)
			cp.endBindingLocked(rxID, model.StatusExpired)
		}
	}
}

// ---- edge selection --------------------------------------------------------------

func (cp *ControlPlane) rollingLookupLocked(irHex string) (*model.Lease, int64, bool) {
	target, err := hex.DecodeString(irHex)
	if err != nil || len(target) != 8 {
		return nil, 0, false
	}
	now := utils.Now()
	ids := make([]int, 0, len(cp.leases))
	for id := range cp.leases {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		lease := cp.leases[id]
		ring := cp.workloads[model.WorkloadKey(model.KindRing, lease.RingID)]
		if !ringLeaseLive(lease, ring, now) {
			continue
		}
		for c := lease.LastCounter + 1; c <= lease.LastCounter+model.RollingW; c++ {
			var cb [8]byte
			binary.LittleEndian.PutUint64(cb[:], uint64(c)) // #nosec G115 -- counters start at 0 and only increase
			m := hmac.New(sha256.New, lease.IrKey)
			m.Write(cb[:])
			if bytes.Equal(m.Sum(nil)[:8], target) {
				lease.LastCounter = c
				if c > lease.CounterReserve {
					// Persist the next reserve block BEFORE further
					// accepts: a crash skips unused counters, never reuses.
					lease.CounterReserve = c + model.CounterReserveBlock
					cp.persistLease(lease)
				}
				return lease, c, true
			}
		}
	}
	return nil, 0, false
}

// BeginSelect returns (pending, result, isPending).

// BeginSelect returns (pending, result, isPending).
func (cp *ControlPlane) BeginSelect(rxID int, irHex string) (*model.PendingBind, *model.BindOutcome, bool) {
	// Steps:
	//  1. Resolve the rx and its linked device (registry, not the wire).
	//  2. Trial-HMAC the rolling id over active leases (window W=16).
	//  3. Authorize: lease scope/expiry, ring->device and device actions.
	//  4. Existing binding? Same ring/device = no-op; else deny (no rebind).
	//  5. Pick the strongest fresh edge; open a pending bind challenge.
	cp.mu.Lock()
	defer cp.mu.Unlock()
	rx := cp.workloads[model.WorkloadKey(model.KindRx, rxID)]
	if rx == nil || rx.Status == model.StatusRevoked {
		return nil, &model.BindOutcome{Status: model.StatusDenied, Reason: "unknown_rx"}, false
	}
	if rx.DeviceID == nil {
		return nil, &model.BindOutcome{Status: model.StatusDenied, Reason: "no_device_linked"}, false
	}
	deviceID := *rx.DeviceID
	device := cp.workloads[model.WorkloadKey(model.KindDevice, deviceID)]
	if device == nil || device.Status == model.StatusRevoked {
		return nil, &model.BindOutcome{Status: model.StatusDenied, Reason: "no_device_linked"}, false
	}
	lease, _, ok := cp.rollingLookupLocked(irHex)
	if !ok {
		return nil, &model.BindOutcome{Status: model.StatusDenied, Reason: "unknown_ir_id"}, false
	}
	ring := cp.workloads[model.WorkloadKey(model.KindRing, lease.RingID)]
	if !model.HasScope(lease.Scopes, model.ScopeSignChallenge) {
		return nil, &model.BindOutcome{Status: model.StatusDenied, Reason: "scope"}, false
	}
	if ring.AllowedDevices != nil && !slices.Contains(ring.AllowedDevices, deviceID) {
		return nil, &model.BindOutcome{Status: model.StatusDenied, Reason: "device_not_allowed"}, false
	}
	action := device.OnSelectAction
	if action != 0 && device.AllowedActions != nil && !slices.Contains(device.AllowedActions, action) {
		return nil, &model.BindOutcome{Status: model.StatusDenied, Reason: "device_not_allowed"}, false
	}
	if bound, exists := cp.bindings[rxID]; exists {
		if bound.RingID == ring.ID && bound.DeviceID == deviceID {
			bound.LastActivity = utils.Now()
			return nil, &model.BindOutcome{Status: model.StatusBound, DeviceID: deviceID,
				SessionID: bound.SessionID, ChallengeID: bound.SessionID}, false
		}
		cp.endBindingLocked(rxID, "ring_mismatch")
		return nil, &model.BindOutcome{Status: model.StatusDenied, Reason: "ring_mismatch"}, false
	}
	edgeID, ok := cp.selectEdgeLocked(ring.ID)
	if !ok {
		return nil, &model.BindOutcome{Status: model.StatusDenied, Reason: "ring_offline"}, false
	}
	sessionID := utils.RandHex("ses", 8)
	challengeID := utils.RandHex("chk", 8)
	nonce := utils.RandBytes(16)
	pending := &model.PendingBind{
		ChallengeID: challengeID,
		SessionID:   sessionID,
		RxID:        rxID,
		RingID:      ring.ID,
		LeaseID:     lease.LeaseID,
		DeviceID:    deviceID,
		Action:      action,
		Nonce:       hex.EncodeToString(nonce),
		EdgeID:      edgeID,
		EphPub:      lease.EphPub,
		IrKey:       lease.IrKey,
		ExpiresAt:   utils.Now() + cp.ChallengeTTLS,
		Done:        make(chan struct{}),
	}
	pending.Frame = model.ChallengeFrame{Type: model.FrameChallenge, ChallengeID: challengeID,
		SessionID: sessionID, LeaseID: fmt.Sprint(lease.LeaseID),
		RingID: ring.ID, Nonce: pending.Nonce, DeviceID: deviceID,
		Action: action, ExpiresAt: pending.ExpiresAt}
	cp.pendingBinds[challengeID] = pending
	if cp.EdgeTransport != nil && !cp.EdgeTransport.SendChallenge(edgeID, pending.Frame) {
		delete(cp.pendingBinds, challengeID)
		return nil, &model.BindOutcome{Status: model.StatusDenied, Reason: "ring_offline"}, false
	}
	return pending, nil, true
}

func (cp *ControlPlane) cancelPendingLocked(p *model.PendingBind, status string) {
	delete(cp.pendingBinds, p.ChallengeID)
	p.Finish(&model.BindOutcome{Status: status, DeviceID: p.DeviceID})
}

func (cp *ControlPlane) CompleteChallenge(challengeID, status, sigHex string) *model.BindOutcome {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	pending, ok := cp.pendingBinds[challengeID]
	if !ok {
		return nil // duplicate/unknown: ignored, never re-executes
	}
	delete(cp.pendingBinds, challengeID)
	if pending.ExpiresAt < utils.Now() {
		res := &model.BindOutcome{Status: model.StatusExpired, DeviceID: pending.DeviceID}
		pending.Finish(res)
		return res
	}
	if status != "ok" {
		res := &model.BindOutcome{Status: model.StatusDenied, DeviceID: pending.DeviceID, Reason: status}
		pending.Finish(res)
		return res
	}
	msg := cryptoutil.ChallengeMessage(mustHex(pending.Nonce),
		pending.DeviceID, pending.Action, pending.LeaseID)
	sig, _ := hex.DecodeString(sigHex)
	pub, _ := hex.DecodeString(pending.EphPub)
	if !ed25519.Verify(ed25519.PublicKey(pub), msg, sig) {
		res := &model.BindOutcome{Status: model.StatusDenied, DeviceID: pending.DeviceID, Reason: "bad_signature"}
		pending.Finish(res)
		return res
	}
	if pending.Action != 0 {
		if device := cp.workloads[model.WorkloadKey(model.KindDevice, pending.DeviceID)]; device != nil {
			cp.execute(device, pending.Action, nil)
		}
	}
	binding := &model.Binding{
		RxID:         pending.RxID,
		RingID:       pending.RingID,
		LeaseID:      pending.LeaseID,
		DeviceID:     pending.DeviceID,
		SessionID:    pending.SessionID,
		SessionKey:   cryptoutil.SessionKey(pending.IrKey, pending.SessionID),
		LastSeq:      0,
		LastActivity: utils.Now(),
		EdgeID:       pending.EdgeID,
	}
	cp.bindings[pending.RxID] = binding
	cp.bySession[pending.SessionID] = binding
	cp.Metrics.SetBindings(len(cp.bindings))
	res := &model.BindOutcome{Status: model.StatusBound, DeviceID: pending.DeviceID,
		SessionID: pending.SessionID, ChallengeID: pending.ChallengeID}
	cp.Log.Info("stream bound", "rx_id", pending.RxID, "ring_id", pending.RingID,
		"device_id", pending.DeviceID, "session_id", pending.SessionID)
	pending.Finish(res)
	return res
}

// CancelBind drops a pending bind whose transport timed out.

// CancelBind drops a pending bind whose transport timed out.
func (cp *ControlPlane) CancelBind(challengeID string) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	if p, ok := cp.pendingBinds[challengeID]; ok {
		cp.cancelPendingLocked(p, model.StatusTimeout)
	}
}

// ---- bound commands -----------------------------------------------------------------

func (cp *ControlPlane) HandleCommand(frame model.CommandFrame) *model.CommandResultFrame {
	// Steps:
	//  1. Duplicate (session, seq) replays the recorded result verbatim.
	//  2. model.Binding must exist and be live (lease/epoch/status current).
	//  3. seq strictly increasing; action in the device allowed set.
	//  4. Session tag verifies under the session key (rx never sees it).
	//  5. Execute via adapter, advance seq/activity, record the result.
	sessionID := frame.SessionID
	seq := frame.Seq
	action := frame.Action
	key := model.CommandKey(sessionID, seq)
	cp.mu.Lock()
	defer cp.mu.Unlock()
	if cached, ok := cp.commandResults[key]; ok {
		return &cached
	}
	b, ok := cp.bySession[sessionID]
	if !ok {
		return &model.CommandResultFrame{Type: model.FrameCommandResult, SessionID: sessionID,
			Seq: seq, Status: model.StatusDenied, Reason: "no_binding"}
	}
	deny := func(reason string) model.CommandResultFrame {
		cp.Metrics.Command(model.StatusDenied, reason)
		r := model.CommandResultFrame{Type: model.FrameCommandResult, SessionID: sessionID,
			Seq: seq, Status: model.StatusDenied, Reason: reason}
		cp.commandResults[key] = r
		cp.persistCommandResult(sessionID, seq, r)
		return r
	}
	device := cp.workloads[model.WorkloadKey(model.KindDevice, b.DeviceID)]
	ring := cp.workloads[model.WorkloadKey(model.KindRing, b.RingID)]
	lease := cp.leases[b.RingID]
	if device == nil || !ringLeaseLive(lease, ring, utils.Now()) {
		r := deny(model.StatusExpired)
		return &r
	}
	if seq <= b.LastSeq {
		r := deny("seq_replay")
		return &r
	}
	if !model.IsValidAction(action) {
		r := deny("action_not_allowed")
		return &r
	}
	if device.AllowedActions != nil && !slices.Contains(device.AllowedActions, action) {
		r := deny("action_not_allowed")
		return &r
	}
	arg, _ := hex.DecodeString(frame.Arg)
	expect := cryptoutil.CommandTag(b.SessionKey, sessionID, seq, action, arg)
	tag, _ := hex.DecodeString(frame.Tag)
	if !hmac.Equal(expect, tag) {
		r := deny("tag_invalid")
		return &r
	}
	cp.execute(device, action, arg)
	b.LastSeq = seq
	b.LastActivity = utils.Now()
	cp.Metrics.Command(model.StatusAuthorized, "")
	r := model.CommandResultFrame{Type: model.FrameCommandResult, SessionID: sessionID,
		Seq: seq, Status: model.StatusAuthorized}
	cp.commandResults[key] = r
	cp.persistCommandResult(sessionID, seq, r)
	return &r
}

// ---- stream identity ------------------------------------------------------------------
