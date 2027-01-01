package features

import (
	"math"

	"gesture-visualiser/internal/ml/pipeline"
)

// specBandMagnitude returns sqrt(sum |Xk|^2) over DFT bins in [loHz,hiHz] of
// the mean-removed series (100 Hz grid assumed; bin k = k*100/N Hz, so bands
// are window-length independent).
func specBandMagnitude(x []float32, loHz, hiHz float64) float64 {
	n := len(x)
	if n == 0 {
		return 0
	}
	kLo := int(math.Ceil(loHz * float64(n) / 100))
	kHi := int(math.Floor(hiHz * float64(n) / 100))
	if kLo < 1 {
		kLo = 1
	}
	mean := 0.0
	for _, v := range x {
		mean += float64(v)
	}
	mean /= float64(n)
	power := 0.0
	for k := kLo; k <= kHi && k < n/2; k++ {
		re, im := 0.0, 0.0
		for i, v := range x {
			phase := -2 * math.Pi * float64(k*i) / float64(n)
			d := float64(v) - mean
			re += d * math.Cos(phase)
			im += d * math.Sin(phase)
		}
		power += re*re + im*im
	}
	return math.Sqrt(power) / float64(n)
}

type quat [4]float64 // w, x, y, z

func quatMul(a, b quat) quat {
	return quat{
		a[0]*b[0] - a[1]*b[1] - a[2]*b[2] - a[3]*b[3],
		a[0]*b[1] + a[1]*b[0] + a[2]*b[3] - a[3]*b[2],
		a[0]*b[2] - a[1]*b[3] + a[2]*b[0] + a[3]*b[1],
		a[0]*b[3] + a[1]*b[2] - a[2]*b[1] + a[3]*b[0],
	}
}

// quatRotateVec rotates v by q (sensor/body -> world): v' = R(q)·v.
// Used for world-frame linear accel: the same physical swipe reads the
// same in world axes no matter how the ring is flipped on the finger,
// which body-frame channels alone cannot express.
func quatRotateVec(q quat, v [3]float64) [3]float64 {
	q = quatNorm(q)
	if q == (quat{}) {
		return v
	}
	// t = 2 * (qv x v); v' = v + w*t + qv x t
	tx := 2 * (q[2]*v[2] - q[3]*v[1])
	ty := 2 * (q[3]*v[0] - q[1]*v[2])
	tz := 2 * (q[1]*v[1] - q[2]*v[0])
	return [3]float64{
		v[0] + q[0]*tx + (q[2]*tz - q[3]*ty),
		v[1] + q[0]*ty + (q[3]*tx - q[1]*tz),
		v[2] + q[0]*tz + (q[1]*ty - q[2]*tx),
	}
}

func quatNorm(q quat) quat {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n < 1e-12 {
		return quat{}
	}
	return quat{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}

// quatWorldDelta returns the world-frame net rotation as a rotation vector
// (axis x angle, degrees) between the first and last valid quaternions:
// q1 * conj(q0) (shortest path). A rotation vector is used instead of euler
// XYZ decomposition, which is unstable near pitch excursions ~90-180°
// (flick/wave) where roll/yaw swing wildly. ok=false without usable quats.
func quatWorldDelta(data [][]float32) (roll, pitch, yaw float64, ok bool) {
	var q0, q1 quat
	found0, found1 := false, false
	for _, row := range data {
		if len(row) <= pipeline.ChQuat+3 {
			continue
		}
		q := quat{float64(row[pipeline.ChQuat]), float64(row[pipeline.ChQuat+1]), float64(row[pipeline.ChQuat+2]), float64(row[pipeline.ChQuat+3])}
		n := q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]
		if n < 0.25 { // absent (zero) or degenerate
			continue
		}
		if !found0 {
			q0 = quatNorm(q)
			found0 = true
		}
		q1 = quatNorm(q)
		found1 = true
	}
	if !found0 || !found1 {
		return 0, 0, 0, false
	}
	dq := quatMul(q1, quat{q0[0], -q0[1], -q0[2], -q0[3]})
	if dq[0] < 0 {
		dq = quat{-dq[0], -dq[1], -dq[2], -dq[3]}
	}
	// Rotation vector: axis (dq.xyz / sin(angle/2)) scaled by angle in degrees.
	angle := 2 * math.Acos(math.Max(-1, math.Min(1, dq[0])))
	s := math.Sqrt(math.Max(0, 1-dq[0]*dq[0]))
	if s < 1e-6 {
		return 0, 0, 0, true
	}
	scale := angle * (180 / math.Pi) / s
	return dq[1] * scale, dq[2] * scale, dq[3] * scale, true
}

// quatToEuler decomposes a quaternion (w,x,y,z) as XYZ euler angles, radians.
func quatToEuler(q quat) (roll, pitch, yaw float64) {
	w, x, y, z := q[0], q[1], q[2], q[3]
	roll = math.Atan2(2*(w*x+y*z), 1-2*(x*x+y*y))
	sinPitch := 2 * (w*y - z*x)
	if sinPitch > 1 {
		sinPitch = 1
	} else if sinPitch < -1 {
		sinPitch = -1
	}
	pitch = math.Asin(sinPitch)
	yaw = math.Atan2(2*(w*z+x*y), 1-2*(y*y+z*z))
	return roll, pitch, yaw
}

// quatEulerExcursion returns per-axis min-max range (degrees) of the world
// euler path over the window, unwrapped per axis so rotations through
// ±180° don't fake a huge jump. ok=false without usable quaternions.
func quatEulerExcursion(data [][]float32) ([3]float64, bool) {
	var mn, mx, prev, off [3]float64
	found := false
	for _, row := range data {
		if len(row) <= pipeline.ChQuat+3 {
			continue
		}
		q := quat{float64(row[pipeline.ChQuat]), float64(row[pipeline.ChQuat+1]), float64(row[pipeline.ChQuat+2]), float64(row[pipeline.ChQuat+3])}
		if q[0]*q[0]+q[1]*q[1]+q[2]*q[2]+q[3]*q[3] < 0.25 {
			continue
		}
		r, p, y := quatToEuler(quatNorm(q))
		raw := [3]float64{r * 180 / math.Pi, p * 180 / math.Pi, y * 180 / math.Pi}
		for a := 0; a < 3; a++ {
			if found {
				if d := raw[a] - prev[a]; d > 180 {
					off[a] -= 360
				} else if d < -180 {
					off[a] += 360
				}
			}
			v := raw[a] + off[a]
			if !found {
				mn[a], mx[a] = v, v
			} else {
				mn[a] = math.Min(mn[a], v)
				mx[a] = math.Max(mx[a], v)
			}
			prev[a] = raw[a]
		}
		found = true
	}
	if !found {
		return [3]float64{}, false
	}
	return [3]float64{mx[0] - mn[0], mx[1] - mn[1], mx[2] - mn[2]}, true
}
