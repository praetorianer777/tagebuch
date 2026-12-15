-- Full-text search over title, text, persons and places of every entry.
-- Triggers keep it in step, so no write path can forget it.

-- +goose Up
-- rowid is the entry id. remove_diacritics lets "jurgen" find "Jürgen".
CREATE VIRTUAL TABLE entries_fts USING fts5(title, text, persons, places,
    tokenize = 'unicode61 remove_diacritics 2');

CREATE VIEW entries_fts_source AS
SELECT e.id AS id, e.title AS title, e.text AS text,
       (SELECT group_concat(p.mention || ' ' || p.name, ' ') FROM entry_persons p WHERE p.entry_id = e.id) AS persons,
       (SELECT group_concat(l.name, ' ') FROM entry_places l WHERE l.entry_id = e.id) AS places
FROM entries e;

INSERT INTO entries_fts (rowid, title, text, persons, places)
SELECT id, title, text, coalesce(persons, ''), coalesce(places, '') FROM entries_fts_source;

-- +goose StatementBegin
CREATE TRIGGER entries_fts_insert AFTER INSERT ON entries BEGIN
    INSERT INTO entries_fts (rowid, title, text, persons, places) VALUES (new.id, new.title, new.text, '', '');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER entries_fts_update AFTER UPDATE OF title, text ON entries BEGIN
    DELETE FROM entries_fts WHERE rowid = new.id;
    INSERT INTO entries_fts (rowid, title, text, persons, places)
    SELECT id, title, text, coalesce(persons, ''), coalesce(places, '') FROM entries_fts_source WHERE id = new.id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER entries_fts_delete AFTER DELETE ON entries BEGIN
    DELETE FROM entries_fts WHERE rowid = old.id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER entries_fts_persons_insert AFTER INSERT ON entry_persons BEGIN
    DELETE FROM entries_fts WHERE rowid = new.entry_id;
    INSERT INTO entries_fts (rowid, title, text, persons, places)
    SELECT id, title, text, coalesce(persons, ''), coalesce(places, '') FROM entries_fts_source WHERE id = new.entry_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER entries_fts_persons_delete AFTER DELETE ON entry_persons BEGIN
    DELETE FROM entries_fts WHERE rowid = old.entry_id;
    INSERT INTO entries_fts (rowid, title, text, persons, places)
    SELECT id, title, text, coalesce(persons, ''), coalesce(places, '') FROM entries_fts_source WHERE id = old.entry_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER entries_fts_places_insert AFTER INSERT ON entry_places BEGIN
    DELETE FROM entries_fts WHERE rowid = new.entry_id;
    INSERT INTO entries_fts (rowid, title, text, persons, places)
    SELECT id, title, text, coalesce(persons, ''), coalesce(places, '') FROM entries_fts_source WHERE id = new.entry_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER entries_fts_places_delete AFTER DELETE ON entry_places BEGIN
    DELETE FROM entries_fts WHERE rowid = old.entry_id;
    INSERT INTO entries_fts (rowid, title, text, persons, places)
    SELECT id, title, text, coalesce(persons, ''), coalesce(places, '') FROM entries_fts_source WHERE id = old.entry_id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER entries_fts_places_delete;
DROP TRIGGER entries_fts_places_insert;
DROP TRIGGER entries_fts_persons_delete;
DROP TRIGGER entries_fts_persons_insert;
DROP TRIGGER entries_fts_delete;
DROP TRIGGER entries_fts_update;
DROP TRIGGER entries_fts_insert;
DROP VIEW entries_fts_source;
DROP TABLE entries_fts;
