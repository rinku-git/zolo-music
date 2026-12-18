// Package api expone el router HTTP del backend.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/fredyaranmx/musicapp/internal/admin"
	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/history"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/library"
	"github.com/fredyaranmx/musicapp/internal/reconcile"
	"github.com/fredyaranmx/musicapp/internal/storage"
)

// appVersion identifica el build desplegado en /readyz y /v1/ping.
const appVersion = "0.6.0-m3"

// Pinger es lo mínimo que necesita readiness de la base de datos.
type Pinger interface {
	Ping(ctx context.Context) error
}

// ObjectStore es la parte de B2 que usa la API.
type ObjectStore interface {
	Ready(ctx context.Context) error
	PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error)
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	CreateMultipart(ctx context.Context, key, contentType string) (string, error)
	PresignPart(ctx context.Context, key, uploadID string, partNumber int32, ttl time.Duration) (string, error)
	CompleteMultipart(ctx context.Context, key, uploadID string, parts []storage.CompletedPart) error
	AbortMultipart(ctx context.Context, key, uploadID string) error
	HeadObject(ctx context.Context, key string) error
	ReadObject(ctx context.Context, key string, maxBytes int64) ([]byte, error)
	PutObject(ctx context.Context, key, contentType string, data []byte) error
	DeleteObject(ctx context.Context, key string) error
}

// Options agrupa las dependencias del servidor.
type Options struct {
	Config    config.Config
	Logger    *slog.Logger
	DB        Pinger
	Auth      *auth.Service
	Tokens    *auth.TokenManager
	Storage   ObjectStore
	Ingest    *ingest.Service
	Catalog   *catalog.Service
	Library   *library.Service
	History   *history.Service
	Admin     *admin.Service
	Reconcile *reconcile.Service
	// WebUI sirve el panel React en /admin. Si es nil se omite.
	WebUI http.Handler
	// WebPlayer sirve el reproductor independiente en /music. Si es nil se omite.
	WebPlayer http.Handler
}

type server struct {
	opts    Options
	log     *slog.Logger
	limiter *loginLimiter
}

// New construye el handler HTTP completo.
func New(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	s := &server{
		opts:    opts,
		log:     opts.Logger,
		limiter: newLoginLimiter(),
	}
	return s.routes()
}

func (s *server) routes() http.Handler {
	r := chi.NewRouter()
	r.Use(s.requestID)
	r.Use(s.recoverer)
	r.Use(s.cors)
	r.Use(s.requestLogger)

	r.Get("/healthz", s.healthz)
	r.Get("/readyz", s.readyz)

	r.Route("/v1", func(r chi.Router) {
		r.Get("/ping", s.ping)

		r.Post("/auth/login", s.login)
		r.Post("/auth/refresh", s.refresh)

		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.Post("/auth/logout", s.logout)
			r.Get("/me", s.me)
			r.Put("/me/avatar", s.uploadMyAvatar)
			r.Delete("/me/avatar", s.deleteMyAvatar)
			r.Get("/me/sessions", s.listMySessions)
			r.Delete("/me/sessions/{id}", s.revokeMySession)
			r.Post("/me/sessions/revoke-others", s.revokeOtherSessions)

			r.Route("/admin", func(r chi.Router) {
				r.Use(s.requireAdmin)
				r.Get("/users", s.listUsers)
				r.Post("/users", s.createUser)
				r.Patch("/users/{id}", s.updateUser)
				r.Post("/users/{id}/totp/reset", s.resetUserTOTP)
				r.Get("/sessions", s.listSessions)
				r.Delete("/sessions/{id}", s.revokeSession)

				r.Get("/stats", s.adminStats)
				r.Post("/reconcile", s.adminReconcile)
				r.Get("/review-queue", s.adminReviewQueue)
				r.Post("/review-queue/{id}/resolve", s.adminResolveReview)
				r.Get("/recording-candidates", s.adminCandidates)
				r.Post("/recording-candidates/{id}/resolve", s.adminResolveCandidate)
				r.Post("/recordings/bulk-edit", s.adminBulkEditRecordings)
				r.Post("/recordings/{id}/overrides", s.adminRecordingOverride)
				r.Post("/releases/{id}/overrides", s.adminReleaseOverride)
				r.Post("/uploads/complete", s.adminCompleteUpload)
				r.Post("/artists/{id}/art", s.adminUploadArtistArt)
				r.Delete("/artists/{id}/art", s.adminDeleteArtistArt)
			})

			r.Route("/ingest", func(r chi.Router) {
				r.Use(s.requireAdmin)
				r.Post("/check", s.ingestCheck)
				r.Post("/presign", s.ingestPresign)
				r.Post("/complete", s.ingestComplete)
			})

			r.Get("/artists", s.listArtists)
			r.Get("/artists/{id}", s.getArtist)
			r.Get("/artists/{id}/popular", s.getArtistPopular)
			r.Get("/artists/{id}/art", s.getArtistArt)
			r.Get("/releases", s.listReleases)
			r.Get("/releases/{id}", s.getRelease)
			r.Get("/releases/{id}/art", s.getReleaseArt)
			r.Get("/genres", s.listGenres)
			r.Get("/genres/{id}", s.getGenreCollection)
			r.Get("/moods", s.listMoods)
			r.Get("/moods/{id}", s.getMoodCollection)
			r.Get("/recordings/{id}", s.getRecording)
			r.Get("/recordings/{id}/stream", s.streamRecording)
			r.Get("/recordings/{id}/playback", s.recordingPlayback)
			r.Get("/recordings/{id}/download", s.downloadRecording)
			r.Get("/search", s.searchCatalog)

			r.Get("/favorites", s.listFavorites)
			r.Get("/favorites/releases", s.listReleaseFavorites)
			r.Put("/favorites/{recordingId}", s.addFavorite)
			r.Delete("/favorites/{recordingId}", s.removeFavorite)
			r.Put("/releases/{id}/favorite", s.addReleaseFavorite)
			r.Delete("/releases/{id}/favorite", s.removeReleaseFavorite)
			r.Get("/library/artists", s.listFollowedArtists)
			r.Put("/artists/{id}/follow", s.followArtist)
			r.Delete("/artists/{id}/follow", s.unfollowArtist)

			r.Post("/history/plays", s.recordPlays)
			r.Get("/history/recent", s.recentPlays)

			r.Get("/playlists", s.listPlaylists)
			r.Post("/playlists", s.createPlaylist)
			r.Get("/playlists/{id}", s.getPlaylist)
			r.Patch("/playlists/{id}", s.updatePlaylist)
			r.Delete("/playlists/{id}", s.deletePlaylist)
			r.Post("/playlists/{id}/items", s.addPlaylistItem)
			r.Delete("/playlists/{id}/items/{itemId}", s.removePlaylistItem)
		})
	})

	if s.opts.WebUI != nil {
		// chi entrega la ruta completa; el handler trabaja relativo a /admin.
		r.Mount("/admin", http.StripPrefix("/admin", s.opts.WebUI))
	}
	if s.opts.WebPlayer != nil {
		// El reproductor comparte el mismo origen/API, pero vive en una ruta separada.
		r.Mount("/music", http.StripPrefix("/music", s.opts.WebPlayer))
	}

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, http.StatusNotFound, "not_found", "ruta no encontrada")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, http.StatusMethodNotAllowed, "method_not_allowed", "método no permitido")
	})
	return r
}

func (s *server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{}
	ready := true

	if s.opts.DB != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := s.opts.DB.Ping(ctx); err != nil {
			checks["postgres"] = "error"
			ready = false
		} else {
			checks["postgres"] = "ok"
		}
	}
	if s.opts.Storage != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := s.opts.Storage.Ready(ctx); err != nil {
			checks["storage"] = "error"
			ready = false
		} else {
			checks["storage"] = "ok"
		}
	}
	if !ready {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "not_ready", "env": s.opts.Config.Env, "checks": checks,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ready", "env": s.opts.Config.Env, "version": appVersion, "checks": checks,
	})
}

func (s *server) ping(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "pong",
		"version": appVersion,
	})
}

// ---- middleware ----

type ctxKey int

const (
	ctxRequestID ctxKey = iota
	ctxAuth
)

type authContext struct {
	Claims *auth.Claims
	User   auth.PublicUser
}

func (s *server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			var b [8]byte
			if _, err := rand.Read(b[:]); err == nil {
				id = hex.EncodeToString(b[:])
			}
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxRequestID, id)))
	})
}

func (s *server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic http", "panic", rec, "path", r.URL.Path)
				writeProblem(w, http.StatusInternalServerError, "internal_error", "error interno")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *server) cors(next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, origin := range s.opts.Config.CORSOrigins {
		allowed[strings.TrimRight(origin, "/")] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimRight(r.Header.Get("Origin"), "/")
		if origin != "" && allowed[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		id, _ := r.Context().Value(ctxRequestID).(string)
		s.log.Info("http",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", id,
			"ip", clientIP(r),
		)
	})
}

func (s *server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.opts.Tokens == nil || s.opts.Auth == nil {
			writeProblem(w, http.StatusServiceUnavailable, "auth_unavailable", "autenticación no configurada")
			return
		}
		raw, ok := bearerToken(r)
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="musicapp"`)
			writeProblem(w, http.StatusUnauthorized, "unauthorized", "falta el token de acceso")
			return
		}
		claims, err := s.opts.Tokens.Parse(raw)
		if err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="musicapp"`)
			writeProblem(w, http.StatusUnauthorized, "invalid_token", "token inválido o expirado")
			return
		}
		user, err := s.opts.Auth.User(r.Context(), claims.Subject)
		if err != nil || user.Disabled {
			writeProblem(w, http.StatusUnauthorized, "invalid_token", "usuario inválido o desactivado")
			return
		}
		ctx := context.WithValue(r.Context(), ctxAuth, authContext{Claims: claims, User: user})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ac, ok := currentAuth(r.Context())
		if !ok {
			writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
			return
		}
		if ac.Claims.Role != auth.RoleAdmin {
			writeProblem(w, http.StatusForbidden, "forbidden", "se requiere rol admin")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func currentAuth(ctx context.Context) (authContext, bool) {
	ac, ok := ctx.Value(ctxAuth).(authContext)
	return ac, ok
}

func bearerToken(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return "", false
	}
	const prefix = "Bearer "
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	token := strings.TrimSpace(header[len(prefix):])
	return token, token != ""
}

func clientIP(r *http.Request) string {
	if ip := strings.TrimSpace(r.Header.Get("Fly-Client-IP")); ip != "" {
		return ip
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if first, _, ok := strings.Cut(xff, ","); ok {
			return strings.TrimSpace(first)
		}
		return strings.TrimSpace(xff)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

// ---- responses ----

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeProblem(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":   "about:blank",
		"title":  http.StatusText(status),
		"status": status,
		"code":   code,
		"detail": detail,
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_json", "cuerpo JSON inválido: "+err.Error())
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeProblem(w, http.StatusBadRequest, "invalid_json", "se esperaba un único objeto JSON")
		return false
	}
	return true
}

func badUUID(w http.ResponseWriter, value string) bool {
	if _, err := uuid.Parse(value); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_id", fmt.Sprintf("id inválido: %s", value))
		return true
	}
	return false
}
