package mlsvc

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gesture-visualiser/internal/ml/detect"
	"gesture-visualiser/internal/ml/pipeline"
)

// Training-mode harvest: prompt-labelled segments captured during Device
// Selection scoring sessions become training reps, so the model learns the
// gestures as actually performed in use (posture, segmentation, windows)
// rather than as performed in a dedicated recording pass. Labels come from
// the prompt the user was shown, not from the model's own prediction.
//
// Filters (negatives / low motion / resets never become reps):
//   - verdict dropped-reset/reset/tube-reject: rejected outright (return
//     phases and vetoed garbage must not be labelled with the prompt).
//   - segment duration outside [250, 2000] ms: micro-jerks and fused
//     multi-attempt segments are rejected.
//   - peak gyro < 250 dps: low-motion attempts are rejected (prompt stays,
//     user redoes).
//   - burst duration (peak-containing >=100 dps run, gaps <150 ms allowed)
//     outside [150, 1500] ms: rejected.
// The saved window is burst-cropped (200 ms pre-roll / 400 ms pad around
// the burst, same anchors as training windows) so lead-in/return phases
// outside the burst never enter the rep.

const (
	harvestMinSegMs    = 250
	harvestMaxSegMs    = 2000
	harvestMinPeakDps  = 250.0
	harvestBurstThresh = 100.0 // dps
	harvestBurstGapFr  = 15    // 100 Hz grid frames (150 ms) allowed below thresh inside a burst
	harvestMinBurstMs  = 150
	harvestMaxBurstMs  = 1500
	harvestPreRollFr   = 20 // 200 ms at 100 Hz
	harvestEndPadFr    = 40 // 400 ms at 100 Hz
)

// burstCropWindow re-anchors a classification window to the
// peak-containing burst (200 ms pre-roll / 400 ms pad, the same anchors
// harvest reps use): lead-in motion before the burst (previous gesture's
// tail, prep movement) and trailing return-phase motion after it are cut
// from the features. Segmenter untouched — pure window-level cropping.
// Offline replay across six sessions: +16/298 segment classifications vs
// the previous lead-only trim, with no session regressing by more than 1.
func burstCropWindow(w pipeline.Window) pipeline.Window {
	if len(w.Data) < 80 {
		return w
	}
	mags := make([]float64, len(w.Data))
	for i, row := range w.Data {
		if len(row) >= 6 {
			mags[i] = math.Sqrt(float64(row[3]*row[3] + row[4]*row[4] + row[5]*row[5]))
		}
	}
	bStart, bEnd, _, peak := harvestBurstCrop(mags)
	if peak < harvestBurstThresh {
		return w
	}
	start := bStart - harvestPreRollFr
	if start < 0 {
		start = 0
	}
	end := bEnd + harvestEndPadFr
	if end >= len(w.Data) {
		end = len(w.Data) - 1
	}
	if start == 0 && end == len(w.Data)-1 {
		return w
	}
	sub := w
	sub.Data = w.Data[start : end+1]
	sub.T0 = w.T0 + uint64(start*10)
	if w.RawCount > 0 {
		sub.RawCount = max(1, w.RawCount*len(sub.Data)/len(w.Data))
	}
	return sub
}

// HarvestResult reports the outcome of one harvest attempt.
type HarvestResult struct {
	OK       bool    `json:"ok"`
	Reason   string  `json:"reason,omitempty"`
	Slug     string  `json:"slug"`
	RepID    int     `json:"id,omitempty"`
	Staged   bool    `json:"staged,omitempty"` // true when held in staging pending the keep/discard choice
	PeakGyro float64 `json:"peakGyro,omitempty"`
	BurstMs  int     `json:"burstMs,omitempty"`
}

// harvestBurstCrop finds the burst containing the peak gyro row in mags
// (100 Hz grid): contiguous rows >= harvestBurstThresh, bridging gaps of
// fewer than harvestBurstGapFr below-threshold rows. Returns inclusive
// burst bounds and the peak row/value.
func harvestBurstCrop(mags []float64) (start, end, peakIdx int, peak float64) {
	peakIdx = -1
	for i, m := range mags {
		if m > peak {
			peak, peakIdx = m, i
		}
	}
	if peakIdx < 0 {
		return 0, -1, -1, 0
	}
	start, end = peakIdx, peakIdx
	// Expand left/right across >=thresh rows, bridging short dips.
	for {
		i := start - 1
		gap := 0
		for i >= 0 && mags[i] < harvestBurstThresh {
			gap++
			i--
			if gap >= harvestBurstGapFr {
				break
			}
		}
		if i < 0 || gap >= harvestBurstGapFr {
			break
		}
		start = i
	}
	for {
		i := end + 1
		gap := 0
		for i < len(mags) && mags[i] < harvestBurstThresh {
			gap++
			i++
			if gap >= harvestBurstGapFr {
				break
			}
		}
		if i >= len(mags) || gap >= harvestBurstGapFr {
			break
		}
		end = i
	}
	return start, end, peakIdx, peak
}

// HarvestRep extracts, filters and saves one prompt-labelled segment as a
// training rep for slug. verdict is the segment's live verdict
// (fired|axis-gate|unknown|reset|dropped-reset|tube-reject). With a
// non-empty sessionID the rep is staged under data/staged/<sessionID>/
// instead of entering the store (no retrain until CommitStaged).
func (s *Service) HarvestRep(sessionID, slug string, startMs, endMs uint64, verdict string) (HarvestResult, error) {
	res := HarvestResult{Slug: slug}
	switch verdict {
	case "dropped-reset", "reset", "tube-reject":
		res.Reason = "verdict-" + verdict
		return res, nil
	}
	if slug == "" {
		return res, fmt.Errorf("slug required")
	}
	dur := int64(endMs) - int64(startMs)
	if dur < harvestMinSegMs || dur > harvestMaxSegMs {
		res.Reason = fmt.Sprintf("duration-%dms", dur)
		return res, nil
	}
	s.mu.RLock()
	startSplit, endSplit := s.segStartSplit, s.segEndSplit
	s.mu.RUnlock()
	w, ok := s.Ing.ExtractWindowRange(
		detect.SegmentWindowStartSplit(startMs, startSplit),
		detect.SegmentWindowEndSplit(endMs, endSplit))
	if !ok || len(w.Data) == 0 {
		res.Reason = "window-unavailable"
		return res, nil
	}
	mags := make([]float64, len(w.Data))
	for i, row := range w.Data {
		if len(row) >= 6 {
			mags[i] = math.Sqrt(float64(row[3]*row[3] + row[4]*row[4] + row[5]*row[5]))
		}
	}
	bStart, bEnd, _, peak := harvestBurstCrop(mags)
	res.PeakGyro = peak
	if peak < harvestMinPeakDps {
		res.Reason = fmt.Sprintf("low-motion-%.0fdps", peak)
		return res, nil
	}
	burstMs := (bEnd - bStart + 1) * 10
	res.BurstMs = burstMs
	if burstMs < harvestMinBurstMs || burstMs > harvestMaxBurstMs {
		res.Reason = fmt.Sprintf("burst-%dms", burstMs)
		return res, nil
	}
	// Burst-crop with the standard training anchors (200 ms / 400 ms).
	cStart := bStart - harvestPreRollFr
	if cStart < 0 {
		cStart = 0
	}
	cEnd := bEnd + harvestEndPadFr
	if cEnd >= len(w.Data) {
		cEnd = len(w.Data) - 1
	}
	if cEnd-cStart+1 < 30 {
		res.Reason = "crop-too-short"
		return res, nil
	}
	sub := pipeline.Window{
		Data:     w.Data[cStart : cEnd+1],
		T0:       w.T0 + uint64(cStart*10),
		T1:       w.T0 + uint64((cEnd+1)*10),
		RawCount: max(1, (cEnd-cStart+1)/2), // ~50 Hz BLE into a 100 Hz grid
		SeqGaps:  w.SeqGaps,
	}
	if sessionID != "" {
		id, err := s.saveStaged(sessionID, slug, sub, peak, burstMs)
		if err != nil {
			return res, fmt.Errorf("stage rep: %w", err)
		}
		res.OK = true
		res.Staged = true
		res.RepID = id
		s.eval.Arm() // first successfully harvested gesture arms eval disk recording
		return res, nil
	}
	meta, err := s.St.SaveRep(slug, sub)
	if err != nil {
		return res, fmt.Errorf("save rep: %w", err)
	}
	res.OK = true
	res.RepID = meta.ID
	s.eval.Arm() // first successfully harvested gesture arms eval disk recording
	s.emit(map[string]any{"type": "ml_rep", "slug": slug, "total": len(s.St.Reps(slug)), "meta": meta})
	s.scheduleRetrain()
	return res, nil
}

// --- Staging: harvested reps held per session until the user picks what
// to keep (Device Selection end-of-session modal). Staged files live
// under <root>/staged/<sessionID>/<slug>/repNNNN.bin (+ .json sidecar),
// same float-row format as store reps, and never touch the model until
// CommitStaged moves the selected ones into the store.

type StagedMeta struct {
	ID       int     `json:"id"`
	Slug     string  `json:"slug"`
	PeakGyro float64 `json:"peakGyro"`
	BurstMs  int     `json:"burstMs"`
	Frames   int     `json:"frames"`
	Cols     int     `json:"cols"`
	At       string  `json:"at"`
}

// StagedRef identifies one staged sample.
type StagedRef struct {
	Slug string `json:"slug"`
	ID   int    `json:"id"`
}

func validStagedID(s string) bool {
	if s == "" || strings.ContainsAny(s, "/\\.") {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func (s *Service) stagedDir(sessionID, slug string) (string, error) {
	if !validStagedID(sessionID) || !validStagedID(slug) {
		return "", fmt.Errorf("invalid staged id")
	}
	return filepath.Join(s.root, "staged", sessionID, slug), nil
}

func (s *Service) saveStaged(sessionID, slug string, w pipeline.Window, peak float64, burstMs int) (int, error) {
	dir, err := s.stagedDir(sessionID, slug)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	id := 0
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".bin") {
				continue
			}
			if n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(e.Name(), "rep"), ".bin")); err == nil && n >= id {
				id = n + 1
			}
		}
	}
	path := filepath.Join(dir, fmt.Sprintf("rep%04d.bin", id))
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	for _, row := range w.Data {
		raw := make([]float32, min(len(row), pipeline.WindowChannels))
		copy(raw, row)
		if err := binary.Write(f, binary.LittleEndian, raw); err != nil {
			f.Close()
			return 0, err
		}
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	cols := 0
	if len(w.Data) > 0 {
		cols = len(w.Data[0])
	}
	meta := StagedMeta{ID: id, Slug: slug, PeakGyro: peak, BurstMs: burstMs, Frames: len(w.Data), Cols: cols, At: time.Now().Format(time.RFC3339Nano)}
	b, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(path+".json", b, 0o644); err != nil {
		return 0, err
	}
	return id, nil
}

// ListStaged returns staged metas grouped by slug for one session.
func (s *Service) ListStaged(sessionID string) (map[string][]StagedMeta, error) {
	base, err := s.stagedDir(sessionID, "_")
	if err != nil {
		return nil, err
	}
	base = filepath.Dir(base) // <root>/staged/<sessionID>
	out := map[string][]StagedMeta{}
	slugDirs, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, sd := range slugDirs {
		if !sd.IsDir() {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(base, sd.Name()))
		if err != nil {
			continue
		}
		var metas []StagedMeta
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(base, sd.Name(), e.Name()))
			if err != nil {
				continue
			}
			var m StagedMeta
			if json.Unmarshal(b, &m) == nil {
				metas = append(metas, m)
			}
		}
		sort.Slice(metas, func(i, j int) bool { return metas[i].ID < metas[j].ID })
		if len(metas) > 0 {
			out[sd.Name()] = metas
		}
	}
	return out, nil
}

// CommitStaged moves the selected staged samples into the gesture store
// (assigning fresh rep IDs), retrains once, and clears the session's
// staging area (unselected samples are discarded with it).
func (s *Service) CommitStaged(sessionID string, keep []StagedRef) (int, error) {
	kept := 0
	bySlug := map[string]int{}
	for _, ref := range keep {
		dir, err := s.stagedDir(sessionID, ref.Slug)
		if err != nil {
			continue
		}
		path := filepath.Join(dir, fmt.Sprintf("rep%04d.bin", ref.ID))
		b, err := os.ReadFile(path + ".json")
		if err != nil {
			continue
		}
		var m StagedMeta
		if json.Unmarshal(b, &m) != nil || m.Cols <= 0 {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		rows := make([][]float32, 0, len(data)/(4*m.Cols))
		for off := 0; off+4*m.Cols <= len(data); off += 4 * m.Cols {
			row := make([]float32, m.Cols)
			for i := range row {
				bits := binary.LittleEndian.Uint32(data[off+4*i:])
				row[i] = math.Float32frombits(bits)
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			continue
		}
		_ = os.MkdirAll(filepath.Join(s.root, "gestures", ref.Slug), 0o755)
		if _, err := s.St.SaveRep(ref.Slug, pipeline.Window{Data: rows, RawCount: max(1, len(rows)/2)}); err != nil {
			return kept, fmt.Errorf("save staged %s rep%d: %w", ref.Slug, ref.ID, err)
		}
		kept++
		bySlug[ref.Slug]++
	}
	_ = s.DiscardStaged(sessionID)
	if kept > 0 {
		for slug := range bySlug {
			s.emit(map[string]any{"type": "ml_rep", "slug": slug, "total": len(s.St.Reps(slug)), "meta": map[string]any{"slug": slug}})
		}
		s.scheduleRetrain()
	}
	return kept, nil
}

// DiscardStaged deletes one session's whole staging area.
func (s *Service) DiscardStaged(sessionID string) error {
	dir, err := s.stagedDir(sessionID, "_")
	if err != nil {
		return err
	}
	return os.RemoveAll(filepath.Dir(dir))
}

// DeleteStaged removes one staged sample; reports whether one existed.
func (s *Service) DeleteStaged(sessionID, slug string, id int) bool {
	dir, err := s.stagedDir(sessionID, slug)
	if err != nil {
		return false
	}
	path := filepath.Join(dir, fmt.Sprintf("rep%04d.bin", id))
	ok := false
	if _, err := os.Stat(path); err == nil {
		os.Remove(path)
		os.Remove(path + ".json")
		ok = true
	}
	return ok
}
