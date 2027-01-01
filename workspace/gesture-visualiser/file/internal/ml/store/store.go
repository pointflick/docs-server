// Package store persists gestures, reps and the trained model on disk.
package store

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gesture-visualiser/internal/ml/pipeline"
	"gesture-visualiser/internal/ml/tube"
)

// GestureDir is where all data lives (data/ under the app root).
type GestureDir struct {
	mu   sync.Mutex
	root string
}

// Gesture capture kinds.
const (
	KindLoop        = "loop"         // each motion segment is a rep (default)
	KindActionReset = "action-reset" // a rep is an action segment + the following inverse/reset segment
	kindDefault     = KindLoop
)

// NormalizeKind maps empty/unknown kinds to the loop default.
func NormalizeKind(kind string) string {
	if kind == KindActionReset {
		return KindActionReset
	}
	return kindDefault
}

// Gesture is one trainable label.
type Gesture struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	CreatedAt string `json:"createdAt"`
	Kind      string `json:"kind,omitempty"`   // loop | action-reset
	Folder    string `json:"folder,omitempty"` // grouping folder ("" = ungrouped)
}

// RepMeta describes one stored repetition.
type RepMeta struct {
	ID      int    `json:"id"`
	At      string `json:"at"`
	T0      uint64 `json:"t0"`
	Raw     int    `json:"rawSamples"`
	Frames  int    `json:"frames,omitempty"` // resampled window frames (variable length; 0 = legacy 300)
	Cols    int    `json:"cols,omitempty"`   // channels per frame (0 = legacy)
	Quality string `json:"quality"`          // ok | warn | bad
}

func New(root string) *GestureDir {
	_ = os.MkdirAll(root, 0o755)
	return &GestureDir{root: root}
}

func (s *GestureDir) gesturesPath() string { return filepath.Join(s.root, "gestures.json") }

func (s *GestureDir) gestIndex() []Gesture {
	var gs []Gesture
	b, err := os.ReadFile(s.gesturesPath())
	if err == nil {
		_ = json.Unmarshal(b, &gs)
	}
	return gs
}

func (s *GestureDir) gestSave(gs []Gesture) error {
	b, err := json.MarshalIndent(gs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.gesturesPath(), b, 0o644)
}

func slugify(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('-')
		}
	}
	out := b.String()
	if out == "" {
		out = fmt.Sprintf("gesture-%d", time.Now().UnixMilli()%100000)
	}
	return out
}

var palette = []string{
	"#38bdf8", "#a78bfa", "#34d399", "#fbbf24", "#f472b6",
	"#f87171", "#c084fc", "#4ade80", "#fb923c", "#60a5fa",
}

// List returns all gestures with rep counts.
func (s *GestureDir) List() ([]Gesture, error) {
	return s.gestIndex(), nil
}

// Create registers a new gesture label (loop kind).
func (s *GestureDir) Create(name string) (Gesture, error) {
	return s.CreateKind(name, KindLoop)
}

// CreateKind registers a new gesture label with a capture kind.
func (s *GestureDir) CreateKind(name, kind string) (Gesture, error) {
	return s.CreateKindFolder(name, kind, "")
}

// CreateKindFolder registers a new gesture in a folder (created if unknown).
func (s *GestureDir) CreateKindFolder(name, kind, folder string) (Gesture, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.TrimSpace(name)
	if name == "" {
		return Gesture{}, fmt.Errorf("empty name")
	}
	gs := s.gestIndex()
	for _, g := range gs {
		if strings.EqualFold(g.Name, name) {
			return g, fmt.Errorf("gesture %q already exists", name)
		}
	}
	folder = s.canonicalFolderLocked(folder)
	if folder != "" && !s.folderExistsLocked(folder) {
		s.folderAddLocked(folder)
	}
	g := Gesture{
		Slug:      slugify(name),
		Name:      name,
		Color:     palette[len(gs)%len(palette)],
		CreatedAt: time.Now().Format(time.RFC3339Nano),
		Kind:      NormalizeKind(kind),
		Folder:    folder,
	}
	gs = append(gs, g)
	if err := s.gestSave(gs); err != nil {
		return g, err
	}
	_ = os.MkdirAll(s.repsDir(g.Slug), 0o755)
	return g, nil
}

// Rename updates a gesture's display name. The slug (storage key) is
// immutable, so reps/model classes are unaffected.
func (s *GestureDir) Rename(slug, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("empty name")
	}
	gs := s.gestIndex()
	idx := -1
	for i := range gs {
		if gs[i].Slug == slug {
			idx = i
		} else if strings.EqualFold(gs[i].Name, name) {
			return fmt.Errorf("gesture %q already exists", name)
		}
	}
	if idx < 0 {
		return fmt.Errorf("unknown gesture %q", slug)
	}
	gs[idx].Name = name
	return s.gestSave(gs)
}

// SetKind updates a gesture's capture kind.
func (s *GestureDir) SetKind(slug, kind string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	gs := s.gestIndex()
	for i := range gs {
		if gs[i].Slug == slug {
			gs[i].Kind = NormalizeKind(kind)
			return s.gestSave(gs)
		}
	}
	return fmt.Errorf("unknown gesture %q", slug)
}

// Delete removes a gesture and its reps + renumbers the rest.
func (s *GestureDir) Delete(slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	gs := s.gestIndex()
	kept := gs[:0]
	for _, g := range gs {
		if g.Slug == slug {
			_ = os.RemoveAll(s.repsDir(slug))
			continue
		}
		kept = append(kept, g)
	}
	if err := s.gestSave(kept); err != nil {
		return err
	}
	return s.renumber(kept)
}

func (s *GestureDir) renumber(gs []Gesture) error {
	// kept for hook symmetry (future: re-map stored labels)
	_ = gs
	return nil
}

func (s *GestureDir) repsDir(slug string) string {
	return filepath.Join(s.root, "gestures", slug)
}

// SaveRep writes one fixed window as float32 LE [300][6].
func (s *GestureDir) SaveRep(slug string, w pipeline.Window) (RepMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	reps := s.Reps(slug)
	id := 0
	for _, r := range reps {
		if r.ID >= id {
			id = r.ID + 1
		}
	}
	path := filepath.Join(s.repsDir(slug), fmt.Sprintf("rep%04d.bin", id))
	f, err := os.Create(path)
	if err != nil {
		return RepMeta{}, err
	}
	defer f.Close()

	for _, row := range w.Data {
		// Write every channel present (13 today; legacy readers handled 6).
		raw := make([]float32, min(len(row), pipeline.WindowChannels))
		copy(raw, row)
		if err := binary.Write(f, binary.LittleEndian, raw); err != nil {
			return RepMeta{}, err
		}
	}

	// Quality from raw coverage ratio: full windows have ~1 raw sample/frame
	// at 100 Hz and ~0.5 at the live BLE 50 Hz rate (grid is 100 Hz either way).
	frames := len(w.Data)
	cols := 0
	if frames > 0 {
		cols = len(w.Data[0])
	}
	ratio := 1.0
	if frames > 0 {
		ratio = float64(w.RawCount) / float64(frames)
	}
	quality := "ok"
	if ratio < 0.45 { // below a full 50 Hz window's ~0.5 ratio
		quality = "warn"
	}
	if ratio < 0.25 {
		quality = "bad"
	}
	meta := RepMeta{
		ID:      id,
		At:      time.Now().Format(time.RFC3339Nano),
		T0:      w.T0,
		Raw:     w.RawCount,
		Frames:  frames,
		Cols:    cols,
		Quality: quality,
	}
	b, _ := json.MarshalIndent(meta, "", "  ")
	_ = os.WriteFile(path+".json", b, 0o644)
	return meta, nil
}

// Reps lists a gesture's stored reps.
func (s *GestureDir) Reps(slug string) []RepMeta {
	entries, err := os.ReadDir(s.repsDir(slug))
	if err != nil {
		return nil
	}
	var out []RepMeta
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var m RepMeta
		if err := loadJSON(filepath.Join(s.repsDir(slug), e.Name()), &m); err == nil {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// RewriteRep overwrites one rep's window in place (same id), used by the
// action/reset split migration. Meta frames/cols/quality are recomputed;
// rawSamples is scaled proportionally to the new frame count.
func (s *GestureDir) RewriteRep(slug string, id int, w pipeline.Window) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(w.Data) == 0 {
		return fmt.Errorf("empty window")
	}
	path := filepath.Join(s.repsDir(slug), fmt.Sprintf("rep%04d.bin", id))
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	cols := len(w.Data[0])
	for _, row := range w.Data {
		raw := make([]float32, min(len(row), pipeline.WindowChannels))
		copy(raw, row)
		if err := binary.Write(f, binary.LittleEndian, raw); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	// Preserve identity/t0 from the existing sidecar when present.
	meta := RepMeta{ID: id, T0: w.T0, Quality: "ok"}
	var old RepMeta
	if b, err := os.ReadFile(path + ".json"); err == nil {
		_ = json.Unmarshal(b, &old)
		meta = old
	}
	if old.Frames > 0 {
		meta.Raw = int(float64(old.Raw) * float64(len(w.Data)) / float64(old.Frames))
	}
	meta.Frames = len(w.Data)
	meta.Cols = cols
	ratio := 1.0
	if len(w.Data) > 0 {
		ratio = float64(meta.Raw) / float64(len(w.Data))
	}
	meta.Quality = "ok"
	if ratio < 0.45 {
		meta.Quality = "warn"
	}
	if ratio < 0.25 {
		meta.Quality = "bad"
	}
	b, _ := json.MarshalIndent(meta, "", "  ")
	return os.WriteFile(path+".json", b, 0o644)
}

// ClearReps removes every rep of a gesture, keeping the gesture itself.
func (s *GestureDir) ClearReps(slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, g := range s.gestIndex() {
		if g.Slug == slug {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("unknown gesture %q", slug)
	}
	entries, err := os.ReadDir(s.repsDir(slug))
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".bin") {
			_ = os.Remove(filepath.Join(s.repsDir(slug), e.Name()))
			_ = os.Remove(filepath.Join(s.repsDir(slug), e.Name()+".json"))
		}
	}
	return nil
}

// DeleteRep removes one rep by id.
func (s *GestureDir) DeleteRep(slug string, id int) error {
	base := filepath.Join(s.repsDir(slug), fmt.Sprintf("rep%04d.bin", id))
	_ = os.Remove(base)
	return os.Remove(base + ".json")
}

// LoadDataset reads every stored rep for every gesture (used by the trainer).
// Returns raw windows instead of features so the caller can rebuild features
// after every change.
func (s *GestureDir) LoadDataset(slugs []string) ([][][]float32, []string, error) {
	var windows [][][]float32
	var labels []string
	for _, slug := range slugs {
		entries, err := os.ReadDir(s.repsDir(slug))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".bin") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(s.repsDir(slug), e.Name()))
			if err != nil {
				continue
			}
			// Frames/cols from the sidecar meta when present (variable-length
			// windows); legacy reps are fixed 300 frames, 6 or 13 cols by size.
			// Rows are padded to WindowChannels so feature building is uniform.
			frames, cols := 0, 0
			var meta RepMeta
			if b, err := os.ReadFile(filepath.Join(s.repsDir(slug), e.Name()) + ".json"); err == nil {
				_ = json.Unmarshal(b, &meta)
			}
			if meta.Frames > 0 && meta.Cols > 0 && len(data) == meta.Frames*meta.Cols*4 {
				frames, cols = meta.Frames, meta.Cols
			} else if c := len(data) / (4 * pipeline.WindowLen); c == 6 || c == pipeline.WindowChannels {
				frames, cols = pipeline.WindowLen, c
			}
			if frames > 0 && cols > 0 {
				w := make([][]float32, frames)
				for i := 0; i < frames; i++ {
					row := make([]float32, pipeline.WindowChannels)
					for j := 0; j < cols && j < pipeline.WindowChannels; j++ {
						off := (i*cols + j) * 4
						row[j] = float32FromBytes(data[off : off+4])
					}
					w[i] = row
				}
				windows = append(windows, w)
				labels = append(labels, slug)
			}
		}
	}
	return windows, labels, nil
}

// ModelPath is where the trained model JSON is written.
func (s *GestureDir) ModelPath() string { return filepath.Join(s.root, "model.json") }

// SaveModel writes the model JSON.
func (s *GestureDir) SaveModel(b []byte) error {
	return os.WriteFile(s.ModelPath(), b, 0o644)
}

// LoadModel reads the model JSON.
func (s *GestureDir) LoadModel() ([]byte, error) {
	return os.ReadFile(s.ModelPath())
}

// AxisModelPath is where the world-axis LDA model JSON is written.
func (s *GestureDir) AxisModelPath() string { return filepath.Join(s.root, "axis_model.json") }

// SaveAxisModel writes the axis model JSON.
func (s *GestureDir) SaveAxisModel(b []byte) error {
	return os.WriteFile(s.AxisModelPath(), b, 0o644)
}

// LoadAxisModel reads the axis model JSON.
func (s *GestureDir) LoadAxisModel() ([]byte, error) {
	return os.ReadFile(s.AxisModelPath())
}

// ---- folders (gesture groupings) ----

func (s *GestureDir) foldersPath() string { return filepath.Join(s.root, "folders.json") }

func (s *GestureDir) folderIndex() []string {
	var fs []string
	b, err := os.ReadFile(s.foldersPath())
	if err == nil {
		_ = json.Unmarshal(b, &fs)
	}
	return fs
}

func (s *GestureDir) folderSave(fs []string) error {
	b, err := json.MarshalIndent(fs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.foldersPath(), b, 0o644)
}

// canonicalFolderLocked trims and maps to the registered casing ("" stays).
func (s *GestureDir) canonicalFolderLocked(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	for _, f := range s.folderIndex() {
		if strings.EqualFold(f, name) {
			return f
		}
	}
	return name
}

func (s *GestureDir) folderExistsLocked(name string) bool {
	for _, f := range s.folderIndex() {
		if strings.EqualFold(f, name) {
			return true
		}
	}
	return false
}

func (s *GestureDir) folderAddLocked(name string) {
	fs := s.folderIndex()
	fs = append(fs, name)
	_ = s.folderSave(fs)
}

// Folders lists folder names: registry order first, then any folder used by
// a gesture but missing from the registry (legacy/safety net).
func (s *GestureDir) Folders() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]string(nil), s.folderIndex()...)
	seen := map[string]bool{}
	for _, f := range out {
		seen[strings.ToLower(f)] = true
	}
	for _, g := range s.gestIndex() {
		if g.Folder != "" && !seen[strings.ToLower(g.Folder)] {
			out = append(out, g.Folder)
			seen[strings.ToLower(g.Folder)] = true
		}
	}
	return out
}

// CreateFolder registers a new (possibly empty) folder.
func (s *GestureDir) CreateFolder(name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("empty folder name")
	}
	if s.folderExistsLocked(name) {
		return s.canonicalFolderLocked(name), fmt.Errorf("folder %q already exists", name)
	}
	s.folderAddLocked(name)
	return name, nil
}

// RenameFolder renames a folder everywhere (registry + gestures).
func (s *GestureDir) RenameFolder(old, newName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old = s.canonicalFolderLocked(old)
	newName = strings.TrimSpace(newName)
	if old == "" || newName == "" {
		return fmt.Errorf("folder name required")
	}
	if !s.folderExistsLocked(old) {
		return fmt.Errorf("unknown folder %q", old)
	}
	if s.folderExistsLocked(newName) && !strings.EqualFold(newName, old) {
		return fmt.Errorf("folder %q already exists", newName)
	}
	fs := s.folderIndex()
	for i := range fs {
		if strings.EqualFold(fs[i], old) {
			fs[i] = newName
		}
	}
	if err := s.folderSave(fs); err != nil {
		return err
	}
	gs := s.gestIndex()
	changed := false
	for i := range gs {
		if strings.EqualFold(gs[i].Folder, old) {
			gs[i].Folder = newName
			changed = true
		}
	}
	if changed {
		return s.gestSave(gs)
	}
	return nil
}

// DeleteFolder removes a folder; its gestures become ungrouped.
func (s *GestureDir) DeleteFolder(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = s.canonicalFolderLocked(name)
	if name == "" {
		return fmt.Errorf("folder name required")
	}
	fs := s.folderIndex()
	kept := fs[:0]
	for _, f := range fs {
		if !strings.EqualFold(f, name) {
			kept = append(kept, f)
		}
	}
	if err := s.folderSave(kept); err != nil {
		return err
	}
	gs := s.gestIndex()
	changed := false
	for i := range gs {
		if strings.EqualFold(gs[i].Folder, name) {
			gs[i].Folder = ""
			changed = true
		}
	}
	if changed {
		return s.gestSave(gs)
	}
	return nil
}

// SetFolder assigns (or ungroups, folder="") a gesture.
func (s *GestureDir) SetFolder(slug, folder string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	folder = s.canonicalFolderLocked(folder)
	if folder != "" && !s.folderExistsLocked(folder) {
		s.folderAddLocked(folder)
	}
	gs := s.gestIndex()
	for i := range gs {
		if gs[i].Slug == slug {
			gs[i].Folder = folder
			return s.gestSave(gs)
		}
	}
	return fmt.Errorf("unknown gesture %q", slug)
}

// ---- active folder (the dataset subset the model trains/detects on) ----

func (s *GestureDir) activePath() string { return filepath.Join(s.root, "active.json") }

// ActiveFolder returns the persisted active folder ("" = all gestures).
func (s *GestureDir) ActiveFolder() string {
	var v struct {
		Folder string `json:"folder"`
	}
	if b, err := os.ReadFile(s.activePath()); err == nil {
		_ = json.Unmarshal(b, &v)
	}
	return v.Folder
}

// SetActiveFolder persists the active folder selection.
func (s *GestureDir) SetActiveFolder(folder string) error {
	b, _ := json.MarshalIndent(map[string]string{"folder": folder}, "", "  ")
	return os.WriteFile(s.activePath(), b, 0o644)
}

// ---- per-folder model mode ("softmax" | "tunnel") ----

func (s *GestureDir) modesPath() string { return filepath.Join(s.root, "modes.json") }

// FolderMode returns the model mode for a folder ("" = all gestures):
// "tunnel" or default "softmax".
func (s *GestureDir) FolderMode(folder string) string {
	var m map[string]string
	if b, err := os.ReadFile(s.modesPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	if m[folder] == "tunnel" || m[folder] == "axis" {
		return m[folder]
	}
	return "softmax"
}

// SetFolderMode persists the model mode for a folder ("" = all).
func (s *GestureDir) SetFolderMode(folder, mode string) error {
	var m map[string]string
	if b, err := os.ReadFile(s.modesPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	if m == nil {
		m = map[string]string{}
	}
	if mode == "tunnel" || mode == "axis" {
		m[folder] = mode
	} else {
		delete(m, folder)
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(s.modesPath(), b, 0o644)
}

// ---- per-folder drop-resets ----

func (s *GestureDir) dropsPath() string { return filepath.Join(s.root, "drops.json") }

// FolderDropResets reports whether live reset (return-to-rest) segments
// are silently dropped for a folder ("" = all gestures). Default is ON:
// folders with no explicit entry drop resets; an explicit false entry
// (stored by SetFolderDropResets) turns it off for that folder.
func (s *GestureDir) FolderDropResets(folder string) bool {
	var m map[string]bool
	if b, err := os.ReadFile(s.dropsPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	if v, ok := m[folder]; ok {
		return v
	}
	return true
}

// SetFolderDropResets persists the drop-resets toggle for a folder.
func (s *GestureDir) SetFolderDropResets(folder string, drop bool) error {
	var m map[string]bool
	if b, err := os.ReadFile(s.dropsPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	if m == nil {
		m = map[string]bool{}
	}
	m[folder] = drop // explicit false must persist against the default-true
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(s.dropsPath(), b, 0o644)
}

// ---- explicit negative-class marks (per gesture slug) ----

func (s *GestureDir) negativesPath() string { return filepath.Join(s.root, "negativeClasses.json") }

// NegativeMarks returns explicit per-slug marks: slug -> negative?
// A present false entry explicitly un-marks a convention-named slug.
func (s *GestureDir) NegativeMarks() map[string]bool {
	m := map[string]bool{}
	if b, err := os.ReadFile(s.negativesPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// SetNegative persists an explicit negative mark for a gesture slug.
func (s *GestureDir) SetNegative(slug string, neg bool) error {
	m := s.NegativeMarks()
	m[slug] = neg
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(s.negativesPath(), b, 0o644)
}

// ---- per-folder tunnel tunings ----

func (s *GestureDir) tuningsPath() string { return filepath.Join(s.root, "tunings.json") }

// TunnelParams returns the tunings for a folder (defaults when unset).
func (s *GestureDir) TunnelParams(folder string) tube.Params {
	p := tube.DefaultParams()
	var m map[string]tube.Params
	if b, err := os.ReadFile(s.tuningsPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	if v, ok := m[folder]; ok {
		// Stored params were saved clamped+complete by SetTunnelParams;
		// start from defaults so any omitted field keeps its default.
		p = v
	}
	return p.Clamped()
}

// SetTunnelParams persists tunings for a folder ("" = all gestures).
func (s *GestureDir) SetTunnelParams(folder string, p tube.Params) error {
	var m map[string]tube.Params
	if b, err := os.ReadFile(s.tuningsPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	if m == nil {
		m = map[string]tube.Params{}
	}
	m[folder] = p.Clamped()
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(s.tuningsPath(), b, 0o644)
}

func float32FromBytes(b []byte) float32 {
	bits := binary.LittleEndian.Uint32(b)
	return math.Float32frombits(bits)
}

// helpers kept single-line to avoid clutter
func loadJSON(p string, v any) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
