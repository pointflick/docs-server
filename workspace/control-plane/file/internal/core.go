// Package controlplane ControlPlane state, construction, and device execution.
// All other core files operate on this state under cp.mu (an RWMutex-free
// single mutex keeps the workshop implementation simple and race-free;
// split lock domains only if profiling demands it).
package controlplane

import (
	"crypto/ed25519"
	"encoding/hex"
	"log/slog"
	"maps"
	"sync"

	"github.com/pointflick/control-plane/internal/db"
	"github.com/pointflick/control-plane/internal/metrics"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/ratelimit"
	"github.com/pointflick/control-plane/internal/utils"
)

type ControlPlane struct {
	AdminToken    string
	IssSeed       ed25519.PrivateKey
	IssPub        ed25519.PublicKey
	LeaseTTLS     int64
	BindIdleS     int64
	ChallengeTTLS int64
	Adapters      map[string]model.AdapterFunc
	ActionLog     []model.ActionRecord
	// Log is the structured logger for core decisions (info: enrollments,
	// leases, binds, revocations; warn: denials; debug: hot-path detail).
	// Defaults to slog.Default(); cmd assigns the configured logger.
	Log *slog.Logger
	// Store persists durable state (nil = in-memory only, workshop/tests).
	// Set via AttachStore before serving; mutations write through.
	Store db.Store
	// Metrics is the Prometheus registry for this instance (never nil
	// after NewControlPlane; methods are nil-safe regardless).
	Metrics *metrics.Metrics
	// Transport seams (conn.go): EdgeTransport delivers bind challenges,
	// Notifier reports binding expiry. Both may be nil (caller drives
	// delivery / expiry is silent). Server implements both in prod.
	EdgeTransport EdgeTransport
	Notifier      RxNotifier
	ifaceAdapters map[string]DeviceAdapter

	mu sync.Mutex
	// rates is per-process token-bucket state (reset on restart is safe).
	rates *ratelimit.RateLimiter
	// Durable maps: written through to Store on every mutation and
	// restored by AttachStore (enrollDevices, enrollments, workloads,
	// active leases, commandResults). pubOwner/nextIDs are derived
	// indexes rebuilt on load, never stored.
	enrollDevices  map[string]*model.EnrollDevice
	enrollments    map[string]*model.Enrollment
	workloads      map[string]*model.Workload // kind/id
	pubOwner       map[string]bool            // pubhex (derived, global)
	leases         map[int]*model.Lease       // active leases only
	commandResults map[string]model.CommandResultFrame
	nextIDs        map[string]int // derived on load
	// Ephemeral maps: per-process only, fail-closed on restart (clients
	// reconnect/re-handshake/re-bind; proof nonces and pending mints are
	// single-use within seconds).
	proofNonces   map[string]*proofNonce
	pendingLeases map[string]*model.Mint
	linkStats     map[[2]int]*linkRec    // edgeID, ringID (15 s TTL by design)
	bindings      map[int]*model.Binding // rxID
	bySession     map[string]*model.Binding
	pendingBinds  map[string]*model.PendingBind
}

func NewControlPlane(adminToken string, seed []byte, adapters map[string]model.AdapterFunc) *ControlPlane {
	if adminToken == "" {
		adminToken = hex.EncodeToString(utils.RandBytes(16))
	}
	if len(seed) != 32 {
		seed = utils.RandBytes(32)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	return &ControlPlane{
		AdminToken:     adminToken,
		IssSeed:        priv,
		IssPub:         priv.Public().(ed25519.PublicKey),
		LeaseTTLS:      model.DefaultLeaseTTLSeconds,
		BindIdleS:      60,
		ChallengeTTLS:  30,
		Adapters:       adapters,
		Log:            slog.Default(),
		Metrics:        metrics.New(),
		ifaceAdapters:  map[string]DeviceAdapter{},
		rates:          ratelimit.NewRateLimiter(),
		enrollDevices:  map[string]*model.EnrollDevice{},
		proofNonces:    map[string]*proofNonce{},
		enrollments:    map[string]*model.Enrollment{},
		workloads:      map[string]*model.Workload{},
		pubOwner:       map[string]bool{},
		leases:         map[int]*model.Lease{},
		pendingLeases:  map[string]*model.Mint{},
		linkStats:      map[[2]int]*linkRec{},
		bindings:       map[int]*model.Binding{},
		bySession:      map[string]*model.Binding{},
		pendingBinds:   map[string]*model.PendingBind{},
		commandResults: map[string]model.CommandResultFrame{},
		nextIDs: map[string]int{
			model.KindRing:   1,
			model.KindRx:     1,
			model.KindEdge:   1,
			model.KindDevice: 1,
		},
	}
}

// RegisterAdapter installs a DeviceAdapter (interface seam, adapters.go).
// Interface adapters take precedence over the AdapterFunc registry.
func (cp *ControlPlane) RegisterAdapter(a DeviceAdapter) {
	if a == nil {
		return
	}
	cp.mu.Lock()
	defer cp.mu.Unlock()
	if cp.ifaceAdapters == nil {
		cp.ifaceAdapters = map[string]DeviceAdapter{}
	}
	cp.ifaceAdapters[a.Driver()] = a
}

func (cp *ControlPlane) execute(dev *model.Workload, action int, arg []byte) {
	// 1. Record the action first (audit log survives adapter faults).
	cp.ActionLog = append(cp.ActionLog, model.ActionRecord{DeviceID: dev.ID, Action: action, ArgHex: hex.EncodeToString(arg)})
	driver := ""
	if dev.Adapter != nil {
		driver = dev.Adapter.Driver
	}
	if iface, ok := cp.ifaceAdapters[driver]; ok && iface != nil {
		func() {
			defer func() {
				if r := recover(); r != nil {
					cp.Log.Error("device adapter panicked", "device_id", dev.ID,
						"driver", driver, "action", action, "panic", r)
				}
			}()
			if err := iface.Execute(action, arg); err != nil {
				cp.Log.Error("device adapter failed", "device_id", dev.ID,
					"driver", driver, "action", action, "err", err)
			}
		}()
		cp.Log.Debug("action executed", "device_id", dev.ID, "driver", driver,
			"action", action, "arg_hex", hex.EncodeToString(arg))
		return
	}
	fn := cp.Adapters[driver]
	if fn == nil {
		// No adapter registered for this driver: the action is logged but
		// nothing physical happens (workshop deployments register adapters).
		cp.Log.Debug("action executed without adapter", "device_id", dev.ID,
			"driver", driver, "action", action)
		return
	}
	// 2. Run the adapter; a panicking/broken vendor adapter must never
	//    take down the transport goroutine serving the command.
	func() {
		defer func() {
			if r := recover(); r != nil {
				cp.Log.Error("device adapter panicked", "device_id", dev.ID,
					"driver", driver, "action", action, "panic", r)
			}
		}()
		fn(action, arg)
	}()
	cp.Log.Debug("action executed", "device_id", dev.ID, "driver", driver,
		"action", action, "arg_hex", hex.EncodeToString(arg))
}

// AttachStore loads durable state from s into the registry. Call once
// at startup before serving (the leader opens the BoltDB file; the
// standby attaches only after promotion — docs/13). Rolling counters
// resume from their persisted reserve, never below it.
func (cp *ControlPlane) AttachStore(s db.Store) error {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	cp.Store = s
	if s == nil {
		return nil
	}
	devices, err := s.LoadEnrollDevices()
	if err != nil {
		return err
	}
	for _, d := range devices {
		if d.Status == model.StatusActive {
			cp.enrollDevices[d.ID] = d
		}
	}
	workloads, err := s.LoadWorkloads()
	if err != nil {
		return err
	}
	for _, w := range workloads {
		cp.workloads[model.WorkloadKey(w.Kind, w.ID)] = w
		if w.IDPub != "" {
			cp.pubOwner[w.IDPub] = true
		}
		if cp.nextIDs[w.Kind] <= w.ID {
			cp.nextIDs[w.Kind] = w.ID + 1
		}
	}
	enrollments, err := s.LoadEnrollments()
	if err != nil {
		return err
	}
	for _, e := range enrollments {
		if e.Status == model.StatusPending {
			// The in-flight mint lived only in memory; expire the
			// enrollment so the workload re-enrolls/re-mints cleanly.
			e.Status = model.StatusExpired
		}
		cp.enrollments[e.ID] = e
	}
	leases, err := s.LoadLeases()
	if err != nil {
		return err
	}
	for _, l := range leases {
		if l.CounterReserve > l.LastCounter {
			l.LastCounter = l.CounterReserve // skip reserved-but-unused counters
		}
		cp.leases[l.RingID] = l
	}
	results, err := s.LoadCommandResults()
	if err != nil {
		return err
	}
	maps.Copy(cp.commandResults, results)
	cp.Log.Info("store attached; state restored", "workloads", len(cp.workloads),
		"enroll_devices", len(cp.enrollDevices), "leases", len(cp.leases),
		"command_results", len(cp.commandResults))
	return nil
}

func (cp *ControlPlane) persistWorkload(w *model.Workload) {
	if cp.Store == nil || w == nil {
		return
	}
	if err := cp.Store.SaveWorkload(w); err != nil {
		cp.Log.Error("persist workload failed", "kind", w.Kind, "id", w.ID, "err", err)
	}
}

func (cp *ControlPlane) persistEnrollment(e *model.Enrollment) {
	if cp.Store == nil || e == nil {
		return
	}
	if err := cp.Store.SaveEnrollment(e); err != nil {
		cp.Log.Error("persist enrollment failed", "enrollment_id", e.ID, "err", err)
	}
}

func (cp *ControlPlane) persistEnrollDevice(d *model.EnrollDevice) {
	if cp.Store == nil || d == nil {
		return
	}
	if err := cp.Store.SaveEnrollDevice(d); err != nil {
		cp.Log.Error("persist enroll device failed", "enroll_device_id", d.ID, "err", err)
	}
}

func (cp *ControlPlane) persistLease(l *model.Lease) {
	if cp.Store == nil || l == nil {
		return
	}
	if err := cp.Store.SaveLease(l); err != nil {
		cp.Log.Error("persist lease failed", "ring_id", l.RingID, "err", err)
	}
}

func (cp *ControlPlane) persistDeleteLease(ringID int) {
	if cp.Store == nil {
		return
	}
	if err := cp.Store.DeleteLease(ringID); err != nil {
		cp.Log.Error("delete persisted lease failed", "ring_id", ringID, "err", err)
	}
}

func (cp *ControlPlane) persistCommandResult(sessionID string, seq int, frame model.CommandResultFrame) {
	if cp.Store == nil {
		return
	}
	if err := cp.Store.SaveCommandResult(sessionID, seq, frame); err != nil {
		cp.Log.Error("persist command result failed", "session_id", sessionID, "seq", seq, "err", err)
	}
}

// Health returns registered counts by kind and the live binding count.
func (cp *ControlPlane) Health() (model.HealthCounts, int) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	var counts model.HealthCounts
	for _, w := range cp.workloads {
		if w.Status == model.StatusRevoked {
			continue
		}
		switch w.Kind {
		case model.KindRing:
			counts.Rings++
		case model.KindRx:
			counts.Rx++
		case model.KindEdge:
			counts.Edges++
		case model.KindDevice:
			counts.Devices++
		}
	}
	return counts, len(cp.bindings)
}

// ---- enrollment devices ---------------------------------------------------
