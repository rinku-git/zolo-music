// Comando api: servidor HTTP de MusicApp.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/fredyaranmx/musicapp/internal/admin"
	"github.com/fredyaranmx/musicapp/internal/api"
	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/db"
	"github.com/fredyaranmx/musicapp/internal/history"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/library"
	"github.com/fredyaranmx/musicapp/internal/metrics"
	"github.com/fredyaranmx/musicapp/internal/reconcile"
	"github.com/fredyaranmx/musicapp/internal/storage"
	"github.com/fredyaranmx/musicapp/internal/webui"
)

func main() {
	cfg := config.Load()
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	if err := cfg.Validate(); err != nil {
		log.Error("configuración inválida", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.OpenConfig(ctx, cfg)
	if err != nil {
		log.Error("no se pudo abrir postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	auth.SetArgon2Concurrency(cfg.EffectiveArgon2Concurrency())

	objects, err := storage.New(ctx, cfg)
	if err != nil {
		log.Error("no se pudo crear el cliente de B2", "error", err)
		os.Exit(1)
	}

	var rdb *redis.Client
	if cfg.RedisURL != "" {
		opt, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			log.Error("MUSICAPP_REDIS_URL invǭlido", "error", err)
			os.Exit(1)
		}
		rdb = redis.NewClient(opt)
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = rdb.Ping(pingCtx).Err()
		cancel()
		if err != nil {
			log.Warn("redis no disponible; rate limit usarǭ memoria local", "error", err)
			_ = rdb.Close()
			rdb = nil
		} else {
			defer func() { _ = rdb.Close() }()
		}
	}

	var appMetrics *metrics.Metrics
	if cfg.MetricsEnabled {
		appMetrics = metrics.New(pool)
	}

	store := db.NewAuthStore(pool)
	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.AccessTTL)
	authService := auth.NewService(store, tokens, cfg.RefreshTTL)

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: api.New(api.Options{
			Config:    cfg,
			Logger:    log,
			DB:        pool,
			Auth:      authService,
			Tokens:    tokens,
			Storage:   objects,
			Ingest:    ingest.New(pool),
			Catalog:   catalog.New(pool),
			Library:   library.New(pool),
			History:   history.New(pool),
			Admin:     admin.New(pool),
			Reconcile: reconcile.New(pool),
			WebUI:     webui.New(cfg.B2Endpoint),
			Redis:     rdb,
			Metrics:   appMetrics,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("api iniciada", "addr", cfg.HTTPAddr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		log.Info("apagando api")
	case err := <-errCh:
		log.Error("fallo del servidor", "error", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("apagado forzado", "error", err)
		os.Exit(1)
	}
	log.Info("api detenida")
}
