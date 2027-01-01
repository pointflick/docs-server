package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"gesture-visualiser/internal/imu"
	"gesture-visualiser/internal/source"
)

func newTestServer(t *testing.T, sample *source.SampleSource) (*Server, context.CancelFunc) {
	t.Helper()
	srv := New(sample, nil, Options{SampleSource: sample, SampleRateHz: sample.RateHz, SourceLabel: "sample"})
	ctx, cancel := context.WithCancel(context.Background())
	srv.Start(ctx)
	return srv, cancel
}

func TestHTTPStatusAndScenarios(t *testing.T) {
	sample := source.NewSampleSource(100, "rest", "test-bmi270")
	srv, cancel := newTestServer(t, sample)
	defer cancel()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var status map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if status["ok"] != true {
		t.Fatalf("status %+v", status)
	}
	if status["source"] != "sample" {
		t.Fatalf("source %+v", status["source"])
	}
	if status["scenario"] != "rest" {
		t.Fatalf("scenario %+v", status["scenario"])
	}
	if status["spatialSupported"] != true {
		t.Fatalf("spatialSupported %+v", status["spatialSupported"])
	}
	if status["spatialMeasured"] != false {
		t.Fatalf("spatialMeasured %+v", status["spatialMeasured"])
	}

	resp2, err := http.Get(ts.URL + "/api/scenarios")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	var scenarios struct {
		Scenarios []source.ScenarioInfo `json:"scenarios"`
		Current   string                `json:"current"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&scenarios); err != nil {
		t.Fatal(err)
	}
	if len(scenarios.Scenarios) == 0 {
		t.Fatal("no scenarios returned")
	}
	if scenarios.Current != "rest" {
		t.Fatalf("current %q", scenarios.Current)
	}
}

func readMessage(t *testing.T, conn *websocket.Conn, timeout time.Duration) map[string]any {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var msg map[string]any
	if err := json.Unmarshal(payload, &msg); err != nil {
		t.Fatalf("unmarshal %q: %v", payload, err)
	}
	return msg
}

func readUntil(t *testing.T, conn *websocket.Conn, timeout time.Duration, pred func(map[string]any) bool) map[string]any {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		msg := readMessage(t, conn, time.Until(deadline))
		if pred(msg) {
			return msg
		}
	}
	t.Fatal("timed out waiting for matching message")
	return nil
}

func TestWebSocketStreamsAccelerometerSamples(t *testing.T) {
	sample := source.NewSampleSource(200, "rest", "test-bmi270")
	srv, cancel := newTestServer(t, sample)
	defer cancel()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// hello first.
	hello := readMessage(t, conn, 3*time.Second)
	if hello["type"] != "hello" {
		t.Fatalf("first message %+v", hello)
	}
	if hello["protocolVersion"].(float64) != ProtocolVersion {
		t.Fatalf("protocolVersion %+v", hello["protocolVersion"])
	}
	if hello["spatialSupported"] != true {
		t.Fatalf("spatialSupported %+v", hello["spatialSupported"])
	}
	if hello["spatialMeasured"] != false {
		t.Fatalf("spatialMeasured %+v", hello["spatialMeasured"])
	}
	if _, ok := hello["scenarios"]; !ok {
		t.Fatalf("hello missing scenarios: %+v", hello)
	}

	// accelerometer samples flow.
	accelMsg := readUntil(t, conn, 3*time.Second, func(m map[string]any) bool { return m["type"] == imu.SampleTypeAccel })
	if accelMsg["deviceId"] != "test-bmi270" {
		t.Fatalf("deviceId %+v", accelMsg["deviceId"])
	}
	if accelMsg["source"] != "sample" {
		t.Fatalf("source %+v", accelMsg["source"])
	}
	if accelMsg["scenario"] != "rest" {
		t.Fatalf("scenario %+v", accelMsg["scenario"])
	}
	accel, ok := accelMsg["accelG"].(map[string]any)
	if !ok {
		t.Fatalf("accelG missing %+v", accelMsg)
	}
	for _, k := range []string{"x", "y", "z"} {
		if _, ok := accel[k]; !ok {
			t.Fatalf("accelG.%s missing %+v", k, accel)
		}
	}
	for _, k := range []string{"magnitudeG", "magnitudeMs2", "accelMs2", "timestampMs", "seq"} {
		if _, ok := accelMsg[k]; !ok {
			t.Fatalf("%s missing %+v", k, accelMsg)
		}
	}
	spatial, ok := accelMsg["spatial"].(map[string]any)
	if !ok {
		t.Fatalf("spatial pose missing %+v", accelMsg)
	}
	for _, k := range []string{"position", "orientation", "velocity", "frame"} {
		if _, ok := spatial[k]; !ok {
			t.Fatalf("spatial.%s missing %+v", k, spatial)
		}
	}

	// ping / pong.
	if err := conn.WriteJSON(map[string]string{"type": "ping"}); err != nil {
		t.Fatal(err)
	}
	readUntil(t, conn, 3*time.Second, func(m map[string]any) bool { return m["type"] == "pong" })

	// scenario change command.
	if err := conn.WriteJSON(map[string]string{"type": "setScenario", "scenario": "shake"}); err != nil {
		t.Fatal(err)
	}
	readUntil(t, conn, 3*time.Second, func(m map[string]any) bool {
		return m["type"] == "status" && m["message"] == "scenario set"
	})
	readUntil(t, conn, 3*time.Second, func(m map[string]any) bool {
		return m["type"] == imu.SampleTypeAccel && m["scenario"] == "shake"
	})

	// scenario pause / restart commands.
	if err := conn.WriteJSON(map[string]string{"type": "pauseScenario"}); err != nil {
		t.Fatal(err)
	}
	readUntil(t, conn, 3*time.Second, func(m map[string]any) bool {
		return m["type"] == "status" && m["message"] == "scenario paused"
	})
	if !sample.ScenarioPaused() {
		t.Fatal("scenario not paused after command")
	}
	if err := conn.WriteJSON(map[string]string{"type": "restartScenario"}); err != nil {
		t.Fatal(err)
	}
	readUntil(t, conn, 3*time.Second, func(m map[string]any) bool {
		return m["type"] == "status" && m["message"] == "scenario restarted"
	})
	if err := conn.WriteJSON(map[string]any{"type": "setScenarioPaused", "paused": false}); err != nil {
		t.Fatal(err)
	}
	readUntil(t, conn, 3*time.Second, func(m map[string]any) bool {
		return m["type"] == "status" && m["message"] == "scenario resumed"
	})
	if sample.ScenarioPaused() {
		t.Fatal("scenario not resumed after command")
	}

	// bad scenario rejected.
	if err := conn.WriteJSON(map[string]string{"type": "setScenario", "scenario": "nope"}); err != nil {
		t.Fatal(err)
	}
	readUntil(t, conn, 3*time.Second, func(m map[string]any) bool {
		return m["type"] == "status" && m["level"] == "error"
	})

	// unknown command reported.
	if err := conn.WriteJSON(map[string]string{"type": "wat"}); err != nil {
		t.Fatal(err)
	}
	readUntil(t, conn, 3*time.Second, func(m map[string]any) bool {
		return m["type"] == "status" && m["level"] == "warn"
	})

	if srv.SamplesTotal() == 0 {
		t.Fatal("no samples counted")
	}
	if srv.Clients() != 1 {
		t.Fatalf("clients %d", srv.Clients())
	}
}

func TestServerServesStaticAndCORS(t *testing.T) {
	sample := source.NewSampleSource(100, "", "")
	srv, cancel := newTestServer(t, sample)
	defer cancel()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/status", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("CORS header %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
}
