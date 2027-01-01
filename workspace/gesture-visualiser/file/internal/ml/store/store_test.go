package store

import (
	"testing"

	"gesture-visualiser/internal/ml/pipeline"
)

func testWindow(frames, cols int) pipeline.Window {
	data := make([][]float32, frames)
	for i := range data {
		row := make([]float32, cols)
		for j := range row {
			row[j] = float32(i + j)
		}
		data[i] = row
	}
	return pipeline.Window{Data: data, T0: 1000, RawCount: frames / 2}
}

func TestKindNormalizationAndPersistence(t *testing.T) {
	if NormalizeKind("") != KindLoop || NormalizeKind("bogus") != KindLoop {
		t.Fatal("empty/unknown kinds must normalize to loop")
	}
	if NormalizeKind(KindActionReset) != KindActionReset {
		t.Fatal("action-reset must round-trip")
	}
	st := New(t.TempDir())
	g, err := st.CreateKind("Flick Pair", KindActionReset)
	if err != nil {
		t.Fatal(err)
	}
	gs, _ := st.List()
	if len(gs) != 1 || gs[0].Kind != KindActionReset {
		t.Fatalf("kind not persisted: %+v", gs)
	}
	if err := st.SetKind(g.Slug, "loop"); err != nil {
		t.Fatal(err)
	}
	gs, _ = st.List()
	if gs[0].Kind != KindLoop {
		t.Fatalf("SetKind loop = %q", gs[0].Kind)
	}
	if err := st.SetKind("missing", "loop"); err == nil {
		t.Fatal("SetKind on unknown slug must fail")
	}
}

func TestFoldersAndActiveFolder(t *testing.T) {
	st := New(t.TempDir())
	g1, err := st.CreateKindFolder("Alpha One", KindLoop, "Set A")
	if err != nil {
		t.Fatal(err)
	}
	g2, err := st.Create("Beta One")
	if err != nil {
		t.Fatal(err)
	}
	if g1.Folder != "Set A" || g2.Folder != "" {
		t.Fatalf("create folder assignment wrong: %+v %+v", g1.Folder, g2.Folder)
	}
	if fs := st.Folders(); len(fs) != 1 || fs[0] != "Set A" {
		t.Fatalf("folders = %v", fs)
	}
	if _, err := st.CreateFolder("set a"); err == nil {
		t.Fatal("duplicate folder (case-insensitive) must fail")
	}
	if err := st.SetFolder(g2.Slug, "set a"); err != nil {
		t.Fatal(err)
	}
	gs, _ := st.List()
	if gs[1].Folder != "Set A" {
		t.Fatalf("canonical casing not applied: %q", gs[1].Folder)
	}
	if err := st.RenameFolder("Set A", "Set B"); err != nil {
		t.Fatal(err)
	}
	gs, _ = st.List()
	if gs[0].Folder != "Set B" || gs[1].Folder != "Set B" {
		t.Fatalf("rename did not propagate: %+v", gs)
	}
	if err := st.SetActiveFolder("Set B"); err != nil {
		t.Fatal(err)
	}
	if got := st.ActiveFolder(); got != "Set B" {
		t.Fatalf("active folder = %q", got)
	}
	if err := st.DeleteFolder("Set B"); err != nil {
		t.Fatal(err)
	}
	gs, _ = st.List()
	if gs[0].Folder != "" || len(st.Folders()) != 0 {
		t.Fatalf("delete should ungroup: %+v folders=%v", gs, st.Folders())
	}
}

func TestRename(t *testing.T) {
	st := New(t.TempDir())
	g, err := st.Create("Old Name")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Create("Other"); err != nil {
		t.Fatal(err)
	}
	if err := st.Rename(g.Slug, "Other"); err == nil {
		t.Fatal("rename to existing name must fail")
	}
	if err := st.Rename(g.Slug, "  "); err == nil {
		t.Fatal("rename to blank must fail")
	}
	if err := st.Rename("missing", "X"); err == nil {
		t.Fatal("rename unknown slug must fail")
	}
	if err := st.Rename(g.Slug, "New Name"); err != nil {
		t.Fatal(err)
	}
	gs, _ := st.List()
	if gs[0].Name != "New Name" || gs[0].Slug != g.Slug {
		t.Fatalf("after rename: %+v", gs[0])
	}
}

func TestClearRepsKeepsGesture(t *testing.T) {
	st := New(t.TempDir())
	g, err := st.Create("Clearable")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveRep(g.Slug, testWindow(60, pipeline.WindowChannels)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveRep(g.Slug, testWindow(60, pipeline.WindowChannels)); err != nil {
		t.Fatal(err)
	}
	if err := st.ClearReps(g.Slug); err != nil {
		t.Fatal(err)
	}
	if reps := st.Reps(g.Slug); len(reps) != 0 {
		t.Fatalf("reps after clear = %d, want 0", len(reps))
	}
	gs, _ := st.List()
	if len(gs) != 1 || gs[0].Slug != g.Slug {
		t.Fatalf("gesture must survive clear: %+v", gs)
	}
	if err := st.ClearReps("missing"); err == nil {
		t.Fatal("clear on unknown slug must fail")
	}
}

func TestSaveLoadVariableWindow(t *testing.T) {
	st := New(t.TempDir())
	g, err := st.Create("varwin")
	if err != nil {
		t.Fatal(err)
	}
	meta, err := st.SaveRep(g.Slug, testWindow(137, pipeline.WindowChannels))
	if err != nil {
		t.Fatal(err)
	}
	if meta.Frames != 137 || meta.Cols != pipeline.WindowChannels {
		t.Fatalf("meta frames/cols = %d/%d", meta.Frames, meta.Cols)
	}
	// 68 raw / 137 frames ≈ 0.5 (full 50 Hz coverage) => ok.
	if meta.Quality != "ok" {
		t.Fatalf("quality = %q, want ok", meta.Quality)
	}
	windows, labels, err := st.LoadDataset([]string{g.Slug})
	if err != nil || len(windows) != 1 || len(labels) != 1 {
		t.Fatalf("load: err=%v windows=%d", err, len(windows))
	}
	if len(windows[0]) != 137 || len(windows[0][5]) != pipeline.WindowChannels {
		t.Fatalf("loaded shape frames=%d cols=%d", len(windows[0]), len(windows[0][5]))
	}
	if windows[0][5][3] != 8 { // frame5 col3 = 5+3
		t.Fatalf("value = %v, want 8", windows[0][5][3])
	}
}
