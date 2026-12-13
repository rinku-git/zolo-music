// Package migrations contiene las migraciones SQL embebidas en el binario.
package migrations

import "embed"

// FS expone los archivos .sql para goose.
//
//go:embed *.sql
var FS embed.FS
