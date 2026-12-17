package api

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/imageproc"
	"github.com/fredyaranmx/musicapp/internal/storage"
)

const (
	// maxAvatarRequest acota el multipart completo, con margen para cabeceras.
	maxAvatarRequest = imageproc.MaxInputBytes + (1 << 20)
)

// userResponse añade a la vista pública la URL firmada de la foto de perfil.
// La clave de B2 incluye el sha, así que la URL es cacheable y cambia al
// reemplazar la imagen.
type userResponse struct {
	auth.PublicUser
	AvatarURL string `json:"avatar_url,omitempty"`
}

func (s *server) withAvatarURL(ctx context.Context, u auth.PublicUser) userResponse {
	out := userResponse{PublicUser: u}
	if u.AvatarSHA == "" || s.opts.Storage == nil {
		return out
	}
	url, err := s.opts.Storage.PresignGet(ctx, storage.AvatarKey(u.ID, u.AvatarSHA), presignArtTTL)
	if err != nil {
		s.log.Error("firmar foto de perfil", "user", u.ID, "error", err)
		return out
	}
	out.AvatarURL = url
	return out
}

// uploadMyAvatar recibe una imagen por multipart, la recorta en cuadrado, se
// queda con la variante de 320 px y la guarda en B2 como foto de perfil.
func (s *server) uploadMyAvatar(w http.ResponseWriter, r *http.Request) {
	ac, ok := currentAuth(r.Context())
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	if s.opts.Storage == nil {
		writeProblem(w, http.StatusServiceUnavailable, "storage_unavailable", "almacenamiento no configurado")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarRequest)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_form",
			"se esperaba multipart/form-data con el campo avatar")
		return
	}
	file, _, err := r.FormFile("avatar")
	if err != nil {
		file, _, err = r.FormFile("file")
	}
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "missing_file", "falta la imagen en el campo avatar")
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
		s.log.Error("procesar foto de perfil", "user", ac.User.ID, "error", err)
		writeProblem(w, http.StatusInternalServerError, "image_error", "no se pudo procesar la imagen")
		return
	}

	key := storage.AvatarKey(ac.User.ID, processed.SHA256)
	if err := s.opts.Storage.PutObject(r.Context(), key, "image/jpeg", processed.Thumb); err != nil {
		s.storageError(w, "guardar foto de perfil", err)
		return
	}
	updated, err := s.opts.Auth.SetAvatar(r.Context(), ac.User.ID, processed.SHA256)
	if err != nil {
		if processed.SHA256 != ac.User.AvatarSHA {
			_ = s.opts.Storage.DeleteObject(r.Context(), key)
		}
		s.log.Error("guardar foto de perfil", "user", ac.User.ID, "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "no se pudo guardar la foto de perfil")
		return
	}
	if old := ac.User.AvatarSHA; old != "" && old != processed.SHA256 {
		oldKey := storage.AvatarKey(ac.User.ID, old)
		if err := s.opts.Storage.DeleteObject(r.Context(), oldKey); err != nil {
			s.log.Warn("no se pudo borrar foto de perfil anterior", "key", oldKey, "error", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": s.withAvatarURL(r.Context(), updated)})
}

// deleteMyAvatar quita la foto de perfil del usuario y borra el objeto de B2.
func (s *server) deleteMyAvatar(w http.ResponseWriter, r *http.Request) {
	ac, ok := currentAuth(r.Context())
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	old := ac.User.AvatarSHA
	updated, err := s.opts.Auth.SetAvatar(r.Context(), ac.User.ID, "")
	if err != nil {
		s.log.Error("quitar foto de perfil", "user", ac.User.ID, "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "no se pudo quitar la foto de perfil")
		return
	}
	if old != "" && s.opts.Storage != nil {
		oldKey := storage.AvatarKey(ac.User.ID, old)
		if err := s.opts.Storage.DeleteObject(r.Context(), oldKey); err != nil {
			s.log.Warn("no se pudo borrar foto de perfil", "key", oldKey, "error", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": s.withAvatarURL(r.Context(), updated)})
}
