-- The hand-over of family entries to GoTree (docs/gotree-bridge.md): which
-- GoTree person each account is, which persons it picked for its mentions,
-- and what was sent for each entry.

-- +goose Up
-- The GoTree person the account owner is, and that person's name as GoTree
-- gave it when picked; NULL when the account has not picked anyone.
ALTER TABLE users ADD COLUMN gotree_person_id INTEGER;
ALTER TABLE users ADD COLUMN gotree_person_name TEXT NOT NULL DEFAULT '';

-- key is gotree.ChoiceKey of a mention ("greta|daughter", "|grandfather");
-- the latest send wins.
CREATE TABLE gotree_choices (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        TEXT NOT NULL CHECK (key <> ''),
    person_id  INTEGER NOT NULL CHECK (person_id > 0),
    updated_at TEXT NOT NULL,
    PRIMARY KEY (user_id, key)
) STRICT;

-- One row per entry sent. The story stays in GoTree when the entry is
-- deleted here, so the row may go with it.
CREATE TABLE gotree_stories (
    entry_id          INTEGER PRIMARY KEY REFERENCES entries (id) ON DELETE CASCADE,
    story_id          INTEGER NOT NULL,
    -- NULL until the recording is in GoTree.
    media_id          INTEGER,
    -- sent; pending when the story went over but the recording not (yet);
    -- too_large when GoTree refused it for its size; missing when the file
    -- is gone here.
    audio             TEXT NOT NULL CHECK (audio IN ('sent', 'pending', 'too_large', 'missing')),
    sent_at           TEXT NOT NULL,
    -- The story's updatedAt in GoTree after the send, to notice edits there.
    remote_updated_at TEXT NOT NULL,
    -- The entry's updated_at that was sent, to notice edits here.
    entry_updated_at  TEXT NOT NULL,
    -- JSON array of the GoTree person ids Tagebuch linked; links added in
    -- GoTree are not among them and survive the next send.
    person_ids        TEXT NOT NULL CHECK (json_type(person_ids) = 'array'),
    -- JSON object of what the author picked per mention at the last send,
    -- by gotree.ChoiceKey, 0 for left out; the next preview starts from it.
    picks             TEXT NOT NULL DEFAULT '{}' CHECK (json_type(picks) = 'object')
) STRICT;

-- +goose Down
DROP TABLE gotree_stories;
DROP TABLE gotree_choices;
ALTER TABLE users DROP COLUMN gotree_person_name;
ALTER TABLE users DROP COLUMN gotree_person_id;
