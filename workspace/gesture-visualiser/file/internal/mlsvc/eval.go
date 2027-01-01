package mlsvc

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gesture-visualiser/internal/ml/pipeline"
)

// Evaluation (scoring) sessions: record the full raw sample stream of a
// prompt-driven session plus per-trial model scores and the instructed
// ("correct") move for later analysis.
//
// Output under <data>/eval/:
//
//	session-<id>.raw  — same 68-byte records as data/raw/
//	session-<id>.json — metadata + trials[] + model info + raw file reference
type evalRecorder struct {
	mu        sync.Mutex
	root      string
	active    bool
	armed     bool              // raw capture starts at the first correct gesture; everything before it is trimmed away
	preBuf    []pipeline.Sample // pre-arm ring buffer (flushed from the arming gesture's onset on arm)
	trimmed   uint64
	id        string
	startedAt time.Time
	lastFlush time.Time
	meta      map[string]any
	rawFile   *os.File
	rawBuf    *bufio.Writer
	fileName  string
	samples   uint64
	lastTms   uint64
	trials    []map[string]any
}

func newEvalRecorder(root string) *evalRecorder {
	return &evalRecorder{root: root}
}

func (r *evalRecorder) evalDir() string { return filepath.Join(r.root, "eval") }

// Start begins a new recording session (finishing any active one first).
func (r *evalRecorder) Start(meta map[string]any) (map[string]any, error) {
	if r == nil {
		return nil, fmt.Errorf("eval recorder unavailable")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active {
		r.stopLocked()
	}
	dir := r.evalDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	base := time.Now().Format("20060102-150405")
	id := base
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, "session-"+id+".json")); os.IsNotExist(err) {
			break
		}
		id = fmt.Sprintf("%s-%d", base, i)
	}
	f, err := os.Create(filepath.Join(dir, "session-"+id+".raw"))
	if err != nil {
		return nil, err
	}
	r.active = true
	r.armed = false
	r.preBuf = nil
	r.trimmed = 0
	r.id = id
	r.startedAt = time.Now()
	r.lastFlush = r.startedAt
	r.meta = meta
	r.rawFile = f
	r.rawBuf = bufio.NewWriterSize(f, 64*1024)
	r.fileName = "session-" + id + ".raw"
	r.samples = 0
	r.lastTms = 0
	r.trials = nil
	return r.statusLocked(), nil
}

const evalPreArmCap = 10000 // samples (~200 s at 50 Hz) buffered before the first correct gesture

// gestureOnset returns the index in buf where the motion run containing
// the last sample begins: walk backwards over >=20 dps samples (bridging
// sub-200ms dips) until a >=200ms still run or the buffer start.
func gestureOnset(buf []pipeline.Sample) int {
	onset := len(buf)
	var quietMs uint64
	for i := len(buf) - 1; i >= 0; i-- {
		gx, gy, gz := float64(buf[i].GX), float64(buf[i].GY), float64(buf[i].GZ)
		if gx*gx+gy*gy+gz*gz >= 20*20 {
			onset = i
			quietMs = 0
			continue
		}
		if i+1 < len(buf) && buf[i+1].Tms > buf[i].Tms {
			quietMs += buf[i+1].Tms - buf[i].Tms
		}
		if quietMs >= 200 {
			break
		}
	}
	return onset
}

// armLocked begins disk recording: buffered samples from the arming
// gesture's onset onward are flushed (including that gesture's data);
// everything earlier — idle lead-in and negative-only false starts while
// the score was still 0/0 — is discarded. Negatives after arming are
// recorded normally (the raw stream is continuous once armed).
// Caller must hold r.mu.
func (r *evalRecorder) armLocked() {
	if r.armed || !r.active {
		return
	}
	onset := gestureOnset(r.preBuf)
	r.trimmed += uint64(onset)
	for _, s := range r.preBuf[onset:] {
		rec := encodeRawRecord(s)
		if _, err := r.rawBuf.Write(rec[:]); err == nil {
			r.samples++
			r.lastTms = s.Tms
		}
	}
	r.preBuf = nil
	r.armed = true
}

// Arm begins disk recording (first correct gesture registered).
func (r *evalRecorder) Arm() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.armLocked()
}

// Write appends one raw sample while a session is active. Before the
// first correct gesture is registered (score still 0/0 — idle and
// negative-only motion alike), samples are buffered, not written to
// disk; see armLocked.
func (r *evalRecorder) Write(s pipeline.Sample) {
	if r == nil {
		return
	}
	r.mu.Lock()
	if !r.active || r.rawBuf == nil {
		r.mu.Unlock()
		return
	}
	if !r.armed {
		r.preBuf = append(r.preBuf, s)
		if len(r.preBuf) > evalPreArmCap {
			r.preBuf = append(r.preBuf[:0], r.preBuf[1:]...)
			r.trimmed++
		}
		r.mu.Unlock()
		return
	}
	rec := encodeRawRecord(s)
	if _, err := r.rawBuf.Write(rec[:]); err == nil {
		r.samples++
		r.lastTms = s.Tms
		if time.Since(r.lastFlush) >= time.Second {
			_ = r.rawBuf.Flush()
			r.lastFlush = time.Now()
		}
	}
	r.mu.Unlock()
}

// AddTrial appends one scored trial record to the active session.
func (r *evalRecorder) AddTrial(body map[string]any) (map[string]any, error) {
	if r == nil {
		return nil, fmt.Errorf("eval recorder unavailable")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.active {
		return nil, fmt.Errorf("no active eval session")
	}
	if c, _ := body["correct"].(bool); c {
		r.armLocked() // first correct gesture arms capture (negatives before it stay off disk)
	}
	t := map[string]any{}
	for k, v := range body {
		t[k] = v
	}
	if _, ok := t["index"]; !ok {
		t["index"] = len(r.trials) + 1
	}
	if _, ok := t["serverAt"]; !ok {
		t["serverAt"] = time.Now().Format(time.RFC3339Nano)
	}
	if _, ok := t["lastTms"]; !ok {
		t["lastTms"] = r.lastTms
	}
	r.trials = append(r.trials, t)
	return map[string]any{"ok": true, "index": len(r.trials), "trials": len(r.trials)}, nil
}

// Stop flushes and closes the raw file and writes the session JSON.
func (r *evalRecorder) Stop() (map[string]any, error) {
	if r == nil {
		return nil, fmt.Errorf("eval recorder unavailable")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.active {
		return nil, fmt.Errorf("no active eval session")
	}
	return r.stopLocked(), nil
}

func (r *evalRecorder) stopLocked() map[string]any {
	if r.rawBuf != nil {
		_ = r.rawBuf.Flush()
	}
	if r.rawFile != nil {
		_ = r.rawFile.Close()
	}
	stoppedAt := time.Now()
	id := r.id
	durMs := stoppedAt.Sub(r.startedAt).Milliseconds()
	doc := map[string]any{
		"id":                    id,
		"startedAt":             r.startedAt.Format(time.RFC3339Nano),
		"stoppedAt":             stoppedAt.Format(time.RFC3339Nano),
		"durationMs":            durMs,
		"rawFile":               r.fileName,
		"rawFormat":             "68-byte LE records: tms int64, seq uint32, flags uint32 (bit0 gravity, bit1 quaternion), 13 x float32 channels [ax,ay,az,gx,gy,gz,gravx,gravy,gravz,qw,qx,qy,qz]",
		"sampleCount":           r.samples,
		"preIdleSamplesTrimmed": r.trimmed,
		"trials":                r.trials,
		"meta":                  r.meta,
	}
	jsonName := "session-" + id + ".json"
	if err := os.MkdirAll(r.evalDir(), 0o755); err == nil {
		if b, err := json.MarshalIndent(doc, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(r.evalDir(), jsonName), b, 0o644)
		}
	}
	out := map[string]any{
		"ok":             true,
		"active":         false,
		"id":             id,
		"startedAt":      r.startedAt.Format(time.RFC3339Nano),
		"stoppedAt":      stoppedAt.Format(time.RFC3339Nano),
		"durationMs":     durMs,
		"jsonFile":       "eval/" + jsonName,
		"rawFile":        "eval/" + r.fileName,
		"sampleCount":    r.samples,
		"trimmedSamples": r.trimmed,
		"trialCount":     len(r.trials),
	}
	r.active = false
	r.armed = false
	r.preBuf = nil
	r.trimmed = 0
	r.rawFile = nil
	r.rawBuf = nil
	r.meta = nil
	r.trials = nil
	return out
}

// Status returns current or last finished session info.
func (r *evalRecorder) Status() map[string]any {
	if r == nil {
		return map[string]any{"ok": true, "active": false}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.statusLocked()
}

func (r *evalRecorder) statusLocked() map[string]any {
	out := map[string]any{
		"ok":         true,
		"active":     r.active,
		"id":         r.id,
		"trialCount": len(r.trials),
		"samples":    r.samples,
	}
	if !r.startedAt.IsZero() {
		out["startedAt"] = r.startedAt.Format(time.RFC3339Nano)
	}
	if r.active && r.meta != nil {
		out["meta"] = r.meta
	}
	return out
}

// Close flushes/closes an active eval session without losing data (used on
// server shutdown).
func (r *evalRecorder) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active {
		_ = r.stopLocked()
	}
}

// ---- Service wrappers ----

func (s *Service) EvalStart() (map[string]any, error) {
	meta := map[string]any{
		"activeFolder": s.ActiveFolder(),
		"modelMode":    s.ModelMode(),
		"classes":      s.modelSlugs(),
	}
	return s.eval.Start(meta)
}

func (s *Service) EvalTrial(body map[string]any) (map[string]any, error) {
	return s.eval.AddTrial(body)
}

func (s *Service) EvalStop() (map[string]any, error) {
	return s.eval.Stop()
}

func (s *Service) EvalStatus() map[string]any {
	return s.eval.Status()
}
