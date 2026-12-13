-- Mentions of several people at once ("die Kinder", "Oma und Opa"): what an
-- account confirmed they stand for, and which persons of an entry were
-- expanded from such a mention.

-- +goose Up
-- key is a lowercased mention, as in person_memory; members is a JSON array
-- of {name, relation} in the order the account gave them. The latest
-- confirmation wins, count says how many confirmed entries taught it.
CREATE TABLE person_groups (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        TEXT NOT NULL CHECK (key <> ''),
    members    TEXT NOT NULL CHECK (json_type(members) = 'array'),
    count      INTEGER NOT NULL DEFAULT 1,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (user_id, key)
) STRICT;

-- The mention a person was expanded from, as written in the entry; empty
-- for persons mentioned on their own.
ALTER TABLE entry_persons ADD COLUMN group_mention TEXT NOT NULL DEFAULT '';

-- JSON array of {mention, members} the owner split or the group memory
-- expanded while the entry is in review; Confirm learns and clears them.
ALTER TABLE entries ADD COLUMN pending_groups TEXT
    CHECK (pending_groups IS NULL OR json_type(pending_groups) = 'array');

-- +goose Down
ALTER TABLE entries DROP COLUMN pending_groups;
ALTER TABLE entry_persons DROP COLUMN group_mention;
DROP TABLE person_groups;
