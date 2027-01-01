package ingest

import (
	"testing"

	"gesture-visualiser/internal/ml/pipeline"
)

// Live BLE six-dof streams at 50 Hz (~150 raw samples per 3 s window).
// ExtractWindow must succeed there (coverage-based gate), not only at the
// trainer's assumed 100 Hz (~300 raw).
func TestExtractWindow50Hz(t *testing.T) {
	g := New()
	for i := 0; i < 400; i++ { // 8 s @ 50 Hz
		g.Push(pipeline.Sample{
			Seq: uint32(i),
			Tms: uint64(i * 20),
			AZ:  1,
			GX:  float32(i),
		})
	}
	w, ok := g.ExtractWindow()
	if !ok {
		t.Fatal("50 Hz window extraction failed")
	}
	if len(w.Data) != WindowLen {
		t.Fatalf("window len = %d, want %d", len(w.Data), WindowLen)
	}
	if w.RawCount < 100 || w.RawCount > 200 {
		t.Fatalf("raw count = %d, want ~150 at 50 Hz", w.RawCount)
	}
	// Segment-anchored end 100 ms in the future (segment close precedes the
	// +400 ms pad end) must also extract via tail slack.
	newest, _ := g.Latest()
	end := newest.Tms + 100
	if _, ok := g.ExtractWindowAt(end); !ok {
		t.Fatal("segment-anchored (+100 ms future) extraction failed")
	}
}

// Device clock reset (MCU reboot / fresh BLE session): samples after the
// restart must be ingested into a fresh ring instead of being rejected as
// future-stale against the old epoch, and windows in the new epoch extract.
func TestClockResetStartsFreshEpoch(t *testing.T) {
	g := New()
	for i := 0; i < 200; i++ { // old epoch: 4,000,000+ ms
		g.Push(pipeline.Sample{Seq: uint32(i), Tms: uint64(4000000 + i*20), AZ: 1})
	}
	for i := 0; i < 400; i++ { // new epoch: clock restarted near 0
		g.Push(pipeline.Sample{Seq: uint32(i), Tms: uint64(i * 20), AZ: 1})
	}
	latest, ok := g.Latest()
	if !ok || latest.Tms != 7980 {
		t.Fatalf("latest = %v ok=%v, want new-epoch tms 7980 (samples not rejected)", latest.Tms, ok)
	}
	if _, ok := g.ExtractWindowRange(4000, 7000); !ok {
		t.Fatal("new-epoch range extraction failed after clock reset")
	}
	if st := g.Stats(); st.Samples != 600 {
		t.Fatalf("samples = %d, want 600 accepted", st.Samples)
	}
}

// A BLE dropout right before segment onset means the -200 ms pre-roll has
// no samples and the first sample sits exactly at segment start. The window
// must still extract (padded from the nearest available sample).
func TestExtractWindowRangeStartAfterGap(t *testing.T) {
	g := New()
	for i := 0; i < 100; i++ { // 0..1980 ms quiet
		g.Push(pipeline.Sample{Seq: uint32(i), Tms: uint64(i * 20), AZ: 1})
	}
	for i := 0; i < 30; i++ { // dropout, then motion starts at 2540 ms
		g.Push(pipeline.Sample{Seq: uint32(100 + i), Tms: uint64(2540 + i*20), AZ: 1, GX: 100})
	}
	if _, ok := g.ExtractWindowRange(2340, 3140); !ok {
		t.Fatal("window starting right after a dropout failed to extract")
	}
}

// Variable-length range extraction: a 2 s span at the 100 Hz grid is 201 frames.
func TestExtractWindowRangeVariable(t *testing.T) {
	g := New()
	for i := 0; i < 400; i++ { // 8 s @ 50 Hz
		g.Push(pipeline.Sample{Seq: uint32(i), Tms: uint64(i * 20), AZ: 1})
	}
	w, ok := g.ExtractWindowRange(2000, 4000)
	if !ok {
		t.Fatal("range extraction failed")
	}
	if len(w.Data) != 201 {
		t.Fatalf("frames = %d, want 201", len(w.Data))
	}
	if w.T0 != 2000 || w.T1 != 4000 {
		t.Fatalf("bounds = %d..%d, want 2000..4000", w.T0, w.T1)
	}
	// Short span (segment minimum scale) also extracts.
	w2, ok := g.ExtractWindowRange(3000, 3720)
	if !ok || len(w2.Data) != 73 {
		t.Fatalf("short range: ok=%v frames=%d, want true/73", ok, len(w2.Data))
	}
}
