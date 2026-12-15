-- recorded_at becomes the day the entry is about and can be edited;
-- spoken_at keeps when it was recorded, which words such as "yesterday"
-- in the text refer to.

-- +goose Up
ALTER TABLE entries ADD COLUMN spoken_at TEXT NOT NULL DEFAULT '';
UPDATE entries SET spoken_at = recorded_at;

-- +goose Down
ALTER TABLE entries DROP COLUMN spoken_at;
