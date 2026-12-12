-- The persons the model proposed, so that corrections to them can be counted
-- like those to mood or places, and what each account confirmed about the
-- people it mentions, so the next entry is pre-filled with it.

-- +goose Up
-- JSON array of {mention, name, relation} as the model and the kinship word
-- list proposed them, before the person memory was applied; NULL for entries
-- classified before.
ALTER TABLE entries ADD COLUMN suggested_persons TEXT
    CHECK (suggested_persons IS NULL OR json_type(suggested_persons) = 'array');

-- key is a lowercased mention ("oma gertrud") or name ("greta"); the latest
-- confirmation wins, count says how many confirmed entries taught it.
CREATE TABLE person_memory (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        TEXT NOT NULL CHECK (key <> ''),
    name       TEXT NOT NULL DEFAULT '',
    relation   TEXT NOT NULL,
    count      INTEGER NOT NULL DEFAULT 1,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (user_id, key)
) STRICT;

-- +goose Down
DROP TABLE person_memory;
ALTER TABLE entries DROP COLUMN suggested_persons;
