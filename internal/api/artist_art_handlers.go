package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/imageproc"
	"github.com/fredyaranmx/musicapp/internal/storage"
)

const (
	// maxArtistArtRequest acota el multipart completo, con margen para cabeceras.
	maxArtistArtRequest = imageproc.MaxInputBytes + (1 << 20)
	// maxArtistArtObject acota lo que se descarga de B2 al servir una variante.
	maxArtistArtObject = 4 << 20
)

// adminUploadArtistArt recibe una imagen por multipart, la recorta en cuadrado,
// genera miniatura y versión grande, y las guarda en B2. La imagen es pequeña,
// así que no hace falta el flujo de subida directa que usa el audio.
func (s *server) adminUploadArtistArt(w http.ResponseWriter, r *http.Request) {
	defer s.invalidateStats()
	if !s.adminCatalogReady(w) {
		return
	}
	if s.opts.Storage == nil {
		writeProblem(w, http.StatusServiceUnavailable, "storage_unavailable", "almacenamiento no configurado")
		return
	}
	artistID := chi.URLParam(r, "id")
	if badUUID(w, artistID) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxArtistArtRequest)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_form",
			"se esperaba multipart/form-data con el campo art")
		return
	}
	file, _, err := r.FormFile("art")
	if err != nil {
		file, _, err = r.FormFile("file")
	}
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "missing_file", "falta la imagen en el campo art")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, imageproc.MaxInputBytes+1))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "read_error", "no se pudo leer la imagen")
		return
	}
	processed, err := imageproc.Process(data)
	switch {
	case errors.Is(err, imageproc.ErrTooLarge):
		writeProblem(w, http.StatusRequestEntityTooLarge, "too_large", err.Error())
		return
	case errors.Is(err, imageproc.ErrTooSmall), errors.Is(err, imageproc.ErrInvalidImage):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid_image", err.Error())
		return
	case err != nil:
		s.log.Error("procesar imagen de artista", "artist", artistID, "error", err)
		writeProblem(w, http.StatusInternalServerError, "image_error", "no se pudo procesar la imagen")
		return
	}

	variants := map[string]string{
		"thumb": storage.ArtistArtKey(artistID, processed.SHA256, storage.ArtistArtThumb),
		"full":  storage.ArtistArtKey(artistID, processed.SHA256, storage.ArtistArtFull),
	}
	if err := s.opts.Storage.PutObject(r.Context(), variants["thumb"], "image/jpeg", processed.Thumb); err != nil {
		s.storageError(w, "guardar miniatura", err)
		return
	}
	if err := s.opts.Storage.PutObject(r.Context(), variants["full"], "image/jpeg", processed.Full); err != nil {
		s.storageError(w, "guardar imagen", err)
		return
	}

	ac, _ := currentAuth(r.Context())
	prev, err := s.opts.Admin.SetArtistImage(r.Context(), artistID, ac.User.ID, processed.SHA256, variants)
	if err != nil {
		s.writeAdminCatalogError(w, "guardar imagen de artista", err)
		return
	}
	s.deleteArtistArtObjects(r, prev.Variants, variants)

	writeJSON(w, http.StatusOK, map[string]any{
		"artist_id": artistID,
		"sha256":    processed.SHA256,
	})
}

// getArtistArt sirve la imagen desde B2 para poder cachearla. A diferencia de
// las carátulas de edición no redirige: la URL incluye el sha y es inmutable.
func (s *server) getArtistArt(w http.ResponseWriter, r *http.Request) {
	if !s.catalogReady(w) {
		return
	}
	if s.opts.Storage == nil {
		writeProblem(w, http.StatusServiceUnavailable, "storage_unavailable", "almacenamiento no configurado")
		return
	}
	artistID := chi.URLParam(r, "id")
	if badUUID(w, artistID) {
		return
	}
	variant := strings.TrimSpace(r.URL.Query().Get("variant"))
	if variant == "" {
		variant = "thumb"
	}
	if variant != "thumb" && variant != "full" {
		writeProblem(w, http.StatusBadRequest, "invalid_variant", "variant debe ser thumb o full")
		return
	}

	img, err := s.opts.Catalog.ArtistImage(r.Context(), artistID)
	if errors.Is(err, catalog.ErrNotFound) {
		writeProblem(w, http.StatusNotFound, "artist_image_missing", "el artista no tiene imagen")
		return
	}
	if err != nil {
		s.writeCatalogError(w, "buscar imagen de artista", err)
		return
	}
	key := img.Variants[variant]
	if key == "" {
		writeProblem(w, http.StatusNotFound, "artist_image_missing", "el artista no tiene imagen")
		return
	}

	etag := `"` + img.SHA256 + "-" + variant + `"`
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	data, err := s.opts.Storage.ReadObject(r.Context(), key, maxArtistArtObject)
	if errors.Is(err, storage.ErrObjectNotFound) {
		writeProblem(w, http.StatusNotFound, "artist_image_missing", "la imagen no está en el almacenamiento")
		return
	}
	if errors.Is(err, storage.ErrObjectTooLarge) {
		s.log.Error("imagen de artista demasiado grande", "key", key)
		writeProblem(w, http.StatusInternalServerError, "image_error", "la imagen guardada es demasiado grande")
		return
	}
	if err != nil {
		s.storageError(w, "leer imagen de artista", err)
		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "private, max-age=604800, immutable")
	w.Header().Set("ETag", etag)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

func (s *server) adminDeleteArtistArt(w http.ResponseWriter, r *http.Request) {
	defer s.invalidateStats()
	if !s.adminCatalogReady(w) {
		return
	}
	artistID := chi.URLParam(r, "id")
	if badUUID(w, artistID) {
		return
	}
	ac, _ := currentAuth(r.Context())
	prev, err := s.opts.Admin.ClearArtistImage(r.Context(), artistID, ac.User.ID)
	if err != nil {
		s.writeAdminCatalogError(w, "borrar imagen de artista", err)
		return
	}
	if s.opts.Storage != nil {
		s.deleteArtistArtObjects(r, prev.Variants, nil)
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteArtistArtObjects limpia variantes antiguas de B2 sin fallar la petición
// si el borrado no se puede completar.
func (s *server) deleteArtistArtObjects(r *http.Request, old, keep map[string]string) {
	if s.opts.Storage == nil {
		return
	}
	for _, key := range old {
		if key == "" {
			continue
		}
		if _, ok := keep[key]; ok {
			continue
		}
		if err := s.opts.Storage.DeleteObject(r.Context(), key); err != nil {
			s.log.Warn("no se pudo borrar imagen antigua", "key", key, "error", err)
		}
	}
}
