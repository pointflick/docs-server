// WebSocket stream transport: gorilla/websocket upgrade, signed
// handshake (SYN/SYN-ACK/ACK), and rx/edge frame dispatch (docs/09 streams).
package controlplane

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	// Workshop server on a trusted LAN: non-browser simulator clients
	// send no Origin; browser admin tools are same-origin. Production
	// deployments set a stricter CheckOrigin with the TLS terminator.
	CheckOrigin: func(r *http.Request) bool { return true },
}

type Conn struct {
	ws          *websocket.Conn
	kind        string
	nodeID      int
	streamSes   string
	workload    *model.Workload
	established bool
	nonce       []byte
	wmu         sync.Mutex
	closed      atomic.Bool
	selectCache map[int]model.SelectResultFrame
}

func (c *Conn) markClosed() { c.closed.Store(true) }

// SendJSON is safe for concurrent use (one writer at a time).

// SendJSON is safe for concurrent use (one writer at a time).
func (c *Conn) SendJSON(v any) bool {
	if c.closed.Load() {
		return false
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if err := c.ws.WriteJSON(v); err != nil {
		c.closed.Store(true)
		return false
	}
	return true
}

func (c *Conn) SendClose(code uint16) {
	_ = c.ws.WriteControl(websocket.CloseMessage,
		websocket.FormatCloseMessage(int(code), ""), time.Now().Add(time.Second))
	c.markClosed()
}

// maxWSMessageBytes caps a single WS message (frames are small JSON).
const maxWSMessageBytes = 64 << 10

func (s *Server) streamWS(c *gin.Context) {
	kind := c.Param("kind")
	if kind != model.KindRx && kind != model.KindEdge {
		c.Status(http.StatusNotFound)
		return
	}
	gc, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		s.cp.Log.Warn("ws upgrade failed", "kind", kind, "err", err)
		return
	}
	gc.SetReadLimit(maxWSMessageBytes)
	conn := &Conn{ws: gc, kind: kind, selectCache: map[int]model.SelectResultFrame{}}
	s.serveConn(conn)
}

func (s *Server) serveConn(conn *Conn) {
	// Connection lifecycle:
	//  1. Await SYN (node identity claim) -> SYN-ACK (session nonce).
	//  2. Await ACK (signature over the nonce) -> ESTABLISHED.
	//  3. Application frames only after ESTABLISHED; failures RST+close.
	//  4. On exit: unregister and end any rx binding (docs/12 §5).
	// Frames decode into typed model.* structs by their type field.
	cp := s.cp
	var ackDeadline time.Time
	defer func() {
		if conn.established {
			s.cp.Metrics.WsClosed(conn.kind)
		}
		conn.markClosed()
		_ = conn.ws.Close()
		s.mu.Lock()
		if conn.kind == model.KindRx && s.rxConns[conn.nodeID] == conn {
			delete(s.rxConns, conn.nodeID)
		}
		if conn.kind == model.KindEdge && s.edgeConns[conn.nodeID] == conn {
			delete(s.edgeConns, conn.nodeID)
		}
		s.mu.Unlock()
		if conn.kind == model.KindRx && conn.nodeID != 0 {
			cp.EndBinding(conn.nodeID, "closed")
		}
	}()
	for !conn.closed.Load() {
		// Pre-ESTABLISHED the ACK deadline bounds the handshake; after it
		// the read blocks until the peer or the transport idle policy acts.
		if !conn.established && !ackDeadline.IsZero() {
			_ = conn.ws.SetReadDeadline(ackDeadline)
		} else {
			_ = conn.ws.SetReadDeadline(time.Time{})
		}
		_, payload, err := conn.ws.ReadMessage()
		if err != nil {
			if !ackDeadline.IsZero() && time.Now().After(ackDeadline) {
				conn.SendJSON(model.RSTFrame{Type: model.FrameRST, Code: "handshake_timeout",
					Message: "no ACK in time"})
				conn.SendClose(4408)
			}
			return
		}
		var head struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(payload, &head) != nil {
			continue
		}
		ftype := head.Type
		if !conn.established {
			switch ftype {
			case model.FrameSYN:
				var fr model.SynFrame
				if json.Unmarshal(payload, &fr) != nil {
					continue
				}
				wl := cp.WorkloadByNode(conn.kind, fr.NodeID)
				if wl == nil || fr.Kind != conn.kind {
					cp.Log.Warn("stream handshake rejected: unknown node",
						"kind", conn.kind, "node_id", fr.NodeID)
					conn.SendJSON(model.RSTFrame{Type: model.FrameRST,
						Code: utils.ErrUnauthorized.Error(), Message: "unknown node"})
					conn.SendClose(4401)
					return
				}
				conn.workload = wl
				conn.nodeID = fr.NodeID
				conn.streamSes = utils.RandHex("ses", 8)
				conn.nonce = utils.RandBytes(16)
				conn.SendJSON(model.SynAckFrame{Type: model.FrameSYNACK,
					SessionID: conn.streamSes, Nonce: hex.EncodeToString(conn.nonce)})
				ackDeadline = time.Now().Add(30 * time.Second)
			case model.FrameACK:
				var fr model.AckFrame
				if json.Unmarshal(payload, &fr) != nil {
					continue
				}
				sig, _ := hex.DecodeString(fr.Sig)
				msg := append([]byte("pilOt/ack/v1"+conn.streamSes), conn.nonce...)
				pub, _ := hex.DecodeString(conn.workload.IDPub)
				if !ed25519.Verify(ed25519.PublicKey(pub), msg, sig) {
					cp.Log.Warn("stream handshake rejected: bad ACK signature",
						"kind", conn.kind, "node_id", conn.nodeID)
					conn.SendJSON(model.RSTFrame{Type: model.FrameRST,
						Code: utils.ErrUnauthorized.Error(), Message: "bad ACK signature"})
					conn.SendClose(4401)
					return
				}
				conn.established = true
				est := model.EstablishedFrame{Type: model.FrameEstablished,
					SessionID: conn.streamSes, NodeID: conn.nodeID}
				s.mu.Lock()
				if conn.kind == model.KindRx {
					est.Limits = &model.StreamLimits{ReportsPerS: 20}
					s.rxConns[conn.nodeID] = conn
				} else {
					s.edgeConns[conn.nodeID] = conn
				}
				s.mu.Unlock()
				cp.Log.Info("stream established", "kind", conn.kind,
					"node_id", conn.nodeID, "session_id", conn.streamSes)
				cp.Metrics.WsEstablished(conn.kind)
				conn.SendJSON(est)
			}
			continue
		}
		switch ftype {
		case model.FrameRST:
			return
		case model.FramePing:
			var fr model.PingFrame
			_ = json.Unmarshal(payload, &fr)
			conn.SendJSON(model.PongFrame{Type: model.FramePong, T: fr.T})
		case model.FrameFIN:
			if conn.kind == model.KindRx {
				cp.EndBinding(conn.nodeID, "fin")
			}
			conn.SendJSON(model.FinAckFrame{Type: model.FrameFINACK})
			conn.SendClose(1000)
			return
		case model.FrameIRSelect:
			var fr model.IRSelectFrame
			if json.Unmarshal(payload, &fr) != nil {
				continue
			}
			s.rxIrSelect(conn, fr)
		case model.FrameLinkStats:
			var fr model.LinkStatsFrame
			if err := json.Unmarshal(payload, &fr); err != nil {
				cp.Log.Debug("link_stats decode failed; sample dropped", "err", err)
				continue
			}
			cp.RecordLinkStats(conn.nodeID, fr.Links)
		case model.FrameLeaseRequest:
			var fr model.LeaseRequestFrame
			if json.Unmarshal(payload, &fr) != nil {
				continue
			}
			res, err := cp.LeaseRequest(conn.nodeID, LeaseReqBody{
				RingID: fr.RingID, Label: fr.Label, EphPub: fr.EphPub,
				EnrollDeviceID: fr.EnrollDeviceID, ProofNonce: fr.ProofNonce,
				EnrollProof: fr.EnrollProof, RequestID: fr.RequestID})
			s.reply(conn, fr.RequestID, res, err)
		case model.FrameLeaseProof:
			var fr model.LeaseProofFrame
			if json.Unmarshal(payload, &fr) != nil {
				continue
			}
			conn.SendJSON(cp.LeaseProof(fr.RequestID, fr.ProofSig))
		case model.FrameChallengeResult:
			var fr model.ChallengeResultFrame
			if json.Unmarshal(payload, &fr) != nil {
				continue
			}
			cp.CompleteChallenge(fr.ChallengeID, fr.Status, fr.Sig)
		case model.FrameCommand:
			var fr model.CommandFrame
			if json.Unmarshal(payload, &fr) != nil {
				continue
			}
			if !cp.rates.Allow(fmt.Sprintf("cmd:%d", conn.nodeID), 200, 100) {
				retry := 250
				conn.SendJSON(model.ErrorFrame{Type: model.FrameError,
					Code: utils.ErrRateLimited.Error(), Message: "command rate limited",
					RetryAfterMs: &retry})
				continue
			}
			conn.SendJSON(cp.HandleCommand(fr)) // outcome counted in core
		default:
			conn.SendJSON(model.ErrorFrame{Type: model.FrameError,
				Code:    utils.ErrBadFrame.Error(),
				Message: fmt.Sprintf("unknown frame %q", ftype)})
		}
	}
}

func (s *Server) reply(conn *Conn, ref string, res any, err error) {
	if err != nil {
		if ce, ok := errors.AsType[*utils.Error](err); ok {
			fr := model.ErrorFrame{Type: model.FrameError, Code: ce.Code, Message: ce.Message}
			if ref != "" {
				fr.Ref = ref
			}
			conn.SendJSON(fr)
			return
		}
		conn.SendJSON(model.ErrorFrame{Type: model.FrameError,
			Code: utils.ErrInternal.Error(), Message: err.Error()})
		return
	}
	conn.SendJSON(res)
}

func (s *Server) rxIrSelect(conn *Conn, frame model.IRSelectFrame) {
	cp := s.cp
	seq := frame.Seq
	if cached, ok := conn.selectCache[seq]; ok {
		conn.SendJSON(cached)
		return
	}
	// Steps: 1. rate-limit, 2. begin select (immediate or pending bind),
	// 3. forward challenge to the selected edge, 4. await + reply.
	if !cp.rates.Allow(fmt.Sprintf("ir:%d", conn.nodeID), 40, 20) {
		out := model.SelectResultFrame{Type: model.FrameSelectResult, Seq: seq,
			Status: model.StatusRateLimited, Reason: model.StatusRateLimited}
		conn.selectCache[seq] = out
		cp.Metrics.Bind(out.Status)
		conn.SendJSON(out)
		return
	}
	pending, res, isPending := cp.BeginSelect(conn.nodeID, frame.IRID)
	out := model.SelectResultFrame{Type: model.FrameSelectResult, Seq: seq}
	apply := func(o *model.BindOutcome) {
		if o == nil {
			return
		}
		out.Status = o.Status
		out.DeviceID = o.DeviceID
		out.SessionID = o.SessionID
		out.ChallengeID = o.ChallengeID
		out.Reason = o.Reason
	}
	switch {
	case !isPending:
		apply(res)
	case cp.EdgeTransport == nil && !s.sendEdge(pending.EdgeID, pending.Frame):
		cp.CancelBind(pending.ChallengeID)
		out.Status = model.StatusDenied
		out.Reason = "ring_offline"
		out.DeviceID = pending.DeviceID
	default:
		select {
		case <-pending.Done:
			apply(pending.Result)
		case <-time.After(time.Duration(max(1, int(pending.ExpiresAt-utils.Now())+1)) * time.Second):
			cp.CancelBind(pending.ChallengeID)
			out.Status = model.StatusTimeout
			out.DeviceID = pending.DeviceID
		}
	}
	conn.selectCache[seq] = out
	cp.Metrics.Bind(out.Status)
	conn.SendJSON(out)
}
