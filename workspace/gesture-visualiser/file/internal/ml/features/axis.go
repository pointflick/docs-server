package features

import (
	"math"
	"sort"
)

// AxisTwistVersion marks axis models fitted on twist-normalised features
// (see AxisFeaturesTwist). Fitted models with any other version are stale
// and must be refit. v3: heading from the FIXED body-Y axis (v2 used the
// per-quat most-horizontal body axis; its argmax switching flipped the
// heading ~180° for flipped rest postures, systematically rotating down
// reps into the up cluster — training CV down 79/125 v2 vs 116/125 v3,
// world 114/125).
const AxisTwistVersion = 3

// AxisFeatures extracts low-dim directional features in the ABSOLUTE world
// frame: Δv (integrated world linear accel), peak |world accel| per axis,
// net WORLD gyro integral, peak gyro magnitude, duration. World quantities
// are invariant under a rigid reorientation of the sensor frame (ring
// flip: v' = R·v with q' = q⊗qf⁻¹ leaves R(q)·v unchanged), unlike
// body-frame or sensor-attached start-frame quantities which merely covary.
func AxisFeatures(data [][]float32) []float64 { return axisFeatures(data, 0) }

// AxisFeaturesTwist is AxisFeatures with world vectors first rotated by
// -phi about the window's gravity axis (heading/twist normalisation):
// phi is the heading delta to undo (per-rep heading at fit time, current
// boot heading delta at predict time — see WindowHeading/HeadingOfQuat).
// This makes features independent of the firmware frame's arbitrary yaw
// anchor (boot heading), which otherwise rotates horizontal-plane
// signatures (vertical flicks) by an arbitrary per-boot angle.
func AxisFeaturesTwist(data [][]float32, phi float64) []float64 { return axisFeatures(data, phi) }

func axisFeatures(data [][]float32, phi float64) []float64 {
	rotate := func(q [4]float64, v [3]float64) [3]float64 {
		n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
		if n < 1e-9 {
			return v
		}
		w, x, y, z := q[0]/n, q[1]/n, q[2]/n, q[3]/n
		tx := 2 * (y*v[2] - z*v[1])
		ty := 2 * (z*v[0] - x*v[2])
		tz := 2 * (x*v[1] - y*v[0])
		return [3]float64{v[0] + w*tx + (y*tz - z*ty), v[1] + w*ty + (z*tx - x*tz), v[2] + w*tz + (x*ty - y*tx)}
	}
	// Twist setup: gravity axis (mean unit world gravity over the window)
	// for the heading rotation applied below.
	var gAxis [3]float64
	gOK := false
	if phi != 0 {
		if g, ok := GravityAxisOf(data); ok {
			gAxis, gOK = g, true
		}
	}
	// Baseline self-correction: ingest windows have a per-session
	// baseline subtracted from accel/gyro (but not gravity), learned from
	// whatever pose the hand was in at connect. That constant body-frame
	// offset would otherwise dominate Δv (training dvz ≈ −1.1 vs live
	// ≈ 0 across sessions). Windows start with ~200 ms of still preroll
	// where true linear accel/gyro ≈ 0, so the first-5-frames mean of
	// (acc−grav) / gyro estimates the offset; subtract it per window
	// (quietest early run — see below).
	var linBase, gyroBase [3]float64
	{
		// Use the quietest 5 consecutive frames within the first 40: for
		// stillness-anchored windows that is the preroll (unchanged), but
		// flowing-sequence windows that start mid-motion (reversal split
		// with no still preroll) would otherwise take their baseline from
		// full-speed motion frames and poison every integrated feature.
		get := func(row []float32, c int) float64 {
			if c < len(row) {
				return float64(row[c])
			}
			return 0
		}
		gyroMag := func(row []float32) float64 {
			s := 0.0
			for a := 0; a < 3; a++ {
				g := get(row, 3+a)
				s += g * g
			}
			return math.Sqrt(s)
		}
		scan := len(data)
		if scan > 40 {
			scan = 40
		}
		bestStart, bestScore := 0, math.Inf(1)
		for i := 0; i+5 <= scan; i++ {
			score := 0.0
			for k := i; k < i+5; k++ {
				score += gyroMag(data[k])
			}
			if score < bestScore {
				bestScore, bestStart = score, i
			}
		}
		n := 0
		for k := bestStart; k < bestStart+5 && k < len(data); k++ {
			row := data[k]
			for a := 0; a < 3; a++ {
				linBase[a] += get(row, a) - get(row, 6+a)
				gyroBase[a] += get(row, 3+a)
			}
			n++
		}
		if n > 0 {
			for a := 0; a < 3; a++ {
				linBase[a] /= float64(n)
				gyroBase[a] /= float64(n)
			}
		}
	}
	dv := [3]float64{}
	peak := [3]float64{}
	netG := [3]float64{}
	peakG := 0.0
	for _, row := range data {
		get := func(c int) float64 {
			if c < len(row) {
				return float64(row[c])
			}
			return 0
		}
		lin := [3]float64{get(0) - get(6) - linBase[0], get(1) - get(7) - linBase[1], get(2) - get(8) - linBase[2]}
		gyro := [3]float64{get(3) - gyroBase[0], get(4) - gyroBase[1], get(5) - gyroBase[2]}
		aw, gw := lin, gyro
		if len(row) > 12 {
			q := [4]float64{get(9), get(10), get(11), get(12)}
			aw = rotate(q, lin)
			gw = rotate(q, gyro)
		}
		if gOK {
			aw = rotAxisVec(aw, gAxis, -phi)
			gw = rotAxisVec(gw, gAxis, -phi)
		}
		for a := 0; a < 3; a++ {
			dv[a] += aw[a] * 0.01
			peak[a] = math.Max(peak[a], math.Abs(aw[a]))
			netG[a] += gw[a] * 0.01
		}
		peakG = math.Max(peakG, math.Sqrt(get(3)*get(3)+get(4)*get(4)+get(5)*get(5)))
	}
	// Duration is capped: merged multi-attempt segments (no stillness
	// break) run 300-700 frames vs ~115 trained; an uncapped duration
	// feature alone explodes Mahalanobis distance and gates everything.
	dur := float64(len(data))
	if dur > 180 {
		dur = 180
	}
	return []float64{dv[0], dv[1], dv[2], peak[0], peak[1], peak[2], netG[0], netG[1], netG[2], peakG, dur}
}

// QuatRotateVec rotates v by quaternion q (sensor->world convention).
func QuatRotateVec(q [4]float64, v [3]float64) [3]float64 { return quatRotateVec(quat(q), v) }

// rotAxisVec rotates v about unit axis by ang (Rodrigues).
func rotAxisVec(v, axis [3]float64, ang float64) [3]float64 {
	c := math.Cos(ang)
	s := math.Sin(ang)
	cx := axis[1]*v[2] - axis[2]*v[1]
	cy := axis[2]*v[0] - axis[0]*v[2]
	cz := axis[0]*v[1] - axis[1]*v[0]
	d := axis[0]*v[0] + axis[1]*v[1] + axis[2]*v[2]
	return [3]float64{
		v[0]*c + cx*s + axis[0]*d*(1-c),
		v[1]*c + cy*s + axis[1]*d*(1-c),
		v[2]*c + cz*s + axis[2]*d*(1-c),
	}
}

func norm3(v [3]float64) ([3]float64, bool) {
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-9 {
		return v, false
	}
	return [3]float64{v[0] / n, v[1] / n, v[2] / n}, true
}

// GravityAxisOf estimates the gravity direction in the firmware world
// frame from a window: mean unit vector of rotate(q, bodyGravity).
// Constant within a boot (the firmware frame is gravity-aligned with an
// arbitrary yaw), so per-window estimates from ~100+ rows are accurate.
func GravityAxisOf(data [][]float32) ([3]float64, bool) {
	var acc [3]float64
	cnt := 0
	for _, row := range data {
		if len(row) <= 12 {
			continue
		}
		gw := quatRotateVec([4]float64{float64(row[9]), float64(row[10]), float64(row[11]), float64(row[12])},
			[3]float64{float64(row[6]), float64(row[7]), float64(row[8])})
		if u, ok := norm3(gw); ok {
			if mag := math.Sqrt(gw[0]*gw[0] + gw[1]*gw[1] + gw[2]*gw[2]); mag > 0.3 {
				acc[0] += u[0]
				acc[1] += u[1]
				acc[2] += u[2]
				cnt++
			}
		}
	}
	if cnt < 10 {
		return [3]float64{}, false
	}
	return norm3(acc)
}

// canonicalAxis picks a deterministic world axis least aligned with g,
// projected perpendicular to g — the heading reference (phi=0) for
// HeadingOfQuat. Same g estimate convention everywhere it is used.
func canonicalAxis(g [3]float64) [3]float64 {
	cands := [][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	best := cands[0]
	bestDot := math.Inf(1)
	for _, c := range cands {
		if d := math.Abs(c[0]*g[0] + c[1]*g[1] + c[2]*g[2]); d < bestDot {
			bestDot, best = d, c
		}
	}
	d := best[0]*g[0] + best[1]*g[1] + best[2]*g[2]
	u, ok := norm3([3]float64{best[0] - d*g[0], best[1] - d*g[1], best[2] - d*g[2]})
	if !ok {
		return [3]float64{1, 0, 0}
	}
	return u
}

// HeadingOfQuat returns the heading (twist about gravity axis g) of
// orientation q: angle of the FIXED body-Y axis in the plane
// perpendicular to g, measured from the canonical axis. Body Y is near-
// horizontal in the ring's rest postures (flat: body X is vertical).
// v2 chose the most-horizontal body axis per quat; that argmax switches
// discontinuously near 45° pitch and flips heading ~180° for flipped
// postures, which rotated down reps onto the up cluster at fit time
// (analysis 2026-12-19: fixed-Y training CV up 138/162, down 116/125 vs
// v2 up 122/162, down 79/125; sessions 42+16+13+19+17=107/132 verticals
// vs v2 84/132). ok=false when body Y is too vertical to carry heading.
func HeadingOfQuat(q [4]float64, g [3]float64) (float64, bool) {
	c := canonicalAxis(g)
	gxc := [3]float64{g[1]*c[2] - g[2]*c[1], g[2]*c[0] - g[0]*c[2], g[0]*c[1] - g[1]*c[0]}
	h := quatRotateVec(q, [3]float64{0, 1, 0})
	d := h[0]*g[0] + h[1]*g[1] + h[2]*g[2]
	bestHP := [3]float64{h[0] - d*g[0], h[1] - d*g[1], h[2] - d*g[2]}
	if bestN := math.Sqrt(bestHP[0]*bestHP[0] + bestHP[1]*bestHP[1] + bestHP[2]*bestHP[2]); bestN < 0.2 {
		return 0, false
	}
	hp, _ := norm3(bestHP)
	return math.Atan2(hp[0]*gxc[0]+hp[1]*gxc[1]+hp[2]*gxc[2], hp[0]*c[0]+hp[1]*c[1]+hp[2]*c[2]), true
}

// WindowHeading estimates a window's starting heading from its genuinely
// still samples (gyro <20 dps) among the first 60 rows (pre-roll): mean
// sign-aligned quaternion -> HeadingOfQuat. ok=false when there are too
// few still samples or no usable gravity estimate (callers then apply
// no twist correction for the window).
func WindowHeading(data [][]float32) (float64, bool) {
	g, ok := GravityAxisOf(data)
	if !ok {
		return 0, false
	}
	var qs [][4]float64
	var ref [4]float64
	n := len(data)
	if n > 60 {
		n = 60
	}
	for i := 0; i < n; i++ {
		row := data[i]
		if len(row) <= 12 {
			continue
		}
		gm := math.Sqrt(float64(row[3])*float64(row[3]) + float64(row[4])*float64(row[4]) + float64(row[5])*float64(row[5]))
		if gm >= 20 {
			continue
		}
		q := [4]float64{float64(row[9]), float64(row[10]), float64(row[11]), float64(row[12])}
		if len(qs) == 0 {
			ref = q
		} else if q[0]*ref[0]+q[1]*ref[1]+q[2]*ref[2]+q[3]*ref[3] < 0 {
			q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
		}
		qs = append(qs, q)
		if len(qs) >= 10 {
			break
		}
	}
	if len(qs) < 3 {
		return 0, false
	}
	var acc [4]float64
	for _, q := range qs {
		for i := range acc {
			acc[i] += q[i]
		}
	}
	// Normalize the 4-vector mean.
	n4 := math.Sqrt(acc[0]*acc[0] + acc[1]*acc[1] + acc[2]*acc[2] + acc[3]*acc[3])
	if n4 < 1e-9 {
		return 0, false
	}
	qn := [4]float64{acc[0] / n4, acc[1] / n4, acc[2] / n4, acc[3] / n4}
	return HeadingOfQuat(qn, g)
}

// WrapAngle wraps an angle to [-π, π].
func WrapAngle(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

// AxisModel is a diagonal-LDA classifier over AxisFeatures (standardized
// features, per-class means in z-space, pooled diagonal variance with 0.1
// shrinkage toward the mean variance — same recipe as the bench candidate).
type AxisModel struct {
	Classes    []string    `json:"classes"`
	Mean       []float64   `json:"mean"`
	Std        []float64   `json:"std"`
	ClassMeans [][]float64 `json:"classMeans"`
	Vars       []float64   `json:"vars"`
	// TwistVersion marks models fitted on twist-normalised features
	// (AxisFeaturesTwist with a reference heading). Models without it
	// are stale: loadAxisModelFor rejects them and a refit rewrites.
	TwistVersion int `json:"twistVersion,omitempty"`
	// HeadRef is the reference heading (radians, HeadingOfQuat scale)
	// rep headings were normalised against at fit time. Live windows
	// are rotated by -(bootHeading - HeadRef).
	HeadRef float64 `json:"headRef,omitempty"`
	// DistThr is the per-class Mahalanobis-distance reject threshold
	// (calibrated at fit: max(p95·1.5, second-worst·1.2)). Empty/nil =
	// no distance gate (models persisted before this field existed).
	DistThr []float64 `json:"distThr,omitempty"`
}

// FitAxisLDA trains an AxisModel from feature vectors + class indices.
func FitAxisLDA(feats [][]float64, labelIdx []int, classes []string) *AxisModel {
	if len(feats) == 0 {
		return &AxisModel{Classes: classes, TwistVersion: AxisTwistVersion}
	}
	d := len(feats[0])
	nc := len(classes)
	m := &AxisModel{Classes: classes, TwistVersion: AxisTwistVersion, Mean: make([]float64, d), Std: make([]float64, d), Vars: make([]float64, d)}
	for _, f := range feats {
		for j := range m.Mean {
			m.Mean[j] += f[j]
		}
	}
	for j := range m.Mean {
		m.Mean[j] /= float64(len(feats))
	}
	for _, f := range feats {
		for j := range m.Std {
			diff := f[j] - m.Mean[j]
			m.Std[j] += diff * diff
		}
	}
	for j := range m.Std {
		m.Std[j] = math.Sqrt(m.Std[j] / float64(len(feats)))
		if m.Std[j] < 1e-9 {
			m.Std[j] = 1
		}
	}
	m.ClassMeans = make([][]float64, nc)
	counts := make([]int, nc)
	for c := range m.ClassMeans {
		m.ClassMeans[c] = make([]float64, d)
	}
	z := func(x []float64) []float64 {
		out := make([]float64, d)
		for j := range out {
			out[j] = (x[j] - m.Mean[j]) / m.Std[j]
		}
		return out
	}
	for i, f := range feats {
		c := labelIdx[i]
		if c < 0 || c >= nc {
			continue
		}
		counts[c]++
		zi := z(f)
		for j := range zi {
			m.ClassMeans[c][j] += zi[j]
		}
	}
	for c := range m.ClassMeans {
		if counts[c] > 0 {
			for j := range m.ClassMeans[c] {
				m.ClassMeans[c][j] /= float64(counts[c])
			}
		}
	}
	for i, f := range feats {
		c := labelIdx[i]
		if c < 0 || c >= nc {
			continue
		}
		zi := z(f)
		for j := range zi {
			diff := zi[j] - m.ClassMeans[c][j]
			m.Vars[j] += diff * diff
		}
	}
	mv := 0.0
	for j := range m.Vars {
		m.Vars[j] /= float64(len(feats))
		mv += m.Vars[j]
	}
	mv /= float64(d)
	for j := range m.Vars {
		m.Vars[j] = 0.9*m.Vars[j] + 0.1*mv + 1e-9
	}
	// Calibrate per-class Mahalanobis distance thresholds from training
	// members: absolute-distance reject so near-origin garbage (slow
	// pans, tiny wiggles) doesn't win by relative softmax confidence.
	m.DistThr = make([]float64, nc)
	for c := 0; c < nc; c++ {
		var dists []float64
		for i, f := range feats {
			if labelIdx[i] != c {
				continue
			}
			dists = append(dists, m.distanceTo(c, f))
		}
		if len(dists) == 0 {
			continue
		}
		sort.Float64s(dists)
		p95 := dists[int(0.95*float64(len(dists)-1))]
		thr := p95*1.5 + 1e-9
		floorBase := dists[len(dists)-1]
		if len(dists) >= 10 {
			floorBase = dists[len(dists)-2]
		}
		if fl := floorBase * 1.2; fl > thr {
			thr = fl
		}
		m.DistThr[c] = thr
	}
	return m
}

// distanceTo is the weighted squared Mahalanobis distance from x to class
// c's mean in standardized space (the quantity LDA scores maximize).
func (m *AxisModel) distanceTo(c int, x []float64) float64 {
	s := 0.0
	for j := range m.Vars {
		diff := (x[j]-m.Mean[j])/m.Std[j] - m.ClassMeans[c][j]
		s += diff * diff / m.Vars[j]
	}
	return s
}

// Distances returns the per-class Mahalanobis distances for x, aligned
// with Classes. Nil when the model is empty/mismatched.
func (m *AxisModel) Distances(x []float64) []float64 {
	if m == nil || len(x) != len(m.Mean) {
		return nil
	}
	out := make([]float64, len(m.ClassMeans))
	for c := range m.ClassMeans {
		out[c] = m.distanceTo(c, x)
	}
	return out
}

// PredictProbs returns softmax probabilities over LDA scores, aligned with
// Classes. Empty when the model is empty/mismatched.
func (m *AxisModel) PredictProbs(x []float64) []float64 {
	if m == nil || len(m.Classes) == 0 || len(x) != len(m.Mean) {
		return nil
	}
	scores := make([]float64, len(m.Classes))
	max := math.Inf(-1)
	for c := range m.ClassMeans {
		s := 0.0
		for j := range m.Vars {
			diff := (x[j]-m.Mean[j])/m.Std[j] - m.ClassMeans[c][j]
			s -= diff * diff / m.Vars[j]
		}
		scores[c] = s
		if s > max {
			max = s
		}
	}
	probs := make([]float64, len(scores))
	sum := 0.0
	for i, s := range scores {
		probs[i] = math.Exp(s - max)
		sum += probs[i]
	}
	if sum > 0 {
		for i := range probs {
			probs[i] /= sum
		}
	}
	return probs
}
