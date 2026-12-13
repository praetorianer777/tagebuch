package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/praetorianer777/tagebuch/internal/kin"
)

// GroupMember is one of the people a group mention stands for. Name may be
// empty when the relation says who it is ("Oma und Opa").
type GroupMember struct {
	Name     string `json:"name"`
	Relation string `json:"relation"`
}

// GroupSplit says that a mention in an entry stands for several people:
// the owner split it, or the group memory expanded it.
type GroupSplit struct {
	Mention string        `json:"mention"`
	Members []GroupMember `json:"members"`
}

// PersonGroup is what an account confirmed a group mention stands for: the
// key is the mention, lowercased like a person memory key.
type PersonGroup struct {
	Key       string        `json:"key"`
	Members   []GroupMember `json:"members"`
	Count     int           `json:"count"`
	UpdatedAt string        `json:"updatedAt"`
}

func unknownGroup(key string) error {
	return NewError(ErrNotFound, "unknown_group", "no such remembered group", map[string]any{"key": key})
}

// cleanMembers normalises and checks the members of a group: each needs a
// name or a relation other than unknown, and the same name twice is kept
// once.
func cleanMembers(mention string, members []GroupMember) ([]GroupMember, error) {
	out := make([]GroupMember, 0, len(members))
	names := map[string]bool{}
	for i, m := range members {
		m.Name = strings.Join(strings.Fields(m.Name), " ")
		if m.Relation == "" {
			m.Relation = kin.Unknown
		}
		if !kin.Valid(m.Relation) {
			return nil, invalid("unknown_relation", map[string]any{"relation": m.Relation}, "unknown relation %q",
				m.Relation)
		}
		if m.Name == "" && m.Relation == kin.Unknown {
			return nil, invalid("group_member_empty", map[string]any{"mention": mention, "number": i + 1},
				"member %d of %q has neither name nor relation", i+1, mention)
		}
		if m.Name != "" {
			if names[MemoryKey(m.Name)] {
				continue
			}
			names[MemoryKey(m.Name)] = true
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil, invalid("group_empty", map[string]any{"mention": mention}, "%q has no members", mention)
	}
	return out, nil
}

// cleanSplits checks the splits of an entry edit; a later split of the same
// mention replaces an earlier one.
func cleanSplits(splits []GroupSplit) ([]GroupSplit, error) {
	out := make([]GroupSplit, 0, len(splits))
	index := map[string]int{}
	for _, g := range splits {
		g.Mention = strings.Join(strings.Fields(g.Mention), " ")
		if g.Mention == "" {
			return nil, invalid("group_mention_empty", nil, "a group needs the mention it splits")
		}
		members, err := cleanMembers(g.Mention, g.Members)
		if err != nil {
			return nil, err
		}
		g.Members = members
		if i, ok := index[MemoryKey(g.Mention)]; ok {
			out[i] = g
			continue
		}
		index[MemoryKey(g.Mention)] = len(out)
		out = append(out, g)
	}
	return out, nil
}

func scanMembers(raw string) ([]GroupMember, error) {
	var members []GroupMember
	err := json.Unmarshal([]byte(raw), &members)
	return members, err
}

// KnownGroups lists the user's group memory, ordered by key.
func (s *Store) KnownGroups(ctx context.Context, userID int64) ([]PersonGroup, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, members, count, updated_at FROM person_groups
		WHERE user_id = ? ORDER BY key`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []PersonGroup{}
	for rows.Next() {
		var g PersonGroup
		var raw string
		if err := rows.Scan(&g.Key, &raw, &g.Count, &g.UpdatedAt); err != nil {
			return nil, err
		}
		if g.Members, err = scanMembers(raw); err != nil {
			return nil, err
		}
		list = append(list, g)
	}
	return list, rows.Err()
}

// UpdateGroup replaces the members of a remembered group; its count stays.
func (s *Store) UpdateGroup(ctx context.Context, userID int64, key string, members []GroupMember) (PersonGroup,
	error) {
	key = MemoryKey(key)
	members, err := cleanMembers(key, members)
	if err != nil {
		return PersonGroup{}, err
	}
	raw, err := json.Marshal(members)
	if err != nil {
		return PersonGroup{}, err
	}
	g := PersonGroup{Key: key, Members: members, UpdatedAt: s.stamp()}
	err = s.db.QueryRowContext(ctx, `UPDATE person_groups SET members = ?, updated_at = ?
		WHERE user_id = ? AND key = ? RETURNING count`, string(raw), g.UpdatedAt, userID, key).Scan(&g.Count)
	if errors.Is(err, sql.ErrNoRows) {
		return PersonGroup{}, unknownGroup(key)
	}
	return g, err
}

// ForgetGroup removes one key from the user's group memory.
func (s *Store) ForgetGroup(ctx context.Context, userID int64, key string) error {
	err := s.exec(ctx, `DELETE FROM person_groups WHERE user_id = ? AND key = ?`, userID, MemoryKey(key))
	if errors.Is(err, ErrNotFound) {
		return unknownGroup(key)
	}
	return err
}

// rememberGroups stores the confirmed splits of an entry in the group
// memory.
func rememberGroups(ctx context.Context, tx *sql.Tx, userID int64, splits []GroupSplit, now string) error {
	if userID == 0 {
		return nil
	}
	for _, g := range splits {
		raw, err := json.Marshal(g.Members)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO person_groups (user_id, key, members, count, updated_at) VALUES (?, ?, ?, 1, ?)
			ON CONFLICT (user_id, key) DO UPDATE SET
				members = excluded.members, count = count + 1, updated_at = excluded.updated_at`,
			userID, MemoryKey(g.Mention), string(raw), now); err != nil {
			return err
		}
	}
	return nil
}

// expandGroups replaces each person whose mention the user confirmed as a
// group by the group's members. The members keep the mention, so the entry
// still lists how they were named in it, and carry it as Group. A member
// whose name another person of the entry already has is left out. It
// returns the groups it used, so that confirming the entry counts them.
func expandGroups(ctx context.Context, tx *sql.Tx, userID int64, persons []Person) ([]Person, []GroupSplit, error) {
	if userID == 0 || len(persons) == 0 {
		return persons, nil, nil
	}
	found := make([][]GroupMember, len(persons))
	var used []GroupSplit
	usedKeys := map[string]bool{}
	for i, p := range persons {
		key := MemoryKey(p.Mention)
		if key == "" || p.Group != "" {
			continue
		}
		var raw string
		err := tx.QueryRowContext(ctx, `SELECT members FROM person_groups WHERE user_id = ? AND key = ?`,
			userID, key).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if found[i], err = scanMembers(raw); err != nil {
			return nil, nil, err
		}
		if !usedKeys[key] {
			usedKeys[key] = true
			used = append(used, GroupSplit{Mention: p.Mention, Members: found[i]})
		}
	}
	if used == nil {
		return persons, nil, nil
	}
	names := map[string]bool{}
	for i, p := range persons {
		if found[i] == nil && p.Name != "" {
			names[MemoryKey(p.Name)] = true
		}
	}
	out := make([]Person, 0, len(persons))
	for i, p := range persons {
		if found[i] == nil {
			out = append(out, p)
			continue
		}
		for _, m := range found[i] {
			if m.Name != "" {
				if names[MemoryKey(m.Name)] {
					continue
				}
				names[MemoryKey(m.Name)] = true
			}
			out = append(out, Person{Mention: p.Mention, Name: m.Name, Relation: m.Relation, Group: p.Mention})
		}
	}
	return out, used, nil
}
