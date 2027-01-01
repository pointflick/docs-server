package mlsvc

import (
	"fmt"
	"log"
	"math"
	"time"

	"gesture-visualiser/internal/imu"
	"gesture-visualiser/internal/ml/detect"
	"gesture-visualiser/internal/ml/features"
	"gesture-visualiser/internal/ml/pipeline"
	"gesture-visualiser/internal/ml/store"
)

// OnSample feeds one visualisation sample into ingest + segmenter.
// Conversion: accel g + gyro °/s pass through; seq + sensor timestamp ride
// along for gap detection / 100Hz-grid resampling in ingest.
func (s *Service) OnSample(sample imu.Sample) {
	ps := pipeline.Sample{
		Seq:   sample.Seq,
		AX:    float32(sample.AccelG.X),
		AY:    float32(sample.AccelG.Y),
		AZ:    float32(sample.AccelG.Z),
		TempC: 0,
	}
	if sample.SensorTimeSet {
		ps.Tms = sample.SensorTimeMs
	} else if sample.TimestampMs > 0 {
		ps.Tms = uint64(sample.TimestampMs)
	}
	if sample.GyroDps != nil {
		ps.GX = float32(sample.GyroDps.X)
		ps.GY = float32(sample.GyroDps.Y)
		ps.GZ = float32(sample.GyroDps.Z)
	}
	if sample.TemperatureC != nil {
		ps.TempC = float32(*sample.TemperatureC)
	}
	// Everything except temperature-as-feature and initial pose: firmware
	// gravity + orientation ride into the window alongside accel/gyro.
	if sample.Gravity != nil {
		ps.GravX = float32(sample.Gravity.X)
		ps.GravY = float32(sample.Gravity.Y)
		ps.GravZ = float32(sample.Gravity.Z)
		ps.HasGrav = true
	}
	if sample.Spatial != nil && sample.Spatial.Orientation != nil {
		q := sample.Spatial.Orientation
		ps.QW, ps.QX, ps.QY, ps.QZ = float32(q.W), float32(q.X), float32(q.Y), float32(q.Z)
		ps.HasQuat = true
	}

	// Boot-heading tracking for twist correction: heading is estimated
	// from the CURRENT still run (gyro <20 dps, any posture) — the rest
	// pause immediately before a gesture — and frozen at gesture onset.
	// A 30 s sliding average mixes rest headings from several previous
	// gestures (each ending at a different heading) and lags mid-session
	// heading changes (session 154303 collapse; session 164621 tracker
	// delta swinging ±150° trial-to-trial under averaging).
	if s.lastSampleTms > 0 && ps.Tms < s.lastSampleTms && s.lastSampleTms-ps.Tms > 1000 {
		s.bootStill = nil
		s.bootStillSince = 0
		s.bootTwistDelta = 0
		s.Det.SetTwistPhi(0)
		s.yawCapture = false
		s.yawCaptureState = "idle"
		s.yawCaptureSince = 0
	}
	if ps.HasQuat && ps.HasGrav {
		// Yaw-reset capture arming/timeout (device tms).
		if s.yawCapture {
			if s.yawCaptureSince == 0 {
				s.yawCaptureSince = ps.Tms
			} else if ps.Tms > s.yawCaptureSince && ps.Tms-s.yawCaptureSince > 15000 {
				s.yawCapture = false
				s.yawCaptureState = "failed"
			}
		}
		recomputeHeading := func() {
			if len(s.bootStill) < 20 || s.axisModel == nil || s.axisModel.TwistVersion != features.AxisTwistVersion {
				return
			}
			ref := s.bootStill[0].q
			var sumQ [4]float64
			var sumG [3]float64
			for _, smp := range s.bootStill {
				qq := smp.q
				if qq[0]*ref[0]+qq[1]*ref[1]+qq[2]*ref[2]+qq[3]*ref[3] < 0 {
					qq = [4]float64{-qq[0], -qq[1], -qq[2], -qq[3]}
				}
				for i := range sumQ {
					sumQ[i] += qq[i]
				}
				for i := range sumG {
					sumG[i] += smp.g[i]
				}
			}
			n4 := math.Sqrt(sumQ[0]*sumQ[0] + sumQ[1]*sumQ[1] + sumQ[2]*sumQ[2] + sumQ[3]*sumQ[3])
			gn2 := math.Sqrt(sumG[0]*sumG[0] + sumG[1]*sumG[1] + sumG[2]*sumG[2])
			if n4 > 1e-9 && gn2 > 1e-9 {
				mq := [4]float64{sumQ[0] / n4, sumQ[1] / n4, sumQ[2] / n4, sumQ[3] / n4}
				g := [3]float64{sumG[0] / gn2, sumG[1] / gn2, sumG[2] / gn2}
				if phi, ok := features.HeadingOfQuat(mq, g); ok {
					s.bootTwistDelta = features.WrapAngle(phi - s.axisModel.HeadRef)
					s.Det.SetTwistPhi(s.bootTwistDelta)
				}
			}
		}
		gm2 := float64(ps.GX)*float64(ps.GX) + float64(ps.GY)*float64(ps.GY) + float64(ps.GZ)*float64(ps.GZ)
		if gm2 < 400 {
			q := [4]float64{float64(ps.QW), float64(ps.QX), float64(ps.QY), float64(ps.QZ)}
			gw := features.QuatRotateVec(q, [3]float64{float64(ps.GravX), float64(ps.GravY), float64(ps.GravZ)})
			if gn := math.Sqrt(gw[0]*gw[0] + gw[1]*gw[1] + gw[2]*gw[2]); gn > 0.3 {
				gw = [3]float64{gw[0] / gn, gw[1] / gn, gw[2] / gn}
				s.bootStill = append(s.bootStill, bootStillSample{q: q, g: gw, tms: ps.Tms})
				s.bootStillSince++
				if len(s.bootStill) > 5000 { // long idle: keep only the recent tail of the run
					s.bootStill = append(s.bootStill[:0], s.bootStill[len(s.bootStill)-2500:]...)
				}
				if len(s.bootStill) >= 20 && s.bootStillSince >= 20 {
					s.bootStillSince = 0
					recomputeHeading()
				}
				// Yaw reset: 50 consecutive still samples post-click
				// (>=0.5s hold) finalise the capture from this run.
				if s.yawCapture && len(s.bootStill) >= 50 {
					recomputeHeading()
					s.yawCapture = false
					s.yawCaptureState = "done"
					s.yawCaptureDelta = s.bootTwistDelta
					s.yawCaptureTms = ps.Tms
				}
			}
		} else {
			// Motion onset: freeze heading from the just-ended still run.
			// A yaw capture that has not started a still run yet (user
			// still settling after clicking Calibrate) survives motion;
			// one interrupted mid-run (<50 still samples) aborts.
			abortCapture := s.yawCapture && len(s.bootStill) > 0
			recomputeHeading()
			s.bootStill = nil
			s.bootStillSince = 0
			if abortCapture {
				s.yawCapture = false
				s.yawCaptureState = "failed"
			}
		}
	}

	s.raw.Write(ps)  // persist everything (resets, unknowns, idle included)
	s.eval.Write(ps) // scoring/eval session raw capture (no-op when idle)
	s.lastSampleTms = ps.Tms
	s.Ing.Push(ps)
	if seg, done := s.Det.Observe(ps); done {
		go s.handleSegment(seg)
	}
	s.maybeEmitLive()
}

// ResetYaw arms an explicit yaw capture (Reset yaw button / external
// trigger via POST /api/ml/resetYaw): the current still run is discarded
// so repositioning before the click cannot contaminate the estimate,
// and heading is captured from the first >=50-sample still run after
// the request (OnSample finalises, state via Status yawCaptureState).
// The captured delta then freezes at the next gesture onset exactly
// like a tracker estimate, anchoring stillness-free flowing sequences.
func (s *Service) ResetYaw() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.axisModel == nil || s.axisModel.TwistVersion != features.AxisTwistVersion {
		return fmt.Errorf("no twist axis model fitted")
	}
	s.bootStill = nil
	s.bootStillSince = 0
	s.yawCapture = true
	s.yawCaptureSince = s.lastSampleTms // 0 arms on next sample
	s.yawCaptureReqMs = time.Now().UnixMilli()
	s.yawCaptureState = "capturing"
	return nil
}

// liveEmitInterval throttles ml_live classifications while detection is armed.
// 100 ms (was 200): halves tick quantization latency on live success.
const liveEmitInterval = 100 * time.Millisecond

// maybeEmitLive classifies the freshest window (throttled) and broadcasts
// ml_live so the Detect UI can show IDLE / gesture / UNKNOWN continuously,
// not only on segment completion.
func (s *Service) maybeEmitLive() {
	if !s.Det.Enabled {
		return
	}
	now := time.Now().UnixNano()
	last := s.liveLast.Load()
	if last != 0 && now-last < int64(liveEmitInterval) {
		return
	}
	if !s.liveLast.CompareAndSwap(last, now) {
		return
	}
	msg := map[string]any{
		"type":    "ml_live",
		"moving":  s.Det.SegmentActive(),
		"gesture": "",
		"top3":    nil,
	}
	// Classify the current open segment's window (same bounds as training)
	// rather than a sliding fixed-3s window, which misreads partial motions
	// (e.g. a throw's onset spike) as short gestures like flick.
	var w pipeline.Window
	var ok bool
	var segStart uint64
	if segStart = s.Det.SegmentStart(); segStart > 0 {
		// Segment identity for consumers (scoring dedupe / age gating):
		// the open segment's start device-ms, matching ml_segment startMs.
		msg["segStartMs"] = segStart
		if s.lastSampleTms > segStart {
			w, ok = s.Ing.ExtractWindowRange(detect.SegmentWindowStartSplit(segStart, s.Det.SegmentFromSplit()), s.lastSampleTms)
		}
	}
	if !ok {
		w, ok = s.Ing.ExtractWindow()
	}
	if ok {
		// Reset check uses the FULL window: quaternions at segment times
		// must not be clamped to burst-cropped rows (mid-return rows made
		// fresh gestures look like returns in session 161006).
		droppedReset := segStart > 0 && s.Det.GetDropResets() && s.isResetOfLast(w, segStart)
		// Re-anchor the live window on the main burst (lead-in and
		// trailing return phase cropped) so fused neighbours do not
		// dominate live features.
		w = burstCropWindow(w)
		name, probs, top3 := s.Det.ClassifyOnce(w)
		msg["gesture"] = name
		msg["top3"] = top3
		if classes := s.Det.ClassNames(); len(classes) == len(probs) && len(probs) > 0 {
			pm := make(map[string]float64, len(probs))
			for i, slug := range classes {
				pm[slug] = probs[i]
			}
			msg["probs"] = pm
		}
		if len(top3) > 0 {
			if g, _ := top3[0][0].(string); g != "" {
				msg["gesture"] = g
			}
			if p, ok := top3[0][1].(float64); ok {
				msg["confidence"] = p
			}
		}
		// Tube verdict for the (open-segment) winner: the UI tightens its
		// banner to OUTSIDE TUBE when the gate would veto this gesture.
		if slug, _ := msg["gesture"].(string); slug != "" {
			ts := s.Det.TubeCheck(slug, w)
			msg["tubePass"] = !ts.HasTube || ts.Pass
			msg["tubeReject"] = ts.HasTube && !ts.Pass
			msg["tubeScore"] = ts.Value
			msg["tubeThreshold"] = ts.Threshold
			msg["tubeInside"] = ts.InsideFrac
		}
		// Negative top-1 (absorbed garbage): flag so the UI can show the
		// red NEGATIVE banner instead of the generic UNKNOWN.
		if len(top3) > 0 {
			if g, _ := top3[0][0].(string); g != "" && s.Det.Negatives[g] {
				msg["negativeTop"] = g
			}
		}
		// Drop-resets (per-folder Model tab toggle): if the open segment
		// is the inverse return of the last fired action, flag it so the
		// banner stays IDLE instead of naming a gesture/UNKNOWN.
		if droppedReset {
			msg["droppedReset"] = true
		}
	}
	s.emit(msg)
}

// GestureKind returns the capture kind for a slug ("loop" default).
func (s *Service) GestureKind(slug string) string {
	gs, _ := s.St.List()
	for _, g := range gs {
		if g.Slug == slug {
			return store.NormalizeKind(g.Kind)
		}
	}
	return store.KindLoop
}

func (s *Service) handleSegment(seg detect.CompletedSegment) {
	start, end := seg.Start, seg.End
	s.mu.Lock()
	s.segStart, s.segEnd = start, end
	s.segStartSplit, s.segEndSplit = seg.StartSplit, seg.EndSplit
	recording, recSlug := s.recording, s.recSlug
	s.mu.Unlock()
	detOn := s.Det.Enabled
	if !recording && !detOn {
		return
	}
	if recording {
		// Action+reset capture: pair this segment with the next one (the
		// inverse/reset) so an apex pause can't split the gesture in two.
		// The reset only confirms/completes the cycle — training uses the
		// ACTION segment alone (window ends at the action's end), matching
		// what live detection sees for a single segment.
		winSeg := seg
		if s.GestureKind(recSlug) == store.KindActionReset {
			// Ignore tiny low-energy twitches during action+reset capture:
			// they would otherwise become a bogus held action and pop up
			// RESET NOW / save a junk rep.
			if seg.End-seg.Start < 180 && seg.PeakGyro < 60 {
				return
			}
			held, pair := s.holdForReset(recSlug, seg)
			if held {
				return // action held; waiting for the reset segment
			}
			if !s.isInversePair(pair, seg) {
				// Candidate looks like another action, not the inverse reset:
				// hold IT as the pending action and keep waiting for a reset.
				s.storePending(recSlug, seg)
				s.emit(map[string]any{"type": "ml_rec", "slug": recSlug, "status": "reset_rejected"})
				return
			}
			winSeg = pair
		}
		w, ok := s.Ing.ExtractWindowRange(detect.SegmentWindowStartSplit(winSeg.Start, winSeg.StartSplit), detect.SegmentWindowEndSplit(winSeg.End, winSeg.EndSplit))
		if !ok {
			// Never leave the UI stuck on RESET NOW after consuming a reset
			// candidate: resync the recording state so the user can retry.
			log.Printf("ml: segment window not available yet (start=%d end=%d)", start, end)
			s.emitRecSync(recSlug)
			return
		}
		s.saveRecordingRep(recSlug, w)
		return
	}
	w, ok := s.Ing.ExtractWindowRange(detect.SegmentWindowStartSplit(start, seg.StartSplit), detect.SegmentWindowEndSplit(end, seg.EndSplit))
	if !ok {
		log.Printf("ml: segment window not available yet (start=%d end=%d)", start, end)
		return
	}
	if detOn {
		from, to := detect.SegmentOccup(start, end, w.T0)
		s.Det.SetOccupancy(from, to, float64(w.T1-w.T0)/1000)
		s.handleDetectSegment(start, end, w, from, to, float64(w.T1-w.T0)/1000)
	}
}

// storePending holds a segment as the action half of an action+reset rep.
func (s *Service) storePending(slug string, seg detect.CompletedSegment) {
	s.mu.Lock()
	s.pending = &pendingReset{slug: slug, start: seg.Start, end: seg.End, startSplit: seg.StartSplit, endSplit: seg.EndSplit}
	s.mu.Unlock()
	s.emit(map[string]any{"type": "ml_rec", "slug": slug, "status": "awaiting_reset"})
}

// holdForReset implements action+reset pairing. held=true when the segment
// was held as the action half (caller must not save yet). When a pending
// action exists, this segment is a reset candidate: pending clears,
// held=false, and pair bounds the held action (caller verifies the
// candidate is actually inverse via isInversePair before saving).
func (s *Service) holdForReset(slug string, seg detect.CompletedSegment) (held bool, pair detect.CompletedSegment) {
	s.mu.Lock()
	if s.pending == nil {
		s.mu.Unlock()
		s.storePending(slug, seg)
		return true, seg
	}
	p := s.pending
	s.pending = nil
	s.mu.Unlock()
	return false, detect.CompletedSegment{Start: p.start, End: p.end, StartSplit: p.startSplit, EndSplit: p.endSplit}
}

// netGyroIntegral sums gyro over a window (100 Hz grid) per axis, degrees.
func netGyroIntegral(w pipeline.Window) [3]float64 {
	var net [3]float64
	for _, row := range w.Data {
		if len(row) > 5 {
			for a := 0; a < 3; a++ {
				net[a] += float64(row[3+a]) * 0.01
			}
		}
	}
	return net
}

// isInverseRotation reports whether candidate net rotation roughly opposes
// the action's (dot product < 0). Near-zero rotations can't be judged and
// always pass, so translation-dominant gestures aren't blocked.
func isInverseRotation(action, candidate [3]float64) bool {
	mag := func(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }
	if mag(action) < 5 || mag(candidate) < 5 {
		return true
	}
	return action[0]*candidate[0]+action[1]*candidate[1]+action[2]*candidate[2] < 0
}

// isInversePair extracts both segment windows and checks the second is the
// inverse of the first. Extraction failure accepts the pair (don't lose reps).
func (s *Service) isInversePair(a, b detect.CompletedSegment) bool {
	aw, ok1 := s.Ing.ExtractWindowRange(detect.SegmentWindowStartSplit(a.Start, a.StartSplit), detect.SegmentWindowEndSplit(a.End, a.EndSplit))
	bw, ok2 := s.Ing.ExtractWindowRange(detect.SegmentWindowStartSplit(b.Start, b.StartSplit), detect.SegmentWindowEndSplit(b.End, b.EndSplit))
	if !ok1 || !ok2 {
		return true
	}
	return isInverseRotation(netGyroIntegral(aw), netGyroIntegral(bw))
}

// flushPendingReset saves a held action segment alone (recording stopped
// before a reset arrived).
func (s *Service) flushPendingReset(slug string, end uint64) {
	s.mu.Lock()
	p := s.pending
	if p == nil || p.end != end || p.slug != slug || !s.recording {
		s.mu.Unlock()
		return
	}
	s.pending = nil
	s.mu.Unlock()
	w, ok := s.Ing.ExtractWindowRange(detect.SegmentWindowStartSplit(p.start, p.startSplit), detect.SegmentWindowEndSplit(end, p.endSplit))
	if !ok {
		log.Printf("ml: pending action window not available (end=%d)", end)
		return
	}
	s.saveRecordingRep(slug, w)
}

// isResetOfLast reports whether window w (open segment starting at
// segStart) is the inverse return of the last fired action — the same
// test handleDetectSegment uses at segment completion. Used by the live
// banner when drop-resets is on.
func (s *Service) isResetOfLast(w pipeline.Window, segStart uint64) bool {
	s.mu.RLock()
	prevTop, prevNet, prevEnd, has := s.lastDetTop, s.lastDetNet, s.lastDetEnd, s.hasLastDet
	prevStartQuat, prevEndQuat, prevOK := s.lastDetStartQuat, s.lastDetEndQuat, s.lastDetQuatOK
	s.mu.RUnlock()
	if !has {
		return false
	}
	candStartQuat, candOK := windowQuatAt(w, segStart)
	return shouldSuppressAsReset(prevTop, prevNet, netGyroIntegral(w), s.GestureKind(prevTop), prevEnd, segStart, prevStartQuat, prevEndQuat, prevOK, candStartQuat, candOK)
}

// windowQuatAt returns the normalized quaternion of the window row
// nearest device-time tms (window rows are a 100 Hz grid from w.T0).
func windowQuatAt(w pipeline.Window, tms uint64) ([4]float64, bool) {
	if len(w.Data) == 0 || tms < w.T0 {
		return [4]float64{}, false
	}
	idx := int((tms - w.T0) / 10)
	if idx >= len(w.Data) {
		idx = len(w.Data) - 1
	}
	row := w.Data[idx]
	if len(row) < 13 {
		return [4]float64{}, false
	}
	q := [4]float64{float64(row[9]), float64(row[10]), float64(row[11]), float64(row[12])}
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n < 0.5 {
		return [4]float64{}, false
	}
	for i := range q {
		q[i] /= n
	}
	return q, true
}

// windowQuat returns the normalized quaternion (channels 9-12) of the
// first (last=false) or last (last=true) row, if present and sane.
func windowQuat(w pipeline.Window, last bool) ([4]float64, bool) {
	if len(w.Data) == 0 {
		return [4]float64{}, false
	}
	row := w.Data[0]
	if last {
		row = w.Data[len(w.Data)-1]
	}
	if len(row) < 13 {
		return [4]float64{}, false
	}
	q := [4]float64{float64(row[9]), float64(row[10]), float64(row[11]), float64(row[12])}
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n < 0.5 {
		return [4]float64{}, false
	}
	for i := range q {
		q[i] /= n
	}
	return q, true
}

func quatAbsDot(a, b [4]float64) float64 {
	d := a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3]
	if d < 0 {
		return -d
	}
	return d
}

// resetReturnDot is the |dot| above which two orientations count as the
// same (dot = cos(angle/2); 0.90 ≈ within ~52°).
const resetReturnDot = 0.90

// shouldSuppressAsReset reports whether candidate net rotation is the
// inverse return of the previous detected action+reset gesture. Both
// rotations must be substantial (>15°) so tiny motions never suppress.
//
// Orientation disambiguation (when quaternions are available): a genuine
// return segment begins where the previous segment ended — at the apex,
// displaced from the previous segment's start orientation — and the
// previous segment must itself have ended displaced (its window did not
// already contain the return). A fresh gesture performed after returning
// to rest begins near the previous segment's start instead and must NOT
// suppress. (Comparing candidate *end* orientation to prev start was
// wrong: any gesture that returns to rest, including a fresh opposite
// one, ends near prev start and got swallowed — session 155342's
// immediate left->right follow-ups.)
func shouldSuppressAsReset(prevTop string, prevNet, candNet [3]float64, prevKind string, prevEnd, candStart uint64, prevStartQuat, prevEndQuat [4]float64, prevQuatOK bool, candStartQuat [4]float64, candQuatOK bool) bool {
	if prevTop == "" || prevKind != store.KindActionReset {
		return false
	}
	// A reset belongs to the action right before it; an inverse motion much
	// later is a standalone gesture, not this pair's reset.
	if prevEnd > 0 && candStart > prevEnd && candStart-prevEnd > 10000 {
		return false
	}
	mag := func(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }
	if mag(prevNet) < 15 || mag(candNet) < 15 {
		return false
	}
	// Opposition must be genuine alignment, not a sign technicality:
	// true opposite pairs (left<->right, up<->down) have net-gyro cosine
	// ≈ -0.9, while cross pairs (e.g. down->right, left->up) sit near 0
	// and must never suppress on net alone.
	dot := prevNet[0]*candNet[0] + prevNet[1]*candNet[1] + prevNet[2]*candNet[2]
	if dot/(mag(prevNet)*mag(candNet)) >= -0.5 {
		return false
	}
	// Orientation disambiguation (see doc comment). Missing quats fall
	// back to net-only behaviour.
	if prevQuatOK && candQuatOK {
		prevDisplaced := quatAbsDot(prevStartQuat, prevEndQuat) < resetReturnDot
		candContinues := quatAbsDot(candStartQuat, prevEndQuat) >= resetReturnDot
		if !prevDisplaced || !candContinues {
			return false
		}
	}
	return true
}

// handleDetectSegment classifies a completed segment for live detection.
// If it is the inverse reset of the previous action+reset gesture, the
// normal detection event is suppressed (the reset must not be reported as
// its parent action, nor as an unrelated action); instead ml_reset is
// emitted so the UI can show RESET OF <gesture>. The backend still tracks
// the pairing internally (lastDet*), so a later standalone inverse gesture
// (not following its pair) detects normally.
func (s *Service) handleDetectSegment(start, end uint64, w pipeline.Window, occFrom, occTo, occDur float64) {
	// Orientations at the exact segment bounds from the FULL window,
	// before burst cropping clamps rows (mid-return rows made fresh
	// gestures look like returns — session 161006).
	candStartQuat, candQuatOK := windowQuatAt(w, start)
	startQuat, startQuatOK := candStartQuat, candQuatOK
	endQuat, endQuatOK := windowQuatAt(w, end)
	// Same burst anchoring as live ticks: fused lead-ins and trailing
	// return phases must not enter the features.
	w = burstCropWindow(w)
	candNet := netGyroIntegral(w)
	classifiedName, probs, candTop3 := s.Det.ClassifyOnce(w)
	var probsMap map[string]float64
	if classes := s.Det.ClassNames(); len(classes) == len(probs) && len(probs) > 0 {
		probsMap = make(map[string]float64, len(probs))
		for i, slug := range classes {
			probsMap[slug] = probs[i]
		}
	}
	candTop, candConf := "", 0.0
	if len(candTop3) > 0 {
		if g, _ := candTop3[0][0].(string); g != "" {
			candTop = g
		}
		if p, ok := candTop3[0][1].(float64); ok {
			candConf = p
		}
	}

	// Tube gate for reset pairing: a vetoed candidate must not become a
	// pending action (mirrors AnalyzeSegment's fire gate).
	tubePass := true
	if candTop != "" {
		ts := s.Det.TubeCheck(candTop, w)
		tubePass = !ts.HasTube || ts.Pass
	}

	s.mu.Lock()
	prevTop, prevNet, prevKind, prevEnd := s.lastDetTop, s.lastDetNet, s.GestureKind(s.lastDetTop), s.lastDetEnd
	suppress := s.hasLastDet && shouldSuppressAsReset(prevTop, prevNet, candNet, prevKind, prevEnd, start, s.lastDetStartQuat, s.lastDetEndQuat, s.lastDetQuatOK, candStartQuat, candQuatOK)
	if suppress {
		s.hasLastDet = false
		s.lastDetTop = ""
	} else if candTop != "" && candConf >= s.Det.Threshold && (tubePass || (classifiedName == "" && !s.Det.Negatives[candTop])) {
		// Fired segments become pending actions. Confident-but-axis-gated
		// candidates (name suppressed by speed/distance gate, not tube or
		// negative) are tracked too — for reset suppression only — so
		// their return segment doesn't fire as the opposite gesture
		// ("left gated, return fires right"). Sub-threshold top-1s are
		// still excluded: tracking those created phantom pairings (e.g. a
		// soft flick read after a throw made the throw's return a
		// "reset of flick").
		s.lastDetTop, s.lastDetNet, s.lastDetEnd, s.hasLastDet = candTop, candNet, end, true
		s.lastDetStartQuat, s.lastDetEndQuat, s.lastDetQuatOK = startQuat, endQuat, startQuatOK && endQuatOK
	}
	s.mu.Unlock()

	// Per-segment decision record (window + verdict + scores) for every
	// completed segment — fired or not. Also broadcast it as ml_segment so
	// consumers that need the raw model verdict for every motion (prompted
	// scoring sessions) see gated/reset/negative segments too.
	verdict, gesture := "unknown", ""
	switch {
	case suppress && s.Det.GetDropResets():
		verdict = "dropped-reset"
	case suppress:
		verdict = "reset"
	case classifiedName != "" && candConf >= s.Det.Threshold && tubePass:
		verdict, gesture = "fired", candTop
	case candTop != "" && candConf >= s.Det.Threshold && !tubePass:
		verdict = "tube-reject"
	case classifiedName == "" && candTop != "":
		verdict = "axis-gate"
	}
	s.recordSegment(start, end, w, verdict, gesture, candTop, candConf, candTop3)
	segMsg := map[string]any{
		"type":       "ml_segment",
		"startMs":    start,
		"endMs":      end,
		"durMs":      end - start,
		"gesture":    candTop,
		"confidence": candConf,
		"top3":       candTop3,
		"verdict":    verdict,
		"mode":       s.Det.Mode,
	}
	if probsMap != nil {
		segMsg["probs"] = probsMap
	}
	if candTop != "" && s.Det.Negatives[candTop] {
		segMsg["negativeTop"] = candTop
	}
	if !tubePass {
		segMsg["tubeReject"] = true
	}
	s.emit(segMsg)

	if suppress {
		if s.Det.GetDropResets() {
			// Per-folder "drop resets": silently discard the return
			// segment — no RESET OF banner, no history entry. Pairing
			// state was already cleared under the lock above.
			return
		}
		s.logResetDetection(prevTop, candTop, candTop3, occFrom, occTo, occDur)
		s.emit(map[string]any{"type": "ml_reset", "of": prevTop, "gesture": candTop, "top3": candTop3})
		return
	}
	s.Det.AnalyzeSegment(w, s.modelSlugs())
}

// emitRecSync re-emits the current recording state (without resetting the
// count) so the UI can recover from a dropped candidate.
func (s *Service) emitRecSync(slug string) {
	s.mu.RLock()
	recording, done, target := s.recording, s.recDone, s.recTarget
	s.mu.RUnlock()
	if !recording {
		return
	}
	s.emit(map[string]any{"type": "ml_rec", "slug": slug, "done": done, "target": target, "status": "recording"})
}

func (s *Service) saveRecordingRep(slug string, w pipeline.Window) {
	meta, err := s.St.SaveRep(slug, w)
	if err != nil {
		log.Printf("ml SaveRep: %v", err)
		return
	}
	s.mu.Lock()
	s.recDone++
	done, target := s.recDone, s.recTarget
	finished := s.recSingle || (target > 0 && done >= target)
	if finished {
		s.recording = false
	}
	currentSlug := s.recSlug
	s.mu.Unlock()

	s.emit(map[string]any{"type": "ml_rec", "slug": currentSlug, "done": done, "target": target, "status": "rep"})
	s.emit(map[string]any{"type": "ml_rep", "slug": slug, "total": len(s.St.Reps(slug)), "meta": meta})
	s.scheduleRetrain()
	if finished {
		s.emit(map[string]any{"type": "ml_rec", "slug": currentSlug, "done": done, "target": target, "status": "done"})
	}
}

// ---- gestures / reps ----

func (s *Service) StartRecord(slug string, target int, single bool) error {
	s.mu.Lock()
	if s.recording {
		s.mu.Unlock()
		return fmt.Errorf("already recording %s", s.recSlug)
	}
	found := false
	for _, g := range s.slugList() {
		if g == slug {
			found = true
			break
		}
	}
	if !found {
		s.mu.Unlock()
		return fmt.Errorf("unknown gesture %q", slug)
	}
	s.pending = nil
	s.recording, s.recSlug, s.recTarget, s.recSingle, s.recDone = true, slug, target, single, 0
	s.mu.Unlock()
	s.emit(map[string]any{"type": "ml_rec", "slug": slug, "done": 0, "target": target, "status": "recording"})
	return nil
}

func (s *Service) StopRecord() {
	s.mu.Lock()
	if !s.recording {
		s.mu.Unlock()
		return
	}
	p := s.pending
	s.mu.Unlock()
	// A held action segment (no reset yet) is saved alone rather than lost.
	if p != nil {
		s.flushPendingReset(p.slug, p.end)
	}
	s.mu.Lock()
	slug, done := s.recSlug, s.recDone
	s.recording = false
	s.pending = nil
	s.mu.Unlock()
	s.emit(map[string]any{"type": "ml_rec", "slug": slug, "done": done, "target": 0, "status": "stopped"})
}

func (s *Service) RecordingActive() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recording
}

// ---- training / classification ----
