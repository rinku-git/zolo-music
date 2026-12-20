package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/fredyaranmx/musicapp/internal/library"
)

func (s *server) libraryReady(w http.ResponseWriter) bool {
	if s.opts.Library == nil {
		writeProblem(w, http.StatusServiceUnavailable, "library_unavailable", "biblioteca no configurada")
		return false
	}
	return true
}

func currentUserID(r *http.Request) (string, bool) {
	ac, ok := currentAuth(r.Context())
	if !ok {
		return "", false
	}
	return ac.User.ID, true
}

// recordingArtURLs firma en lote la carátula principal de varias grabaciones.
func (s *server) recordingArtURLs(ctx context.Context, ids []string) map[string]string {
	urls := make(map[string]string, len(ids))
	if len(ids) == 0 || s.opts.Catalog == nil || s.opts.Storage == nil {
		return urls
	}
	keys, err := s.opts.Catalog.RecordingArtKeys(ctx, ids)
	if err != nil {
		s.log.Error("buscar carátulas de grabación", "error", err)
		return urls
	}
	for id, key := range keys {
		url, err := s.opts.Storage.PresignGet(ctx, key, presignArtTTL)
		if err != nil {
			s.log.Error("firmar carátula de grabación", "recording", id, "error", err)
			continue
		}
		urls[id] = url
	}
	return urls
}

func (s *server) listFavorites(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	limit, offset, paged, ok := s.pageParams(w, r, 200, 1000)
	if !ok {
		return
	}
	var (
		items []library.Recording
		err   error
	)
	if paged {
		items, err = s.opts.Library.FavoritesPage(r.Context(), userID, limit, offset)
	} else {
		items, err = s.opts.Library.Favorites(r.Context(), userID)
	}
	if err != nil {
		s.writeLibraryError(w, "listar favoritos", err)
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
	writeJSON(w, http.StatusOK, map[string]any{"favorites": items})
}

func (s *server) addFavorite(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	recordingID := chi.URLParam(r, "recordingId")
	if badUUID(w, recordingID) {
		return
	}
	if err := s.opts.Library.AddFavorite(r.Context(), userID, recordingID); err != nil {
		s.writeLibraryError(w, "agregar favorito", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// addReleaseFavorite guarda una edición completa en la biblioteca del usuario.
func (s *server) addReleaseFavorite(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	releaseID := chi.URLParam(r, "id")
	if badUUID(w, releaseID) {
		return
	}
	if err := s.opts.Library.AddReleaseFavorite(r.Context(), userID, releaseID); err != nil {
		s.writeLibraryError(w, "agregar favorito de edición", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// removeReleaseFavorite quita una edición de la biblioteca del usuario.
func (s *server) removeReleaseFavorite(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	releaseID := chi.URLParam(r, "id")
	if badUUID(w, releaseID) {
		return
	}
	if err := s.opts.Library.RemoveReleaseFavorite(r.Context(), userID, releaseID); err != nil {
		s.writeLibraryError(w, "quitar favorito de edición", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) removeFavorite(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	recordingID := chi.URLParam(r, "recordingId")
	if badUUID(w, recordingID) {
		return
	}
	if err := s.opts.Library.RemoveFavorite(r.Context(), userID, recordingID); err != nil {
		s.writeLibraryError(w, "quitar favorito", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listPlaylists(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	limit, offset, paged, ok := s.pageParams(w, r, 200, 1000)
	if !ok {
		return
	}
	var (
		items []library.Playlist
		err   error
	)
	if paged {
		items, err = s.opts.Library.PlaylistsPage(r.Context(), userID, limit, offset)
	} else {
		items, err = s.opts.Library.Playlists(r.Context(), userID)
	}
	if err != nil {
		s.writeLibraryError(w, "listar listas", err)
		return
	}
	ids := make([]string, 0, len(items))
	for _, p := range items {
		if p.CoverRecordingID != "" {
			ids = append(ids, p.CoverRecordingID)
		}
	}
	urls := s.recordingArtURLs(r.Context(), ids)
	for i := range items {
		items[i].ArtURL = urls[items[i].CoverRecordingID]
	}
	writeJSON(w, http.StatusOK, map[string]any{"playlists": items})
}

type playlistRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

func (s *server) createPlaylist(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	var req playlistRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	title, desc, ok := validatePlaylistFields(w, req.Title, req.Description)
	if !ok {
		return
	}
	p, err := s.opts.Library.CreatePlaylist(r.Context(), userID, title, desc)
	if err != nil {
		s.writeLibraryError(w, "crear lista", err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *server) getPlaylist(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	playlistID := chi.URLParam(r, "id")
	if badUUID(w, playlistID) {
		return
	}
	detail, err := s.opts.Library.Playlist(r.Context(), userID, playlistID)
	if err != nil {
		s.writeLibraryError(w, "obtener lista", err)
		return
	}
	ids := make([]string, 0, len(detail.Items))
	for _, item := range detail.Items {
		ids = append(ids, item.RecordingID)
	}
	urls := s.recordingArtURLs(r.Context(), ids)
	for i := range detail.Items {
		detail.Items[i].ArtURL = urls[detail.Items[i].RecordingID]
	}
	writeJSON(w, http.StatusOK, detail)
}

type playlistPatchRequest struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
}

func (s *server) updatePlaylist(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	playlistID := chi.URLParam(r, "id")
	if badUUID(w, playlistID) {
		return
	}
	var req playlistPatchRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Title == nil && req.Description == nil {
		writeProblem(w, http.StatusBadRequest, "empty_patch", "envía title o description")
		return
	}
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" || utf8.RuneCountInString(title) > 120 {
			writeProblem(w, http.StatusBadRequest, "invalid_title", "el título debe tener entre 1 y 120 caracteres")
			return
		}
		req.Title = &title
	}
	if req.Description != nil {
		desc := strings.TrimSpace(*req.Description)
		if utf8.RuneCountInString(desc) > 500 {
			writeProblem(w, http.StatusBadRequest, "invalid_description", "la descripción admite hasta 500 caracteres")
			return
		}
		req.Description = &desc
	}
	p, err := s.opts.Library.UpdatePlaylist(r.Context(), userID, playlistID, req.Title, req.Description)
	if err != nil {
		s.writeLibraryError(w, "actualizar lista", err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *server) deletePlaylist(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	playlistID := chi.URLParam(r, "id")
	if badUUID(w, playlistID) {
		return
	}
	if err := s.opts.Library.DeletePlaylist(r.Context(), userID, playlistID); err != nil {
		s.writeLibraryError(w, "borrar lista", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type playlistItemRequest struct {
	RecordingID string `json:"recording_id"`
}

func (s *server) addPlaylistItem(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	playlistID := chi.URLParam(r, "id")
	if badUUID(w, playlistID) {
		return
	}
	var req playlistItemRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	req.RecordingID = strings.TrimSpace(req.RecordingID)
	if badUUID(w, req.RecordingID) {
		return
	}
	item, err := s.opts.Library.AddPlaylistItem(r.Context(), userID, playlistID, req.RecordingID)
	if err != nil {
		s.writeLibraryError(w, "agregar pista a lista", err)
		return
	}
	urls := s.recordingArtURLs(r.Context(), []string{item.RecordingID})
	item.ArtURL = urls[item.RecordingID]
	writeJSON(w, http.StatusCreated, item)
}

func (s *server) removePlaylistItem(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	playlistID := chi.URLParam(r, "id")
	itemID := chi.URLParam(r, "itemId")
	if badUUID(w, playlistID) || badUUID(w, itemID) {
		return
	}
	if err := s.opts.Library.RemovePlaylistItem(r.Context(), userID, playlistID, itemID); err != nil {
		s.writeLibraryError(w, "quitar pista de lista", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validatePlaylistFields(w http.ResponseWriter, title, description string) (string, string, bool) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 120 {
		writeProblem(w, http.StatusBadRequest, "invalid_title", "el título debe tener entre 1 y 120 caracteres")
		return "", "", false
	}
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > 500 {
		writeProblem(w, http.StatusBadRequest, "invalid_description", "la descripción admite hasta 500 caracteres")
		return "", "", false
	}
	return title, description, true
}

func (s *server) writeLibraryError(w http.ResponseWriter, op string, err error) {
	if errors.Is(err, library.ErrNotFound) {
		writeProblem(w, http.StatusNotFound, "not_found", "recurso no encontrado")
		return
	}
	s.log.Error("library", "op", op, "error", err)
	writeProblem(w, http.StatusInternalServerError, "internal_error", "error consultando la biblioteca")
}
