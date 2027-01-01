package mlsvc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DetectionRecord is one persisted detection-session entry: a fired gesture
// (kind=gesture) or a suppressed reset segment (kind=reset, Of=parent gesture).
type DetectionRecord struct {
	ID         int64    `json:"id"`
	At         string   `json:"at"`
	Kind       string   `json:"kind"` // gesture | reset
	Gesture    string   `json:"gesture"`
	Of         string   `json:"of,omitempty"`
	Confidence float64  `json:"confidence"`
	Top3       [][3]any `json:"top3"`
	OccupFrom  float64  `json:"occupFrom"`
	OccupTo    float64  `json:"occupTo"`
	WindowDur  float64  `json:"windowDur"`
}

// detectionHistory appends records to detections.jsonl in the data root.
type detectionHistory struct {
	mu   sync.Mutex
	path string
	file *os.File
}

func newDetectionHistory(root string) *detectionHistory {
	return &detectionHistory{path: filepath.Join(root, "detections.jsonl")}
}

func (h *detectionHistory) appendLocked(rec DetectionRecord) error {
	if h.file == nil {
		f, err := os.OpenFile(h.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		h.file = f
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if _, err := h.file.Write(b); err != nil {
		return err
	}
	return h.file.Sync()
}

func (h *detectionHistory) appendRecord(rec DetectionRecord) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if rec.ID == 0 {
		rec.ID = time.Now().UnixNano()
	}
	if rec.At == "" {
		rec.At = time.Now().Format(time.RFC3339Nano)
	}
	if err := h.appendLocked(rec); err != nil {
		log.Printf("ml history append: %v", err)
	}
}

func (h *detectionHistory) load() ([]DetectionRecord, error) {
	data, err := os.ReadFile(h.path)
	if err != nil {
		if os.IsNotExist(err) {
			return []DetectionRecord{}, nil
		}
		return nil, err
	}
	var out []DetectionRecord
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var rec DetectionRecord
		if err := json.Unmarshal(line, &rec); err == nil {
			out = append(out, rec)
		}
	}
	if out == nil {
		out = []DetectionRecord{}
	}
	return out, nil
}

func (h *detectionHistory) rewrite(records []DetectionRecord) error {
	if h.file != nil {
		_ = h.file.Close()
		h.file = nil
	}
	f, err := os.OpenFile(h.path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	h.file = f
	for _, rec := range records {
		if err := h.appendLocked(rec); err != nil {
			return err
		}
	}
	return nil
}

func (h *detectionHistory) clear() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rewrite(nil)
}

func (h *detectionHistory) delete(id int64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	recs, err := h.load()
	if err != nil {
		return err
	}
	kept := recs[:0]
	for _, r := range recs {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	return h.rewrite(kept)
}

func (h *detectionHistory) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.file != nil {
		_ = h.file.Close()
		h.file = nil
	}
}

// --- Service API ---

// Detections returns persisted detection history, chronological (oldest first).
func (s *Service) Detections() ([]DetectionRecord, error) {
	return s.detHist.load()
}

// ClearDetections deletes the entire detection history.
func (s *Service) ClearDetections() error {
	return s.detHist.clear()
}

// DeleteDetection removes one history record by id.
func (s *Service) DeleteDetection(id int64) error {
	return s.detHist.delete(id)
}

func (s *Service) logGestureDetection(gesture string, confidence float64, top3 [][3]any, from, to, dur float64) {
	s.detHist.appendRecord(DetectionRecord{
		Kind: "gesture", Gesture: gesture, Confidence: confidence,
		Top3: top3, OccupFrom: from, OccupTo: to, WindowDur: dur,
	})
}

func (s *Service) logResetDetection(of, gesture string, top3 [][3]any, from, to, dur float64) {
	s.detHist.appendRecord(DetectionRecord{
		Kind: "reset", Gesture: gesture, Of: of,
		Top3: top3, OccupFrom: from, OccupTo: to, WindowDur: dur,
	})
}
