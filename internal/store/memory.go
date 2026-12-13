package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/praetorianer777/tagebuch/internal/kin"
)

// KnownPerson is what an account confirmed about someone it mentions: the
// key is a mention or a name, lowercased, and maps to the name and relation
// the latest confirmed entry gave.
type KnownPerson struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Relation  string `json:"relation"`
	Count     int    `json:"count"`
	UpdatedAt string `json:"updatedAt"`
}

// MemoryKey normalises a mention or name to a person memory key: lower
// case, surrounding and repeated spaces dropped.
func MemoryKey(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// KnownPersons lists the user's person memory, ordered by key.
func (s *Store) KnownPersons(ctx context.Context, userID int64) ([]KnownPerson, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, name, relation, count, updated_at FROM person_memory
		WHERE user_id = ? ORDER BY key`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []KnownPerson{}
	for rows.Next() {
		var p KnownPerson
		if err := rows.Scan(&p.Key, &p.Name, &p.Relation, &p.Count, &p.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// ForgetPerson removes one key from the user's person memory.
func (s *Store) ForgetPerson(ctx context.Context, userID int64, key string) error {
	err := s.exec(ctx, `DELETE FROM person_memory WHERE user_id = ? AND key = ?`, userID, MemoryKey(key))
	if errors.Is(err, ErrNotFound) {
		return NewError(ErrNotFound, "unknown_person_memory", "no such remembered person",
			map[string]any{"key": key})
	}
	return err
}

// remember stores the confirmed persons of an entry under their mention
// and, if they have one, their name. Persons left at the unknown relation
// teach nothing and are skipped, so they cannot overwrite a known relation.
// An empty name keeps a name remembered before. Persons expanded from a
// group mention are stored under their name only: the mention stands for
// the whole group. Named members of the confirmed splits are stored too,
// each key at most once per entry.
func remember(ctx context.Context, tx *sql.Tx, userID int64, persons []Person, splits []GroupSplit,
	now string) error {
	if userID == 0 {
		return nil
	}
	all := append([]Person(nil), persons...)
	for _, g := range splits {
		for _, m := range g.Members {
			if m.Name != "" {
				all = append(all, Person{Name: m.Name, Relation: m.Relation, Group: g.Mention})
			}
		}
	}
	seen := map[string]bool{}
	for _, p := range all {
		if p.Relation == kin.Unknown || !kin.Valid(p.Relation) {
			continue
		}
		keys := []string{MemoryKey(p.Mention), MemoryKey(p.Name)}
		if p.Group != "" {
			keys = keys[1:]
		}
		for _, key := range keys {
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO person_memory (user_id, key, name, relation, count, updated_at)
				VALUES (?, ?, ?, ?, 1, ?)
				ON CONFLICT (user_id, key) DO UPDATE SET
					name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE name END,
					relation = excluded.relation, count = count + 1, updated_at = excluded.updated_at`,
				userID, key, p.Name, p.Relation, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// applyMemory returns the persons with what the user confirmed about them
// before: a remembered relation replaces the kinship word list's guess, and
// a remembered name fills an empty one. The mention is looked up first,
// then the name.
func applyMemory(ctx context.Context, tx *sql.Tx, userID int64, persons []Person) ([]Person, error) {
	out := make([]Person, len(persons))
	copy(out, persons)
	if userID == 0 || len(persons) == 0 {
		return out, nil
	}
	lookup := func(key string) (KnownPerson, bool, error) {
		var p KnownPerson
		if key == "" {
			return p, false, nil
		}
		err := tx.QueryRowContext(ctx, `SELECT name, relation FROM person_memory WHERE user_id = ? AND key = ?`,
			userID, key).Scan(&p.Name, &p.Relation)
		if errors.Is(err, sql.ErrNoRows) {
			return p, false, nil
		}
		return p, err == nil, err
	}
	for i := range out {
		p := &out[i]
		if p.Group != "" {
			continue
		}
		known, ok, err := lookup(MemoryKey(p.Mention))
		if err == nil && !ok {
			known, ok, err = lookup(MemoryKey(p.Name))
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if kin.Valid(known.Relation) {
			p.Relation = known.Relation
		}
		if p.Name == "" {
			p.Name = known.Name
		}
	}
	return out, nil
}
