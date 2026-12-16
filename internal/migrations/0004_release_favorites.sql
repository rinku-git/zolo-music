-- +goose Up

-- Ediciones guardadas en la biblioteca del usuario. Es independiente de
-- `favorites`, que guarda grabaciones sueltas.
CREATE TABLE release_favorites (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    release_id uuid NOT NULL REFERENCES releases (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, release_id)
);

CREATE INDEX release_favorites_user_idx ON release_favorites (user_id, created_at DESC);

-- +goose Down

DROP INDEX IF EXISTS release_favorites_user_idx;
DROP TABLE IF EXISTS release_favorites;
