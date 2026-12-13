package db

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/fredyaranmx/musicapp/internal/migrations"
)

func migrationDB(databaseURL string) (*sql.DB, error) {
	conn, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("abrir migraciones: %w", err)
	}
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// MigrateUp aplica todas las migraciones pendientes.
func MigrateUp(ctx context.Context, databaseURL string) error {
	conn, err := migrationDB(databaseURL)
	if err != nil {
		return err
	}
	defer conn.Close()
	return goose.UpContext(ctx, conn, ".")
}

// MigrateDown revierte la última migración.
func MigrateDown(ctx context.Context, databaseURL string) error {
	conn, err := migrationDB(databaseURL)
	if err != nil {
		return err
	}
	defer conn.Close()
	return goose.DownContext(ctx, conn, ".")
}

// MigrateStatus imprime el estado de las migraciones.
func MigrateStatus(ctx context.Context, databaseURL string) error {
	conn, err := migrationDB(databaseURL)
	if err != nil {
		return err
	}
	defer conn.Close()
	return goose.StatusContext(ctx, conn, ".")
}
