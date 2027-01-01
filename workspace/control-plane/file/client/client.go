// Package client is the shared control-plane client for HTTP and WS:
// typed request/response methods over model.* schemas, server error
// codes wrapped onto utils sentinels (errors.Is works client-side),
// and the signed stream handshake. Used by the simulator actors in
// tests and reusable by operator tooling / device test harnesses.
package client

import (
	"bytes"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

// Client talks to one control-plane base URL (http://host:port or
// https://host:port over mTLS when TLSConfig is set).
type Client struct {
	BaseURL    string
	AdminToken string
	HTTP       *http.Client
	TLSConfig  *tls.Config
}

// SetTLSConfig applies a TLS configuration to HTTP and WS dials.
func (c *Client) SetTLSConfig(cfg *tls.Config) {
	c.TLSConfig = cfg
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 15 * time.Second}
	}
	c.HTTP.Transport = &http.Transport{TLSClientConfig: cfg}
}

// NewWithTLS builds a client with an explicit TLS configuration.
func NewWithTLS(baseURL, adminToken string, cfg *tls.Config) *Client {
	c := New(baseURL, adminToken)
	c.SetTLSConfig(cfg)
	return c
}

// New builds a client; adminToken may be empty for unauthenticated calls.
func New(baseURL, adminToken string) *Client {
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		AdminToken: adminToken,
		HTTP: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

// HTTPError is a non-2xx server response. Unwrap returns the utils
// sentinel for the wire code so errors.Is(err, utils.ErrX) works.
type HTTPError struct {
	Status   int
	Code     string
	Message  string
	sentinel error
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("http %d %s: %s", e.Status, e.Code, e.Message)
}

func (e *HTTPError) Unwrap() error { return e.sentinel }

func (c *Client) do(method, path string, body any, out any, headers map[string]string) error {
	var rdr *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal %s %s: %w", method, path, err)
		}
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, c.BaseURL+path, rdr)
	if err != nil {
		return fmt.Errorf("new request %s %s: %w", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.AdminToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.AdminToken)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		var er model.ErrorResponse
		_ = json.NewDecoder(resp.Body).Decode(&er)
		return &HTTPError{Status: resp.StatusCode, Code: er.Error,
			Message: er.Message, sentinel: utils.ErrByCode(er.Error)}
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("decode %s %s: %w", method, path, err)
		}
	}
	return nil
}

// Health calls GET /v1/health (no auth needed).
func (c *Client) Health() (*model.HealthResponse, error) {
	var out model.HealthResponse
	if err := c.do(http.MethodGet, "/v1/health", nil, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateEnrollDevice whitelists an enrollment device (admin).
func (c *Client) CreateEnrollDevice(req model.CreateEnrollDeviceRequest) (*model.EnrollDevice, error) {
	var out model.EnrollDevice
	if err := c.do(http.MethodPost, "/v1/admin/enroll-devices", req, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListEnrollDevices returns whitelisted enrollment devices (admin).
func (c *Client) ListEnrollDevices() ([]*model.EnrollDevice, error) {
	var out model.ListEnrollDevicesResponse
	if err := c.do(http.MethodGet, "/v1/admin/enroll-devices", nil, &out, nil); err != nil {
		return nil, err
	}
	return out.Devices, nil
}

// RevokeEnrollDevice revokes an enrollment device (admin).
func (c *Client) RevokeEnrollDevice(id string) (*model.EnrollDeviceRevokeResponse, error) {
	var out model.EnrollDeviceRevokeResponse
	if err := c.do(http.MethodDelete, "/v1/admin/enroll-devices/"+id, nil, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// EnrollChallenge requests a single-use enrollment proof nonce.
func (c *Client) EnrollChallenge(req model.EnrollChallengeRequest) (*model.EnrollChallengeResponse, error) {
	var out model.EnrollChallengeResponse
	if err := c.do(http.MethodPost, "/v1/enroll/challenge", req, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// SubmitEnroll submits a workload enrollment (signed + proof-bearing).
func (c *Client) SubmitEnroll(req model.EnrollRequest) (*model.EnrollResponse, error) {
	var out model.EnrollResponse
	if err := c.do(http.MethodPost, "/v1/enroll", req, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetEnrollment polls an enrollment by id (admin).
func (c *Client) GetEnrollment(id string) (*model.Enrollment, error) {
	var out model.Enrollment
	if err := c.do(http.MethodGet, "/v1/admin/enroll/"+id, nil, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListWorkloads lists workloads, optionally filtered by kind (admin).
func (c *Client) ListWorkloads(kind string) ([]*model.Workload, error) {
	path := "/v1/admin/workloads"
	if kind != "" {
		path += "?kind=" + kind
	}
	var out model.ListWorkloadsResponse
	if err := c.do(http.MethodGet, path, nil, &out, nil); err != nil {
		return nil, err
	}
	return out.Workloads, nil
}

// GetWorkload fetches one workload (admin).
func (c *Client) GetWorkload(kind string, id int) (*model.Workload, error) {
	var out model.Workload
	if err := c.do(http.MethodGet, fmt.Sprintf("/v1/admin/workloads/%s/%d", kind, id), nil, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// PatchWorkload updates label/authorization sets (admin). A nil
// DeviceID in req leaves the link unchanged; use UnlinkRxDevice to clear it.
func (c *Client) PatchWorkload(kind string, id int, req model.PatchWorkloadRequest) (*model.Workload, error) {
	var out model.Workload
	if err := c.do(http.MethodPatch, fmt.Sprintf("/v1/admin/workloads/%s/%d", kind, id), req, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// UnlinkRxDevice clears an rx's linked device (device_id: null).
func (c *Client) UnlinkRxDevice(rxID int) (*model.Workload, error) {
	var out model.Workload
	body := map[string]any{"device_id": nil}
	if err := c.do(http.MethodPatch, fmt.Sprintf("/v1/admin/workloads/%s/%d", model.KindRx, rxID), body, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// RevokeWorkload revokes a workload (admin).
func (c *Client) RevokeWorkload(kind string, id int) (*model.RevokeResponse, error) {
	var out model.RevokeResponse
	if err := c.do(http.MethodPost, fmt.Sprintf("/v1/admin/workloads/%s/%d/revoke", kind, id),
		struct{}{}, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// RxSelect runs the synchronous select test fallback as the given rx.
func (c *Client) RxSelect(req model.RxSelectRequest) (*model.RxSelectResponse, error) {
	var out model.RxSelectResponse
	headers := map[string]string{}
	if req.RxID != nil {
		headers["X-Rx-Id"] = fmt.Sprint(*req.RxID)
	}
	if err := c.do(http.MethodPost, "/v1/rx/select", req, &out, headers); err != nil {
		return nil, err
	}
	return &out, nil
}

// --- WebSocket streams ---

// WSConn is one client stream connection (rx or edge).
type WSConn struct {
	conn *websocket.Conn
}

// UIInfo fetches GET /ui-info (transport identity, unauthenticated).
func (c *Client) UIInfo() (*model.UIInfoResponse, error) {
	var out model.UIInfoResponse
	if err := c.do(http.MethodGet, "/ui-info", nil, &out, nil); err != nil {
		return nil, err
	}
	return &out, nil
}

// DialWS connects to /v1/stream/<kind> (handshake not yet performed).
func (c *Client) DialWS(kind string) (*WSConn, error) {
	url := "ws" + strings.TrimPrefix(c.BaseURL, "http") + "/v1/stream/" + kind
	d := *websocket.DefaultDialer
	d.HandshakeTimeout = 10 * time.Second
	d.TLSClientConfig = c.TLSConfig
	gc, _, err := d.Dial(url, nil)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", url, err)
	}
	return &WSConn{conn: gc}, nil
}

// Send writes one JSON frame.
func (w *WSConn) Send(v any) error {
	if err := w.conn.WriteJSON(v); err != nil {
		return fmt.Errorf("ws send: %w", err)
	}
	return nil
}

// Recv decodes the next frame into v (a model.* frame struct pointer).
func (w *WSConn) Recv(v any) error {
	if err := w.conn.ReadJSON(v); err != nil {
		return fmt.Errorf("ws recv: %w", err)
	}
	return nil
}

// RecvMap decodes the next frame as a generic map (dynamic dispatch,
// e.g. the edge simulator's pump). Prefer Recv with typed frames.
func (w *WSConn) RecvMap() (map[string]any, error) {
	var m map[string]any
	if err := w.Recv(&m); err != nil {
		return nil, err
	}
	return m, nil
}

// SetReadDeadline bounds the next Recv (zero clears).
func (w *WSConn) SetReadDeadline(t time.Time) error {
	return w.conn.SetReadDeadline(t)
}

// Close closes the socket.
func (w *WSConn) Close() error { return w.conn.Close() }

// Underlying exposes the gorilla conn for simulator pumps that need
// raw access (rare; prefer Send/Recv).
func (w *WSConn) Underlying() *websocket.Conn { return w.conn }

// Handshake performs SYN -> SYN-ACK -> ACK(sign nonce) -> ESTABLISHED
// with the node's Ed25519 identity key.
func (w *WSConn) Handshake(kind string, nodeID int, priv ed25519.PrivateKey) error {
	if err := w.Send(model.SynFrame{
		Type:   model.FrameSYN,
		NodeID: nodeID,
		Kind:   kind,
		FW:     "client-1",
	}); err != nil {
		return err
	}
	var ack model.SynAckFrame
	if err := w.Recv(&ack); err != nil {
		return fmt.Errorf("read SYN-ACK: %w", err)
	}
	if ack.Type != model.FrameSYNACK {
		return fmt.Errorf("expected SYN-ACK, got %q", ack.Type)
	}
	nonce, err := hex.DecodeString(ack.Nonce)
	if err != nil {
		return fmt.Errorf("decode SYN-ACK nonce: %w", err)
	}
	msg := append([]byte("pilOt/ack/v1"+ack.SessionID), nonce...)
	if err := w.Send(model.AckFrame{Type: model.FrameACK,
		Sig: hex.EncodeToString(ed25519.Sign(priv, msg))}); err != nil {
		return err
	}
	var est model.EstablishedFrame
	if err := w.Recv(&est); err != nil {
		return fmt.Errorf("read ESTABLISHED: %w", err)
	}
	if est.Type != model.FrameEstablished {
		return fmt.Errorf("expected ESTABLISHED, got %q", est.Type)
	}
	return nil
}
