-- +goose Up

-- ---------------------------------------------------------------------------
-- play_history particionada por mes (played_at)
--
-- Una tabla particionada no admite un índice único que no incluya la clave de
-- partición, así que la idempotencia por (user_id, client_event_id) se conserva
-- en play_history_events. La API inserta/actualiza en ambas de forma atómica.
-- ---------------------------------------------------------------------------

ALTER SEQUENCE play_history_id_seq OWNED BY NONE;
ALTER TABLE play_history RENAME TO play_history_legacy;

-- Al renombrar una tabla PostgreSQL conserva los nombres de sus índices y
-- restricciones. Hay que liberar play_history_pkey antes de crear la tabla
-- particionada, que generará de nuevo ese nombre.
ALTER TABLE play_history_legacy DROP CONSTRAINT play_history_pkey;
DROP INDEX IF EXISTS play_history_user_time_idx;
DROP INDEX IF EXISTS play_history_recording_idx;
DROP INDEX IF EXISTS play_history_client_event_idx;

CREATE TABLE play_history (
    id               bigint NOT NULL DEFAULT nextval('play_history_id_seq'),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    recording_id     uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    release_track_id uuid REFERENCES release_tracks (id) ON DELETE SET NULL,
    played_at        timestamptz NOT NULL DEFAULT now(),
    ms_played        integer NOT NULL DEFAULT 0,
    client_event_id  uuid,
    completed        boolean NOT NULL DEFAULT false,
    PRIMARY KEY (id, played_at)
) PARTITION BY RANGE (played_at);

ALTER SEQUENCE play_history_id_seq OWNED BY play_history.id;

-- +goose StatementBegin
DO $$
DECLARE
    min_month date;
    current_month date;
    last_month date;
    m date;
    part_name text;
BEGIN
    current_month := date_trunc('month', now() AT TIME ZONE 'UTC')::date;
    SELECT date_trunc('month', min(played_at) AT TIME ZONE 'UTC')::date
      INTO min_month
      FROM play_history_legacy;
    IF min_month IS NULL OR min_month > current_month THEN
        min_month := current_month;
    END IF;
    last_month := (current_month + interval '2 months')::date;
    m := min_month;
    WHILE m <= last_month LOOP
        part_name := 'play_history_' || to_char(m, 'YYYY_MM');
        EXECUTE format(
            'CREATE TABLE %I PARTITION OF play_history FOR VALUES FROM (%L) TO (%L)',
            part_name,
            (m::timestamp AT TIME ZONE 'UTC'),
            (((m + interval '1 month')::date)::timestamp AT TIME ZONE 'UTC')
        );
        m := (m + interval '1 month')::date;
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- Los eventos con fechas fuera de las particiones creadas (por ejemplo,
-- escuchas antiguas de clientes offline) caen aquí y no rompen la inserción.
CREATE TABLE play_history_default PARTITION OF play_history DEFAULT;

INSERT INTO play_history (id, user_id, recording_id, release_track_id, played_at, ms_played, client_event_id, completed)
SELECT id, user_id, recording_id, release_track_id, played_at, ms_played, client_event_id, completed
FROM play_history_legacy;

CREATE TABLE play_history_events (
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    client_event_id uuid NOT NULL,
    played_at       timestamptz NOT NULL,
    PRIMARY KEY (user_id, client_event_id)
);

INSERT INTO play_history_events (user_id, client_event_id, played_at)
SELECT user_id, client_event_id, played_at
FROM play_history_legacy
WHERE client_event_id IS NOT NULL
ON CONFLICT DO NOTHING;

DROP TABLE play_history_legacy;

SELECT setval('play_history_id_seq', COALESCE(max(id), 1), max(id) IS NOT NULL)
FROM play_history;

CREATE INDEX play_history_user_time_idx ON play_history (user_id, played_at DESC);
CREATE INDEX play_history_recording_idx ON play_history (recording_id);
CREATE INDEX play_history_client_event_idx
    ON play_history (user_id, client_event_id)
    WHERE client_event_id IS NOT NULL;
CREATE INDEX play_history_events_played_idx ON play_history_events (played_at);

-- ---------------------------------------------------------------------------
-- Rollups para catálogo e historial reciente
-- ---------------------------------------------------------------------------

CREATE TABLE recording_stats (
    recording_id   uuid PRIMARY KEY REFERENCES recordings (id) ON DELETE CASCADE,
    plays          bigint NOT NULL DEFAULT 0,
    last_played_at timestamptz,
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX recording_stats_last_played_idx ON recording_stats (last_played_at DESC);

INSERT INTO recording_stats (recording_id, plays, last_played_at)
SELECT recording_id, count(*), max(played_at)
FROM play_history
GROUP BY recording_id;

CREATE TABLE user_recording_history (
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    recording_id   uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    last_played_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, recording_id)
);
CREATE INDEX user_recording_history_user_time_idx
    ON user_recording_history (user_id, last_played_at DESC);
CREATE INDEX user_recording_history_recording_idx
    ON user_recording_history (recording_id);

INSERT INTO user_recording_history (user_id, recording_id, last_played_at)
SELECT user_id, recording_id, max(played_at)
FROM play_history
GROUP BY user_id, recording_id;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION play_history_after_insert() RETURNS trigger AS $$
BEGIN
    INSERT INTO recording_stats (recording_id, plays, last_played_at)
    VALUES (NEW.recording_id, 1, NEW.played_at)
    ON CONFLICT (recording_id) DO UPDATE
    SET plays = recording_stats.plays + 1,
        last_played_at = GREATEST(
            COALESCE(recording_stats.last_played_at, EXCLUDED.last_played_at),
            EXCLUDED.last_played_at
        ),
        updated_at = now();

    INSERT INTO user_recording_history (user_id, recording_id, last_played_at)
    VALUES (NEW.user_id, NEW.recording_id, NEW.played_at)
    ON CONFLICT (user_id, recording_id) DO UPDATE
    SET last_played_at = GREATEST(user_recording_history.last_played_at, EXCLUDED.last_played_at);

    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER play_history_rollup
    AFTER INSERT ON play_history
    FOR EACH ROW EXECUTE FUNCTION play_history_after_insert();

-- ---------------------------------------------------------------------------
-- Mantenimiento de particiones y retención (llamado por el worker)
-- ---------------------------------------------------------------------------

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ensure_play_history_partitions(p_ahead_days integer DEFAULT 62)
RETURNS integer AS $$
DECLARE
    current_month date;
    last_month date;
    m date;
    part_name text;
    created integer := 0;
    ahead integer := GREATEST(COALESCE(p_ahead_days, 62), 31);
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('musicapp:play_history_partitions'));
    current_month := date_trunc('month', now() AT TIME ZONE 'UTC')::date;
    last_month := (date_trunc('month', now() AT TIME ZONE 'UTC')
        + make_interval(days => ahead))::date;
    m := current_month;
    WHILE m <= last_month LOOP
        part_name := 'play_history_' || to_char(m, 'YYYY_MM');
        IF to_regclass(part_name) IS NULL THEN
            EXECUTE format(
                'CREATE TABLE %I PARTITION OF play_history FOR VALUES FROM (%L) TO (%L)',
                part_name,
                (m::timestamp AT TIME ZONE 'UTC'),
                (((m + interval '1 month')::date)::timestamp AT TIME ZONE 'UTC')
            );
            created := created + 1;
        END IF;
        m := (m + interval '1 month')::date;
    END LOOP;
    RETURN created;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION prune_play_history(p_retention_days integer)
RETURNS integer AS $$
DECLARE
    cutoff timestamptz;
    part record;
    month_key text;
    part_month date;
    dropped integer := 0;
BEGIN
    IF p_retention_days IS NULL OR p_retention_days <= 0 THEN
        RETURN 0;
    END IF;
    PERFORM pg_advisory_xact_lock(hashtext('musicapp:play_history_partitions'));
    cutoff := now() - make_interval(days => p_retention_days);

    FOR part IN
        SELECT c.relname AS name
        FROM pg_inherits i
        JOIN pg_class c ON c.oid = i.inhrelid
        WHERE i.inhparent = 'play_history'::regclass
          AND c.relname ~ '^play_history_[0-9]{4}_[0-9]{2}$'
    LOOP
        month_key := substring(part.name FROM 'play_history_([0-9]{4}_[0-9]{2})');
        part_month := to_date(replace(month_key, '_', ''), 'YYYYMM');
        IF ((part_month + interval '1 month')::timestamp AT TIME ZONE 'UTC') <= cutoff THEN
            EXECUTE format('DROP TABLE %I', part.name);
            dropped := dropped + 1;
        END IF;
    END LOOP;

    DELETE FROM play_history_default WHERE played_at < cutoff;
    DELETE FROM play_history_events WHERE played_at < cutoff;
    DELETE FROM user_recording_history WHERE last_played_at < cutoff;
    RETURN dropped;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose Down

DROP TRIGGER IF EXISTS play_history_rollup ON play_history;
DROP FUNCTION IF EXISTS play_history_after_insert();
DROP FUNCTION IF EXISTS prune_play_history(integer);
DROP FUNCTION IF EXISTS ensure_play_history_partitions(integer);
DROP TABLE IF EXISTS user_recording_history;
DROP TABLE IF EXISTS recording_stats;
DROP TABLE IF EXISTS play_history_events;

ALTER TABLE play_history RENAME TO play_history_partitioned;

-- Igual que en Up: los índices de la tabla particionada conservan sus nombres
-- al renombrarla; liberarlos antes de recrear play_history con PK (id).
ALTER TABLE play_history_partitioned DROP CONSTRAINT play_history_pkey;
DROP INDEX IF EXISTS play_history_user_time_idx;
DROP INDEX IF EXISTS play_history_recording_idx;
DROP INDEX IF EXISTS play_history_default_user_time_idx;
DROP INDEX IF EXISTS play_history_default_recording_idx;
DROP INDEX IF EXISTS play_history_client_event_idx;
DROP INDEX IF EXISTS play_history_events_played_idx;

ALTER SEQUENCE play_history_id_seq OWNED BY NONE;

CREATE TABLE play_history (
    id               bigint NOT NULL DEFAULT nextval('play_history_id_seq'),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    recording_id     uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    release_track_id uuid REFERENCES release_tracks (id) ON DELETE SET NULL,
    played_at        timestamptz NOT NULL DEFAULT now(),
    ms_played        integer NOT NULL DEFAULT 0,
    client_event_id  uuid,
    completed        boolean NOT NULL DEFAULT false,
    PRIMARY KEY (id)
);

ALTER SEQUENCE play_history_id_seq OWNED BY play_history.id;

INSERT INTO play_history (id, user_id, recording_id, release_track_id, played_at, ms_played, client_event_id, completed)
SELECT id, user_id, recording_id, release_track_id, played_at, ms_played, client_event_id, completed
FROM play_history_partitioned;

DROP TABLE play_history_partitioned CASCADE;

SELECT setval('play_history_id_seq', COALESCE(max(id), 1), max(id) IS NOT NULL)
FROM play_history;

CREATE INDEX play_history_user_time_idx ON play_history (user_id, played_at DESC);
CREATE INDEX play_history_recording_idx ON play_history (recording_id);
CREATE UNIQUE INDEX play_history_client_event_idx
    ON play_history (user_id, client_event_id)
    WHERE client_event_id IS NOT NULL;
