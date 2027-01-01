package mlsvc

import (
	"gesture-visualiser/internal/ml/tube"
)

// fitTubesFromWindows groups dataset windows by label and fits envelopes.
func fitTubesFromWindows(windows [][][]float32, labels []string, p tube.Params) *tube.Model {
	bySlug := map[string][][][]float32{}
	for i, w := range windows {
		bySlug[labels[i]] = append(bySlug[labels[i]], w)
	}
	return tube.FitParams(bySlug, p)
}

// refreshTubesFromStore refits tubes from the on-disk dataset (startup path;
// Retrain refits from its in-memory dataset instead).
func (s *Service) refreshTubesFromStore() {
	slugs := s.modelSlugs()
	if len(slugs) == 0 {
		return
	}
	windows, labels, err := s.St.LoadDataset(slugs)
	if err != nil || len(windows) == 0 {
		return
	}
	tm := fitTubesFromWindows(windows, labels, s.St.TunnelParams(s.activeFolder))
	s.mu.Lock()
	s.tubes = tm
	s.mu.Unlock()
	if s.Det != nil {
		s.Det.UpdateTubes(tm, s.Det.TubeEnabled, s.Det.TubeTolerance)
	}
}

// TunnelParams returns the tunings for the active folder.
func (s *Service) TunnelParams() tube.Params {
	return s.St.TunnelParams(s.activeFolder)
}

// TunnelParamsFor returns the tunings for any folder ("" = all).
func (s *Service) TunnelParamsFor(folder string) tube.Params {
	return s.St.TunnelParams(folder)
}

// SetTunnelParams persists tunings for a folder and refits tubes live
// when that folder is the active set.
func (s *Service) SetTunnelParams(folder string, p tube.Params) error {
	if err := s.St.SetTunnelParams(folder, p); err != nil {
		return err
	}
	if folder == s.activeFolder {
		go s.refreshTubesFromStore()
	}
	return nil
}

// effectiveThreshold mirrors detect.tubeCheckLocked's renormalization:
// tolerance 1.5 == the calibrated bar as fitted.
func effectiveThreshold(calibrated, tolerance float64) float64 {
	if tolerance <= 0 {
		tolerance = 1.5
	}
	return calibrated / 1.5 * tolerance
}

// TubeStatus summarizes the gate for /api/ml/tube + /api/status.
// Caller must NOT hold s.mu (it RLocks itself).
func (s *Service) TubeStatus() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tubeSummaryLocked()
}

// tubeSummaryLocked requires s.mu held (read).
func (s *Service) tubeSummaryLocked() map[string]any {
	enabled, tol := true, 1.5
	if s.Det != nil {
		enabled, tol = s.Det.TubeEnabled, s.Det.TubeTolerance
	}
	out := map[string]any{
		"enabled":   enabled,
		"tolerance": tol,
		"gestures":  []any{},
	}
	if s.tubes == nil {
		return out
	}
	gs := make([]any, 0, len(s.tubes.Gestures))
	for slug, gt := range s.tubes.Gestures {
		gs = append(gs, map[string]any{
			"slug": slug, "reps": gt.Reps,
			"calibrated": gt.Calibrated,
			"threshold":  effectiveThreshold(gt.Calibrated, tol),
		})
	}
	out["gestures"] = gs
	return out
}

// SetTube toggles the tube reject gate and/or its tolerance multiplier.
func (s *Service) SetTube(enabled bool, tolerance float64) {
	if s.Det != nil {
		s.Det.SetTube(enabled, tolerance)
	}
}
