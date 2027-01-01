package server

import (
	"encoding/json"
	"net/http"

	"gesture-visualiser/internal/mlsvc"
)

// Prompt-driven evaluation/scoring session endpoints: raw stream + scored
// trials persist under <data>/eval/ (see internal/mlsvc/eval.go).

func (s *Server) evalStart(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	sess, err := s.opts.ML.EvalStart()
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, sess)
}

func (s *Server) evalTrial(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	res, err := s.opts.ML.EvalTrial(body)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, res)
}

func (s *Server) evalStop(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	res, err := s.opts.ML.EvalStop()
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, res)
}

// evalHarvest saves one prompt-labelled segment from a training-mode
// Device Selection session as a training rep (filtered + burst-cropped
// server-side; see mlsvc.HarvestRep). With a sessionId the rep is staged
// for the end-of-session keep/discard choice instead of entering the store.
func (s *Server) evalHarvest(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Slug      string `json:"slug"`
		StartMs   uint64 `json:"startMs"`
		EndMs     uint64 `json:"endMs"`
		Verdict   string `json:"verdict"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	res, err := s.opts.ML.HarvestRep(req.SessionID, req.Slug, req.StartMs, req.EndMs, req.Verdict)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, res)
}

// evalStagedList returns staged samples grouped by slug for the
// end-of-session keep/discard modal.
func (s *Server) evalStagedList(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	sessionID := r.URL.Query().Get("sessionId")
	staged, err := s.opts.ML.ListStaged(sessionID)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	total := 0
	for _, v := range staged {
		total += len(v)
	}
	writeJSON(w, map[string]any{"ok": true, "sessionId": sessionID, "staged": staged, "total": total})
}

// evalHarvestCommit moves the selected staged samples into the gesture
// store and retrains; the rest of the session's staging area is discarded.
func (s *Server) evalHarvestCommit(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string            `json:"sessionId"`
		Keep      []mlsvc.StagedRef `json:"keep"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	kept, err := s.opts.ML.CommitStaged(req.SessionID, req.Keep)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "kept": kept})
}

// evalHarvestDiscard deletes a session's whole staging area.
func (s *Server) evalHarvestDiscard(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := s.opts.ML.DiscardStaged(req.SessionID); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// evalHarvestUndo removes a previously harvested rep (redo flow: delete
// the sample, retrain, and let the user perform the gesture again).
func (s *Server) evalHarvestUndo(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Slug      string `json:"slug"`
		ID        int    `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	// Staged samples are deleted from staging; committed reps from the store.
	if req.SessionID != "" && s.opts.ML.DeleteStaged(req.SessionID, req.Slug, req.ID) {
		writeJSON(w, map[string]any{"ok": true, "slug": req.Slug, "id": req.ID, "staged": true})
		return
	}
	if err := s.opts.ML.DeleteRep(req.Slug, req.ID); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "slug": req.Slug, "id": req.ID})
}

func (s *Server) evalStatus(w http.ResponseWriter, r *http.Request) {
	if s.opts.ML == nil {
		s.mlUnavailable(w)
		return
	}
	writeJSON(w, s.opts.ML.EvalStatus())
}
