package mlsvc

import (
	"fmt"
	"log"

	"gesture-visualiser/internal/ml/pipeline"
	"gesture-visualiser/internal/ml/store"
)

// findActionEnd locates the action/reset boundary inside a legacy pair window
// (action segment + apex pause + reset segment). The segmenter only closed
// the action after >=300 ms below 20 dps, so that quiet run is the boundary:
// search after the gyro peak for the first such run and return its start
// plus the standard 400 ms pad. ok=false when no qualifying gap exists
// (fluid action+reset in one segment — cannot be split post hoc).
func findActionEnd(rows [][]float32) (int, bool) {
	const (
		quietDps  = 20.0
		quietRuns = 30 // frames @100 Hz grid = 300 ms
		padFrames = 40 // 400 ms, matching SegmentWindowEnd pad
	)
	peakIdx, peak := 0, 0.0
	mags := make([]float64, len(rows))
	for i, r := range rows {
		if len(r) > 5 {
			m := 0.0
			for a := 0; a < 3; a++ {
				v := float64(r[3+a])
				m += v * v
			}
			mags[i] = m
			if m > peak {
				peak, peakIdx = m, i
			}
		}
	}
	run := 0
	for i := peakIdx; i < len(rows); i++ {
		if mags[i] < quietDps*quietDps {
			run++
			if run >= quietRuns {
				end := i - run + 1 + padFrames
				if end > len(rows) {
					end = len(rows)
				}
				return end, true
			}
		} else {
			run = 0
		}
	}
	return 0, false
}

// SplitActionResetReps truncates every rep of an action-reset gesture at the
// apex quiet gap, excluding the reset portion from training (the same result
// new recordings now produce natively). Reps without a qualifying gap are
// left untouched. Returns (updated, skipped).
func (s *Service) SplitActionResetReps(slug string) (updated, skipped int, err error) {
	found := false
	for _, g := range s.slugList() {
		if g == slug {
			found = true
		}
	}
	if !found {
		return 0, 0, fmt.Errorf("unknown gesture %q", slug)
	}
	reps := s.St.Reps(slug)
	for _, rep := range reps {
		rows, meta, err := s.RepData(slug, rep.ID)
		if err != nil {
			log.Printf("ml split: load rep %s/%d: %v", slug, rep.ID, err)
			skipped++
			continue
		}
		end, ok := findActionEnd(rows)
		if !ok || end >= len(rows) {
			skipped++
			continue
		}
		w := pipeline.Window{Data: rows[:end], T0: meta.T0, RawCount: meta.Raw}
		if err := s.St.RewriteRep(slug, rep.ID, w); err != nil {
			log.Printf("ml split: rewrite rep %s/%d: %v", slug, rep.ID, err)
			skipped++
			continue
		}
		updated++
	}
	if updated > 0 {
		s.scheduleRetrain()
	}
	return updated, skipped, nil
}

// autoSplitLegacyPairs truncates legacy pair windows (recorded before reset
// exclusion) at their apex gap. Runs once at startup; idempotent because a
// truncated window re-scans to end == len(rows) and is skipped.
func (s *Service) autoSplitLegacyPairs() {
	for _, slug := range s.slugList() {
		if s.GestureKind(slug) != store.KindActionReset {
			continue
		}
		updated, skipped, err := s.SplitActionResetReps(slug)
		if err != nil {
			log.Printf("ml auto-split %s: %v", slug, err)
			continue
		}
		if updated > 0 {
			log.Printf("ml auto-split %s: truncated %d rep(s) at apex gap (%d skipped)", slug, updated, skipped)
		}
	}
}
