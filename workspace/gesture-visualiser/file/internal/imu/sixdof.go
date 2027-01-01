package imu

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// FormatSixDOF names a BLE payload with acceleration + gyroscope + estimated
// gravity + orientation. Payload is one JSON object per notification.
const FormatSixDOF = "six-dof"

// SixDOF is a six-axis inertial reading + gravity + estimated orientation.
// Acceleration in g, gyroscope in degrees/second, gravity is unit vector in
// sensor body frame (resting specific-force direction), orientation is unit
// quaternion sensor→world. TemperatureC optional. World translation NOT
// included; BMI270 accel+gyro alone can't recover measured world XYZ.
type SixDOF struct {
	AccelG        Vector3
	GyroDps       Vector3
	Gravity       *Vector3
	Orientation   *Quaternion
	TemperatureC  *float64
	Seq           uint32
	SensorTimeMs  uint64
	SensorTimeSet bool
}

type vector3JSON struct {
	X *float64 `json:"x"`
	Y *float64 `json:"y"`
	Z *float64 `json:"z"`
}

func (v vector3JSON) toVector() (Vector3, bool) {
	if v.X == nil || v.Y == nil || v.Z == nil {
		return Vector3{}, false
	}
	out := Vector3{X: *v.X, Y: *v.Y, Z: *v.Z}
	if !finiteVector(out) {
		return Vector3{}, false
	}
	return out, true
}

func finiteVector(v Vector3) bool {
	return !math.IsNaN(v.X) && !math.IsInf(v.X, 0) &&
		!math.IsNaN(v.Y) && !math.IsInf(v.Y, 0) &&
		!math.IsNaN(v.Z) && !math.IsInf(v.Z, 0)
}

func vectorFromRaw(raw json.RawMessage) (Vector3, bool) {
	var obj vector3JSON
	if err := json.Unmarshal(raw, &obj); err == nil {
		if v, ok := obj.toVector(); ok {
			return v, true
		}
	}
	var arr []float64
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) >= 3 {
		v := Vector3{X: arr[0], Y: arr[1], Z: arr[2]}
		return v, finiteVector(v)
	}
	return Vector3{}, false
}

func scalarFromRaw(raw json.RawMessage) (float64, bool) {
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func uintFromRaw(raw json.RawMessage) uint64 {
	var v uint64
	if err := json.Unmarshal(raw, &v); err == nil {
		return v
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil && f > 0 {
		return uint64(f)
	}
	return 0
}

func pickRaw(obj map[string]json.RawMessage, keys ...string) (json.RawMessage, bool) {
	for _, k := range keys {
		if raw, ok := obj[k]; ok {
			return raw, true
		}
	}
	return nil, false
}

func quatFromRaw(raw json.RawMessage) (Quaternion, bool) {
	var arr []float64
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) >= 4 {
		// Firmware + protocol use [w,x,y,z].
		q := Quaternion{W: arr[0], X: arr[1], Y: arr[2], Z: arr[3]}
		return normalizeQuaternion(q)
	}
	var obj map[string]float64
	if err := json.Unmarshal(raw, &obj); err == nil {
		q := Quaternion{W: obj["w"], X: obj["x"], Y: obj["y"], Z: obj["z"]}
		// Support x,y,z,w object too.
		if _, hasW := obj["w"]; !hasW {
			if w, has := obj["qw"]; has {
				q.W = w
			}
		}
		if _, hasX := obj["x"]; !hasX {
			if x, has := obj["qx"]; has {
				q.X = x
			}
		}
		if _, hasY := obj["y"]; !hasY {
			if y, has := obj["qy"]; has {
				q.Y = y
			}
		}
		if _, hasZ := obj["z"]; !hasZ {
			if z, has := obj["qz"]; has {
				q.Z = z
			}
		}
		return normalizeQuaternion(q)
	}
	return Quaternion{}, false
}

func normalizeQuaternion(q Quaternion) (Quaternion, bool) {
	if math.IsNaN(q.W) || math.IsInf(q.W, 0) ||
		math.IsNaN(q.X) || math.IsInf(q.X, 0) ||
		math.IsNaN(q.Y) || math.IsInf(q.Y, 0) ||
		math.IsNaN(q.Z) || math.IsInf(q.Z, 0) {
		return Quaternion{}, false
	}
	norm := math.Sqrt(q.W*q.W + q.X*q.X + q.Y*q.Y + q.Z*q.Z)
	if norm < 1e-12 {
		return Quaternion{}, false
	}
	q.W /= norm
	q.X /= norm
	q.Y /= norm
	q.Z /= norm
	return q, true
}

// ParseSixDOFPayload parses the `six-dof` BLE JSON contract emitted by BMI270
// firmware. It preserves acceleration + gyroscope + gravity + orientation;
// it does NOT invent world-frame translation.
//
// Acceleration keys: acc | accel | accelG | acceleration, array/object, in g.
// Acceleration can also be bare x/y/z in g.
// Gyroscope keys: gyro | gyroDps | gyroscope, array/object, degrees/second.
// Gravity key: gravity, unit vector in sensor body frame.
// Orientation keys: quat | orientation, [w,x,y,z] or {w,x,y,z}; unit normalized.
// Temperature key: temp | temperature | temperatureC, Celsius.
// seq + t/sensorTimeMs are copied when present. units="m/s2" applies only to
// acceleration generic keys `accel`,`acceleration`; `acc`,`accelG` are in g.
func ParseSixDOFPayload(payload []byte, opts ParseOptions) (SixDOF, error) {
	_ = opts // accepted for API symmetry; six-dof firmware uses g + dps + unit gravity
	if len(payload) == 0 {
		return SixDOF{}, ErrShortPayload
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(payload, &obj); err != nil {
		return SixDOF{}, fmt.Errorf("imu: invalid six-dof JSON payload: %w", err)
	}
	if len(obj) == 0 {
		return SixDOF{}, errors.New("imu: empty six-dof payload")
	}

	var out SixDOF
	accelFound := false

	// Acceleration in g. Bare x/y/z fallback.
	if raw, ok := pickRaw(obj, "acc", "accelG"); ok {
		if v, ok := vectorFromRaw(raw); ok {
			out.AccelG = v
			accelFound = true
		}
	} else if raw, ok := pickRaw(obj, "accel", "acceleration", "a"); ok {
		if v, ok := vectorFromRaw(raw); ok {
			if opts.units() == "m/s2" {
				v = v.Scale(1.0 / StandardGravity)
			}
			out.AccelG = v
			accelFound = true
		}
	} else {
		// bare top-level x/y/z in g
		if v, ok := vectorFromRaw(mustRawJSON(payload)); ok {
			out.AccelG = v
			accelFound = true
		}
	}

	if raw, ok := pickRaw(obj, "gyro", "gyroDps", "gyroscope", "gyr"); ok {
		if v, ok := vectorFromRaw(raw); ok {
			out.GyroDps = v
		}
	}

	if raw, ok := obj["gravity"]; ok {
		if v, ok := vectorFromRaw(raw); ok {
			// Normalise unit gravity; preserve zero as invalid omitted.
			if v.Norm() > 1e-9 {
				u := v.Unit()
				out.Gravity = &u
			}
		}
	}

	if raw, ok := pickRaw(obj, "quat", "orientation", "q"); ok {
		if q, ok := quatFromRaw(raw); ok {
			out.Orientation = &q
		}
	}

	if raw, ok := pickRaw(obj, "temp", "temperature", "temperatureC"); ok {
		if t, ok := scalarFromRaw(raw); ok {
			out.TemperatureC = &t
		}
	}

	if raw, ok := pickRaw(obj, "seq", "sequence"); ok {
		out.Seq = uint32(uintFromRaw(raw))
	}
	if raw, ok := pickRaw(obj, "sensorTimeMs", "t", "t_ms", "timestampMs"); ok {
		out.SensorTimeMs = uintFromRaw(raw)
		out.SensorTimeSet = true
	}

	// Require valid acceleration; all other fields optional/reserved.
	// A truly zero acceleration vector is valid (free fall).
	if !accelFound {
		return SixDOF{}, errors.New("imu: six-dof payload missing or invalid acceleration vector")
	}

	return out, nil
}

func mustRawJSON(b []byte) json.RawMessage { return json.RawMessage(b) }

// NormaliseFormatName is small helper for CLI/config checks.
func NormaliseFormatName(format string) string { return strings.ToLower(strings.TrimSpace(format)) }
