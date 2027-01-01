package mlsvc

import (
	"testing"

	"gesture-visualiser/internal/ml/pipeline"
)

func TestStagedHarvestCommitAndDiscard(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	defer s.Close()
	mkWindow := func(n int) pipeline.Window {
		w := pipeline.Window{RawCount: n / 2}
		for i := 0; i < n; i++ {
			w.Data = append(w.Data, []float32{0, 0, 1, 500, 0, 0, 0, 0, 1, 1, 0, 0, 0})
		}
		return w
	}
	id0, err := s.saveStaged("sess1", "up", mkWindow(50), 900, 300)
	if err != nil || id0 != 0 {
		t.Fatalf("saveStaged id0 = %d err=%v", id0, err)
	}
	id1, err := s.saveStaged("sess1", "up", mkWindow(60), 800, 250)
	if err != nil || id1 != 1 {
		t.Fatalf("saveStaged id1 = %d err=%v", id1, err)
	}
	if _, err := s.saveStaged("sess1", "down", mkWindow(40), 700, 200); err != nil {
		t.Fatal(err)
	}
	staged, err := s.ListStaged("sess1")
	if err != nil || len(staged["up"]) != 2 || len(staged["down"]) != 1 {
		t.Fatalf("ListStaged = %+v err=%v", staged, err)
	}
	if got := len(s.St.Reps("up")); got != 0 {
		t.Fatalf("staged reps leaked into store: %d", got)
	}
	// Keep only the first up sample; commit discards the rest of staging.
	kept, err := s.CommitStaged("sess1", []StagedRef{{Slug: "up", ID: id0}})
	if err != nil || kept != 1 {
		t.Fatalf("CommitStaged kept=%d err=%v", kept, err)
	}
	if got := len(s.St.Reps("up")); got != 1 {
		t.Fatalf("store up reps after commit = %d, want 1", got)
	}
	if got := len(s.St.Reps("down")); got != 0 {
		t.Fatalf("unselected down staged leaked into store: %d", got)
	}
	if staged, _ := s.ListStaged("sess1"); len(staged) != 0 {
		t.Fatalf("staging not cleared after commit: %+v", staged)
	}
	// Discard path.
	if _, err := s.saveStaged("sess2", "left", mkWindow(40), 600, 200); err != nil {
		t.Fatal(err)
	}
	if err := s.DiscardStaged("sess2"); err != nil {
		t.Fatal(err)
	}
	if staged, _ := s.ListStaged("sess2"); len(staged) != 0 {
		t.Fatalf("staging not cleared after discard: %+v", staged)
	}
	// DeleteStaged (undo during session).
	idL, _ := s.saveStaged("sess3", "left", mkWindow(40), 600, 200)
	if !s.DeleteStaged("sess3", "left", idL) {
		t.Fatal("DeleteStaged should report a deletion")
	}
	if s.DeleteStaged("sess3", "left", idL) {
		t.Fatal("DeleteStaged second call must report no deletion")
	}
}

// Burst crop must skip a long low-gyro lead-in and stop at the burst end,
// bridging only sub-150ms dips below the burst threshold.
func TestHarvestBurstCropSkipsLeadIn(t *testing.T) {
	mags := make([]float64, 0, 200)
	for i := 0; i < 80; i++ { // 800 ms lead-in at ~50 dps
		mags = append(mags, 50)
	}
	for i := 0; i < 30; i++ { // burst
		mags = append(mags, 600)
	}
	for i := 0; i < 10; i++ { // 100 ms dip inside burst (bridged)
		mags = append(mags, 40)
	}
	for i := 0; i < 20; i++ {
		mags = append(mags, 500)
	}
	for i := 0; i < 40; i++ { // tail to stillness
		mags = append(mags, 10)
	}
	start, end, peakIdx, peak := harvestBurstCrop(mags)
	if start != 80 || end != 139 {
		t.Errorf("burst = [%d,%d], want [80,139]", start, end)
	}
	if peakIdx < 80 || peakIdx > 109 || peak != 600 {
		t.Errorf("peak idx=%d val=%v, want burst peak 600", peakIdx, peak)
	}
}

// A long (>150 ms) dip below threshold separates two bursts; the crop
// must contain only the peak's burst.
func TestHarvestBurstCropSplitsLongDip(t *testing.T) {
	mags := make([]float64, 0, 200)
	for i := 0; i < 20; i++ {
		mags = append(mags, 10)
	}
	for i := 0; i < 20; i++ { // first burst (not the peak)
		mags = append(mags, 300)
	}
	for i := 0; i < 30; i++ { // 300 ms gap
		mags = append(mags, 20)
	}
	for i := 0; i < 20; i++ { // peak burst
		mags = append(mags, 900)
	}
	for i := 0; i < 20; i++ {
		mags = append(mags, 10)
	}
	start, end, _, _ := harvestBurstCrop(mags)
	if start != 70 || end != 89 {
		t.Errorf("burst = [%d,%d], want [70,89]", start, end)
	}
}

// burstCropWindow crops windows to the peak burst +/- standard anchors:
// lead-in before and return-phase tail after the burst are cut; a window
// that is already exactly burst+anchors is unchanged.
func TestBurstCropWindow(t *testing.T) {
	mk := func(mags []float64) pipeline.Window {
		w := pipeline.Window{T0: 10000, RawCount: len(mags) / 2}
		for _, m := range mags {
			w.Data = append(w.Data, []float32{0, 0, 0, float32(m), 0, 0})
		}
		w.T1 = w.T0 + uint64(len(mags)*10)
		return w
	}
	// 20 preroll + 80 lead-in frames at 50 dps, then a 30-frame burst.
	mags := make([]float64, 0, 180)
	for i := 0; i < 100; i++ {
		mags = append(mags, 50)
	}
	for i := 0; i < 30; i++ {
		mags = append(mags, 600)
	}
	for i := 0; i < 50; i++ {
		mags = append(mags, 10)
	}
	w := mk(mags)
	sub := burstCropWindow(w)
	// Burst at frames 100..129: crop = [80, 170) — start re-anchored to
	// burst-200ms, tail cut to the +400ms pad boundary (129+41).
	if len(sub.Data) != 90 || sub.T0 != 10000+800 {
		t.Errorf("cropped len=%d T0=%d, want len=90 T0=10800 (burst at 100, cut at 80)", len(sub.Data), sub.T0)
	}
	// Burst near the start with a long tail: end cropped to burstEnd+400ms
	// (burst frames 20..49 -> end index 89), start unchanged.
	mags2 := make([]float64, 0, 120)
	for i := 0; i < 20; i++ {
		mags2 = append(mags2, 10)
	}
	for i := 0; i < 30; i++ {
		mags2 = append(mags2, 600)
	}
	for i := 0; i < 70; i++ {
		mags2 = append(mags2, 10)
	}
	w2 := mk(mags2)
	sub2 := burstCropWindow(w2)
	if len(sub2.Data) != 90 || sub2.T0 != w2.T0 {
		t.Errorf("ordinary window crop len=%d T0=%d, want len=90 T0=%d", len(sub2.Data), sub2.T0, w2.T0)
	}
}

// Verdict/duration rejections happen before any ingest access, so they
// are safe on a bare Service.
func TestHarvestRepRejectsResetsAndDurations(t *testing.T) {
	s := &Service{}
	for _, tc := range []struct {
		verdict string
		start   uint64
		end     uint64
		reason  string
	}{
		{"dropped-reset", 1000, 1800, "verdict-dropped-reset"},
		{"reset", 1000, 1800, "verdict-reset"},
		{"tube-reject", 1000, 1800, "verdict-tube-reject"},
		{"fired", 1000, 1100, "duration-100ms"},
		{"fired", 1000, 5000, "duration-4000ms"},
	} {
		res, err := s.HarvestRep("", "up", tc.start, tc.end, tc.verdict)
		if err != nil {
			t.Fatalf("%s: unexpected error %v", tc.verdict, err)
		}
		if res.OK || res.Reason != tc.reason {
			t.Errorf("verdict=%s dur=%d: got %+v, want reason %q", tc.verdict, tc.end-tc.start, res, tc.reason)
		}
	}
}
