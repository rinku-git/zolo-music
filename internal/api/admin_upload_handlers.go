package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/fredyaranmx/musicapp/internal/media"
	"github.com/fredyaranmx/musicapp/internal/storage"
)

// maxPanelUploadBytes acota lo que la API descarga para analizar un archivo
// subido desde el panel. El audio sigue yendo directo del navegador a B2.
const maxPanelUploadBytes = 200 << 20

type completeUploadRequest struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Name   string `json:"name"`
}

// adminCompleteUpload registra en el catálogo un MP3 que el navegador ya subió
// a B2. Descarga el objeto, lo valida contra su sha256, extrae etiquetas y
// carátula, y reutiliza la ingesta idempotente del CLI.
func (s *server) adminCompleteUpload(w http.ResponseWriter, r *http.Request) {
	defer s.invalidateStats()
	if s.opts.Ingest == nil || s.opts.Storage == nil {
		writeProblem(w, http.StatusServiceUnavailable, "ingest_unavailable", "ingesta no configurada")
		return
	}
	var req completeUploadRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if !storage.ValidSHA(req.SHA256) {
		writeProblem(w, http.StatusBadRequest, "invalid_sha", "sha256 inválido")
		return
	}
	if req.Size <= 0 || req.Size > maxPanelUploadBytes {
		writeProblem(w, http.StatusBadRequest, "invalid_size", "tamaño inválido (máximo 200 MB)")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		req.Name = "subida desde el panel"
	}

	key := storage.AudioKey(req.SHA256)
	data, err := s.opts.Storage.ReadObject(r.Context(), key, maxPanelUploadBytes)
	switch {
	case errors.Is(err, storage.ErrObjectNotFound):
		writeProblem(w, http.StatusNotFound, "missing_object",
			"el audio no está en B2; vuelve a subirlo")
		return
	case errors.Is(err, storage.ErrObjectTooLarge):
		writeProblem(w, http.StatusRequestEntityTooLarge, "too_large", "el archivo supera 200 MB")
		return
	case err != nil:
		s.storageError(w, "leer audio", err)
		return
	}

	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != req.SHA256 {
		// No se borra el objeto: la clave es un sha256 y podría pertenecer a un
		// archivo válido del catálogo que este cliente sobrescribió.
		writeProblem(w, http.StatusUnprocessableEntity, "hash_mismatch",
			"el archivo subido no coincide con su sha256")
		return
	}
	if int64(len(data)) != req.Size {
		writeProblem(w, http.StatusUnprocessableEntity, "size_mismatch",
			"el tamaño del archivo no coincide con el declarado")
		return
	}

	analysis, err := media.Analyze(req.Name, data)
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "invalid_audio", err.Error())
		return
	}

	// La carátula se guarda en el servidor: el navegador no la conoce.
	if len(analysis.Art) > 0 {
		artSum := sha256.Sum256(analysis.Art)
		artKey := storage.RawArtKey(hex.EncodeToString(artSum[:]), analysis.ArtExt)
		if err := s.opts.Storage.PutObject(r.Context(), artKey, analysis.ArtMIME, analysis.Art); err != nil {
			s.log.Warn("subida: no se pudo guardar la carátula", "key", artKey, "error", err)
		} else {
			analysis.Track.ArtKey = artKey
		}
	}

	result, err := s.opts.Ingest.Register(r.Context(), analysis.Track)
	if err != nil {
		s.writeIngestError(w, err)
		return
	}

	if s.opts.Reconcile != nil {
		if err := s.opts.Reconcile.Touch(r.Context(), result.RecordingID, result.ReleaseID); err != nil {
			s.log.Warn("subida: no se pudo reconciliar", "recording", result.RecordingID, "error", err)
		}
	}

	tags := analysis.Track.Tags
	status := http.StatusCreated
	if result.Existing {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{
		"track": result,
		"tags": map[string]string{
			"title":        tags.Title,
			"artist":       tags.Artist,
			"album":        tags.Album,
			"album_artist": tags.AlbumArtist,
			"track":        tags.Track,
			"disc":         tags.Disc,
			"date":         tags.Date,
			"genre":        tags.Genre,
		},
	})
}
