package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/fredyaranmx/musicapp/internal/history"
)

const maxPlayedMs = 24 * 60 * 60 * 1000

type playEventDTO struct {
	ClientEventID string    `json:"client_event_id"`
	RecordingID   string    `json:"recording_id"`
	PlayedAt      time.Time `json:"played_at"`
	MsPlayed      int       `json:"ms_played"`
	Completed     bool      `json:"completed"`
}

type playsRequest struct {
	Events []playEventDTO `json:"events"`
}

func (s *server) historyReady(w http.ResponseWriter) bool {
	if s.opts.History == nil {
		writeProblem(w, http.StatusServiceUnavailable, "history_unavailable", "historial no configurado")
		return false
	}
	return true
}

// recordPlays recibe un lote de escuchas del cliente. Es idempotente por client_event_id.
func (s *server) recordPlays(w http.ResponseWriter, r *http.Request) {
	if !s.historyReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	var req playsRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if len(req.Events) == 0 || len(req.Events) > history.MaxBatch {
		writeProblem(w, http.StatusBadRequest, "invalid_batch", "el lote debe tener entre 1 y 200 escuchas")
		return
	}

	events := make([]history.PlayEvent, 0, len(req.Events))
	for _, ev := range req.Events {
		if !history.ValidClientEventID(ev.ClientEventID) || !history.ValidClientEventID(ev.RecordingID) ||
			ev.PlayedAt.IsZero() || ev.MsPlayed < 0 || ev.MsPlayed > maxPlayedMs {
			writeProblem(w, http.StatusBadRequest, "invalid_event", "escucha con datos inválidos")
			return
		}
		events = append(events, history.PlayEvent{
			ClientEventID: ev.ClientEventID,
			RecordingID:   ev.RecordingID,
			PlayedAt:      ev.PlayedAt.UTC(),
			MsPlayed:      ev.MsPlayed,
			Completed:     ev.Completed,
		})
	}

	accepted, err := s.opts.History.Record(r.Context(), userID, events)
	if err != nil {
		if errors.Is(err, history.ErrInvalid) {
			writeProblem(w, http.StatusBadRequest, "invalid_event", "escucha con datos inválidos")
			return
		}
		s.log.Error("history", "op", "registrar escuchas", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "error registrando escuchas")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"accepted": accepted})
}

// recentPlays devuelve el historial reciente del usuario, sin duplicados.
func (s *server) recentPlays(w http.ResponseWriter, r *http.Request) {
	if !s.historyReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	limit := 12
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 50 {
			writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit debe estar entre 1 y 50")
			return
		}
		limit = n
	}
	items, err := s.opts.History.Recent(r.Context(), userID, limit)
	if err != nil {
		s.log.Error("history", "op", "historial reciente", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "error consultando el historial")
		return
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	urls := s.recordingArtURLs(r.Context(), ids)
	for i := range items {
		items[i].ArtURL = urls[items[i].ID]
	}
	writeJSON(w, http.StatusOK, map[string]any{"tracks": items})
}
