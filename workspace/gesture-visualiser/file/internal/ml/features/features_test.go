package features

import (
	"math"
	"testing"

	"gesture-visualiser/internal/ml/pipeline"
)

func windowWithGyro(gx func(i int) float32) pipeline.Window {
	data := make([][]float32, pipeline.WindowLen)
	for i := range data {
		data[i] = []float32{0, 0, 1, gx(i), 0, 0}
	}
	return pipeline.Window{Data: data}
}

func TestDeltaRotationFeatures(t *testing.T) {
	// Constant +100 dps roll for 3 s => net +300°, excursion 300°.
	v := Build(windowWithGyro(func(i int) float32 { return 100 }))
	if len(v) != Dim {
		t.Fatalf("dim = %d, want %d", len(v), Dim)
	}
	// Delta block layout (last 9): net roll/pitch/yaw, body excursion x3, euler excursion x3.
	net, rng := v[Dim-9], v[Dim-6]
	if math.Abs(float64(net)-300) > 1 {
		t.Errorf("net roll delta = %v, want ~300", net)
	}
	if math.Abs(float64(rng)-300) > 1 {
		t.Errorf("roll excursion = %v, want ~300", rng)
	}
	if v[Dim-8] != 0 || v[Dim-7] != 0 {
		t.Errorf("pitch/yaw net should be 0, got %v/%v", v[Dim-8], v[Dim-7])
	}

	// Alternating shake after a quiet lead-in: net ~0 but excursion > 0.
	v2 := Build(windowWithGyro(func(i int) float32 {
		if i < 60 {
			return 0
		}
		if (i-60)%2 == 0 {
			return 100
		}
		return -100
	}))
	if math.Abs(float64(v2[Dim-9])) > 2 {
		t.Errorf("shake net = %v, want ~0", v2[Dim-9])
	}
	if v2[Dim-6] <= 0 {
		t.Errorf("shake excursion = %v, want > 0", v2[Dim-6])
	}
}

// World-frame net rotation comes from the stored quaternion endpoints when
// present (here: pure +90° yaw with zero gyro, so the body-integral fallback
// would give 0 — the quaternion delta must win).
func TestWorldDeltaFromQuat(t *testing.T) {
	data := make([][]float32, pipeline.WindowLen)
	for i := range data {
		theta := float64(i) / float64(pipeline.WindowLen-1) * math.Pi / 2 // 0..90°
		row := make([]float32, pipeline.WindowChannels)
		row[2] = 1
		row[pipeline.ChQuat] = float32(math.Cos(theta / 2))
		row[pipeline.ChQuat+3] = float32(math.Sin(theta / 2))
		data[i] = row
	}
	v := Build(pipeline.Window{Data: data})
	if got := v[Dim-7]; math.Abs(float64(got)-90) > 1 {
		t.Errorf("world yaw delta = %v, want ~90", got)
	}
	if math.Abs(float64(v[Dim-9])) > 1 || math.Abs(float64(v[Dim-8])) > 1 {
		t.Errorf("world roll/pitch delta = %v/%v, want ~0", v[Dim-9], v[Dim-8])
	}
}

// Euler-path excursion: yaw goes 0 -> 90 -> 0 (net 0) but excursion is 90.
func TestEulerExcursionFromQuat(t *testing.T) {
	data := make([][]float32, pipeline.WindowLen)
	for i := range data {
		half := float64(pipeline.WindowLen-1) / 2
		var theta float64
		if float64(i) < half {
			theta = (float64(i) / half) * math.Pi / 2
		} else {
			theta = (1 - (float64(i)-half)/half) * math.Pi / 2
		}
		row := make([]float32, pipeline.WindowChannels)
		row[2] = 1
		row[pipeline.ChQuat] = float32(math.Cos(theta / 2))
		row[pipeline.ChQuat+3] = float32(math.Sin(theta / 2))
		data[i] = row
	}
	v := Build(pipeline.Window{Data: data})
	if got := v[Dim-1]; math.Abs(float64(got)-90) > 1 {
		t.Errorf("euler yaw excursion = %v, want ~90", got)
	}
	if math.Abs(float64(v[Dim-7])) > 1 {
		t.Errorf("net yaw = %v, want ~0 for out-and-back", v[Dim-7])
	}
}

// World-frame linear accel: constant +90° yaw quaternion turns a body +x
// linear accel into world +y. Channel layout: each channel block is
// NSub*NStats stats in order; channel index 12 (worldY) mean is first.
func TestWorldLinearAccelFromQuat(t *testing.T) {
	data := make([][]float32, pipeline.WindowLen)
	for i := range data {
		row := make([]float32, pipeline.WindowChannels)
		row[0] = 1 // body linear accel +x (gravity zero)
		row[pipeline.ChQuat] = float32(math.Cos(math.Pi / 4))
		row[pipeline.ChQuat+3] = float32(math.Sin(math.Pi / 4))
		data[i] = row
	}
	v := Build(pipeline.Window{Data: data})
	const block = NSub * NStats
	wxMean := v[ChWorldX*block]
	wyMean := v[ChWorldY*block]
	wzMean := v[ChWorldZ*block]
	if math.Abs(float64(wxMean)) > 0.01 {
		t.Errorf("world x mean = %v, want ~0", wxMean)
	}
	if math.Abs(float64(wyMean)-1) > 0.01 {
		t.Errorf("world y mean = %v, want ~1 (body +x rotated by +90° yaw)", wyMean)
	}
	if math.Abs(float64(wzMean)) > 0.01 {
		t.Errorf("world z mean = %v, want ~0", wzMean)
	}
	// Body linear channel must be untouched: lx mean ~1.
	if got := v[ChLinX*block]; math.Abs(float64(got)-1) > 0.01 {
		t.Errorf("body lx mean = %v, want ~1", got)
	}
	// Flip-invariance: same world motion with body accel flipped (-x) and
	// quaternion yawed 180° further must give the same world channels.
	for i := range data {
		data[i][0] = -1
		data[i][pipeline.ChQuat] = float32(math.Cos(3 * math.Pi / 4))
		data[i][pipeline.ChQuat+3] = float32(math.Sin(3 * math.Pi / 4))
	}
	v2 := Build(pipeline.Window{Data: data})
	if got := v2[ChWorldY*block]; math.Abs(float64(got)-1) > 0.01 {
		t.Errorf("flipped world y mean = %v, want ~1 (same world motion)", got)
	}
}

// A pure 3 Hz sine must land in the 2-5 Hz band, not the 10-25 Hz band.
func TestSpecBandMagnitude(t *testing.T) {
	n := 300
	x := make([]float32, n)
	for i := range x {
		x[i] = float32(math.Sin(2 * math.Pi * 3 * float64(i) / 100))
	}
	inBand := specBandMagnitude(x, 2, 5)
	outBand := specBandMagnitude(x, 10, 25)
	if inBand <= 10*outBand {
		t.Errorf("3Hz: in-band %v not >> out-band %v", inBand, outBand)
	}
	if specBandMagnitude(nil, 0, 5) != 0 {
		t.Error("empty series must give 0")
	}
	// Length independence: same sine at 150 samples (1.5 s) still peaks in-band.
	y := x[:150]
	if specBandMagnitude(y, 2, 5) <= 10*specBandMagnitude(y, 10, 25) {
		t.Error("short-window 3Hz sine not dominant in 2-5 Hz band")
	}
}
