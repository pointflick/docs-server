package source

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"gesture-visualiser/internal/imu"
)

// SampleSourceName identifies synthetic sample output.
const SampleSourceName = "sample"

// ScenarioTour is a meta-scenario that cycles through the common gestures.
const ScenarioTour = "tour"

// SampleSource generates synthetic accelerometer data for demos and tests.
type SampleSource struct {
	RateHz   float64
	Scenario string
	deviceID string

	scenario atomic.Value // string
	seq      atomic.Uint32

	scenarioPaused  atomic.Bool // pause scenario playback; samples hold current phase
	restartScenario atomic.Bool // reset current scenario phase on next tick
}

// NewSampleSource creates a SampleSource. rateHz <=0 defaults to 100;
// scenario "" defaults to ScenarioTour; deviceID "" defaults to
// "sample-bmi270".
func NewSampleSource(rateHz float64, scenario, deviceID string) *SampleSource {
	if rateHz <= 0 {
		rateHz = 100
	}
	if scenario == "" {
		scenario = ScenarioTour
	}
	if !ScenarioExists(scenario) {
		scenario = ScenarioTour
	}
	if deviceID == "" {
		deviceID = "sample-bmi270"
	}
	s := &SampleSource{RateHz: rateHz, Scenario: scenario, deviceID: deviceID}
	s.scenario.Store(scenario)
	return s
}

// Name implements Source.
func (s *SampleSource) Name() string { return SampleSourceName }

// DeviceID implements Source.
func (s *SampleSource) DeviceID() string { return s.deviceID }

// SetScenario selects a scenario; returns an error for unknown names.
func (s *SampleSource) SetScenario(name string) error {
	if !ScenarioExists(name) {
		return fmt.Errorf("unknown scenario %q (want one of %v)", name, ScenarioNames())
	}
	s.scenario.Store(name)
	s.restartScenario.Store(true) // restart phase, including re-selecting current scenario
	return nil
}

// PauseScenario freezes scenario phase; acceleration samples keep streaming
// at the current scenario position until ResumeScenario.
func (s *SampleSource) PauseScenario() { s.scenarioPaused.Store(true) }

// ResumeScenario resumes scenario playback from the current phase.
func (s *SampleSource) ResumeScenario() { s.scenarioPaused.Store(false) }

// SetScenarioPaused sets scenario playback paused state.
func (s *SampleSource) SetScenarioPaused(paused bool) { s.scenarioPaused.Store(paused) }

// ScenarioPaused reports whether scenario playback is paused.
func (s *SampleSource) ScenarioPaused() bool { return s.scenarioPaused.Load() }

// RestartScenario resets the current scenario to its first phase. Works
// whether scenario playback is paused or running; loops continue afterwards.
func (s *SampleSource) RestartScenario() { s.restartScenario.Store(true) }

// CurrentScenario returns the active scenario name.
func (s *SampleSource) CurrentScenario() string {
	if v, ok := s.scenario.Load().(string); ok && v != "" {
		return v
	}
	return ScenarioTour
}

// Run implements Source, emitting rateHz samples/second until ctx is done.
func (s *SampleSource) Run(ctx context.Context, out chan<- imu.Sample) error {
	rate := s.RateHz
	if rate <= 0 {
		rate = 100
	}
	period := time.Duration(float64(time.Second) / rate)
	ticker := time.NewTicker(period)
	defer ticker.Stop()

	lastTick := time.Now()
	phaseS := 0.0
	lastScenario := s.CurrentScenario()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-ticker.C:
			name := s.CurrentScenario()

			prevTick := lastTick
			lastTick = now
			dt := now.Sub(prevTick).Seconds()
			if dt < 0 {
				dt = 0
			}

			nameChanged := name != lastScenario
			if nameChanged {
				phaseS = 0
				lastScenario = name
			}
			restarted := s.restartScenario.Swap(false)
			if restarted {
				phaseS = 0
			}
			resetThisTick := nameChanged || restarted

			scenarioPaused := s.scenarioPaused.Load()
			if scenarioPaused || resetThisTick {
				// Keep phase; don't accumulate wall time while paused or on
				// the reset tick. Samples keep streaming at current phase.
			} else {
				phaseS += dt
			}

			t := phaseS
			accel := accelAt(name, t)

			// Tiny deterministic per-axis measurement noise on every scenario.
			accel.X += noise(t, 0.002, 101)
			accel.Y += noise(t, 0.002, 202)
			accel.Z += noise(t, 0.002, 303)

			seq := s.seq.Add(1) - 1
			sample := imu.NewAccelSample(s.deviceID, SampleSourceName, seq, accel, now.UnixMilli())
			sample.Scenario = name
			sample.SampleRateHz = rate
			sample.Spatial = spatialAt(name, t) // synthetic 6DOF; nil otherwise
			gyro := scenarioGyroAt(name, t)     // synthetic gyro so gyro-fed consumers (ML segmenter) see motion
			sample.GyroDps = &gyro
			if name == ScenarioTour {
				sample.Scenario = name
			}

			select {
			case out <- sample:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}
