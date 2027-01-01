package source

import (
	"context"
	"math"
	"sync"
	"time"

	"gesture-visualiser/internal/imu"
)

// DeadReckoningConfig controls conservative test-visualisation stabilisation.
// Zero disables optional noise floors + damping + velocity cap. These are
// rendering/test filters, not accuracy guarantees. Existing ZUPT + reset remain.
type DeadReckoningConfig struct {
	AccelerationNoiseFloorMs2 float64 // residual acceleration deadband; m/s²
	AccelerationSmoothingPerS float64 // first-order low-pass rate on linear acceleration; 1/s; 0=off
	VelocityNoiseFloorMps     float64 // output velocity + position-stop threshold; m/s
	VelocityDampingPerS       float64 // exponential velocity damping; 1/s
	ZUPTRampPerS              float64 // ZUPT velocity decay rate once resting; 1/s; 0=instant stop
	MaxVelocityMps            float64 // optional velocity clamp; m/s; 0=off

	RestAccelerationToleranceG float64 // |a_measured|−1g tolerance
	RestLinearAccelerationMs2  float64 // post-gravity acceleration rest threshold
	RestGyroToleranceDps       float64 // gyroscope rest threshold
	RestConsecutiveSamples     int     // samples before ZUPT

	// LeverArmBody is the BMI270 chip centre in sensor body frame, metres.
	// Integration tracks the chip point; emitted position/velocity are
	// corrected to the ring centre: p_centre = p_chip − R(q)·r,
	// v_centre = v_chip − ω_world×(R(q)·r). Zero vector = chip at centre.
	LeverArmBody imu.Vector3

	CalibrationDurationMS uint64 // reset stationary calibration; default 5000
}

func DefaultDeadReckoningConfig() DeadReckoningConfig {
	return DeadReckoningConfig{
		RestAccelerationToleranceG: 0.05,
		RestLinearAccelerationMs2:  0.5,
		RestGyroToleranceDps:       5.0,
		RestConsecutiveSamples:     10,
		ZUPTRampPerS:               3,
		// Matches the marked chip rectangle in web/ring.js (12.5mm on +X).
		LeverArmBody:          imu.Vector3{X: 0.0125},
		CalibrationDurationMS: 5000,
	}
}

// DeadReckoningSource wraps a six-DOF source with EXPERIMENTAL acceleration
// integration. It emits uncalibrated world-frame spatial.position + velocity.
// Acceleration bias + gravity/orientation errors cause unbounded drift; reset
// returns rendered pose + integrator to zero (orientation passes through as detected).
// ResetPose starts a stationary 5 s acceleration calibration + restores origin.
// No BMI270 firmware change is required. Position is relative to last ResetPose,
// not absolute measured XYZ. Existing orientation is preserved but reset
// relative to orientation at reset.
type DeadReckoningSource struct {
	inner Source
	cfg   DeadReckoningConfig

	mu sync.Mutex

	position imu.Vector3
	velocity imu.Vector3

	integrationEnabled bool

	lastLinearAccel  imu.Vector3
	smoothedAccel    imu.Vector3
	smoothedAccelSet bool
	lastSampleMS     uint64
	haveLast         bool

	// Simple stationary detector + ZUPT for test visualisation. No external
	// reference; position already accumulated before resting isn't corrected.
	restConsecutive int
	resting         bool

	// On ResetPose, collect 5 s stationary samples. We estimate + subtract
	// residual LINEAR acceleration in current world + orientation; this isn't
	// full per-axis accelerometer + scale calibration across all six faces.
	calibrationActive       bool
	calibrationStarted      bool
	calibrationStartedMS    uint64
	calibrationSum          imu.Vector3
	calibrationCount        int
	calibrationSamples      int     // samples considered resting during calibration
	calibrationMagSum       float64 // Σ|accelG| during calibration → measured g
	accelerationOffsetWorld imu.Vector3
	accelerationOffsetSet   bool

	calibrationSumSq  imu.Vector3 // Σ per-axis aLinearRaw² → steady-state stddev
	calibrationMin    imu.Vector3 // per-axis min during calibration
	calibrationMax    imu.Vector3 // per-axis max during calibration
	steadyBand        imu.Vector3 // learned per-axis ±half-width (m/s²); inside = no movement
	steadyBandSet     bool
	lastSteadyBand    imu.Vector3
	lastSteadyBandSet bool

	// Last completed calibration, retained for status display after completion.
	lastCalibrationOffset      imu.Vector3
	lastCalibrationOffsetSet   bool
	lastCalibrationSamples     int
	lastCalibrationRestSamples int
	lastCalibrationDurationMS  uint64
	lastCalibrationMeasuredG   float64 // mean |accel| in g during calibration

	rawOrientation     imu.Quaternion
	haveRawOrientation bool
	orientationOffset  imu.Quaternion
}

func NewDeadReckoningSource(inner Source) *DeadReckoningSource {
	return NewDeadReckoningSourceWithConfig(inner, DefaultDeadReckoningConfig())
}

func NewDeadReckoningSourceWithConfig(inner Source, cfg DeadReckoningConfig) *DeadReckoningSource {
	if cfg.AccelerationNoiseFloorMs2 < 0 {
		cfg.AccelerationNoiseFloorMs2 = 0
	}
	if cfg.VelocityNoiseFloorMps < 0 {
		cfg.VelocityNoiseFloorMps = 0
	}
	if cfg.VelocityDampingPerS < 0 {
		cfg.VelocityDampingPerS = 0
	}
	if cfg.MaxVelocityMps < 0 {
		cfg.MaxVelocityMps = 0
	}
	if cfg.RestAccelerationToleranceG < 0 {
		cfg.RestAccelerationToleranceG = 0
	}
	if cfg.RestLinearAccelerationMs2 < 0 {
		cfg.RestLinearAccelerationMs2 = 0
	}
	if cfg.RestGyroToleranceDps < 0 {
		cfg.RestGyroToleranceDps = 0
	}

	if cfg.RestConsecutiveSamples <= 0 {
		cfg.RestConsecutiveSamples = DefaultDeadReckoningConfig().RestConsecutiveSamples
	}
	if cfg.CalibrationDurationMS == 0 {
		cfg.CalibrationDurationMS = 5000
	}
	return &DeadReckoningSource{inner: inner, cfg: cfg, orientationOffset: imu.Quaternion{W: 1}, integrationEnabled: true}
}

func (d *DeadReckoningSource) Name() string     { return d.inner.Name() }
func (d *DeadReckoningSource) DeviceID() string { return d.inner.DeviceID() }

func (d *DeadReckoningSource) FirmwareStatus() FirmwareSensorStatus {
	if inner, ok := d.inner.(interface{ FirmwareStatus() FirmwareSensorStatus }); ok {
		return inner.FirmwareStatus()
	}
	return FirmwareSensorStatus{}
}

func (d *DeadReckoningSource) PeripheralName() string {
	if inner, ok := d.inner.(interface{ PeripheralName() string }); ok {
		return inner.PeripheralName()
	}
	return ""
}

func (d *DeadReckoningSource) PeripheralAddress() string {
	if inner, ok := d.inner.(interface{ PeripheralAddress() string }); ok {
		return inner.PeripheralAddress()
	}
	return ""
}

func (d *DeadReckoningSource) RequestReconnect() bool {
	if inner, ok := d.inner.(interface{ RequestReconnect() bool }); ok {
		return inner.RequestReconnect()
	}
	return false
}

func (d *DeadReckoningSource) ConnectionStatus() BLEConnectionStatus {
	if inner, ok := d.inner.(interface{ ConnectionStatus() BLEConnectionStatus }); ok {
		return inner.ConnectionStatus()
	}
	return BLEConnectionStatus{State: "not_applicable", LastSampleAgeMS: -1, LastSampleAge: -1}
}

func (d *DeadReckoningSource) CalibrationDurationMS() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cfg.CalibrationDurationMS == 0 {
		return 5000
	}
	return d.cfg.CalibrationDurationMS
}

// SetZUPTRampPerS adjusts ZUPT velocity decay rate at runtime (webapp slider).
// 0 = instant stop (legacy); >0 = exponential decay v·exp(-rate·dt) once resting.
func (d *DeadReckoningSource) SetZUPTRampPerS(perSec float64) {
	if perSec < 0 || math.IsNaN(perSec) || math.IsInf(perSec, 0) {
		perSec = 0
	}
	d.mu.Lock()
	d.cfg.ZUPTRampPerS = perSec
	d.mu.Unlock()
}

func (d *DeadReckoningSource) PoseIntegrationEnabled() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.integrationEnabled
}

// SetPoseIntegration toggles experimental acceleration integration. When false,
// only orientation + inertial inputs are emitted; position + velocity are
// omitted, acceleration isn't read for integration, + XYZ rendering stays at
// origin. Orientation + gravity + acceleration + gyroscope streaming continue.
func (d *DeadReckoningSource) SetPoseIntegration(enabled bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.integrationEnabled = enabled
	d.orientationOffset = imu.Quaternion{W: 1} // orientation stays faithful to detection
	d.steadyBandSet = false                    // relearned on next completed calibration
	d.position = imu.Vector3{}
	d.velocity = imu.Vector3{}
	d.lastLinearAccel = imu.Vector3{}
	d.smoothedAccel = imu.Vector3{}
	d.smoothedAccelSet = false
	d.lastSampleMS = 0
	d.haveLast = false
	d.restConsecutive = 0
	d.resting = false
	if !enabled {
		d.calibrationActive = false
		d.calibrationStarted = false
		d.calibrationSum = imu.Vector3{}
		d.calibrationSumSq = imu.Vector3{}
		d.calibrationMin = imu.Vector3{}
		d.calibrationMax = imu.Vector3{}
		d.calibrationMagSum = 0
		d.calibrationCount = 0
		d.calibrationSamples = 0
	}
}

// ResetPose resets position + velocity to origin + zero velocity and restarts
// dt + clears acceleration history. Orientation is NOT re-zeroed: output stays
// faithful to the sensor-detected orientation (offset cleared to identity).
// It does NOT reset BMI270 accelerometer/gyroscope calibration or absolute
// heading. Web rendering reset should also clear local rendered pose + trail.
func (d *DeadReckoningSource) ResetPose() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.position = imu.Vector3{}
	d.velocity = imu.Vector3{}
	d.lastLinearAccel = imu.Vector3{}
	d.smoothedAccel = imu.Vector3{}
	d.smoothedAccelSet = false
	d.lastSampleMS = 0
	d.haveLast = false
	d.restConsecutive = 0
	d.resting = false

	// Restore origin + start stationary calibration. Keep device still in
	// current pose/orientation for CalibrationDurationMS (default 5 s).
	// In orientation-only mode no acceleration integration/calibration runs.
	d.calibrationActive = d.integrationEnabled
	d.calibrationStarted = false
	d.calibrationStartedMS = 0
	d.calibrationSum = imu.Vector3{}
	d.calibrationSumSq = imu.Vector3{}
	d.calibrationMin = imu.Vector3{}
	d.calibrationMax = imu.Vector3{}
	d.calibrationMagSum = 0
	d.calibrationCount = 0
	d.calibrationSamples = 0
	d.accelerationOffsetWorld = imu.Vector3{}
	d.accelerationOffsetSet = false
	d.steadyBandSet = false // relearned when this calibration completes

	// Orientation stays faithful to detection: identity offset means the
	// emitted orientation is exactly the sensor's current quaternion.
	d.orientationOffset = imu.Quaternion{W: 1}
}

// DetectedOrientation returns the most recent sensor-detected orientation,
// unaffected by pose resets. ok=false before the first sample.
func (d *DeadReckoningSource) DetectedOrientation() (imu.Quaternion, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.haveRawOrientation {
		return imu.Quaternion{W: 1}, false
	}
	return normalizedQuaternion(d.rawOrientation), true
}

// CalibrationStatus reports the 5s stationary calibration timer + learned
// removal factors (per-axis residual acceleration offset subtracted from
// future samples) + the damped-movement thresholds in effect.
type CalibrationStatus struct {
	Active      bool         `json:"active"`
	ElapsedMS   int64        `json:"elapsedMs"`
	RemainingMS int64        `json:"remainingMs"`
	DurationMS  uint64       `json:"durationMs"`
	Offset      *imu.Vector3 `json:"offset,omitempty"` // m/s² per axis subtracted from future accel
	OffsetSet   bool         `json:"offsetSet"`
	Samples     int          `json:"samples"`
	RestSamples int          `json:"restSamples"`
	MeasuredG   float64      `json:"measuredG"`   // mean |accel| during calibration, in g
	MeasuredMs2 float64      `json:"measuredMs2"` // same, in m/s²
	// SteadyBand is the learned per-axis ±half-width (m/s²): corrected accel
	// inside it on all axes counts as no movement. Nil until calibration completes.
	SteadyBand    *imu.Vector3 `json:"steadyBand,omitempty"`
	SteadyBandSet bool         `json:"steadyBandSet"`
	ZuptRampPerS  float64      `json:"zuptRampPerS"`

	// Thresholds in effect while calibrated (movement below these is damped).
	RestAccelToleranceG   float64 `json:"restAccelToleranceG"`
	RestLinearMs2         float64 `json:"restLinearMs2"`
	RestGyroDps           float64 `json:"restGyroDps"`
	AccelNoiseFloorMs2    float64 `json:"accelNoiseFloorMs2"`
	VelocityNoiseFloorMps float64 `json:"velocityNoiseFloorMps"`
	VelocityDampingPerS   float64 `json:"velocityDampingPerS"`
	AccelSmoothingPerS    float64 `json:"accelSmoothingPerS"`
}

func (d *DeadReckoningSource) CalibrationStatus() CalibrationStatus {
	d.mu.Lock()
	defer d.mu.Unlock()

	duration := d.cfg.CalibrationDurationMS
	if duration == 0 {
		duration = 5000
	}

	var elapsedMS int64
	if d.calibrationActive && d.calibrationStarted && d.lastSampleMS > d.calibrationStartedMS {
		elapsedMS = int64(d.lastSampleMS - d.calibrationStartedMS)
	}
	remainingMS := int64(duration) - elapsedMS
	if remainingMS < 0 {
		remainingMS = 0
	}
	if !d.calibrationActive {
		elapsedMS = int64(duration)
		remainingMS = 0
		if d.lastCalibrationDurationMS > 0 {
			elapsedMS = int64(d.lastCalibrationDurationMS)
		}
	}

	var offset *imu.Vector3
	offsetSet := false
	samples := d.lastCalibrationSamples
	restSamples := d.lastCalibrationRestSamples
	switch {
	case d.accelerationOffsetSet:
		o := d.accelerationOffsetWorld
		offset, offsetSet = &o, true
		if d.calibrationActive {
			samples, restSamples = d.calibrationCount, d.calibrationSamples
		}
	case d.calibrationActive && d.calibrationCount > 0:
		o := d.calibrationSum.Scale(1.0 / float64(d.calibrationCount))
		offset, offsetSet = &o, true
		samples, restSamples = d.calibrationCount, d.calibrationSamples
	case d.lastCalibrationOffsetSet:
		o := d.lastCalibrationOffset
		offset, offsetSet = &o, true
	}

	measuredG := d.lastCalibrationMeasuredG
	if d.calibrationActive && d.calibrationCount > 0 {
		measuredG = d.calibrationMagSum / float64(d.calibrationCount)
	}

	var steadyBand *imu.Vector3
	steadyBandSet := false
	switch {
	case d.steadyBandSet:
		b := d.steadyBand
		steadyBand, steadyBandSet = &b, true
	case d.lastSteadyBandSet:
		b := d.lastSteadyBand
		steadyBand, steadyBandSet = &b, true
	}

	return CalibrationStatus{
		MeasuredG:             measuredG,
		MeasuredMs2:           measuredG * imu.StandardGravity,
		Active:                d.calibrationActive,
		ElapsedMS:             elapsedMS,
		RemainingMS:           remainingMS,
		DurationMS:            duration,
		Offset:                offset,
		OffsetSet:             offsetSet,
		Samples:               samples,
		RestSamples:           restSamples,
		RestAccelToleranceG:   d.cfg.RestAccelerationToleranceG,
		RestLinearMs2:         d.cfg.RestLinearAccelerationMs2,
		RestGyroDps:           d.cfg.RestGyroToleranceDps,
		AccelNoiseFloorMs2:    d.cfg.AccelerationNoiseFloorMs2,
		VelocityNoiseFloorMps: d.cfg.VelocityNoiseFloorMps,
		VelocityDampingPerS:   d.cfg.VelocityDampingPerS,
		AccelSmoothingPerS:    d.cfg.AccelerationSmoothingPerS,
		SteadyBand:            steadyBand,
		SteadyBandSet:         steadyBandSet,
		ZuptRampPerS:          d.cfg.ZUPTRampPerS,
	}
}

func (d *DeadReckoningSource) Run(ctx context.Context, out chan<- imu.Sample) error {
	innerSamples := make(chan imu.Sample, 256)
	innerErr := make(chan error, 1)

	go func() { innerErr <- d.inner.Run(ctx, innerSamples) }()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case sample := <-innerSamples:
			processed := d.Process(sample)
			select {
			case out <- processed:
			case <-ctx.Done():
				return ctx.Err()
			}
		case err := <-innerErr:
			return err
		}
	}
}

// Process converts one accel+gyroscope sample into acceleration-integrated
// spatial output. Exported to simplify testing; production callers use Run.
func (d *DeadReckoningSource) Process(sample imu.Sample) imu.Sample {
	d.mu.Lock()
	defer d.mu.Unlock()

	rawOrientation := imu.Quaternion{W: 1}
	if sample.Spatial != nil && sample.Spatial.Orientation != nil {
		rawOrientation = normalizedQuaternion(*sample.Spatial.Orientation)
	}
	d.rawOrientation = rawOrientation
	d.haveRawOrientation = true

	if !d.integrationEnabled {
		// Orientation-only / 3DOF. Don't read acceleration for integration,
		// don't integrate + don't emit XYZ translation + velocity. All inertial
		// + gravity + orientation fields continue streaming.
		d.attachSpatial(&sample, rawOrientation)
		return sample
	}

	accelG := finiteVector(sample.AccelG)
	// BMI270 measures specific force. At rest, acceleration in world frame
	// equals gravity-up [0,0,1]. Remove gravity-up + rotate body→world.
	aMeasuredWorldG := quaternionRotate(rawOrientation, accelG)
	aLinearRaw := imu.Vector3{
		X: aMeasuredWorldG.X * imu.StandardGravity,
		Y: aMeasuredWorldG.Y * imu.StandardGravity,
		Z: (aMeasuredWorldG.Z - 1.0) * imu.StandardGravity,
	}
	aLinearRaw = finiteVector(aLinearRaw)

	currentMS := sampleTimestampMS(sample)
	gyroMagnitude := 0.0
	if sample.GyroDps != nil {
		gyroMagnitude = sample.GyroDps.Norm()
	}

	restCandidate := math.Abs(accelG.Norm()-1.0) < d.cfg.RestAccelerationToleranceG &&
		aLinearRaw.Norm() < d.cfg.RestLinearAccelerationMs2 &&
		gyroMagnitude < d.cfg.RestGyroToleranceDps

	// ResetPose calibration: hold pose + collect stationary residual
	// acceleration. We can only subtract current world + rest-frame offset;
	// this isn't six-face per-axis scale calibration or gyro bias calibration.
	if d.calibrationActive {
		if !d.calibrationStarted {
			d.calibrationStarted = true
			d.calibrationStartedMS = currentMS
		}
		if d.calibrationCount == 0 {
			d.calibrationMin = aLinearRaw
			d.calibrationMax = aLinearRaw
		}
		if aLinearRaw.X < d.calibrationMin.X {
			d.calibrationMin.X = aLinearRaw.X
		}
		if aLinearRaw.Y < d.calibrationMin.Y {
			d.calibrationMin.Y = aLinearRaw.Y
		}
		if aLinearRaw.Z < d.calibrationMin.Z {
			d.calibrationMin.Z = aLinearRaw.Z
		}
		if aLinearRaw.X > d.calibrationMax.X {
			d.calibrationMax.X = aLinearRaw.X
		}
		if aLinearRaw.Y > d.calibrationMax.Y {
			d.calibrationMax.Y = aLinearRaw.Y
		}
		if aLinearRaw.Z > d.calibrationMax.Z {
			d.calibrationMax.Z = aLinearRaw.Z
		}
		d.calibrationSum = d.calibrationSum.Add(aLinearRaw)
		d.calibrationSumSq = d.calibrationSumSq.Add(imu.Vector3{X: aLinearRaw.X * aLinearRaw.X, Y: aLinearRaw.Y * aLinearRaw.Y, Z: aLinearRaw.Z * aLinearRaw.Z})
		d.calibrationMagSum += accelG.Norm()
		d.calibrationCount++
		if restCandidate {
			d.calibrationSamples++
		}

		// Chip point sits at R·r so emitted centre pose stays at origin.
		d.position = d.leverArmWorld(rawOrientation)
		d.velocity = imu.Vector3{}
		d.lastLinearAccel = imu.Vector3{}
		d.smoothedAccel = imu.Vector3{}
		d.smoothedAccelSet = false
		d.lastSampleMS = currentMS

		elapsedMS := uint64(0)
		if currentMS > d.calibrationStartedMS {
			elapsedMS = currentMS - d.calibrationStartedMS
		}
		if elapsedMS >= d.cfg.CalibrationDurationMS && d.calibrationCount > 0 {
			d.accelerationOffsetWorld = d.calibrationSum.Scale(1.0 / float64(d.calibrationCount))
			d.accelerationOffsetSet = true
			// Steady-state band: per-axis ±max(4σ, accel noise floor), capped at
			// the rest threshold. Inside the band counts as no movement.
			bandFor := func(sumSq, meanAxis float64) float64 {
				variance := sumSq/float64(d.calibrationCount) - meanAxis*meanAxis
				if variance < 0 {
					variance = 0
				}
				band := 4 * math.Sqrt(variance)
				if band < d.cfg.AccelerationNoiseFloorMs2 {
					band = d.cfg.AccelerationNoiseFloorMs2
				}
				capBand := d.cfg.RestLinearAccelerationMs2
				if capBand <= 0 {
					capBand = 0.5
				}
				if band > capBand {
					band = capBand
				}
				return band
			}
			mean := d.accelerationOffsetWorld
			d.steadyBand = imu.Vector3{
				X: bandFor(d.calibrationSumSq.X, mean.X),
				Y: bandFor(d.calibrationSumSq.Y, mean.Y),
				Z: bandFor(d.calibrationSumSq.Z, mean.Z),
			}
			d.steadyBandSet = true
			d.lastSteadyBand = d.steadyBand
			d.lastSteadyBandSet = true
			d.calibrationActive = false
			d.lastCalibrationOffset = d.accelerationOffsetWorld
			d.lastCalibrationOffsetSet = true
			d.lastCalibrationSamples = d.calibrationCount
			d.lastCalibrationRestSamples = d.calibrationSamples
			d.lastCalibrationDurationMS = elapsedMS
			d.lastCalibrationMeasuredG = d.calibrationMagSum / float64(d.calibrationCount)
			d.calibrationMagSum = 0
			d.calibrationSum = imu.Vector3{}
			d.calibrationSumSq = imu.Vector3{}
			d.calibrationMin = imu.Vector3{}
			d.calibrationMax = imu.Vector3{}
			d.calibrationMagSum = 0
			d.calibrationCount = 0
			d.calibrationSamples = 0
			d.restConsecutive = 0
		}

		// Emit gravity-removed residual (post-calibration offset once learned).
		linearCal := aLinearRaw
		if d.accelerationOffsetSet {
			linearCal = aLinearRaw.Add(d.accelerationOffsetWorld.Scale(-1))
		}
		sample.LinearAccelMs2 = &linearCal

		d.attachSpatial(&sample, rawOrientation)
		return sample
	}

	aLinearCorrected := aLinearRaw
	if d.accelerationOffsetSet {
		aLinearCorrected = aLinearRaw.Add(d.accelerationOffsetWorld.Scale(-1))
	}
	// Learned steady-state band: per-axis corrected accel inside the band on
	// ALL axes counts as no movement (zeroed before integration).
	withinSteadyBand := false
	if d.steadyBandSet {
		withinSteadyBand = math.Abs(aLinearCorrected.X) <= d.steadyBand.X &&
			math.Abs(aLinearCorrected.Y) <= d.steadyBand.Y &&
			math.Abs(aLinearCorrected.Z) <= d.steadyBand.Z
	}

	aLinearForIntegration := aLinearCorrected
	if withinSteadyBand {
		aLinearForIntegration = imu.Vector3{}
	} else if d.cfg.AccelerationNoiseFloorMs2 > 0 && aLinearForIntegration.Norm() < d.cfg.AccelerationNoiseFloorMs2 {
		aLinearForIntegration = imu.Vector3{} // optional translation acceleration deadband
	}
	// Value emitted as sample.linearAccelMs2 (world, gravity-removed). Updated
	// below to the smoothed/ZUPT value actually integrated.
	emittedLinearAccel := aLinearForIntegration

	steadyOK := aLinearCorrected.Norm() < d.cfg.RestLinearAccelerationMs2
	if d.steadyBandSet {
		steadyOK = withinSteadyBand
	}
	restCandidate = math.Abs(accelG.Norm()-1.0) < d.cfg.RestAccelerationToleranceG &&
		steadyOK &&
		gyroMagnitude < d.cfg.RestGyroToleranceDps
	if restCandidate {
		d.restConsecutive++
	} else {
		d.restConsecutive = 0
	}
	d.resting = d.restConsecutive >= d.cfg.RestConsecutiveSamples // ~200 ms at 50 Hz

	dtS := 1.0 / 50.0
	if d.haveLast {
		if currentMS > d.lastSampleMS {
			elapsedS := float64(currentMS-d.lastSampleMS) / 1000.0
			if elapsedS > 0 && elapsedS < 0.5 {
				dtS = elapsedS
			}
		}
		// Keep a damaged timestamp/sequence from creating huge jumps. Drift is
		// acceptable; non-finite + arbitrary pose explosions aren't.
		if dtS <= 0 || math.IsNaN(dtS) || math.IsInf(dtS, 0) {
			dtS = 1.0 / 50.0
		}
		if dtS > 0.1 {
			dtS = 0.1
		}
		if dtS < 0.001 {
			dtS = 0.001
		}

		if d.resting {
			// ZUPT: stop velocity while resting + don't integrate residual
			// accelerometer noise into position. Previously accumulated
			// position isn't auto-corrected; use ResetPose.
			// Ramped (perSec>0): velocity decays exp(-rate·dt) and position
			// keeps gliding with the decaying velocity — a soft landing
			// instead of an instant freeze. 0 = instant stop (legacy).
			if d.cfg.ZUPTRampPerS > 0 && d.velocity.Norm() > 0 {
				previousVelocity := d.velocity
				d.velocity = d.velocity.Scale(math.Exp(-d.cfg.ZUPTRampPerS * dtS))
				if d.velocity.Norm() < 1e-4 {
					d.velocity = imu.Vector3{}
				}
				d.position = d.position.Add(previousVelocity.Add(d.velocity).Scale(0.5 * dtS))
			} else {
				d.velocity = imu.Vector3{}
			}
			d.lastLinearAccel = imu.Vector3{}
			d.smoothedAccel = imu.Vector3{}
			d.smoothedAccelSet = false
			emittedLinearAccel = imu.Vector3{} // at rest: genuinely ~0 linear accel
		} else {
			// First-order low-pass on linear acceleration (rate in 1/s):
			// spreads single-sample spikes over time, cutting peak velocity
			// jitter without changing DC impulse. 0 = disabled (raw).
			if d.cfg.AccelerationSmoothingPerS > 0 {
				if !d.smoothedAccelSet {
					d.smoothedAccel = aLinearForIntegration
					d.smoothedAccelSet = true
				} else {
					alpha := 1.0 - math.Exp(-d.cfg.AccelerationSmoothingPerS*dtS)
					d.smoothedAccel = d.smoothedAccel.Add(aLinearForIntegration.Add(d.smoothedAccel.Scale(-1)).Scale(alpha))
				}
				aLinearForIntegration = d.smoothedAccel
			}
			emittedLinearAccel = aLinearForIntegration

			// Trapezoidal integration + optional software damping + thresholds.
			averageAccel := d.lastLinearAccel.Add(aLinearForIntegration).Scale(0.5)
			previousVelocity := d.velocity
			d.velocity = d.velocity.Add(averageAccel.Scale(dtS))

			if d.cfg.VelocityDampingPerS > 0 {
				d.velocity = d.velocity.Scale(math.Exp(-d.cfg.VelocityDampingPerS * dtS))
			}
			if d.cfg.VelocityNoiseFloorMps > 0 && d.velocity.Norm() < d.cfg.VelocityNoiseFloorMps {
				d.velocity = imu.Vector3{}
			}
			if d.cfg.MaxVelocityMps > 0 && d.velocity.Norm() > d.cfg.MaxVelocityMps {
				d.velocity = d.velocity.Unit().Scale(d.cfg.MaxVelocityMps)
			}

			if d.cfg.VelocityNoiseFloorMps > 0 && d.velocity.Norm() == 0 {
				// Avoid tiny residual position creep once velocity is thresholded.
				d.position = d.position.Add(previousVelocity.Scale(0.5 * dtS))
			} else {
				d.position = d.position.Add(previousVelocity.Add(d.velocity).Scale(0.5 * dtS))
			}
			d.lastLinearAccel = aLinearForIntegration
		}
	} else {
		d.haveLast = true
		// Initialise chip point so ring centre starts exactly at origin.
		d.position = d.leverArmWorld(rawOrientation)
		d.velocity = imu.Vector3{}
		d.lastLinearAccel = aLinearForIntegration
		d.smoothedAccel = aLinearForIntegration
		d.smoothedAccelSet = true
	}

	d.lastSampleMS = currentMS
	linearCopy := emittedLinearAccel
	sample.LinearAccelMs2 = &linearCopy
	d.attachSpatial(&sample, rawOrientation)
	return sample
}

func (d *DeadReckoningSource) attachSpatial(sample *imu.Sample, rawOrientation imu.Quaternion) {
	spatial := sample.Spatial
	if spatial == nil {
		spatial = &imu.SpatialState{}
	}

	orientation := normalizedQuaternion(quatMul(d.orientationOffset, rawOrientation))
	frame := spatial.Frame
	if frame == "" {
		frame = "world"
	}

	if d.integrationEnabled {
		position := d.position
		velocity := d.velocity
		// Lever-arm correction: internal integration tracks the chip point;
		// emit ring-centre pose instead.
		if leverWorld := d.leverArmWorld(rawOrientation); leverWorld != (imu.Vector3{}) {
			position = d.position.Add(leverWorld.Scale(-1))
			gyroRad := imu.Vector3{}
			if sample.GyroDps != nil {
				gyroRad = sample.GyroDps.Scale(math.Pi / 180)
			}
			omegaWorld := quaternionRotate(rawOrientation, gyroRad)
			velocity = d.velocity.Add(vectorCross(omegaWorld, leverWorld).Scale(-1))
		}
		spatial.Position = &position
		spatial.Velocity = &velocity
	} else {
		spatial.Position = nil
		spatial.Velocity = nil
	}
	spatial.Orientation = &orientation
	spatial.Frame = frame
	sample.Spatial = spatial
}

// leverArmWorld rotates the configured body-frame chip offset into world
// frame. Zero offset (chip at centre) returns the zero vector.
func (d *DeadReckoningSource) leverArmWorld(rawOrientation imu.Quaternion) imu.Vector3 {
	if d.cfg.LeverArmBody == (imu.Vector3{}) {
		return imu.Vector3{}
	}
	return quaternionRotate(rawOrientation, d.cfg.LeverArmBody)
}

func sampleTimestampMS(sample imu.Sample) uint64 {
	if sample.SensorTimeSet {
		return sample.SensorTimeMs
	}
	if sample.TimestampMs > 0 {
		return uint64(sample.TimestampMs)
	}
	return uint64(time.Now().UnixMilli())
}

func finiteVector(v imu.Vector3) imu.Vector3 {
	if !finite(v.X) || !finite(v.Y) || !finite(v.Z) {
		return imu.Vector3{}
	}
	return v
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func normalizedQuaternion(q imu.Quaternion) imu.Quaternion {
	if !finite(q.W) || !finite(q.X) || !finite(q.Y) || !finite(q.Z) {
		return imu.Quaternion{W: 1}
	}
	norm := math.Sqrt(q.W*q.W + q.X*q.X + q.Y*q.Y + q.Z*q.Z)
	if norm < 1e-12 {
		return imu.Quaternion{W: 1}
	}
	return imu.Quaternion{W: q.W / norm, X: q.X / norm, Y: q.Y / norm, Z: q.Z / norm}
}

func quaternionInverse(q imu.Quaternion) imu.Quaternion {
	q = normalizedQuaternion(q)
	return imu.Quaternion{W: q.W, X: -q.X, Y: -q.Y, Z: -q.Z}
}

func quaternionRotate(q imu.Quaternion, v imu.Vector3) imu.Vector3 {
	q = normalizedQuaternion(q)
	u := imu.Vector3{X: q.X, Y: q.Y, Z: q.Z}
	uCrossV := vectorCross(u, v).Scale(2)
	return v.Add(uCrossV.Scale(q.W)).Add(vectorCross(u, uCrossV))
}

// Note: vectorCross is already defined in sample.go for package source.
