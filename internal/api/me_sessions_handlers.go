package api

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

// listMySessions lista las sesiones activas del usuario autenticado.
func (s *server) listMySessions(w http.ResponseWriter, r *http.Request) {
	ac, ok := currentAuth(r.Context())
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	sessions, err := s.opts.Auth.ListSessions(r.Context(), ac.User.ID)
	if err != nil {
		s.log.Error("listar sesiones propias", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "no se pudieron listar las sesiones")
		return
	}
	now := time.Now()
	out := make([]sessionDTO, 0, len(sessions))
	for _, sess := range sessions {
		if sess.RevokedAt != nil || !sess.ExpiresAt.After(now) {
			continue
		}
		out = append(out, sessionDTO{
			ID:         sess.ID,
			UserID:     sess.UserID,
			DeviceName: sess.DeviceName,
			Platform:   sess.Platform,
			CreatedAt:  sess.CreatedAt,
			LastSeen:   sess.LastSeen,
			ExpiresAt:  sess.ExpiresAt,
			Current:    sess.ID == ac.Claims.SessionID,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

// revokeMySession revoca una sesión activa del usuario autenticado. No permite
// revocar la sesión actual (para eso está el logout).
func (s *server) revokeMySession(w http.ResponseWriter, r *http.Request) {
	ac, ok := currentAuth(r.Context())
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	id := chi.URLParam(r, "id")
	if badUUID(w, id) {
		return
	}
	if id == ac.Claims.SessionID {
		writeProblem(w, http.StatusBadRequest, "current_session",
			"no puedes revocar la sesión actual; usa cerrar sesión")
		return
	}
	sessions, err := s.opts.Auth.ListSessions(r.Context(), ac.User.ID)
	if err != nil {
		s.log.Error("buscar sesión propia", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "no se pudo revocar la sesión")
		return
	}
	owned := false
	for _, sess := range sessions {
		if sess.ID == id {
			owned = true
			break
		}
	}
	if !owned {
		writeProblem(w, http.StatusNotFound, "not_found", "sesión no encontrada")
		return
	}
	if err := s.opts.Auth.RevokeSession(r.Context(), id); err != nil {
		s.log.Error("revocar sesión propia", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "no se pudo revocar la sesión")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// revokeOtherSessions cierra todas las sesiones del usuario salvo la actual.
func (s *server) revokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	ac, ok := currentAuth(r.Context())
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	sessions, err := s.opts.Auth.ListSessions(r.Context(), ac.User.ID)
	if err != nil {
		s.log.Error("buscar sesiones propias", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "no se pudieron revocar las sesiones")
		return
	}
	now := time.Now()
	revoked := 0
	for _, sess := range sessions {
		if sess.ID == ac.Claims.SessionID || sess.RevokedAt != nil || !sess.ExpiresAt.After(now) {
			continue
		}
		if err := s.opts.Auth.RevokeSession(r.Context(), sess.ID); err != nil {
			s.log.Error("revocar otras sesiones", "error", err)
			writeProblem(w, http.StatusInternalServerError, "internal_error", "no se pudieron revocar las sesiones")
			return
		}
		revoked++
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": revoked})
}
