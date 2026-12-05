-- +goose Up
-- App-wide settings (not per device), e.g. {"light_alerts": true}.
CREATE TABLE settings (
    key   TEXT  PRIMARY KEY,
    value JSONB NOT NULL
);
INSERT INTO settings (key, value) VALUES ('light_alerts', 'true');

-- The deadline alert currently showing on a lamp (at most one per lamp).
-- prev  = how the lamp was BEFORE the alert, to put it back afterwards
-- shown = the colour we set, to notice if you changed the lamp by hand meanwhile
CREATE TABLE light_alerts (
    device_id   BIGINT PRIMARY KEY REFERENCES devices (id) ON DELETE CASCADE,
    deadline_id BIGINT NOT NULL,
    stage       TEXT   NOT NULL CHECK (stage IN ('amber', 'red')),
    prev        JSONB  NOT NULL,
    shown       JSONB  NOT NULL
);

-- +goose Down
DROP TABLE light_alerts;
DROP TABLE settings;