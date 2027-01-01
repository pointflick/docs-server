package mlsvc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"gesture-visualiser/internal/imu"
)

func TestEvalSessionRecordsRawAndTrials(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	defer s.Close()
	st, err := s.EvalStart()
	if err != nil {
		t.Fatal(err)
	}
	if st["active"] != true || st["id"] == "" {
		t.Fatalf("start status = %+v", st)
	}
	// While the score is still 0/0 nothing is recorded to disk: idle
	// lead-in and negative-only motion alike stay buffered/trimmed.
	// Capture arms only at the first correct gesture, flushing that
	// gesture's samples from its onset.
	idle := &imu.Vector3{X: 10}
	motion := &imu.Vector3{X: 400}
	feed := func(from, n int, g *imu.Vector3) {
		for i := from; i < from+n; i++ {
			s.OnSample(imu.Sample{
				Seq:         uint32(i),
				TimestampMs: int64(i * 20),
				AccelG:      imu.Vector3{Z: 1},
				GyroDps:     g,
			})
		}
	}
	feed(0, 5, idle)   // idle lead-in
	feed(5, 5, motion) // negative-only motion before any correct gesture
	feed(10, 11, idle) // >=200ms still gap before the real gesture
	feed(21, 5, motion)
	if _, err := s.EvalTrial(map[string]any{"expected": "right", "score": 0.8, "correct": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EvalTrial(map[string]any{"expected": "up", "score": 0.3, "correct": false}); err != nil {
		t.Fatal(err)
	}
	stop, err := s.EvalStop()
	if err != nil {
		t.Fatal(err)
	}
	if stop["trialCount"] != 2 || stop["sampleCount"] != uint64(5) || stop["trimmedSamples"] != uint64(21) {
		t.Fatalf("stop = %+v, want 2 trials / 5 samples (correct gesture only) / 21 trimmed pre-correct", stop)
	}
	rawPath := filepath.Join(root, "eval", "session-"+stop["id"].(string)+".raw")
	b, err := os.ReadFile(rawPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 5*68 {
		t.Fatalf("raw bytes = %d, want %d", len(b), 5*68)
	}
	jsonPath := filepath.Join(root, "eval", "session-"+stop["id"].(string)+".json")
	jb, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(jb, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["preIdleSamplesTrimmed"] != float64(21) {
		t.Fatalf("preIdleSamplesTrimmed = %v, want 21", doc["preIdleSamplesTrimmed"])
	}
	trials, _ := doc["trials"].([]any)
	if len(trials) != 2 {
		t.Fatalf("saved trials = %d, want 2", len(trials))
	}
	first, _ := trials[0].(map[string]any)
	if first["expected"] != "right" {
		t.Fatalf("trial[0] = %+v", first)
	}
	if st := s.EvalStatus(); st["active"] != false {
		t.Fatalf("status after stop = %+v", st)
	}
}
