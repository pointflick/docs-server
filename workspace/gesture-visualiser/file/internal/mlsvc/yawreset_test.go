package mlsvc

import (
	"math"
	"testing"

	"gesture-visualiser/internal/imu"
	"gesture-visualiser/internal/ml/features"
)

// ResetYaw (armed by the Calibrate flow) must discard the pre-click still
// run, capture heading from the first post-click still run (>=50 samples),
// tolerate motion while the user is still settling, and abort when a
// started still run is interrupted by motion.
func TestResetYawCapture(t *testing.T) {
	s := New(t.TempDir())
	defer s.Close()
	am := &features.AxisModel{Classes: []string{"up", "down"}, TwistVersion: features.AxisTwistVersion}
	s.axisModel = am
	s.Det.SetAxisModel(am)

	tms := int64(0)
	feed := func(yawDeg, gyro float64) {
		tms += 10
		th := yawDeg * math.Pi / 180
		g := gyro * 100 / 100 // dps directly
		_ = g
		s.OnSample(imu.Sample{
			TimestampMs: tms,
			AccelG:      imu.Vector3{Z: 1},
			GyroDps:     &imu.Vector3{Y: gyro},
			Gravity:     &imu.Vector3{Z: 1},
			Spatial: &imu.SpatialState{
				Orientation: &imu.Quaternion{W: math.Cos(th / 2), Z: math.Sin(th / 2)},
			},
		})
	}

	// Pre-click still run at yaw 0 (must be discarded by ResetYaw).
	for i := 0; i < 40; i++ {
		feed(0, 0)
	}
	if err := s.ResetYaw(); err != nil {
		t.Fatalf("ResetYaw: %v", err)
	}
	if s.yawCaptureState != "capturing" {
		t.Fatalf("state after ResetYaw = %q, want capturing", s.yawCaptureState)
	}

	// Motion while settling (no still run started yet) must NOT abort.
	feed(0, 120)
	if s.yawCaptureState != "capturing" {
		t.Fatalf("motion while settling aborted capture: %q", s.yawCaptureState)
	}

	// Post-click still run at yaw 60deg: 49 samples still capturing, 50th done.
	// HeadingOfQuat measures body-Y from canonical X: 90deg at yaw 0, so
	// the captured delta vs HeadRef=0 is 90+60=150deg (the meaningful
	// invariant is the +60 shift between the pre-click run and capture).
	for i := 0; i < 49; i++ {
		feed(60, 0)
	}
	if s.yawCaptureState != "capturing" {
		t.Fatalf("state after 49 still samples = %q, want capturing", s.yawCaptureState)
	}
	feed(60, 0)
	if s.yawCaptureState != "done" {
		t.Fatalf("state after 50 still samples = %q, want done", s.yawCaptureState)
	}
	gotDeg := s.yawCaptureDelta * 180 / math.Pi
	if math.Abs(gotDeg-150) > 2 {
		t.Fatalf("captured delta = %.1f deg, want ~150 (90 + yaw60)", gotDeg)
	}
	if math.Abs(s.bootTwistDelta-150*math.Pi/180) > 2*math.Pi/180 {
		t.Fatalf("applied twist delta = %.1f deg, want ~150", s.bootTwistDelta*180/math.Pi)
	}

	// Interrupted still run aborts the capture.
	if err := s.ResetYaw(); err != nil {
		t.Fatalf("ResetYaw 2: %v", err)
	}
	for i := 0; i < 10; i++ {
		feed(60, 0)
	}
	feed(60, 120)
	if s.yawCaptureState != "failed" {
		t.Fatalf("state after interrupted still run = %q, want failed", s.yawCaptureState)
	}
	if s.yawCapture {
		t.Fatal("yawCapture still armed after failure")
	}
}
