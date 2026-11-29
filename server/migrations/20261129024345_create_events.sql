-- +goose Up
CREATE TABLE events (
    id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title     TEXT        NOT NULL,
    notes     TEXT        NOT NULL DEFAULT '',
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at   TIMESTAMPTZ NOT NULL,
    all_day   BOOLEAN     NOT NULL DEFAULT false,
    color     TEXT        NOT NULL DEFAULT '',
    CHECK (ends_at >= starts_at)
);

CREATE INDEX events_starts_at_idx ON events (starts_at);

-- +goose Down
DROP TABLE events;