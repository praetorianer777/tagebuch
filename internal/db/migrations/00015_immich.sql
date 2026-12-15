-- Photos from Immich linked to entries. Each account reads its own Immich
-- library with its own API key; photos stay in Immich, the entry keeps
-- their ids.

-- +goose Up
ALTER TABLE users ADD COLUMN immich_key TEXT NOT NULL DEFAULT '';

CREATE TABLE entry_photos (
    entry_id INTEGER NOT NULL REFERENCES entries (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    asset_id TEXT NOT NULL CHECK (asset_id <> ''),
    PRIMARY KEY (entry_id, asset_id)
) STRICT;

-- +goose Down
DROP TABLE entry_photos;
ALTER TABLE users DROP COLUMN immich_key;
