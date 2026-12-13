// Comando worker: proceso de mantenimiento del catálogo.
//
// Ejecuta una reconciliación al arrancar y luego cada
// MUSICAPP_RECONCILE_INTERVAL_MINUTES (60 por defecto):
//   - vector de búsqueda;
//   - tipo de edición;
//   - cola de revisión (tags, posiciones, duraciones);
//   - candidatos de grabaciones parecidas.
//
// Es idempotente, así que puede correr junto al endpoint admin/reconcile.
// Cuando el volumen lo justifique se sustituirá el ticker por River.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/db"
	"github.com/fredyaranmx/musicapp/internal/reconcile"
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

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("no se pudo abrir postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	interval := 60 * time.Minute
	if raw := os.Getenv("MUSICAPP_RECONCILE_INTERVAL_MINUTES"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			interval = time.Duration(n) * time.Minute
		}
	}

	svc := reconcile.New(pool)
	run := func() {
		runCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
		defer cancel()
		summary, err := svc.Run(runCtx)
		if err != nil {
			log.Error("reconciliación falló", "error", err, "resumen", summary)
			return
		}
		log.Info("reconciliación completada",
			"search_vectors", summary.SearchVectors,
			"release_types", summary.ReleaseTypes,
			"review_items", summary.ReviewItems,
			"candidates", summary.Candidates,
			"duration_ms", summary.DurationMillis,
		)
	}

	log.Info("worker iniciado", "env", cfg.Env, "interval", interval.String())
	run()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Info("worker detenido")
			return
		case <-ticker.C:
			run()
		}
	}
}
