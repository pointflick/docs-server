// Shared record types and protocol constants for the control-plane.
// JSON tags mirror the wire schemas in docs/09; IDPub is internal-only.
package model

import (
	"sync"
)

// ScopeBits maps lease scope names to bitmask values (docs/09 conventions).
var ScopeBits = map[string]uint16{"sign_challenge": 1, "ir_select": 2,
	"verify_and_exec": 4, "edge_relay": 8, "enroll": 16, "admin": 32}

// DefaultScopes are the enrollment-scope defaults per workload kind.

// DefaultScopes are the enrollment-scope defaults per workload kind.
var DefaultScopes = map[string][]string{"ring": {"sign_challenge"},
	"rx": {"ir_select"}, "edge": {"edge_relay"}, "device": {"verify_and_exec"}}

// Kinds lists every workload kind.

// Kinds lists every workload kind.
var Kinds = []string{"ring", "rx", "edge", "device"}

// RollingW is the rolling-counter acceptance window (docs/02).

// RollingW is the rolling-counter acceptance window (docs/02).
const RollingW = 16

// ValidActions is the v0 action-byte set (docs/09 protocol conventions).

// ValidActions is the v0 action-byte set (docs/09 protocol conventions).
var ValidActions = map[int]bool{0x00: true, 0x01: true, 0x02: true,
	0x03: true, 0x04: true, 0xFF: true}

// DeviceInfo is self-reported enrollment-device metadata (model/OS/browser
// collected on the device at enrollment; see docs/14). All fields are
// best-effort and may be empty. The user-set device name is not exposed by
// browsers — Label on EnrollDevice carries it.
type DeviceInfo struct {
	Model    string `json:"model,omitempty"`
	OS       string `json:"os,omitempty"`
	Browser  string `json:"browser,omitempty"`
	Locale   string `json:"locale,omitempty"`
	Timezone string `json:"timezone,omitempty"`
}

type EnrollDevice struct {
	ID        string      `json:"enroll_device_id"`
	Label     string      `json:"label"`
	CredID    string      `json:"credential_id"`
	PubKey    string      `json:"public_key"`
	Kinds     []string    `json:"kinds"`
	Source    string      `json:"source,omitempty"`
	AdminUI   bool        `json:"admin_ui,omitempty"`
	Device    *DeviceInfo `json:"device,omitempty"`
	Status    string      `json:"status"`
	CreatedAt int64       `json:"created_at"`
	LastUsed  *int64      `json:"last_used_at"`
}

type Adapter struct {
	Driver  string `json:"driver"`
	Address string `json:"address"`
}

type Workload struct {
	Kind           string   `json:"kind"`
	ID             int      `json:"id"`
	Label          string   `json:"label"`
	Scopes         []string `json:"scopes"`
	Epoch          uint32   `json:"epoch"`
	Status         string   `json:"status"`
	IDPub          string   `json:"-"`
	AllowedDevices []int    `json:"allowed_devices"`
	AllowedActions []int    `json:"allowed_actions"`
	DeviceID       *int     `json:"device_id"`
	OnSelectAction int      `json:"on_select_action"`
	// EnrollDeviceID traces the enrollment device that authorized this
	// workload's enrollment. It is retained after that device is revoked,
	// leaving the workload orphaned (docs/12 §1, §7).
	EnrollDeviceID string                `json:"enroll_device_id,omitempty"`
	Adapter        *Adapter              `json:"adapter,omitempty"`
	DeviceType     string                `json:"device_type,omitempty"`
	Position       *Position             `json:"position,omitempty"`
	State          map[string]StateValue `json:"state,omitempty"`
	StateSchema    []StateProperty       `json:"state_schema,omitempty"`
	// LeaseExpiresAt/LeaseID are transient handler-populated lease facts
	// (ring only); never stored (copyWorkload zeroes them).
	LeaseExpiresAt *int64 `json:"lease_expires_at,omitempty"`
	LeaseID        string `json:"lease_id,omitempty"`
	CreatedAt      int64  `json:"created_at"`
	LastSeenAt     int64  `json:"last_seen_at"`
}

type Enrollment struct {
	ID           string   `json:"enrollment_id"`
	Status       string   `json:"status"`
	Kind         string   `json:"kind"`
	WorkloadID   int      `json:"workload_id"`
	Label        string   `json:"label"`
	Scopes       []string `json:"scopes"`
	CreatedAt    int64    `json:"created_at"`
	ExpiresAt    int64    `json:"expires_at"`
	RegisteredAt *int64   `json:"registered_at"`
	Pending      *Mint    `json:"-"`
}

type Lease struct {
	RingID      int
	LeaseID     uint64
	Epoch       uint32
	Exp         int64
	EphPub      string
	IrKey       []byte
	Blob        []byte
	Nonce0      string
	LastCounter int64
	// CounterReserve is the persisted high-water mark: accepts advance
	// LastCounter in memory, and the reserve is written ahead in blocks
	// (docs/13) so a restart never re-opens spent counters.
	CounterReserve int64
	Scopes         uint16
}

type Mint struct {
	RequestID       string
	ClientRequestID string
	Lease           *Lease
	RingID          int
	EnrollmentID    string
	ExpiresAt       int64
}

type Binding struct {
	RxID         int
	RingID       int
	LeaseID      uint64
	DeviceID     int
	SessionID    string
	SessionKey   []byte
	LastSeq      int
	LastActivity int64
	EdgeID       int
}

type PendingBind struct {
	ChallengeID string
	SessionID   string
	RxID        int
	RingID      int
	LeaseID     uint64
	DeviceID    int
	Action      int
	Nonce       string
	EdgeID      int
	EphPub      string
	IrKey       []byte
	ExpiresAt   int64
	Frame       ChallengeFrame
	Done        chan struct{}
	Result      *BindOutcome
	doneOnce    sync.Once
}

func (p *PendingBind) Finish(res *BindOutcome) {
	p.doneOnce.Do(func() {
		p.Result = res
		close(p.Done)
	})
}

// ActionRecord is one executed device action (audit + tests).
type ActionRecord struct {
	DeviceID int
	Action   int
	ArgHex   string
}

// AdapterFunc executes one action on a device (driver-keyed registry).

// AdapterFunc executes one action on a device (driver-keyed registry).

// AdapterFunc executes one action on a device (driver-keyed registry).
type AdapterFunc func(action int, arg []byte)

// LinkStat is one ring-visibility sample in an edge link_stats frame.
type LinkStat struct {
	RingID    int  `json:"ring_id"`
	RSSI      int  `json:"rssi_dbm"`
	Connected bool `json:"connected"`
}
