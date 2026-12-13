-- +goose Up
ALTER TABLE markets DROP CONSTRAINT IF EXISTS markets_name_unique;

CREATE UNIQUE INDEX markets_name_unique_active
    ON markets (name)
    WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS markets_name_unique_active;
ALTER TABLE markets ADD CONSTRAINT markets_name_unique UNIQUE (name);