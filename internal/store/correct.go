package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/praetorianer777/tagebuch/internal/kin"
)

// MaxPersonName is the longest name a person correction may give.
const MaxPersonName = 100

// PersonCorrection renames a person, or changes their relation, in all of
// an author's entries.
type PersonCorrection struct {
	// Name and Relation are the person as the people list shows them.
	Name        string `json:"name"`
	Relation    string `json:"relation"`
	NewName     string `json:"newName"`
	NewRelation string `json:"newRelation"`
}

// CorrectPerson applies a correction to every entry of the user naming
// the person, including those listed under a more general relation (a son
// also as child), and to what the app remembers about them, groups
// included. It returns the ids of the entries that changed. The suggestions stay as the model made them, so
// the correction counts like one made while reviewing.
func (s *Store) CorrectPerson(ctx context.Context, userID int64, c PersonCorrection) ([]int64, error) {
	c.Name = strings.Join(strings.Fields(c.Name), " ")
	c.NewName = strings.Join(strings.Fields(c.NewName), " ")
	switch {
	case c.Name == "" || c.NewName == "" || utf8.RuneCountInString(c.NewName) > MaxPersonName:
		return nil, invalid("person_name", map[string]any{"max": MaxPersonName},
			"name must be 1 to %d characters", MaxPersonName)
	case !kin.Valid(c.Relation):
		return nil, invalid("unknown_relation", map[string]any{"relation": c.Relation}, "unknown relation %q", c.Relation)
	case !kin.Valid(c.NewRelation):
		return nil, invalid("unknown_relation", map[string]any{"relation": c.NewRelation}, "unknown relation %q",
			c.NewRelation)
	}
	rels := kin.Covered(c.Relation)
	in := `(?` + strings.Repeat(",?", len(rels)-1) + `)`
	// The same grouping as Persons: the name if one was given, else the
	// mention.
	match := `lower(CASE WHEN name <> '' THEN name ELSE mention END) = lower(?) AND relation IN ` + in +
		` AND entry_id IN (SELECT id FROM entries WHERE user_id = ?)`
	args := []any{c.Name}
	for _, r := range rels {
		args = append(args, r)
	}
	args = append(args, userID)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `CREATE TEMP TABLE IF NOT EXISTS corrected (id INTEGER PRIMARY KEY)`); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM temp.corrected`); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO temp.corrected SELECT entry_id FROM entry_persons
		WHERE `+match, args...); err != nil {
		return nil, err
	}
	ids, err := correctedIDs(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.stamp()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE entry_persons SET name = ?, relation = ? WHERE ` + match,
			append([]any{c.NewName, c.NewRelation}, args...)},
		// GoTree sees the entries as edited, so a resend carries the
		// correction.
		{`UPDATE entries SET updated_at = ? WHERE id IN (SELECT id FROM temp.corrected)`, []any{now}},
		// Search indexes persons through triggers on insert and delete only.
		{`DELETE FROM entries_fts WHERE rowid IN (SELECT id FROM temp.corrected)`, nil},
		{`INSERT INTO entries_fts (rowid, title, text, persons, places)
			SELECT id, title, text, coalesce(persons, ''), coalesce(places, '') FROM entries_fts_source
			WHERE id IN (SELECT id FROM temp.corrected)`, nil},
		{`UPDATE person_memory SET name = ?, relation = ?, updated_at = ? WHERE user_id = ? AND relation IN ` + in +
			` AND (lower(name) = lower(?) OR (name = '' AND key = ?))`,
			append(append([]any{c.NewName, c.NewRelation, now, userID}, toAny(rels)...), c.Name, MemoryKey(c.Name))},
		{`INSERT INTO person_memory (user_id, key, name, relation, count, updated_at) VALUES (?, ?, ?, ?, 1, ?)
			ON CONFLICT (user_id, key) DO UPDATE SET name = excluded.name, relation = excluded.relation,
				updated_at = excluded.updated_at`,
			[]any{userID, MemoryKey(c.NewName), c.NewName, c.NewRelation, now}},
		{`DELETE FROM temp.corrected`, nil},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return nil, err
		}
	}
	if err := correctGroups(ctx, tx, userID, c, rels, now); err != nil {
		return nil, err
	}
	return ids, tx.Commit()
}

func correctedIDs(ctx context.Context, tx *sql.Tx) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM temp.corrected ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// correctGroups corrects the person among the remembered members of the
// user's groups, so a group mention does not bring the old name back.
func correctGroups(ctx context.Context, tx *sql.Tx, userID int64, c PersonCorrection, rels []string,
	now string,
) error {
	rows, err := tx.QueryContext(ctx, `SELECT key, members FROM person_groups WHERE user_id = ?`, userID)
	if err != nil {
		return err
	}
	changed := map[string]string{}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			rows.Close()
			return err
		}
		var members []GroupMember
		if err := json.Unmarshal([]byte(raw), &members); err != nil {
			rows.Close()
			return fmt.Errorf("group %q: %w", key, err)
		}
		hit := false
		for i, m := range members {
			if strings.EqualFold(m.Name, c.Name) && slices.Contains(rels, m.Relation) {
				members[i] = GroupMember{Name: c.NewName, Relation: c.NewRelation}
				hit = true
			}
		}
		if hit {
			b, err := json.Marshal(members)
			if err != nil {
				rows.Close()
				return err
			}
			changed[key] = string(b)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for key, members := range changed {
		if _, err := tx.ExecContext(ctx, `UPDATE person_groups SET members = ?, updated_at = ? WHERE user_id = ? AND key = ?`,
			members, now, userID, key); err != nil {
			return err
		}
	}
	return nil
}

func toAny(list []string) []any {
	out := make([]any, len(list))
	for i, v := range list {
		out[i] = v
	}
	return out
}
