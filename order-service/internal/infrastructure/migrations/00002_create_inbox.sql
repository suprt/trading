-- +goose Up
CREATE TABLE inbox_events (
                              event_id     UUID PRIMARY KEY,
                              event_type   TEXT NOT NULL,
                              processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE inbox_events;