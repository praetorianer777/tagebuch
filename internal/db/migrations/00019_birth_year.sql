-- The birth year of the GoTree person an account picked as itself, so the
-- timeline can tell how old the author was in a memory.

-- +goose Up
-- 0 while unknown: not picked yet, no birth date in GoTree, or picked
-- before this column existed and not looked up since.
ALTER TABLE users ADD COLUMN gotree_birth_year INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE users DROP COLUMN gotree_birth_year;
