package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"gesture-visualiser/internal/ml/tube"
)

// ML gesture pipeline routes (embedded 6dof-trainer). All handlers no-op with
// supported=false when no ML service is configured.

func (s *Server) registerMLRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/ml/status", func(w http.ResponseWriter, r *http.Request) {
		if s.opts.ML == nil {
			writeJSON(w, map[string]any{"ok": true, "supported": false})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "supported": true, "ml": s.opts.ML.Status()})
	})
	mux.HandleFunc("/api/ml/gestures", s.mlGestures)
	mux.HandleFunc("/api/ml/gestures/{slug}", s.mlDeleteGesture)
	mux.HandleFunc("/api/ml/gestures/{slug}/kind", s.mlSetGestureKind)
	mux.HandleFunc("/api/ml/gestures/{slug}/rename", s.mlRenameGesture)
	mux.HandleFunc("/api/ml/gestures/{slug}/clearSamples", s.mlClearSamples)
	mux.HandleFunc("/api/ml/gestures/{slug}/splitActionReset", s.mlSplitActionReset)
	mux.HandleFunc("/api/ml/reps/delete", s.mlDeleteRep)
	mux.HandleFunc("/api/ml/reps/data", s.mlRepData)
	mux.HandleFunc("/api/ml/record/start", s.mlRecordStart)
	mux.HandleFunc("/api/ml/record/stop", s.mlRecordStop)
	mux.HandleFunc("/api/ml/retrain", s.mlRetrain)
	mux.HandleFunc("/api/ml/detect", s.mlDetect)
	mux.HandleFunc("/api/ml/resetCounts", s.mlResetCounts)
	mux.HandleFunc("/api/ml/resetYaw", s.mlResetYaw)
	mux.HandleFunc("/api/ml/classify", s.mlClassify)
	mux.HandleFunc("/api/ml/tube", s.mlTube)
	mux.HandleFunc("/api/ml/tunnelParams", s.mlTunnelParams)
	mux.HandleFunc("/api/ml/folders", s.mlFolders)
	mux.HandleFunc("/api/ml/folders/delete", s.mlDeleteFolder)
	mux.HandleFunc("/api/ml/folders/rename", s.mlRenameFolder)
	mux.HandleFunc("/api/ml/folders/mode", s.mlFolderMode)
	mux.HandleFunc("/api/ml/folders/dropResets", s.mlFolderDropResets)
	mux.HandleFunc("/api/ml/negatives", s.mlNegatives)
	mux.HandleFunc("/api/ml/gestures/{slug}/folder", s.mlSetGestureFolder)
	mux.HandleFunc("/api/ml/activeFolder", s.mlActiveFolder)
	mux.HandleFunc("/api/ml/detectsnapshot", s.mlDetectSnapshot)
	mux.HandleFunc("/api/ml/detections", s.mlDetections)
	mux.HandleFunc("/api/ml/detections/clear", s.mlClearDetections)
	mux.HandleFunc("/api/ml/detections/{id}", s.mlDeleteDetection)
	mux.HandleFunc("/api/ml/segments", s.mlSegments)
	mux.HandleFunc("/api/ml/segments/{id}/data", s.mlSegmentData)
	mux.HandleFunc("/api/eval/start", s.evalStart)
	mux.HandleFunc("/api/eval/trial", s.evalTrial)
	mux.HandleFunc("/api/eval/stop", s.evalStop)
	mux.HandleFunc("/api/eval/status", s.evalStatus)
	mux.HandleFunc("/api/eval/harvest", s.evalHarvest)
	mux.HandleFunc("/api/eval/harvest/undo", s.evalHarvestUndo)
	mux.HandleFunc("/api/eval/harvest/staged", s.evalStagedList)
	mux.HandleFunc("/api/eval/harvest/commit", s.evalHarvestCommit)
	mux.HandleFunc("/api/eval/harvest/discard", s.evalHarvestDiscard)
}

func (s *Server) mlUnavailable(w http.ResponseWriter) {
	writeJSON(w, map[string]any{"ok": false, "supported": false, "error": "ML service not enabled"})
}

func (s *Server) mlGestures(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	switch r.Method {
	case http.MethodGet:
		gs, err := s.opts.ML.Gestures()
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "gestures": gs})
	case http.MethodPost:
		var req struct {
			Name   string `json:"name"`
			Kind   string `json:"kind"`
			Folder string `json:"folder"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		g, err := s.opts.ML.CreateGesture(req.Name, req.Kind, req.Folder)
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "gesture": g})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) mlDeleteGesture(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if err := s.opts.ML.DeleteGesture(r.PathValue("slug")); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) mlRenameGesture(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	slug := r.PathValue("slug")
	if err := s.opts.ML.RenameGesture(slug, req.Name); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "slug": slug, "name": req.Name})
}

func (s *Server) mlClearSamples(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	slug := r.PathValue("slug")
	if err := s.opts.ML.ClearSamples(slug); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "slug": slug})
}

func (s *Server) mlSplitActionReset(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	slug := r.PathValue("slug")
	updated, skipped, err := s.opts.ML.SplitActionResetReps(slug)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "slug": slug, "updated": updated, "skipped": skipped})
}

func (s *Server) mlSetGestureKind(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Kind string `json:"kind"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	slug := r.PathValue("slug")
	if err := s.opts.ML.SetGestureKind(slug, req.Kind); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "slug": slug, "kind": s.opts.ML.GestureKind(slug)})
}

func (s *Server) mlDeleteRep(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	var req struct {
		Slug string `json:"slug"`
		ID   int    `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := s.opts.ML.DeleteRep(req.Slug, req.ID); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// mlRepData returns one stored repwindow ([300][6] accel-g/gyro-dps rows) for
// aggregate playback in the 3D viewer.
func (s *Server) mlRepData(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	slug := r.URL.Query().Get("slug")
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if slug == "" || err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": "slug + numeric id required"})
		return
	}
	data, meta, err := s.opts.ML.RepData(slug, id)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "slug": slug, "id": id, "meta": meta, "data": data})
}

func (s *Server) mlRecordStart(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	var req struct {
		Slug   string `json:"slug"`
		Target int    `json:"target"`
		Single bool   `json:"single"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := s.opts.ML.StartRecord(req.Slug, req.Target, req.Single); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) mlRecordStop(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	s.opts.ML.StopRecord()
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) mlRetrain(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	var req struct {
		FullCV bool `json:"fullCV"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	go s.opts.ML.Retrain(req.FullCV)
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) mlDetect(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	var req struct {
		On        bool     `json:"on"`
		Threshold *float64 `json:"threshold,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.opts.ML.SetDetect(req.On, req.Threshold)
	writeJSON(w, map[string]any{"ok": true, "on": req.On, "threshold": s.opts.ML.Det.Threshold})
}

// mlResetYaw arms an explicit yaw capture: hold the ring still in a
// comfortable posture for ~0.5s; the post-click still run's heading
// becomes the twist delta frozen at the next gesture onset. Result
// (done/failed + delta) arrives via /api/status yawCaptureState.
func (s *Server) mlResetYaw(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if err := s.opts.ML.ResetYaw(); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "capturing": true})
}

func (s *Server) mlResetCounts(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	s.opts.ML.ResetCounts()
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) mlDetections(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	recs, err := s.opts.ML.Detections()
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "detections": recs})
}

func (s *Server) mlClearDetections(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if err := s.opts.ML.ClearDetections(); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) mlDeleteDetection(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": "numeric id required"})
		return
	}
	if err := s.opts.ML.DeleteDetection(id); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// mlSegments returns recent per-segment decision records (every completed
// segment incl. unknown/gated/rejected, with verdict + scores).
func (s *Server) mlSegments(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	writeJSON(w, map[string]any{"ok": true, "segments": s.opts.ML.Segments(limit)})
}

// mlSegmentData returns one segment's stored window rows.
func (s *Server) mlSegmentData(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": "numeric id required"})
		return
	}
	data, err := s.opts.ML.SegmentData(id)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "id": id, "frames": len(data), "data": data})
}

func (s *Server) mlClassify(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	name, top3, _, _ := s.opts.ML.ClassifyOnce()
	writeJSON(w, map[string]any{"ok": true, "gesture": name, "top3": top3})
}

// mlTube gets/sets the tube reject gate (veto-only envelope check applied
// after the softmax winner is chosen; it never picks the gesture itself).
func (s *Server) mlTube(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, map[string]any{"ok": true, "tube": s.opts.ML.TubeStatus()})
	case http.MethodPost:
		var req struct {
			Enabled   *bool    `json:"enabled,omitempty"`
			Tolerance *float64 `json:"tolerance,omitempty"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		enabled := s.opts.ML.Det.TubeEnabled
		tol := s.opts.ML.Det.TubeTolerance
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		if req.Tolerance != nil && *req.Tolerance > 0 {
			tol = *req.Tolerance
		}
		s.opts.ML.SetTube(enabled, tol)
		writeJSON(w, map[string]any{"ok": true, "tube": s.opts.ML.TubeStatus()})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) mlFolders(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	switch r.Method {
	case http.MethodGet:
		folders, active := s.opts.ML.FoldersWithCounts()
		writeJSON(w, map[string]any{"ok": true, "folders": folders, "activeFolder": active, "allMode": s.opts.ML.AllMode(), "allDropResets": s.opts.ML.AllDropResets(), "modelMode": s.opts.ML.ModelMode()})
	case http.MethodPost:
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		name, err := s.opts.ML.CreateFolder(req.Name)
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		folders, active := s.opts.ML.FoldersWithCounts()
		writeJSON(w, map[string]any{"ok": true, "folder": name, "folders": folders, "activeFolder": active})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) mlDeleteFolder(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := s.opts.ML.DeleteFolder(req.Name); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	folders, active := s.opts.ML.FoldersWithCounts()
	writeJSON(w, map[string]any{"ok": true, "folders": folders, "activeFolder": active})
}

func (s *Server) mlRenameFolder(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	var req struct {
		Name    string `json:"name"`
		NewName string `json:"newName"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := s.opts.ML.RenameFolder(req.Name, req.NewName); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	folders, active := s.opts.ML.FoldersWithCounts()
	writeJSON(w, map[string]any{"ok": true, "folders": folders, "activeFolder": active})
}

func (s *Server) mlFolderMode(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	var req struct {
		Folder string `json:"folder"`
		Mode   string `json:"mode"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := s.opts.ML.SetFolderMode(req.Folder, req.Mode); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	folders, active := s.opts.ML.FoldersWithCounts()
	writeJSON(w, map[string]any{"ok": true, "folder": req.Folder, "mode": s.opts.ML.ModelMode(), "folders": folders, "activeFolder": active})
}

func (s *Server) mlFolderDropResets(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	var req struct {
		Folder string `json:"folder"`
		Drop   bool   `json:"drop"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := s.opts.ML.SetFolderDropResets(req.Folder, req.Drop); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	folders, active := s.opts.ML.FoldersWithCounts()
	writeJSON(w, map[string]any{"ok": true, "folder": req.Folder, "dropResets": req.Drop, "folders": folders, "activeFolder": active})
}

// mlNegatives gets/sets explicit per-gesture negative marks. Marked
// gestures train normally but never fire (top-1 negative = UNKNOWN).
func (s *Server) mlNegatives(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, map[string]any{"ok": true, "marks": s.opts.ML.NegativeMarks()})
	case http.MethodPost:
		var req struct {
			Slug     string `json:"slug"`
			Negative bool   `json:"negative"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if err := s.opts.ML.SetNegative(req.Slug, req.Negative); err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "slug": req.Slug, "negative": req.Negative, "marks": s.opts.ML.NegativeMarks()})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) mlSetGestureFolder(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	var req struct {
		Folder string `json:"folder"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	slug := r.PathValue("slug")
	if err := s.opts.ML.SetGestureFolder(slug, req.Folder); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	folders, active := s.opts.ML.FoldersWithCounts()
	writeJSON(w, map[string]any{"ok": true, "slug": slug, "folder": req.Folder, "folders": folders, "activeFolder": active})
}

func (s *Server) mlActiveFolder(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	var req struct {
		Folder string `json:"folder"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := s.opts.ML.SetActiveFolder(req.Folder); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "activeFolder": s.opts.ML.ActiveFolder()})
}

// mlTunnelParams gets/sets per-folder tunnel tunings (envelope widening,
// smoothing, turn-point weight/prominence, calibration multiplier).
// Changing the active folder's params refits its tubes automatically.
func (s *Server) mlTunnelParams(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, map[string]any{"ok": true, "folder": s.opts.ML.ActiveFolder(), "params": s.opts.ML.TunnelParams()})
	case http.MethodPost:
		var req struct {
			Folder string      `json:"folder"`
			Params tube.Params `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := s.opts.ML.SetTunnelParams(req.Folder, req.Params); err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "folder": req.Folder, "params": s.opts.ML.TunnelParamsFor(req.Folder)})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) mlDetectSnapshot(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	writeJSON(w, map[string]any{
		"ok":        true,
		"enabled":   s.opts.ML.Det.Enabled,
		"counts":    s.opts.ML.Det.SnapshotCounts(),
		"threshold": s.opts.ML.Det.Threshold,
	})
}
