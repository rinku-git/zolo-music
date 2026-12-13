-- +goose Up

CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS unaccent;

-- ---------------------------------------------------------------------------
-- Identidad y acceso
-- ---------------------------------------------------------------------------

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    username      text NOT NULL,
    password_hash text NOT NULL,
    role          text NOT NULL DEFAULT 'listener' CHECK (role IN ('admin', 'listener')),
    totp_secret   text,
    disabled      boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_username_lower_uniq ON users (lower(username));

CREATE TABLE sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    refresh_hash bytea NOT NULL,
    device_name  text,
    platform     text,
    expires_at   timestamptz NOT NULL,
    last_seen    timestamptz NOT NULL DEFAULT now(),
    created_at   timestamptz NOT NULL DEFAULT now(),
    revoked_at   timestamptz
);
CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);
CREATE UNIQUE INDEX sessions_refresh_uniq ON sessions (refresh_hash);

-- ---------------------------------------------------------------------------
-- Catálogo
--
-- Cuatro niveles:
--   releases            = edición (álbum, single, EP, recopilatorio...)
--   recordings          = grabación canónica (la canción)
--   release_tracks      = posición de una grabación dentro de una edición
--   track_files         = archivo físico (deduplicado por sha256)
--   release_track_files = qué archivos sirven una posición
--
-- La misma grabación puede aparecer en un single y en un álbum: eso produce
-- dos release_tracks con el mismo recording_id, no dos canciones distintas.
-- El mismo archivo exacto puede servir ambas posiciones sin subirse dos veces.
-- ---------------------------------------------------------------------------

CREATE TABLE artists (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    sort_name  text,
    name_norm  text NOT NULL,
    mbid       text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX artists_name_norm_uniq ON artists (name_norm);
CREATE INDEX artists_name_norm_trgm ON artists USING gin (name_norm gin_trgm_ops);

CREATE TABLE artist_aliases (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    artist_id  uuid NOT NULL REFERENCES artists (id) ON DELETE CASCADE,
    alias      text NOT NULL,
    alias_norm text NOT NULL
);
CREATE INDEX artist_aliases_norm_trgm ON artist_aliases USING gin (alias_norm gin_trgm_ops);
CREATE UNIQUE INDEX artist_aliases_uniq ON artist_aliases (artist_id, alias_norm);

CREATE TABLE labels (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    name_norm  text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX labels_name_norm_uniq ON labels (name_norm);

CREATE TABLE genres (
    id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name      text NOT NULL,
    name_norm text NOT NULL
);
CREATE UNIQUE INDEX genres_name_norm_uniq ON genres (name_norm);

CREATE TABLE releases (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title           text NOT NULL,
    title_norm      text NOT NULL,
    album_artist_id uuid REFERENCES artists (id) ON DELETE SET NULL,
    release_type    text NOT NULL DEFAULT 'album'
        CHECK (release_type IN ('album', 'single', 'ep', 'compilation', 'soundtrack', 'live', 'other')),
    is_compilation  boolean NOT NULL DEFAULT false,
    year            integer,
    label_id        uuid REFERENCES labels (id) ON DELETE SET NULL,
    disc_count      integer,
    mbid            text,
    deleted_at      timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX releases_album_artist_idx ON releases (album_artist_id);
CREATE INDEX releases_type_idx ON releases (release_type);
CREATE INDEX releases_year_idx ON releases (year);
CREATE INDEX releases_title_norm_trgm ON releases USING gin (title_norm gin_trgm_ops);

CREATE TABLE recordings (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title         text NOT NULL,
    title_norm    text NOT NULL,
    duration_ms   integer,
    genre_id      uuid REFERENCES genres (id) ON DELETE SET NULL,
    composer      text,
    mbid          text,
    search_vector tsvector,
    deleted_at    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX recordings_title_norm_trgm ON recordings USING gin (title_norm gin_trgm_ops);
CREATE INDEX recordings_search_gin ON recordings USING gin (search_vector);
CREATE INDEX recordings_genre_idx ON recordings (genre_id);
CREATE INDEX recordings_updated_idx ON recordings (updated_at);

CREATE TABLE recording_artists (
    recording_id uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    artist_id    uuid NOT NULL REFERENCES artists (id) ON DELETE CASCADE,
    position     integer NOT NULL DEFAULT 0,
    role         text NOT NULL DEFAULT 'primary'
        CHECK (role IN ('primary', 'featured', 'remixer', 'producer')),
    PRIMARY KEY (recording_id, artist_id, role)
);
CREATE INDEX recording_artists_artist_idx ON recording_artists (artist_id);
CREATE INDEX recording_artists_recording_pos_idx ON recording_artists (recording_id, position);

CREATE TABLE recording_genres (
    recording_id uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    genre_id     uuid NOT NULL REFERENCES genres (id) ON DELETE CASCADE,
    PRIMARY KEY (recording_id, genre_id)
);
CREATE INDEX recording_genres_genre_idx ON recording_genres (genre_id);

CREATE TABLE release_tracks (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    release_id   uuid NOT NULL REFERENCES releases (id) ON DELETE CASCADE,
    recording_id uuid NOT NULL REFERENCES recordings (id) ON DELETE RESTRICT,
    -- NULL = usar recordings.title. Se rellena solo si la edición usa otro
    -- título para la misma grabación.
    title        text,
    track_no     integer,
    track_total  integer,
    disc_no      integer,
    disc_total   integer,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX release_tracks_release_idx ON release_tracks (release_id);
CREATE INDEX release_tracks_recording_idx ON release_tracks (recording_id);
-- Deliberadamente NO es UNIQUE: hay ediciones reales con números repetidos.
-- El importador los detecta y los manda a review_queue.
CREATE INDEX release_tracks_position_idx ON release_tracks (release_id, disc_no, track_no);

-- Archivo físico, deduplicado por contenido. No pertenece a una edición:
-- el mismo archivo puede aparecer en un single y en un álbum.
CREATE TABLE track_files (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    sha256      text NOT NULL,
    bitrate     integer,
    sample_rate integer,
    channels    integer,
    vbr         boolean NOT NULL DEFAULT false,
    size_bytes  bigint NOT NULL,
    duration_ms integer,
    storage_key text NOT NULL,
    art_key     text,
    ingested_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX track_files_sha_uniq ON track_files (sha256);

-- Une una posición de edición con un archivo físico. Varias posiciones
-- (single + álbum) pueden compartir el mismo archivo sin duplicarlo en B2.
CREATE TABLE release_track_files (
    release_track_id uuid NOT NULL REFERENCES release_tracks (id) ON DELETE CASCADE,
    track_file_id    uuid NOT NULL REFERENCES track_files (id) ON DELETE RESTRICT,
    is_primary       boolean NOT NULL DEFAULT true,
    PRIMARY KEY (release_track_id, track_file_id)
);
CREATE INDEX release_track_files_file_idx ON release_track_files (track_file_id);
-- Un solo archivo preferido por posición. Los demás son versiones alternas.
CREATE UNIQUE INDEX release_track_files_primary_uniq
    ON release_track_files (release_track_id) WHERE is_primary;

-- Volcado crudo de la etiqueta. TOAST comprime el JSONB de forma transparente.
CREATE TABLE raw_tags (
    track_file_id uuid PRIMARY KEY REFERENCES track_files (id) ON DELETE CASCADE,
    data          jsonb NOT NULL
);

-- ---------------------------------------------------------------------------
-- Correcciones humanas
--
-- Cada nivel tiene sus overrides y ganan sobre cualquier re-scan.
-- ---------------------------------------------------------------------------

CREATE TABLE recording_overrides (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    recording_id uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    field        text NOT NULL,
    value        text NOT NULL,
    updated_by   uuid REFERENCES users (id) ON DELETE SET NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (recording_id, field)
);

CREATE TABLE release_overrides (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    release_id uuid NOT NULL REFERENCES releases (id) ON DELETE CASCADE,
    field      text NOT NULL,
    value      text NOT NULL,
    updated_by uuid REFERENCES users (id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (release_id, field)
);

CREATE TABLE release_track_overrides (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    release_track_id uuid NOT NULL REFERENCES release_tracks (id) ON DELETE CASCADE,
    field            text NOT NULL,
    value            text NOT NULL,
    updated_by       uuid REFERENCES users (id) ON DELETE SET NULL,
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (release_track_id, field)
);

CREATE TABLE artwork (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    release_id    uuid REFERENCES releases (id) ON DELETE CASCADE,
    source_sha256 text,
    width         integer,
    height        integer,
    variants      jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX artwork_release_idx ON artwork (release_id);
CREATE INDEX artwork_sha_idx ON artwork (source_sha256);

-- ---------------------------------------------------------------------------
-- Curaduría y datos por usuario
--
-- Todo lo que representa "una canción" apunta a recordings, no a una edición
-- concreta. Así un favorito o una playlist sobreviven al cambio de versión.
-- ---------------------------------------------------------------------------

CREATE TABLE playlists (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id    uuid REFERENCES users (id) ON DELETE SET NULL,
    title       text NOT NULL,
    description text,
    is_featured boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX playlists_owner_idx ON playlists (owner_id);

CREATE TABLE playlist_items (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    playlist_id  uuid NOT NULL REFERENCES playlists (id) ON DELETE CASCADE,
    recording_id uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    position     integer NOT NULL,
    added_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (playlist_id, position)
);
CREATE INDEX playlist_items_playlist_idx ON playlist_items (playlist_id);
CREATE INDEX playlist_items_recording_idx ON playlist_items (recording_id);

CREATE TABLE smart_playlists (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id   uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       text NOT NULL,
    rules      jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE favorites (
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    recording_id uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, recording_id)
);

CREATE TABLE play_history (
    id               bigserial PRIMARY KEY,
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    recording_id     uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    release_track_id uuid REFERENCES release_tracks (id) ON DELETE SET NULL,
    played_at        timestamptz NOT NULL DEFAULT now(),
    ms_played        integer NOT NULL DEFAULT 0
);
CREATE INDEX play_history_user_time_idx ON play_history (user_id, played_at DESC);
CREATE INDEX play_history_recording_idx ON play_history (recording_id);

CREATE TABLE playback_positions (
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    recording_id uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    position_ms  integer NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, recording_id)
);

-- ---------------------------------------------------------------------------
-- Operación de ingesta
-- ---------------------------------------------------------------------------

CREATE TABLE ingest_batches (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source      text NOT NULL DEFAULT 'cli',
    started_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    files_total integer NOT NULL DEFAULT 0,
    files_ok    integer NOT NULL DEFAULT 0,
    files_err   integer NOT NULL DEFAULT 0,
    bytes_total bigint NOT NULL DEFAULT 0
);

CREATE TABLE ingest_errors (
    id         bigserial PRIMARY KEY,
    batch_id   uuid REFERENCES ingest_batches (id) ON DELETE CASCADE,
    path       text,
    error      text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ingest_errors_batch_idx ON ingest_errors (batch_id);

CREATE TABLE review_queue (
    id            bigserial PRIMARY KEY,
    track_file_id uuid NOT NULL REFERENCES track_files (id) ON DELETE CASCADE,
    field         text NOT NULL,
    reason        text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    resolved_at   timestamptz
);
CREATE INDEX review_queue_open_idx ON review_queue (created_at) WHERE resolved_at IS NULL;

-- Emparejamiento de una pista de edición con una grabación existente.
-- "pending" = duración parecida pero no confirmada; "auto" = match seguro.
CREATE TABLE recording_candidates (
    id                     bigserial PRIMARY KEY,
    release_track_id       uuid NOT NULL REFERENCES release_tracks (id) ON DELETE CASCADE,
    candidate_recording_id uuid NOT NULL REFERENCES recordings (id) ON DELETE CASCADE,
    score                  real,
    duration_delta_ms      integer,
    status                 text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'accepted', 'rejected', 'auto')),
    created_at             timestamptz NOT NULL DEFAULT now(),
    resolved_at            timestamptz,
    resolved_by            uuid REFERENCES users (id) ON DELETE SET NULL,
    UNIQUE (release_track_id, candidate_recording_id)
);
CREATE INDEX recording_candidates_pending_idx ON recording_candidates (created_at)
    WHERE status = 'pending';

-- ---------------------------------------------------------------------------
-- Mantenimiento de updated_at y búsqueda
-- ---------------------------------------------------------------------------

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER users_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER artists_updated_at BEFORE UPDATE ON artists
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER releases_updated_at BEFORE UPDATE ON releases
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER recordings_updated_at BEFORE UPDATE ON recordings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER playlists_updated_at BEFORE UPDATE ON playlists
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- El vector de búsqueda se amplía en el worker con los artistas y la edición.
-- Este trigger cubre el caso mínimo (título y compositor).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION recordings_search_vector_update() RETURNS trigger AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('simple', unaccent(coalesce(NEW.title, ''))), 'A') ||
        setweight(to_tsvector('simple', unaccent(coalesce(NEW.composer, ''))), 'C');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER recordings_search_vector BEFORE INSERT OR UPDATE OF title, composer ON recordings
    FOR EACH ROW EXECUTE FUNCTION recordings_search_vector_update();

-- +goose Down

DROP TABLE IF EXISTS recording_candidates;
DROP TABLE IF EXISTS review_queue;
DROP TABLE IF EXISTS ingest_errors;
DROP TABLE IF EXISTS ingest_batches;
DROP TABLE IF EXISTS playback_positions;
DROP TABLE IF EXISTS play_history;
DROP TABLE IF EXISTS favorites;
DROP TABLE IF EXISTS smart_playlists;
DROP TABLE IF EXISTS playlist_items;
DROP TABLE IF EXISTS playlists;
DROP TABLE IF EXISTS artwork;
DROP TABLE IF EXISTS release_track_overrides;
DROP TABLE IF EXISTS release_overrides;
DROP TABLE IF EXISTS recording_overrides;
DROP TABLE IF EXISTS raw_tags;
DROP TABLE IF EXISTS release_track_files;
DROP TABLE IF EXISTS track_files;
DROP TABLE IF EXISTS release_tracks;
DROP TABLE IF EXISTS recording_genres;
DROP TABLE IF EXISTS recording_artists;
DROP TABLE IF EXISTS recordings;
DROP TABLE IF EXISTS releases;
DROP TABLE IF EXISTS genres;
DROP TABLE IF EXISTS labels;
DROP TABLE IF EXISTS artist_aliases;
DROP TABLE IF EXISTS artists;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;

DROP FUNCTION IF EXISTS recordings_search_vector_update();
DROP FUNCTION IF EXISTS set_updated_at();
