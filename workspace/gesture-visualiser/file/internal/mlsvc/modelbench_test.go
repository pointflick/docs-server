package mlsvc

import (
	"math"
	"sort"
	"testing"

	"gesture-visualiser/internal/ml/features"
	"gesture-visualiser/internal/ml/model"
	"gesture-visualiser/internal/ml/pipeline"
	"gesture-visualiser/internal/ml/tube"
)

// Cross-validated comparison of candidate classifiers on the real dataset.
// Skipped when no dataset is present (CI without data/). This is a rolling
// diagnostic: run with -v to see accuracies per model.
func TestModelComparison(t *testing.T) {
	root := "../../data"
	s := New(root)
	slugs := s.slugList()
	if len(slugs) < 2 {
		t.Skip("need >=2 gestures with reps")
	}
	windows, labels, err := s.St.LoadDataset(slugs)
	if err != nil || len(windows) == 0 {
		t.Skip("no dataset rows")
	}
	feats := make([][]float32, len(windows))
	labelIdx := make([]int, len(labels))
	for i := range windows {
		feats[i] = features.Build(pipeline.Window{Data: windows[i]})
		for j, slug := range slugs {
			if labels[i] == slug {
				labelIdx[i] = j
			}
		}
	}
	nc := len(slugs)
	const folds = 5
	// Deterministic stratified folds: rep index within class mod folds.
	foldOf := make([]int, len(feats))
	seen := map[int]int{}
	for i, li := range labelIdx {
		foldOf[i] = seen[li] % folds
		seen[li]++
	}
	standardize := func(trainIdx []int) (mean, std []float32) {
		d := len(feats[0])
		mean = make([]float32, d)
		for _, i := range trainIdx {
			for j := range mean {
				mean[j] += feats[i][j]
			}
		}
		for j := range mean {
			mean[j] /= float32(len(trainIdx))
		}
		variance := make([]float32, d)
		for _, i := range trainIdx {
			for j := range variance {
				diff := feats[i][j] - mean[j]
				variance[j] += diff * diff
			}
		}
		std = make([]float32, d)
		for j := range std {
			v := variance[j] / float32(len(trainIdx))
			if v < 1e-12 {
				v = 1
			}
			std[j] = float32(math.Sqrt(float64(v)))
		}
		return mean, std
	}
	z := func(x []float32, mean, std []float32) []float32 {
		out := make([]float32, len(x))
		for j := range x {
			out[j] = (x[j] - mean[j]) / std[j]
		}
		return out
	}

	accOf := func(name string, predict func(train []int, test int, mean, std []float32) int) float64 {
		correct, total := 0, 0
		for f := 0; f < folds; f++ {
			var trainIdx []int
			mean, std := []float32(nil), []float32(nil)
			for i := range feats {
				if foldOf[i] != f {
					trainIdx = append(trainIdx, i)
				}
			}
			mean, std = standardize(trainIdx)
			for i := range feats {
				if foldOf[i] == f {
					if predict(trainIdx, i, mean, std) == labelIdx[i] {
						correct++
					}
					total++
				}
			}
		}
		acc := float64(correct) / float64(total)
		t.Logf("%-28s CV accuracy %.3f (%d/%d)", name, acc, correct, total)
		return acc
	}

	// 1) Current production model: linear softmax (standardized internally).
	accOf("softmax (current)", func(train []int, test int, mean, std []float32) int {
		tr := make([][]float32, len(train))
		lab := make([]int, len(train))
		for k, i := range train {
			tr[k], lab[k] = feats[i], labelIdx[i]
		}
		m := model.New(model.Classes(slugs))
		m.FitNorm(tr)
		m.Train(tr, lab, 200, 0.02)
		idx, _ := m.PredictTop(feats[test])
		return idx[0]
	})
	// 2) Diagonal LDA (shared pooled variance, shrinkage 0.1).
	accOf("diag-LDA shrinkage.1", func(train []int, test int, mean, std []float32) int {
		d := len(mean)
		means := make([][]float64, nc)
		vars := make([]float64, d)
		counts := make([]int, nc)
		for c := range means {
			means[c] = make([]float64, d)
		}
		for _, i := range train {
			zi := z(feats[i], mean, std)
			c := labelIdx[i]
			counts[c]++
			for j := range zi {
				means[c][j] += float64(zi[j])
			}
		}
		for c := range means {
			for j := range means[c] {
				if counts[c] > 0 {
					means[c][j] /= float64(counts[c])
				}
			}
		}
		for _, i := range train {
			zi := z(feats[i], mean, std)
			c := labelIdx[i]
			for j := range zi {
				diff := float64(zi[j]) - means[c][j]
				vars[j] += diff * diff
			}
		}
		meanVar := 0.0
		for j := range vars {
			vars[j] /= float64(len(train))
			meanVar += vars[j]
		}
		meanVar /= float64(d)
		for j := range vars {
			vars[j] = 0.9*vars[j] + 0.1*meanVar + 1e-9
		}
		zt := z(feats[test], mean, std)
		best, bestScore := -1, math.Inf(-1)
		for c := 0; c < nc; c++ {
			score := 0.0
			for j := 0; j < d; j++ {
				diff := float64(zt[j]) - means[c][j]
				score -= diff * diff / vars[j]
			}
			if score > bestScore {
				best, bestScore = c, score
			}
		}
		return best
	})
	// 3) Nearest centroid (standardized Euclidean).
	accOf("nearest-centroid", func(train []int, test int, mean, std []float32) int {
		type cent struct {
			sum []float64
			n   int
		}
		cents := make([]cent, nc)
		for c := range cents {
			cents[c].sum = make([]float64, len(mean))
		}
		for _, i := range train {
			zi := z(feats[i], mean, std)
			c := labelIdx[i]
			cents[c].n++
			for j := range zi {
				cents[c].sum[j] += float64(zi[j])
			}
		}
		zt := z(feats[test], mean, std)
		best, bestDist := -1, math.Inf(1)
		for c := 0; c < nc; c++ {
			if cents[c].n == 0 {
				continue
			}
			dist := 0.0
			for j := range zt {
				diff := float64(zt[j]) - cents[c].sum[j]/float64(cents[c].n)
				dist += diff * diff
			}
			if dist < bestDist {
				best, bestDist = c, dist
			}
		}
		return best
	})
	// 4) kNN k=3 (standardized).
	accOf("knn3", func(train []int, test int, mean, std []float32) int {
		type nb struct {
			d float64
			c int
		}
		zt := z(feats[test], mean, std)
		var nbs []nb
		for _, i := range train {
			zi := z(feats[i], mean, std)
			dist := 0.0
			for j := range zt {
				diff := float64(zt[j]) - float64(zi[j])
				dist += diff * diff
			}
			nbs = append(nbs, nb{dist, labelIdx[i]})
		}
		sort.Slice(nbs, func(a, b int) bool { return nbs[a].d < nbs[b].d })
		votes := make([]int, nc)
		for k := 0; k < 3 && k < len(nbs); k++ {
			votes[nbs[k].c]++
		}
		best, bestVotes := -1, -1
		for c, v := range votes {
			if v > bestVotes {
				best, bestVotes = c, v
			}
		}
		return best
	})
	// 5) Tube-only (prototype): nearest envelope by mean violation score.
	// Production uses the tube as a reject gate on the softmax winner, not
	// as a recognizer — this line just benchmarks that alternative.
	accOf("tube-only (prototype)", func(train []int, test int, mean, std []float32) int {
		bySlug := map[string][][][]float32{}
		for _, i := range train {
			bySlug[slugs[labelIdx[i]]] = append(bySlug[slugs[labelIdx[i]]], windows[i])
		}
		tm := tube.Fit(bySlug)
		best, bestScore := -1, math.Inf(1)
		for c, slug := range slugs {
			sc := tm.ScoreWindow(slug, windows[test])
			if sc.Value < bestScore {
				best, bestScore = c, sc.Value
			}
		}
		return best
	})

	// 6) Start-frame axis classifier: low-dim features from accel expressed
	// in the segment-start frame (gravity-aligned, heading from q0), diag-LDA.
	// Directional gestures should be flip-invariant in this frame.
	sfFeats := make([][]float64, len(windows))
	for i := range windows {
		sfFeats[i] = startFrameFeats(windows[i])
	}
	trainAxisLDA := func(trainIdx []int) (means [][]float64, vars []float64, mean, std []float64) {
		d := len(sfFeats[0])
		mean = make([]float64, d)
		for _, i := range trainIdx {
			for j := range mean {
				mean[j] += sfFeats[i][j]
			}
		}
		for j := range mean {
			mean[j] /= float64(len(trainIdx))
		}
		std = make([]float64, d)
		for _, i := range trainIdx {
			for j := range std {
				diff := sfFeats[i][j] - mean[j]
				std[j] += diff * diff
			}
		}
		for j := range std {
			std[j] = math.Sqrt(std[j]/float64(len(trainIdx)))
			if std[j] < 1e-9 {
				std[j] = 1
			}
		}
		means = make([][]float64, nc)
		counts := make([]int, nc)
		vars = make([]float64, d)
		for c := range means {
			means[c] = make([]float64, d)
		}
		z := func(x []float64) []float64 {
			out := make([]float64, d)
			for j := range out {
				out[j] = (x[j] - mean[j]) / std[j]
			}
			return out
		}
		for _, i := range trainIdx {
			c := labelIdx[i]
			counts[c]++
			zi := z(sfFeats[i])
			for j := range zi {
				means[c][j] += zi[j]
			}
		}
		for c := range means {
			if counts[c] > 0 {
				for j := range means[c] {
					means[c][j] /= float64(counts[c])
				}
			}
		}
		for _, i := range trainIdx {
			zi := z(sfFeats[i])
			c := labelIdx[i]
			for j := range zi {
				diff := zi[j] - means[c][j]
				vars[j] += diff * diff
			}
		}
		mv := 0.0
		for j := range vars {
			vars[j] /= float64(len(trainIdx))
			mv += vars[j]
		}
		mv /= float64(d)
		for j := range vars {
			vars[j] = 0.9*vars[j] + 0.1*mv + 1e-9
		}
		return means, vars, mean, std
	}
	predictAxisLDA := func(means [][]float64, vars, mean, std, x []float64) int {
		best, bestScore := -1, math.Inf(-1)
		for c := range means {
			score := 0.0
			for j := range vars {
				diff := (x[j]-mean[j])/std[j] - means[c][j]
				score -= diff * diff / vars[j]
			}
			if score > bestScore {
				best, bestScore = c, score
			}
		}
		return best
	}
	{
		correct, total := 0, 0
		for f := 0; f < folds; f++ {
			var trainIdx []int
			for i := range sfFeats {
				if foldOf[i] != f {
					trainIdx = append(trainIdx, i)
				}
			}
			means, vars, mean, std := trainAxisLDA(trainIdx)
			for i := range sfFeats {
				if foldOf[i] == f {
					if predictAxisLDA(means, vars, mean, std, sfFeats[i]) == labelIdx[i] {
						correct++
					}
					total++
				}
			}
		}
		t.Logf("%-28s CV accuracy %.3f (%d/%d)", "world axis LDA", float64(correct)/float64(total), correct, total)
	}

	// Flipped-ring holdout: train on all original data, test on synthetically
	// rotated copies (v' = R·v for accel/gyro/gravity; q' = q⊗qf⁻¹ so world
	// vectors are unchanged). Body-frame features rotate; start-frame and
	// world features should be invariant by construction.
	{
		allIdx := make([]int, len(windows))
		for i := range allIdx {
			allIdx[i] = i
		}
		// softmax trained on all
		mAll := model.New(model.Classes(slugs))
		mAll.FitNorm(feats)
		mAll.Train(feats, labelIdx, 200, 0.02)
		// axis LDA trained on all
		means, vars, mean, std := trainAxisLDA(allIdx)
		// tube fitted on all
		bySlugAll := map[string][][][]float32{}
		for i, w := range windows {
			bySlugAll[labels[i]] = append(bySlugAll[labels[i]], w)
		}
		tmAll := tube.Fit(bySlugAll)

		flips := []struct {
			name string
			axis [3]float64
			deg  float64
		}{
			{"flip180x", [3]float64{1, 0, 0}, 180},
			{"flip180y", [3]float64{0, 1, 0}, 180},
			{"flip180z", [3]float64{0, 0, 1}, 180},
			{"rot90z", [3]float64{0, 0, 1}, 90},
		}
		for _, fl := range flips {
			var okS, okA, okT, tot int
			for i, w := range windows {
				fw := rotateWindow(w, fl.axis, fl.deg*math.Pi/180)
				// softmax
				idxS, _ := mAll.PredictTop(features.Build(pipeline.Window{Data: fw}))
				if len(idxS) > 0 && idxS[0] == labelIdx[i] {
					okS++
				}
				// axis LDA
				if predictAxisLDA(means, vars, mean, std, startFrameFeats(fw)) == labelIdx[i] {
					okA++
				}
				// tunnel nearest
				best, bestScore := -1, math.Inf(1)
				for c, slug := range slugs {
					if sc := tmAll.ScoreWindow(slug, fw); sc.Value < bestScore {
						best, bestScore = c, sc.Value
					}
				}
				if best == labelIdx[i] {
					okT++
				}
				tot++
			}
			t.Logf("FLIPPED %-10s softmax=%.3f axisLDA=%.3f tunnel=%.3f (n=%d)", fl.name, float64(okS)/float64(tot), float64(okA)/float64(tot), float64(okT)/float64(tot), tot)
		}
	}
}

// startFrameFeats extracts low-dim directional features in the ABSOLUTE
// world frame: Δv (integrated world linear accel), peak |world accel| per
// axis, net WORLD gyro integral (gyro rotated by q each sample), peak gyro
// magnitude, duration. World quantities are invariant under a rigid
// reorientation of the sensor frame (ring flip), unlike body/start-frame
// quantities which merely covary. (An earlier version rotated by
// R(q0)⁻¹ — sensor-attached start frame — and collapsed under flips.)
// startFrameFeats delegates to the production world-frame axis features.
func startFrameFeats(data [][]float32) []float64 {
	return features.AxisFeatures(data)
}

// rotateWindow applies a rigid rotation R (axis-angle) to every 3-vector
// channel (accel/gyro/gravity) and counter-rotates quaternions
// (q' = q ⊗ qf⁻¹) so world-frame quantities are unchanged — a synthetic
// reorientation of the device on the hand.
func rotateWindow(w [][]float32, axis [3]float64, ang float64) [][]float32 {
	half := ang / 2
	s := math.Sin(half)
	qf := [4]float64{math.Cos(half), axis[0] * s, axis[1] * s, axis[2] * s}
	qfInv := [4]float64{qf[0], -qf[1], -qf[2], -qf[3]}
	rot := func(v [3]float64) [3]float64 {
		// Rodrigues rotation by qf: v' = v + 2*qv×(qv×v + w*v)... use quat form
		q := qf
		tx := 2 * (q[2]*v[2] - q[3]*v[1])
		ty := 2 * (q[3]*v[0] - q[1]*v[2])
		tz := 2 * (q[1]*v[1] - q[2]*v[0])
		return [3]float64{v[0] + q[0]*tx + (q[2]*tz - q[3]*ty), v[1] + q[0]*ty + (q[3]*tx - q[1]*tz), v[2] + q[0]*tz + (q[1]*ty - q[2]*tx)}
	}
	mul := func(a, b [4]float64) [4]float64 {
		return [4]float64{
			a[0]*b[0] - a[1]*b[1] - a[2]*b[2] - a[3]*b[3],
			a[0]*b[1] + a[1]*b[0] + a[2]*b[3] - a[3]*b[2],
			a[0]*b[2] - a[1]*b[3] + a[2]*b[0] + a[3]*b[1],
			a[0]*b[3] + a[1]*b[2] - a[2]*b[1] + a[3]*b[0],
		}
	}
	out := make([][]float32, len(w))
	for i, row := range w {
		nr := make([]float32, len(row))
		copy(nr, row)
		rot3 := func(dst int, src [3]float64) {
			r := rot(src)
			nr[dst], nr[dst+1], nr[dst+2] = float32(r[0]), float32(r[1]), float32(r[2])
		}
		if len(row) >= 3 {
			rot3(0, [3]float64{float64(row[0]), float64(row[1]), float64(row[2])})
		}
		if len(row) >= 6 {
			rot3(3, [3]float64{float64(row[3]), float64(row[4]), float64(row[5])})
		}
		if len(row) >= 9 {
			rot3(6, [3]float64{float64(row[6]), float64(row[7]), float64(row[8])})
		}
		if len(row) >= 13 {
			q := [4]float64{float64(row[9]), float64(row[10]), float64(row[11]), float64(row[12])}
			if n := q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]; n > 0.25 {
				sn := 1 / math.Sqrt(n)
				q = [4]float64{q[0] * sn, q[1] * sn, q[2] * sn, q[3] * sn}
				nq := mul(q, qfInv)
				nr[9], nr[10], nr[11], nr[12] = float32(nq[0]), float32(nq[1]), float32(nq[2]), float32(nq[3])
			}
		}
		out[i] = nr
	}
	return out
}
