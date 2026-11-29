-- +goose Up
CREATE TABLE deadlines (
    id       BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title    TEXT        NOT NULL,
    notes    TEXT        NOT NULL DEFAULT '',
    due_at   TIMESTAMPTZ NOT NULL,
    priority TEXT        NOT NULL DEFAULT 'medium'
             CHECK (priority IN ('low', 'medium', 'high')),
    done_at  TIMESTAMPTZ
);

CREATE INDEX deadlines_due_at_idx ON deadlines (due_at);

-- +goose Down
DROP TABLE deadlines;