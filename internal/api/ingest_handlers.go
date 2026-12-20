package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/storage"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

const presignUploadTTL = 60 * time.Minute

type ingestCheckRequest struct {
	Hashes []string `json:"hashes"`
}

func (s *server) ingestCheck(w http.ResponseWriter, r *http.Request) {
	if s.opts.Ingest == nil {
		writeProblem(w, http.StatusServiceUnavailable, "ingest_unavailable", "ingesta no configurada")
		return
	}
	var req ingestCheckRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if len(req.Hashes) == 0 {
		writeProblem(w, http.StatusBadRequest, "empty_hashes", "envía al menos un sha256")
		return
	}
	if len(req.Hashes) > 5000 {
		writeProblem(w, http.StatusBadRequest, "too_many_hashes", "máximo 5000 hashes por lote")
		return
	}
	for _, sha := range req.Hashes {
		if !storage.ValidSHA(sha) {
			writeProblem(w, http.StatusBadRequest, "invalid_sha", "sha256 inválido: "+sha)
			return
		}
	}
	existing, missing, err := s.opts.Ingest.Check(r.Context(), req.Hashes)
	if err != nil {
		s.log.Error("ingest check", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "no se pudo comprobar la biblioteca")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"existing": existing,
		"missing":  missing,
	})
}

type ingestPresignRequest struct {
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	Parts       int    `json:"parts"`
	ContentType string `json:"content_type"`
	Kind        string `json:"kind"`
	Ext         string `json:"ext"`
}

type presignPart struct {
	PartNumber int32  `json:"part_number"`
	URL        string `json:"url"`
}

type ingestPresignResponse struct {
	Mode      string        `json:"mode"`
	Key       string        `json:"key"`
	URL       string        `json:"url,omitempty"`
	UploadID  string        `json:"upload_id,omitempty"`
	Parts     []presignPart `json:"parts,omitempty"`
	ExpiresIn int64         `json:"expires_in"`
}

func (s *server) ingestPresign(w http.ResponseWriter, r *http.Request) {
	if s.opts.Storage == nil {
		writeProblem(w, http.StatusServiceUnavailable, "storage_unavailable", "almacenamiento no configurado")
		return
	}
	var req ingestPresignRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if !storage.ValidSHA(req.SHA256) {
		writeProblem(w, http.StatusBadRequest, "invalid_sha", "sha256 inválido")
		return
	}
	if req.Size <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid_size", "tamaño inválido")
		return
	}
	if req.Kind == "art" {
		ext, ok := artExt(req.Ext, req.ContentType)
		if !ok {
			writeProblem(w, http.StatusBadRequest, "invalid_art_ext", "extensión de carátula inválida (jpg, png o webp)")
			return
		}
		key := storage.RawArtKey(req.SHA256, ext)
		url, err := s.opts.Storage.PresignPut(r.Context(), key, presignUploadTTL)
		if err != nil {
			s.storageError(w, "presign art", err)
			return
		}
		writeJSON(w, http.StatusOK, ingestPresignResponse{
			Mode: "single", Key: key, URL: url, ExpiresIn: int64(presignUploadTTL.Seconds()),
		})
		return
	}
	if req.Kind != "" && req.Kind != "audio" {
		writeProblem(w, http.StatusBadRequest, "invalid_kind", "kind debe ser audio o art")
		return
	}
	if req.Parts <= 0 {
		req.Parts = 1
	}
	if req.Parts > 10000 {
		writeProblem(w, http.StatusBadRequest, "too_many_parts", "máximo 10000 partes")
		return
	}
	if req.ContentType == "" {
		req.ContentType = "audio/mpeg"
	}

	key := storage.AudioKey(req.SHA256)
	if req.Parts == 1 {
		url, err := s.opts.Storage.PresignPut(r.Context(), key, presignUploadTTL)
		if err != nil {
			s.storageError(w, "presign put", err)
			return
		}
		writeJSON(w, http.StatusOK, ingestPresignResponse{
			Mode: "single", Key: key, URL: url, ExpiresIn: int64(presignUploadTTL.Seconds()),
		})
		return
	}

	uploadID, err := s.opts.Storage.CreateMultipart(r.Context(), key, req.ContentType)
	if err != nil {
		s.storageError(w, "create multipart", err)
		return
	}
	parts := make([]presignPart, 0, req.Parts)
	for i := 1; i <= req.Parts; i++ {
		url, err := s.opts.Storage.PresignPart(r.Context(), key, uploadID, int32(i), presignUploadTTL)
		if err != nil {
			_ = s.opts.Storage.AbortMultipart(r.Context(), key, uploadID)
			s.storageError(w, "presign part", err)
			return
		}
		parts = append(parts, presignPart{PartNumber: int32(i), URL: url})
	}
	writeJSON(w, http.StatusOK, ingestPresignResponse{
		Mode: "multipart", Key: key, UploadID: uploadID, Parts: parts,
		ExpiresIn: int64(presignUploadTTL.Seconds()),
	})
}

type ingestCompleteRequest struct {
	manifest.Track
	UploadID string                  `json:"upload_id"`
	Parts    []storage.CompletedPart `json:"parts"`
}

func (s *server) ingestComplete(w http.ResponseWriter, r *http.Request) {
	defer s.invalidateStats()
	if s.opts.Ingest == nil || s.opts.Storage == nil {
		writeProblem(w, http.StatusServiceUnavailable, "ingest_unavailable", "ingesta no configurada")
		return
	}
	var req ingestCompleteRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if !storage.ValidSHA(req.Track.SHA256) {
		writeProblem(w, http.StatusBadRequest, "invalid_sha", "sha256 inválido")
		return
	}
	if req.Track.Size <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid_size", "tamaño inválido")
		return
	}

	key := storage.AudioKey(req.Track.SHA256)
	if req.UploadID != "" {
		if len(req.Parts) == 0 {
			writeProblem(w, http.StatusBadRequest, "missing_parts", "faltan las partes completadas")
			return
		}
		if err := s.opts.Storage.CompleteMultipart(r.Context(), key, req.UploadID, req.Parts); err != nil {
			// Un reintento puede encontrar la subida ya completada. Si el objeto
			// existe, seguimos; si no, es un error real.
			if headErr := s.opts.Storage.HeadObject(r.Context(), key); headErr != nil {
				s.storageError(w, "complete multipart", err)
				return
			}
		}
	} else if err := s.opts.Storage.HeadObject(r.Context(), key); err != nil {
		s.log.Error("objeto no encontrado tras subida", "key", key, "error", err)
		writeProblem(w, http.StatusBadGateway, "missing_object", "el audio no está en B2")
		return
	}

	result, err := s.opts.Ingest.Register(r.Context(), req.Track)
	if err != nil {
		s.writeIngestError(w, err)
		return
	}
	status := http.StatusCreated
	if result.Existing {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"track": result})
}

func (s *server) storageError(w http.ResponseWriter, op string, err error) {
	s.log.Error("storage", "op", op, "error", err)
	writeProblem(w, http.StatusBadGateway, "storage_error", "error de almacenamiento")
}

func (s *server) writeIngestError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ingest.ErrMissingTitle):
		writeProblem(w, http.StatusUnprocessableEntity, "missing_title", "la etiqueta no tiene título")
	case errors.Is(err, ingest.ErrMissingArtist):
		writeProblem(w, http.StatusUnprocessableEntity, "missing_artist", "la etiqueta no tiene artista")
	case errors.Is(err, ingest.ErrInvalidSHA):
		writeProblem(w, http.StatusBadRequest, "invalid_sha", "sha256 inválido")
	case errors.Is(err, ingest.ErrInvalidSize):
		writeProblem(w, http.StatusBadRequest, "invalid_size", "tamaño inválido")
	default:
		s.log.Error("ingest register", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "no se pudo registrar el archivo")
	}
}

// artExt normaliza la extensión de una carátula. Acepta "jpeg" como alias de
// "jpg" y, si no viene extensión, la deduce del content-type.
func artExt(ext, contentType string) (string, bool) {
	ext = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(ext, ".")))
	if ext == "" {
		switch strings.ToLower(strings.TrimSpace(contentType)) {
		case "image/jpeg", "image/jpg":
			ext = "jpg"
		case "image/png":
			ext = "png"
		case "image/webp":
			ext = "webp"
		}
	}
	if ext == "jpeg" {
		ext = "jpg"
	}
	switch ext {
	case "jpg", "png", "webp":
		return "." + ext, true
	default:
		return "", false
	}
}
