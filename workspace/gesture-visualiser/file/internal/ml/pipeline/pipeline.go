// Package pipeline holds the shared data types that every stage of the
// gesture-trainer pipeline (ingest -> features -> model -> detect) exchanges.
package pipeline

import "sort"

// WindowLen is the fixed number of samples per gesture window (3 s @ 100 Hz).
const WindowLen = 300

// Window channel layout. Windows always carry WindowChannels columns
// (zero-filled when a source lacks a signal); stored reps written before
// gravity/quaternion ingestion have only the first 6 and are padded on load.
const (
	ChGravity      = 6 // gravity unit vector (body frame), x/y/z at 6/7/8
	ChQuat         = 9 // orientation quaternion w/x/y/z at 9..12
	WindowChannels = 13
)

// Sample is one arrived sensor frame (fw=2 "S," line or legacy verbose line).
type Sample struct {
	Seq uint32  // firmware wrap-around sequence counter
	Tms uint64  // firmware timestamp in ms
	AX  float32 // accel x, g
	AY  float32 // accel y, g
	AZ  float32 // accel z, g
	GX  float32 // gyro x, dps
	GY  float32 // gyro y, dps
	GZ  float32 // gyro z, dps
	// Firmware Madgwick gravity (unit vector, body frame) and orientation
	// quaternion (w/x/y/z, sensor-to-world). Flags distinguish a genuine
	// zero from an absent signal.
	GravX, GravY, GravZ float32
	QW, QX, QY, QZ      float32
	HasGrav             bool
	HasQuat             bool
	TempC               float32
}

// Window is a fixed-length resampled gesture window (default 300 = 3 s @ 100 Hz).
type Window struct {
	// [sampleIndex][channel]; channels: AX, AY, AZ, GX, GY, GZ,
	// gravity x/y/z (6..8), quaternion w/x/y/z (9..12).
	Data [][]float32
	T0   uint64 // ms timestamp of first sample
	T1   uint64 // ms timestamp after the last sample
	// Quality diagnostics: number of raw samples fused into the window and
	// total detected sequence gap (dropped frames) inside the span.
	RawCount int
	SeqGaps  int
}

// Baseline is the resting gravity vector and gyro zero-rate estimate.
type Baseline struct {
	AX, AY, AZ float32 // gravity in the ring coordinate frame
	GX, GY, GZ float32 // gyro bias dps
	N          int     // number of samples averaged
}

// Channels returns the number of channels kept in a Window.
func Channels() int { return WindowChannels }

// MedianF32 is a tiny helper used by resampling/gap heuristics.
func MedianF32(xs []float32) float32 {
	if len(xs) == 0 {
		return 0
	}
	c := append([]float32(nil), xs...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	return c[len(c)/2]
}
