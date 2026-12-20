// Package api expone el router HTTP del backend.
package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/fredyaranmx/musicapp/internal/admin"
	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/history"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/library"
	"github.com/fredyaranmx/musicapp/internal/metrics"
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
	// Redis habilita el rate limit distribuido. Si es nil se usa memoria.
	Redis *redis.Client
	// Metrics permite compartir el registro Prometheus con el proceso main.
	Metrics *metrics.Metrics
	// WebUI sirve el panel React en /admin. Si es nil se omite.
	WebUI http.Handler
}

type server struct {
	opts    Options
	log     *slog.Logger
	limiter *limiter
	metrics *metrics.Metrics

	trustedProxies []*net.IPNet

	readyMu sync.Mutex
	ready   map[string]readyState

	statsMu    sync.Mutex
	statsCache admin.Stats
	statsAt    time.Time
	statsValid bool
}

type readyState struct {
	ok      bool
	checked time.Time
}

// New construye el handler HTTP completo.
func New(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Metrics == nil && opts.Config.MetricsEnabled {
		opts.Metrics = metrics.New(nil)
	}
	s := &server{
		opts:           opts,
		log:            opts.Logger,
		limiter:        newLimiter(opts.Redis, "", opts.Metrics),
		metrics:        opts.Metrics,
		trustedProxies: parseTrustedProxies(opts.Config.TrustedProxies),
		ready:          map[string]readyState{},
	}
	handler := s.routes()
	if opts.Config.PprofEnabled {
		handler = s.withPprof(handler)
	}
	return handler
}

func (s *server) routes() http.Handler {
	r := chi.NewRouter()
	r.Use(s.requestID)
	if s.metrics != nil {
		r.Use(s.instrument)
	}
	r.Use(s.recoverer)
	r.Use(s.cors)
	r.Use(s.requestLogger)

	r.Get("/healthz", s.healthz)
	r.Get("/readyz", s.readyz)
	if s.metrics != nil {
		r.Handle("/metrics", s.guardToken(s.metrics.Handler(), s.opts.Config.MetricsToken))
	}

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

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, http.StatusNotFound, "not_found", "ruta no encontrada")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, http.StatusMethodNotAllowed, "method_not_allowed", "método no permitido")
	})
	return r
}

func (s *server) withPprof(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/debug/pprof/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	protected := s.guardToken(mux, s.opts.Config.PprofToken)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/debug/pprof") {
			protected.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// guardToken protege handlers internos con un token si está configurado.
// Acepta Authorization: Bearer <token>, X-Metrics-Token o ?token=.
func (s *server) guardToken(next http.Handler, token string) http.Handler {
	if token == "" {
		return next
	}
	want := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimSpace(r.Header.Get("X-Metrics-Token"))
		if got == "" {
			if raw, ok := bearerToken(r); ok {
				got = raw
			}
		}
		if got == "" {
			got = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="musicapp"`)
			writeProblem(w, http.StatusUnauthorized, "unauthorized", "token requerido")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{}
	ready := true

	if s.opts.DB != nil {
		if s.cachedReady("postgres", func(ctx context.Context) error { return s.opts.DB.Ping(ctx) }) {
			checks["postgres"] = "ok"
		} else {
			checks["postgres"] = "error"
			ready = false
		}
	}
	if s.opts.Storage != nil {
		if s.cachedReady("storage", func(ctx context.Context) error { return s.opts.Storage.Ready(ctx) }) {
			checks["storage"] = "ok"
		} else {
			checks["storage"] = "error"
			ready = false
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

// cachedReady cachea el resultado de una comprobación para que /readyz no
// golpee B2 o PostgreSQL con cada scrape. El lock también coalesce ráfagas.
func (s *server) cachedReady(name string, check func(context.Context) error) bool {
	ttl := s.opts.Config.EffectiveReadyCacheTTL()
	if ttl <= 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return check(ctx) == nil
	}
	s.readyMu.Lock()
	defer s.readyMu.Unlock()
	now := time.Now()
	if st, ok := s.ready[name]; ok && now.Sub(st.checked) < ttl {
		return st.ok
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	err := check(ctx)
	cancel()
	ok := err == nil
	if s.ready == nil {
		s.ready = map[string]readyState{}
	}
	s.ready[name] = readyState{ok: ok, checked: now}
	return ok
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

func (s *server) instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		s.metrics.HTTPInFlight.Inc()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			s.metrics.HTTPInFlight.Dec()
		}()
		next.ServeHTTP(rec, r)
		route := "unmatched"
		if rctx := chi.RouteContext(r.Context()); rctx != nil {
			if pattern := rctx.RoutePattern(); pattern != "" {
				route = pattern
			}
		}
		s.metrics.HTTPRequests.WithLabelValues(r.Method, route, strconv.Itoa(rec.status)).Inc()
		s.metrics.HTTPDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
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
	if s.opts.Config.AccessLogDisabled {
		return next
	}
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
			"ip", s.clientIP(r),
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
		if !s.opts.Auth.ValidateSession(r.Context(), claims.SessionID, claims.Subject) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="musicapp"`)
			writeProblem(w, http.StatusUnauthorized, "invalid_token", "sesión revocada o expirada")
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

func parseTrustedProxies(entries []string) []*net.IPNet {
	var out []*net.IPNet
	for _, raw := range entries {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.Contains(raw, "/") {
			_, network, err := net.ParseCIDR(raw)
			if err == nil {
				out = append(out, network)
			}
			continue
		}
		ip := net.ParseIP(raw)
		if ip == nil {
			continue
		}
		if v4 := ip.To4(); v4 != nil {
			out = append(out, &net.IPNet{IP: v4, Mask: net.CIDRMask(32, 32)})
		} else {
			out = append(out, &net.IPNet{IP: ip, Mask: net.CIDRMask(128, 128)})
		}
	}
	return out
}

func (s *server) isTrustedProxy(ip net.IP) bool {
	if ip == nil {
		return false
	}
	for _, network := range s.trustedProxies {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIP resuelve la IP del cliente. Solo acepta cabeceras de proxy si la
// conexión viene de una IP/CIDR configurada en MUSICAPP_TRUSTED_PROXIES.
func (s *server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	remote := net.ParseIP(host)
	if !s.isTrustedProxy(remote) {
		return host
	}
	if raw := strings.TrimSpace(r.Header.Get("Fly-Client-IP")); raw != "" {
		if ip := net.ParseIP(raw); ip != nil {
			return ip.String()
		}
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			ip := net.ParseIP(strings.TrimSpace(parts[i]))
			if ip == nil {
				continue
			}
			if s.isTrustedProxy(ip) {
				continue
			}
			return ip.String()
		}
	}
	return host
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

func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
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

func (s *server) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	limit := int64(2 << 20)
	if s != nil {
		limit = s.opts.Config.EffectiveMaxBodyBytes()
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeProblem(w, http.StatusRequestEntityTooLarge, "payload_too_large", "cuerpo demasiado grande")
			return false
		}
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
