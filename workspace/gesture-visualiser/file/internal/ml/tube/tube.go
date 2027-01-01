// Package tube fits a per-gesture, per-metric tolerance envelope ("tube")
// from rep windows and scores how far a candidate window strays from it.
//
// The tube is NOT a recognizer: the softmax model still decides which
// gesture fired. The tube is a reject gate applied to that decision — if
// the candidate lies very far outside the predicted gesture's envelope,
// the detection is vetoed (UNKNOWN), tightening against confident-but-
// alien motions that softmax extrapolates onto.
package tube

import (
	"math"
	"sort"

	"gesture-visualiser/internal/ml/pipeline"
)

// N is the time-normalized grid every window is resampled onto.
const N = 100

// Metric identifies one derived signal. Core metrics participate in the
// gate score; all metrics are reported in summaries.
type Metric struct {
	ID    string
	Label string
	Group string
	Unit  string
	Eps   float64 // absolute widening epsilon in native units
	Core  bool
}

// Metrics is the fixed metric catalogue (mirrors the Inspect modal groups).
var Metrics = []Metric{
	{"ax", "ax", "accel", "g", 0.06, true},
	{"ay", "ay", "accel", "g", 0.06, true},
	{"az", "az", "accel", "g", 0.06, true},
	{"gx", "gx", "gyro", "°/s", 18, true},
	{"gy", "gy", "gyro", "°/s", 18, true},
	{"gz", "gz", "gyro", "°/s", 18, true},
	{"roll", "roll", "orientation", "°", 10, true},
	{"pitch", "pitch", "orientation", "°", 10, true},
	{"yaw", "yaw", "orientation", "°", 10, true},
	{"gravx", "gravX", "gravity", "", 0.07, false},
	{"gravy", "gravY", "gravity", "", 0.07, false},
	{"gravz", "gravZ", "gravity", "", 0.07, false},
	{"linMag", "|linear accel|", "linear", "g", 0.06, false},
	// World-frame linear accel (direction relative to current orientation):
	// core for tunnel mode so up/down/in/out separate by world direction
	// even when the ring is flipped.
	{"wx", "wx", "world", "g", 0.06, true},
	{"wy", "wy", "world", "g", 0.06, true},
	{"wz", "wz", "world", "g", 0.06, true},
	{"wlinMag", "|world linear|", "world", "g", 0.06, false},
}

func metricByID(id string) Metric {
	for _, m := range Metrics {
		if m.ID == id {
			return m
		}
	}
	return Metric{ID: id}
}

// TurnPoint is one prominent extremum of a metric's mean curve.
type TurnPoint struct {
	T   float64 `json:"t"` // normalized time 0..1
	V   float64 `json:"v"` // value on the (relative) grid
	Max bool    `json:"max"`
}

// MetricTube is one metric's envelope for one gesture (length-N arrays).
type MetricTube struct {
	Mean []float64 `json:"mean"`
	Std  []float64 `json:"std"`
	Lo   []float64 `json:"lo"` // widened floor
	Hi   []float64 `json:"hi"` // widened ceiling
	// End band: typical final value (mean of last 5 grid points) across reps.
	EndLo, EndHi float64
	// Delta band: typical (end − start) across reps.
	DLo, DHi float64
	// Turns: prominent extrema of the mean curve (shape sequence check).
	Turns []TurnPoint `json:"turns,omitempty"`
}

// GestureTube is the fitted envelope for one gesture.
type GestureTube struct {
	Slug       string                 `json:"slug"`
	Reps       int                    `json:"reps"`
	Metrics    map[string]*MetricTube `json:"metrics"`
	Calibrated float64                `json:"calibrated"` // reject threshold (score)
}

// Params are the tunable tunnel knobs (per folder, Model tab). Zero
// TurnProminence/CalibMult mean "use default" (they can't legitimately be 0).
type Params struct {
	Widen          float64 `json:"widen"`          // envelope widen fraction (0.35 = +35%)
	Smooth         int     `json:"smooth"`         // moving-average half window (grid points, 0 = off)
	TurnWeight     float64 `json:"turnWeight"`     // weight of the turn-point sequence term
	TurnProminence float64 `json:"turnProminence"` // min prominence as fraction of metric range
	CalibMult      float64 `json:"calibMult"`      // p95 calibration multiplier
}

// DefaultParams are the shipped tunnel tunings.
func DefaultParams() Params {
	return Params{Widen: 0.35, Smooth: 2, TurnWeight: 0.5, TurnProminence: 0.12, CalibMult: 1.5}
}

// Clamped validates ranges, filling defaults for the can't-be-zero fields.
func (p Params) Clamped() Params {
	d := DefaultParams()
	if p.Widen < 0 {
		p.Widen = 0
	}
	if p.Widen > 2 {
		p.Widen = 2
	}
	if p.Smooth < 0 {
		p.Smooth = 0
	}
	if p.Smooth > 5 {
		p.Smooth = 5
	}
	if p.TurnWeight < 0 {
		p.TurnWeight = 0
	}
	if p.TurnWeight > 2 {
		p.TurnWeight = 2
	}
	if p.TurnProminence <= 0 {
		p.TurnProminence = d.TurnProminence
	}
	if p.TurnProminence > 0.4 {
		p.TurnProminence = 0.4
	}
	if p.CalibMult <= 0 {
		p.CalibMult = d.CalibMult
	}
	if p.CalibMult > 4 {
		p.CalibMult = 4
	}
	return p
}

// Model holds all fitted tubes. Not safe for concurrent mutation; swap whole.
type Model struct {
	Gestures map[string]*GestureTube `json:"gestures"`
	Params   Params                  `json:"params"`
}

// Series extracts every metric from a window's rows and resamples each to
// the length-N grid. Rows are 13-channel (accel/gyro/gravity/quaternion);
// legacy 6-channel rows get gravity estimated by centered moving average
// and angles from the cumulative gyro integral (matching the frontend).
//
// Accel/gravity/orientation series are made relative to the window start
// (subtract the mean of the first 5 grid points; angles subtract the first
// value): the tube must not penalize absolute initial pose — that is
// deliberately excluded from the ML features, and reintroducing it here
// made the gate reject otherwise-perfect repetitions done from a slightly
// different resting grip (baseline ax shift ≈ +0.7 g was enough to veto).
func Series(data [][]float32) map[string][]float64 { return SeriesSmoothed(data, DefaultParams().Smooth) }

// SeriesSmoothed is Series with a configurable smoothing half-window
// (grid points; 0 disables smoothing).
func SeriesSmoothed(data [][]float32, smoothHalf int) map[string][]float64 {
	n := len(data)
	if n == 0 {
		return nil
	}
	raw := map[string][]float64{}
	add := func(id string, v float64) { raw[id] = append(raw[id], v) }
	hasGrav := len(data[0]) > 8
	hasQuat := len(data[0]) > 12
	// Gravity estimate for legacy rows: centered MA of accel (±25 frames).
	var gravEst [3][]float64
	if !hasGrav {
		for a := 0; a < 3; a++ {
			prefix := make([]float64, n+1)
			for i := range data {
				v := 0.0
				if a < len(data[i]) {
					v = float64(data[i][a])
				}
				prefix[i+1] = prefix[i] + v
			}
			gravEst[a] = make([]float64, n)
			for i := 0; i < n; i++ {
				lo, hi := i-25, i+25
				if lo < 0 {
					lo = 0
				}
				if hi > n-1 {
					hi = n - 1
				}
				gravEst[a][i] = (prefix[hi+1] - prefix[lo]) / float64(hi-lo+1)
			}
		}
	}
	var cum [3]float64
	var rawAngles [][3]float64
	for i, r := range data {
		get := func(c int) float64 {
			if c < len(r) {
				return float64(r[c])
			}
			return 0
		}
		ax, ay, az := get(0), get(1), get(2)
		gx, gy, gz := get(3), get(4), get(5)
		add("ax", ax)
		add("ay", ay)
		add("az", az)
		add("gx", gx)
		add("gy", gy)
		add("gz", gz)
		var gv [3]float64
		if hasGrav {
			gv = [3]float64{get(6), get(7), get(8)}
		} else {
			gv = [3]float64{gravEst[0][i], gravEst[1][i], gravEst[2][i]}
		}
		add("gravx", gv[0])
		add("gravy", gv[1])
		add("gravz", gv[2])
		dx, dy, dz := ax-gv[0], ay-gv[1], az-gv[2]
		add("linMag", math.Sqrt(dx*dx+dy*dy+dz*dz))
		// World linear accel: rotate body linear accel by the sample's
		// quaternion (sensor->world). Falls back to body linear without a
		// usable quaternion (filled in the hasQuat branch below).
		add("wx", dx)
		add("wy", dy)
		add("wz", dz)
		add("wlinMag", math.Sqrt(dx*dx+dy*dy+dz*dz))
		cum[0] += gx * 0.01
		cum[1] += gy * 0.01
		cum[2] += gz * 0.01
		if hasQuat {
			qw, qx, qy, qz := get(9), get(10), get(11), get(12)
			norm := math.Sqrt(qw*qw + qx*qx + qy*qy + qz*qz)
			if norm < 1e-9 {
				rawAngles = append(rawAngles, cum)
			} else {
				w, x, y, z := qw/norm, qx/norm, qy/norm, qz/norm
				// Overwrite the world fallbacks with R(q)·lin for this row.
				{
					tx := 2 * (y*dz - z*dy)
					ty := 2 * (z*dx - x*dz)
					tz := 2 * (x*dy - y*dx)
					wx := dx + w*tx + (y*tz - z*ty)
					wy := dy + w*ty + (z*tx - x*tz)
					wz := dz + w*tz + (x*ty - y*tx)
					raw["wx"][len(raw["wx"])-1] = wx
					raw["wy"][len(raw["wy"])-1] = wy
					raw["wz"][len(raw["wz"])-1] = wz
					raw["wlinMag"][len(raw["wlinMag"])-1] = math.Sqrt(wx*wx + wy*wy + wz*wz)
				}
				toDeg := 180 / math.Pi
				rawAngles = append(rawAngles, [3]float64{
					math.Atan2(2*(w*x+y*z), 1-2*(x*x+y*y)) * toDeg,
					math.Asin(clamp(2*(w*y-z*x), -1, 1)) * toDeg,
					math.Atan2(2*(w*z+x*y), 1-2*(y*y+z*z)) * toDeg,
				})
			}
		} else {
			rawAngles = append(rawAngles, cum)
		}
	}
	ids := [3]string{"roll", "pitch", "yaw"}
	for a := 0; a < 3; a++ {
		vals := make([]float64, n)
		off := 0.0
		for i := range rawAngles {
			v := rawAngles[i][a]
			if hasQuat && i > 0 {
				diff := v - rawAngles[i-1][a]
				if diff > 180 {
					off -= 360
				} else if diff < -180 {
					off += 360
				}
			}
			vals[i] = v + off
		}
		raw[ids[a]] = vals
	}
	out := make(map[string][]float64, len(raw))
	for id, v := range raw {
		out[id] = Resample(v, N)
	}
	// Relative-to-start normalization for pose-bearing channels.
	for _, id := range []string{"ax", "ay", "az", "gravx", "gravy", "gravz", "wx", "wy", "wz"} {
		v := out[id]
		if len(v) >= 5 {
			base := 0.0
			for i := 0; i < 5; i++ {
				base += v[i]
			}
			base /= 5
			for i := range v {
				v[i] -= base
			}
		}
	}
	for _, id := range []string{"roll", "pitch", "yaw"} {
		v := out[id]
		if len(v) > 0 {
			base := v[0]
			for i := range v {
				v[i] -= base
			}
		}
	}
	// Smooth every series (±smoothHalf grid points; default ±2 ≈ 50 ms):
	// fit and scoring both go through Series(), so spikes/jitter don't
	// create false pointwise violations.
	if smoothHalf > 0 {
		for id, v := range out {
			if len(v) > 2*smoothHalf {
				out[id] = smooth(v, smoothHalf)
			}
		}
	}
	return out
}

// turnPoints extracts prominent extrema from a (smoothed) series: local
// peaks/valleys whose prominence (distance to the neighboring opposite
// extrema) reaches frac of the overall range.
func turnPoints(v []float64, frac float64) []TurnPoint {
	if len(v) < 3 {
		return nil
	}
	lo, hi := v[0], v[0]
	for _, x := range v {
		lo = math.Min(lo, x)
		hi = math.Max(hi, x)
	}
	rng := hi - lo
	if rng < 1e-9 {
		return nil
	}
	var pts []TurnPoint
	for i := 1; i < len(v)-1; i++ {
		if v[i] > v[i-1] && v[i] >= v[i+1] {
			pts = append(pts, TurnPoint{T: float64(i) / float64(len(v)-1), V: v[i], Max: true})
		} else if v[i] < v[i-1] && v[i] <= v[i+1] {
			pts = append(pts, TurnPoint{T: float64(i) / float64(len(v)-1), V: v[i], Max: false})
		}
	}
	// Prune weakest-prominence points until all remaining have prominence
	// >= frac*rng (prominence vs nearest remaining neighbors, edges use
	// the series ends as boundaries).
	for len(pts) > 0 {
		worst, worstProm := -1, math.Inf(1)
		for i := range pts {
			leftV, rightV := lo, lo
			if pts[i].Max {
				leftV, rightV = lo, lo
			}
			if i > 0 {
				leftV = pts[i-1].V
			}
			if i < len(pts)-1 {
				rightV = pts[i+1].V
			}
			var prom float64
			if pts[i].Max {
				prom = pts[i].V - math.Max(leftV, rightV)
			} else {
				prom = math.Min(leftV, rightV) - pts[i].V
				// neighbors of a valley are peaks (higher), edges anchor at hi
				if i == 0 {
					prom = hi - pts[i].V
				}
				if i == len(pts)-1 {
					p2 := hi - pts[i].V
					if p2 < prom {
						prom = p2
					}
				}
			}
			if prom < worstProm {
				worstProm, worst = prom, i
			}
		}
		if worstProm >= frac*rng {
			break
		}
		pts = append(pts[:worst], pts[worst+1:]...)
	}
	return pts
}

// turnPenalty compares a candidate's turn sequence against the tube's
// reference turns: matched turns cost |Δv|/rng, missing turns cost 0.5
// each, extra candidate turns cost 0.25 each (normalized by ref count).
func turnPenalty(ref []TurnPoint, cand []TurnPoint, rng float64) float64 {
	if len(ref) == 0 {
		return math.Min(1, 0.1*float64(len(cand)))
	}
	if rng < 1e-9 {
		rng = 1e-9
	}
	used := make([]bool, len(cand))
	cost := 0.0
	for _, r := range ref {
		best, bestCost := -1, math.Inf(1)
		for j, c := range cand {
			if used[j] || c.Max != r.Max || math.Abs(c.T-r.T) > 0.2 {
				continue
			}
			if d := math.Abs(c.V - r.V); d < bestCost {
				best, bestCost = j, d
			}
		}
		if best < 0 {
			cost += 0.5
		} else {
			used[best] = true
			cost += bestCost / rng
		}
	}
	extra := 0
	for _, u := range used {
		if !u {
			extra++
		}
	}
	cost += 0.25 * float64(extra)
	return cost / float64(len(ref))
}

// Resample linearly maps v onto an n-point grid.
func Resample(v []float64, n int) []float64 {
	if len(v) == 0 {
		return nil
	}
	if len(v) == 1 {
		out := make([]float64, n)
		for i := range out {
			out[i] = v[0]
		}
		return out
	}
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		p := float64(i) / float64(n-1) * float64(len(v)-1)
		lo := int(math.Floor(p))
		hi := lo + 1
		if hi > len(v)-1 {
			hi = len(v) - 1
		}
		f := p - float64(lo)
		out[i] = v[lo]*(1-f) + v[hi]*f
	}
	return out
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

func percentile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	p := q * float64(len(sorted)-1)
	lo := int(math.Floor(p))
	hi := lo + 1
	if hi > len(sorted)-1 {
		hi = len(sorted) - 1
	}
	f := p - float64(lo)
	return sorted[lo]*(1-f) + sorted[hi]*f
}

func smooth(v []float64, half int) []float64 {
	out := make([]float64, len(v))
	for i := range v {
		sum, cnt := 0.0, 0
		for j := i - half; j <= i+half; j++ {
			if j >= 0 && j < len(v) {
				sum += v[j]
				cnt++
			}
		}
		out[i] = sum / float64(cnt)
	}
	return out
}

// Fit builds tubes with default tunings.
func Fit(bySlug map[string][][][]float32) *Model {
	return FitParams(bySlug, DefaultParams())
}

// FitParams builds tubes from grouped windows (slug -> rep windows) with
// the given tunings. Each gesture's reject threshold is auto-calibrated
// from its own reps' scores: p95(score)·CalibMult + 0.02 (floored by the
// second-worst rep), so the gate only vetoes motions far outside the
// envelope actually observed in training.
func FitParams(bySlug map[string][][][]float32, p Params) *Model {
	p = p.Clamped()
	m := &Model{Gestures: map[string]*GestureTube{}, Params: p}
	for slug, wins := range bySlug {
		if len(wins) == 0 {
			continue
		}
		gt := &GestureTube{Slug: slug, Reps: len(wins), Metrics: map[string]*MetricTube{}}
		allSeries := make([]map[string][]float64, 0, len(wins))
		for _, w := range wins {
			if s := SeriesSmoothed(w, p.Smooth); s != nil {
				allSeries = append(allSeries, s)
			}
		}
		if len(allSeries) == 0 {
			continue
		}
		for _, met := range Metrics {
			mt := fitMetric(met, allSeries, p)
			if mt != nil {
				gt.Metrics[met.ID] = mt
			}
		}
		// Calibrate: score every training rep against its own tube.
		scores := make([]float64, 0, len(allSeries))
		for _, s := range allSeries {
			sc, _ := scoreSeries(gt, s, p.TurnWeight, p.TurnProminence)
			scores = append(scores, sc)
		}
		sort.Float64s(scores)
		gt.Calibrated = percentile(scores, 0.95)*p.CalibMult + 0.02
		// Floor: never veto the gate's own near-worst training reps by more
		// than 20%. p95-based calibration alone left swipe-right's threshold
		// (0.063) BELOW its worst training rep (0.106), so live right
		// attempts scoring a training-like 0.12 were rejected. But using
		// the single worst rep backfires when one rep is a gross outlier
		// (score 1.28 vs p95 0.028 -> threshold 1.53 accepts anything), so
		// the floor uses the SECOND-worst score for n>=10.
		floorBase := scores[len(scores)-1]
		if len(scores) >= 10 {
			floorBase = scores[len(scores)-2]
		}
		if floor := floorBase * 1.2; floor > gt.Calibrated {
			gt.Calibrated = floor
		}
		m.Gestures[slug] = gt
	}
	return m
}

func fitMetric(met Metric, allSeries []map[string][]float64, p Params) *MetricTube {
	mt := &MetricTube{
		Mean: make([]float64, N), Std: make([]float64, N),
		Lo: make([]float64, N), Hi: make([]float64, N),
	}
	ends := make([]float64, 0, len(allSeries))
	deltas := make([]float64, 0, len(allSeries))
	for t := 0; t < N; t++ {
		col := make([]float64, 0, len(allSeries))
		for _, s := range allSeries {
			if v, ok := s[met.ID]; ok && t < len(v) {
				col = append(col, v[t])
			}
		}
		if len(col) == 0 {
			continue
		}
		sorted := append([]float64(nil), col...)
		sort.Float64s(sorted)
		mean := 0.0
		for _, v := range col {
			mean += v
		}
		mean /= float64(len(col))
		variance := 0.0
		for _, v := range col {
			variance += (v - mean) * (v - mean)
		}
		variance /= float64(len(col))
		p10 := percentile(sorted, 0.10)
		p90 := percentile(sorted, 0.90)
		center := (p10 + p90) / 2
		half := (p90-p10)/2*(1+p.Widen) + met.Eps // widen envelope + absolute eps
		mt.Mean[t] = mean
		mt.Std[t] = math.Sqrt(variance)
		mt.Lo[t] = center - half
		mt.Hi[t] = center + half
	}
	if p.Smooth > 0 {
		mt.Lo = smooth(mt.Lo, p.Smooth)
		mt.Hi = smooth(mt.Hi, p.Smooth)
		mt.Mean = smooth(mt.Mean, p.Smooth)
	}
	mt.Turns = turnPoints(mt.Mean, p.TurnProminence)
	for _, s := range allSeries {
		v, ok := s[met.ID]
		if !ok || len(v) < 5 {
			continue
		}
		end := 0.0
		for i := len(v) - 5; i < len(v); i++ {
			end += v[i]
		}
		end /= 5
		start := 0.0
		for i := 0; i < 5; i++ {
			start += v[i]
		}
		start /= 5
		ends = append(ends, end)
		deltas = append(deltas, end-start)
	}
	if len(ends) > 0 {
		sort.Float64s(ends)
		sort.Float64s(deltas)
		band := func(xs []float64) (float64, float64) {
			lo := percentile(xs, 0.10)
			hi := percentile(xs, 0.90)
			c := (lo + hi) / 2
			h := (hi-lo)/2*(1+p.Widen) + met.Eps
			return c - h, c + h
		}
		mt.EndLo, mt.EndHi = band(ends)
		mt.DLo, mt.DHi = band(deltas)
	}
	return mt
}

// Score is the gate verdict for one candidate window vs one gesture tube.
type Score struct {
	Gesture    string             `json:"gesture"`
	Value      float64            `json:"score"`       // mean normalized violation (0 = fully inside)
	InsideFrac float64            `json:"insideFrac"`  // fraction of core samples inside the tube
	Threshold  float64            `json:"threshold"`   // calibrated reject threshold × tolerance
	Pass       bool               `json:"pass"`
	PerMetric  map[string]float64 `json:"perMetric"` // mean violation per core metric
	HasTube    bool               `json:"hasTube"`
}

// ScoreWindow scores a raw window against a slug's tube.
func (m *Model) ScoreWindow(slug string, data [][]float32) Score {
	res := Score{Gesture: slug, Pass: true, PerMetric: map[string]float64{}}
	if m == nil {
		return res
	}
	gt, ok := m.Gestures[slug]
	if !ok || gt == nil || gt.Reps < 3 {
		return res // too little training data to judge: never veto
	}
	res.HasTube = true
	res.Threshold = gt.Calibrated
	s := SeriesSmoothed(data, m.Params.Smooth)
	v, inside := scoreSeries(gt, s, m.Params.TurnWeight, m.Params.TurnProminence)
	res.Value = v
	res.InsideFrac = inside
	res.PerMetric = perMetricViolations(gt, s)
	res.Pass = v <= res.Threshold
	return res
}

func violation(x, lo, hi, eps float64) float64 {
	span := (hi - lo) / 2 + eps
	if span < 1e-9 {
		span = 1e-9
	}
	if x < lo {
		return (lo - x) / span
	}
	if x > hi {
		return (x - hi) / span
	}
	return 0
}

func scoreSeries(gt *GestureTube, s map[string][]float64, turnWeight, turnProminence float64) (float64, float64) {
	if s == nil {
		return 0, 1
	}
	totalViol, totalN, inside, seen := 0.0, 0.0, 0.0, 0
	for _, met := range Metrics {
		if !met.Core {
			continue
		}
		mt, ok := gt.Metrics[met.ID]
		v := s[met.ID]
		if !ok || v == nil {
			continue
		}
		seen++
		mv, mi := metricViolation(mt, v, met.Eps)
		totalViol += mv
		inside += mi
		totalN++
		// End + delta terms (weight 0.5 each relative to one time series).
		if len(v) >= 5 {
			end := 0.0
			for i := len(v) - 5; i < len(v); i++ {
				end += v[i]
			}
			end /= 5
			start := 0.0
			for i := 0; i < 5; i++ {
				start += v[i]
			}
			start /= 5
			ev := violation(end, mt.EndLo, mt.EndHi, met.Eps)
			dv := violation(end-start, mt.DLo, mt.DHi, met.Eps)
			totalViol += 0.5*ev + 0.5*dv
			totalN += 1
		}
		// Turn-point sequence term (weight 0.5): shape sequence must match
		// even if pointwise timing shifts.
		{
			rng := 0.0
			for _, x := range mt.Mean {
				rng = math.Max(rng, math.Abs(x))
			}
			rng *= 2
			if rng < 1e-9 {
				rng = 1
			}
			tp := turnPenalty(mt.Turns, turnPoints(v, turnProminence), rng)
			totalViol += turnWeight * tp
			totalN += turnWeight
		}
	}
	if totalN == 0 || seen == 0 {
		return 0, 1
	}
	return totalViol / totalN, inside / float64(seen)
}

func metricViolation(mt *MetricTube, v []float64, eps float64) (float64, float64) {
	sum, in, n := 0.0, 0.0, 0
	for t := 0; t < N && t < len(v); t++ {
		viol := violation(v[t], mt.Lo[t], mt.Hi[t], eps)
		sum += viol
		if viol == 0 {
			in++
		}
		n++
	}
	if n == 0 {
		return 0, 1
	}
	return sum / float64(n), in / float64(n)
}

func perMetricViolations(gt *GestureTube, s map[string][]float64) map[string]float64 {
	out := map[string]float64{}
	if s == nil {
		return out
	}
	for _, met := range Metrics {
		if !met.Core {
			continue
		}
		mt, ok := gt.Metrics[met.ID]
		v := s[met.ID]
		if !ok || v == nil {
			continue
		}
		mv, _ := metricViolation(mt, v, met.Eps)
		out[met.ID] = mv
	}
	return out
}

// Window converts a pipeline.Window to rows for Series.
func WindowRows(w pipeline.Window) [][]float32 { return w.Data }
