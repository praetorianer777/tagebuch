-- +goose Up

-- An entry goes queued -> transcribed -> review -> confirmed; failed when
-- transcription or classification gave up, until it is retried.
CREATE TABLE entries (
    id               INTEGER PRIMARY KEY,
    -- Set by the phone so that an upload repeated after a lost response
    -- does not create the entry twice.
    client_id        TEXT UNIQUE,
    recorded_at      TEXT NOT NULL,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    status           TEXT NOT NULL
        CHECK (status IN ('queued', 'transcribed', 'review', 'confirmed', 'failed')),
    error            TEXT NOT NULL DEFAULT '',
    -- Relative to the journal directory.
    audio_path       TEXT NOT NULL,
    audio_mime       TEXT NOT NULL,
    duration_seconds REAL NOT NULL DEFAULT 0,
    transcript       TEXT NOT NULL DEFAULT '',
    title            TEXT NOT NULL DEFAULT '',
    text             TEXT NOT NULL DEFAULT '',
    mood             TEXT NOT NULL DEFAULT ''
        CHECK (mood IN ('', 'positive', 'negative', 'informative')),
    family           INTEGER NOT NULL DEFAULT 0 CHECK (family IN (0, 1)),
    -- What the model proposed, kept next to the confirmed values so that
    -- how often it had to be corrected can be measured later.
    suggested_mood   TEXT NOT NULL DEFAULT ''
        CHECK (suggested_mood IN ('', 'positive', 'negative', 'informative')),
    suggested_family INTEGER CHECK (suggested_family IN (0, 1)),
    confirmed_at     TEXT
) STRICT;

CREATE INDEX entries_status ON entries (status, recorded_at);
CREATE INDEX entries_recorded ON entries (recorded_at);

CREATE TABLE entry_persons (
    entry_id INTEGER NOT NULL REFERENCES entries (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    mention  TEXT NOT NULL,
    name     TEXT NOT NULL DEFAULT '',
    relation TEXT NOT NULL,
    PRIMARY KEY (entry_id, position)
) STRICT;

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;

-- +goose Down
DROP TABLE sessions;
DROP TABLE entry_persons;
DROP TABLE entries;
