package server

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"gesture-visualiser/internal/source"
)

// --- WebSocket clients -------------------------------------------------------

type wsClient struct {
	conn *websocket.Conn
	send chan []byte
	id   uint64

	server *Server
}

var clientIDCounter atomic.Uint64

const (
	wsWriteWait  = 10 * time.Second
	wsPongWait   = 60 * time.Second
	wsPingPeriod = 45 * time.Second
	wsMaxMessage = 16 * 1024
	wsSendBuffer = 256
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	// Local-first tool; CORS headers are permissive too. Tighten origins
	// before exposing on an untrusted network.
	CheckOrigin: func(r *http.Request) bool { return true },
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("websocket upgrade: %v", err)
		return
	}

	client := &wsClient{
		conn:   conn,
		send:   make(chan []byte, wsSendBuffer),
		id:     clientIDCounter.Add(1),
		server: s,
	}

	s.hub.add(client)
	client.trySend(mustJSON(s.hello()))

	go client.writePump()
	client.readPump() // blocks until disconnect; then unregisters
}

func (c *wsClient) trySend(b []byte) {
	select {
	case c.send <- b:
	default:
		// Slow consumer; drop rather than block.
	}
}

func (c *wsClient) readPump() {
	defer func() {
		c.server.hub.remove(c)
		_ = c.conn.Close()
	}()

	c.conn.SetReadLimit(wsMaxMessage)
	_ = c.conn.SetReadDeadline(time.Now().Add(wsPongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(wsPongWait))
		return nil
	})

	for {
		_, payload, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		c.handleCommand(payload)
	}
}

func (c *wsClient) handleCommand(payload []byte) {
	var cmd Command
	if err := json.Unmarshal(payload, &cmd); err != nil {
		c.trySend(mustJSON(StatusMessage{Type: "status", Level: "warn", Message: "malformed command JSON: " + err.Error()}))
		return
	}

	switch cmd.Type {
	case "ping":
		c.trySend(mustJSON(map[string]any{"type": "pong", "serverTimeMs": time.Now().UnixMilli()}))
	case "setScenario":
		if c.server.opts.SampleSource == nil {
			c.trySend(mustJSON(StatusMessage{Type: "status", Level: "warn", Message: "scenario selection requires the sample source", Scenario: cmd.Scenario}))
			return
		}
		if err := c.server.opts.SampleSource.SetScenario(cmd.Scenario); err != nil {
			c.trySend(mustJSON(StatusMessage{Type: "status", Level: "error", Message: err.Error()}))
			return
		}
		c.server.hub.broadcastJSON(StatusMessage{Type: "status", Level: "info", Message: "scenario set", Scenario: cmd.Scenario})
	case "pauseScenario":
		if c.server.opts.SampleSource == nil {
			c.trySend(mustJSON(StatusMessage{Type: "status", Level: "warn", Message: "scenario pause requires the sample source"}))
			return
		}
		c.server.opts.SampleSource.PauseScenario()
		c.server.hub.broadcastJSON(StatusMessage{Type: "status", Level: "info", Message: "scenario paused", Scenario: c.server.opts.SampleSource.CurrentScenario()})
	case "resumeScenario":
		if c.server.opts.SampleSource == nil {
			c.trySend(mustJSON(StatusMessage{Type: "status", Level: "warn", Message: "scenario resume requires the sample source"}))
			return
		}
		c.server.opts.SampleSource.ResumeScenario()
		c.server.hub.broadcastJSON(StatusMessage{Type: "status", Level: "info", Message: "scenario resumed", Scenario: c.server.opts.SampleSource.CurrentScenario()})
	case "setScenarioPaused":
		if c.server.opts.SampleSource == nil {
			c.trySend(mustJSON(StatusMessage{Type: "status", Level: "warn", Message: "scenario pause requires the sample source"}))
			return
		}
		c.server.opts.SampleSource.SetScenarioPaused(cmd.Paused)
		msg := "scenario resumed"
		if cmd.Paused {
			msg = "scenario paused"
		}
		c.server.hub.broadcastJSON(StatusMessage{Type: "status", Level: "info", Message: msg, Scenario: c.server.opts.SampleSource.CurrentScenario()})
	case "restartScenario":
		if c.server.opts.SampleSource == nil {
			c.trySend(mustJSON(StatusMessage{Type: "status", Level: "warn", Message: "scenario restart requires the sample source"}))
			return
		}
		c.server.opts.SampleSource.RestartScenario()
		c.server.hub.broadcastJSON(StatusMessage{Type: "status", Level: "info", Message: "scenario restarted", Scenario: c.server.opts.SampleSource.CurrentScenario()})
	case "getScenarios":
		current := ""
		var scenarios []source.ScenarioInfo
		if c.server.opts.SampleSource != nil {
			current = c.server.opts.SampleSource.CurrentScenario()
			scenarios = source.Scenarios()
		}
		c.trySend(mustJSON(map[string]any{"type": "scenarios", "scenarios": scenarios, "current": current}))
	case "":
		// Ignore empty.
	default:
		c.trySend(mustJSON(StatusMessage{Type: "status", Level: "warn", Message: "unknown command type: " + cmd.Type}))
	}
}

func (c *wsClient) writePump() {
	ticker := time.NewTicker(wsPingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		// Messages are plain data; marshal can't fail.
		return []byte(`{"type":"status","level":"error","message":"internal marshal error"}`)
	}
	return b
}

// Hub tracks connected clients and fans out messages, dropping for slow
// consumers rather than blocking the source.
type Hub struct {
	mu      sync.RWMutex
	clients map[*wsClient]struct{}
}

func newHub() *Hub {
	return &Hub{clients: make(map[*wsClient]struct{})}
}

func (h *Hub) add(c *wsClient) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
}

func (h *Hub) remove(c *wsClient) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		// Close send only if no sender will write... we don't close;
		// GC reclaims. Sends are non-blocking selects.
	}
	h.mu.Unlock()
}

func (h *Hub) clientCount() int {
	h.mu.RLock()
	n := len(h.clients)
	h.mu.RUnlock()
	return n
}

// broadcastJSON marshals v and sends to all clients. Returns true if at least
// one client received it (caller uses it for stats).
func (h *Hub) broadcastJSON(v any) bool {
	b := mustJSON(v)

	h.mu.RLock()
	defer h.mu.RUnlock()

	if len(h.clients) == 0 {
		return false
	}
	for c := range h.clients {
		select {
		case c.send <- b:
		default:
			// Slow consumer; drop this frame for them.
		}
	}
	return true
}
