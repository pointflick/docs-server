package model

// HTTP request/response schemas (docs/09 HTTP API). Responses use no
// Required/Default column semantics — optionality is in the docs text;
// omitempty below mirrors "when set" fields.

// ErrorResponse is the standard error body {error, message}.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// HealthCounts are registered workload counts by kind.
type HealthCounts struct {
	Rings   int `json:"rings"`
	Rx      int `json:"rx"`
	Edges   int `json:"edges"`
	Devices int `json:"devices"`
}

// StreamCounts are open WS stream counts by kind.
type StreamCounts struct {
	Rx   int `json:"rx"`
	Edge int `json:"edge"`
}

// HealthResponse answers GET /v1/health.
type HealthResponse struct {
	OK        bool         `json:"ok"`
	Version   string       `json:"version"`
	UptimeS   int64        `json:"uptime_s"`
	Workloads HealthCounts `json:"workloads"`
	Streams   StreamCounts `json:"streams"`
}

// CreateEnrollDeviceRequest whitelists an enrollment device (admin).
type CreateEnrollDeviceRequest struct {
	Label        string      `json:"label"`
	CredentialID string      `json:"credential_id"`
	PublicKey    string      `json:"public_key"`
	Kinds        []string    `json:"kinds,omitempty"`
	AdminUI      bool        `json:"admin_ui,omitempty"`
	Device       *DeviceInfo `json:"device,omitempty"`
}

// ListEnrollDevicesResponse lists whitelisted enrollment devices.
type ListEnrollDevicesResponse struct {
	Devices []*EnrollDevice `json:"devices"`
}

// EnrollDeviceRevokeResponse answers DELETE enroll-device.
type EnrollDeviceRevokeResponse struct {
	OK               bool   `json:"ok"`
	EnrollDeviceID   string `json:"enroll_device_id"`
	Status           string `json:"status"`
	RevokedWorkloads int    `json:"revoked_workloads,omitempty"`
}

// EnrollChallengeRequest asks for a single-use enrollment proof nonce.
type EnrollChallengeRequest struct {
	EnrollDeviceID   string `json:"enroll_device_id"`
	Kind             string `json:"kind"`
	SubmissionDigest string `json:"submission_digest"`
}

// EnrollChallengeResponse returns the proof nonce + expiry.
type EnrollChallengeResponse struct {
	Nonce     string `json:"nonce"`
	ExpiresAt int64  `json:"expires_at"`
}

// EnrollRequest submits a workload identity + metadata for enrollment.
type EnrollRequest struct {
	Kind           string                `json:"kind"`
	ID             *int                  `json:"id,omitempty"`
	Label          string                `json:"label"`
	Scopes         []string              `json:"scopes,omitempty"`
	IDPub          string                `json:"id_pub,omitempty"`
	EphPub         string                `json:"eph_pub,omitempty"`
	Sig            string                `json:"sig,omitempty"`
	EnrollDeviceID string                `json:"enroll_device_id"`
	ProofNonce     string                `json:"proof_nonce"`
	EnrollProof    string                `json:"enroll_proof"`
	Adapter        *Adapter              `json:"adapter,omitempty"`
	DeviceType     string                `json:"device_type,omitempty"`
	Position       *Position             `json:"position,omitempty"`
	State          map[string]StateValue `json:"state,omitempty"`
	StateSchema    []StateProperty       `json:"state_schema,omitempty"`
}

// EnrollResponse answers POST /v1/enroll (201). Ring enrollments are
// pending until the lease proof returns; lease fields are ring-only.
type EnrollResponse struct {
	EnrollmentID string   `json:"enrollment_id"`
	Status       string   `json:"status"`
	Kind         string   `json:"kind"`
	WorkloadID   int      `json:"workload_id"`
	Label        string   `json:"label"`
	Scopes       []string `json:"scopes"`
	LeaseBlob    string   `json:"lease_blob,omitempty"`
	Nonce0       string   `json:"nonce_0,omitempty"`
	LeaseID      string   `json:"lease_id,omitempty"`
	RequestID    string   `json:"request_id,omitempty"`
	CreatedAt    int64    `json:"created_at"`
	ExpiresAt    int64    `json:"expires_at"`
	RegisteredAt *int64   `json:"registered_at"`
}

// ListWorkloadsResponse lists workload records.
type ListWorkloadsResponse struct {
	Workloads []*Workload `json:"workloads"`
}

// PatchWorkloadRequest updates label/authorization sets (admin).
// Pointer fields distinguish absent from explicit values; device_id
// null (unlink) is detected by the handler from raw-body presence.
type PatchWorkloadRequest struct {
	Label          *string               `json:"label,omitempty"`
	AllowedDevices *[]int                `json:"allowed_devices,omitempty"`
	AllowedActions *[]int                `json:"allowed_actions,omitempty"`
	DeviceID       *int                  `json:"device_id,omitempty"`
	OnSelectAction *int                  `json:"on_select_action,omitempty"`
	Position       *Position             `json:"position,omitempty"`
	DeviceType     *string               `json:"device_type,omitempty"`
	State          map[string]StateValue `json:"state,omitempty"`
	StateSchema    []StateProperty       `json:"state_schema,omitempty"`
}

// RevokeResponse answers POST workload revoke.
type RevokeResponse struct {
	OK     bool   `json:"ok"`
	Kind   string `json:"kind"`
	ID     int    `json:"id"`
	Epoch  uint32 `json:"epoch"`
	Status string `json:"status"`
}

// UIInfoResponse describes the live transport identity (GET /ui-info,
// unauthenticated: the values are public certificate/issuer facts).
type UIInfoResponse struct {
	Version        string   `json:"version"`
	IssPub         string   `json:"iss_pub"`
	TLS            bool     `json:"tls"`
	MTLS           bool     `json:"mtls"`
	TLSFingerprint string   `json:"tls_fingerprint,omitempty"`
	CertNotAfter   int64    `json:"cert_not_after,omitempty"`
	SANs           []string `json:"sans,omitempty"`
}

// DeviceTypeInfo is one admin catalog entry (GET /ui-api/device-types).
type DeviceTypeInfo struct {
	Type    string  `json:"type"`
	Label   string  `json:"label"`
	Icon    string  `json:"icon"`
	HeightZ float64 `json:"height_z"`
}

// ListDeviceTypesResponse returns the editable device catalog summary.
type ListDeviceTypesResponse struct {
	Types []DeviceTypeInfo `json:"types"`
}

// SimCreatePhoneRequest creates a simulator enrollment phone (admin-ui).
type SimCreatePhoneRequest struct {
	Label string   `json:"label"`
	Kinds []string `json:"kinds,omitempty"`
}

// SimPhonesResponse lists whitelisted enrollment devices known to the UI.
type SimPhonesResponse struct {
	Phones []*EnrollDevice `json:"phones"`
}

// SimEnrollRequest enrolls one simulator workload through a sim phone.
type SimEnrollRequest struct {
	Kind        string                `json:"kind"`
	Label       string                `json:"label"`
	PhoneID     string                `json:"phone_id"`
	RingID      *int                  `json:"ring_id,omitempty"`
	Adapter     *Adapter              `json:"adapter,omitempty"`
	DeviceType  string                `json:"device_type,omitempty"`
	Position    *Position             `json:"position,omitempty"`
	State       map[string]StateValue `json:"state,omitempty"`
	StateSchema []StateProperty       `json:"state_schema,omitempty"`
}

// SimNodeResponse is one simulator-managed workload actor.
type SimNodeResponse struct {
	Kind           string                `json:"kind"`
	WorkloadID     int                   `json:"workload_id"`
	Label          string                `json:"label"`
	PublicKey      string                `json:"public_key,omitempty"`
	EnrollmentID   string                `json:"enrollment_id"`
	Status         string                `json:"status"`
	LeaseID        string                `json:"lease_id,omitempty"`
	RequestID      string                `json:"request_id,omitempty"`
	DeviceType     string                `json:"device_type,omitempty"`
	Position       *Position             `json:"position,omitempty"`
	State          map[string]StateValue `json:"state,omitempty"`
	StateSchema    []StateProperty       `json:"state_schema,omitempty"`
	LeaseExpiresAt *int64                `json:"lease_expires_at,omitempty"`
}

// ListSimNodesResponse lists simulator-managed workload actors.
type ListSimNodesResponse struct {
	Nodes []SimNodeResponse `json:"nodes"`
}

// SimLinkRequest links an rx to a device for select tests.
type SimLinkRequest struct {
	RxID           int  `json:"rx_id"`
	DeviceID       int  `json:"device_id"`
	OnSelectAction *int `json:"on_select_action,omitempty"`
}

// SimConnectRequest opens a simulator stream (edge also binds a ring).
type SimConnectRequest struct {
	WorkloadID int `json:"workload_id"`
	RingID     int `json:"ring_id,omitempty"`
}

// SimIRRequest asks a simulator ring for its next rolling-IR id.
type SimIRRequest struct {
	RingID int `json:"ring_id"`
}

// SimIRResponse is the next rolling-IR id and its counter.
type SimIRResponse struct {
	RingID  int    `json:"ring_id"`
	IRID    string `json:"ir_id"`
	Counter uint64 `json:"counter"`
}

// SimSelectRequest runs one simulator ir_select bind cycle.
type SimSelectRequest struct {
	RxID   int `json:"rx_id"`
	RingID int `json:"ring_id"`
}

// SimCommandRequest sends one bound command through a simulator edge.
type SimCommandRequest struct {
	RingID int    `json:"ring_id"`
	Action int    `json:"action"`
	ArgHex string `json:"arg_hex,omitempty"`
}

// UILoginRequest exchanges the admin token for a UI session cookie.
type UILoginRequest struct {
	Token string `json:"token"`
}

// PairStartRequest starts a phone-pairing session. Kinds are chosen by
// the admin before the QR code exists; the enrolling phone cannot widen
// them (pair/enroll ignores any kinds the phone submits).
type PairStartRequest struct {
	Kinds   []string `json:"kinds,omitempty"`
	AdminUI bool     `json:"admin_ui,omitempty"`
}

// PatchEnrollDeviceRequest updates an enrollment device's label and/or
// authorized kinds (pointer fields distinguish absent from empty).
type PatchEnrollDeviceRequest struct {
	Label   *string   `json:"label,omitempty"`
	Kinds   *[]string `json:"kinds,omitempty"`
	AdminUI *bool     `json:"admin_ui,omitempty"`
}

// PhoneLoginChallengeRequest asks for a phone Admin-UI sign-in nonce.
type PhoneLoginChallengeRequest struct {
	EnrollDeviceID string `json:"enroll_device_id"`
}

// PhoneLoginChallengeResponse returns the sign-in nonce + expiry.
type PhoneLoginChallengeResponse struct {
	Nonce     string `json:"nonce"`
	ExpiresAt int64  `json:"expires_at"`
}

// PhoneLoginRequest submits the phone's signature over
// "pilOt-phone-login:v1:<nonce>:<enroll_device_id>".
type PhoneLoginRequest struct {
	EnrollDeviceID string `json:"enroll_device_id"`
	Signature      string `json:"signature"`
}

// PhoneQRResponse is the scan-to-open URL for one enrolled phone's own
// dashboard (admin UI QR action).
type PhoneQRResponse struct {
	URL      string `json:"url"`
	DeviceID string `json:"device_id"`
	Label    string `json:"label"`
}

// PhoneDataRequest submits the phone's signature over
// "pilOt-phone-data:v1:<nonce>:<enroll_device_id>" to read its own record.
type PhoneDataRequest struct {
	EnrollDeviceID string `json:"enroll_device_id"`
	Signature      string `json:"signature"`
}

// PairStartResponse starts a phone-pairing enrollment (admin UI): the
// phone opens URL (or scans its QR) and proves its private key against
// the session nonce; see docs/14.
type PairStartResponse struct {
	SessionID string `json:"session_id"`
	Code      string `json:"code"`
	URL       string `json:"url"`
	ExpiresAt int64  `json:"expires_at"`
}

// PairStatusResponse reports a pairing session outcome (admin UI poll).
type PairStatusResponse struct {
	State          string      `json:"state"`
	EnrollDeviceID string      `json:"enroll_device_id,omitempty"`
	Label          string      `json:"label,omitempty"`
	Kinds          []string    `json:"kinds,omitempty"`
	AdminUI        bool        `json:"admin_ui,omitempty"`
	Device         *DeviceInfo `json:"device,omitempty"`
}

// PairChallengeResponse is the signed-bytes material handed to the phone.
type PairChallengeResponse struct {
	SessionID string   `json:"session_id"`
	Nonce     string   `json:"nonce"`
	Kinds     []string `json:"kinds,omitempty"`
	ExpiresAt int64    `json:"expires_at"`
}

// PairEnrollRequest is the phone's enrollment submission: its public key
// plus an Ed25519 signature over "pilOt-phone-pair:v1:<nonce>:<session_id>".
type PairEnrollRequest struct {
	SessionID    string      `json:"session_id"`
	Code         string      `json:"code"`
	Label        string      `json:"label"`
	CredentialID string      `json:"credential_id"`
	PublicKey    string      `json:"public_key"`
	Kinds        []string    `json:"kinds,omitempty"`
	Device       *DeviceInfo `json:"device,omitempty"`
	Signature    string      `json:"signature"`
}

// PairEnrollResponse confirms the whitelisted enrollment phone.
type PairEnrollResponse struct {
	EnrollDeviceID string      `json:"enroll_device_id"`
	Label          string      `json:"label"`
	Kinds          []string    `json:"kinds,omitempty"`
	AdminUI        bool        `json:"admin_ui,omitempty"`
	Device         *DeviceInfo `json:"device,omitempty"`
}

// UISessionResponse reports UI session + transport identity to the SPA.
type UISessionResponse struct {
	Authenticated bool            `json:"authenticated"`
	Info          *UIInfoResponse `json:"info,omitempty"`
}

// MonitorSample is one 1-second process/runtime sample (last-hour ring).
type MonitorSample struct {
	T            int64   `json:"t"`
	CPUPercent   float64 `json:"cpu_pct"`
	HeapAllocMB  float64 `json:"heap_alloc_mb"`
	HeapSysMB    float64 `json:"heap_sys_mb"`
	ResidentMB   float64 `json:"resident_mb"`
	Goroutines   int     `json:"goroutines"`
	Threads      int     `json:"threads"`
	GCCPUPercent float64 `json:"gc_cpu_pct"`
	NumGC        uint32  `json:"num_gc"`
	HeapObjects  int     `json:"heap_objects"`
	OpenFDs      float64 `json:"open_fds"`
}

// FlameNode is one node of the goroutine-stack flame tree (value = number
// of goroutines whose stack passes through this frame).
type FlameNode struct {
	Name     string       `json:"name"`
	Value    int          `json:"value"`
	Children []*FlameNode `json:"children,omitempty"`
}

// MonitorResponse is the live self-monitoring snapshot for the admin
// dashboard (GET /ui-api/monitor): process identity + runtime/process
// stats, the last-hour sample ring, and the goroutine flame tree.
type MonitorResponse struct {
	Version           string          `json:"version"`
	PID               int             `json:"pid"`
	PPID              int             `json:"ppid"`
	StartedAt         int64           `json:"started_at"`
	UptimeS           int64           `json:"uptime_s"`
	GOOS              string          `json:"goos"`
	GOARCH            string          `json:"goarch"`
	GoVersion         string          `json:"go_version"`
	NumCPU            int             `json:"num_cpu"`
	Gomaxprocs        int             `json:"gomaxprocs"`
	Goroutines        int             `json:"goroutines"`
	Threads           int             `json:"threads"`
	HeapAllocMB       float64         `json:"heap_alloc_mb"`
	HeapSysMB         float64         `json:"heap_sys_mb"`
	HeapIdleMB        float64         `json:"heap_idle_mb"`
	HeapInuseMB       float64         `json:"heap_inuse_mb"`
	HeapReleasedMB    float64         `json:"heap_released_mb"`
	HeapObjects       int             `json:"heap_objects"`
	StackMB           float64         `json:"stack_mb"`
	TotalAllocMB      float64         `json:"total_alloc_mb"`
	NextGCMB          float64         `json:"next_gc_mb"`
	LastGCAgoS        float64         `json:"last_gc_ago_s"`
	NumGC             uint32          `json:"num_gc"`
	PauseTotalS       float64         `json:"pause_total_s"`
	GCCPUPercent      float64         `json:"gc_cpu_pct"`
	CPUPercent        float64         `json:"cpu_pct"`
	ProcessCPUSeconds float64         `json:"process_cpu_seconds"`
	ResidentMB        float64         `json:"resident_mb"`
	VirtualMB         float64         `json:"virtual_mb"`
	OpenFDs           float64         `json:"open_fds"`
	MaxFDs            float64         `json:"max_fds"`
	Workloads         HealthCounts    `json:"workloads"`
	Streams           StreamCounts    `json:"streams"`
	Series            []MonitorSample `json:"series"`
	Flame             *FlameNode      `json:"flame,omitempty"`
	// FlameSamples / FlameWindowS describe a time-windowed flame graph
	// (?flame=<window seconds>): 5s stack samples aggregated and the
	// window actually covered. Zero for an instantaneous flame.
	FlameSamples int `json:"flame_samples,omitempty"`
	FlameWindowS int `json:"flame_window_s,omitempty"`
}

// SimConnectResponse confirms a simulator stream connected.
type SimConnectResponse struct {
	Connected  bool   `json:"connected"`
	WorkloadID int    `json:"workload_id"`
	RingID     int    `json:"ring_id,omitempty"`
	LeaseID    string `json:"lease_id,omitempty"`
}

// RxSelectRequest is the synchronous select test fallback body.
type RxSelectRequest struct {
	IRID string `json:"ir_id"`
	RxID *int   `json:"rx_id,omitempty"`
}

// RxSelectResponse is the synchronous bind outcome (docs/09 fallback).
type RxSelectResponse struct {
	Status      string `json:"status"`
	DeviceID    int    `json:"device_id"`
	SessionID   string `json:"session_id,omitempty"`
	ChallengeID string `json:"challenge_id,omitempty"`
}
