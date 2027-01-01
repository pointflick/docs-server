package mlsvc

import (
	"encoding/json"
	"math"
	"time"

	"gesture-visualiser/internal/ml/detect"
	"gesture-visualiser/internal/ml/features"
	"gesture-visualiser/internal/ml/model"
	"gesture-visualiser/internal/ml/pipeline"
	"gesture-visualiser/internal/ml/store"
)

func (s *Service) Retrain(withCV bool) {
	// Auto-retrains (rep captures/deletes, folder ops) skip CV: 5-fold CV
	// costs ~5x the fit itself and, queued per rep during a training
	// session, pegged a CPU core for tens of seconds (UI/BLE sluggishness).
	// Manual Retrain button passes withCV=true for a fresh CV number;
	// auto-retrains carry the previous CV forward.
	s.trainMu.Lock()
	defer s.trainMu.Unlock()
	s.mu.RLock()
	activeSnapshot := s.activeFolder
	prevCV := 0.0
	if s.model != nil {
		prevCV = s.model.AccCV
	}
	s.mu.RUnlock()
	slugs := s.modelSlugs() // active folder subset (all when none active)
	if len(slugs) == 0 {
		return
	}
	windows, labels, err := s.St.LoadDataset(slugs)
	if err != nil || len(windows) == 0 {
		return
	}
	feats := make([][]float32, len(windows))
	for i := range windows {
		feats[i] = features.Build(pipeline.Window{Data: windows[i]})
	}
	labelIdx := make([]int, len(labels))
	for i, slug := range labels {
		for j, g := range slugs {
			if slug == g {
				labelIdx[i] = j
				break
			}
		}
	}

	m := model.New(model.Classes(slugs))
	m.FitNorm(feats)
	m.Train(feats, labelIdx, 200, 0.02)
	analyses, sils := m.Analyze(feats, labelIdx)
	if withCV {
		m.AccCV = m.CrossValidate(feats, labelIdx)
	} else {
		m.AccCV = prevCV
	}

	if b, err := json.Marshal(m); err == nil {
		_ = s.St.SaveModel(b)
	}

	// Fit tube envelopes alongside the classifier (reject gate only).
	tm := fitTubesFromWindows(windows, labels, s.St.TunnelParams(s.activeFolder))

	// Fit the world-axis LDA alongside (flip-invariant directional mode).
	// Twist-normalised: each rep is corrected by its own heading delta
	// vs the circular-mean reference heading across reps, so reps recorded
	// under different boot headings share one canonical frame. Live
	// windows are corrected by the current boot heading delta instead
	// (see Service.OnSample boot tracking).
	headings := make([]float64, len(windows))
	haveHeading := make([]bool, len(windows))
	var hsx, hsy float64
	for i := range windows {
		if phi, ok := features.WindowHeading(windows[i]); ok {
			headings[i] = phi
			haveHeading[i] = true
			hsx += math.Cos(phi)
			hsy += math.Sin(phi)
		}
	}
	headRef := 0.0
	if hsx != 0 || hsy != 0 {
		headRef = math.Atan2(hsy, hsx)
	}
	axisFeats := make([][]float64, len(windows))
	for i := range windows {
		delta := 0.0
		if haveHeading[i] {
			delta = features.WrapAngle(headings[i] - headRef)
		}
		axisFeats[i] = features.AxisFeaturesTwist(windows[i], delta)
	}
	am := features.FitAxisLDA(axisFeats, labelIdx, slugs)
	am.HeadRef = headRef
	if b, err := json.Marshal(am); err == nil {
		_ = s.St.SaveAxisModel(b)
	}

	// Discard stale results: if the active folder changed mid-retrain, a
	// newer Retrain owns the model/tubes now.
	s.mu.RLock()
	stale := s.activeFolder != activeSnapshot
	s.mu.RUnlock()
	if stale {
		return
	}

	s.mu.Lock()
	s.model = m
	s.axisModel = am
	s.tubes = tm
	s.lastReport = map[string]any{
		"type":        "ml_model",
		"class":       slugs,
		"accuracy":    m.AccCV,
		"accTrain":    m.AccTrain,
		"loss":        m.TrainLoss,
		"silhouette":  sils,
		"repAnalysis": analyses,
		"reps":        s.repsBySlug(),
		"tube":        s.tubeSummaryLocked(),
	}
	report := s.lastReport
	s.mu.Unlock()

	s.Det.UpdateModel(m)
	s.Det.SetNegatives(s.negativeSet(slugs))
	s.Det.SetAxisModel(am)
	s.Det.UpdateTubes(tm, s.Det.TubeEnabled, s.Det.TubeTolerance)
	s.emit(report)
}

func (s *Service) repsBySlug() map[string][]store.RepMeta {
	out := map[string][]store.RepMeta{}
	for _, g := range s.slugList() {
		out[g] = s.St.Reps(g)
	}
	return out
}

// ClassifyOnce classifies the last completed segment's window (same anchoring
// as training/detection), falling back to the freshest window.
func (s *Service) ClassifyOnce() (string, [][3]any, []float32, pipeline.Window) {
	s.mu.RLock()
	segStart, segEnd := s.segStart, s.segEnd
	segStartSplit, segEndSplit := s.segStartSplit, s.segEndSplit
	s.mu.RUnlock()

	var w pipeline.Window
	var ok bool
	if segEnd > 0 && segStart > 0 && segStart <= segEnd {
		w, ok = s.Ing.ExtractWindowRange(detect.SegmentWindowStartSplit(segStart, segStartSplit), detect.SegmentWindowEndSplit(segEnd, segEndSplit))
	}
	if !ok {
		w, ok = s.Ing.ExtractWindow()
	}
	if !ok {
		return "", nil, nil, w
	}
	name, _, top3 := s.Det.ClassifyOnce(w)
	return name, top3, features.Build(w), w
}

func (s *Service) SetDetect(on bool, threshold *float64) {
	s.Det.SetEnabled(on, threshold)
}

func (s *Service) ResetCounts() { s.Det.ResetCounts() }

// Status summarizes ML state for /api/status embedding.
func (s *Service) Status() map[string]any {
	s.mu.RLock()
	recording := s.recording
	recSlug, recDone, recTarget := s.recSlug, s.recDone, s.recTarget
	report := s.lastReport
	m := s.model
	twistDeg := s.bootTwistDelta * 180 / math.Pi
	bootStillN := len(s.bootStill)
	yawState := s.yawCaptureState
	if yawState == "" {
		yawState = "idle"
	}
	// Wall-clock timeout for a capture that never got samples (BLE drop
	// mid-hold): device-tms timeout in OnSample covers the streaming case.
	if yawState == "capturing" && s.yawCaptureReqMs > 0 && time.Now().UnixMilli()-s.yawCaptureReqMs > 15000 {
		yawState = "failed"
	}
	yawCapturedDeg := s.yawCaptureDelta * 180 / math.Pi
	s.mu.RUnlock()

	folders, activeFolder := s.FoldersWithCounts()
	status := map[string]any{
		"recording":        recording,
		"detect":           s.Det.Enabled,
		"threshold":        s.Det.Threshold,
		"tube":             s.tubeSummaryLocked(), // s.mu RLocked above (Status holds RLock)
		"folders":          folders,
		"activeFolder":     activeFolder,
		"modelMode":        s.ModelMode(),
		"tunnelParams":     s.TunnelParams(),
		"allMode":          s.AllMode(),
		"allDropResets":    s.AllDropResets(),
		"twistDeltaDeg":    twistDeg, // current boot heading delta applied to axis features (0 = unlocked/aligned)
		"bootStillSamples": bootStillN,
		"yawCaptureState":  yawState, // idle | capturing | done | failed (explicit yaw reset via Calibrate)
		"yawCaptureDeltaDeg": func() any {
			if yawState == "done" {
				return yawCapturedDeg
			}
			return nil
		}(),
		"negativeMarks": s.NegativeMarks(),
		"negatives": func() []string {
			var out []string
			for k := range s.negativeSet(s.modelSlugs()) {
				out = append(out, k)
			}
			return out
		}(),
		"ingest": s.Ing.Stats(),
	}
	if recording {
		status["recSlug"], status["recDone"], status["recTarget"] = recSlug, recDone, recTarget
	}
	if report != nil {
		status["model"] = report
	} else if m != nil && len(m.W) > 0 {
		status["model"] = map[string]any{
			"class": m.Classes, "accuracy": m.AccCV,
			"accTrain": m.AccTrain, "loss": m.TrainLoss, "silhouette": m.Silhouette,
		}
	}
	return status
}
