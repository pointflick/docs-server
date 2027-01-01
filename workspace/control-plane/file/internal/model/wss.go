package model

// Frame type names (wire values, docs/09 streams).
const (
	FrameSYN             = "SYN"
	FrameSYNACK          = "SYN-ACK"
	FrameACK             = "ACK"
	FrameEstablished     = "ESTABLISHED"
	FrameRST             = "RST"
	FrameFIN             = "FIN"
	FrameFINACK          = "FIN-ACK"
	FramePing            = "PING"
	FramePong            = "PONG"
	FrameIRSelect        = "ir_select"
	FrameSelectResult    = "select_result"
	FrameSessionExpired  = "session_expired"
	FrameLinkStats       = "link_stats"
	FrameLeaseRequest    = "lease_request"
	FrameLeaseResponse   = "lease_response"
	FrameLeaseProof      = "lease_proof"
	FrameLeaseAck        = "lease_ack"
	FrameChallenge       = "challenge"
	FrameChallengeResult = "challenge_result"
	FrameCommand         = "command"
	FrameCommandResult   = "command_result"
	FrameError           = "error"
)

// --- handshake frames ---

// SynFrame is the client's opening handshake frame.
type SynFrame struct {
	Type   string `json:"type"`
	NodeID int    `json:"node_id"`
	Kind   string `json:"kind"`
	FW     string `json:"fw,omitempty"`
}

// SynAckFrame is the server's handshake reply carrying the session nonce.
type SynAckFrame struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id"`
	Nonce     string `json:"nonce"`
}

// AckFrame answers SYN-ACK with the node's signature over the nonce.
type AckFrame struct {
	Type string `json:"type"`
	Sig  string `json:"sig"`
}

// StreamLimits advertises per-stream rate hints on ESTABLISHED (rx only).
type StreamLimits struct {
	ReportsPerS int `json:"reports_per_s"`
}

// EstablishedFrame confirms the node-authenticated stream.
type EstablishedFrame struct {
	Type      string        `json:"type"`
	SessionID string        `json:"session_id"`
	NodeID    int           `json:"node_id"`
	Limits    *StreamLimits `json:"limits,omitempty"`
}

// RSTFrame aborts a stream fail-closed (then the socket closes).
type RSTFrame struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// PingFrame / PongFrame are transport keepalives (never session activity).
type PingFrame struct {
	Type string `json:"type"`
	T    int    `json:"t"`
}

// PongFrame echoes the PingFrame timestamp.
type PongFrame struct {
	Type string `json:"type"`
	T    int    `json:"t"`
}

// FinFrame gracefully closes a stream; the peer replies FIN-ACK.
type FinFrame struct {
	Type   string `json:"type"`
	Reason string `json:"reason,omitempty"`
}

// FinAckFrame acknowledges FinFrame before socket close.
type FinAckFrame struct {
	Type string `json:"type"`
}

// ErrorFrame is a non-fatal stream error. Ref echoes the offending
// frame's seq/request_id/challenge_id when set (int or string).
type ErrorFrame struct {
	Type         string `json:"type"`
	Code         string `json:"code"`
	Message      string `json:"message"`
	Ref          any    `json:"ref,omitempty"`
	RetryAfterMs *int   `json:"retry_after_ms,omitempty"`
}

// --- rx stream ---

// IRSelectFrame is the ring's selection signal via the rx (docs/12 §4).
type IRSelectFrame struct {
	Type string `json:"type"`
	IRID string `json:"ir_id"`
	Seq  int    `json:"seq"`
}

// BindOutcome is the core's select/bind decision (transport adds
// type+seq to build SelectResultFrame).
type BindOutcome struct {
	Status      string `json:"status"`
	DeviceID    int    `json:"device_id"`
	SessionID   string `json:"session_id,omitempty"`
	ChallengeID string `json:"challenge_id,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// SelectResultFrame answers an IRSelectFrame on the rx stream.
type SelectResultFrame struct {
	Type        string `json:"type"`
	Seq         int    `json:"seq"`
	Status      string `json:"status"`
	DeviceID    int    `json:"device_id"`
	SessionID   string `json:"session_id,omitempty"`
	ChallengeID string `json:"challenge_id,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// SessionExpiredFrame ends a binding (lease/revoke/idle); the rx stream
// stays open and unbound.
type SessionExpiredFrame struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

// --- edge stream ---

// LinkStatsFrame reports per-ring BLE visibility (docs/10 inputs).
type LinkStatsFrame struct {
	Type  string     `json:"type"`
	Links []LinkStat `json:"links"`
}

// LeaseRequestFrame asks the control-plane to mint a ring lease.
type LeaseRequestFrame struct {
	Type           string `json:"type"`
	RequestID      string `json:"request_id,omitempty"`
	RingID         *int   `json:"ring_id,omitempty"`
	Label          string `json:"label,omitempty"`
	EphPub         string `json:"eph_pub"`
	EnrollDeviceID string `json:"enroll_device_id"`
	ProofNonce     string `json:"proof_nonce"`
	EnrollProof    string `json:"enroll_proof"`
}

// LeaseResponseFrame delivers the signed lease + proof nonce to relay.
type LeaseResponseFrame struct {
	Type      string `json:"type"`
	RequestID string `json:"request_id"`
	LeaseBlob string `json:"lease_blob"`
	Nonce0    string `json:"nonce_0"`
	LeaseID   string `json:"lease_id,omitempty"`
}

// LeaseProofFrame returns the ring's possession proof for its lease.
type LeaseProofFrame struct {
	Type      string `json:"type"`
	RequestID string `json:"request_id"`
	ProofSig  string `json:"proof_sig"`
}

// LeaseAckFrame reports the lease enrollment outcome.
type LeaseAckFrame struct {
	Type      string `json:"type"`
	RequestID string `json:"request_id"`
	Status    string `json:"status"`
	LeaseID   string `json:"lease_id,omitempty"`
	Exp       *int64 `json:"exp,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// ChallengeFrame is the bind challenge relayed edge → BLE → ring.
type ChallengeFrame struct {
	Type        string `json:"type"`
	ChallengeID string `json:"challenge_id"`
	SessionID   string `json:"session_id"`
	LeaseID     string `json:"lease_id"`
	RingID      int    `json:"ring_id"`
	Nonce       string `json:"nonce"`
	DeviceID    int    `json:"device_id"`
	Action      int    `json:"action"`
	ExpiresAt   int64  `json:"expires_at"`
}

// ChallengeResultFrame returns the ring's signed challenge response.
type ChallengeResultFrame struct {
	Type        string `json:"type"`
	ChallengeID string `json:"challenge_id"`
	Status      string `json:"status"`
	Sig         string `json:"sig,omitempty"`
}

// CommandFrame is a bound-session ring command relayed by an edge.
type CommandFrame struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id"`
	Seq       int    `json:"seq"`
	Action    int    `json:"action"`
	Arg       string `json:"arg,omitempty"`
	Tag       string `json:"tag"`
}

// CommandResultFrame answers a CommandFrame (duplicates replay it).
type CommandResultFrame struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id"`
	Seq       int    `json:"seq"`
	Status    string `json:"status"`
	Reason    string `json:"reason,omitempty"`
}
