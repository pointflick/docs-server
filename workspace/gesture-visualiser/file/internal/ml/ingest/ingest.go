// Package ingest keeps a rolling buffer of live samples, tracks gap quality,
// maintains the resting baseline, and slices fixed-length gesture windows.
package ingest

import (
	"math"
	"sort"
	"sync"
	"time"

	"gesture-visualiser/internal/ml/pipeline"
)

const (
	// SampleRate is the assumed stream rate; pipeline.WindowLen samples = 3 s.
	SampleRate = 100
	// WindowLen mirrors the fixed sample count per gesture window.
	WindowLen = pipeline.WindowLen
	// RingCapacity is ~120 s of history at 100 Hz.
	RingCapacity = 120 * SampleRate
)

// Ingest is thread-safe.
type Ingest struct {
	mu sync.Mutex

	buf     []pipeline.Sample // newest at end
	head    int               // start of valid data when wrapped
	count   int
	maxSeq  uint32
	seqGaps int

	baseline pipeline.Baseline
	lastTemp float32

	// Stats for the status badge.
	gapTotal    int
	sampleTotal uint64
	startedAt   time.Time
}

func New() *Ingest {
	return &Ingest{
		buf:       make([]pipeline.Sample, RingCapacity),
		startedAt: time.Now(),
	}
}

// Push stores one sample and updates quality stats.
func (g *Ingest) Push(s pipeline.Sample) {
	g.mu.Lock()
	defer g.mu.Unlock()

	// Sequence gap detection (needs fw>=2 stream mode).
	if !g.baselineZero() && s.Seq != 0 {
		expected := g.maxSeq + 1
		if s.Seq > expected && g.count > 0 {
			g.gapTotal += int(s.Seq - expected)
		}
		if s.Seq > g.maxSeq {
			g.maxSeq = s.Seq
		}
	}
	if s.TempC != 0 {
		g.lastTemp = s.TempC
	}

	// Timestamp sanity: small backwards steps are out-of-order stragglers;
	// a large jump backwards means the device timeline restarted (MCU reboot /
	// sensor clock reset). Start a fresh epoch instead of rejecting every
	// future sample forever while its clock catches up to the old newest.
	if g.count > 0 {
		newest := at(&g.buf, g.head, g.count, g.count-1)
		if s.Tms < newest.Tms {
			if newest.Tms-s.Tms <= 1000 {
				return
			}
			g.head, g.count = 0, 0
			g.maxSeq = s.Seq
		}
	}

	idx := (g.head + g.count) % RingCapacity
	if g.count < RingCapacity {
		g.count++
	} else {
		g.head = (g.head + 1) % RingCapacity
	}
	g.buf[idx] = s
	g.sampleTotal++
}

func (g *Ingest) baselineZero() bool { return g.baseline.N == 0 }

func at(buf *[]pipeline.Sample, head, count, i int) pipeline.Sample {
	return (*buf)[(head+i)%RingCapacity]
}

// Reverse iterates newest->oldest without copying; f returns false to stop.
func forEachNewest(g *Ingest, f func(s pipeline.Sample) bool) int {
	n := 0
	for i := g.count - 1; i >= 0; i-- {
		n++
		if !f(at(&g.buf, g.head, g.count, i)) {
			break
		}
	}
	return n
}

// Latest returns the freshest sample.
func (g *Ingest) Latest() (pipeline.Sample, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.count == 0 {
		return pipeline.Sample{}, false
	}
	s := at(&g.buf, g.head, g.count, g.count-1)
	return s, true
}

// Baseline returns the current baseline estimate.
func (g *Ingest) Baseline() pipeline.Baseline {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.baseline
}

// CalibrateFromBuffer averages the freshest ~2 s (quiet hold assumed).
func (g *Ingest) Calibrate() (pipeline.Baseline, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calibrateLocked()
}

// calibrateLocked estimates the rest baseline from the freshest ~2 s of the
// ring. Quiet samples are selected: only those whose gyro magnitude is at/below
// the 5th-percentile magnitude get averaged, so an ongoing gesture does not
// corrupt the estimate. Requires g.mu held.
func (g *Ingest) calibrateLocked() (pipeline.Baseline, int) {
	var b pipeline.Baseline
	want := 2 * SampleRate
	if g.count <= 0 {
		return b, 0
	}
	n0 := g.count
	if n0 > want {
		n0 = want
	}
	start := g.count - n0
	// Gyro magnitudes over the candidate span.
	mag := make([]float64, n0)
	for k := 0; k < n0; k++ {
		s := at(&g.buf, g.head, g.count, start+k)
		mag[k] = math.Sqrt(float64(s.GX*s.GX + s.GY*s.GY + s.GZ*s.GZ))
	}
	ref := quantile(mag, 0.05)
	n := 0
	for k := 0; k < n0; k++ {
		if mag[k] > 1.3*ref {
			continue
		}
		s := at(&g.buf, g.head, g.count, start+k)
		b.AX += s.AX
		b.AY += s.AY
		b.AZ += s.AZ
		b.GX += s.GX
		b.GY += s.GY
		b.GZ += s.GZ
		n++
	}
	if n == 0 {
		for k := 0; k < n0; k++ {
			s := at(&g.buf, g.head, g.count, start+k)
			b.AX += s.AX
			b.AY += s.AY
			b.AZ += s.AZ
			b.GX += s.GX
			b.GY += s.GY
			b.GZ += s.GZ
			n++
		}
	}
	b.AX /= float32(n)
	b.AY /= float32(n)
	b.AZ /= float32(n)
	b.GX /= float32(n)
	b.GY /= float32(n)
	b.GZ /= float32(n)
	b.N = n
	g.baseline = b
	return b, n
}

func quantile(xs []float64, q float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	i := int(q * float64(len(s)-1))
	return s[i]
}

// SetBaseline installs a baseline received from the device "C," line.
func (g *Ingest) SetBaseline(b pipeline.Baseline) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.baseline = b
	if b.N <= 0 {
		b.N = 1
	}
}

// Stats is the status-bar payload.
type Stats struct {
	Samples     uint64  `json:"samples"`
	RateActual  float64 `json:"rateActual"`
	Gaps        int     `json:"gaps"`
	TempC       float32 `json:"tempC"`
	BaselineSet bool    `json:"baselineSet"`
	BufferSec   float64 `json:"bufferSec"`
}

func (g *Ingest) Stats() Stats {
	g.mu.Lock()
	defer g.mu.Unlock()
	elapsed := time.Since(g.startedAt).Seconds()
	rate := 0.0
	if elapsed > 2 {
		rate = float64(g.sampleTotal) / elapsed
	}
	return Stats{
		Samples:     g.sampleTotal,
		RateActual:  rate,
		Gaps:        g.gapTotal,
		TempC:       g.lastTemp,
		BaselineSet: g.baseline.N > 0,
		BufferSec:   float64(g.count) / SampleRate,
	}
}

// statusRace: gap detection only valid in stream mode when seq present; the
// baselineZero() gate approximates "fw=2 frames seen".

// ExtractWindow resamples onto an exact 100 Hz grid over [t0,end] and applies
// the baseline (gravity / gyro bias) subtraction. Window length is variable:
// segment-anchored capture passes the segment bounds (start-200ms .. end+400ms
// pad) via ExtractWindowRange; the legacy fixed-span path (freshest 3 s) backs
// ExtractWindow/ExtractWindowAt. OK=false when coverage is insufficient.
func (g *Ingest) extractAt(endMs *uint64) (pipeline.Window, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.count == 0 {
		return pipeline.Window{}, false
	}
	if endMs == nil {
		newest := at(&g.buf, g.head, g.count, g.count-1)
		e := newest.Tms
		endMs = &e
	}
	gridSpan := uint64((WindowLen - 1) * 1000 / SampleRate) // 2990 ms
	end := *endMs
	t0 := int64(end) - int64(gridSpan)
	if end < gridSpan+30 {
		// Not enough history for a full window yet.
		return pipeline.Window{}, false
	}
	return g.extractGridLocked(t0, end)
}

// ExtractWindowRange slices a variable-length window [t0Ms, endMs] (device
// time) resampled onto the 100 Hz grid.
func (g *Ingest) ExtractWindowRange(t0Ms, endMs uint64) (pipeline.Window, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.count == 0 || endMs <= t0Ms {
		return pipeline.Window{}, false
	}
	return g.extractGridLocked(int64(t0Ms), endMs)
}

// extractGridLocked requires g.mu held.
func (g *Ingest) extractGridLocked(t0 int64, end uint64) (pipeline.Window, bool) {
	frames := int((int64(end)-t0)*int64(SampleRate)/1000) + 1
	if frames < 20 {
		return pipeline.Window{}, false
	}

	// Collect the raw samples that bracket the grid: [t0-20, end+20].
	var buf []pipeline.Sample
	for i := 0; i < g.count; i++ {
		s := at(&g.buf, g.head, g.count, i)
		if s.Tms >= uint64(t0-20) && s.Tms <= end+20 {
			buf = append(buf, s)
		}
	}
	// Rate-agnostic completeness gate: the trainer assumed a 100 Hz stream
	// (~300 raw samples/window), but BLE six-dof runs at 50 Hz (~150). Require
	// time coverage of [t0, end] instead of a raw count. Tail slack of 250 ms
	// covers segment windows whose end (+400 ms pad) is ~200 ms ahead of the
	// newest sample when the segment closes (200 ms quiet tail).
	if len(buf) < 8 {
		return pipeline.Window{}, false
	}
	// Allow generous missing-sample margins at both ends: BLE delivery has
	// periodic dropouts, and a segment usually starts immediately after one
	// (so the -200 ms pre-roll has no samples and the first sample sits at
	// segment start). The grid already pads missing leading/trailing samples
	// with the nearest available sample.
	if int64(buf[0].Tms) > t0+350 || int64(buf[len(buf)-1].Tms) < int64(end)-400 {
		return pipeline.Window{}, false
	}
	// No baseline yet (fresh connect, device/replay did not send one)?
	// Estimate it from the freshest quiet 2 s once we have that much data.
	if g.baseline.N == 0 && g.count >= 2*SampleRate {
		g.calibrateLocked()
	}

	w := pipeline.Window{
		Data: make([][]float32, frames),
		T0:   uint64(t0),
		T1:   end,
	}
	channelsOf := func(s pipeline.Sample) [pipeline.WindowChannels]float32 {
		return [pipeline.WindowChannels]float32{
			s.AX, s.AY, s.AZ, s.GX, s.GY, s.GZ,
			s.GravX, s.GravY, s.GravZ,
			s.QW, s.QX, s.QY, s.QZ,
		}
	}
	li := 0 // index of the last sample with Tms <= current grid time
	for i := 0; i < frames; i++ {
		w.Data[i] = make([]float32, pipeline.WindowChannels)
		t := uint64(t0) + uint64(float64(i)*1000/SampleRate+0.5)
		for li < len(buf)-1 && buf[li+1].Tms <= t {
			li++
		}
		a := channelsOf(buf[li])
		haveB := li+1 < len(buf)
		if !haveB || buf[li].Tms == buf[li+1].Tms {
			copy(w.Data[i], a[:])
		} else {
			b2 := channelsOf(buf[li+1])
			f := float32((float64(t) - float64(buf[li].Tms)) / (float64(buf[li+1].Tms) - float64(buf[li].Tms)))
			for j := range a {
				w.Data[i][j] = a[j] + (b2[j]-a[j])*f
			}
		}
	}
	// Baseline-relative channels.
	b := g.baseline
	if b.N > 0 {
		for i := 0; i < frames; i++ {
			w.Data[i][0] -= b.AX
			w.Data[i][1] -= b.AY
			w.Data[i][2] -= b.AZ
			w.Data[i][3] -= b.GX
			w.Data[i][4] -= b.GY
			w.Data[i][5] -= b.GZ
		}
	}
	w.RawCount = len(buf)
	return w, true
}

// ExtractWindow slices the freshest 3 s window.
func (g *Ingest) ExtractWindow() (pipeline.Window, bool) {
	return g.extractAt(nil)
}

// ExtractWindowAt slices the window whose last sample lands at exactly endMs
// (device time). Used by the recorder so consecutive reps tile perfectly.
func (g *Ingest) ExtractWindowAt(endMs uint64) (pipeline.Window, bool) {
	return g.extractAt(&endMs)
}
