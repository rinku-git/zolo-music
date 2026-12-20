-- +goose Up

-- pg_stat_statements es opcional: en PostgreSQL gestionado puede no estar
-- allowlisted o requerir superusuario. Si falla, la migración continúa.
-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE 'CREATE EXTENSION IF NOT EXISTS pg_stat_statements';
EXCEPTION WHEN OTHERS THEN
    RAISE NOTICE 'pg_stat_statements no disponible: %', SQLERRM;
END;
$$;
-- +goose StatementEnd

-- Índices de apoyo para los listados y agregados más calientes.
CREATE INDEX IF NOT EXISTS release_tracks_release_recording_idx
    ON release_tracks (release_id, recording_id);
CREATE INDEX IF NOT EXISTS release_tracks_recording_release_idx
    ON release_tracks (recording_id, release_id);
CREATE INDEX IF NOT EXISTS release_track_files_file_idx
    ON release_track_files (track_file_id, release_track_id);

CREATE INDEX IF NOT EXISTS releases_album_artist_created_idx
    ON releases (album_artist_id, created_at DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS recordings_genre_updated_idx
    ON recordings (genre_id, updated_at DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS recording_artists_artist_role_idx
    ON recording_artists (artist_id, role, recording_id);
CREATE INDEX IF NOT EXISTS recording_genres_genre_recording_idx
    ON recording_genres (genre_id, recording_id);

CREATE INDEX IF NOT EXISTS favorites_user_created_idx
    ON favorites (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS playlists_owner_updated_idx
    ON playlists (owner_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS sessions_user_created_idx
    ON sessions (user_id, created_at DESC);

-- La búsqueda ya tiene índices trigram y GIN creados en 0001/0002; aquí solo
-- se añaden los índices de apoyo que faltaban.

-- +goose Down

DROP INDEX IF EXISTS sessions_user_created_idx;
DROP INDEX IF EXISTS playlists_owner_updated_idx;
DROP INDEX IF EXISTS favorites_user_created_idx;
DROP INDEX IF EXISTS recording_genres_genre_recording_idx;
DROP INDEX IF EXISTS recording_artists_artist_role_idx;
DROP INDEX IF EXISTS recordings_genre_updated_idx;
DROP INDEX IF EXISTS releases_album_artist_created_idx;
DROP INDEX IF EXISTS release_track_files_file_idx;
DROP INDEX IF EXISTS release_tracks_recording_release_idx;
DROP INDEX IF EXISTS release_tracks_release_recording_idx;
