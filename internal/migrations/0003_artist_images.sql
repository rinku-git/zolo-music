-- +goose Up

-- Imagen propia del artista, subida manualmente desde el panel. Se guarda en
-- B2 como dos variantes cuadradas (320 y 1080 px) bajo una clave inmutable que
-- incluye el sha256, de modo que se puede cachear para siempre.
--
-- `image_variants` es {"thumb": "<clave>", "full": "<clave>"}. La precedencia es
-- manual > carátula de edición; nunca se rellena desde terceros.
ALTER TABLE artists
    ADD COLUMN image_sha256     text,
    ADD COLUMN image_variants   jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN image_updated_at timestamptz;

CREATE INDEX artists_missing_image_idx ON artists (id) WHERE image_sha256 IS NULL;

-- +goose Down

DROP INDEX IF EXISTS artists_missing_image_idx;
ALTER TABLE artists
    DROP COLUMN IF EXISTS image_updated_at,
    DROP COLUMN IF EXISTS image_variants,
    DROP COLUMN IF EXISTS image_sha256;
