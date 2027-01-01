// Package controlplane Enrollment: operator whitelist, proof challenge, submit, registration.
// Trust rules: docs/03 (concepts) and docs/12 §1 (threats).
package controlplane

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"

	cryptoutil "github.com/pointflick/control-plane/internal/crypto"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

// CreateEnrollDevice whitelists a manually enrolled phone
// (source = manual).
func (cp *ControlPlane) CreateEnrollDevice(label, credID, pubHex string, kinds []string) (*model.EnrollDevice, error) {
	return cp.CreateEnrollDeviceWithSource(label, credID, pubHex, kinds, model.EnrollSourceManual)
}

// CreateEnrollDeviceWithSource whitelists an enrollment phone, recording
// how it was created (model.EnrollSource* constants).
func (cp *ControlPlane) CreateEnrollDeviceWithSource(label, credID, pubHex string, kinds []string, source string) (*model.EnrollDevice, error) {
	return cp.CreateEnrollDeviceFull(label, credID, pubHex, kinds, source, false, nil)
}

// CreateEnrollDeviceFull is CreateEnrollDeviceWithSource plus the Admin UI
// permission and optional self-reported device metadata (normalized; nil
// when all-empty).
func (cp *ControlPlane) CreateEnrollDeviceFull(label, credID, pubHex string, kinds []string, source string, adminUI bool, device *model.DeviceInfo) (*model.EnrollDevice, error) {
	if label == "" || credID == "" || pubHex == "" {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "label, credential_id, public_key required")
	}
	pub, err := hex.DecodeString(strings.ToLower(pubHex))
	if err != nil || len(pub) != 32 {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "public_key must be 32-byte hex")
	}
	if !model.KindsValid(kinds) {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "unknown kind in kinds")
	}
	cp.mu.Lock()
	defer cp.mu.Unlock()
	rec := &model.EnrollDevice{
		ID:        utils.RandHex("edv", 8),
		Label:     label,
		CredID:    credID,
		PubKey:    strings.ToLower(pubHex),
		Kinds:     kinds,
		Source:    source,
		AdminUI:   adminUI,
		Device:    normalizeDeviceInfo(device),
		Status:    model.StatusActive,
		CreatedAt: utils.Now(),
	}
	cp.enrollDevices[rec.ID] = rec
	cp.persistEnrollDevice(rec)
	cp.Log.Info("enrollment device whitelisted", "enroll_device_id", rec.ID,
		"label", rec.Label, "kinds", rec.Kinds, "source", rec.Source)
	return copyEnrollDevice(rec), nil
}

// normalizeDeviceInfo trims control characters and caps each field's
// length (rune-safe); returns nil when nothing usable remains.
func normalizeDeviceInfo(info *model.DeviceInfo) *model.DeviceInfo {
	if info == nil {
		return nil
	}
	clean := func(s string, max int) string {
		var b strings.Builder
		n := 0
		for _, r := range s {
			if r < 0x20 || r == 0x7f {
				continue
			}
			if n >= max {
				break
			}
			b.WriteRune(r)
			n++
		}
		return strings.TrimSpace(b.String())
	}
	out := &model.DeviceInfo{
		Model:    clean(info.Model, 80),
		OS:       clean(info.OS, 40),
		Browser:  clean(info.Browser, 60),
		Locale:   clean(info.Locale, 20),
		Timezone: clean(info.Timezone, 60),
	}
	if out.Model == "" && out.OS == "" && out.Browser == "" && out.Locale == "" && out.Timezone == "" {
		return nil
	}
	return out
}

// UpdateEnrollDevice edits an active enrollment device's label,
// authorized kinds, and/or Admin UI permission (nil field = unchanged;
// empty kinds = all kinds). Revoked devices cannot be edited.
func (cp *ControlPlane) UpdateEnrollDevice(id string, label *string, kinds *[]string, adminUI *bool) (*model.EnrollDevice, error) {
	if kinds != nil && !model.KindsValid(*kinds) {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "unknown kind in kinds")
	}
	cp.mu.Lock()
	defer cp.mu.Unlock()
	rec, ok := cp.enrollDevices[id]
	if !ok {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "enrollment device not found")
	}
	if rec.Status == model.StatusRevoked {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "enrollment device revoked")
	}
	if label != nil {
		trimmed := strings.TrimSpace(*label)
		if trimmed == "" {
			return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "label must not be empty")
		}
		rec.Label = trimmed
	}
	if kinds != nil {
		if len(*kinds) == 0 {
			rec.Kinds = nil
		} else {
			rec.Kinds = append([]string(nil), (*kinds)...)
		}
	}
	if adminUI != nil {
		rec.AdminUI = *adminUI
	}
	cp.persistEnrollDevice(rec)
	cp.Log.Info("enrollment device updated", "enroll_device_id", rec.ID,
		"label", rec.Label, "kinds", rec.Kinds)
	return copyEnrollDevice(rec), nil
}

// SetEnrollDeviceInfo records (or clears) self-reported device metadata
// for an existing enrollment device and persists the record.
func (cp *ControlPlane) SetEnrollDeviceInfo(id string, info *model.DeviceInfo) (*model.EnrollDevice, error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	rec, ok := cp.enrollDevices[id]
	if !ok {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "enrollment device not found")
	}
	rec.Device = normalizeDeviceInfo(info)
	cp.persistEnrollDevice(rec)
	return copyEnrollDevice(rec), nil
}

// activeEnrollDeviceLocked returns the active enrollment device or nil.
// Caller holds cp.mu.
func (cp *ControlPlane) activeEnrollDeviceLocked(id string) *model.EnrollDevice {
	dev, ok := cp.enrollDevices[id]
	if !ok || dev.Status != model.StatusActive {
		return nil
	}
	return dev
}

// EnrollDeviceActive reports whether id is a whitelisted, active
// enrollment device (used by transport auth/rate limiting to key buckets
// only on valid identities; unknown/revoked ids fall through to the 403).
func (cp *ControlPlane) EnrollDeviceActive(id string) bool {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	return cp.activeEnrollDeviceLocked(id) != nil
}

func (cp *ControlPlane) ListEnrollDevices() []*model.EnrollDevice {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	out := []*model.EnrollDevice{}
	for _, d := range cp.enrollDevices {
		if d.Status == model.StatusActive {
			out = append(out, copyEnrollDevice(d))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// RevokeEnrollDevice revokes the enrollment device's proof authority
// immediately. With cascade=false its recorded workloads stay registered
// as orphans traced by EnrollDeviceID; with cascade=true every not-yet-
// revoked workload it enrolled is revoked too (and counted in the response).
func (cp *ControlPlane) RevokeEnrollDevice(id string, cascade bool) (*model.EnrollDeviceRevokeResponse, error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	rec, ok := cp.enrollDevices[id]
	if !ok {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "enrollment device not found")
	}
	rec.Status = model.StatusRevoked
	cp.persistEnrollDevice(rec)
	revoked := 0
	if cascade {
		for _, w := range cp.workloads {
			if w.EnrollDeviceID == id && w.Status != model.StatusRevoked {
				cp.revokeWorkloadLocked(w)
				revoked++
			}
		}
	}
	cp.Log.Warn("enrollment device revoked", "enroll_device_id", id,
		"cascade_revoked_workloads", revoked)
	for n, p := range cp.proofNonces {
		if p.DeviceID == id {
			delete(cp.proofNonces, n)
		}
	}
	return &model.EnrollDeviceRevokeResponse{
		OK:               true,
		EnrollDeviceID:   id,
		Status:           model.StatusRevoked,
		RevokedWorkloads: revoked,
	}, nil
}

func (cp *ControlPlane) EnrollChallenge(deviceID, kind, digestHex string) (*model.EnrollChallengeResponse, error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	dev := cp.activeEnrollDeviceLocked(deviceID)
	if dev == nil {
		return nil, utils.Newf(http.StatusForbidden, utils.ErrDeviceNotWhitelisted, "enrollment device not whitelisted")
	}
	if !model.KindAllowed(dev.Kinds, kind) {
		return nil, utils.Newf(http.StatusForbidden, utils.ErrKindNotAuthorized, "kind not authorized for this device")
	}
	if !model.IsValidKind(kind) {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "unknown kind")
	}
	dg, err := hex.DecodeString(digestHex)
	if err != nil || len(dg) != 32 {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "submission_digest must be 32-byte hex")
	}
	nonce := utils.RandHex("", 16)[1:]
	exp := utils.Now() + model.ProofNonceTTLSeconds
	cp.proofNonces[nonce] = &proofNonce{DeviceID: deviceID, Kind: kind,
		Digest: strings.ToLower(digestHex), Expires: exp}
	return &model.EnrollChallengeResponse{Nonce: nonce, ExpiresAt: exp}, nil
}

// consumeProof verifies + burns a proof nonce. Caller holds cp.mu.
func (cp *ControlPlane) consumeProof(deviceID, nonce, digestHex, proofHex string) error {
	rec, ok := cp.proofNonces[nonce]
	delete(cp.proofNonces, nonce)
	if !ok {
		return utils.Newf(http.StatusForbidden, utils.ErrProofInvalid, "unknown or reused proof nonce")
	}
	if rec.Expires < utils.Now() {
		return utils.Newf(http.StatusForbidden, utils.ErrProofInvalid, "proof nonce expired")
	}
	if rec.DeviceID != deviceID || rec.Digest != strings.ToLower(digestHex) {
		return utils.Newf(http.StatusForbidden, utils.ErrProofInvalid, "proof not bound to this submission/device")
	}
	dev := cp.activeEnrollDeviceLocked(deviceID)
	if dev == nil {
		return utils.Newf(http.StatusForbidden, utils.ErrDeviceNotWhitelisted, "enrollment device revoked")
	}
	sig, err1 := hex.DecodeString(proofHex)
	pub, err2 := hex.DecodeString(dev.PubKey)
	nb, _ := hex.DecodeString(nonce)
	dg, _ := hex.DecodeString(digestHex)
	if err1 != nil || err2 != nil || !ed25519.Verify(ed25519.PublicKey(pub), append(nb, dg...), sig) {
		return utils.Newf(http.StatusForbidden, utils.ErrProofInvalid, "enrollment-device proof invalid")
	}
	t := utils.Now()
	dev.LastUsed = &t
	cp.persistEnrollDevice(dev)
	return nil
}

// ---- workloads / enrollment -------------------------------------------------

type EnrollBody struct {
	Kind           string
	ID             *int
	Label          string
	Scopes         []string
	PubHex         string
	SigHex         string
	EnrollDeviceID string
	ProofNonce     string
	EnrollProof    string
	Adapter        *model.Adapter
	DeviceType     string
	Position       *model.Position
	State          map[string]model.StateValue
	StateSchema    []model.StateProperty
}

func (cp *ControlPlane) SubmitEnroll(b EnrollBody) (*model.EnrollResponse, error) {
	// Steps:
	//  1. Validate kind/label/pubkey shape.
	//  2. Consume the single-use enrollment-device proof (whitelist,
	//     nonce freshness, digest binding, signature).
	//  3. Verify the workload's own signature over the canonical bytes.
	//  4. Register the workload (ring: pending + lease mint, step 4b).
	if !model.IsValidKind(b.Kind) {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "unknown kind")
	}
	if len(b.Label) < 1 || len(b.Label) > 64 {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "label must be 1..64 chars")
	}
	scopes := b.Scopes
	if scopes == nil {
		scopes = model.DefaultScopes[b.Kind]
	}
	var pub []byte
	if b.PubHex != "" {
		var err error
		pub, err = hex.DecodeString(strings.ToLower(b.PubHex))
		if err != nil || len(pub) != 32 {
			return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "id_pub must be 32-byte hex")
		}
	}
	if b.Kind != model.KindDevice && len(pub) == 0 {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "id_pub required for this kind")
	}
	idVal := 0
	if b.ID != nil {
		idVal = *b.ID
	}
	digest := cryptoutil.EnrollmentDigest(b.Kind, idVal, b.Label, scopes, pub)
	cp.mu.Lock()
	defer cp.mu.Unlock()
	if err := cp.consumeProof(b.EnrollDeviceID, b.ProofNonce, hex.EncodeToString(digest), b.EnrollProof); err != nil {
		return nil, err
	}
	if b.Kind != model.KindDevice {
		sig, err := hex.DecodeString(strings.ToLower(b.SigHex))
		canon := cryptoutil.CanonicalEnrollment(b.Kind, idVal, b.Label, scopes, pub)
		if err != nil || len(sig) != 64 || !ed25519.Verify(ed25519.PublicKey(pub), canon, sig) {
			return nil, utils.Newf(http.StatusForbidden, utils.ErrProofInvalid, "workload signature invalid")
		}
	}
	if msg := model.ValidateState(b.StateSchema, b.State); msg != "" {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "%s", msg)
	}
	if b.Position != nil && !b.Position.Valid() {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "position must be finite")
	}
	return cp.registerLocked(b.Kind, b.ID, b.Label, scopes, strings.ToLower(b.PubHex), b.Adapter,
		b.DeviceType, b.Position, b.State, b.StateSchema, b.EnrollDeviceID)
}

func (cp *ControlPlane) registerLocked(kind string, want *int, label string,
	scopes []string, pubHex string, adapter *model.Adapter,
	deviceType string, pos *model.Position, state map[string]model.StateValue,
	schema []model.StateProperty, enrollDeviceID string) (*model.EnrollResponse, error) {
	// 1. Reject a public key already registered on any workload.
	if pubHex != "" && cp.pubOwner[pubHex] {
		return nil, utils.Newf(http.StatusConflict, utils.ErrIDTaken, "public key already registered")
	}
	// 2. Allocate the workload id: honour a requested id (range 1..32 for
	//    rings, 1..255 otherwise) or pick the next free id; conflict if taken
	//    or exhausted.
	wid, err := cp.allocID(kind, want)
	if err != nil {
		return nil, err
	}
	// 3. Build the canonical workload record with copied scopes (callers
	//    keep ownership of their slices), epoch 0, active status, the
	//    provided adapter (device kinds only), any device-advertised
	//    placement/state metadata, and the authorizing enrollment device
	//    traced for audit/orphan handling.
	now := utils.Now()
	w := &model.Workload{
		Kind:           kind,
		ID:             wid,
		Label:          label,
		Scopes:         append([]string{}, scopes...),
		Epoch:          0,
		Status:         model.StatusActive,
		IDPub:          pubHex,
		EnrollDeviceID: enrollDeviceID,
		Adapter:        adapter,
		DeviceType:     deviceType,
		Position:       pos,
		State:          model.CopyState(state),
		StateSchema:    append([]model.StateProperty(nil), schema...),
		CreatedAt:      now,
		LastSeenAt:     now,
	}
	// 4. Insert the workload into the registry keyed by "kind/id" and claim
	//    the public-key ownership entry when the workload has a key.
	cp.workloads[model.WorkloadKey(kind, wid)] = w
	if pubHex != "" {
		cp.pubOwner[pubHex] = true
	}
	// 5. Create the lasting enrollment audit record (default registered
	//    state, default enrollment TTL) and index it by enrollment id.
	e := &model.Enrollment{
		ID:         utils.RandHex("enr", 8),
		Status:     model.StatusRegistered,
		Kind:       kind,
		WorkloadID: wid,
		Label:      label,
		Scopes:     append([]string{}, scopes...),
		CreatedAt:  now,
		ExpiresAt:  now + model.DefaultEnrollmentTTLSeconds,
	}
	cp.enrollments[e.ID] = e
	// 6. Ring branch: a ring's enrollment is only pending until its lease
	//    proof arrives, so mint its first lease now and attach the mint to
	//    the enrollment for the edge/BLE lease exchange.
	if kind == model.KindRing {
		mint, lease := cp.mintLeaseLocked(w, pubHex)
		e.Status = model.StatusPending
		e.ExpiresAt = now + model.PendingTTLSeconds
		e.Pending = mint
		mint.EnrollmentID = e.ID
		// Write both records through to BoltDB, count the pending enrollment
		// and return the lease fields in the enrollment response.
		cp.persistWorkload(w)
		cp.persistEnrollment(e)
		cp.Metrics.Enrollment(kind, model.StatusPending)
		return &model.EnrollResponse{
			EnrollmentID: e.ID,
			Status:       model.StatusPending,
			Kind:         kind,
			WorkloadID:   wid,
			Label:        label,
			Scopes:       scopes,
			LeaseBlob:    hex.EncodeToString(lease.Blob),
			Nonce0:       lease.Nonce0,
			LeaseID:      fmt.Sprint(lease.LeaseID),
			RequestID:    mint.RequestID,
			CreatedAt:    now,
			ExpiresAt:    now + model.PendingTTLSeconds,
		}, nil
	}
	// 7. Non-ring branch (rx/edge/device): mark the enrollment registered at
	//    now, persist workload + enrollment, record the metric and log the
	//    registration before returning the typed 201 response.
	t := now
	e.RegisteredAt = &t
	cp.persistWorkload(w)
	cp.persistEnrollment(e)
	cp.Metrics.Enrollment(kind, model.StatusRegistered)
	cp.Log.Info("workload registered", "kind", kind, "id", wid, "label", label)
	return &model.EnrollResponse{
		EnrollmentID: e.ID,
		Status:       model.StatusRegistered,
		Kind:         kind,
		WorkloadID:   wid,
		Label:        label,
		Scopes:       scopes,
		CreatedAt:    now,
		ExpiresAt:    e.ExpiresAt,
		RegisteredAt: e.RegisteredAt,
	}, nil
}

// ---- leases -------------------------------------------------------------------
