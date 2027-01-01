// Package imu defines the accelerometer data model shared between sources
// (BLE, sample, replay, ...) and the streaming server.
//
// Scope today: 3-axis acceleration from a Bosch BMI270 (units: g, i.e.
// multiples of standard gravity; 1 g at rest on a flat surface reads ~1.0 on
// one axis). Proper acceleration is what the sensor measures: at rest it
// reports +1 g opposing gravity on whichever axis points up, in free fall it
// reports ~0.
//
// Six-DOF rendering: web consumers render optional Spatial pose when present.
// Sample source scenario `six_dof` emits synthetic Spatial; acceleration-only
// samples omit it. Real measured-pose producer (sensor fusion + calibration +
// frame alignment) is not implemented. Consumers must treat absence of Spatial
// as acceleration-driven preview / positional data not available.
package imu

import "math"

// StandardGravity is 9.80665 m/s^2, used to convert acceleration in g to SI.
const StandardGravity = 9.80665

// Vector3 is a 3-component vector. Axis convention follows the BMI270
// datasheet: X/Y/Z are the sensor's body-frame axes. No remapping is applied;
// any mounting rotation should be applied by the MCU or configured later.
type Vector3 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// Add returns v + o.
func (v Vector3) Add(o Vector3) Vector3 {
	return Vector3{X: v.X + o.X, Y: v.Y + o.Y, Z: v.Z + o.Z}
}

// Scale returns v * s.
func (v Vector3) Scale(s float64) Vector3 {
	return Vector3{X: v.X * s, Y: v.Y * s, Z: v.Z * s}
}

// Norm returns the Euclidean magnitude.
func (v Vector3) Norm() float64 {
	return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
}

// Unit returns v normalised to length 1, or the zero vector if v has zero
// length or non-finite components.
func (v Vector3) Unit() Vector3 {
	n := v.Norm()
	if n == 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return Vector3{}
	}
	return v.Scale(1 / n)
}

// Quaternion is a rotation quaternion (w + xi + yj + zk). Reserved for future
// orientation data; nothing produces it today.
type Quaternion struct {
	W float64 `json:"w"`
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// SpatialState carries optional world-frame six-DOF pose + velocity.
//
// Rendering + protocol support are implemented. SampleSource scenario
// `six_dof` emits synthetic SpatialState. No real measured-pose source is
// implemented. When added, Position would be metres in a world frame (e.g.
// sensor fusion + GNSS, optical tracking, or on-device odometry), Velocity
// metres/second, Orientation a unit quaternion describing sensor-to-world
// rotation, and Frame the coordinate frame name (e.g. "world", "odom", "map").
// Consumers must handle nil.
type SpatialState struct {
	Position    *Vector3    `json:"position,omitempty"`
	Velocity    *Vector3    `json:"velocity,omitempty"`
	Orientation *Quaternion `json:"orientation,omitempty"`
	Frame       string      `json:"frame,omitempty"`
}

// SampleTypeAccel is the message type for accelerometer samples.
const SampleTypeAccel = "accel"

// Sample is one accelerometer reading ready for streaming.
type Sample struct {
	Type string `json:"type"` // always SampleTypeAccel

	DeviceID string `json:"deviceId"`
	Source   string `json:"source"` // "sample", "ble", ... producer name

	// Scenario names the synthetic movement for sample source output;
	// empty for live hardware.
	Scenario string `json:"scenario,omitempty"`

	Seq uint32 `json:"seq"` // per-device sequence number, wraps

	TimestampMs int64 `json:"timestampMs"` // server emit time, Unix ms

	// SensorTimeMs is the sensor-side timestamp in milliseconds when the
	// peripheral provides one (e.g. the t_ms field of an "S," frame).
	SensorTimeMs  uint64 `json:"sensorTimeMs,omitempty"`
	SensorTimeSet bool   `json:"sensorTimeSet,omitempty"`

	SampleRateHz float64 `json:"sampleRateHz,omitempty"`

	// AccelG is acceleration in g on the sensor's X/Y/Z body axes.
	AccelG Vector3 `json:"accelG"`

	// AccelMs2 is the same acceleration in m/s^2 (AccelG * StandardGravity).
	AccelMs2 Vector3 `json:"accelMs2"`

	MagnitudeG   float64 `json:"magnitudeG"`   // |AccelG|
	MagnitudeMs2 float64 `json:"magnitudeMs2"` // |AccelMs2|

	// Optional full BMI270 six-axis + gravity + orientation data. GyroDps is
	// body-frame angular rate in degrees/second. Gravity is estimated unit
	// gravity/specific-force direction in sensor body frame. TemperatureC is
	// sensor temperature. No world translation is inferred from accel+gyro.
	GyroDps      *Vector3 `json:"gyroDps,omitempty"`
	Gravity      *Vector3 `json:"gravity,omitempty"`
	TemperatureC *float64 `json:"temperatureC,omitempty"`

	// LinearAccelMs2 is world-frame linear acceleration (gravity removed,
	// calibration-corrected, smoothed as integrated) in m/s², emitted by the
	// experimental dead-reckoning backend. ~0 at rest (unlike AccelMs2, which
	// is specific force and reads ~9.8 at rest). Nil for raw sources.
	LinearAccelMs2 *Vector3 `json:"linearAccelMs2,omitempty"`

	// Spatial carries optional world-frame six-DOF pose. Synthetic `six_dof`
	// emits it; acceleration-only sources omit it. Check presence; absence
	// means acceleration-driven preview, not measured world tracking.
	Spatial *SpatialState `json:"spatial,omitempty"`
}

// NewAccelSample builds a fully-populated accelerometer Sample from accel in g.
func NewAccelSample(deviceID, source string, seq uint32, accelG Vector3, timestampMs int64) Sample {
	magG := accelG.Norm()
	magSI := magG * StandardGravity
	return Sample{
		Type:         SampleTypeAccel,
		DeviceID:     deviceID,
		Source:       source,
		Seq:          seq,
		TimestampMs:  timestampMs,
		AccelG:       accelG,
		AccelMs2:     accelG.Scale(StandardGravity),
		MagnitudeG:   magG,
		MagnitudeMs2: magSI,
	}
}
