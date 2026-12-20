// Comando worker: proceso de mantenimiento del catálogo.
//
// Ejecuta una reconciliación al arrancar y luego cada
// MUSICAPP_RECONCILE_INTERVAL_MINUTES (60 por defecto):
//   - vector de búsqueda;
//   - tipo de edición;
//   - cola de revisión (tags, posiciones, duraciones);
//   - candidatos de grabaciones parecidas.
//
// Además mantiene las particiones mensuales de play_history y aplica la
// retención configurada. Es idempotente y expone /metrics para Prometheus.
package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/db"
	"github.com/fredyaranmx/musicapp/internal/metrics"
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

	pool, err := db.OpenConfig(ctx, cfg)
	if err != nil {
		log.Error("no se pudo abrir postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	var m *metrics.Metrics
	if cfg.MetricsEnabled {
		m = metrics.New(pool)
	}

	metricsSrv, errCh := startMetricsServer(cfg, m, log)
	if metricsSrv != nil {
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = metricsSrv.Shutdown(shutdownCtx)
		}()
	}

	interval := cfg.EffectiveReconcileInterval()
	retentionDays := cfg.EffectiveRetentionDays()
	aheadDays := cfg.EffectivePartitionAheadDays()

	svc := reconcile.New(pool)
	runStep := func(name string, fn func(context.Context) error) {
		stepCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
		defer cancel()
		start := time.Now()
		err := fn(stepCtx)
		if m != nil {
			result := "ok"
			if err != nil {
				result = "error"
			}
			m.JobRuns.WithLabelValues(name, result).Inc()
			m.JobDuration.WithLabelValues(name).Observe(time.Since(start).Seconds())
		}
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			log.Error("trabajo falló", "job", name, "error", err)
		}
	}

	run := func() {
		runStep("reconcile", func(c context.Context) error {
			summary, err := svc.Run(c)
			if err != nil {
				return err
			}
			log.Info("reconciliación completada",
				"search_vectors", summary.SearchVectors,
				"release_types", summary.ReleaseTypes,
				"review_items", summary.ReviewItems,
				"candidates", summary.Candidates,
				"duration_ms", summary.DurationMillis,
			)
			return nil
		})
		runStep("history_partitions", func(c context.Context) error {
			var created int
			if err := pool.QueryRow(c, `SELECT ensure_play_history_partitions($1)`, aheadDays).Scan(&created); err != nil {
				return err
			}
			log.Info("particiones de historial revisadas", "created", created, "ahead_days", aheadDays)
			return nil
		})
		runStep("history_retention", func(c context.Context) error {
			var dropped int
			if err := pool.QueryRow(c, `SELECT prune_play_history($1)`, retentionDays).Scan(&dropped); err != nil {
				return err
			}
			log.Info("retención de historial aplicada", "dropped_partitions", dropped, "retention_days", retentionDays)
			return nil
		})
	}

	log.Info("worker iniciado", "env", cfg.Env, "interval", interval.String(),
		"retention_days", retentionDays, "metrics_addr", cfg.WorkerMetricsAddr)
	run()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Info("worker detenido")
			return
		case err := <-errCh:
			log.Error("servidor de métricas falló", "error", err)
			return
		case <-ticker.C:
			run()
		}
	}
}

// startMetricsServer expone /metrics en WorkerMetricsAddr. Si el token está
// configurado acepta Bearer, X-Metrics-Token o ?token=.
func startMetricsServer(cfg config.Config, m *metrics.Metrics, log *slog.Logger) (*http.Server, <-chan error) {
	if m == nil || strings.TrimSpace(cfg.WorkerMetricsAddr) == "" {
		return nil, nil
	}
	mux := http.NewServeMux()
	handler := m.Handler()
	mux.Handle("/metrics", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !metricsTokenOK(r, cfg.MetricsToken) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="musicapp"`)
			http.Error(w, "token requerido", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	srv := &http.Server{
		Addr:              cfg.WorkerMetricsAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("métricas del worker expuestas", "addr", cfg.WorkerMetricsAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	return srv, errCh
}

func metricsTokenOK(r *http.Request, token string) bool {
	if token == "" {
		return true
	}
	got := strings.TrimSpace(r.Header.Get("X-Metrics-Token"))
	if got == "" {
		if raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			got = strings.TrimSpace(raw)
		}
	}
	if got == "" {
		got = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}
