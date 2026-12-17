-- +goose Up

-- Artistas seguidos por el usuario. La biblioteca muestra estos artistas.
CREATE TABLE artist_follows (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    artist_id  uuid NOT NULL REFERENCES artists (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, artist_id)
);

CREATE INDEX artist_follows_user_idx ON artist_follows (user_id, created_at DESC);

-- +goose Down

DROP INDEX IF EXISTS artist_follows_user_idx;
DROP TABLE IF EXISTS artist_follows;
