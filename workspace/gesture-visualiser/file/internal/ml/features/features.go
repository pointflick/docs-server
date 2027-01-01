// Package features converts a resampled gesture window into a fixed-length
// feature vector. The design keeps temporal ordering (6 x 500 ms sub-windows)
// so the model can see the *shape* of the gesture, not just its magnitude.
package features

import (
	"math"

	"gesture-visualiser/internal/ml/pipeline"
)

// StatNames is exported for the UI/model metadata.
var StatNames = []string{"mean", "std", "min", "max", "range", "energy", "rms", "zc"}

// NStats mirrors len(StatNames) as a constant for array sizing.
const NStats = 8

// Primary channel names (raw 6).
var ChannelNames = []string{"ax", "ay", "az", "gx", "gy", "gz"}

// Channels corresponds to feed.Window.Data columns; the derived channels are
// computed on the fly (they are NOT stored inside Window.Data).
const (
	NRaw      = 6
	NDerived  = 2 // |acc| and gyro magnitude
	NLinear   = 3 // linear accel (accel - gravity) x/y/z, from stored gravity channels
	NWorld    = 3 // world-frame linear accel R(q)·(accel-gravity): direction relative to current orientation (flip-invariant)
	NChannels = NRaw + NDerived + NLinear + NWorld
	NSub      = 6           // 6 x 500 ms sub-windows
	NCorr     = 4           // ax-gz, ay-gz, ax-gy, az-gy style acc/gyro couplings
	NDeriv    = NRaw * NSub // mean |first difference| per raw channel per sub-window
	NSpec     = 8           // spectral band magnitudes: 4 bands x (|acc|, |gyro|)
	NDelta    = 9           // orientation deltas: net world rotation (3) + body excursion (3) + euler-path excursion (3), degrees
	Dim       = NChannels*NSub*NStats + NCorr + NDeriv + NSpec + NDelta
)

// Derived channel indices (after the 6 raw).
const (
	ChAccMag = 6
	ChGyrMag = 7
	ChLinX   = 8
	ChLinY   = 9
	ChLinZ   = 10
	ChWorldX = 11
	ChWorldY = 12
	ChWorldZ = 13
)

// Build computes the Dim-length vector for one window.
func Build(w pipeline.Window) []float32 {
	vec := make([]float32, Dim)

	data := phaseAlign(w.Data)

	// Expand to 8 channels including derived magnitudes.
	ch := make([][]float32, NChannels)
	for i := 0; i < NRaw; i++ {
		ch[i] = make([]float32, len(data))
		for j, row := range data {
			ch[i][j] = row[i]
		}
	}
	ch[ChAccMag] = make([]float32, len(data))
	ch[ChGyrMag] = make([]float32, len(data))
	for c := ChLinX; c < NChannels; c++ {
		ch[c] = make([]float32, len(data))
	}
	for j, row := range data {
		ch[ChAccMag][j] = float32(math.Sqrt(float64(row[0]*row[0] + row[1]*row[1] + row[2]*row[2])))
		ch[ChGyrMag][j] = float32(math.Sqrt(float64(row[3]*row[3] + row[4]*row[4] + row[5]*row[5])))
		// Linear accel = specific force - gravity (g). Gravity columns are
		// zero for sources/reps without them, yielding accel itself.
		var grav [3]float32
		if len(row) > pipeline.ChGravity+2 {
			copy(grav[:], row[pipeline.ChGravity:pipeline.ChGravity+3])
		}
		ch[ChLinX][j] = row[0] - grav[0]
		ch[ChLinY][j] = row[1] - grav[1]
		ch[ChLinZ][j] = row[2] - grav[2]
		// World-frame linear accel: direction relative to current
		// orientation. Falls back to body linear accel without a usable
		// quaternion (legacy/quat-less windows).
		lin := [3]float64{float64(ch[ChLinX][j]), float64(ch[ChLinY][j]), float64(ch[ChLinZ][j])}
		world := lin
		if len(row) > pipeline.ChQuat+3 {
			q := quat{float64(row[pipeline.ChQuat]), float64(row[pipeline.ChQuat+1]), float64(row[pipeline.ChQuat+2]), float64(row[pipeline.ChQuat+3])}
			if q[0]*q[0]+q[1]*q[1]+q[2]*q[2]+q[3]*q[3] >= 0.25 {
				world = quatRotateVec(q, lin)
			}
		}
		ch[ChWorldX][j] = float32(world[0])
		ch[ChWorldY][j] = float32(world[1])
		ch[ChWorldZ][j] = float32(world[2])
	}

	subLen := len(data) / NSub
	out := 0
	for _, channel := range ch {
		for s := 0; s < NSub; s++ {
			seg := channel[s*subLen : (s+1)*subLen]
			stats := buildStats(seg)
			for _, v := range stats {
				vec[out] = float32(v)
				out++
			}
		}
	}

	// Whole-window acc/gyro axis couplings: dial CW vs CCW and waves differ
	// in which accel axis correlates with which gyro axis.
	pairs := [][2]int{
		{0, 5}, {1, 5}, {0, 4}, {2, 4}, // ax-gz, ay-gz, ax-gy, az-gy
	}
	for _, p := range pairs {
		vec[out] = float32(correlation(ch[p[0]], ch[p[1]]))
		out++
	}

	// Derivative features: mean |first difference| per raw channel per
	// sub-window (jerkiness / onset sharpness; separates a snappy flick from
	// a slow push with similar means).
	for c := 0; c < NRaw; c++ {
		channel := ch[c]
		for s := 0; s < NSub; s++ {
			seg := channel[s*subLen : (s+1)*subLen]
			sum := 0.0
			for i := 1; i < len(seg); i++ {
				sum += math.Abs(float64(seg[i] - seg[i-1]))
			}
			if len(seg) > 1 {
				sum /= float64(len(seg) - 1)
			}
			vec[out] = float32(sum)
			out++
		}
	}

	// Spectral features: band magnitudes (Hz bands at the 100 Hz grid,
	// length-independent) of |acc| and |gyro| — shake/wave frequency and
	// flick sharpness live here while windowed means wash them out.
	for _, c := range []int{ChAccMag, ChGyrMag} {
		for _, band := range [][2]float64{{0.33, 2}, {2, 5}, {5, 10}, {10, 25}} {
			vec[out] = float32(specBandMagnitude(ch[c], band[0], band[1]))
			out++
		}
	}

	// Orientation-delta features. Net rotation: world-frame delta angles
	// (roll/pitch/yaw) from the stored quaternion endpoints — the actual
	// orientation change, disentangled from body axes. Falls back to the
	// gyro integral for quat-less windows (legacy reps, synthetic sources).
	// Excursion (max-min of the body-axis gyro integral) captures
	// back-and-forth motion whose net is ~0 (shake, wave). Both computed on
	// the unaligned window: phaseAlign edge replication would bias them.
	var cum, mn, mx [3]float64
	for _, row := range w.Data {
		for a := 0; a < 3; a++ {
			cum[a] += float64(row[3+a]) * 0.01
			if cum[a] < mn[a] {
				mn[a] = cum[a]
			}
			if cum[a] > mx[a] {
				mx[a] = cum[a]
			}
		}
	}
	net := cum
	if roll, pitch, yaw, ok := quatWorldDelta(w.Data); ok {
		net = [3]float64{roll, pitch, yaw}
	}
	for a := 0; a < 3; a++ {
		vec[out] = float32(net[a])
		out++
	}
	for a := 0; a < 3; a++ {
		vec[out] = float32(mx[a] - mn[a])
		out++
	}
	// Euler-path excursion: min-max range of world euler angles along the
	// window — catches rotations whose endpoints coincide (knob turns,
	// wave) where endpoint delta alone reads ~0. Falls back to the body
	// integral excursion for quat-less windows.
	eulerExc := [3]float64{mx[0] - mn[0], mx[1] - mn[1], mx[2] - mn[2]}
	if exc, ok := quatEulerExcursion(w.Data); ok {
		eulerExc = exc
	}
	for a := 0; a < 3; a++ {
		vec[out] = float32(eulerExc[a])
		out++
	}
	return vec
}

func buildStats(seg []float32) []float64 {
	n := float64(len(seg))
	var sum, sumSq float64
	minv, maxv := math.Inf(1), math.Inf(-1)
	for _, x := range seg {
		f := float64(x)
		sum += f
		sumSq += f * f
		if f < minv {
			minv = f
		}
		if f > maxv {
			maxv = f
		}
	}
	mean := sum / n
	variance := sumSq/n - mean*mean
	if variance < 0 {
		variance = 0
	}
	std := math.Sqrt(variance)

	// Zero-crossings around the segment mean.
	zc := 0
	prevDiff := seg[0] - float32(mean)
	for i := 1; i < len(seg); i++ {
		d := seg[i] - float32(mean)
		if (d > 0 && prevDiff <= 0) || (d < 0 && prevDiff >= 0) {
			if prevDiff != 0 || d != 0 {
				zc++
			}
		}
		prevDiff = d
	}

	rms := math.Sqrt(sumSq / n)
	return []float64{
		mean, std, minv, maxv, maxv - minv,
		sumSq / n, rms, float64(zc),
	}
}

func correlation(a, b []float32) float64 {
	n := float64(len(a))
	var sa, sb, saa, sbb, sab float64
	for i := range a {
		fa, fb := float64(a[i]), float64(b[i])
		sa += fa
		sb += fb
		saa += fa * fa
		sbb += fb * fb
		sab += fa * fb
	}
	num := sab/n - (sa/n)*(sb/n)
	da := math.Sqrt(saa/n - (sa/n)*(sa/n))
	db := math.Sqrt(sbb/n - (sb/n)*(sb/n))
	if da < 1e-12 || db < 1e-12 {
		return 0
	}
	return num / (da * db)
}

// Home is a zero vector of the right size (DB init convenience).
func Home() []float32 { return make([]float32, Dim) }

// phaseAlign rotates the window so the motion onset sits at a fixed grid
// index. Real (and synthetic) reps start at slightly different offsets inside
// the 3 s capture window; the temporal pyramid is phase-sensitive, so
// alignment makes reps of the same gesture directly comparable. Windows
// without significant gyro motion (rest) are left untouched.
func phaseAlign(data [][]float32) [][]float32 {
	n := len(data)
	if n == 0 || n < NStats {
		return data
	}
	gmag := make([]float64, n)
	peak := 0.0
	for i, row := range data {
		g := math.Sqrt(float64(row[3]*row[3] + row[4]*row[4] + row[5]*row[5]))
		gmag[i] = g
		if g > peak {
			peak = g
		}
	}
	// Below ~25 dps there is no clear gesture onset; do not spin rest windows.
	if peak < 25 {
		return data
	}
	pad := 40
	if len(data) < 200 {
		pad = len(data) / 5 // short variable windows: don't replicate most of the signal
	}
	onset := 0
	for i := range gmag {
		if gmag[i] >= 0.35*peak {
			onset = i - pad
			break
		}
	}
	if onset == 0 {
		return data
	}
	// Rotate without wrapping: clamp at the edges so content left of the
	// onset (possibly the tail of a previous gesture in a sliding window)
	// cannot wrap around into the late bins; edges replicate edge samples.
	rot := make([][]float32, n)
	for i := 0; i < n; i++ {
		src := i + onset
		if src < 0 {
			src = 0
		} else if src > n-1 {
			src = n - 1
		}
		rot[i] = data[src]
	}
	return rot
}
