package source

import (
	"context"
	"math"
	"testing"
	"time"

	"gesture-visualiser/internal/imu"
)

func TestScenariosRegistered(t *testing.T) {
	names := ScenarioNames()
	if len(names) < 10 {
		t.Fatalf("expected a good set of scenarios, got %v", names)
	}
	if !ScenarioExists(ScenarioTour) {
		t.Fatal("tour scenario missing")
	}
	for _, want := range []string{
		"rest", "swipe_left_return", "swipe_right_return", "swipe_up", "swipe_down",
		"clench_fist", "open_hand", "shake", "wave", "push_open", "pull_catch",
		"door_open", "door_close", "tilt_roll", "tilt_pitch", "six_dof",
	} {
		if !ScenarioExists(want) {
			t.Fatalf("scenario %q missing; have %v", want, names)
		}
	}
	if ScenarioExists("nope") {
		t.Fatal("ScenarioExists false positive")
	}
}

func TestAccelAtFiniteAndBounded(t *testing.T) {
	for _, name := range ScenarioNames() {
		for i := 0; i <= 100; i++ {
			tm := float64(i) * 0.05
			v := accelAt(name, tm)
			if math.IsNaN(v.X) || math.IsNaN(v.Y) || math.IsNaN(v.Z) ||
				math.IsInf(v.X, 0) || math.IsInf(v.Y, 0) || math.IsInf(v.Z, 0) {
				t.Fatalf("scenario %q t=%f produced %+v", name, tm, v)
			}
			if v.Norm() > 8 {
				t.Fatalf("scenario %q t=%f produced implausible |a|=%.3f %+v", name, tm, v.Norm(), v)
			}
		}
	}
}

func TestRestScenarioGravity(t *testing.T) {
	v := accelAt("rest", 1.234)
	if math.Abs(v.Norm()-1) > 0.02 {
		t.Fatalf("rest magnitude %.4f want ~1", v.Norm())
	}
	if math.Abs(v.X) > 0.02 || math.Abs(v.Y) > 0.02 || math.Abs(v.Z-1) > 0.02 {
		t.Fatalf("rest vector %+v want ~(0,0,1)", v)
	}
}

func TestFingerGestureScenariosPresent(t *testing.T) {
	for _, name := range []string{"clench_fist", "open_hand", "push_open", "pull_catch", "door_open", "door_close"} {
		if !ScenarioExists(name) {
			t.Fatalf("finger-ring gesture %q missing", name)
		}
	}
}

func TestShakeScenarioOscillates(t *testing.T) {
	var minX, maxX float64
	for i := 0; i < 100; i++ {
		v := accelAt("shake", float64(i)*0.01)
		if v.X < minX {
			minX = v.X
		}
		if v.X > maxX {
			maxX = v.X
		}
	}
	if minX > -0.15 || maxX < 0.15 {
		t.Fatalf("shake X range [%.3f,%.3f], want mild oscillation", minX, maxX)
	}
}

func TestTiltKeepsUnitMagnitude(t *testing.T) {
	for _, name := range []string{"tilt_roll", "tilt_pitch"} {
		for i := 0; i < 50; i++ {
			v := accelAt(name, float64(i)*0.1)
			if math.Abs(v.Norm()-1) > 1e-9 {
				t.Fatalf("%s magnitude %.6f", name, v.Norm())
			}
		}
	}
}

func TestTourCycles(t *testing.T) {
	first := accelAt(ScenarioTour, 0.5)
	// Find a differing sample later.
	diff := false
	for i := 1; i < 50; i++ {
		v := accelAt(ScenarioTour, float64(i)*scenarioTourSlotS+0.5)
		if v != first {
			diff = true
			break
		}
	}
	if !diff {
		t.Fatal("tour does not cycle")
	}
	cur := CurrentTourScenario(scenarioTourSlotS + 0.1)
	if cur == ScenarioTour || cur == "" {
		t.Fatalf("CurrentTourScenario %q", cur)
	}
}

func TestSampleSourceStreamsAccelerometerSamples(t *testing.T) {
	src := NewSampleSource(200, "rest", "test-bmi270")
	if src.Name() != SampleSourceName {
		t.Fatalf("name %q", src.Name())
	}
	if src.DeviceID() != "test-bmi270" {
		t.Fatalf("deviceID %q", src.DeviceID())
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	out := make(chan imu.Sample, 16)
	done := make(chan error, 1)
	go func() { done <- src.Run(ctx, out) }()

	var samples []imu.Sample
	timeout := time.After(3 * time.Second)
	for len(samples) < 5 {
		select {
		case s := <-out:
			samples = append(samples, s)
		case <-timeout:
			t.Fatalf("timed out; got %d samples", len(samples))
		}
	}

	cancel()
	<-done

	for i, s := range samples {
		if s.Type != imu.SampleTypeAccel {
			t.Fatalf("type %q", s.Type)
		}
		if s.Source != SampleSourceName {
			t.Fatalf("source %q", s.Source)
		}
		if s.DeviceID != "test-bmi270" {
			t.Fatalf("deviceID %q", s.DeviceID)
		}
		if s.Scenario != "rest" {
			t.Fatalf("scenario %q", s.Scenario)
		}
		if s.Seq != uint32(i) {
			t.Fatalf("seq %d want %d", s.Seq, i)
		}
		if s.TimestampMs == 0 {
			t.Fatal("timestamp not set")
		}
		if s.SampleRateHz != 200 {
			t.Fatalf("rate %v", s.SampleRateHz)
		}
		if s.Spatial == nil || s.Spatial.Position == nil || s.Spatial.Orientation == nil || s.Spatial.Velocity == nil {
			t.Fatalf("synthetic spatial pose incomplete for rest: %+v", s.Spatial)
		}
		if math.Abs(s.MagnitudeG-s.AccelG.Norm()) > 1e-12 {
			t.Fatalf("magnitude %v vs %v", s.MagnitudeG, s.AccelG.Norm())
		}
	}
}

func TestSampleSourceSetScenario(t *testing.T) {
	src := NewSampleSource(100, "", "")
	if src.CurrentScenario() != ScenarioTour {
		t.Fatalf("default scenario %q", src.CurrentScenario())
	}
	if err := src.SetScenario("shake"); err != nil {
		t.Fatalf("SetScenario: %v", err)
	}
	if src.CurrentScenario() != "shake" {
		t.Fatalf("scenario %q", src.CurrentScenario())
	}
	if err := src.SetScenario("bogus"); err == nil {
		t.Fatal("expected error for unknown scenario")
	}
	if src.CurrentScenario() != "shake" {
		t.Fatal("failed SetScenario should not change scenario")
	}
}

func TestAllScenariosEmitTranslationAndRotation(t *testing.T) {
	for _, name := range ScenarioNames() {
		if name == ScenarioTour {
			continue
		}
		var translationSeen, rotationSeen bool
		for i := 0; i < 60; i++ {
			sp := spatialAt(name, float64(i)*0.03)
			if sp == nil || sp.Position == nil || sp.Orientation == nil || sp.Velocity == nil {
				t.Fatalf("scenario %q incomplete spatial at %d: %+v", name, i, sp)
			}
			if sp.Frame != "world" {
				t.Fatalf("scenario %q frame %q", name, sp.Frame)
			}
			p := *sp.Position
			q := *sp.Orientation
			if p.Norm() > 0.001 {
				translationSeen = true
			}
			if math.Abs(q.X) > 0.001 || math.Abs(q.Y) > 0.001 || math.Abs(q.Z) > 0.001 || math.Abs(q.W-1) > 0.001 {
				rotationSeen = true
			}
		}
		if name != "rest" && (!translationSeen || !rotationSeen) {
			t.Fatalf("scenario %q translation=%v rotation=%v", name, translationSeen, rotationSeen)
		}
	}
}

func TestLimitQuaternionRotationCapsTotalTiltWithoutInversion(t *testing.T) {
	q := imu.Quaternion{X: 1} // 180° about X
	limited := limitQuaternionRotation(q, 30*math.Pi/180)
	angle := 2 * math.Acos(clamp(limited.W, 0, 1))
	if math.Abs(angle-30*math.Pi/180) > 1e-9 {
		t.Fatalf("limited angle=%.6f want=%.6f q=%+v", angle, 30*math.Pi/180, limited)
	}
	if limited.X <= 0 || limited.W <= 0 {
		t.Fatalf("axis inverted or not shortest-path: %+v", limited)
	}
	if math.Abs(limited.Y) > 1e-9 || math.Abs(limited.Z) > 1e-9 {
		t.Fatalf("rotation axis changed: %+v", limited)
	}
}

func TestClenchArc90DegreesTwoCentimetreRadius(t *testing.T) {
	const duration = 1.4
	pos, q := clenchArc(1, duration/2, duration) // s=1 at scenario midpoint
	if pos.Y != 0 || math.Abs(pos.X-0.02) > 1e-9 || math.Abs(pos.Z-0.02) > 1e-9 {
		t.Fatalf("clench arc endpoint inside midpoint pos=%+v want X/Z ~0.02 quarter-circle", pos)
	}

	// Body X rotates onto body +Z for ~90° clench.
	rotatedX := quatMul(quatMul(q, imu.Quaternion{X: 1}), imu.Quaternion{W: q.W, X: -q.X, Y: -q.Y, Z: -q.Z})
	gotX := imu.Vector3{X: rotatedX.X, Y: rotatedX.Y, Z: rotatedX.Z}
	if math.Abs(gotX.Z-1) > 1e-9 || math.Abs(gotX.X) > 1e-9 || math.Abs(gotX.Y) > 1e-9 {
		t.Fatalf("body X rotation got %+v want +Z", gotX)
	}

	openPos, _ := clenchArc(-1, duration/2, duration)
	if openPos.X >= 0 || math.Abs(openPos.X+0.02) > 1e-9 {
		t.Fatalf("open inverse X pos %+v want mirror -X", openPos)
	}
}

func TestCurvedSwipeTotalTiltCappedNoSudden180(t *testing.T) {
	const duration = 1.4
	primary := imu.Vector3{X: -1}
	perp := imu.Vector3{Z: 1}
	var prev imu.Quaternion
	havePrev := false
	maxTotalTilt := 0.0
	maxStepAngle := 0.0
	maxStepI := 0

	for i := 0; i < 500; i++ {
		_, q := curvedSwipe(primary, perp, 0.05, 0.0035, 8*math.Pi/180, float64(i)/500*duration, duration)
		w := clamp(q.W, 0, 1)
		totalTilt := 2 * math.Acos(w)
		if totalTilt > maxTotalTilt {
			maxTotalTilt = totalTilt
		}
		if totalTilt > 40*math.Pi/180+1e-9 {
			t.Fatalf("total tilt %.3f° exceeds cap; q=%+v", totalTilt*180/math.Pi, q)
		}
		if havePrev {
			prevDot := prev.W*q.W + prev.X*q.X + prev.Y*q.Y + prev.Z*q.Z
			stepAngle := 2 * math.Acos(clamp(prevDot, -1, 1))
			if stepAngle > maxStepAngle {
				maxStepAngle = stepAngle
				maxStepI = i
			}
			// consecutive orientation check
		}
		prev = q
		havePrev = true
	}
	if maxTotalTilt < 0.05 {
		t.Fatalf("orientation no longer changes; max tilt %.3f", maxTotalTilt)
	}
	if maxStepAngle > 2*math.Pi/180 { // at 500 samples over scenario, per-sample step tiny
		t.Fatalf("orientation step angle %.3f° suggests sudden flip at i=%d", maxStepAngle*180/math.Pi, maxStepI)
	}
}

func TestCurvedSwipeArcAndModestOrientation(t *testing.T) {
	primary := imu.Vector3{X: 1}
	perp := imu.Vector3{Z: 1}
	const duration = 1.4
	const travel = 0.05
	arc := swipeSagitta(travel, 0.09)

	posMid, _ := curvedSwipe(primary, perp, travel, arc, 0, duration/2, duration)
	posQuarter, _ := curvedSwipe(primary, perp, travel, arc, 0, duration/4, duration)
	_, orientationTangentSample := curvedSwipe(primary, perp, travel, arc, 0, duration/8, duration)
	posThreeQuarter, _ := curvedSwipe(primary, perp, travel, arc, 0, 3*duration/4, duration)

	// Perpendicular component bulges + then -; primary out + return; midpoint
	// perpendicular returns while primary reaches chord. Position isn't just
	// straight primary translation.
	if posQuarter.Z <= 0 || posThreeQuarter.Z >= 0 {
		t.Fatalf("no natural perpendicular arc: quarter=%+v threeQuarter=%+v", posQuarter, posThreeQuarter)
	}
	if posMid.X <= 0 || math.Abs(posMid.Z) > 1e-9 {
		t.Fatalf("midpoint primary displacement wrong: %+v", posMid)
	}
	if posQuarter.Z-posThreeQuarter.Z < 0.005 {
		t.Fatalf("arc excursion too small: quarter=%+v threeQuarter=%+v arc=%f", posQuarter, posThreeQuarter, arc)
	}

	orientationQuarter := orientationTangentSample // name kept simple; sampled on curved segment
	qnorm := math.Sqrt(orientationQuarter.W*orientationQuarter.W + orientationQuarter.X*orientationQuarter.X + orientationQuarter.Y*orientationQuarter.Y + orientationQuarter.Z*orientationQuarter.Z)
	if math.Abs(qnorm-1) > 1e-9 {
		t.Fatalf("orientation not unit quaternion norm=%v q=%+v", qnorm, orientationQuarter)
	}
	if math.Abs(orientationQuarter.X) < 1e-6 && math.Abs(orientationQuarter.Y) < 1e-6 && math.Abs(orientationQuarter.Z) < 1e-6 {
		t.Fatal("orientation doesn't change with curved path")
	}
	if swipeSagitta(travel, 0.09) < 0.003 || swipeSagitta(travel, 0.09) > 0.008 {
		t.Fatalf("unexpected sagitta %.5f", swipeSagitta(travel, 0.09))
	}
}

func TestWaveNotCircular(t *testing.T) {
	const duration = 2.0
	var maxY float64
	var maxX float64
	for i := 0; i < 100; i++ {
		p, _ := scenarioPose("wave", float64(i)/100*duration)
		if math.Abs(p.Y) > maxY {
			maxY = math.Abs(p.Y)
		}
		if math.Abs(p.X) > maxX {
			maxX = math.Abs(p.X)
		}
	}
	if maxX < 0.05 || maxY > 1e-12 {
		t.Fatalf("wave not linear side-to-side: maxX=%.4f maxY=%.4f", maxX, maxY)
	}
}

func TestFingerGestureMotionAmplitudes(t *testing.T) {
	checks := []struct {
		name            string
		wantTranslation float64
		wantRotation    float64
	}{
		{"swipe_left_return", 0.04, 0.3},
		{"swipe_right_return", 0.04, 0.3},
		{"clench_fist", 0.01, 0.4},
		{"open_hand", 0.01, 0.4},
		{"shake", 0.014, 0.10},
		{"wave", 0.055, 0.18},
		{"push_open", 0.18, 0.4},
		{"pull_catch", 0.18, 0.4},
		{"door_open", 0.12, 0.8},
		{"door_close", 0.12, 0.8},
	}
	for _, tc := range checks {
		var maxTranslation, maxRotation float64
		for i := 0; i < 100; i++ {
			sp := spatialAt(tc.name, float64(i)*0.01)
			p := *sp.Position
			q := *sp.Orientation
			if p.Norm() > maxTranslation {
				maxTranslation = p.Norm()
			}
			rotationMag := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z)
			if rotationMag > maxRotation {
				maxRotation = rotationMag
			}
		}
		if maxTranslation < tc.wantTranslation*0.75 {
			t.Fatalf("%s translation too little: got %.4f want at least ~%.4f", tc.name, maxTranslation, tc.wantTranslation)
		}
		if maxRotation < tc.wantRotation*0.75 {
			t.Fatalf("%s rotation too little: got %.4f want at least ~%.4f", tc.name, maxRotation, tc.wantRotation)
		}
	}
}

func TestSixDofScenarioSpatial(t *testing.T) {
	if !ScenarioExists("six_dof") {
		t.Fatal("six_dof scenario missing")
	}
	if spatialAt("rest", 1) == nil {
		t.Fatal("rest scenario did not emit spatial pose")
	}

	seenPosX, seenPosY, seenPosZ := false, false, false
	seenRoll, seenPitch, seenYaw := false, false, false
	for i := 0; i < 80; i++ {
		tm := float64(i) * 0.1
		sp := spatialAt("six_dof", tm)
		if sp == nil || sp.Position == nil || sp.Orientation == nil || sp.Velocity == nil {
			t.Fatalf("six_dof spatial incomplete at t=%v: %+v", tm, sp)
		}
		if sp.Frame != "world" {
			t.Fatalf("frame %q", sp.Frame)
		}
		p := *sp.Position
		v := *sp.Velocity
		q := *sp.Orientation
		if math.Abs(p.X) > 0.33 || math.Abs(p.Y) > 0.25 || math.Abs(p.Z) > 0.19 {
			t.Fatalf("position out of expected bounds %+v", p)
		}
		for name, val := range map[string]float64{"px": p.X, "py": p.Y, "pz": p.Z, "vx": v.X, "vy": v.Y, "vz": v.Z, "qw": q.W, "qx": q.X, "qy": q.Y, "qz": q.Z} {
			if math.IsNaN(val) || math.IsInf(val, 0) {
				t.Fatalf("non-finite %s in %+v", name, sp)
			}
		}
		qnorm := math.Sqrt(q.W*q.W + q.X*q.X + q.Y*q.Y + q.Z*q.Z)
		if math.Abs(qnorm-1) > 1e-9 {
			t.Fatalf("orientation not unit quaternion norm=%v q=%+v", qnorm, q)
		}
		seenPosX = seenPosX || math.Abs(p.X) > 0.05
		seenPosY = seenPosY || math.Abs(p.Y) > 0.05
		seenPosZ = seenPosZ || math.Abs(p.Z) > 0.05
		seenRoll = seenRoll || math.Abs(q.X) > 0.05
		seenPitch = seenPitch || math.Abs(q.Y) > 0.05
		seenYaw = seenYaw || math.Abs(q.Z) > 0.05
	}
	if !seenPosX || !seenPosY || !seenPosZ || !seenRoll || !seenPitch || !seenYaw {
		t.Fatalf("not all six DOF varied: posX=%v posY=%v posZ=%v roll=%v pitch=%v yaw=%v", seenPosX, seenPosY, seenPosZ, seenRoll, seenPitch, seenYaw)
	}
}

func TestUnknownScenarioFallsBack(t *testing.T) {
	v := accelAt("definitely-not-a-scenario", 1.0)
	if math.Abs(v.Z-1) > 0.02 {
		t.Fatalf("fallback not rest: %+v", v)
	}
}

func TestScenarioLooping(t *testing.T) {
	for _, name := range ScenarioNames() {
		if name == ScenarioTour {
			continue // tour loops across slots; tested separately
		}
		var info ScenarioInfo
		for _, sc := range Scenarios() {
			if sc.Name == name {
				info = sc
				break
			}
		}
		dur := info.DurationS
		if dur <= 0 {
			continue
		}
		a := accelAt(name, 0.37)
		b := accelAt(name, 0.37+dur*3)
		if math.Abs(a.X-b.X) > 1e-6 || math.Abs(a.Y-b.Y) > 1e-6 || math.Abs(a.Z-b.Z) > 1e-6 {
			t.Fatalf("scenario %q not looping after 3 durations: %+v vs %+v", name, a, b)
		}
	}
}

func TestSampleSourceScenarioPauseRestart(t *testing.T) {
	src := NewSampleSource(100, "rest", "")
	if src.ScenarioPaused() {
		t.Fatal("scenario should start playing")
	}

	src.PauseScenario()
	if !src.ScenarioPaused() {
		t.Fatal("PauseScenario failed")
	}
	src.ResumeScenario()
	if src.ScenarioPaused() {
		t.Fatal("ResumeScenario failed")
	}
	src.SetScenarioPaused(true)
	if !src.ScenarioPaused() {
		t.Fatal("SetScenarioPaused(true) failed")
	}
	src.SetScenarioPaused(false)
	if src.ScenarioPaused() {
		t.Fatal("SetScenarioPaused(false) failed")
	}

	if !src.restartScenario.Load() {
		// Constructor doesn't request restart until SetScenario is called;
		// RestartScenario below must.
	}
	src.restartScenario.Store(false)
	src.RestartScenario()
	if !src.restartScenario.Load() {
		t.Fatal("RestartScenario did not request reset")
	}
	src.restartScenario.Store(false)
	if err := src.SetScenario("rest"); err != nil { // re-select same scenario
		t.Fatal(err)
	}
	if !src.restartScenario.Load() {
		t.Fatal("SetScenario same name did not request restart")
	}
}

func TestSampleSourceScenarioPauseHoldsPhaseAndRestartResets(t *testing.T) {
	src := NewSampleSource(100, "shake", "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan imu.Sample, 64)
	done := make(chan error, 1)
	go func() { done <- src.Run(ctx, out) }()

	readNSamples := func(n int, timeout time.Duration) []imu.Sample {
		var got []imu.Sample
		deadline := time.After(timeout)
		for len(got) < n {
			select {
			case s := <-out:
				got = append(got, s)
			case <-deadline:
				t.Fatalf("timed out reading %d samples; got %d", n, len(got))
			}
		}
		return got
	}

	// Let shake run, then pause. Consecutive paused samples hold acceleration.
	_ = readNSamples(12, 2*time.Second)
	src.PauseScenario()
	_ = readNSamples(3, 2*time.Second) // settle one in-flight sample
	paused := readNSamples(8, 2*time.Second)
	base := paused[0].AccelG
	for i, s := range paused[1:] {
		if math.Abs(s.AccelG.X-base.X) > 1e-9 || math.Abs(s.AccelG.Y-base.Y) > 1e-9 || math.Abs(s.AccelG.Z-base.Z) > 1e-9 {
			t.Fatalf("paused sample %d changed: base=%+v got=%+v", i+1, base, s.AccelG)
		}
	}

	// Restart while paused returns to scenario start; output holds phase 0.
	// Drain paused samples already queued before requesting restart.
drain:
	for {
		select {
		case <-out:
		default:
			break drain
		}
	}
	src.RestartScenario()
	expectedNoiseX := noise(0, 0.002, 101)
	expectedNoiseY := noise(0, 0.002, 202)
	expectedNoiseZ := noise(0, 0.002, 303)
	wantAccel := accelAt("shake", 0)
	wantX := wantAccel.X + expectedNoiseX
	wantY := wantAccel.Y + expectedNoiseY
	wantZ := wantAccel.Z + expectedNoiseZ

	// One in-flight pre-restart sample may already have passed the drain.
	// Read until the reset output appears.
	var restarted imu.Sample
	matched := false
	for i := 0; i < 5; i++ {
		restarted = readNSamples(1, 2*time.Second)[0]
		if math.Abs(restarted.AccelG.X-wantX) <= 1e-9 && math.Abs(restarted.AccelG.Y-wantY) <= 1e-9 && math.Abs(restarted.AccelG.Z-wantZ) <= 1e-9 {
			matched = true
			break
		}
	}
	if !matched {
		t.Fatalf("restart while paused got %+v want [%.6f %.6f %.6f]", restarted.AccelG, wantX, wantY, wantZ)
	}

	src.ResumeScenario()
	_ = readNSamples(5, 2*time.Second)
	cancel()
	<-done
}
