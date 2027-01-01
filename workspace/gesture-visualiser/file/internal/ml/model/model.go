// Package model is a tiny pure-Go classifier tuned for this pipeline:
// standardize -> linear softmax regression (full-batch Adam, L2).
// Convex-ish, stable on spike-heavy IMU features, trains in well under a
// second for hundreds of windows and infers in microseconds.
package model

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	"gesture-visualiser/internal/ml/features"
)

// Classes are the gesture labels in stable index order.
type Classes []string

// Model holds weights plus normalization.
type Model struct {
	Input   int         `json:"inputDim"`
	W       [][]float32 `json:"w"` // [classes][input]
	B       []float32   `json:"b"` // [classes]
	Mean    []float32   `json:"mean"`
	Std     []float32   `json:"std"`
	Classes Classes     `json:"classes"`

	// Training-time quality snapshot (refreshed by the trainer).
	TrainLoss  float64   `json:"trainLoss"`
	AccTrain   float64   `json:"accTrain"`
	AccCV      float64   `json:"accCV"` // 5-fold hold-out
	Silhouette []float64 `json:"silhouette"`
}

// RepAnalysis exposes per-rep analysis results for the outlier UI.
type RepAnalysis struct {
	Index     int     `json:"index"`
	Outlier   float64 `json:"outlierScore"`
	PredClass string  `json:"predClass"`
	TrueClass string  `json:"trueClass"`
	Confused  string  `json:"confusedWith"`
	KNNRatio  float64 `json:"knnRatio"`
}

// New builds an untrained model for the given class list.
func New(classes Classes) *Model {
	m := &Model{
		Input:   features.Dim,
		W:       make([][]float32, len(classes)),
		B:       make([]float32, len(classes)),
		Mean:    make([]float32, features.Dim),
		Std:     make([]float32, features.Dim),
		Classes: classes,
	}
	rng := rand.New(rand.NewSource(77))
	for c := range m.W {
		m.W[c] = make([]float32, features.Dim)
		for i := range m.W[c] {
			m.W[c][i] = float32(rng.NormFloat64() * 0.01)
		}
	}
	for i := range m.Std {
		m.Std[i] = 1
	}
	return m
}

func standardize(x []float32, m *Model) []float32 {
	xs := make([]float32, len(x))
	for i := range x {
		v := (x[i] - m.Mean[i]) / m.Std[i]
		if v > 12 {
			v = 12
		} else if v < -12 {
			v = -12
		}
		xs[i] = v
	}
	return xs
}

// Predict returns softmax probabilities over Classes.
func (m *Model) Predict(x []float32) []float64 {
	if len(m.W) == 0 {
		return make([]float64, len(m.Classes))
	}
	xs := standardize(x, m)
	logits := make([]float64, len(m.Classes))
	for c := range logits {
		var s float64
		w := m.W[c]
		n := len(xs)
		if n > len(w) {
			n = len(w)
		}
		for i := 0; i < n; i++ {
			s += float64(xs[i] * w[i])
		}
		logits[c] = s + float64(m.B[c])
	}
	return softmax(logits)
}

// PredictTop returns class indices sorted by probability (descending).
func (m *Model) PredictTop(x []float32) (idx []int, probs []float64) {
	p := m.Predict(x)
	idx = make([]int, len(p))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return p[idx[a]] > p[idx[b]] })
	return idx, p
}

func softmax(z []float64) []float64 {
	mx := z[0]
	for _, v := range z {
		if v > mx {
			mx = v
		}
	}
	sum := 0.0
	out := make([]float64, len(z))
	for i, v := range z {
		e := math.Exp(v - mx)
		out[i] = e
		sum += e
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}

// ---- training ----

// Train fits the model with full-batch Adam + L2; caller first sets Mean/Std.
func (m *Model) Train(data [][]float32, labels []int, epochs int, lr float64) (loss, acc float64) {
	if len(data) == 0 {
		return 0, 0
	}
	nC := len(m.Classes)
	n := len(data)
	xs := make([][]float32, n)
	for i := range data {
		xs[i] = standardize(data[i], m)
	}

	// Adam state
	mw := make([][]float64, nC)
	vw := make([][]float64, nC)
	mb := make([]float64, nC)
	vb := make([]float64, nC)
	for c := range mw {
		mw[c] = make([]float64, m.Input)
		vw[c] = make([]float64, m.Input)
	}
	const beta1, beta2, eps = 0.9, 0.999, 1e-8
	l2 := 1e-4

	t := 0
	for e := 0; e < epochs; e++ {
		// gradients (dL/dW = E over samples of (p - y) x, plus L2)
		gw := make([][]float64, nC)
		gb := make([]float64, nC)
		for c := range gw {
			gw[c] = make([]float64, m.Input)
		}
		curLoss := 0.0
		curAcc := 0

		for i := 0; i < n; i++ {
			p := m.probsFrom(xs[i])
			y := labels[i]
			yhat := argmax(p)
			if yhat == y {
				curAcc++
			}
			curLoss += -math.Log(math.Max(p[y], 1e-9))
			for c := 0; c < nC; c++ {
				d := p[c]
				if c == y {
					d -= 1
				}
				gb[c] += d / float64(n)
				w := gw[c]
				x := xs[i]
				for j := 0; j < m.Input && j < len(x); j++ {
					w[j] += d * float64(x[j]) / float64(n)
				}
			}
		}
		curLoss /= float64(n)

		t++
		bc1 := 1 - math.Pow(beta1, float64(t))
		bc2 := 1 - math.Pow(beta2, float64(t))
		for c := 0; c < nC; c++ {
			for j := 0; j < m.Input && j < len(gw[c]); j++ {
				g := gw[c][j] + l2*float64(m.W[c][j])
				mw[c][j] = beta1*mw[c][j] + (1-beta1)*g
				vw[c][j] = beta2*vw[c][j] + (1-beta2)*g*g
				step := lr * (mw[c][j] / bc1) / (math.Sqrt(vw[c][j]/bc2) + eps)
				m.W[c][j] -= float32(step)
			}
			g := gb[c] + l2*float64(m.B[c])
			mb[c] = beta1*mb[c] + (1-beta1)*g
			vb[c] = beta2*vb[c] + (1-beta2)*g*g
			step := lr * (mb[c] / bc1) / (math.Sqrt(vb[c]/bc2) + eps)
			m.B[c] -= float32(step)
		}
	}

	loss, acc = 0, 0
	for i := 0; i < n; i++ {
		p := m.Predict(data[i])
		loss += -math.Log(math.Max(p[labels[i]], 1e-9))
		if argmax(p) == labels[i] {
			acc++
		}
	}
	loss /= float64(n)
	acc /= float64(n)
	m.TrainLoss = loss
	m.AccTrain = acc
	return loss, acc
}

func (m *Model) probsFrom(xs []float32) []float64 {
	logits := make([]float64, len(m.Classes))
	for c := range logits {
		var s float64
		w := m.W[c]
		for j := 0; j < m.Input && j < len(xs); j++ {
			s += float64(xs[j] * w[j])
		}
		logits[c] = s + float64(m.B[c])
	}
	return softmax(logits)
}

func argmax(p []float64) int {
	best := 0
	for i, v := range p {
		if v > p[best] {
			best = i
		}
	}
	return best
}

// FitNorm computes per-feature mean/std from the dataset.
func (m *Model) FitNorm(data [][]float32) {
	n := float64(len(data))
	sums := make([]float64, m.Input)
	sq := make([]float64, m.Input)
	for _, x := range data {
		for i := 0; i < m.Input && i < len(x); i++ {
			f := float64(x[i])
			sums[i] += f
			sq[i] += f * f
		}
	}
	for i := range m.Mean {
		mean := sums[i] / n
		variance := sq[i]/n - mean*mean
		if variance < 1e-12 {
			variance = 1e-12
		}
		m.Mean[i] = float32(mean)
		m.Std[i] = float32(math.Sqrt(variance))
	}
}

// ---- analysis metrics ----

func dist(a, b []float32) float64 {
	var s float64
	for i := range a {
		d := float64(a[i] - b[i])
		s += d * d
	}
	return math.Sqrt(s)
}

// Analyze computes per-rep outlier scores and per-class silhouette values.
func (m *Model) Analyze(data [][]float32, labels []int) ([]RepAnalysis, []float64) {
	n := len(data)
	aps := make([]RepAnalysis, n)

	for i := 0; i < n; i++ {
		d2 := make([]float64, 0, n)
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			d2 = append(d2, dist(data[i], data[j]))
		}
		sort.Float64s(d2)
		k := 5
		if len(d2) < k {
			k = len(d2)
		}
		if k == 0 {
			continue
		}
		knn := 0.0
		for x := 0; x < k; x++ {
			knn += d2[x]
		}
		knn /= float64(k)
		own := 0.0
		ownN := 0
		for j := 0; j < n; j++ {
			if j != i && labels[j] == labels[i] {
				own += dist(data[i], data[j])
				ownN++
			}
		}
		if ownN > 0 {
			own /= float64(ownN)
		}
		ratio := 0.0
		if own > 1e-9 {
			ratio = knn / own
		}
		idx, probs := m.PredictTop(data[i])
		pred := idx[0]
		confused := ""
		if pred != labels[i] {
			confused = m.Classes[pred]
		}
		score := clamp(ratio-1, 0, 1)*0.6 + (1-clamp(probs[pred], 0, 1))*0.4
		if pred == labels[i] {
			score = clamp(ratio-1, 0, 1) * 0.8
		}
		aps[i] = RepAnalysis{
			Index:     i,
			Outlier:   score,
			PredClass: m.Classes[pred],
			TrueClass: m.Classes[labels[i]],
			Confused:  confused,
			KNNRatio:  ratio,
		}
	}

	sils := make([]float64, len(m.Classes))
	for ci := range m.Classes {
		cnt := 0
		for i := 0; i < n; i++ {
			if labels[i] != ci {
				continue
			}
			own := 0.0
			ownN := 0
			for j := 0; j < n; j++ {
				if j != i && labels[j] == ci {
					own += dist(data[i], data[j])
					ownN++
				}
			}
			if ownN > 0 {
				own /= float64(ownN)
			}
			other := math.Inf(1)
			for cj := range m.Classes {
				if cj == ci {
					continue
				}
				od := 0.0
				on := 0
				for j := 0; j < n; j++ {
					if labels[j] == cj {
						od += dist(data[i], data[j])
						on++
					}
				}
				if on > 0 {
					od /= float64(on)
					if od < other {
						other = od
					}
				}
			}
			if math.IsInf(other, 1) {
				cnt++
				continue
			}
			s := (other - own) / math.Max(other, own)
			sils[ci] += clamp(s, -1, 1) // negative = class overlaps others more than itself
			cnt++
		}
		if cnt > 0 {
			sils[ci] /= float64(cnt)
		}
	}
	m.Silhouette = sils
	return aps, sils
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// CrossValidate scores honest held-out accuracy with 5 folds.
func (m *Model) CrossValidate(data [][]float32, labels []int) float64 {
	if len(data) < 8 {
		return 0
	}
	const folds = 5
	hits, total := 0, 0
	for f := 0; f < folds; f++ {
		tr := [][]float32{}
		trl := []int{}
		te := [][]float32{}
		tel := []int{}
		for i := range data {
			if i%folds == f {
				te = append(te, data[i])
				tel = append(tel, labels[i])
			} else {
				tr = append(tr, data[i])
				trl = append(trl, labels[i])
			}
		}
		if len(te) == 0 || len(tr) == 0 {
			continue
		}
		cm := New(m.Classes)
		cm.FitNorm(tr)
		cm.Train(tr, trl, 200, 0.05)
		for i := range te {
			if argmax(cm.Predict(te[i])) == tel[i] {
				hits++
			}
			total++
		}
	}
	if total == 0 {
		return 0
	}
	return float64(hits) / float64(total)
}

// Describe summarizes the model for the UI.
func (m *Model) Describe() string {
	return fmt.Sprintf("softmax %d->%d | loss %.4f | train %.1f%% | cv %.1f%%",
		m.Input, len(m.Classes), m.TrainLoss, m.AccTrain*100, m.AccCV*100)
}
