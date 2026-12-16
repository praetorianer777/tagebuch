-- Questions one account asks another ("Wie habt ihr euch kennengelernt?").
-- The recipient answers by recording; the entry points back to the
-- question, and deleting the question keeps the entry and its prompt.

-- +goose Up
CREATE TABLE questions (
    id           INTEGER PRIMARY KEY,
    from_user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    to_user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    text         TEXT NOT NULL CHECK (text <> ''),
    created_at   TEXT NOT NULL,
    declined_at  TEXT
) STRICT;
CREATE INDEX questions_to ON questions (to_user_id);
CREATE INDEX questions_from ON questions (from_user_id);
ALTER TABLE entries ADD COLUMN question_id INTEGER REFERENCES questions (id) ON DELETE SET NULL;
CREATE INDEX entries_question ON entries (question_id);

-- +goose Down
DROP INDEX entries_question;
ALTER TABLE entries DROP COLUMN question_id;
DROP TABLE questions;
