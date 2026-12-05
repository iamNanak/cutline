-- Events saved together with the state change they announce (see package doc).
CREATE TABLE outbox_events (
    seq          INTEGER PRIMARY KEY AUTOINCREMENT, -- publish order
    id           TEXT    NOT NULL UNIQUE,          -- consumers dedupe on this
    topic        TEXT    NOT NULL,
    key          TEXT    NOT NULL DEFAULT '',
    payload      BLOB    NOT NULL,
    created_at   TEXT    NOT NULL,
    published_at TEXT,
    attempts     INTEGER NOT NULL DEFAULT 0,
    last_error   TEXT,
    dead_at      TEXT                               -- parked after too many failures
);

CREATE INDEX outbox_events_pending ON outbox_events (seq) WHERE published_at IS NULL AND dead_at IS NULL;
