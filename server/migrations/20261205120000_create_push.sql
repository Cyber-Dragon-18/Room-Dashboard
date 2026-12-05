-- +goose Up
-- One row per browser that allowed notifications (tablet, phone, PC…).
-- endpoint + keys come from the browser's PushSubscription; prefs = which kinds it wants.
CREATE TABLE push_subscriptions (
    id         BIGSERIAL   PRIMARY KEY,
    endpoint   TEXT        NOT NULL UNIQUE,
    p256dh     TEXT        NOT NULL,
    auth       TEXT        NOT NULL,
    device     TEXT        NOT NULL DEFAULT '',  -- token name: "tablet", "phone"…
    prefs      JSONB       NOT NULL DEFAULT '{"deadlines": true, "events": true, "morning": true}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Remembers what was already sent, so a restart never sends the same reminder twice.
-- stage says which reminder: "24h@<due unix>", "1h@<due unix>", "15m@<start unix>", "2026-12-05"…
CREATE TABLE notifications_sent (
    kind    TEXT        NOT NULL,  -- "deadline", "event", "morning"
    ref_id  BIGINT      NOT NULL,  -- deadline/event id (0 for the morning summary)
    stage   TEXT        NOT NULL,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (kind, ref_id, stage)
);

-- +goose Down
DROP TABLE notifications_sent;
DROP TABLE push_subscriptions;