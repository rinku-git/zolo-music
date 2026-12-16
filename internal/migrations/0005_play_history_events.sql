-- +goose Up

-- Escuchas enviadas por los clientes. `client_event_id` lo genera el dispositivo y
-- hace idempotente el envío por lotes: un reintento no duplica la escucha.
ALTER TABLE play_history
    ADD COLUMN client_event_id uuid,
    ADD COLUMN completed       boolean NOT NULL DEFAULT false;

CREATE UNIQUE INDEX play_history_client_event_idx
    ON play_history (user_id, client_event_id)
    WHERE client_event_id IS NOT NULL;

-- +goose Down

DROP INDEX IF EXISTS play_history_client_event_idx;
ALTER TABLE play_history
    DROP COLUMN IF EXISTS completed,
    DROP COLUMN IF EXISTS client_event_id;
