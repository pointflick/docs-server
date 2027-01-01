package mlsvc

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"gesture-visualiser/internal/ml/features"
	"gesture-visualiser/internal/ml/pipeline"
)

// Per-segment decision records: every completed detection segment (fired,
// unknown, tube-rejected, axis-gated, reset, dropped-reset) persists its
// window + verdict metadata so later "check my history" requests can pull
// the exact segment instead of replaying the raw stream. Windows are
// float32 rows (frames × 13ch, same layout as rep files) under
// data/segments/seg<id>.bin; metadata appends to data/segments.jsonl and
// the last 500 records are kept in memory.

const (
	segmentMemCap  = 500
	segmentFileCap = 2000
)

type segmentRecord struct {
	ID          int64              `json:"id"`
	At          string             `json:"at"`
	StartMs     uint64             `json:"startMs"`
	EndMs       uint64             `json:"endMs"`
	DurMs       uint64             `json:"durMs"`
	Frames      int                `json:"frames"`
	PeakGyro    float64            `json:"peakGyro"`
	Verdict     string             `json:"verdict"` // fired|unknown|tube-reject|axis-gate|reset|dropped-reset
	Gesture     string             `json:"gesture,omitempty"`
	Top         string             `json:"top,omitempty"`
	Conf        float64            `json:"conf,omitempty"`
	Top3        [][3]any           `json:"top3,omitempty"`
	Mode        string             `json:"mode,omitempty"`
	TubeScores  map[string]float64 `json:"tubeScores,omitempty"`
	TubeThr     map[string]float64 `json:"tubeThr,omitempty"`
	AxisDist    map[string]float64 `json:"axisDist,omitempty"`
	AxisDistThr map[string]float64 `json:"axisDistThr,omitempty"`
}

func (s *Service) segmentsDir() string { return filepath.Join(s.root, "segments") }
func (s *Service) segmentsIndexPath() string {
	return filepath.Join(s.root, "segments.jsonl")
}

// recordSegment persists one completed segment's window + decision metadata.
func (s *Service) recordSegment(start, end uint64, w pipeline.Window, verdict, gesture, top string, conf float64, top3 [][3]any) {
	peak := 0.0
	for _, row := range w.Data {
		if len(row) > 5 {
			m := math.Sqrt(float64(row[3]*row[3] + row[4]*row[4] + row[5]*row[5]))
			if m > peak {
				peak = m
			}
		}
	}
	rec := segmentRecord{
		ID: time.Now().UnixNano(), At: time.Now().Format(time.RFC3339Nano),
		StartMs: start, EndMs: end, DurMs: end - start, Frames: len(w.Data),
		PeakGyro: peak, Verdict: verdict, Gesture: gesture, Top: top, Conf: conf, Top3: top3,
	}
	if s.Det != nil {
		rec.Mode = s.Det.Mode
	}
	rec.TubeScores = map[string]float64{}
	rec.TubeThr = map[string]float64{}
	for _, slug := range s.modelSlugs() {
		ts := s.Det.TubeCheck(slug, w)
		if ts.HasTube {
			rec.TubeScores[slug] = ts.Value
			rec.TubeThr[slug] = ts.Threshold
		}
	}
	if s.axisModel != nil {
		af := features.AxisFeatures(w.Data)
		if s.axisModel.TwistVersion == features.AxisTwistVersion {
			af = features.AxisFeaturesTwist(w.Data, s.bootTwistDelta)
		}
		if dists := s.axisModel.Distances(af); dists != nil {
			rec.AxisDist = map[string]float64{}
			rec.AxisDistThr = map[string]float64{}
			for i, slug := range s.axisModel.Classes {
				rec.AxisDist[slug] = dists[i]
				if i < len(s.axisModel.DistThr) {
					rec.AxisDistThr[slug] = s.axisModel.DistThr[i]
				}
			}
		}
	}
	if err := os.MkdirAll(s.segmentsDir(), 0o755); err == nil {
		if f, err := os.Create(filepath.Join(s.segmentsDir(), fmt.Sprintf("seg%d.bin", rec.ID))); err == nil {
			for _, row := range w.Data {
				for c := 0; c < pipeline.WindowChannels; c++ {
					var v float32
					if c < len(row) {
						v = row[c]
					}
					_ = binary.Write(f, binary.LittleEndian, v)
				}
			}
			f.Close()
		}
		if f, err := os.OpenFile(s.segmentsIndexPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			b, _ := json.Marshal(rec)
			f.Write(append(b, '\n'))
			f.Close()
		}
	}
	s.mu.Lock()
	s.segments = append(s.segments, rec)
	if len(s.segments) > segmentMemCap {
		s.segments = s.segments[len(s.segments)-segmentMemCap:]
	}
	s.mu.Unlock()
	if rec.ID%100 == 0 {
		s.pruneSegmentFiles()
	}
}

func (s *Service) pruneSegmentFiles() {
	files, _ := filepath.Glob(filepath.Join(s.segmentsDir(), "seg*.bin"))
	if len(files) <= segmentFileCap {
		return
	}
	sort.Strings(files) // ids are unix-nanos: lexical = chronological
	for _, f := range files[:len(files)-segmentFileCap] {
		_ = os.Remove(f)
	}
}

// Segments returns up to limit recent segment records (chronological).
func (s *Service) Segments(limit int) []segmentRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > len(s.segments) {
		limit = len(s.segments)
	}
	out := make([]segmentRecord, limit)
	copy(out, s.segments[len(s.segments)-limit:])
	return out
}

// SegmentData returns the stored window rows for a segment id.
func (s *Service) SegmentData(id int64) ([][]float32, error) {
	path := filepath.Join(s.segmentsDir(), fmt.Sprintf("seg%d.bin", id))
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	frames := len(data) / (4 * pipeline.WindowChannels)
	if frames == 0 {
		return nil, fmt.Errorf("segment %d has no window data", id)
	}
	w := make([][]float32, frames)
	for i := 0; i < frames; i++ {
		row := make([]float32, pipeline.WindowChannels)
		for c := 0; c < pipeline.WindowChannels; c++ {
			off := (i*pipeline.WindowChannels + c) * 4
			row[c] = math.Float32frombits(binary.LittleEndian.Uint32(data[off : off+4]))
		}
		w[i] = row
	}
	return w, nil
}

// loadSegmentsFromDisk restores the in-memory segment ring from the index.
func (s *Service) loadSegmentsFromDisk() {
	f, err := os.Open(s.segmentsIndexPath())
	if err != nil {
		return
	}
	defer f.Close()
	var all []segmentRecord
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		var r segmentRecord
		if err := json.Unmarshal(sc.Bytes(), &r); err == nil && r.ID != 0 {
			all = append(all, r)
		}
	}
	if len(all) > segmentMemCap {
		all = all[len(all)-segmentMemCap:]
	}
	s.segments = all
}
