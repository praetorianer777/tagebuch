-- Whether an entry is a diary entry or a memory, the period a memory is
-- about, the places it names and its topics. As for mood and family, the
-- model's proposal is kept next to the values the user confirmed, so that
-- how often it had to be corrected can be measured later.

-- +goose Up
ALTER TABLE entries ADD COLUMN kind TEXT NOT NULL DEFAULT 'diary' CHECK (kind IN ('diary', 'memory'));
-- A GEDCOM date ("ABT 1940", "BET 1960 AND 1969"); empty for diary entries
-- and memories without a known time.
ALTER TABLE entries ADD COLUMN period TEXT NOT NULL DEFAULT '';
-- Empty for entries classified before the model was asked for these.
ALTER TABLE entries ADD COLUMN suggested_kind TEXT NOT NULL DEFAULT ''
    CHECK (suggested_kind IN ('', 'diary', 'memory'));
ALTER TABLE entries ADD COLUMN suggested_period TEXT NOT NULL DEFAULT '';
-- JSON arrays of strings; NULL for entries classified before.
ALTER TABLE entries ADD COLUMN suggested_places TEXT
    CHECK (suggested_places IS NULL OR json_type(suggested_places) = 'array');
ALTER TABLE entries ADD COLUMN suggested_topics TEXT
    CHECK (suggested_topics IS NULL OR json_type(suggested_topics) = 'array');

CREATE TABLE entry_places (
    entry_id INTEGER NOT NULL REFERENCES entries (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    name     TEXT NOT NULL CHECK (name <> ''),
    PRIMARY KEY (entry_id, position)
) STRICT;

CREATE TABLE entry_topics (
    entry_id INTEGER NOT NULL REFERENCES entries (id) ON DELETE CASCADE,
    topic    TEXT NOT NULL,
    PRIMARY KEY (entry_id, topic)
) STRICT;
CREATE INDEX entry_topics_topic ON entry_topics (topic);

-- +goose Down
DROP TABLE entry_topics;
DROP TABLE entry_places;
ALTER TABLE entries DROP COLUMN suggested_topics;
ALTER TABLE entries DROP COLUMN suggested_places;
ALTER TABLE entries DROP COLUMN suggested_period;
ALTER TABLE entries DROP COLUMN suggested_kind;
ALTER TABLE entries DROP COLUMN period;
ALTER TABLE entries DROP COLUMN kind;
