-- +goose Up

-- La cola de revisión pasa de ser solo un registro de problemas de ID3 a una
-- cola accionable desde el panel admin. `source` distingue lo detectado por el
-- worker de lo reportado por el parser; `details` guarda el contexto necesario
-- para mostrar el problema sin tener que reconstruirlo.
ALTER TABLE review_queue
    ADD COLUMN source  text NOT NULL DEFAULT 'system',
    ADD COLUMN details jsonb;

-- Reconciliar es idempotente: un mismo problema abierto no se duplica.
-- Al resolverlo, una nueva pasada sí puede volver a detectarlo si persiste.
-- Se limpian duplicados previos por si la tabla ya tenía filas repetidas.
DELETE FROM review_queue a
USING review_queue b
WHERE a.id > b.id
  AND a.resolved_at IS NULL
  AND b.resolved_at IS NULL
  AND a.track_file_id = b.track_file_id
  AND a.field = b.field
  AND a.reason = b.reason;

-- md5 evita que un mensaje de error muy largo exceda el límite de una entrada
-- btree. Las colisiones son irrelevantes para deduplicar avisos.
CREATE UNIQUE INDEX review_queue_open_uniq
    ON review_queue (track_file_id, field, md5(reason))
    WHERE resolved_at IS NULL;

-- La detección de candidatos empareja por título normalizado exacto. El índice
-- trigram no sirve para igualdad; este btree acota la búsqueda a las pocas
-- grabaciones con el mismo título.
CREATE INDEX recordings_title_norm_idx ON recordings (title_norm);

-- Auditoría de acciones administrativas. No guarda secretos ni tokens.
CREATE TABLE admin_audit_log (
    id          bigserial PRIMARY KEY,
    user_id     uuid REFERENCES users (id) ON DELETE SET NULL,
    action      text NOT NULL,
    target_type text NOT NULL,
    target_id   text,
    details     jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_audit_log_time_idx ON admin_audit_log (created_at DESC);

-- +goose Down

DROP TABLE IF EXISTS admin_audit_log;
DROP INDEX IF EXISTS recordings_title_norm_idx;
DROP INDEX IF EXISTS review_queue_open_uniq;
ALTER TABLE review_queue DROP COLUMN IF EXISTS details, DROP COLUMN IF EXISTS source;
