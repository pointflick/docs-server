// Package detect runs an event-driven classifier: it watches the gyro stream
// for motion segments, and when a segment completes it classifies a window
// anchored at the segment end (+equalization pad). Windows fed to training and
// detection share exactly this anchoring, so feature alignment is consistent
// between the model and the live path. It fires gesture events with a
// refractory gate, exposes top-3 probabilities plus per-class counters, and
// reports where the gesture occupied the analysis window (real onset/offset
// from the segment bounds).
package detect

import (
	"math"
	"sync"
	"time"

	"gesture-visualiser/internal/ml/features"
	"gesture-visualiser/internal/ml/model"
	"gesture-visualiser/internal/ml/pipeline"
	"gesture-visualiser/internal/ml/tube"
)

// Event is one confirmed gesture detection.
type Event struct {
	Gesture    string    `json:"gesture"`
	Confidence float64   `json:"confidence"`
	Top3       [][3]any  `json:"top3"` // [name, prob, rank] pairs
	Count      int       `json:"count"`
	OccupFrom  float64   `json:"occupFrom"` // seconds within the (variable-length) window
	OccupTo    float64   `json:"occupTo"`
	WindowDur  float64   `json:"windowDur"` // window duration, seconds
	At         time.Time `json:"at"`
}

// Snapshot is the continuous detect-tab payload (sent per completed segment).
type Snapshot struct {
	Top3   [][3]any       `json:"top3"`
	Prob   []float64      `json:"prob"`
	Raw    bool           `json:"raw"` // engine armed?
	Counts map[string]int `json:"counts"`
	Osc    [2]float64     `json:"osc"`    // last occupancy from/to (seconds)
	OscDur float64        `json:"oscDur"` // window duration (seconds)
}

// TubeReject is emitted when the tube gate vetoes a confident softmax
// detection: the winner stays the classifier's, the tube only refuses to
// fire it because the window lies far outside that gesture's envelope.
type TubeReject struct {
	Gesture    string             `json:"gesture"`
	Confidence float64            `json:"confidence"`
	Score      float64            `json:"score"`
	Threshold  float64            `json:"threshold"`
	InsideFrac float64            `json:"insideFrac"`
	PerMetric  map[string]float64 `json:"perMetric"`
	Top3       [][3]any           `json:"top3"`
	At         time.Time          `json:"at"`
}

// ringSample is the tiny gyro history the segmenter needs.
type ringSample struct {
	tms        uint64 // device ms
	gx, gy, gz float32
	mag        float64
}

// Engine drives detection.
type Engine struct {
	mu sync.Mutex

	model *model.Model

	// Tube reject gate (veto only in softmax mode; the classifier in tunnel mode).
	tubes         *tube.Model
	TubeEnabled   bool    `json:"-"`
	TubeTolerance float64 `json:"-"` // multiplier on per-gesture calibrated threshold

	// Mode selects the recognizer for the active folder: "softmax"
	// (default), "tunnel" (nearest tube envelope by score, fire only
	// when the winner also passes its calibrated tube threshold), or
	// "axis" (diag-LDA over world-frame directional features; tube veto
	// still applies like softmax).
	Mode string `json:"-"`

	axisModel *features.AxisModel

	// twistPhi is the current boot heading delta (radians about gravity)
	// fed to AxisFeaturesTwist for v2 axis models; maintained by the
	// service from accumulated flat-still quaternions since boot.
	twistPhi float64

	// Negatives marks classes (slug "other" or "other-*") that exist only
	// to absorb garbage motions (slow pans, resets, random movement):
	// they participate in classification but never fire — top-1 negative
	// means UNKNOWN.
	Negatives map[string]bool

	// DropResets, when true, silently drops live reset (return-to-rest)
	// segments of the active folder: no RESET OF event/history entry and
	// the live banner stays IDLE for them. Training already stores the
	// action segment only, so this affects live reporting only.
	DropResets bool `json:"-"`

	Enabled    bool          `json:"-"`
	Threshold  float64       `json:"threshold"` // fire if top prob >= threshold
	Refractory time.Duration `json:"-"`

	// Segmenter state.
	ring      []ringSample
	ringStart uint64 // tms of ring[0]
	segStart  uint64 // tms of current motion segment (0 = none)
	lastMove  uint64 // last tms with gyro above the motion threshold
	moving    bool

	// Reversal-split state (flowing sequences without stillness breaks):
	segNet       [3]float64 // integrated gyro since segStart (degrees)
	segLastTms   uint64     // previous in-segment sample time (for dt)
	lastSplitTms uint64     // last reversal-split time (debounce)
	segFromSplit bool       // open segment began at a reversal split (no still preroll)
	segPeak      float64    // peak gyro magnitude in the open segment

	// Per-segment probability history (for the fire gate / UI trace).
	segProbsT []time.Time
	segProbs  [][]float64
	segOcc    [][2]float64

	counts      map[string]int
	lastEventAt time.Time
	lastOSC     [2]float64
	lastOscDur  float64

	sink func(any)
}

// Segment tuning knobs.
const (
	moveThresh = 20.0 // dps: gyro magnitude above this counts as motion
	quietMs    = 200  // quiet tail that closes a segment (was 300: pauses of 200-300 ms between gestures fused into one segment; 200 ms splits only 2/333 training reps in simulation)
	minSegMs   = 120  // ignore micro-jerk segments
	endPadMs   = 400  // analysis window ends this far after the segment
	ringMs     = 4000 // gyro ring length
	probsKeep  = 40   // remember last N segment classifications

	// Flowing-sequence reversal splitting: close the current segment when
	// the trailing gyro integral sustains opposition to the segment's
	// accumulated direction (continuous left->right streams with no
	// stillness break would otherwise fuse into one ambiguous window).
	reverseWinMs      = 180 // trailing window for recent gyro integral
	reverseMinSegMs   = 450 // segment must run this long before it can split
	reverseMinNet     = 35.0
	reverseMinRecent  = 18.0
	reverseDebounceMs = 300
)

// NewEngine wires the engine; sink receives Event / Snapshot.
func NewEngine(m *model.Model, sink func(any)) *Engine {
	return &Engine{
		model:         m,
		Enabled:       false,
		Threshold:     0.9,
		TubeEnabled:   false,
		TubeTolerance: 1.5,
		Mode:          "softmax",
		Refractory:    1200 * time.Millisecond,
		counts:        map[string]int{},
		sink:          sink,
	}
}

// CompletedSegment is a closed motion segment. StartSplit/EndSplit mark
// boundaries created by a flowing-sequence reversal split (rather than
// stillness): the neighbouring motion is still running at those bounds,
// so analysis windows must not pad across them (the +400 ms end pad would
// integrate the next gesture's motion and poison Δv features).
type CompletedSegment struct {
	Start      uint64
	End        uint64
	StartSplit bool
	EndSplit   bool
	PeakGyro   float64 // peak gyro magnitude (°/s) inside the segment
}

// Observe feeds one raw sample into the gyro ring + segmenter. Returns a
// completed segment, ok=false between segments.
func (e *Engine) Observe(s pipeline.Sample) (CompletedSegment, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r := ringSample{
		tms: s.Tms,
		gx:  s.GX, gy: s.GY, gz: s.GZ,
		mag: math.Sqrt(float64(s.GX*s.GX + s.GY*s.GY + s.GZ*s.GZ)),
	}
	if len(e.ring) > 0 && r.tms < e.ring[len(e.ring)-1].tms {
		// Device timeline restarted (fresh connect/replay file): reset.
		if e.ring[len(e.ring)-1].tms-r.tms > 1000 {
			e.resetSegLocked()
		} else {
			return CompletedSegment{}, false // out-of-order stragglers carry no signal
		}
	}
	e.ring = append(e.ring, r)
	// Trim the ring from the front (guard uint64 underflow in the first
	// ringMs after device boot, which would otherwise empty the ring).
	var cutoff uint64
	if r.tms > ringMs {
		cutoff = r.tms - ringMs
	}
	d := 0
	for d < len(e.ring) && e.ring[d].tms < cutoff {
		d++
	}
	if d > 0 {
		e.ring = append(e.ring[:0], e.ring[d:]...)
	}

	if e.segStart == 0 {
		if r.mag >= moveThresh {
			e.segStart = r.tms
			e.lastMove = r.tms
			e.segNet = [3]float64{}
			e.segLastTms = r.tms
			e.segFromSplit = false
			e.segPeak = r.mag
		}
		return CompletedSegment{}, false
	}
	if r.mag > e.segPeak {
		e.segPeak = r.mag
	}
	// In a segment: accumulate net gyro (for reversal splitting).
	if e.segLastTms > 0 && r.tms > e.segLastTms {
		dt := float64(r.tms-e.segLastTms) / 1000
		if dt > 0.1 {
			dt = 0.1
		}
		e.segNet[0] += float64(r.gx) * dt
		e.segNet[1] += float64(r.gy) * dt
		e.segNet[2] += float64(r.gz) * dt
	}
	e.segLastTms = r.tms
	// Flowing-sequence reversal split: trailing gyro integral sustained
	// opposite to the accumulated segment direction closes this segment
	// at the reversal point and starts the next one there.
	if r.mag >= moveThresh {
		e.lastMove = r.tms
		if splitT, ok := e.reversalSplitLocked(r.tms); ok {
			oldStart, oldFromSplit, oldPeak := e.segStart, e.segFromSplit, e.segPeak
			e.segStart = splitT
			e.segFromSplit = true
			e.lastSplitTms = r.tms
			e.segPeak = r.mag
			if splitT-oldStart < minSegMs {
				return CompletedSegment{}, false
			}
			return CompletedSegment{Start: oldStart, End: splitT, StartSplit: oldFromSplit, EndSplit: true, PeakGyro: oldPeak}, true
		}
		return CompletedSegment{}, false
	}
	if r.tms-e.lastMove >= quietMs {
		start, end := e.segStart, e.lastMove
		fromSplit, peak := e.segFromSplit, e.segPeak
		e.segStart = 0
		e.segNet = [3]float64{}
		e.segLastTms = 0
		e.segFromSplit = false
		e.segPeak = 0
		if end-start < minSegMs {
			return CompletedSegment{}, false
		}
		return CompletedSegment{Start: start, End: end, StartSplit: fromSplit, PeakGyro: peak}, true
	}
	return CompletedSegment{}, false
}

// reversalSplitLocked reports (splitTime, true) when the trailing
// reverseWinMs gyro integral opposes the accumulated segment direction
// strongly enough to start a new segment at the reversal onset.
// Requires e.mu held; ring must already contain the current sample.
func (e *Engine) reversalSplitLocked(nowMs uint64) (uint64, bool) {
	if nowMs-e.segStart < reverseMinSegMs {
		return 0, false
	}
	if e.lastSplitTms > 0 && nowMs-e.lastSplitTms < reverseDebounceMs {
		return 0, false
	}
	segMag := math.Sqrt(e.segNet[0]*e.segNet[0] + e.segNet[1]*e.segNet[1] + e.segNet[2]*e.segNet[2])
	if segMag < reverseMinNet {
		return 0, false
	}
	// Trailing integral over the ring (samples within reverseWinMs).
	var recent [3]float64
	var prevT uint64
	havePrev := false
	for _, s := range e.ring {
		if havePrev && s.tms >= nowMs-reverseWinMs {
			dt := float64(s.tms-prevT) / 1000
			if dt > 0.05 {
				dt = 0.05
			}
			recent[0] += float64(s.gx) * dt
			recent[1] += float64(s.gy) * dt
			recent[2] += float64(s.gz) * dt
		}
		prevT = s.tms
		havePrev = true
	}
	recMag := math.Sqrt(recent[0]*recent[0] + recent[1]*recent[1] + recent[2]*recent[2])
	if recMag < reverseMinRecent {
		return 0, false
	}
	dot := recent[0]*e.segNet[0] + recent[1]*e.segNet[1] + recent[2]*e.segNet[2]
	if dot/(segMag*recMag) > -0.5 {
		return 0, false
	}
	splitT := nowMs - reverseWinMs
	if splitT <= e.segStart {
		splitT = e.segStart + minSegMs
	}
	// New segment starts at the reversal with the trailing integral as
	// its accumulated direction so far.
	e.segNet = recent
	return splitT, true
}

func (e *Engine) resetSegLocked() {
	e.ring = e.ring[:0]
	e.segStart = 0
	e.lastMove = 0
	e.segNet = [3]float64{}
	e.segLastTms = 0
	e.lastSplitTms = 0
	e.segFromSplit = false
	e.segPeak = 0
}

// AnalyzeSegment classifies the window ending at segEndMs+endPad and emits
// snapshot/event plumbing. classes maps probability indices to names.
// tunnelClassifyLocked scores every class's tube and returns pseudo-
// probabilities (softmax over negative scores, temperature 0.1) plus the
// best class index and its (tolerance-renormalized) tube Score. Classes
// without a tube get score +Inf and never win (unless all lack tubes).
// Requires e.mu held.
func (e *Engine) tunnelClassifyLocked(w pipeline.Window, classes []string) ([]float64, int, tube.Score) {
	probs := make([]float64, len(classes))
	bestIdx := -1
	var best tube.Score
	bestVal := math.Inf(1)
	sum := 0.0
	for i, slug := range classes {
		sc := e.tubes.ScoreWindow(slug, w.Data)
		if sc.HasTube {
			tol := e.TubeTolerance
			if tol <= 0 {
				tol = 1.5
			}
			sc.Threshold = sc.Threshold / 1.5 * tol
			sc.Pass = sc.Value <= sc.Threshold
		}
		val := sc.Value
		if !sc.HasTube {
			val = math.Inf(1)
		}
		if val < bestVal {
			bestVal, bestIdx, best = val, i, sc
		}
		if !math.IsInf(val, 1) {
			probs[i] = math.Exp(-val / 0.1)
			sum += probs[i]
		}
	}
	if sum > 0 {
		for i := range probs {
			probs[i] /= sum
		}
	}
	return probs, bestIdx, best
}

func (e *Engine) AnalyzeSegment(w pipeline.Window, classes []string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	tunnelMode := e.Mode == "tunnel" && e.tubes != nil && len(classes) > 0
	axisMode := e.Mode == "axis" && e.axisModel != nil && len(e.axisModel.Classes) == len(classes)
	if !tunnelMode && !axisMode && (e.model == nil || len(e.model.W) == 0) {
		return
	}
	var probs []float64
	var tunnelBest *tube.Score
	var axisFeats []float64
	if tunnelMode {
		var bestIdx int
		var sc tube.Score
		probs, bestIdx, sc = e.tunnelClassifyLocked(w, classes)
		_ = bestIdx
		tunnelBest = &sc
	} else if axisMode {
		axisFeats = e.axisFeatsFor(w)
		probs = e.axisModel.PredictProbs(axisFeats)
	} else {
		probs = e.model.Predict(windowToFeature(w))
	}
	now := time.Now()

	ids := orderDesc(probs)
	top3 := [][3]any{}
	for i := 0; i < len(ids) && i < 3; i++ {
		top3 = append(top3, [3]any{classes[ids[i]], probs[ids[i]], i})
	}

	// Keep the recent segment history (bounded).
	e.segProbsT = append(e.segProbsT, now)
	e.segProbs = append(e.segProbs, probs)
	e.segOcc = append(e.segOcc, [2]float64{})
	if len(e.segProbs) > probsKeep {
		e.segProbs = e.segProbs[len(e.segProbs)-probsKeep:]
		e.segProbsT = e.segProbsT[len(e.segProbsT)-probsKeep:]
		e.segOcc = e.segOcc[len(e.segOcc)-probsKeep:]
	}

	// Fire gate: confident + outside refractory + inside the winner's tube.
	// (In tunnel mode the "winner" already came from tube scores; its
	// calibrated Pass is the gate, with pseudo-confidence as the margin.)
	top := ids[0]
	tubeScore := e.tubeCheckLocked(classes[top], w)
	if tunnelMode && tunnelBest != nil {
		tubeScore = *tunnelBest
	}
	axisOK := true
	if axisMode {
		axisOK = axisGateOK(e.axisModel, axisFeats, top)
	}
	if probs[top] >= e.Threshold && tubeScore.HasTube && !tubeScore.Pass {
		if e.sink != nil {
			e.sink(TubeReject{
				Gesture: classes[top], Confidence: probs[top],
				Score: tubeScore.Value, Threshold: tubeScore.Threshold,
				InsideFrac: tubeScore.InsideFrac, PerMetric: tubeScore.PerMetric,
				Top3: top3, At: now,
			})
		}
	} else if probs[top] >= e.Threshold && axisOK && !e.Negatives[classes[top]] &&
		now.Sub(e.lastEventAt) >= e.Refractory {
		e.lastEventAt = now
		e.counts[classes[top]]++
		occ := e.lastOSC
		ev := Event{
			Gesture:    classes[top],
			Confidence: probs[top],
			Count:      e.counts[classes[top]],
			OccupFrom:  occ[0],
			OccupTo:    occ[1],
			WindowDur:  e.lastOscDur,
			At:         now,
		}
		ev.Top3 = top3
		if e.sink != nil {
			e.sink(ev)
		}
	}

	if e.sink != nil {
		e.sink(Snapshot{
			Top3: top3, Prob: probs, Raw: true,
			Counts: countsCopyLocked(e.counts),
			Osc:    e.lastOSC, OscDur: e.lastOscDur,
		})
	}
}

// SetOccupancy records the real onset/offset (seconds within the window) of
// the gesture the next AnalyzeSegment belongs to.
func (e *Engine) SetOccupancy(from, to, dur float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.lastOSC = [2]float64{from, to}
	e.lastOscDur = dur
	if n := len(e.segOcc); n > 0 {
		e.segOcc[n-1] = e.lastOSC
	}
}

// SegmentWindowStart is the device-ms window start used for a segment that
// began at segStartMs: a short pre-roll before onset. Windows are variable
// length [start, end] (no fixed 3 s span; long gestures aren't truncated).
func SegmentWindowStart(segStartMs uint64) uint64 {
	const preRollMs = 200
	if segStartMs < preRollMs {
		return 0
	}
	return segStartMs - preRollMs
}

// SegmentWindowEnd is the device-ms window end used for a segment that ended
// at segEndMs (shared by training + detection so both anchor identically).
func SegmentWindowEnd(segEndMs uint64) uint64 {
	return segEndMs + endPadMs
}

// SegmentWindowStartSplit is SegmentWindowStart for a segment that began at
// a reversal split: no pre-roll, because the 200 ms before the split is the
// previous gesture's motion (it would poison baseline/Δv features).
func SegmentWindowStartSplit(segStartMs uint64, fromSplit bool) uint64 {
	if fromSplit {
		return segStartMs
	}
	return SegmentWindowStart(segStartMs)
}

// SegmentWindowEndSplit is SegmentWindowEnd for a segment closed by a
// reversal split: no end pad, because the next gesture is already moving.
func SegmentWindowEndSplit(segEndMs uint64, split bool) uint64 {
	if split {
		return segEndMs
	}
	return SegmentWindowEnd(segEndMs)
}

// SegmentOccup converts segment bounds to window-relative seconds for a
// variable-length window starting at winT0Ms.
func SegmentOccup(segStart, segEnd, winT0Ms uint64) (float64, float64) {
	from := float64(int64(segStart)-int64(winT0Ms)) / 1000
	to := float64(int64(segEnd)-int64(winT0Ms)) / 1000
	return from, to
}

// SegmentFromSplit reports whether the open segment began at a reversal
// split (live-window extraction should then skip the stillness pre-roll).
func (e *Engine) SegmentFromSplit() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.segFromSplit
}

// SegmentStart returns the open segment's start (device ms), or 0 if none.
func (e *Engine) SegmentStart() uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.segStart
}

// SegmentActive reports whether a motion segment is currently open
// (gyro above threshold, not yet closed by the quiet tail).
func (e *Engine) SegmentActive() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.segStart != 0
}

// ResetCounts zeroes the tallies.
func (e *Engine) ResetCounts() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.counts = map[string]int{}
}

// SnapshotCounts copies the tallies (thread-safe).
func (e *Engine) SnapshotCounts() map[string]int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return countsCopyLocked(e.counts)
}

// countsCopyLocked requires e.mu held.
func countsCopyLocked(in map[string]int) map[string]int {
	out := make(map[string]int, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// SetEnabled toggles triggering and optionally adjusts the threshold
// (thread-safe; AnalyzeSegment reads both under the same mutex).
func (e *Engine) SetEnabled(on bool, threshold *float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Enabled = on
	if threshold != nil {
		e.Threshold = *threshold
	}
	if !on {
		e.segProbs = nil
		e.segProbsT = nil
		e.segOcc = nil
	}
}

// UpdateModel swaps the trained model without stopping the engine.
func (e *Engine) UpdateModel(m *model.Model) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.model = m
}

// UpdateTubes swaps the fitted tube envelopes + gate settings.
func (e *Engine) UpdateTubes(t *tube.Model, enabled bool, tolerance float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tubes = t
	e.TubeEnabled = enabled
	if tolerance > 0 {
		e.TubeTolerance = tolerance
	}
}

// SetTube toggles the gate / adjusts tolerance without touching the model.
func (e *Engine) SetTube(enabled bool, tolerance float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.TubeEnabled = enabled
	if tolerance > 0 {
		e.TubeTolerance = tolerance
	}
}

// TubeCheck scores a window against a gesture's tube (gate verdict).
// Pass=true whenever the gate is off or no tube exists for the slug.
func (e *Engine) TubeCheck(slug string, w pipeline.Window) tube.Score {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.tubeCheckLocked(slug, w)
}

// tubeCheckLocked requires e.mu held.
func (e *Engine) tubeCheckLocked(slug string, w pipeline.Window) tube.Score {
	res := tube.Score{Gesture: slug, Pass: true, PerMetric: map[string]float64{}}
	if !e.TubeEnabled || e.tubes == nil || slug == "" {
		return res
	}
	res = e.tubes.ScoreWindow(slug, w.Data)
	if res.HasTube {
		tol := e.TubeTolerance
		if tol <= 0 {
			tol = 1.5
		}
		res.Threshold = res.Threshold / 1.5 * tol // Calibrated already includes ×1.5 headroom; renormalize so tolerance=1 is the raw p95 bar
		res.Pass = res.Value <= res.Threshold
	}
	return res
}

// SetDropResets toggles silent dropping of live reset segments.
func (e *Engine) SetDropResets(drop bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.DropResets = drop
}

// GetDropResets reports the current drop-resets setting.
func (e *Engine) GetDropResets() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.DropResets
}

// SetMode selects the recognizer: "softmax", "tunnel", or "axis".
func (e *Engine) SetMode(mode string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	switch mode {
	case "tunnel", "axis":
		e.Mode = mode
	default:
		e.Mode = "softmax"
	}
}

// Axis-mode speed gate floors: segments weaker than this are not snaps.
const (
	axisMinPeakGyro  = 150.0 // °/s peak gyro magnitude
	axisMinPeakAccel = 0.8   // g peak world linear-accel magnitude
)

// axisGateOK applies the Axis-mode reject layers on top of relative
// confidence: (3) speed gate — peak gyro/accel floors — and (2) absolute
// Mahalanobis distance reject vs the winner's calibrated threshold.
// Near-origin garbage (slow pans, tiny wiggles) is closest to whichever
// class mean sits nearest the origin and would otherwise always win.
func axisGateOK(m *features.AxisModel, af []float64, top int) bool {
	if m == nil || len(af) < 10 {
		return true
	}
	peakA := math.Hypot(math.Hypot(af[3], af[4]), af[5])
	if af[9] < axisMinPeakGyro || peakA < axisMinPeakAccel {
		return false
	}
	if top >= 0 && top < len(m.DistThr) && m.DistThr[top] > 0 {
		if d := m.Distances(af); d != nil && top < len(d) && d[top] > m.DistThr[top] {
			return false
		}
	}
	return true
}

// SetNegatives marks classes that never fire (top-1 negative = UNKNOWN).
func (e *Engine) SetNegatives(m map[string]bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Negatives = m
}

// SetAxisModel swaps the world-axis LDA model (nil = axis mode falls back
// to softmax until the next Retrain fits one).
func (e *Engine) SetAxisModel(m *features.AxisModel) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.axisModel = m
}

// SetTwistPhi sets the current boot heading delta (radians about gravity)
// applied by axisFeatsFor for twist-versioned models. Maintained by the
// service from accumulated flat-still quaternions since boot.
func (e *Engine) SetTwistPhi(phi float64) {
	e.mu.Lock()
	e.twistPhi = phi
	e.mu.Unlock()
}

// axisFeatsFor computes axis features for a window, twist-corrected when
// the model is twist-versioned. Caller must hold e.mu (both call sites do).
func (e *Engine) axisFeatsFor(w pipeline.Window) []float64 {
	if e.axisModel != nil && e.axisModel.TwistVersion == features.AxisTwistVersion {
		return features.AxisFeaturesTwist(w.Data, e.twistPhi)
	}
	return features.AxisFeatures(w.Data)
}

// ClassNames returns the active class slugs in the same order as the probs
// slice returned by ClassifyOnce.
func (e *Engine) ClassNames() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Mode == "axis" && e.axisModel != nil && len(e.axisModel.Classes) > 0 {
		return append([]string(nil), e.axisModel.Classes...)
	}
	if e.model != nil && len(e.model.Classes) > 0 {
		return append([]string(nil), e.model.Classes...)
	}
	if e.axisModel != nil && len(e.axisModel.Classes) > 0 {
		return append([]string(nil), e.axisModel.Classes...)
	}
	return nil
}

// ClassifyOnce classifies one explicit window (manual "classify now").
func (e *Engine) ClassifyOnce(w pipeline.Window) (string, []float64, [][3]any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Mode == "axis" && e.axisModel != nil && len(e.axisModel.Classes) > 0 {
		af := e.axisFeatsFor(w)
		probs := e.axisModel.PredictProbs(af)
		ids := orderDesc(probs)
		res := [][3]any{}
		for i := 0; i < len(ids) && i < 3; i++ {
			res = append(res, [3]any{e.axisModel.Classes[ids[i]], probs[ids[i]], i})
		}
		name := ""
		if len(ids) > 0 && probs[ids[0]] > 0.05 && axisGateOK(e.axisModel, af, ids[0]) && !e.Negatives[e.axisModel.Classes[ids[0]]] {
			name = e.axisModel.Classes[ids[0]]
		}
		return name, probs, res
	}
	if e.Mode == "tunnel" && e.tubes != nil && e.model != nil && len(e.model.Classes) > 0 {
		probs, _, _ := e.tunnelClassifyLocked(w, e.model.Classes)
		ids := orderDesc(probs)
		res := [][3]any{}
		for i := 0; i < len(ids) && i < 3; i++ {
			res = append(res, [3]any{e.model.Classes[ids[i]], probs[ids[i]], i})
		}
		name := ""
		if len(ids) > 0 && probs[ids[0]] > 0.05 && !e.Negatives[e.model.Classes[ids[0]]] {
			name = e.model.Classes[ids[0]]
		}
		return name, probs, res
	}
	if e.model == nil || len(e.model.W) == 0 {
		return "", nil, nil
	}
	probs := e.model.Predict(windowToFeature(w))
	ids := orderDesc(probs)
	res := [][3]any{}
	for i := 0; i < len(ids) && i < 3; i++ {
		res = append(res, [3]any{e.model.Classes[ids[i]], probs[ids[i]], i})
	}
	name := ""
	if len(ids) > 0 && probs[ids[0]] > 0.05 && !e.Negatives[e.model.Classes[ids[0]]] {
		name = e.model.Classes[ids[0]]
	}
	return name, probs, res
}

func windowToFeature(w pipeline.Window) []float32 {
	return features.Build(w)
}

func orderDesc(p []float64) []int {
	idx := make([]int, len(p))
	for i := range idx {
		idx[i] = i
	}
	// small n: insertion sort
	for k := 1; k < len(idx); k++ {
		for j := k; j > 0 && p[idx[j]] > p[idx[j-1]]; j-- {
			idx[j], idx[j-1] = idx[j-1], idx[j]
		}
	}
	return idx
}
