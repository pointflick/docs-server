package mlsvc

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gesture-visualiser/internal/imu"
	"gesture-visualiser/internal/ml/pipeline"
	"gesture-visualiser/internal/ml/store"
)

// A saved model whose feature dimension predates the current layout must be
// discarded (not panic in Predict via mismatched standardization).
func TestStaleModelDimDiscarded(t *testing.T) {
	root := t.TempDir()
	stale := `{"inputDim":388,"w":[[0.1]],"b":[0],"mean":[0],"std":[1],"classes":["old"]}`
	if err := os.WriteFile(filepath.Join(root, "model.json"), []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	w := pipeline.Window{Data: [][]float32{{0, 0, 1, 0, 0, 0}}}
	// Must not panic; with no trained classes the result is empty.
	name, _, _ := s.Det.ClassifyOnce(w)
	if name != "" {
		t.Fatalf("classify name = %q, want empty", name)
	}
}

func TestInverseRotation(t *testing.T) {
	if !isInverseRotation([3]float64{90, 0, 0}, [3]float64{-80, 0, 0}) {
		t.Error("opposite yaw should be inverse")
	}
	if isInverseRotation([3]float64{90, 0, 0}, [3]float64{80, 0, 0}) {
		t.Error("same-direction repeat must not count as reset")
	}
	if isInverseRotation([3]float64{90, 0, 0}, [3]float64{0, 80, 0}) {
		// orthogonal: dot = 0, not inverse (but magnitudes are large)
		t.Error("orthogonal rotation is not an inverse reset")
	}
	if !isInverseRotation([3]float64{1, 0, 0}, [3]float64{80, 0, 0}) {
		t.Error("near-zero action rotation must always pass")
	}
	// Net integral: +100 dps roll for 100 frames @100Hz = +100°.
	rows := make([][]float32, 100)
	for i := range rows {
		rows[i] = []float32{0, 0, 1, 100, 0, 0}
	}
	net := netGyroIntegral(pipeline.Window{Data: rows})
	if net[0] < 99 || net[0] > 101 || net[1] != 0 || net[2] != 0 {
		t.Errorf("net = %v, want ~[100 0 0]", net)
	}
}

// While detection is armed, OnSample must emit ml_live (throttled) carrying
// the segmenter's moving state; while disarmed it must stay silent.
func TestLiveEmitWhileArmed(t *testing.T) {
	s := New(t.TempDir())
	defer s.Close()
	var msgs []map[string]any
	s.SetSink(func(m any) {
		if mm, ok := m.(map[string]any); ok && mm["type"] == "ml_live" {
			msgs = append(msgs, mm)
		}
	})
	feed := func(i int, gx float64) {
		g := &imu.Vector3{X: gx}
		s.OnSample(imu.Sample{
			Seq:         uint32(i),
			TimestampMs: int64(i * 20),
			AccelG:      imu.Vector3{Z: 1},
			GyroDps:     g,
		})
	}
	for i := 0; i < 5; i++ {
		feed(i, 0)
	}
	if len(msgs) != 0 {
		t.Fatalf("ml_live emitted while disarmed: %d", len(msgs))
	}
	s.SetDetect(true, nil)
	for i := 5; i < 40; i++ {
		feed(i, 0) // quiet: first armed emit (idle)
	}
	if len(msgs) == 0 {
		t.Fatal("no ml_live emitted while armed")
	}
	if msgs[len(msgs)-1]["moving"] != false {
		t.Fatalf("quiet stream moving = %v, want false", msgs[len(msgs)-1]["moving"])
	}
	// Bypass throttle for the moving assertion by resetting the clock.
	s.liveLast.Store(0)
	for i := 40; i < 60; i++ {
		feed(i, 120)
	}
	if msgs[len(msgs)-1]["moving"] != true {
		t.Fatalf("moving stream moving = %v, want true", msgs[len(msgs)-1]["moving"])
	}
}

func TestSplitActionResetReps(t *testing.T) {
	s := New(t.TempDir())
	g, err := s.CreateGesture("Pair Flick", store.KindActionReset, "")
	if err != nil {
		t.Fatal(err)
	}
	build := func(n int, gxFor func(i int) float32) pipeline.Window {
		data := make([][]float32, n)
		for i := range data {
			row := make([]float32, pipeline.WindowChannels)
			row[2] = 1
			row[3] = gxFor(i)
			data[i] = row
		}
		return pipeline.Window{Data: data, RawCount: n / 2}
	}
	// Rep 0: quiet 20, action (+200 dps) 80, apex quiet 50, reset (-200) 80, quiet 20.
	rep0 := build(250, func(i int) float32 {
		switch {
		case i < 20:
			return 0
		case i < 100:
			return 200
		case i < 150:
			return 0
		case i < 230:
			return -200
		default:
			return 0
		}
	})
	// Rep 1: fluid action+reset with no apex pause (cannot split).
	rep1 := build(180, func(i int) float32 {
		if i < 20 {
			return 0
		}
		if i < 100 {
			return 200
		}
		return -200
	})
	if _, err := s.St.SaveRep(g.Slug, rep0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.St.SaveRep(g.Slug, rep1); err != nil {
		t.Fatal(err)
	}
	updated, skipped, err := s.SplitActionResetReps(g.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if updated != 1 || skipped != 1 {
		t.Fatalf("updated=%d skipped=%d, want 1/1", updated, skipped)
	}
	rows, _, err := s.RepData(g.Slug, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Truncated at apex-run start (frame 100) + 40-frame pad = 140.
	if len(rows) != 140 {
		t.Fatalf("rep0 frames after split = %d, want 140", len(rows))
	}
	rows1, _, err := s.RepData(g.Slug, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows1) != 180 {
		t.Fatalf("rep1 frames = %d, want unchanged 180", len(rows1))
	}
}

func TestAutoSplitOnNew(t *testing.T) {
	root := t.TempDir()
	s1 := New(root)
	g, err := s1.CreateGesture("Auto Pair", store.KindActionReset, "")
	if err != nil {
		t.Fatal(err)
	}
	data := make([][]float32, 250)
	for i := range data {
		row := make([]float32, pipeline.WindowChannels)
		row[2] = 1
		switch {
		case i >= 20 && i < 100:
			row[3] = 200
		case i >= 150 && i < 230:
			row[3] = -200
		}
		data[i] = row
	}
	if _, err := s1.St.SaveRep(g.Slug, pipeline.Window{Data: data, RawCount: 200}); err != nil {
		t.Fatal(err)
	}
	s2 := New(root) // startup auto-split runs in background
	for i := 0; i < 80; i++ {
		rows, _, err := s2.RepData(g.Slug, 0)
		if err == nil && len(rows) == 140 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	rows, _, _ := s2.RepData(g.Slug, 0)
	t.Fatalf("auto-split did not truncate: frames=%d, want 140", len(rows))
}

// A completed action+reset pair saves only the action rep; the reset
// segment belongs to no gesture (it is not saved as a rep anywhere).
func TestResetSegmentNotSavedAsRep(t *testing.T) {
	s := New(t.TempDir())
	defer s.Close()
	cw, err := s.CreateGesture("cw", store.KindActionReset, "")
	if err != nil {
		t.Fatal(err)
	}
	ccw, err := s.CreateGesture("ccw", store.KindLoop, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.StartRecord(cw.Slug, 1, false); err != nil {
		t.Fatal(err)
	}
	feed := func(i int, gx float64) {
		g := &imu.Vector3{X: gx}
		s.OnSample(imu.Sample{
			Seq:         uint32(i),
			TimestampMs: int64(i * 20),
			AccelG:      imu.Vector3{Z: 1},
			GyroDps:     g,
		})
	}
	for i := 0; i < 250; i++ {
		var gx float64
		switch {
		case i >= 150 && i < 175:
			gx = 200 // action
		case i >= 200 && i < 225:
			gx = -200 // inverse reset
		}
		feed(i, gx)
	}
	for try := 0; try < 120; try++ {
		if len(s.St.Reps(cw.Slug)) >= 1 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(s.St.Reps(cw.Slug)) < 1 {
		t.Fatalf("cw reps=%d, want >=1 (action rep)", len(s.St.Reps(cw.Slug)))
	}
	// Give any erroneous reset-save a chance to appear, then assert none did.
	time.Sleep(200 * time.Millisecond)
	if n := len(s.St.Reps(ccw.Slug)); n != 0 {
		t.Fatalf("ccw reps=%d, want 0 (reset belongs to no gesture)", n)
	}
}

// A clean action + inverse reset produces exactly one RESET NOW prompt
// (awaiting_reset) followed by the recorded rep; no rejected-reset loop.
func TestActionResetSinglePromptThenRep(t *testing.T) {
	s := New(t.TempDir())
	defer s.Close()
	var statuses []string
	s.SetSink(func(msg any) {
		m, ok := msg.(map[string]any)
		if !ok || m["type"] != "ml_rec" || m["status"] == "done" {
			return
		}
		if st, ok := m["status"].(string); ok {
			statuses = append(statuses, st)
		}
	})
	g, err := s.CreateGesture("up", store.KindActionReset, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.StartRecord(g.Slug, 5, false); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 260; i++ {
		var gx float64
		switch {
		case i >= 20 && i < 45:
			gx = 200 // action (500 ms)
		case i >= 70 && i < 95:
			gx = -200 // inverse reset (500 ms)
		}
		v := &imu.Vector3{X: gx}
		s.OnSample(imu.Sample{
			Seq: uint32(i), TimestampMs: int64(i * 20),
			AccelG: imu.Vector3{Z: 1}, GyroDps: v,
		})
	}
	for try := 0; try < 120; try++ {
		if len(s.St.Reps(g.Slug)) >= 1 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	// Let the background retrain finish writing before TempDir cleanup.
	for try := 0; try < 120; try++ {
		if _, err := os.Stat(filepath.Join(s.root, "model.json")); err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if len(s.St.Reps(g.Slug)) != 1 {
		t.Fatalf("reps=%d, want 1; statuses=%v", len(s.St.Reps(g.Slug)), statuses)
	}
	want := []string{"recording", "awaiting_reset", "rep"}
	if len(statuses) != len(want) {
		t.Fatalf("statuses=%v, want %v", statuses, want)
	}
	for i := range want {
		if statuses[i] != want[i] {
			t.Fatalf("statuses=%v, want %v", statuses, want)
		}
	}
}

func TestShouldSuppressAsReset(t *testing.T) {
	prev := [3]float64{0, 100, 0}
	noQ := [4]float64{}
	// No quaternion info: net-only behaviour (legacy).
	if !shouldSuppressAsReset("cw", prev, [3]float64{0, -90, 0}, store.KindActionReset, 1000, 2000, noQ, noQ, false, noQ, false) {
		t.Error("inverse return of action+reset gesture must suppress")
	}
	if shouldSuppressAsReset("cw", prev, [3]float64{0, 90, 0}, store.KindActionReset, 1000, 2000, noQ, noQ, false, noQ, false) {
		t.Error("same-direction repeat must not suppress")
	}
	if shouldSuppressAsReset("cw", prev, [3]float64{0, -90, 0}, store.KindLoop, 1000, 2000, noQ, noQ, false, noQ, false) {
		t.Error("loop-kind previous gesture never suppresses")
	}
	if shouldSuppressAsReset("cw", prev, [3]float64{0, -5, 0}, store.KindActionReset, 1000, 2000, noQ, noQ, false, noQ, false) {
		t.Error("tiny candidate rotation must not suppress")
	}
	if shouldSuppressAsReset("", prev, [3]float64{0, -90, 0}, store.KindActionReset, 1000, 2000, noQ, noQ, false, noQ, false) {
		t.Error("no previous gesture must not suppress")
	}
	if shouldSuppressAsReset("cw", prev, [3]float64{0, -90, 0}, store.KindActionReset, 1000, 60000, noQ, noQ, false, noQ, false) {
		t.Error("inverse motion long after the action is standalone, not its reset")
	}
	// Orientation: a genuine return continues from the previous segment's
	// end orientation (apex, displaced from its start). A fresh gesture
	// performed after returning to rest starts near the previous start
	// orientation instead and must not suppress — even though it also
	// ends near rest after its own return (the old end-based check
	// swallowed exactly those sequential opposite gestures).
	ident := [4]float64{1, 0, 0, 0}
	rot120Z := [4]float64{0.5, 0, 0, 0.8660254} // 120° about z: |dot| vs ident = 0.5
	if !shouldSuppressAsReset("cw", prev, [3]float64{0, -90, 0}, store.KindActionReset, 1000, 2000, ident, rot120Z, true, rot120Z, true) {
		t.Error("candidate starting at previous end (apex) must suppress (return)")
	}
	if shouldSuppressAsReset("cw", prev, [3]float64{0, -90, 0}, store.KindActionReset, 1000, 2000, ident, rot120Z, true, ident, true) {
		t.Error("candidate starting back at rest must not suppress (fresh gesture)")
	}
	if shouldSuppressAsReset("cw", prev, [3]float64{0, -90, 0}, store.KindActionReset, 1000, 2000, ident, ident, true, rot120Z, true) {
		t.Error("previous segment already ended at its start (return inside it) must not suppress")
	}
	// Cross pairs are not opposites even when the raw dot product is
	// slightly negative: left-like [0,0,85] followed by down-like
	// [36,40,5] has cosine ~0.
	if shouldSuppressAsReset("left", [3]float64{0, 0, 85}, [3]float64{36, 40, 5}, store.KindActionReset, 1000, 2000, ident, rot120Z, true, rot120Z, true) {
		t.Error("cross pair (left->down, cosine ~0) must not suppress")
	}
	// Quaternion sign ambivalence: -q is the same rotation as q.
	negRot120Z := [4]float64{-0.5, 0, 0, -0.8660254}
	if !shouldSuppressAsReset("cw", prev, [3]float64{0, -90, 0}, store.KindActionReset, 1000, 2000, ident, rot120Z, true, negRot120Z, true) {
		t.Error("negated apex quaternion is still the previous end orientation (return)")
	}
}

func TestRawRecorderRoundTrip(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	defer s.Close()
	s.raw.Write(pipeline.Sample{Seq: 7, Tms: 1234, AX: 0.5, GravY: 1, HasGrav: true, QW: 1, HasQuat: true})
	s.raw.Flush()
	entries, err := os.ReadDir(filepath.Join(root, "raw"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("raw dir entries=%v err=%v", entries, err)
	}
	data, err := os.ReadFile(filepath.Join(root, "raw", entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 68 {
		t.Fatalf("record size = %d, want 68", len(data))
	}
	if got := binary.LittleEndian.Uint64(data[0:8]); got != 1234 {
		t.Errorf("tms = %d, want 1234", got)
	}
	if got := binary.LittleEndian.Uint32(data[8:12]); got != 7 {
		t.Errorf("seq = %d, want 7", got)
	}
	if got := binary.LittleEndian.Uint32(data[12:16]); got != 3 {
		t.Errorf("flags = %d, want 3 (grav|quat)", got)
	}
	if got := math.Float32frombits(binary.LittleEndian.Uint32(data[16:20])); got != 0.5 {
		t.Errorf("ax = %v, want 0.5", got)
	}
}

func TestDetectionHistoryRoundTrip(t *testing.T) {
	s := New(t.TempDir())
	defer s.Close()
	s.logGestureDetection("flick", 0.9, [][3]any{{"flick", 0.9, 0}}, 0.2, 1.8, 2.4)
	s.logResetDetection("flick", "wave-right", nil, 0.2, 1.0, 2.0)
	recs, err := s.Detections()
	if err != nil || len(recs) != 2 {
		t.Fatalf("detections=%d err=%v, want 2", len(recs), err)
	}
	if recs[0].Kind != "gesture" || recs[0].Gesture != "flick" || recs[1].Kind != "reset" || recs[1].Of != "flick" {
		t.Fatalf("records: %+v", recs)
	}
	if err := s.DeleteDetection(recs[0].ID); err != nil {
		t.Fatal(err)
	}
	recs, _ = s.Detections()
	if len(recs) != 1 || recs[0].Kind != "reset" {
		t.Fatalf("after delete: %+v", recs)
	}
	if err := s.ClearDetections(); err != nil {
		t.Fatal(err)
	}
	recs, _ = s.Detections()
	if len(recs) != 0 {
		t.Fatalf("after clear: %d records", len(recs))
	}
}

func TestGestureKindLifecycle(t *testing.T) {
	s := New(t.TempDir())
	g, err := s.CreateGesture("Pair Flick", store.KindActionReset, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.GestureKind(g.Slug); got != store.KindActionReset {
		t.Fatalf("kind = %q, want action-reset", got)
	}
	if err := s.SetGestureKind(g.Slug, "loop"); err != nil {
		t.Fatal(err)
	}
	if got := s.GestureKind(g.Slug); got != store.KindLoop {
		t.Fatalf("kind after toggle = %q, want loop", got)
	}
	if got := s.GestureKind("nope"); got != store.KindLoop {
		t.Fatalf("unknown slug kind = %q, want loop default", got)
	}
}
