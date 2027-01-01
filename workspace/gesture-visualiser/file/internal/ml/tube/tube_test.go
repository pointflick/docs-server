package tube

import (
	"math"
	"testing"
)

// bumpWindow builds one window: ax/az/gy follow a sine bump scaled by s.
func bumpWindow(n int, s float64) [][]float32 {
	win := make([][]float32, n)
	for j := range win {
		t := float64(j) / float64(n-1)
		bump := math.Sin(math.Pi * t)
		win[j] = []float32{
			float32(s * bump), 0, float32(2.5 * bump),
			0, float32(120 * s * bump), 0,
			0, 0, 1,
			1, 0, 0, 0,
		}
	}
	return win
}

func TestFitScoreAndGate(t *testing.T) {
	bySlug := map[string][][][]float32{}
	for i := 0; i < 8; i++ {
		bySlug["g"] = append(bySlug["g"], bumpWindow(120, 1.0+0.03*float64(i)))
	}
	m := Fit(bySlug)
	gt := m.Gestures["g"]
	if gt == nil {
		t.Fatal("missing tube")
	}
	if gt.Reps != 8 {
		t.Fatalf("reps = %d, want 8", gt.Reps)
	}
	if _, ok := gt.Metrics["ax"]; !ok {
		t.Fatal("missing ax metric tube")
	}
	if _, ok := gt.Metrics["wx"]; !ok {
		t.Fatal("missing world wx metric tube")
	}
	foundTurn := false
	for _, mt := range gt.Metrics {
		if len(mt.Turns) > 0 {
			foundTurn = true
			break
		}
	}
	if !foundTurn {
		t.Fatal("expected at least one metric with turn points (sine bump gy)")
	}
	// A near-identical window (different length) must pass.
	sc := m.ScoreWindow("g", bumpWindow(90, 1.05))
	if !sc.HasTube {
		t.Fatal("HasTube false")
	}
	if !sc.Pass {
		t.Fatalf("near window rejected: score=%v thr=%v inside=%v", sc.Value, sc.Threshold, sc.InsideFrac)
	}
	// A wildly different window (constant huge values, no bump) must fail.
	far := make([][]float32, 100)
	for j := range far {
		far[j] = []float32{6, 5, -4, 400, 0, 300, 0, 0, 1, 1, 0, 0, 0}
	}
	sc2 := m.ScoreWindow("g", far)
	if sc2.Pass {
		t.Fatalf("far window passed: score=%v thr=%v inside=%v", sc2.Value, sc2.Threshold, sc2.InsideFrac)
	}
	if sc2.Value <= sc.Value {
		t.Fatalf("far score %v should exceed near %v", sc2.Value, sc.Value)
	}
	// Unknown slug: no tube, never veto.
	sc3 := m.ScoreWindow("nope", far)
	if sc3.HasTube || !sc3.Pass {
		t.Fatalf("unknown slug should pass without tube: %+v", sc3)
	}
}
