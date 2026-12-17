package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/storage"
)

const (
	presignStreamTTL   = 15 * time.Minute
	presignPlaybackTTL = 60 * time.Minute
	presignDownloadTTL = 60 * time.Minute
	presignArtTTL      = 60 * time.Minute
)

// playbackTicket es una URL firmada para que clientes sin cabeceras HTTP
// (por ejemplo el nodo Audio de Roku) reproduzcan un MP3 directo desde B2.
type playbackTicket struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

var releaseTypes = map[string]bool{
	"album": true, "single": true, "ep": true, "compilation": true,
	"soundtrack": true, "live": true, "other": true,
}

func (s *server) catalogReady(w http.ResponseWriter) bool {
	if s.opts.Catalog == nil {
		writeProblem(w, http.StatusServiceUnavailable, "catalog_unavailable", "catálogo no configurado")
		return false
	}
	return true
}

// attachArtistArts firma las miniaturas con una URL directa para clientes que
// no pueden enviar Authorization al nodo Image (Roku, TV, etc.).
func (s *server) attachArtistArts(ctx context.Context, artists []catalog.Artist) {
	if s.opts.Storage == nil {
		return
	}
	for i := range artists {
		if artists[i].ImageSHA256 == "" {
			continue
		}
		key := storage.ArtistArtKey(artists[i].ID, artists[i].ImageSHA256, storage.ArtistArtThumb)
		url, err := s.opts.Storage.PresignGet(ctx, key, presignArtTTL)
		if err != nil {
			s.log.Error("firmar imagen de artista", "artist", artists[i].ID, "error", err)
			continue
		}
		artists[i].ArtURL = url
	}
}

// attachReleaseArts firma en lote las carátulas de las ediciones del listado.
func (s *server) attachReleaseArts(ctx context.Context, releases []catalog.Release) {
	if s.opts.Storage == nil || len(releases) == 0 {
		return
	}
	ids := make([]string, 0, len(releases))
	for _, rel := range releases {
		if rel.HasArt {
			ids = append(ids, rel.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	keys, err := s.opts.Catalog.ArtKeys(ctx, ids)
	if err != nil {
		s.log.Error("buscar carátulas de edición", "error", err)
		return
	}
	for i := range releases {
		key := keys[releases[i].ID]
		if key == "" {
			continue
		}
		url, err := s.opts.Storage.PresignGet(ctx, key, presignArtTTL)
		if err != nil {
			s.log.Error("firmar carátula de edición", "release", releases[i].ID, "error", err)
			continue
		}
		releases[i].ArtURL = url
	}
}

// listLimit lee ?limit. Devuelve false si el valor es inválido.
func listLimit(r *http.Request) (int, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return catalog.DefaultLimit, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 || n > catalog.MaxLimit {
		return 0, false
	}
	return n, true
}

func (s *server) listArtists(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	limit, ok := listLimit(r)
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit debe estar entre 1 y 200")
		return
	}
	page, err := s.opts.Catalog.Artists(r.Context(), catalog.ListOptions{
		After:        r.URL.Query().Get("after"),
		Limit:        limit,
		Query:        r.URL.Query().Get("q"),
		MissingImage: r.URL.Query().Get("missing_image") == "1" || r.URL.Query().Get("missing_image") == "true",
		WithReleases: r.URL.Query().Get("with_releases") == "1" || r.URL.Query().Get("with_releases") == "true",
	})
	if err != nil {
		s.writeCatalogError(w, "listar artistas", err)
		return
	}
	s.attachArtistArts(r.Context(), page.Artists)
	writeJSON(w, http.StatusOK, page)
}

func (s *server) getArtist(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	id := chi.URLParam(r, "id")
	artist, err := s.opts.Catalog.ArtistDetail(r.Context(), id)
	if err != nil {
		s.writeCatalogError(w, "obtener artista", err)
		return
	}
	artists := []catalog.Artist{artist.Artist}
	s.attachArtistArts(r.Context(), artists)
	artist.Artist = artists[0]
	if artist.ImageSHA256 != "" && s.opts.Storage != nil {
		key := storage.ArtistArtKey(artist.ID, artist.ImageSHA256, storage.ArtistArtFull)
		if url, err := s.opts.Storage.PresignGet(r.Context(), key, presignArtTTL); err == nil {
			artist.ArtURLFull = url
		} else {
			s.log.Error("firmar imagen grande de artista", "artist", artist.ID, "error", err)
		}
	}
	s.attachReleaseArts(r.Context(), artist.Releases)
	if s.opts.Library != nil {
		if userID, ok := currentUserID(r); ok {
			if following, err := s.opts.Library.IsFollowing(r.Context(), userID, artist.ID); err == nil {
				artist.Following = following
			} else {
				s.log.Error("consultar artista seguido", "artist", artist.ID, "error", err)
			}
		}
	}
	writeJSON(w, http.StatusOK, artist)
}

// getArtistPopular devuelve hasta `limit` pistas destacadas del artista:
// escuchas reales de play_history y relleno por lanzamiento más reciente.
func (s *server) getArtistPopular(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	id := chi.URLParam(r, "id")
	if badUUID(w, id) {
		return
	}
	limit := 5
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 20 {
			writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit debe estar entre 1 y 20")
			return
		}
		limit = n
	}
	tracks, err := s.opts.Catalog.ArtistPopular(r.Context(), id, limit)
	if err != nil {
		s.writeCatalogError(w, "obtener populares del artista", err)
		return
	}
	ids := make([]string, len(tracks))
	for i := range tracks {
		ids[i] = tracks[i].RecordingID
	}
	urls := s.recordingArtURLs(r.Context(), ids)
	for i := range tracks {
		tracks[i].ArtURL = urls[tracks[i].RecordingID]
	}
	writeJSON(w, http.StatusOK, map[string]any{"tracks": tracks})
}

func (s *server) listReleases(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	limit, ok := listLimit(r)
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit debe estar entre 1 y 200")
		return
	}
	q := r.URL.Query()
	releaseType := strings.TrimSpace(q.Get("type"))
	if releaseType != "" && !releaseTypes[releaseType] {
		writeProblem(w, http.StatusBadRequest, "invalid_type", "tipo de edición inválido")
		return
	}
	sort := strings.TrimSpace(q.Get("sort"))
	if sort != "" && sort != "title" && sort != "newest" {
		writeProblem(w, http.StatusBadRequest, "invalid_sort", "orden inválido: usa title o newest")
		return
	}
	page, err := s.opts.Catalog.Releases(r.Context(), catalog.ListOptions{
		After:    q.Get("after"),
		Limit:    limit,
		Type:     releaseType,
		ArtistID: strings.TrimSpace(q.Get("artist_id")),
		Sort:     sort,
	})
	if err != nil {
		s.writeCatalogError(w, "listar ediciones", err)
		return
	}
	s.attachReleaseArts(r.Context(), page.Releases)
	writeJSON(w, http.StatusOK, page)
}

func (s *server) getRelease(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	release, err := s.opts.Catalog.ReleaseDetail(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.writeCatalogError(w, "obtener edición", err)
		return
	}
	rels := []catalog.Release{release.Release}
	s.attachReleaseArts(r.Context(), rels)
	release.Release = rels[0]
	if s.opts.Library != nil {
		if userID, ok := currentUserID(r); ok {
			favorited, err := s.opts.Library.IsReleaseFavorite(r.Context(), userID, release.ID)
			if err != nil {
				s.log.Error("library", "op", "consultar favorito de edición",
					"release", release.ID, "error", err)
			} else {
				release.Favorited = favorited
			}
		}
	}
	writeJSON(w, http.StatusOK, release)
}

func (s *server) getRecording(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	rec, err := s.opts.Catalog.RecordingDetail(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.writeCatalogError(w, "obtener grabación", err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *server) streamRecording(w http.ResponseWriter, r *http.Request) {
	s.redirectRecording(w, r, presignStreamTTL)
}

func (s *server) downloadRecording(w http.ResponseWriter, r *http.Request) {
	s.redirectRecording(w, r, presignDownloadTTL)
}

// recordingPlayback devuelve la URL firmada en JSON, sin redirección, para
// reproductores que no pueden mandar Authorization al CDN (Roku, TV, etc.).
func (s *server) recordingPlayback(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	if s.opts.Storage == nil {
		writeProblem(w, http.StatusServiceUnavailable, "storage_unavailable", "almacenamiento no configurado")
		return
	}
	key, err := s.opts.Catalog.StreamKey(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.writeCatalogError(w, "buscar archivo de audio", err)
		return
	}
	url, err := s.opts.Storage.PresignGet(r.Context(), key, presignPlaybackTTL)
	if err != nil {
		s.storageError(w, "presign playback", err)
		return
	}
	writeJSON(w, http.StatusOK, playbackTicket{
		URL:       url,
		ExpiresAt: time.Now().UTC().Add(presignPlaybackTTL).Truncate(time.Second),
	})
}

func (s *server) redirectRecording(w http.ResponseWriter, r *http.Request, ttl time.Duration) {
	if !s.catalogReady(w) {
		return
	}
	if s.opts.Storage == nil {
		writeProblem(w, http.StatusServiceUnavailable, "storage_unavailable", "almacenamiento no configurado")
		return
	}
	key, err := s.opts.Catalog.StreamKey(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.writeCatalogError(w, "buscar archivo de audio", err)
		return
	}
	url, err := s.opts.Storage.PresignGet(r.Context(), key, ttl)
	if err != nil {
		s.storageError(w, "presign get", err)
		return
	}
	http.Redirect(w, r, url, http.StatusFound)
}

func (s *server) getReleaseArt(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	if s.opts.Storage == nil {
		writeProblem(w, http.StatusServiceUnavailable, "storage_unavailable", "almacenamiento no configurado")
		return
	}
	key, err := s.opts.Catalog.ArtKey(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		s.writeCatalogError(w, "buscar carátula", err)
		return
	}
	url, err := s.opts.Storage.PresignGet(r.Context(), key, presignArtTTL)
	if err != nil {
		s.storageError(w, "presign art get", err)
		return
	}
	http.Redirect(w, r, url, http.StatusFound)
}

func (s *server) searchCatalog(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	limit, ok := listLimit(r)
	if !ok {
		writeProblem(w, http.StatusBadRequest, "invalid_limit", "limit debe estar entre 1 y 200")
		return
	}
	typ := strings.TrimSpace(r.URL.Query().Get("type"))
	switch typ {
	case "", "artists", "releases", "recordings":
	default:
		writeProblem(w, http.StatusBadRequest, "invalid_type", "type debe ser artists, releases o recordings")
		return
	}
	results, err := s.opts.Catalog.Search(r.Context(), catalog.SearchOptions{
		Query: r.URL.Query().Get("q"),
		Type:  typ,
		Limit: limit,
	})
	if err != nil {
		s.writeCatalogError(w, "buscar", err)
		return
	}
	s.attachArtistArts(r.Context(), results.Artists)
	s.attachReleaseArts(r.Context(), results.Releases)
	ids := make([]string, 0, len(results.Recordings))
	for _, rec := range results.Recordings {
		ids = append(ids, rec.ID)
	}
	urls := s.recordingArtURLs(r.Context(), ids)
	for i := range results.Recordings {
		results.Recordings[i].ArtURL = urls[results.Recordings[i].ID]
	}
	writeJSON(w, http.StatusOK, results)
}

func (s *server) writeCatalogError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not_found", "recurso no encontrado")
	case errors.Is(err, catalog.ErrInvalidCursor):
		writeProblem(w, http.StatusBadRequest, "invalid_cursor", "cursor de paginación inválido")
	case errors.Is(err, catalog.ErrEmptyQuery):
		writeProblem(w, http.StatusBadRequest, "empty_query", "falta el parámetro q")
	default:
		s.log.Error("catalog", "op", op, "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "error consultando el catálogo")
	}
}
