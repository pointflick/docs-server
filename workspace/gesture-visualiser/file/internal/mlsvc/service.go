// Package mlsvc embeds the 6dof-trainer ML pipeline (ingest segmenter,
// features, linear-softmax model, detection) into gesture-visualiser. It is
// fed by the existing server sample pump (BLE six-dof or synthetic), reusing
// the same sample stream that drives rendering — no second transport needed.
package mlsvc

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"gesture-visualiser/internal/ml/detect"
	"gesture-visualiser/internal/ml/features"
	"gesture-visualiser/internal/ml/ingest"
	"gesture-visualiser/internal/ml/model"
	"gesture-visualiser/internal/ml/pipeline"
	"gesture-visualiser/internal/ml/store"
	"gesture-visualiser/internal/ml/tube"
)

// Sink receives JSON-ready messages (map[string]any with a "type" field) for
// broadcast on the server WebSocket hub.
type Sink func(msg any)

// pendingReset holds the action segment of an action+reset rep while waiting
// for the inverse/reset segment that completes it. There is deliberately no
// timeout: the user may rest at the apex as long as they need; the held
// action flushes alone only when recording stops.
type pendingReset struct {
	slug       string
	start      uint64
	end        uint64
	startSplit bool
	endSplit   bool
}

// Service owns ingest + store + model + detection + recording state.
// bootStillSample is one flat-still sample retained for boot-heading
// estimation: orientation quaternion, world gravity direction, device tms.
type bootStillSample struct {
	q   [4]float64
	g   [3]float64
	tms uint64
}

type Service struct {
	mu   sync.RWMutex
	root string

	St      *store.GestureDir
	Ing     *ingest.Ingest
	Det     *detect.Engine
	raw     *rawRecorder      // full stream persistence (data/raw/)
	eval    *evalRecorder     // prompt/scoring sessions (data/eval/)
	detHist *detectionHistory // persisted detection-session history (detections.jsonl)

	sink Sink

	recording bool
	recSlug   string
	recTarget int
	recSingle bool
	recDone   int

	// Action+reset capture: first segment held pending its inverse/reset.
	pending *pendingReset

	segStart      uint64
	segEnd        uint64
	segStartSplit bool
	segEndSplit   bool

	// Boot-heading tracking for twist correction: heading estimated
	// from the current still run (reset on device-tms rollback), frozen
	// at gesture onset. Averaging over longer windows mixes rest
	// headings from several gestures and lags mid-session changes.
	// bootTwistDelta = bootHeading - axisModel.HeadRef, fed to the
	// detect engine for twist-versioned axis models.
	bootStill      []bootStillSample
	bootStillSince int // still samples since the last delta recompute
	bootTwistDelta float64

	// Explicit yaw reset (armed by the Calibrate flow / external
	// trigger): discard the current still run, then capture heading
	// from the first clean still run after the request (>=50
	// consecutive gyro<20 samples). The captured delta then freezes
	// at the next gesture onset like any tracker estimate, so it
	// anchors flowing sequences that have no stillness between
	// gestures. Motion interrupting a started still run before 50
	// samples, or a 15s (device-tms) timeout, aborts the capture
	// (state failed; motion while still settling is tolerated).
	// Normal tracker updates continue throughout a calibration hold,
	// refining the delta for as long as the ring stays still.
	yawCapture      bool
	yawCaptureSince uint64 // device tms at request (0 = arm on next sample)
	yawCaptureReqMs int64  // wall clock at request (15s UI timeout, no-sample case)
	yawCaptureState string // idle | capturing | done | failed
	yawCaptureDelta float64
	yawCaptureTms   uint64

	// Last completed detection segment, for reset-vs-action disambiguation.
	lastDetTop string
	lastDetNet [3]float64
	lastDetEnd uint64
	// Orientations at that segment's start and end (normalized
	// quaternions): a genuine return segment starts where the previous
	// segment ended (apex, displaced from its start); a fresh gesture
	// starts back at rest (≈ previous start).
	lastDetStartQuat [4]float64
	lastDetEndQuat   [4]float64
	lastDetQuatOK    bool
	hasLastDet       bool

	liveLast      atomic.Int64 // unix-nano of last ml_live emit (throttle)
	lastSampleTms uint64       // device-ms of the most recent sample (live window end)

	model     *model.Model
	axisModel *features.AxisModel // world-axis LDA (fitted alongside the model)
	retrainCh chan struct{}       // coalescing queue for auto-retrains (cap 1)
	segments  []segmentRecord     // recent per-segment decision records (see segments.go)
	tubes     *tube.Model         // reject-gate envelopes (fitted alongside the model)

	activeFolder string     // "" = all gestures; else only this folder's gestures train/detect
	trainMu      sync.Mutex // serializes Retrain (folder switches fire back-to-back retrains)
	lastReport   map[string]any
}

// New creates the service with dataset root (created by store.New).
func New(root string) *Service {
	st := store.New(root)
	s := &Service{root: root, St: st, Ing: ingest.New(), raw: newRawRecorder(filepath.Join(root, "raw")), eval: newEvalRecorder(root), detHist: newDetectionHistory(root), activeFolder: st.ActiveFolder(), retrainCh: make(chan struct{}, 1)}
	initial, fromDisk := s.loadModelOrNew()
	if fromDisk {
		s.model = initial // so /api/status reports the loaded model's scores after restart
	}
	s.Det = detect.NewEngine(initial, func(msg any) {
		switch m := msg.(type) {
		case detect.Event:
			s.logGestureDetection(m.Gesture, m.Confidence, m.Top3, m.OccupFrom, m.OccupTo, m.WindowDur)
			s.emit(map[string]any{"type": "ml_detection", "event": m})
		case detect.Snapshot:
			s.emit(map[string]any{"type": "ml_detect", "snap": m})
		case detect.TubeReject:
			s.emit(map[string]any{"type": "ml_tube_reject", "reject": m})
		}
	})
	s.loadSegmentsFromDisk()
	s.refreshTubesFromStore() // fit reject-gate envelopes from existing reps
	if am := s.loadAxisModelFor(s.modelSlugs()); am != nil {
		s.axisModel = am
		s.Det.SetAxisModel(am)
	}
	s.Det.SetMode(st.FolderMode(s.activeFolder))
	s.Det.SetDropResets(st.FolderDropResets(s.activeFolder))
	s.Det.SetNegatives(s.negativeSet(s.modelSlugs()))
	go s.retrainWorker()
	if !fromDisk && len(s.modelSlugs()) > 0 {
		s.scheduleRetrain() // saved model missing/stale-dim: refit for the active set
	}
	go s.autoSplitLegacyPairs() // implicit: legacy pair reps truncated at apex gap
	return s
}

// scheduleRetrain queues an auto-retrain, coalescing bursts (e.g. a
// 20-rep training session) into at most one pending + one running fit
// instead of a serialized queue of full refits pegging a CPU core.
func (s *Service) scheduleRetrain() {
	select {
	case s.retrainCh <- struct{}{}:
	default: // a refit is already pending/running; it will see the latest data
	}
}

func (s *Service) retrainWorker() {
	for range s.retrainCh {
		s.Retrain(false)
	}
}

// SetSink wires the broadcast sink (called by server.New).
func (s *Service) SetSink(sink Sink) { s.sink = sink }

func (s *Service) emit(msg any) {
	if s.sink != nil {
		s.sink(msg)
	}
}

func (s *Service) slugList() []string {
	gs, _ := s.St.List()
	out := make([]string, 0, len(gs))
	for _, g := range gs {
		out = append(out, g.Slug)
	}
	return out
}

// modelSlugs is the active dataset subset: all gestures, or only those in
// the active folder. Model classes, tube fits and detect mapping use this.
func (s *Service) modelSlugs() []string {
	s.mu.RLock()
	active := s.activeFolder
	s.mu.RUnlock()
	gs, _ := s.St.List()
	out := make([]string, 0, len(gs))
	for _, g := range gs {
		if active == "" || strings.EqualFold(g.Folder, active) {
			out = append(out, g.Slug)
		}
	}
	return out
}

// ActiveFolder returns the active dataset folder ("" = all).
func (s *Service) ActiveFolder() string { return s.activeFolder }

func (s *Service) loadModelOrNew() (*model.Model, bool) {
	slugs := s.modelSlugs()
	if len(slugs) > 0 {
		if b, err := s.St.LoadModel(); err == nil {
			var m model.Model
			// Feature-dim + class-set guard: a model saved under an older
			// feature layout, or for a different active folder set, must
			// not be reused (Retrain refits for the active set).
			if err := json.Unmarshal(b, &m); err == nil && len(m.W) > 0 &&
				len(m.Mean) == features.Dim && len(m.Std) == features.Dim && len(m.W[0]) == features.Dim &&
				len(m.Classes) == len(slugs) {
				same := true
				for i := range slugs {
					if m.Classes[i] != slugs[i] {
						same = false
						break
					}
				}
				if same {
					return &m, true
				}
			}
		}
	}
	return model.New(model.Classes(slugs)), false
}

func (s *Service) Gestures() ([]map[string]any, error) {
	gs, err := s.St.List()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(gs))
	for _, g := range gs {
		reps := s.St.Reps(g.Slug)
		out = append(out, map[string]any{
			"slug": g.Slug, "name": g.Name, "color": g.Color,
			"createdAt": g.CreatedAt, "repCount": len(reps), "reps": reps,
			"kind": store.NormalizeKind(g.Kind), "folder": g.Folder,
		})
	}
	return out, nil
}

func (s *Service) CreateGesture(name, kind, folder string) (store.Gesture, error) {
	g, err := s.St.CreateKindFolder(name, kind, folder)
	if err != nil {
		return g, err
	}
	s.scheduleRetrain()
	return g, nil
}

// ---- folders ----

type FolderInfo struct {
	Name       string `json:"name"`
	Count      int    `json:"count"`
	Mode       string `json:"mode"`       // "softmax" | "tunnel"
	DropResets bool   `json:"dropResets"` // silently drop live reset segments
}

// FoldersWithCounts lists folders (registry order) with gesture counts,
// plus the active folder selection.
func (s *Service) FoldersWithCounts() ([]FolderInfo, string) {
	counts := map[string]int{}
	gs, _ := s.St.List()
	for _, g := range gs {
		if g.Folder != "" {
			counts[g.Folder]++
		}
	}
	names := s.St.Folders()
	out := make([]FolderInfo, 0, len(names))
	for _, n := range names {
		out = append(out, FolderInfo{Name: n, Count: counts[n], Mode: s.St.FolderMode(n), DropResets: s.St.FolderDropResets(n)})
	}
	return out, s.activeFolder
}

func (s *Service) CreateFolder(name string) (string, error) {
	return s.St.CreateFolder(name)
}

func (s *Service) RenameFolder(old, newName string) error {
	if err := s.St.RenameFolder(old, newName); err != nil {
		return err
	}
	if strings.EqualFold(s.activeFolder, old) {
		s.mu.Lock()
		s.activeFolder = newName
		s.mu.Unlock()
		_ = s.St.SetActiveFolder(newName)
	}
	s.scheduleRetrain()
	return nil
}

func (s *Service) DeleteFolder(name string) error {
	if err := s.St.DeleteFolder(name); err != nil {
		return err
	}
	if strings.EqualFold(s.activeFolder, name) {
		s.mu.Lock()
		s.activeFolder = ""
		s.mu.Unlock()
		_ = s.St.SetActiveFolder("")
	}
	s.scheduleRetrain()
	return nil
}

// SetGestureFolder assigns/unassigns a gesture; may change the active set.
func (s *Service) SetGestureFolder(slug, folder string) error {
	if err := s.St.SetFolder(slug, folder); err != nil {
		return err
	}
	s.scheduleRetrain()
	return nil
}

// SetActiveFolder switches the training/detection dataset subset and
// refits model + tubes for it.
func (s *Service) SetActiveFolder(folder string) error {
	s.mu.Lock()
	s.activeFolder = folder
	s.mu.Unlock()
	if err := s.St.SetActiveFolder(folder); err != nil {
		return err
	}
	if s.Det != nil {
		s.Det.SetMode(s.St.FolderMode(folder))
		s.Det.SetDropResets(s.St.FolderDropResets(folder))
	}
	s.scheduleRetrain()
	return nil
}

// isNegativeSlug is the naming-convention fallback: slugs named
// "other"/"other-*"/"negative(s)"/"neg-*" are negative classes.
func isNegativeSlug(slug string) bool {
	return slug == "other" || slug == "negative" || slug == "negatives" ||
		strings.HasPrefix(slug, "other-") || strings.HasPrefix(slug, "negative-") || strings.HasPrefix(slug, "negatives-") || strings.HasPrefix(slug, "neg-")
}

// negativeSet computes effective negatives for a slug list: explicit
// per-slug marks (Model tab) win; otherwise the naming convention applies.
// Negative classes train normally (absorbing slow pans/resets/random
// motion) but never fire — top-1 negative means UNKNOWN in every mode.
func (s *Service) negativeSet(slugs []string) map[string]bool {
	marks := s.St.NegativeMarks()
	m := map[string]bool{}
	for _, slug := range slugs {
		if v, ok := marks[slug]; ok {
			if v {
				m[slug] = true
			}
			continue
		}
		if isNegativeSlug(slug) {
			m[slug] = true
		}
	}
	return m
}

// NegativeMarks returns the explicit per-slug marks (for the UI).
func (s *Service) NegativeMarks() map[string]bool { return s.St.NegativeMarks() }

// SetNegative persists an explicit mark and applies it live when the
// gesture is in the active set.
func (s *Service) SetNegative(slug string, neg bool) error {
	if err := s.St.SetNegative(slug, neg); err != nil {
		return err
	}
	if s.Det != nil {
		s.Det.SetNegatives(s.negativeSet(s.modelSlugs()))
	}
	return nil
}

// AllDropResets returns the drop-resets setting for the "all gestures" set.
func (s *Service) AllDropResets() bool { return s.St.FolderDropResets("") }

// SetFolderDropResets persists the drop-resets toggle for a folder
// ("" = all gestures) and applies it live when that folder is active.
func (s *Service) SetFolderDropResets(folder string, drop bool) error {
	if err := s.St.SetFolderDropResets(folder, drop); err != nil {
		return err
	}
	if s.Det != nil && s.activeFolder == folder {
		s.Det.SetDropResets(drop)
	}
	return nil
}

// loadAxisModelFor loads the persisted axis model iff its classes match
// the given (active-set) slugs exactly.
func (s *Service) loadAxisModelFor(slugs []string) *features.AxisModel {
	b, err := s.St.LoadAxisModel()
	if err != nil {
		return nil
	}
	var am features.AxisModel
	if err := json.Unmarshal(b, &am); err != nil || len(am.Classes) != len(slugs) || am.TwistVersion != features.AxisTwistVersion {
		return nil // stale feature version: caller schedules a refit
	}
	for i := range slugs {
		if am.Classes[i] != slugs[i] {
			return nil
		}
	}
	return &am
}

// SetFolderMode persists the recognizer mode ("softmax" | "tunnel" |
// "axis") for a folder ("" = all). Applies immediately when active.
func (s *Service) SetFolderMode(folder, mode string) error {
	if mode != "tunnel" && mode != "axis" {
		mode = "softmax"
	}
	if err := s.St.SetFolderMode(folder, mode); err != nil {
		return err
	}
	if s.Det != nil && s.activeFolder == folder {
		s.Det.SetMode(mode)
	}
	return nil
}

// AllMode returns the model mode for the "all gestures" set (folder "").
func (s *Service) AllMode() string { return s.St.FolderMode("") }

// ModelMode returns the active recognizer mode.
func (s *Service) ModelMode() string {
	if s.Det == nil {
		return "softmax"
	}
	return s.Det.Mode
}

// RenameGesture updates a gesture's display name (slug unchanged).
func (s *Service) RenameGesture(slug, name string) error {
	return s.St.Rename(slug, name)
}

// SetGestureKind updates a gesture's capture kind (loop | action-reset).
func (s *Service) SetGestureKind(slug, kind string) error {
	if err := s.St.SetKind(slug, kind); err != nil {
		return err
	}
	s.scheduleRetrain()
	return nil
}

func (s *Service) DeleteGesture(slug string) error {
	if err := s.St.Delete(slug); err != nil {
		return err
	}
	s.scheduleRetrain()
	return nil
}

// ClearSamples deletes all reps of a gesture (the gesture itself is kept).
func (s *Service) ClearSamples(slug string) error {
	if err := s.St.ClearReps(slug); err != nil {
		return err
	}
	s.scheduleRetrain()
	return nil
}

func (s *Service) DeleteRep(slug string, id int) error {
	if err := s.St.DeleteRep(slug, id); err != nil {
		return err
	}
	s.scheduleRetrain()
	return nil
}

// RepData returns the stored window (variable frames x channels float32) + meta.
func (s *Service) RepData(slug string, id int) ([][]float32, store.RepMeta, error) {
	path := filepath.Join(s.root, "gestures", slug, fmt.Sprintf("rep%04d.bin", id))
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, store.RepMeta{}, err
	}
	var meta store.RepMeta
	if b, err := os.ReadFile(path + ".json"); err == nil {
		_ = json.Unmarshal(b, &meta)
	}
	frames, cols := 0, 0
	if meta.Frames > 0 && meta.Cols > 0 && len(data) == meta.Frames*meta.Cols*4 {
		frames, cols = meta.Frames, meta.Cols
	} else if c := len(data) / (4 * pipeline.WindowLen); c == 6 || c == pipeline.WindowChannels {
		frames, cols = pipeline.WindowLen, c
	}
	if frames == 0 {
		return nil, meta, fmt.Errorf("rep window has %d bytes (unrecognized frames/cols)", len(data))
	}
	w := make([][]float32, frames)
	for i := 0; i < frames; i++ {
		row := make([]float32, cols)
		for j := 0; j < cols; j++ {
			off := (i*cols + j) * 4
			row[j] = math.Float32frombits(binary.LittleEndian.Uint32(data[off : off+4]))
		}
		w[i] = row
	}
	if meta.Frames == 0 {
		meta.Frames = frames
	}
	return w, meta, nil
}

// ---- recording ----
