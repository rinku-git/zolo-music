-- +goose Up

-- Foto de perfil opcional del usuario. Se guarda en B2 una única variante
-- cuadrada de 320 px bajo una clave inmutable que incluye el sha256.
ALTER TABLE users
    ADD COLUMN avatar_sha256     text,
    ADD COLUMN avatar_updated_at timestamptz;

-- +goose Down

ALTER TABLE users
    DROP COLUMN IF EXISTS avatar_updated_at,
    DROP COLUMN IF EXISTS avatar_sha256;
