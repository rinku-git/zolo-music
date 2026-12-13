// Comando worker: proceso de jobs en background.
//
// En M1 solo valida la conexión a PostgreSQL y queda listo para que M2 registre
// los workers de normalización (River):
//   - normalización de metadatos
//   - extracción y conversión de carátulas
//   - agrupación de ediciones y detección de duplicados
//   - ediciones masivas del panel admin
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/db"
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

	log.Info("worker iniciado", "env", cfg.Env)
	// TODO(M2): arrancar el cliente de River y registrar los workers.
	<-ctx.Done()
	log.Info("worker detenido")
}
