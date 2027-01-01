// Package server exposes accelerometer samples over a WebSocket stream and
// serves the web visualiser. Transport is plain WS by default; WSS is enabled
// at the HTTP server layer with TLS certificates (see main). Message schema:
// docs/PROTOCOL.md.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"sync/atomic"
	"time"

	"gesture-visualiser/internal/imu"
	"gesture-visualiser/internal/mlsvc"
	"gesture-visualiser/internal/source"
)

// ProtocolVersion is the streaming protocol version announced in hello.
const ProtocolVersion = 1

// HelloMessage is sent to each client on connect.
type HelloMessage struct {
	Type             string                `json:"type"` // "hello"
	ProtocolVersion  int                   `json:"protocolVersion"`
	ServerTimeMs     int64                 `json:"serverTimeMs"`
	Source           string                `json:"source"`
	DeviceID         string                `json:"deviceId"`
	SampleRateHz     float64               `json:"sampleRateHz,omitempty"`
	Scenario         string                `json:"scenario,omitempty"`
	Scenarios        []source.ScenarioInfo `json:"scenarios,omitempty"`
	Units            map[string]string     `json:"units"`
	AccelAxes        string                `json:"accelAxes"`
	SpatialSupported bool                  `json:"spatialSupported"` // protocol + rendering support
	SpatialMeasured  bool                  `json:"spatialMeasured"`  // real measured-pose producer
	ScenarioPaused   bool                  `json:"scenarioPaused,omitempty"`
	Future           []string              `json:"future"`
}

// StatusMessage conveys scenario changes, warnings, errors.
type StatusMessage struct {
	Type     string `json:"type"`  // "status"
	Level    string `json:"level"` // "info" | "warn" | "error"
	Message  string `json:"message"`
	Scenario string `json:"scenario,omitempty"`
}

// Command is a client->server control message.
type Command struct {
	Type     string `json:"type"`
	Scenario string `json:"scenario,omitempty"`
	Paused   bool   `json:"paused,omitempty"` // for setScenarioPaused
}

// Options configures a Server.
type Options struct {
	// SampleSource, when non-nil, enables scenario selection commands and
	// scenario advertisement (sample source).
	SampleSource *source.SampleSource

	SampleRateHz float64
	SourceLabel  string

	// ML, when non-nil, enables the embedded gesture ML pipeline fed by the
	// same sample stream (see /api/ml/*).
	ML *mlsvc.Service
}

// PoseResetter can reset source-owned integrated pose. Web rendering has a
// separate reset; sources without measured/integrated pose return supported=false.
type PoseResetter interface {
	ResetPose()
}

// Server streams accelerometer samples to WebSocket clients and serves the
// embedded web app.
type Server struct {
	src  source.Source
	web  fs.FS
	opts Options

	hub *Hub

	samplesTotal atomic.Uint64
	sourceErr    atomic.Value // string

	startedAt time.Time
}

// New creates a Server reading samples from src and serving static files from
// web (rooted at the web app directory).
func New(src source.Source, web fs.FS, opts Options) *Server {
	if opts.SourceLabel == "" {
		opts.SourceLabel = src.Name()
	}
	srv := &Server{
		src:       src,
		web:       web,
		opts:      opts,
		hub:       newHub(),
		startedAt: time.Now(),
	}
	if opts.ML != nil {
		opts.ML.SetSink(func(msg any) { srv.hub.broadcastJSON(msg) })
	}
	return srv
}

// SamplesTotal returns how many samples have been broadcast.
func (s *Server) SamplesTotal() uint64 { return s.samplesTotal.Load() }

// Clients returns connected WebSocket clients.
func (s *Server) Clients() int { return s.hub.clientCount() }

// SourceError returns the most recent source error, if any.
func (s *Server) SourceError() string {
	if v, ok := s.sourceErr.Load().(string); ok {
		return v
	}
	return ""
}

// Start launches the source pump. Samples are broadcast as JSON accel
// messages. The returned stop function cancels; it is safe to call once.
func (s *Server) Start(ctx context.Context) {
	samples := make(chan imu.Sample, 256)

	srcCtx, cancel := context.WithCancel(ctx)

	go func() {
		err := s.src.Run(srcCtx, samples)
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			msg := err.Error()
			s.sourceErr.Store(msg)
			log.Printf("source %s stopped with error: %v", s.src.Name(), err)
			s.hub.broadcastJSON(StatusMessage{Type: "status", Level: "error", Message: msg})
		}
	}()

	go func() {
		defer cancel()
		for {
			select {
			case <-srcCtx.Done():
				return
			case sample, ok := <-samples:
				if !ok {
					return
				}
				s.hub.broadcastJSON(sample)
				s.samplesTotal.Add(1)
				if s.opts.ML != nil {
					s.opts.ML.OnSample(sample)
				}
			}
		}
	}()
}

// Handler returns the HTTP handler: /ws, /api/*, and static files.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/scenarios", s.handleScenarios)
	mux.HandleFunc("/api/protocol", s.handleProtocol)
	mux.HandleFunc("/api/ble/reconnect", s.handleBLEReconnect)
	mux.HandleFunc("/api/pose/zupt-ramp", s.handleZuptramp)
	mux.HandleFunc("/api/pose/reset", s.handlePoseReset)
	s.registerMLRoutes(mux)
	mux.HandleFunc("/api/pose/integration", s.handlePoseIntegration)

	if s.web != nil {
		fileServer := http.FileServer(http.FS(s.web))
		// Assets are embedded at build time; without this a browser can serve a
		// heuristically cached old index.html after a rebuild/restart.
		mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store, must-revalidate")
			fileServer.ServeHTTP(w, r)
		}))
	}

	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handlePoseIntegration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "POST required"})
		return
	}

	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
		return
	}

	supported := false
	enabled := req.Enabled
	if pose, ok := s.src.(interface{ SetPoseIntegration(bool) }); ok {
		pose.SetPoseIntegration(req.Enabled)
		supported = true
	}
	if pose, ok := s.src.(interface{ PoseIntegrationEnabled() bool }); ok {
		enabled = pose.PoseIntegrationEnabled()
	}

	mode := "orientation_only"
	if enabled {
		mode = "translation_integration"
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":        true,
		"supported": supported,
		"enabled":   enabled,
		"mode":      mode,
	})
}

// handleBLEReconnect: instant-connect button. Cancels the current
// scan/session (or wakes the 30 s retry sleep) so the BLE loop rescans +
// reconnects + resubscribes immediately. POST only.
func (s *Server) handleBLEReconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "POST required"})
		return
	}

	supported := false
	requested := false
	if reconnecter, ok := s.src.(interface{ RequestReconnect() bool }); ok {
		requested = reconnecter.RequestReconnect()
		supported = requested
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":        true,
		"supported": supported,
		"requested": requested,
		"message":   "instant reconnect requested",
	})
}

// handleZuptramp sets the runtime ZUPT velocity ramp rate (webapp slider).
// POST {"perSec": number}; 0 = instant stop.
func (s *Server) handleZuptramp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "POST required"})
		return
	}
	var req struct {
		PerSec float64 `json:"perSec"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	supported := false
	if setter, ok := s.src.(interface{ SetZUPTRampPerS(float64) }); ok {
		setter.SetZUPTRampPerS(req.PerSec)
		supported = true
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":        true,
		"supported": supported,
		"perSec":    req.PerSec,
	})
}

func (s *Server) handlePoseReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "POST required"})
		return
	}

	supported := false
	calibrationMs := uint64(0)
	if resetter, ok := s.src.(PoseResetter); ok {
		resetter.ResetPose()
		supported = true
		calibrationMs = 5000
		if calibrated, ok := s.src.(interface{ CalibrationDurationMS() uint64 }); ok {
			calibrationMs = calibrated.CalibrationDurationMS()
		}
		if pose, ok := s.src.(interface{ PoseIntegrationEnabled() bool }); ok && !pose.PoseIntegrationEnabled() {
			calibrationMs = 0
		}
	}
	// Orientation is not reset: report the currently detected orientation.
	var orientation any = nil
	if detected, ok := s.src.(interface {
		DetectedOrientation() (imu.Quaternion, bool)
	}); ok {
		if q, found := detected.DetectedOrientation(); found {
			orientation = q
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":            true,
		"supported":     supported,
		"position":      imu.Vector3{},
		"velocity":      imu.Vector3{},
		"orientation":   orientation,
		"renderingOnly": !supported,
		"calibrationMs": calibrationMs,
	})
}

func (s *Server) handleScenarios(w http.ResponseWriter, r *http.Request) {
	if s.opts.SampleSource == nil {
		writeJSON(w, map[string]any{"scenarios": []source.ScenarioInfo{}, "source": s.opts.SourceLabel})
		return
	}
	writeJSON(w, map[string]any{
		"scenarios": source.Scenarios(),
		"current":   s.opts.SampleSource.CurrentScenario(),
		"paused":    s.opts.SampleSource.ScenarioPaused(),
	})
}

func (s *Server) handleProtocol(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"protocolVersion": ProtocolVersion,
		"transport":       "websocket-json",
		"endpoint":        "/ws",
		"sampleType":      imu.SampleTypeAccel,
		"units": map[string]string{
			"accelG":    "g (multiples of standard gravity)",
			"accelMs2":  "m/s^2",
			"timestamp": "unix epoch ms",
		},
		"spatialSupported": true,  // renderer + protocol
		"spatialMeasured":  false, // no measured hardware producer
		"spatialReserved": []string{ // reserved real-world producer contract
			"sample.spatial.position",    // metres, world frame
			"sample.spatial.velocity",    // m/s, world frame
			"sample.spatial.orientation", // unit quaternion
		},
	})
}

func (s *Server) hello() HelloMessage {
	h := HelloMessage{
		Type:            "hello",
		ProtocolVersion: ProtocolVersion,
		ServerTimeMs:    time.Now().UnixMilli(),
		Source:          s.opts.SourceLabel,
		DeviceID:        s.src.DeviceID(),
		SampleRateHz:    s.opts.SampleRateHz,
		Units: map[string]string{
			"accelG":   "g",
			"accelMs2": "m/s^2",
			"time":     "unix epoch ms",
		},
		AccelAxes:        "sensor body frame X/Y/Z; +1 g on the axis pointing up at rest; no mounting remap applied",
		SpatialSupported: true,  // protocol + rendering; synthetic six_dof source
		SpatialMeasured:  false, // real measured-pose producer not implemented
		Future: []string{
			"real measured sample.spatial.position/velocity/orientation producer; renderSpatial() accepts it; synthetic six_dof available",
		},
	}
	if s.opts.SampleSource != nil {
		h.Scenario = s.opts.SampleSource.CurrentScenario()
		h.Scenarios = source.Scenarios()
		h.SampleRateHz = s.opts.SampleSource.RateHz
		h.ScenarioPaused = s.opts.SampleSource.ScenarioPaused()
	}
	return h
}
