package source

import (
	"math"
	"testing"

	"gesture-visualiser/internal/imu"
)

func sixDOFSampleAtRest(timeMS uint64, accel imu.Vector3) imu.Sample {
	return imu.Sample{
		SensorTimeMs:  timeMS,
		SensorTimeSet: true,
		AccelG:        accel,
		Spatial: &imu.SpatialState{
			Orientation: &imu.Quaternion{W: 1},
			Frame:       "world",
		},
	}
}

func closeEnough(a, b, epsilon float64) bool { return math.Abs(a-b) <= epsilon }

// A single-sample acceleration spike must produce a lower peak velocity when
// linear-acceleration low-pass smoothing (rate in 1/s) is enabled.
func TestAccelerationSmoothingReducesSpikePeakVelocity(t *testing.T) {
	run := func(smoothingPerS float64) float64 {
		d := NewDeadReckoningSourceWithConfig(nil, DeadReckoningConfig{
			AccelerationSmoothingPerS: smoothingPerS,
			RestConsecutiveSamples:    1 << 30, // isolate integration; ZUPT tested elsewhere
		})
		peak := 0.0
		feed := func(i int, linearAccelX float64) {
			sample := d.Process(sixDOFSampleAtRest(uint64(i*20), imu.Vector3{X: linearAccelX / imu.StandardGravity, Z: 1}))
			if sample.Spatial != nil && sample.Spatial.Velocity != nil {
				if v := sample.Spatial.Velocity.Norm(); v > peak {
					peak = v
				}
			}
		}
		feed(0, 0)
		feed(1, 10) // one-sample spike
		for i := 2; i <= 20; i++ {
			feed(i, 0)
		}
		return peak
	}

	rawPeak := run(0)
	smoothedPeak := run(5)
	if rawPeak <= 0 || smoothedPeak <= 0 {
		t.Fatalf("peaks raw=%g smoothed=%g want both > 0", rawPeak, smoothedPeak)
	}
	if smoothedPeak >= rawPeak {
		t.Fatalf("smoothing did not reduce spike peak: raw=%g smoothed=%g", rawPeak, smoothedPeak)
	}
}

func TestDeadReckoningPerfectRestStaysAtOrigin(t *testing.T) {
	d := NewDeadReckoningSource(nil)
	for i := uint64(0); i <= 50; i++ {
		sample := d.Process(sixDOFSampleAtRest(i*20, imu.Vector3{Z: 1}))
		if sample.Spatial == nil || sample.Spatial.Position == nil || sample.Spatial.Velocity == nil {
			t.Fatalf("missing spatial output at %d", i)
		}
		if got := *sample.Spatial.Position; got.Norm() > 1e-9 {
			t.Fatalf("position drift on perfect rest: %+v", got)
		}
		if got := *sample.Spatial.Velocity; got.Norm() > 1e-9 {
			t.Fatalf("velocity drift on perfect rest: %+v", got)
		}
	}
}

func TestDeadReckoningIntegratesConstantLinearAcceleration(t *testing.T) {
	d := NewDeadReckoningSource(nil)
	const durationMS = 1000
	const acceleration = 1.0

	// World +X linear acceleration + gravity on body +Z. Perfect rest otherwise.
	aBody := imu.Vector3{X: acceleration / imu.StandardGravity, Z: 1}
	var last imu.Sample
	for tMS := uint64(0); tMS <= durationMS; tMS += 20 {
		last = d.Process(sixDOFSampleAtRest(tMS, aBody))
	}

	velocity := *last.Spatial.Velocity
	position := *last.Spatial.Position
	if !closeEnough(velocity.X, acceleration*durationMS/1000.0, 1e-6) {
		t.Fatalf("velocity %+v", velocity)
	}
	if !closeEnough(position.X, 0.5*acceleration*(durationMS/1000.0)*(durationMS/1000.0), 1e-6) {
		t.Fatalf("position %+v", position)
	}
	if math.Abs(velocity.Y) > 1e-9 || math.Abs(velocity.Z) > 1e-9 || math.Abs(position.Y) > 1e-9 || math.Abs(position.Z) > 1e-9 {
		t.Fatalf("unexpected off-axis output pos=%+v vel=%+v", position, velocity)
	}
}

// LinearAccelMs2 must be ~0 at rest (gravity removed) and track the
// integrated world acceleration during motion.
func TestLinearAccelIsZeroAtRestAndTracksMotion(t *testing.T) {
	d := NewDeadReckoningSource(nil)

	for i := uint64(0); i <= 5; i++ {
		out := d.Process(sixDOFSampleAtRest(i*20, imu.Vector3{Z: 1}))
		if out.LinearAccelMs2 == nil {
			t.Fatalf("sample %d: LinearAccelMs2 nil at rest", i)
		}
		if out.LinearAccelMs2.Norm() > 1e-9 {
			t.Fatalf("sample %d: linear accel at rest %+v want ~0", i, *out.LinearAccelMs2)
		}
	}

	// World +X linear acceleration 1 m/s² (identity orientation).
	var last imu.Sample
	for i := uint64(6); i <= 15; i++ {
		last = d.Process(sixDOFSampleAtRest(i*20, imu.Vector3{X: 1.0 / imu.StandardGravity, Z: 1}))
	}
	if last.LinearAccelMs2 == nil || !closeEnough(last.LinearAccelMs2.X, 1.0, 1e-9) {
		t.Fatalf("linear accel during motion %+v want X~1", last.LinearAccelMs2)
	}
}

// Lever arm: chip sits 12.5mm off-centre on body +X. Integration tracks the
// chip point; emitted pose must be the ring centre.
func TestLeverArmCorrectionReportsRingCentre(t *testing.T) {
	// Resting at qZ90: centre stays at origin (chip point offset cancels).
	d := NewDeadReckoningSource(nil)
	qZ90 := imu.Quaternion{W: math.Sqrt(0.5), Z: math.Sqrt(0.5)}
	restSample := func(ms uint64) imu.Sample {
		s := sixDOFSampleAtRest(ms, imu.Vector3{Z: 1}) // gravity-only, ω=0
		s.Spatial.Orientation = &qZ90
		return s
	}
	for i := uint64(0); i <= 10; i++ {
		out := d.Process(restSample(i * 20))
		if out.Spatial.Position.Norm() > 1e-9 {
			t.Fatalf("centre drifted at rest: %+v", *out.Spatial.Position)
		}
	}

	// Constant world +X linear acceleration (1 m/s²) for 1s at qZ90:
	// body accel = R^-1·(1/g, 0, 1) = (0, -1/g, 1). Centre must end at x≈0.5.
	d2 := NewDeadReckoningSource(nil)
	accelBody := imu.Vector3{Y: -1.0 / imu.StandardGravity, Z: 1}
	var last imu.Sample
	for tMS := uint64(0); tMS <= 1000; tMS += 20 {
		s := sixDOFSampleAtRest(tMS, accelBody)
		s.Spatial.Orientation = &qZ90
		last = d2.Process(s)
	}
	pos, vel := *last.Spatial.Position, *last.Spatial.Velocity
	if !closeEnough(pos.X, 0.5, 1e-6) || math.Abs(pos.Y) > 1e-9 || math.Abs(pos.Z) > 1e-9 {
		t.Fatalf("centre position %+v want (0.5,0,0)", pos)
	}
	if !closeEnough(vel.X, 1, 1e-6) || math.Abs(vel.Y) > 1e-9 || math.Abs(vel.Z) > 1e-9 {
		t.Fatalf("centre velocity %+v want (1,0,0)", vel)
	}

	// Rotation about Z at 90°/s with sensor-point velocity zero: centre
	// velocity = −ω×(R·r) ≠ 0 (chip point instant centre offset).
	d3 := NewDeadReckoningSource(nil)
	gyro := imu.Vector3{Z: 90} // °/s about body Z
	var spun imu.Sample
	for i := uint64(0); i <= 5; i++ {
		s := sixDOFSampleAtRest(i*20, imu.Vector3{Z: 1})
		s.Spatial.Orientation = &qZ90
		s.GyroDps = &gyro
		spun = d3.Process(s)
	}
	wantVelX := 0.0125 * (math.Pi / 2) // r · ω
	if got := spun.Spatial.Velocity.X; !closeEnough(got, wantVelX, 1e-6) {
		t.Fatalf("centre velocity during spin X=%g want %g (full %+v)", got, wantVelX, *spun.Spatial.Velocity)
	}
}

func TestSetPoseIntegrationFalseEmitsOrientationOnlyThreeDOF(t *testing.T) {
	d := NewDeadReckoningSource(nil)
	d.Process(sixDOFSampleAtRest(0, imu.Vector3{Z: 1}))

	d.SetPoseIntegration(false)
	if d.PoseIntegrationEnabled() {
		t.Fatal("integration still enabled")
	}

	// Even acceleration matching non-rest must not cause integration or XYZ
	// output while orientation-only mode is selected.
	out := d.Process(sixDOFSampleAtRest(20, imu.Vector3{X: 0.5, Z: 1}))
	if out.Spatial == nil || out.Spatial.Orientation == nil {
		t.Fatalf("orientation missing %+v", out.Spatial)
	}
	if out.Spatial.Position != nil {
		t.Fatalf("position emitted %+v", *out.Spatial.Position)
	}
	if out.Spatial.Velocity != nil {
		t.Fatalf("velocity emitted %+v", *out.Spatial.Velocity)
	}
	if out.AccelG.X != 0.5 {
		t.Fatalf("inertial acceleration stopped streaming %+v", out.AccelG)
	} // sanity; source output preserved

	// Re-enable restores integration output but resets pose history.
	d.SetPoseIntegration(true)
	out = d.Process(sixDOFSampleAtRest(40, imu.Vector3{Z: 1}))
	if out.Spatial.Position == nil || out.Spatial.Velocity == nil {
		t.Fatalf("re-enabled output %+v", out.Spatial)
	}
	if out.Spatial.Position.Norm() != 0 || out.Spatial.Velocity.Norm() != 0 {
		t.Fatalf("not reset %+v", out.Spatial)
	}
}

// Ramped ZUPT: once resting, velocity decays exp(-rate·dt) instead of an
// instant cut to zero, and position keeps gliding with the decaying velocity.
func TestZUPTRampDecaysVelocityGradually(t *testing.T) {
	cfg := DefaultDeadReckoningConfig()
	cfg.ZUPTRampPerS = 5
	cfg.RestConsecutiveSamples = 1
	cfg.VelocityDampingPerS = 0
	d := NewDeadReckoningSourceWithConfig(nil, cfg)

	accel := imu.Vector3{X: 2.0 / imu.StandardGravity, Z: 1} // +2 m/s² world X
	d.Process(sixDOFSampleAtRest(0, accel))
	out := d.Process(sixDOFSampleAtRest(20, accel))
	velAfterAccel := out.Spatial.Velocity.Norm()
	if velAfterAccel <= 0 {
		t.Fatalf("no velocity after acceleration phase: %+v", *out.Spatial.Velocity)
	}
	posAtRestStart := *out.Spatial.Position

	// First resting sample: velocity must decay partially, NOT snap to zero.
	out = d.Process(sixDOFSampleAtRest(40, imu.Vector3{Z: 1}))
	velRamp1 := out.Spatial.Velocity.Norm()
	if velRamp1 <= 0 || velRamp1 >= velAfterAccel {
		t.Fatalf("ramp velocity %g want (0,%g)", velRamp1, velAfterAccel)
	}

	// Sustained rest: velocity decays to ~0 and position advances during ramp.
	var last imu.Sample
	for ts := uint64(60); ts <= 2000; ts += 20 {
		last = d.Process(sixDOFSampleAtRest(ts, imu.Vector3{Z: 1}))
		if got := last.Spatial.Velocity.Norm(); got != 0 && got > velRamp1 {
			t.Fatalf("ramped velocity grew: %g > %g", got, velRamp1)
		}
	}
	if last.Spatial.Velocity.Norm() > 1e-3 {
		t.Fatalf("velocity did not settle: %+v", *last.Spatial.Velocity)
	}
	if last.Spatial.Position.X <= posAtRestStart.X {
		t.Fatalf("position did not glide during ramp: start %+v end %+v", posAtRestStart, *last.Spatial.Position)
	}

	// Runtime slider adjustment.
	d.SetZUPTRampPerS(0)
	if got := d.CalibrationStatus().ZuptRampPerS; got != 0 {
		t.Fatalf("runtime ramp=%g want 0 (instant)", got)
	}
}

// Learned steady-state band: calibration on ±0.002g jitter learns per-axis
// ±range; corrected accel inside the band counts as no movement (zeroed),
// beyond the band it integrates normally.
func TestSteadyBandFromCalibrationGatesMovement(t *testing.T) {
	cfg := DefaultDeadReckoningConfig()
	cfg.AccelerationNoiseFloorMs2 = 0
	d := NewDeadReckoningSourceWithConfig(nil, cfg)

	d.Process(sixDOFSampleAtRest(0, imu.Vector3{Z: 1}))
	d.ResetPose()
	for i := uint64(1); i <= 251; i++ {
		z := 1.002
		if i%2 == 0 {
			z = 0.998
		}
		d.Process(sixDOFSampleAtRest(i*20, imu.Vector3{Z: z}))
	}

	status := d.CalibrationStatus()
	if !status.SteadyBandSet || status.SteadyBand == nil {
		t.Fatalf("steady band missing after calibration: %+v", status)
	}
	if status.SteadyBand.Z < 0.05 || status.SteadyBand.Z > 0.12 {
		t.Fatalf("steady band Z=%g want ~0.078 (4σ of ±0.0196)", status.SteadyBand.Z)
	}

	// Inside band: +0.04 m/s² on Z (residual vs offset ~0) -> no movement.
	out := d.Process(sixDOFSampleAtRest(5040, imu.Vector3{Z: 1 + 0.04/imu.StandardGravity}))
	if out.LinearAccelMs2 == nil || out.LinearAccelMs2.Norm() != 0 {
		t.Fatalf("inside-band accel not zeroed: %+v", out.LinearAccelMs2)
	}

	// Beyond band: +0.2 m/s² -> counts as movement, emitted + integrated.
	for ts := uint64(5060); ts <= 5160; ts += 20 {
		out = d.Process(sixDOFSampleAtRest(ts, imu.Vector3{Z: 1 + 0.2/imu.StandardGravity}))
	}
	if out.LinearAccelMs2 == nil || !closeEnough(out.LinearAccelMs2.Z, 0.2, 0.02) {
		t.Fatalf("beyond-band linear accel %+v want Z~0.2", out.LinearAccelMs2)
	}
	if out.Spatial.Velocity.Z <= 0 {
		t.Fatalf("beyond-band movement did not integrate velocity: %+v", *out.Spatial.Velocity)
	}
}

func TestCalibrationStatusReportsTimerOffsetsAndThresholds(t *testing.T) {
	d := NewDeadReckoningSource(nil)
	d.Process(sixDOFSampleAtRest(0, imu.Vector3{Z: 0.986}))

	d.ResetPose()
	d.Process(sixDOFSampleAtRest(20, imu.Vector3{Z: 0.986}))

	mid := d.CalibrationStatus()
	if !mid.Active {
		t.Fatalf("mid-calibration status %+v want active", mid)
	}
	if mid.RemainingMS <= 0 || mid.RemainingMS > 5000 {
		t.Fatalf("mid remaining=%dms want (0,5000]", mid.RemainingMS)
	}
	if mid.DurationMS != 5000 || mid.Samples < 1 {
		t.Fatalf("mid duration/samples %+v", mid)
	}
	if !closeEnough(mid.MeasuredG, 0.986, 1e-9) || !closeEnough(mid.MeasuredMs2, 0.986*imu.StandardGravity, 1e-6) {
		t.Fatalf("mid measured g=%g (%g m/s²) want 0.986g", mid.MeasuredG, mid.MeasuredMs2)
	}
	if mid.RestLinearMs2 != 0.5 || mid.RestGyroDps != 5 {
		t.Fatalf("thresholds not reported: %+v", mid)
	}

	for ts := uint64(40); ts <= 10020; ts += 20 {
		d.Process(sixDOFSampleAtRest(ts, imu.Vector3{Z: 0.986}))
	}

	done := d.CalibrationStatus()
	if done.Active {
		t.Fatalf("post-calibration still active: %+v", done)
	}
	if !done.OffsetSet || done.Offset == nil {
		t.Fatalf("post-calibration offset missing: %+v", done)
	}
	wantZ := (0.986 - 1.0) * imu.StandardGravity
	if !closeEnough(done.Offset.Z, wantZ, 1e-6) {
		t.Fatalf("offset Z=%g want %g (full %+v)", done.Offset.Z, wantZ, *done.Offset)
	}
	if done.Samples < 200 {
		t.Fatalf("post-calibration samples=%d want >=200", done.Samples)
	}
	if done.RemainingMS != 0 {
		t.Fatalf("post remaining=%d want 0", done.RemainingMS)
	}
	if !closeEnough(done.MeasuredG, 0.986, 1e-9) {
		t.Fatalf("post measured g=%g want 0.986", done.MeasuredG)
	}
}

func TestDeadReckoningResetStartsFiveSecondStationaryCalibration(t *testing.T) {
	d := NewDeadReckoningSource(nil)
	d.Process(sixDOFSampleAtRest(0, imu.Vector3{Z: 1}))

	// Simulate observed ~1.4% scale + gravity-removal residual at rest while
	// stationary in current pose + orientation.
	restAcceleration := imu.Vector3{Z: 0.986}
	d.ResetPose()

	var last imu.Sample
	// Five seconds at 50 Hz + one sample, reset sample already emitted above.
	for i := uint64(1); i <= 251; i++ {
		last = d.Process(sixDOFSampleAtRest(i*20, restAcceleration))
	}

	if d.accelerationOffsetSet { /* inspected in-package */
	} else {
		t.Fatal("calibration did not complete")
	}
	if !closeEnough(d.accelerationOffsetWorld.Z, -(1.0-0.986)*imu.StandardGravity, 1e-6) {
		t.Fatalf("learned offset %+v want Z~%+.6f", d.accelerationOffsetWorld, -(1.0-0.986)*imu.StandardGravity)
	}
	if d.calibrationActive {
		t.Fatal("calibration still active")
	}

	// Next stationary sample has zero corrected residual acceleration + holds pose.
	last = d.Process(sixDOFSampleAtRest(252*20, restAcceleration))
	if last.Spatial.Position.Norm() > 1e-6 || last.Spatial.Velocity.Norm() > 1e-6 {
		t.Fatalf("post-calibration pose pos=%+v vel=%+v", *last.Spatial.Position, *last.Spatial.Velocity)
	}
}

func TestDeadReckoningResetReturnsToOriginButKeepsDetectedOrientation(t *testing.T) {
	d := NewDeadReckoningSource(nil)

	// Simple 90° Z orientation. Acceleration body frame matching gravity-up in
	// current orientation keeps perfect rest while orientation output changes.
	qZ90 := imu.Quaternion{W: math.Sqrt(0.5), Z: math.Sqrt(0.5)}
	sampleAt := func(ms uint64) imu.Sample {
		s := sixDOFSampleAtRest(ms, imu.Vector3{X: 1}) // body X points world +Y for qZ90; this test only checks orientation
		s.Spatial.Orientation = &qZ90
		return s
	}

	d.Process(sampleAt(0))
	d.Process(sampleAt(20))
	d.ResetPose()
	resetSample := d.Process(sampleAt(40))

	pos := *resetSample.Spatial.Position
	vel := *resetSample.Spatial.Velocity
	if pos.Norm() > 1e-9 || vel.Norm() > 1e-9 {
		t.Fatalf("reset pose pos=%+v vel=%+v", pos, vel)
	}

	// Orientation is NOT re-zeroed by reset: it stays faithful to detection.
	orientation := *resetSample.Spatial.Orientation
	if !closeEnough(orientation.W, qZ90.W, 1e-9) || !closeEnough(orientation.Z, qZ90.Z, 1e-9) || math.Abs(orientation.X) > 1e-9 || math.Abs(orientation.Y) > 1e-9 {
		t.Fatalf("post-reset orientation %+v want detected %+v", orientation, qZ90)
	}
	if detected, ok := d.DetectedOrientation(); !ok || !closeEnough(detected.Z, qZ90.Z, 1e-9) {
		t.Fatalf("DetectedOrientation %+v ok=%v want %+v", detected, ok, qZ90)
	}
}

func TestDeadReckoningRejectsNonFiniteAcceleration(t *testing.T) {
	d := NewDeadReckoningSource(nil)
	sample := sixDOFSampleAtRest(0, imu.Vector3{X: math.NaN(), Z: 1})
	// Acceleration is sanitized to rest. With perfect gravity on +Z after X is
	// cleared, output remains finite at origin.
	sample.AccelG.X = math.NaN()
	_ = d.Process(sample)
	sample.SensorTimeMs = 20
	sample.AccelG.X = 0
	out := d.Process(sample)
	for _, v := range []imu.Vector3{*out.Spatial.Position, *out.Spatial.Velocity} {
		if !finite(v.X) || !finite(v.Y) || !finite(v.Z) {
			t.Fatalf("non-finite output %+v", v)
		}
	}
}
