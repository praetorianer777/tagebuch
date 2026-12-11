-- +goose Up

CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK (username <> ''),
    display_name  TEXT NOT NULL CHECK (display_name <> ''),
    password_hash TEXT NOT NULL,
    is_admin      INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1)),
    created_at    TEXT NOT NULL
) STRICT;

-- Entries from before accounts existed have no owner; the server gives
-- them to the first admin when it creates that account.
ALTER TABLE entries ADD COLUMN user_id INTEGER REFERENCES users (id) ON DELETE CASCADE;
-- Shared entries are visible to every account once confirmed; all others
-- only to their owner, admins included.
ALTER TABLE entries ADD COLUMN shared INTEGER NOT NULL DEFAULT 0 CHECK (shared IN (0, 1));
CREATE INDEX entries_user ON entries (user_id, recorded_at);
CREATE INDEX entries_shared ON entries (shared, status, recorded_at);

-- Sessions now belong to an account; logins from before have none and
-- are dropped.
DROP TABLE sessions;
CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;
CREATE INDEX sessions_user ON sessions (user_id);

-- +goose Down
DROP TABLE sessions;
CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;
DROP INDEX entries_shared;
DROP INDEX entries_user;
ALTER TABLE entries DROP COLUMN shared;
ALTER TABLE entries DROP COLUMN user_id;
DROP TABLE users;
