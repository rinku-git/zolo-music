// Package jobs reserva la integración futura de River sobre PostgreSQL:
// normalización de metadatos, arte, agrupación de álbumes y ediciones masivas.
//
// Estado actual (fase 2 de escalabilidad): la integración de River está
// diferida. El worker (cmd/worker) ejecuta de forma idempotente e instrumentada
// la reconciliación, la creación de particiones mensuales de play_history y la
// retención; los endpoints admin siguen siendo síncronos y acotados.
//
// No se añadió github.com/riverqueue/river a go.mod porque no fue posible
// verificar su API contra PostgreSQL/PgBouncer reales en este entorno. Antes de
// adoptarlo: probar migraciones y modo transaction pooling, mover aquí los
// jobs y mantener las métricas job_runs_total/job_duration_seconds.
// Ver docs/ESCALABILIDAD.md §2 y §6.
package jobs
