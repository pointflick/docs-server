package source

import (
	"math"

	"gesture-visualiser/internal/imu"
)

type scenarioFn func(t float64) imu.Vector3

type scenarioDef struct {
	info  ScenarioInfo
	accel scenarioFn
}

// Common finger-ring gesture scenarios used by SampleSource. Acceleration is in
// g on the sensor body axes; at rest gravity contributes +1 g on +Z (device
// flat, screen up). Scenario functions receive time in seconds within one
// loop of the scenario and must be pure.
var scenarioDefs = []scenarioDef{
	{
		info: ScenarioInfo{Name: "rest", Title: "Rest / idle", Description: "Finger ring flat and stationary; gravity ~1 g; tiny noise.", DurationS: 4, Category: "rest"},
		accel: func(t float64) imu.Vector3 {
			return imu.Vector3{X: noise(t, 0.003, 11), Y: noise(t, 0.003, 22), Z: 1 + noise(t, 0.003, 33)}
		},
	},
	{
		info: ScenarioInfo{Name: "swipe_left_return", Title: "Finger swipe left + back", Description: "Swipe left, return; opposite acceleration pulses on X with gravity on Z.", DurationS: 1.4, Category: "finger swipe"},
		accel: func(t float64) imu.Vector3 {
			a := 0.85
			return imu.Vector3{
				X: -a*spike(t, 0.25, 0.055) + a*spike(t, 0.48, 0.055) + a*spike(t, 0.85, 0.055) - a*spike(t, 1.08, 0.055),
				Z: 1,
			}
		},
	},
	{
		info: ScenarioInfo{Name: "swipe_right_return", Title: "Finger swipe right + back", Description: "Swipe right, return; opposite acceleration pulses on X with gravity on Z.", DurationS: 1.4, Category: "finger swipe"},
		accel: func(t float64) imu.Vector3 {
			a := 0.85
			return imu.Vector3{
				X: a*spike(t, 0.25, 0.055) - a*spike(t, 0.48, 0.055) - a*spike(t, 0.85, 0.055) + a*spike(t, 1.08, 0.055),
				Z: 1,
			}
		},
	},
	{
		info: ScenarioInfo{Name: "swipe_up", Title: "Finger swipe up", Description: "Upward finger swipe + return; positive then negative acceleration on Z above gravity, X/Y lightly disturbed.", DurationS: 1.4, Category: "finger swipe"},
		accel: func(t float64) imu.Vector3 {
			a := 0.8
			return imu.Vector3{
				Y: 0.08 * spike(t, 0.25, 0.06),
				Z: 1 + a*spike(t, 0.25, 0.055) - a*spike(t, 0.48, 0.055) + 0.25*spike(t, 0.85, 0.06) - 0.25*spike(t, 1.08, 0.06),
			}
		},
	},
	{
		info: ScenarioInfo{Name: "swipe_down", Title: "Finger swipe down", Description: "Downward finger swipe + return; negative then positive acceleration on Z above gravity.", DurationS: 1.4, Category: "finger swipe"},
		accel: func(t float64) imu.Vector3 {
			a := 0.8
			return imu.Vector3{
				Y: -0.08 * spike(t, 0.25, 0.06),
				Z: 1 - a*spike(t, 0.25, 0.055) + a*spike(t, 0.48, 0.055) - 0.25*spike(t, 0.85, 0.06) + 0.25*spike(t, 1.08, 0.06),
			}
		},
	},
	{
		info: ScenarioInfo{Name: "clench_fist", Title: "Clench fist", Description: "~90° arc with ~2 cm radius; clench + release; matching inverse open hand. Synthetic pose, not intrinsic clench sensing.", DurationS: 1.4, Category: "hand"},
		accel: func(t float64) imu.Vector3 {
			s := spike(t, 0.55, 0.07)
			return imu.Vector3{X: 0.35 * s, Y: -0.28 * s, Z: 1 + 0.18*s}
		},
	},
	{
		info: ScenarioInfo{Name: "open_hand", Title: "Open hand", Description: "Matching reverse/inverse ~90° arc with ~2 cm radius; complements clench; synthetic pose.", DurationS: 1.4, Category: "hand"},
		accel: func(t float64) imu.Vector3 {
			s := spike(t, 0.55, 0.08)
			return imu.Vector3{X: -0.32 * s, Y: 0.24 * s, Z: 1 - 0.12*s}
		},
	},
	{
		info: ScenarioInfo{Name: "shake", Title: "Shake", Description: "Mild three-axis shaking at ~3 Hz; restrained translation + roll/pitch/yaw; gravity remains.", DurationS: 2, Category: "hand"},
		accel: func(t float64) imu.Vector3 {
			w := 2 * math.Pi * 3
			return imu.Vector3{
				X: 0.18 * math.Sin(w*t),
				Y: 0.12 * math.Sin(w*t+2*math.Pi/3),
				Z: 1 + 0.09*math.Sin(w*t+4*math.Pi/3),
			}
		},
	},
	{
		info: ScenarioInfo{Name: "wave", Title: "Wave", Description: "Side-to-side finger wave ~1.2 Hz; X + pitch/roll; no circular orbit; gravity on Z.", DurationS: 2, Category: "hand"},
		accel: func(t float64) imu.Vector3 {
			w := 2 * math.Pi * 1.2
			return imu.Vector3{X: 0.30 * math.Sin(w*t), Z: 1}
		},
	},
	{
		info: ScenarioInfo{Name: "push_open", Title: "Push + open hand (throwing)", Description: "Push acceleration, return, light release; then open-hand burst; synthetic throwing-action acceleration.", DurationS: 1.8, Category: "combined"},
		accel: func(t float64) imu.Vector3 {
			push := spike(t, 0.35, 0.07)
			back := spike(t, 0.58, 0.07)
			open := spike(t, 1.15, 0.07)
			return imu.Vector3{X: 0.9*push - 0.65*back - 0.15*open, Y: 0.08 * open, Z: 1 + 0.12*push - 0.12*back + 0.08*open}
		},
	},
	{
		info: ScenarioInfo{Name: "pull_catch", Title: "Pull + clench (catching)", Description: "Pull acceleration, return, light stop; then clench burst; synthetic catching-action acceleration.", DurationS: 1.8, Category: "combined"},
		accel: func(t float64) imu.Vector3 {
			pull := spike(t, 0.35, 0.07)
			back := spike(t, 0.58, 0.07)
			clench := spike(t, 1.15, 0.07)
			return imu.Vector3{X: -0.85*pull + 0.55*back + 0.18*clench, Y: -0.06 * clench, Z: 1 - 0.10*pull + 0.10*back + 0.14*clench}
		},
	},
	{
		info: ScenarioInfo{Name: "door_open", Title: "Open door knob", Description: "Knob rotation + pull open acceleration; synthetic door-opening sequence.", DurationS: 2.2, Category: "door knob"},
		accel: func(t float64) imu.Vector3 {
			knob := spike(t, 0.45, 0.12) + spike(t, 0.72, 0.12)
			pull := spike(t, 1.35, 0.12)
			return imu.Vector3{X: -0.55 * pull, Y: 0.35*knob - 0.1*pull, Z: 1 + 0.12*knob + 0.08*pull}
		},
	},
	{
		info: ScenarioInfo{Name: "door_close", Title: "Close door knob", Description: "Knob rotation + push closed acceleration; synthetic door-closing sequence.", DurationS: 2.2, Category: "door knob"},
		accel: func(t float64) imu.Vector3 {
			knob := spike(t, 0.45, 0.12) + spike(t, 0.72, 0.12)
			push := spike(t, 1.35, 0.12)
			return imu.Vector3{X: 0.55 * push, Y: -0.35*knob + 0.1*push, Z: 1 + 0.12*knob + 0.08*push}
		},
	},
	{
		info: ScenarioInfo{Name: "tilt_roll", Title: "Static tilt roll", Description: "Slow roll; gravity direction changes in X/Z while |a| stays ~1; accelerometer roll can be inferred at rest.", DurationS: 8, Category: "orientation"},
		accel: func(t float64) imu.Vector3 {
			angle := (35 * math.Pi / 180) * math.Sin(2*math.Pi*t/8)
			return rotY(imu.Vector3{Z: 1}, angle)
		},
	},
	{
		info: ScenarioInfo{Name: "tilt_pitch", Title: "Static pitch", Description: "Slow pitch; gravity direction changes in Y/Z while |a| stays ~1; accelerometer pitch can be inferred at rest; no gravity-only yaw.", DurationS: 8, Category: "orientation"},
		accel: func(t float64) imu.Vector3 {
			angle := (35 * math.Pi / 180) * math.Sin(2*math.Pi*t/8)
			return rotX(imu.Vector3{Z: 1}, angle)
		},
	},
	{
		info: ScenarioInfo{Name: "six_dof", Title: "Six DOF ring demo", Description: "Synthetic world-frame pose: roll/pitch/yaw + XYZ + velocity; not measured BMI270 odometry.", DurationS: 8, Category: "6dof"},
		accel: func(t float64) imu.Vector3 {
			return imu.Vector3{Z: 1}
		},
	},
}

// scenarioTourSlotS is how long "tour" dwells on each movement.
const scenarioTourSlotS = 6.0

func scenarioInfos() []ScenarioInfo {
	infos := []ScenarioInfo{{
		Name:        ScenarioTour,
		Title:       "Sample tour (all gestures)",
		Description: "Cycles through common finger-ring gestures automatically, ~6 s each. Pick a specific gesture to hold it.",
		DurationS:   scenarioTourSlotS * float64(len(scenarioDefs)),
		Category:    "tour",
	}}
	for _, d := range scenarioDefs {
		infos = append(infos, d.info)
	}
	return infos
}

// Scenarios lists selectable synthetic movements.
func Scenarios() []ScenarioInfo { return scenarioInfos() }

// ScenarioNames lists selectable scenario names.
func ScenarioNames() []string {
	var names []string
	for _, s := range scenarioInfos() {
		names = append(names, s.Name)
	}
	return names
}

// ScenarioExists reports whether name is a known scenario.
func ScenarioExists(name string) bool {
	for _, n := range ScenarioNames() {
		if n == name {
			return true
		}
	}
	return false
}

// CurrentTourScenario returns which sub-scenario "tour" is showing at time t.
func CurrentTourScenario(t float64) string {
	idx := int(t/scenarioTourSlotS) % len(scenarioDefs)
	if idx < 0 {
		idx = 0
	}
	return scenarioDefs[idx].info.Name
}

func accelAt(name string, t float64) imu.Vector3 {
	if name == ScenarioTour {
		slot := int(t / scenarioTourSlotS)
		idx := slot % len(scenarioDefs)
		if idx < 0 {
			idx = 0
		}
		innerT := t - float64(slot)*scenarioTourSlotS
		return scenarioDefs[idx].accel(innerT)
	}
	for _, d := range scenarioDefs {
		if d.info.Name == name {
			dur := d.info.DurationS
			if dur > 0 {
				t = math.Mod(t, dur)
			}
			return d.accel(t)
		}
	}
	// Unknown scenario: rest.
	for _, d := range scenarioDefs {
		if d.info.Name == "rest" {
			return d.accel(t)
		}
	}
	return imu.Vector3{Z: 1}
}

// spatialAt returns synthetic world-frame 6DOF pose + velocity for scenario
// rendering. Built-in sample scenarios emit translation + rotation; real
// BMI270 sources can emit measured `spatial`. NOT measured BMI270 odometry.
func spatialAt(name string, t float64) *imu.SpatialState {
	if name == ScenarioTour {
		slot := int(t / scenarioTourSlotS)
		idx := slot % len(scenarioDefs)
		if idx < 0 {
			idx = 0
		}
		innerT := t - float64(slot)*scenarioTourSlotS
		return spatialAt(scenarioDefs[idx].info.Name, innerT)
	}

	position, orientation := scenarioPose(name, t)
	velocity := scenarioVelocity(name, t)
	return &imu.SpatialState{
		Position:    &position,
		Velocity:    &velocity,
		Orientation: &orientation,
		Frame:       "world",
	}
}

// scenarioGyroAt derives synthetic body-frame gyro (dps) from the scenario
// orientation derivative (numeric diff, same approach as scenarioVelocity).
// Synthetic samples previously carried no gyro, so gyro-segmented consumers
// (embedded ML pipeline) never saw motion in sample mode.
func scenarioGyroAt(name string, t float64) imu.Vector3 {
	if name == ScenarioTour {
		slot := int(t / scenarioTourSlotS)
		idx := slot % len(scenarioDefs)
		if idx < 0 {
			idx = 0
		}
		innerT := t - float64(slot)*scenarioTourSlotS
		return scenarioGyroAt(scenarioDefs[idx].info.Name, innerT)
	}
	const h = 0.001
	_, q0 := scenarioPose(name, t-h)
	_, q1 := scenarioPose(name, t+h)
	// Body-frame increment dq = conj(q0) * q1.
	dq := quatMul(quatConj(q0), q1)
	if dq.W < 0 {
		dq = imu.Quaternion{W: -dq.W, X: -dq.X, Y: -dq.Y, Z: -dq.Z}
	}
	s := math.Sqrt(math.Max(0, 1-dq.W*dq.W))
	if s < 1e-9 {
		return imu.Vector3{}
	}
	angle := 2 * math.Acos(math.Max(-1, math.Min(1, dq.W)))
	scale := angle / (2 * h) / s * 180 / math.Pi // dps
	return imu.Vector3{X: dq.X * scale, Y: dq.Y * scale, Z: dq.Z * scale}
}

func quatConj(q imu.Quaternion) imu.Quaternion {
	return imu.Quaternion{W: q.W, X: -q.X, Y: -q.Y, Z: -q.Z}
}

func scenarioVelocity(name string, t float64) imu.Vector3 {
	const h = 0.001
	p0, _ := scenarioPose(name, t-h)
	p1, _ := scenarioPose(name, t+h)
	return p1.Add(p0.Scale(-1)).Scale(1 / (2 * h))
}

func scenarioPose(name string, t float64) (imu.Vector3, imu.Quaternion) {
	durationS := scenarioDuration(name)
	if durationS <= 0 {
		durationS = 1
	}
	if t > 0 {
		t = math.Mod(t, durationS)
	} else if t < 0 {
		t = 0
	}

	var pos imu.Vector3
	var roll, pitch, yaw float64

	sinHill := math.Sin(math.Pi * t / durationS) // out + back / contract + expand
	if sinHill < 0 {
		sinHill = 0
	}

	deg := func(v float64) float64 { return v * math.Pi / 180 }
	swipeTravelM := 0.05 // 5 cm chord; curved + return rather than simple translation
	swipeArcRadiusM := 0.09
	// Source anthropometry: mixed-adult wrist radius ~26 mm + adult index
	// finger ~65 mm ≈ 90 mm pivot; rounded to 0.09 m. Circular sagitta for a
	// 50 mm chord at R=90 mm has sagitta ~3.5 mm; actual rendered waveform
	// approximates natural curved out + return. Radius estimate, not per-user.
	swipeArcM := swipeSagitta(swipeTravelM, swipeArcRadiusM)
	swipeRollRad := deg(8)

	switch name {
	case "rest":
		// identity + zero translation
	case "swipe_left_return":
		p, q := curvedSwipe(imu.Vector3{X: -1}, imu.Vector3{Z: 1}, swipeTravelM, swipeArcM, swipeRollRad, t, durationS)
		return p, q
	case "swipe_right_return":
		p, q := curvedSwipe(imu.Vector3{X: 1}, imu.Vector3{Z: 1}, swipeTravelM, swipeArcM, -swipeRollRad, t, durationS)
		return p, q
	case "swipe_up":
		p, q := curvedSwipe(imu.Vector3{Z: 1}, imu.Vector3{X: 1}, swipeTravelM, swipeArcM, swipeRollRad, t, durationS)
		return p, q
	case "swipe_down":
		p, q := curvedSwipe(imu.Vector3{Z: -1}, imu.Vector3{X: 1}, swipeTravelM, swipeArcM, -swipeRollRad, t, durationS)
		return p, q
	case "clench_fist":
		p, q := clenchArc(1, t, durationS)
		return p, q
	case "open_hand":
		// Matching reverse/inverse ~90° arc with 2 cm radius; `open_hand`
		// complements clench rather than a small unrelated open burst.
		p, q := clenchArc(-1, t, durationS)
		return p, q
	case "shake":
		// Mild shake, not violent high-amplitude vibration. ~3 Hz; bounded
		// translation + roll/pitch/yaw. Rendering scale magnifies scene but
		// underlying scenario amplitudes are intentionally restrained.
		w := 2 * math.Pi * 3
		phase := w * t
		amp := 0.018
		pos.X = amp * math.Sin(phase)
		pos.Y = amp * 0.60 * math.Sin(phase+2*math.Pi/3)
		pos.Z = amp * 0.45 * math.Sin(phase+4*math.Pi/3)
		roll = deg(8) * math.Sin(phase)
		pitch = deg(7) * math.Sin(phase+math.Pi/3)
		yaw = deg(9) * math.Sin(phase+2*math.Pi/3)
	case "wave":
		// Side-to-side finger wave, NOT circular orbit. Oscillate X + matching
		// pitch/roll; no phase-shifted perpendicular Y/Z circle.
		w := 2 * math.Pi * 1.2
		phase := w * t
		pos.X = 0.07 * math.Sin(phase)
		roll = deg(18) * math.Sin(phase)
		pitch = deg(12) * math.Sin(phase)
	case "push_open": // throwing action
		split := durationS * 0.45
		if t < split {
			s := math.Sin(math.Pi * t / split)
			pos.X = 0.18 * s
			pos.Y = 0.015 * s
			pos.Z = -0.02 * s
			pitch = -deg(30) * s
			yaw = deg(35) * s
		} else {
			s := math.Sin(math.Pi * (t - split) / (durationS - split))
			pos.X = 0.18 * (1 - s*0.35) // throwing extension + recoil/open release
			pos.Y = 0.015 * (1 - s)
			pos.Z = -0.02 * (1 - s)
			roll = deg(35) * s
			pitch = -deg(30)*(1-s) + deg(35)*s
			yaw = deg(35)*(1-s) + deg(35)*s
		}
	case "pull_catch": // catching action
		split := durationS * 0.45
		if t < split {
			s := math.Sin(math.Pi * t / split)
			pos.X = -0.18 * s
			pos.Y = -0.015 * s
			pos.Z = 0.02 * s
			pitch = deg(30) * s
			yaw = -deg(35) * s
		} else {
			s := math.Sin(math.Pi * (t - split) / (durationS - split))
			pos.X = -0.18 * (1 - s*0.35)
			pos.Y = -0.015 * (1 - s)
			pos.Z = 0.02 * (1 - s)
			roll = -deg(35) * s
			pitch = deg(30)*(1-s) - deg(35)*s
			yaw = -deg(35)*(1-s) - deg(35)*s
		}
	case "door_open":
		s := sinHill
		// Knob turn + door pull; real knob radius ~4 cm + pull ~12 cm.
		pos.X = -0.12 * s
		pos.Y = 0.04 * (1 - math.Cos(math.Pi*t/durationS))
		pos.Z = 0.02 * s
		yaw = deg(90) * s
		pitch = -deg(10) * s
		roll = deg(12) * s
	case "door_close":
		s := sinHill
		pos.X = 0.12 * s
		pos.Y = -0.04 * (1 - math.Cos(math.Pi*t/durationS))
		pos.Z = -0.02 * s
		yaw = -deg(90) * s
		pitch = deg(10) * s
		roll = -deg(12) * s
	case "tilt_roll":
		angle := deg(35) * math.Sin(2*math.Pi*t/durationS)
		roll = angle
		pos.X = 0.015 * math.Sin(2*math.Pi*t/durationS)
		pos.Z = 0.008 * math.Sin(2*math.Pi*t/durationS+math.Pi/2)
	case "tilt_pitch":
		angle := deg(35) * math.Sin(2*math.Pi*t/durationS)
		pitch = angle
		pos.Y = 0.015 * math.Sin(2*math.Pi*t/durationS)
		pos.Z = 0.008 * math.Sin(2*math.Pi*t/durationS+math.Pi/2)
	case "six_dof":
		phase := 2 * math.Pi * t / durationS
		const ampX, ampY, ampZ = 0.32, 0.24, 0.18
		const phaseY, phaseZ = 0.8, 1.4
		pos = imu.Vector3{X: ampX * math.Sin(phase), Y: ampY * math.Sin(phase+phaseY), Z: ampZ * math.Sin(phase+phaseZ)}
		roll = deg(25) * math.Sin(phase)
		pitch = deg(20) * math.Sin(phase+0.5)
		yaw = deg(35) * math.Sin(phase+1.0)
	default:
		// unknown scenario: rest
	}

	orientation := quatFromEulerXYZ(roll, pitch, yaw)
	return pos, orientation
}

func scenarioDuration(name string) float64 {
	for _, d := range scenarioDefs {
		if d.info.Name == name {
			return d.info.DurationS
		}
	}
	return 1
}
func curvedSwipe(primary, perp imu.Vector3, travelM, arcAmountM, rollAmountRad, t, durationS float64) (imu.Vector3, imu.Quaternion) {
	if durationS <= 0 {
		durationS = 1
	}
	u := t / durationS
	if u > 0 {
		u = math.Mod(u, 1)
	} else {
		u = 0
	}
	theta := math.Pi * u
	pos := primary.Scale(travelM * math.Sin(theta)).Add(perp.Scale(arcAmountM * math.Sin(2*theta)))

	// Continuous curvature rotation around curved-plane normal. We don't lock
	// body X to tangent or rebuild a projected-up frame (which has singularity
	// when tangent reaches ±Z and can look like sudden dislocation). Position
	// remains curved; orientation gets modest curvature + local roll, capped.
	planeNormal := vectorCross(primary, perp).Unit()
	if planeNormal.Norm() < 1e-9 {
		planeNormal = imu.Vector3{Y: 1}
	}

	// Estimate circular sweep from chord L + sagitta h, if h>0:
	//   R = (h² + (L/2)²) / (2h);  Φ = 2 asin((L/2)/R)
	// Then bound Φ. This matches our radius-informed swipe estimate without
	// requiring runtime access to original pivot radius.
	halfChord := travelM / 2
	arcSweep := 0.0
	if arcAmountM > 1e-9 && halfChord > 1e-9 {
		radiusEstimate := (arcAmountM*arcAmountM + halfChord*halfChord) / (2 * arcAmountM)
		if radiusEstimate > halfChord {
			arcSweep = 2 * math.Asin(clamp(halfChord/radiusEstimate, 0, 1))
		}
	}
	arcSweep = clamp(arcSweep, 0, 30*math.Pi/180)

	// Curvature response: + then - around plane normal over curved out+return;
	// local roll follows primary stroke. No full tangent reorientation.
	qCurve := quatFromAxisAngle(planeNormal, arcSweep*math.Sin(2*theta))
	roll := rollAmountRad * math.Sin(theta)
	qRoll := imu.Quaternion{W: math.Cos(roll / 2), X: math.Sin(roll / 2)}
	qPre := quatMul(qCurve, qRoll)
	q := limitQuaternionRotation(qPre, 40*math.Pi/180)
	return pos, q
}

func quatFromAxisAngle(axis imu.Vector3, angle float64) imu.Quaternion {
	axis = axis.Unit()
	if axis.Norm() < 1e-9 || angle == 0 {
		return imu.Quaternion{W: 1}
	}
	s := math.Sin(angle / 2)
	return imu.Quaternion{W: math.Cos(angle / 2), X: axis.X * s, Y: axis.Y * s, Z: axis.Z * s}
}

// clenchArc renders matching ~90° clench/open arcs with ~2 cm radius.
// Clench (+1) enters quarter-circle + returns; open (-1) mirrors inverse.
// `s=sin(πu)` clench + release per period. Radius + angle are rendering
// estimates from requested scale, not per-user measured finger kinematics.
func clenchArc(direction, t, durationS float64) (imu.Vector3, imu.Quaternion) {
	if durationS <= 0 {
		durationS = 1
	}
	u := t / durationS
	if u > 0 {
		u = math.Mod(u, 1)
	} else {
		u = 0
	}
	s := math.Sin(math.Pi * u)
	const clenchRadiusM = 0.02
	const clenchAngleRad = math.Pi / 2
	theta := direction * clenchAngleRad * s

	pos := imu.Vector3{
		X: clenchRadiusM * math.Sin(theta),
		Z: clenchRadiusM * (1 - math.Cos(theta)),
	}
	// Position in XZ; rotation around -Y maps body X toward +Z for clench.
	q := quatFromAxisAngle(imu.Vector3{Y: 1}, -theta)
	return pos, q
}

func swipeSagitta(chordM, radiusM float64) float64 {
	if radiusM <= chordM/2 || chordM <= 0 {
		return chordM / 2
	}
	return radiusM - math.Sqrt(radiusM*radiusM-(chordM/2)*(chordM/2))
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

func vectorCross(a, b imu.Vector3) imu.Vector3 {
	return imu.Vector3{X: a.Y*b.Z - a.Z*b.Y, Y: a.Z*b.X - a.X*b.Z, Z: a.X*b.Y - a.Y*b.X}
}

func quatMul(a, b imu.Quaternion) imu.Quaternion {
	return imu.Quaternion{
		W: a.W*b.W - a.X*b.X - a.Y*b.Y - a.Z*b.Z,
		X: a.W*b.X + a.X*b.W + a.Y*b.Z - a.Z*b.Y,
		Y: a.W*b.Y - a.X*b.Z + a.Y*b.W + a.Z*b.X,
		Z: a.W*b.Z + a.X*b.Y - a.Y*b.X + a.Z*b.W,
	}
}

// limitQuaternionRotation reduces rotation angle about the SAME axis to
// maxAngleRad; preserves shortest-path canonical quaternion; no orientation
// inversion. Used to avoid sudden ~180° ring flips in rendered arc gestures.
func limitQuaternionRotation(q imu.Quaternion, maxAngleRad float64) imu.Quaternion {
	if maxAngleRad <= 0 {
		return imu.Quaternion{W: 1}
	}
	if q.W < 0 {
		q.W, q.X, q.Y, q.Z = -q.W, -q.X, -q.Y, -q.Z
	}
	w := clamp(q.W, 0, 1)
	angle := 2 * math.Acos(w)
	if angle <= maxAngleRad || angle < 1e-9 {
		return q
	}
	sinOriginal := math.Sqrt(1 - w*w)
	if sinOriginal < 1e-9 {
		return imu.Quaternion{W: 1}
	}
	scale := math.Sin(maxAngleRad/2) / sinOriginal
	out := imu.Quaternion{
		W: math.Cos(maxAngleRad / 2),
		X: q.X * scale,
		Y: q.Y * scale,
		Z: q.Z * scale,
	}
	norm := math.Sqrt(out.W*out.W + out.X*out.X + out.Y*out.Y + out.Z*out.Z)
	if norm < 1e-9 {
		return imu.Quaternion{W: 1}
	}
	out.W /= norm
	out.X /= norm
	out.Y /= norm
	out.Z /= norm
	return out
}

// quatFromEulerXYZ builds a unit quaternion matching Three.js Euler XYZ:
// intrinsic/body-frame roll(X) -> pitch(Y) -> yaw(Z), angles in radians.
func quatFromEulerXYZ(roll, pitch, yaw float64) imu.Quaternion {
	s1, c1 := math.Sin(roll/2), math.Cos(roll/2)
	s2, c2 := math.Sin(pitch/2), math.Cos(pitch/2)
	s3, c3 := math.Sin(yaw/2), math.Cos(yaw/2)
	return imu.Quaternion{
		X: s1*c2*c3 + c1*s2*s3,
		Y: c1*s2*c3 - s1*c2*s3,
		Z: c1*c2*s3 + s1*s2*c3,
		W: c1*c2*c3 - s1*s2*s3,
	}
}

func rotX(v imu.Vector3, angle float64) imu.Vector3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return imu.Vector3{X: v.X, Y: c*v.Y - s*v.Z, Z: s*v.Y + c*v.Z}
}

func rotY(v imu.Vector3, angle float64) imu.Vector3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return imu.Vector3{X: c*v.X + s*v.Z, Y: v.Y, Z: -s*v.X + c*v.Z}
}

// noise returns tiny deterministic pseudo-noise in [-amp, amp].
func noise(t, amp, phase float64) float64 {
	v := 0.5*math.Sin(2*math.Pi*13.7*t+phase) + 0.5*math.Sin(2*math.Pi*7.3*t+2*phase)
	return amp * v / math.Sqrt2
}

// spike returns a smooth transient pulse centred at t0 with width sigma,
// normalised so its peak is 1.
func spike(t, t0, sigma float64) float64 {
	d := (t - t0) / sigma
	// Single lobe of a sinc-like pulse; sharp tap shape.
	if t < t0-4*sigma || t > t0+4*sigma {
		return 0
	}
	return math.Exp(-d * d / 2)
}
