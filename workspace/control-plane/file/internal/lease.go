// model.Lease minting and proof exchange (docs/01 §1, docs/09 edge stream).
// Payload: 84-byte LE struct + 64-byte Ed25519 signature = 148-byte blob.
package controlplane

import (
	"crypto/ed25519"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"

	cryptoutil "github.com/pointflick/control-plane/internal/crypto"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

// ringLeaseCurrent reports whether lease belongs to the active ring at
// the lease's epoch (ignores wall-clock expiry).
func ringLeaseCurrent(lease *model.Lease, ring *model.Workload) bool {
	return lease != nil && ring != nil && ring.Status == model.StatusActive && ring.Epoch == lease.Epoch
}

// ringLeaseLive reports whether lease is current and not yet expired.
func ringLeaseLive(lease *model.Lease, ring *model.Workload, now int64) bool {
	return ringLeaseCurrent(lease, ring) && lease.Exp > now
}

func (cp *ControlPlane) mintLeaseLocked(w *model.Workload, ephPubHex string) (*model.Mint, *model.Lease) {
	scopesBits := model.ScopeMask(w.Scopes)
	leaseID := binary.LittleEndian.Uint64(utils.RandBytes(8))
	irKey := utils.RandBytes(32)
	nonce0 := utils.RandBytes(16)
	exp := utils.Now() + cp.LeaseTTLS
	ephPub, _ := hex.DecodeString(ephPubHex) // validated 32B by callers
	// Wire layout (docs/01): version, ring_id, scopes, epoch, exp,
	// lease_id, eph_pub, ir_key — fixed little-endian, 84 bytes total.
	payload := make([]byte, 0, 84)
	payload = append(payload, 1)
	payload = append(payload, byte(w.ID)) // #nosec G115 -- ring_id validated 1..32 at allocation
	payload = binary.LittleEndian.AppendUint16(payload, scopesBits)
	payload = binary.LittleEndian.AppendUint32(payload, w.Epoch)
	payload = binary.LittleEndian.AppendUint32(payload, uint32(exp)) // #nosec G115 -- unix seconds fit u32 until 2106
	payload = binary.LittleEndian.AppendUint64(payload, leaseID)
	payload = append(payload, ephPub...)
	payload = append(payload, irKey...)
	if len(payload) != 84 {
		panic(fmt.Sprintf("lease payload is %d bytes, want 84", len(payload)))
	}
	sig := ed25519.Sign(cp.IssSeed, payload)
	lease := &model.Lease{
		RingID:         w.ID,
		LeaseID:        leaseID,
		Epoch:          w.Epoch,
		Exp:            exp,
		EphPub:         ephPubHex,
		IrKey:          irKey,
		Blob:           append(payload, sig...),
		Nonce0:         hex.EncodeToString(nonce0),
		LastCounter:    -1,
		CounterReserve: -1,
		Scopes:         scopesBits,
	}
	mint := &model.Mint{
		RequestID: utils.RandHex("req", 8),
		Lease:     lease,
		RingID:    w.ID,
		ExpiresAt: utils.Now() + model.PendingTTLSeconds,
	}
	cp.pendingLeases[mint.RequestID] = mint
	cp.Metrics.Lease("minted")
	return mint, lease
}

type LeaseReqBody struct {
	RingID         *int
	Label          string
	EphPub         string
	EnrollDeviceID string
	ProofNonce     string
	EnrollProof    string
	RequestID      string
}

func (cp *ControlPlane) LeaseRequest(edgeID int, b LeaseReqBody) (*model.LeaseResponseFrame, error) {
	// Steps:
	//  1. Validate the ring ephemeral public key.
	//  2. Recompute the submission digest and consume the enrollment proof.
	//  3. Find or create the (pending) ring workload.
	//  4. model.Mint the lease and return lease_response for BLE relay.
	ephPub, err := hex.DecodeString(strings.ToLower(b.EphPub))
	if err != nil || len(ephPub) != 32 {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "eph_pub must be 32-byte hex")
	}
	label := b.Label
	if label == "" {
		label = model.KindRing
	}
	scopes := model.DefaultScopes[model.KindRing]
	idVal := 0
	if b.RingID != nil {
		idVal = *b.RingID
	}
	digest := cryptoutil.EnrollmentDigest(model.KindRing, idVal, label, scopes, ephPub)
	cp.mu.Lock()
	defer cp.mu.Unlock()
	if err := cp.consumeProof(b.EnrollDeviceID, b.ProofNonce, hex.EncodeToString(digest), b.EnrollProof); err != nil {
		return nil, err
	}
	ringID := idVal
	var w *model.Workload
	if b.RingID != nil {
		w = cp.workloads[model.WorkloadKey(model.KindRing, ringID)]
		if w != nil && w.Status == model.StatusRevoked {
			return nil, utils.Newf(http.StatusForbidden, utils.ErrIdentityRevoked, "ring revoked")
		}
		if w != nil && w.IDPub != strings.ToLower(b.EphPub) {
			return nil, utils.Newf(http.StatusConflict, utils.ErrIDTaken, "ring id held by another key")
		}
	}
	if w == nil {
		if cp.pubOwner[strings.ToLower(b.EphPub)] {
			return nil, utils.Newf(http.StatusConflict, utils.ErrIDTaken, "public key already registered")
		}
		wid, err := cp.allocID(model.KindRing, b.RingID)
		if err != nil {
			return nil, err
		}
		now := utils.Now()
		w = &model.Workload{
			Kind:           model.KindRing,
			ID:             wid,
			Label:          label,
			Scopes:         append([]string{}, scopes...),
			Status:         model.StatusPending,
			DeviceType:     model.KindRing,
			IDPub:          strings.ToLower(b.EphPub),
			EnrollDeviceID: b.EnrollDeviceID,
			CreatedAt:      now,
			LastSeenAt:     now,
		}
		cp.workloads[model.WorkloadKey(model.KindRing, wid)] = w
		cp.pubOwner[strings.ToLower(b.EphPub)] = true
		e := &model.Enrollment{
			ID:         utils.RandHex("enr", 8),
			Status:     model.StatusPending,
			Kind:       model.KindRing,
			WorkloadID: wid,
			Label:      label,
			Scopes:     append([]string{}, scopes...),
			CreatedAt:  now,
			ExpiresAt:  now + model.PendingTTLSeconds,
		}
		cp.enrollments[e.ID] = e
		cp.persistWorkload(w)
		cp.persistEnrollment(e)
	}
	// re-mint for an existing active ring keeps it active on proof; a fresh
	// ring stays pending until its lease proof verifies.
	mint, lease := cp.mintLeaseLocked(w, strings.ToLower(b.EphPub))
	for _, e := range cp.enrollments {
		if e.Kind == model.KindRing && e.WorkloadID == w.ID && e.Status == model.StatusPending {
			mint.EnrollmentID = e.ID
			e.Pending = mint
			break
		}
	}
	rid := b.RequestID
	if rid == "" {
		rid = mint.RequestID
	}
	mint.ClientRequestID = rid
	cp.pendingLeases[rid] = mint
	w.LastSeenAt = utils.Now()
	return &model.LeaseResponseFrame{Type: model.FrameLeaseResponse, RequestID: rid,
		LeaseBlob: hex.EncodeToString(lease.Blob), Nonce0: lease.Nonce0,
		LeaseID: fmt.Sprint(lease.LeaseID)}, nil
}

func (cp *ControlPlane) LeaseProof(requestID, proofSigHex string) *model.LeaseAckFrame {
	// Steps: 1. consume the pending mint (single-use), 2. verify the ring
	// proof_sig over (lease_id || nonce_0), 3. activate + atomic swap.
	cp.mu.Lock()
	defer cp.mu.Unlock()
	mint := cp.pendingLeases[requestID]
	if mint == nil {
		cp.Metrics.Lease(model.StatusRejected)
		return &model.LeaseAckFrame{Type: model.FrameLeaseAck, RequestID: requestID,
			Status: model.StatusRejected, Reason: "expired_or_unknown"}
	}
	delete(cp.pendingLeases, mint.RequestID)
	delete(cp.pendingLeases, mint.ClientRequestID)
	if mint.ExpiresAt < utils.Now() {
		cp.Metrics.Lease(model.StatusRejected)
		return &model.LeaseAckFrame{Type: model.FrameLeaseAck, RequestID: requestID,
			Status: model.StatusRejected, Reason: "expired_or_unknown"}
	}
	lease := mint.Lease
	msg := cryptoutil.LeaseProofMessage(lease.LeaseID, mustHex(lease.Nonce0))
	sig, _ := hex.DecodeString(proofSigHex)
	pub, _ := hex.DecodeString(lease.EphPub)
	if !ed25519.Verify(ed25519.PublicKey(pub), msg, sig) {
		cp.Metrics.Lease(model.StatusRejected)
		return &model.LeaseAckFrame{Type: model.FrameLeaseAck, RequestID: requestID,
			Status: model.StatusRejected, Reason: utils.ErrProofInvalid.Error()}
	}
	if w := cp.workloads[model.WorkloadKey(model.KindRing, mint.RingID)]; w != nil {
		w.Status = model.StatusActive
		w.IDPub = lease.EphPub
		w.LastSeenAt = utils.Now()
		cp.persistWorkload(w)
	}
	cp.leases[mint.RingID] = lease // atomic swap
	cp.persistLease(lease)
	cp.Metrics.Lease("activated")
	cp.Log.Info("lease activated", "ring_id", mint.RingID, "lease_id", lease.LeaseID, "exp", lease.Exp)
	if e := cp.enrollments[mint.EnrollmentID]; e != nil {
		t := utils.Now()
		e.Status = model.StatusRegistered
		e.RegisteredAt = &t
		e.Pending = nil
		cp.persistEnrollment(e)
	}
	exp := lease.Exp
	return &model.LeaseAckFrame{Type: model.FrameLeaseAck, RequestID: requestID,
		Status: model.StatusActive, LeaseID: fmt.Sprint(lease.LeaseID), Exp: &exp}
}

func mustHex(s string) []byte { b, _ := hex.DecodeString(s); return b }

// ---- revocation / expiry -------------------------------------------------------
