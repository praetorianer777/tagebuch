-- A short summary of each week's confirmed entries, written by the
-- language model in the background.

-- +goose Up
-- week is the Monday the week starts on, in the server's time zone.
-- pending reviews wait for the worker; failed ones keep the reason.
CREATE TABLE weekly_reviews (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    week       TEXT NOT NULL CHECK (week GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    status     TEXT NOT NULL CHECK (status IN ('pending', 'done', 'failed')),
    text       TEXT NOT NULL DEFAULT '',
    entries    INTEGER NOT NULL DEFAULT 0,
    error      TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    PRIMARY KEY (user_id, week)
) STRICT;

CREATE INDEX weekly_reviews_pending ON weekly_reviews (status) WHERE status = 'pending';

-- +goose Down
DROP TABLE weekly_reviews;
