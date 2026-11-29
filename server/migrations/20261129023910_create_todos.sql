-- +goose Up
CREATE TABLE todos (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title      TEXT        NOT NULL,
    notes      TEXT        NOT NULL DEFAULT '',
    day        DATE,                          -- NULL = "Someday" (no day yet)
    done_at    TIMESTAMPTZ,                   -- NULL = not done
    position   INTEGER     NOT NULL DEFAULT 0, -- order inside a day column
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The board always asks "which to-dos are on these days?", so index the day
CREATE INDEX todos_day_idx ON todos (day);

-- +goose Down
DROP TABLE todos;