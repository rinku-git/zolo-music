package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/fredyaranmx/musicapp/internal/admin"
)

func (s *server) adminCatalogReady(w http.ResponseWriter) bool {
	if s.opts.Admin == nil {
		writeProblem(w, http.StatusServiceUnavailable, "admin_unavailable", "administración no configurada")
		return false
	}
	return true
}

func queryInt64(r *http.Request, key string) (int64, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func pathInt64(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || n <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid_id", "id inválido")
		return 0, false
	}
	return n, true
}

func (s *server) adminStats(w http.ResponseWriter, r *http.Request) {
	if !s.adminCatalogReady(w) {
		return
	}
	ttl := s.opts.Config.EffectiveStatsCacheTTL()
	if ttl > 0 {
		s.statsMu.Lock()
		if s.statsValid && time.Since(s.statsAt) < ttl {
			stats := s.statsCache
			s.statsMu.Unlock()
			writeJSON(w, http.StatusOK, stats)
			return
		}
		s.statsMu.Unlock()
	}
	stats, err := s.opts.Admin.Stats(r.Context())
	if err != nil {
		s.writeAdminCatalogError(w, "estadísticas", err)
		return
	}
	if ttl > 0 {
		s.statsMu.Lock()
		s.statsCache = stats
		s.statsAt = time.Now()
		s.statsValid = true
		s.statsMu.Unlock()
	}
	writeJSON(w, http.StatusOK, stats)
}

// invalidateStats descarta la caché de /v1/admin/stats tras una mutación.
func (s *server) invalidateStats() {
	s.statsMu.Lock()
	s.statsValid = false
	s.statsMu.Unlock()
}

func (s *server) adminReviewQueue(w http.ResponseWriter, r *http.Request) {
	if !s.adminCatalogReady(w) {
		return
	}
	limit, ok := listLimit(r)
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit debe estar entre 1 y 200")
		return
	}
	after, ok := queryInt64(r, "after")
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid_cursor", "after debe ser un entero")
		return
	}
	page, err := s.opts.Admin.ReviewQueue(r.Context(), admin.ReviewOptions{
		After:  after,
		Limit:  limit,
		Status: r.URL.Query().Get("status"),
	})
	if err != nil {
		s.writeAdminCatalogError(w, "cola de revisión", err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *server) adminResolveReview(w http.ResponseWriter, r *http.Request) {
	defer s.invalidateStats()
	if !s.adminCatalogReady(w) {
		return
	}
	id, ok := pathInt64(w, r)
	if !ok {
		return
	}
	ac, _ := currentAuth(r.Context())
	if err := s.opts.Admin.ResolveReview(r.Context(), id, ac.User.ID); err != nil {
		s.writeAdminCatalogError(w, "resolver revisión", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) adminCandidates(w http.ResponseWriter, r *http.Request) {
	if !s.adminCatalogReady(w) {
		return
	}
	limit, ok := listLimit(r)
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit debe estar entre 1 y 200")
		return
	}
	after, ok := queryInt64(r, "after")
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid_cursor", "after debe ser un entero")
		return
	}
	page, err := s.opts.Admin.Candidates(r.Context(), admin.CandidateOptions{
		After:  after,
		Limit:  limit,
		Status: r.URL.Query().Get("status"),
	})
	if err != nil {
		s.writeAdminCatalogError(w, "candidatos", err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *server) adminResolveCandidate(w http.ResponseWriter, r *http.Request) {
	defer s.invalidateStats()
	if !s.adminCatalogReady(w) {
		return
	}
	id, ok := pathInt64(w, r)
	if !ok {
		return
	}
	var req struct {
		Accept *bool `json:"accept"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Accept == nil {
		writeProblem(w, http.StatusBadRequest, "invalid_body", "falta accept")
		return
	}
	ac, _ := currentAuth(r.Context())
	if err := s.opts.Admin.ResolveCandidate(r.Context(), id, ac.User.ID, *req.Accept); err != nil {
		s.writeAdminCatalogError(w, "resolver candidato", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) adminBulkEditRecordings(w http.ResponseWriter, r *http.Request) {
	defer s.invalidateStats()
	if !s.adminCatalogReady(w) {
		return
	}
	var req admin.RecordingBulkEdit
	if !s.decodeJSON(w, r, &req) {
		return
	}
	ac, _ := currentAuth(r.Context())
	count, err := s.opts.Admin.BulkEditRecordings(r.Context(), ac.User.ID, req)
	if err != nil {
		s.writeAdminCatalogError(w, "edición masiva", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": count})
}

func (s *server) adminRecordingOverride(w http.ResponseWriter, r *http.Request) {
	defer s.invalidateStats()
	if !s.adminCatalogReady(w) {
		return
	}
	id := chi.URLParam(r, "id")
	if badUUID(w, id) {
		return
	}
	var req admin.OverrideInput
	if !s.decodeJSON(w, r, &req) {
		return
	}
	ac, _ := currentAuth(r.Context())
	value, err := s.opts.Admin.SetRecordingOverride(r.Context(), id, ac.User.ID, req)
	if err != nil {
		s.writeAdminCatalogError(w, "override de grabación", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"field": req.Field, "value": value})
}

func (s *server) adminReleaseOverride(w http.ResponseWriter, r *http.Request) {
	defer s.invalidateStats()
	if !s.adminCatalogReady(w) {
		return
	}
	id := chi.URLParam(r, "id")
	if badUUID(w, id) {
		return
	}
	var req admin.OverrideInput
	if !s.decodeJSON(w, r, &req) {
		return
	}
	ac, _ := currentAuth(r.Context())
	value, err := s.opts.Admin.SetReleaseOverride(r.Context(), id, ac.User.ID, req)
	if err != nil {
		s.writeAdminCatalogError(w, "override de edición", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"field": req.Field, "value": value})
}

func (s *server) adminReconcile(w http.ResponseWriter, r *http.Request) {
	defer s.invalidateStats()
	if s.opts.Reconcile == nil {
		writeProblem(w, http.StatusServiceUnavailable, "reconcile_unavailable", "reconciliación no configurada")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	summary, err := s.opts.Reconcile.Run(ctx)
	if err != nil {
		s.writeAdminCatalogError(w, "reconciliar catálogo", err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *server) writeAdminCatalogError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, admin.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not_found", "recurso no encontrado")
	case errors.Is(err, admin.ErrInvalidInput):
		writeProblem(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, admin.ErrTooMany):
		writeProblem(w, http.StatusUnprocessableEntity, "too_many", err.Error())
	case errors.Is(err, admin.ErrConflict):
		writeProblem(w, http.StatusConflict, "conflict", "el recurso ya fue resuelto")
	default:
		s.log.Error("admin catálogo", "op", op, "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "error interno")
	}
}
