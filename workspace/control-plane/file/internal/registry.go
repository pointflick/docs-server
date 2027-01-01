// model.Workload registry: id allocation, CRUD, defensive copies, edge selection.
// Getters return deep copies so callers never alias registry state.
package controlplane

import (
	"fmt"
	"net/http"
	"sort"

	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

func (cp *ControlPlane) allocID(kind string, want *int) (int, error) {
	hi := 255
	if kind == model.KindRing {
		hi = 32
	}
	if want != nil {
		if *want < 1 || *want > hi {
			return 0, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "id out of range")
		}
		if _, taken := cp.workloads[model.WorkloadKey(kind, *want)]; taken {
			return 0, utils.Newf(http.StatusConflict, utils.ErrIDTaken, "workload id taken")
		}
		return *want, nil
	}
	i := cp.nextIDs[kind]
	for i <= hi {
		if _, taken := cp.workloads[model.WorkloadKey(kind, i)]; !taken {
			break
		}
		i++
	}
	if i > hi {
		return 0, utils.Newf(http.StatusConflict, utils.ErrIDTaken, "no ids free")
	}
	cp.nextIDs[kind] = i + 1
	return i, nil
}

// copyWorkload deep-copies a record so callers never alias registry state
// (all getters return copies; only WorkloadByNode hands out the live
// record for the transport's credential check, used read-only).

// copyWorkload deep-copies a record so callers never alias registry state
// (all getters return copies; only WorkloadByNode hands out the live
// record for the transport's credential check, used read-only).
func copyWorkload(w *model.Workload) *model.Workload {
	if w == nil {
		return nil
	}
	c := *w
	c.Scopes = append([]string(nil), w.Scopes...)
	c.AllowedDevices = append([]int(nil), w.AllowedDevices...)
	c.AllowedActions = append([]int(nil), w.AllowedActions...)
	if w.DeviceID != nil {
		v := *w.DeviceID
		c.DeviceID = &v
	}
	if w.Adapter != nil {
		a := *w.Adapter
		c.Adapter = &a
	}
	if w.Position != nil {
		p := *w.Position
		c.Position = &p
	}
	c.State = model.CopyState(w.State)
	c.StateSchema = append([]model.StateProperty(nil), w.StateSchema...)
	// Transient lease facts are handler-populated on copies only.
	c.LeaseExpiresAt = nil
	c.LeaseID = ""
	return &c
}

func copyEnrollDevice(d *model.EnrollDevice) *model.EnrollDevice {
	c := *d
	c.Kinds = append([]string(nil), d.Kinds...)
	if d.Device != nil {
		v := *d.Device
		c.Device = &v
	}
	if d.LastUsed != nil {
		v := *d.LastUsed
		c.LastUsed = &v
	}
	return &c
}

func (cp *ControlPlane) ListWorkloads(kind string) []*model.Workload {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	out := []*model.Workload{}
	for _, w := range cp.workloads {
		if kind == "" || w.Kind == kind {
			out = append(out, copyWorkload(w))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (cp *ControlPlane) GetWorkload(kind string, id int) (*model.Workload, error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	w, ok := cp.workloads[model.WorkloadKey(kind, id)]
	if !ok {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "workload not found")
	}
	return copyWorkload(w), nil
}

func (cp *ControlPlane) PatchWorkload(kind string, id int, label *string,
	allowedDevices, allowedActions []int, hasAD, hasAA bool,
	deviceID *int, hasDev bool, onSelect *int) (*model.Workload, error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	w, ok := cp.workloads[model.WorkloadKey(kind, id)]
	if !ok {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "workload not found")
	}
	if label != nil {
		w.Label = *label
	}
	if hasAD {
		w.AllowedDevices = allowedDevices
	}
	if hasAA {
		w.AllowedActions = allowedActions
	}
	if hasDev {
		w.DeviceID = deviceID
	}
	if onSelect != nil {
		w.OnSelectAction = *onSelect
	}
	cp.persistWorkload(w)
	return copyWorkload(w), nil
}

// PatchWorkloadMeta updates placement/state metadata (position, device
// type, advertised schema, merged state values). Nil fields are left
// unchanged. Merged state is validated against the effective schema.
func (cp *ControlPlane) PatchWorkloadMeta(kind string, id int, pos *model.Position,
	deviceType *string, state map[string]model.StateValue, schema []model.StateProperty) (*model.Workload, error) {
	// Steps:
	//  1. Resolve the workload (404 when unknown).
	//  2. Validate position finiteness and merged state vs effective schema.
	//  3. Apply fields, persist write-through, return a deep copy.
	cp.mu.Lock()
	defer cp.mu.Unlock()
	w, ok := cp.workloads[model.WorkloadKey(kind, id)]
	if !ok {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "workload not found")
	}
	if pos != nil && !pos.Valid() {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "position must be finite")
	}
	effectiveSchema := w.StateSchema
	if schema != nil {
		effectiveSchema = schema
	}
	merged := model.CopyState(w.State)
	if merged == nil && state != nil {
		merged = map[string]model.StateValue{}
	}
	for k, v := range state {
		merged[k] = v
	}
	if msg := model.ValidateState(effectiveSchema, merged); msg != "" {
		return nil, utils.Newf(http.StatusBadRequest, utils.ErrBadRequest, "%s", msg)
	}
	if pos != nil {
		p := *pos
		w.Position = &p
	}
	if deviceType != nil {
		w.DeviceType = *deviceType
	}
	if schema != nil {
		w.StateSchema = append([]model.StateProperty(nil), schema...)
	}
	if state != nil {
		w.State = merged
	}
	cp.persistWorkload(w)
	return copyWorkload(w), nil
}

// LeaseExpiry returns the active lease expiry and id for a ring.
func (cp *ControlPlane) LeaseExpiry(ringID int) (exp int64, leaseID string, ok bool) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	lease, exists := cp.leases[ringID]
	if !exists {
		return 0, "", false
	}
	return lease.Exp, fmt.Sprint(lease.LeaseID), true
}

func (cp *ControlPlane) GetEnrollment(id string) (*model.Enrollment, error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	e, ok := cp.enrollments[id]
	if !ok {
		return nil, utils.Newf(http.StatusNotFound, utils.ErrNotFound, "enrollment not found")
	}
	c := *e
	c.Pending = nil
	return &c, nil
}

func (cp *ControlPlane) WorkloadByNode(kind string, id int) *model.Workload {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	w, ok := cp.workloads[model.WorkloadKey(kind, id)]
	if !ok || w.Status == model.StatusRevoked {
		return nil
	}
	w.LastSeenAt = utils.Now()
	return w
}

// WorkloadActive reports whether kind/id exists and is not revoked.
func (cp *ControlPlane) WorkloadActive(kind string, id int) bool {
	return cp.WorkloadByNode(kind, id) != nil
}

// ---- JSON frame helpers -----------------------------------------------------------------

func (cp *ControlPlane) RecordLinkStats(edgeID int, links []model.LinkStat) {
	now := utils.Now()
	cp.mu.Lock()
	defer cp.mu.Unlock()
	for _, l := range links {
		cp.linkStats[[2]int{edgeID, l.RingID}] = &linkRec{l.RSSI, l.Connected, now}
	}
}

func (cp *ControlPlane) selectEdgeLocked(ringID int) (int, bool) {
	now := utils.Now()
	type cand struct {
		id  int
		rec *linkRec
	}
	var cands []cand
	for k, rec := range cp.linkStats {
		if k[1] == ringID && now-rec.TS <= 15 {
			cands = append(cands, cand{k[0], rec})
		}
	}
	if len(cands) == 0 {
		return 0, false
	}
	sort.Slice(cands, func(i, j int) bool {
		ci, cj := cands[i].rec.Connected, cands[j].rec.Connected
		if ci != cj {
			return ci
		}
		if cands[i].rec.RSSI != cands[j].rec.RSSI {
			return cands[i].rec.RSSI > cands[j].rec.RSSI
		}
		return cands[i].id < cands[j].id
	})
	return cands[0].id, true
}

// ---- rolling IR + bind -------------------------------------------------------------
