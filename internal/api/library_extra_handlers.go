package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// listReleaseFavorites devuelve las ediciones guardadas en la biblioteca.
func (s *server) listReleaseFavorites(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) || !s.catalogReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	ids, err := s.opts.Library.ReleaseFavorites(r.Context(), userID)
	if err != nil {
		s.writeLibraryError(w, "listar ediciones favoritas", err)
		return
	}
	releases, err := s.opts.Catalog.ReleasesByIDs(r.Context(), ids)
	if err != nil {
		s.writeCatalogError(w, "listar ediciones favoritas", err)
		return
	}
	s.attachReleaseArts(r.Context(), releases)
	writeJSON(w, http.StatusOK, map[string]any{"releases": releases})
}

// listFollowedArtists devuelve los artistas que sigue el usuario.
func (s *server) listFollowedArtists(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) || !s.catalogReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	ids, err := s.opts.Library.FollowedArtistIDs(r.Context(), userID)
	if err != nil {
		s.writeLibraryError(w, "listar artistas seguidos", err)
		return
	}
	artists, err := s.opts.Catalog.ArtistsByIDs(r.Context(), ids)
	if err != nil {
		s.writeCatalogError(w, "listar artistas seguidos", err)
		return
	}
	s.attachArtistArts(r.Context(), artists)
	writeJSON(w, http.StatusOK, map[string]any{"artists": artists})
}

// followArtist hace que el usuario siga a un artista.
func (s *server) followArtist(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	artistID := chi.URLParam(r, "id")
	if badUUID(w, artistID) {
		return
	}
	if err := s.opts.Library.FollowArtist(r.Context(), userID, artistID); err != nil {
		s.writeLibraryError(w, "seguir artista", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// unfollowArtist deja de seguir a un artista.
func (s *server) unfollowArtist(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady(w) {
		return
	}
	userID, ok := currentUserID(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	artistID := chi.URLParam(r, "id")
	if badUUID(w, artistID) {
		return
	}
	if err := s.opts.Library.UnfollowArtist(r.Context(), userID, artistID); err != nil {
		s.writeLibraryError(w, "dejar de seguir artista", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
