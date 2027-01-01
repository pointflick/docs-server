package detect

import (
	"testing"

	"gesture-visualiser/internal/ml/pipeline"
)

type segSpan struct{ start, end uint64 }

func feedStream(t *testing.T, gxFn func(tms uint64) float32, durMs uint64) []segSpan {
	t.Helper()
	e := NewEngine(nil, nil)
	var segs []segSpan
	for tms := uint64(0); tms <= durMs; tms += 20 {
		s := pipeline.Sample{Tms: tms, GX: gxFn(tms), GY: 0, GZ: 0}
		if seg, ok := e.Observe(s); ok {
			segs = append(segs, segSpan{seg.Start, seg.End})
		}
	}
	return segs
}

// Continuous +x rotation then -x rotation with no stillness break must
// split into two segments at the reversal.
func TestReversalSplitFlowing(t *testing.T) {
	segs := feedStream(t, func(tms uint64) float32 {
		if tms < 800 {
			return 400
		}
		if tms < 1600 {
			return -400
		}
		return 0
	}, 2200)
	if len(segs) != 2 {
		t.Fatalf("segments = %v, want 2 (split at reversal + quiet close)", segs)
	}
	if segs[0].start > 20 {
		t.Errorf("first segment start = %d, want 0", segs[0].start)
	}
	if segs[0].end < 600 || segs[0].end > 850 {
		t.Errorf("split point = %d, want near reversal ~800", segs[0].end)
	}
	if segs[1].start != segs[0].end {
		t.Errorf("second segment start %d != split %d", segs[1].start, segs[0].end)
	}
}

// Single-direction motion followed by quiet: exactly one segment.
func TestNoSplitSingleDirection(t *testing.T) {
	segs := feedStream(t, func(tms uint64) float32 {
		if tms < 800 {
			return 400
		}
		return 0
	}, 1600)
	if len(segs) != 1 {
		t.Fatalf("segments = %v, want 1", segs)
	}
}

// Small fast oscillation whose net stays well below the split threshold
// must not split (only the quiet close ends it).
func TestNoSplitSmallOscillation(t *testing.T) {
	segs := feedStream(t, func(tms uint64) float32 {
		if tms >= 1200 {
			return 0
		}
		if (tms/100)%2 == 0 {
			return 100
		}
		return -100
	}, 1800)
	if len(segs) != 1 {
		t.Fatalf("segments = %v, want 1 (no split on small oscillation)", segs)
	}
}
