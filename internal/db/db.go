// Package db agrupa el pool de conexiones pgx, las migraciones y los
// repositorios que usan auth e ingesta.
package db

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fredyaranmx/musicapp/internal/config"
)

// Open crea y prueba un pool de conexiones con valores por defecto compatibles
// con PgBouncer. Para configuración explícita usa OpenConfig.
func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return open(ctx, config.Config{DatabaseURL: databaseURL})
}

// OpenConfig crea el pool aplicando los límites, timeouts y modo de sentencias
// de la configuración.
func OpenConfig(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	return open(ctx, cfg)
}

func open(ctx context.Context, app config.Config) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(app.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("config de postgres: %w", err)
	}
	cfg.MaxConns = int32(app.EffectiveDBMaxConns())
	cfg.MinConns = int32(app.EffectiveDBMinConns())
	cfg.MaxConnIdleTime = app.EffectiveDBMaxConnIdleTime()
	cfg.MaxConnLifetime = app.EffectiveDBMaxConnLifetime()
	cfg.HealthCheckPeriod = 30 * time.Second

	// Modo de ejecución configurable. "exec" usa sentencias sin nombre y es
	// seguro con PgBouncer en transaction pooling (por defecto).
	mode, _ := config.ParseQueryExecMode(app.EffectiveDBQueryExecMode())
	cfg.ConnConfig.DefaultQueryExecMode = queryExecMode(mode)

	// statement_timeout viaja en el StartupMessage; PgBouncer lo respeta por
	// sesión de backend sin requerir SQL previo.
	if stmt := app.EffectiveDBStatementTimeout(); stmt > 0 {
		ms := stmt.Milliseconds()
		if ms < 1 {
			ms = 1
		}
		if cfg.ConnConfig.RuntimeParams == nil {
			cfg.ConnConfig.RuntimeParams = map[string]string{}
		}
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(ms, 10)
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["application_name"]; !ok {
		cfg.ConnConfig.RuntimeParams["application_name"] = "musicapp"
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("abrir postgres: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return pool, nil
}

func queryExecMode(mode string) pgx.QueryExecMode {
	switch mode {
	case "simple_protocol":
		return pgx.QueryExecModeSimpleProtocol
	case "cache_statement":
		return pgx.QueryExecModeCacheStatement
	case "cache_describe":
		return pgx.QueryExecModeCacheDescribe
	case "describe_exec":
		return pgx.QueryExecModeDescribeExec
	case "exec":
		fallthrough
	default:
		return pgx.QueryExecModeExec
	}
}
