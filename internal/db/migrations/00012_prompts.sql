-- The question an entry answers, when the author recorded it in reply to
-- one of the app's prompts ("How did you meet Marie?").

-- +goose Up
ALTER TABLE entries ADD COLUMN prompt TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE entries DROP COLUMN prompt;
