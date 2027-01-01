package model

import (
	"math"
	"math/rand"
	"testing"

	"gesture-visualiser/internal/ml/features"
	"gesture-visualiser/internal/ml/pipeline"
)

// synthWindow builds a fake gesture window with a distinctive signature.
func synthWindow(kind int, seed int64) [][]float32 {
	rng := rand.New(rand.NewSource(seed))
	n := pipeline.WindowLen
	w := make([][]float32, n)
	for i := 0; i < n; i++ {
		row := make([]float32, 6)
		t := float64(i) / float64(n)
		switch kind % 4 {
		case 0: // flick: sharp accel spike + gyro pulse at ~40 %
			if t > 0.3 && t < 0.45 {
				row[2] = float32(1.2 + 0.02*rng.NormFloat64())
				row[5] = float32(260 + 5*rng.NormFloat64())
			}
			noise(row, rng)
		case 1: // wave: sinusoidal lateral
			row[0] = float32(0.8*math.Sin(2*math.Pi*3*t) + 0.02*rng.NormFloat64())
			row[4] = float32(120*math.Sin(2*math.Pi*1.5*t) + 2*rng.NormFloat64())
			noise(row, rng)
		case 2: // dial CW: sustained negative gz ramp
			row[5] = float32(-200*t + 3*rng.NormFloat64())
			row[2] = float32(0.5 + 0.02*rng.NormFloat64())
			noise(row, rng)
		case 3: // fist: slow gravity change
			row[2] = float32(0.9 - 0.5*t + 0.02*rng.NormFloat64())
			row[0] = float32(0.3*math.Cos(t*2) + 0.02*rng.NormFloat64())
			noise(row, rng)
		}
		w[i] = row
	}
	return w
}

func noise(row []float32, rng *rand.Rand) {
	for i := range row {
		if row[i] == 0 {
			row[i] = float32(rng.NormFloat64() * 0.01)
		}
	}
}

func feat(w [][]float32) []float32 {
	return features.Build(pipeline.Window{Data: w})
}

func TestTrainAndSeparate(t *testing.T) {
	classes := Classes{"flick", "wave", "dial", "fist"}
	m := New(classes)

	var data [][]float32
	var labels []int
	for rep := 0; rep < 8; rep++ {
		for k := 0; k < 4; k++ {
			data = append(data, feat(synthWindow(k, int64(rep*7+50))))
			labels = append(labels, k)
		}
	}

	m.FitNorm(data)
	loss, acc := m.Train(data, labels, 250, 0.05)
	if acc < 0.97 {
		t.Errorf("expected near-perfect train acc, got %.2f (loss %.3f)", acc, loss)
	}

	w := synthWindow(2, 999) // unseen seed
	idx, probs := m.PredictTop(feat(w))
	if idx[0] != 2 || probs[2] < 0.9 {
		t.Errorf("dial misclassified: top=%d p=%.3f", idx[0], probs[2])
	}
}

func TestSilhouetteSane(t *testing.T) {
	classes := Classes{"a", "b"}
	m := New(classes)
	var data [][]float32
	var labels []int
	for rep := 0; rep < 6; rep++ {
		data = append(data, feat(synthWindow(0, int64(rep))))
		labels = append(labels, 0)
		data = append(data, feat(synthWindow(1, int64(rep))))
		labels = append(labels, 1)
	}
	m.FitNorm(data)
	m.Train(data, labels, 60, 0.05)
	_, sils := m.Analyze(data, labels)
	if sils[0] < 0.2 || sils[1] < 0.2 {
		t.Errorf("expected clearly separated classes, silhouette=%v", sils)
	}
}

func BenchmarkPredict(b *testing.B) {
	classes := Classes{"a", "b"}
	m := New(classes)
	x := feat(synthWindow(0, 1))
	m.FitNorm([][]float32{x})
	for i := 0; i < b.N; i++ {
		m.Predict(x)
	}
}
