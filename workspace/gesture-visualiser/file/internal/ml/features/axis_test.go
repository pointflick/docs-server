package features

import (
	"math"
	"testing"

	"gesture-visualiser/internal/ml/pipeline"
)

func TestAxisFeaturesFlipInvariant(t *testing.T) {
	// Motion after a still preroll, with a constant accel offset (simulating
	// a session baseline): body +x motion under yaw+90 vs flipped body -x
	// under yaw270 must give identical world features.
	mk := func(sign, yawDeg, off float64) [][]float32 {
		data := make([][]float32, 60)
		th := yawDeg * math.Pi / 180
		for i := range data {
			row := make([]float32, pipeline.WindowChannels)
			row[0] = float32(off)
			if i >= 5 {
				row[0] = float32(off + sign)
			}
			row[pipeline.ChQuat] = float32(math.Cos(th / 2))
			row[pipeline.ChQuat+3] = float32(math.Sin(th / 2))
			data[i] = row
		}
		return data
	}
	a := AxisFeatures(mk(1, 90, 0.3))   // +x motion, yaw+90, offset 0.3
	b := AxisFeatures(mk(-1, 270, 0.3)) // flipped: -x motion, yaw270, same offset
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-4 {
			t.Errorf("flip invariance broken at feat %d: %v vs %v", i, a[i], b[i])
		}
	}
	// Offset invariance: same motion, different session offset -> same feats.
	c := AxisFeatures(mk(1, 90, -0.7))
	for i := range a {
		if math.Abs(a[i]-c[i]) > 1e-4 {
			t.Errorf("baseline-offset invariance broken at feat %d: %v vs %v", i, a[i], c[i])
		}
	}
	if math.Abs(a[1]) < 0.3 {
		t.Errorf("dvY = %v, want substantial after baseline correction", a[1])
	}
}

// Twist normalisation: the same body motion under different headings
// (yaw about gravity) must give identical features once each window is
// corrected by its own heading delta.
func TestAxisFeaturesTwistYawInvariant(t *testing.T) {
	mk := func(yawDeg float64) [][]float32 {
		data := make([][]float32, 60)
		th := yawDeg * math.Pi / 180
		for i := range data {
			row := make([]float32, pipeline.WindowChannels)
			row[8] = 1 // gravity body +Z (world gravity stays +Z under yaw)
			if i >= 20 {
				row[0] = 1 // body +x accel burst after still preroll
			}
			row[pipeline.ChQuat] = float32(math.Cos(th / 2))
			row[pipeline.ChQuat+3] = float32(math.Sin(th / 2))
			data[i] = row
		}
		return data
	}
	base := mk(0)
	basePhi, ok := WindowHeading(base)
	if !ok {
		t.Fatal("WindowHeading failed on yaw0 window")
	}
	baseFeat := AxisFeaturesTwist(base, basePhi)
	for _, yaw := range []float64{90, 200, -140} {
		d := mk(yaw)
		phi, ok := WindowHeading(d)
		if !ok {
			t.Fatalf("WindowHeading failed for yaw %v", yaw)
		}
		f := AxisFeaturesTwist(d, phi)
		for i := range f {
			if math.Abs(f[i]-baseFeat[i]) > 1e-3 {
				t.Errorf("yaw %v feat %d: %v vs yaw0 %v (twist invariance broken)", yaw, i, f[i], baseFeat[i])
			}
		}
	}
}

func TestAxisModelFitPredict(t *testing.T) {
	feats := [][]float64{{1, 0, 0, 1, 0, 0, 0, 0, 0, 5, 100}, {-1, 0, 0, 1, 0, 0, 0, 0, 0, 5, 100}, {0, 1, 0, 0, 1, 0, 0, 0, 0, 5, 100}, {0, -1, 0, 0, 1, 0, 0, 0, 0, 5, 100}}
	m := FitAxisLDA(feats, []int{0, 1, 2, 2}, []string{"px", "nx", "y"})
	if p := m.PredictProbs(feats[0]); p == nil || p[0] < 0.5 {
		t.Errorf("px probs = %v, want class0 dominant", p)
	}
	if p := m.PredictProbs(feats[1]); p == nil || p[1] < 0.5 {
		t.Errorf("nx probs = %v, want class1 dominant", p)
	}
	// Distance calibration: every class gets a positive threshold, and a
	// training member sits within its own class threshold.
	if len(m.DistThr) != 3 {
		t.Fatalf("DistThr = %v, want 3 entries", m.DistThr)
	}
	for c, thr := range m.DistThr {
		if thr <= 0 {
			t.Errorf("DistThr[%d] = %v, want > 0", c, thr)
		}
	}
	if d := m.Distances(feats[0]); d == nil || d[0] > m.DistThr[0] {
		t.Errorf("train member distance %v vs thr %v", d, m.DistThr)
	}
}
