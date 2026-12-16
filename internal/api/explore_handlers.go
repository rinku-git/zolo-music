package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/fredyaranmx/musicapp/internal/catalog"
)

// exploreLimit lee ?limit con un rango propio de las listas de exploración.
func exploreLimit(r *http.Request, def, max int) (int, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > max {
		return 0, false
	}
	return n, true
}

// attachRecordingArts firma en lote la carátula de las grabaciones de una lista.
func (s *server) attachRecordingArts(ctx context.Context, recordings []catalog.RecordingSummary) {
	if len(recordings) == 0 {
		return
	}
	ids := make([]string, 0, len(recordings))
	for _, rec := range recordings {
		ids = append(ids, rec.ID)
	}
	urls := s.recordingArtURLs(ctx, ids)
	for i := range recordings {
		recordings[i].ArtURL = urls[recordings[i].ID]
	}
}

func (s *server) listGenres(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	limit, ok := exploreLimit(r, 40, 100)
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit debe estar entre 1 y 100")
		return
	}
	genres, err := s.opts.Catalog.Genres(r.Context(), limit)
	if err != nil {
		s.writeCatalogError(w, "listar géneros", err)
		return
	}
	ids := make([]string, 0, len(genres))
	for _, g := range genres {
		if g.ArtRecordingID != "" {
			ids = append(ids, g.ArtRecordingID)
		}
	}
	urls := s.recordingArtURLs(r.Context(), ids)
	for i := range genres {
		genres[i].ArtURL = urls[genres[i].ArtRecordingID]
	}
	writeJSON(w, http.StatusOK, map[string]any{"genres": genres})
}

func (s *server) listMoods(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	moods, err := s.opts.Catalog.Moods(r.Context())
	if err != nil {
		s.writeCatalogError(w, "listar estados de ánimo", err)
		return
	}
	ids := make([]string, 0, len(moods))
	for _, m := range moods {
		if m.ArtRecordingID != "" {
			ids = append(ids, m.ArtRecordingID)
		}
	}
	urls := s.recordingArtURLs(r.Context(), ids)
	for i := range moods {
		moods[i].ArtURL = urls[moods[i].ArtRecordingID]
	}
	writeJSON(w, http.StatusOK, map[string]any{"moods": moods})
}

func (s *server) getGenreCollection(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	id := chi.URLParam(r, "id")
	if badUUID(w, id) {
		return
	}
	limit, ok := exploreLimit(r, 200, 500)
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit debe estar entre 1 y 500")
		return
	}
	collection, err := s.opts.Catalog.GenreCollection(r.Context(), id, limit)
	if err != nil {
		s.writeCatalogError(w, "obtener género", err)
		return
	}
	s.attachRecordingArts(r.Context(), collection.Recordings)
	writeJSON(w, http.StatusOK, collection)
}

func (s *server) getMoodCollection(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	id := chi.URLParam(r, "id")
	limit, ok := exploreLimit(r, 200, 500)
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit debe estar entre 1 y 500")
		return
	}
	collection, err := s.opts.Catalog.MoodCollection(r.Context(), id, limit)
	if err != nil {
		s.writeCatalogError(w, "obtener estado de ánimo", err)
		return
	}
	s.attachRecordingArts(r.Context(), collection.Recordings)
	writeJSON(w, http.StatusOK, collection)
}
