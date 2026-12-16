-- Pattern hints an account dismissed, by their key; "kind:<kind>" turns a
-- whole kind off.

-- +goose Up
CREATE TABLE dismissed_patterns (
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key          TEXT NOT NULL CHECK (key <> ''),
    dismissed_at TEXT NOT NULL,
    PRIMARY KEY (user_id, key)
) STRICT;

-- +goose Down
DROP TABLE dismissed_patterns;
