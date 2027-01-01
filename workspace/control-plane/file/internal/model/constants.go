package model

// Workload kinds (wire values; docs/09).
const (
	KindRing   = "ring"
	KindRx     = "rx"
	KindEdge   = "edge"
	KindDevice = "device"
)

// Enrollment-device sources: how a whitelisted phone entry was created
// (management label only; docs/14). Phones are enrollment devices, not
// workloads — these are not workload kinds.
const (
	EnrollSourceSimulator = "simulator"
	EnrollSourcePaired    = "paired"
	EnrollSourceManual    = "manual"
)

// Lifecycle statuses for workloads, enrollments, and bind/command
// results (wire values; docs/09, docs/12). Not every constant applies
// to every record — see the field docs in types.go.
const (
	StatusPending     = "pending"
	StatusActive      = "active"
	StatusRegistered  = "registered"
	StatusRevoked     = "revoked"
	StatusExpired     = "expired"
	StatusRejected    = "rejected"
	StatusBound       = "bound"
	StatusDenied      = "denied"
	StatusAuthorized  = "authorized"
	StatusTimeout     = "timeout"
	StatusRateLimited = "rate_limited"
	StatusOK          = "ok"
)

// Capacity caps (docs/01 wire format, docs/09 ids).
const (
	MaxRingID     = 32
	MaxWorkloadID = 255
	// CounterReserveBlock is the rolling-counter persist-ahead block
	// size (docs/13): the high-water reserve jumps by this many counters.
	CounterReserveBlock = 1024
)

// Policy TTLs in seconds (docs/09, docs/12).
const (
	ProofNonceTTLSeconds        = 120  // enroll proof nonce lifetime
	PendingTTLSeconds           = 600  // pending enrollment / lease mint lifetime
	DefaultLeaseTTLSeconds      = 3600 // default lease validity when minted
	DefaultEnrollmentTTLSeconds = 3600 // default enrollment record lifetime
)

// v0 action bytes (docs/09 protocol conventions).
const (
	ActionNone   = 0x00
	ActionOn     = 0x01
	ActionOff    = 0x02
	ActionToggle = 0x03
	ActionDim    = 0x04
	ActionEnd    = 0xFF
)

// Lease scope names (bit values in ScopeBits, types.go).
const (
	ScopeSignChallenge = "sign_challenge"
	ScopeIRReport      = "ir_select"
	ScopeVerifyAndExec = "verify_and_exec"
	ScopeEdgeRelay     = "edge_relay"
	ScopeEnroll        = "enroll"
	ScopeAdmin         = "admin"
)
