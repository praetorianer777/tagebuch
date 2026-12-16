package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Recording states of an entry sent to GoTree.
const (
	AudioSent     = "sent"
	AudioPending  = "pending"
	AudioTooLarge = "too_large"
	AudioMissing  = "missing"
)

// GoTreeSent is what an entry's owner sees about its hand-over to GoTree.
type GoTreeSent struct {
	StoryID int64  `json:"storyId"`
	SentAt  string `json:"sentAt"`
	// Changed is set when the entry was edited after it was sent.
	Changed bool `json:"changed"`
	// Audio is AudioSent, AudioPending, AudioTooLarge or AudioMissing.
	Audio string `json:"audio"`
}

// GoTreeState is everything Tagebuch keeps about an entry sent to GoTree.
type GoTreeState struct {
	EntryID         int64
	StoryID         int64
	MediaID         int64
	Audio           string
	SentAt          string
	RemoteUpdatedAt string
	EntryUpdatedAt  string
	// PersonIDs are the GoTree persons Tagebuch linked the story to.
	PersonIDs []int64
	// Picks are the author's picks per mention key at the last send, 0
	// for a mention left out.
	Picks map[string]int64
}

// GoTreePerson is the GoTree person an account owner picked as themselves.
type GoTreePerson struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// BirthYear is 0 when GoTree has no birth date for them.
	BirthYear int `json:"birthYear,omitempty"`
}

// GoTreePerson returns the account's GoTree person; ID is 0 if there is
// none.
func (s *Store) GoTreePerson(ctx context.Context, userID int64) (GoTreePerson, error) {
	var p GoTreePerson
	var id sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT gotree_person_id, gotree_person_name, gotree_birth_year FROM users
		WHERE id = ?`, userID).Scan(&id, &p.Name, &p.BirthYear)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	p.ID = id.Int64
	if !id.Valid {
		p.Name, p.BirthYear = "", 0
	}
	return p, err
}

// SetGoTreePerson links the account to a GoTree person; ID 0 removes the
// link.
func (s *Store) SetGoTreePerson(ctx context.Context, userID int64, p GoTreePerson) error {
	var id any
	if p.ID > 0 {
		id = p.ID
	} else {
		p.Name, p.BirthYear = "", 0
	}
	return s.exec(ctx, `UPDATE users SET gotree_person_id = ?, gotree_person_name = ?, gotree_birth_year = ?
		WHERE id = ?`, id, p.Name, p.BirthYear, userID)
}

// GoTreeChoices returns the GoTree persons the account picked, by choice
// key.
func (s *Store) GoTreeChoices(ctx context.Context, userID int64) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, person_id FROM gotree_choices WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var key string
		var id int64
		if err := rows.Scan(&key, &id); err != nil {
			return nil, err
		}
		out[key] = id
	}
	return out, rows.Err()
}

// SaveGoTreeChoices remembers the account's picks; an id of 0 forgets the
// key.
func (s *Store) SaveGoTreeChoices(ctx context.Context, userID int64, choices map[string]int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.stamp()
	for key, id := range choices {
		if key == "" {
			continue
		}
		if id <= 0 {
			_, err = tx.ExecContext(ctx, `DELETE FROM gotree_choices WHERE user_id = ? AND key = ?`, userID, key)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO gotree_choices (user_id, key, person_id, updated_at)
				VALUES (?, ?, ?, ?)
				ON CONFLICT (user_id, key) DO UPDATE SET person_id = excluded.person_id,
					updated_at = excluded.updated_at`, userID, key, id, now)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GoTreeState returns what was sent for an entry, or ErrNotFound if it
// never was.
func (s *Store) GoTreeState(ctx context.Context, entryID int64) (GoTreeState, error) {
	var st GoTreeState
	var media sql.NullInt64
	var persons, picks string
	err := s.db.QueryRowContext(ctx, `SELECT entry_id, story_id, media_id, audio, sent_at, remote_updated_at,
		entry_updated_at, person_ids, picks FROM gotree_stories WHERE entry_id = ?`, entryID).
		Scan(&st.EntryID, &st.StoryID, &media, &st.Audio, &st.SentAt, &st.RemoteUpdatedAt, &st.EntryUpdatedAt,
			&persons, &picks)
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNotFound
	}
	if err != nil {
		return st, err
	}
	st.MediaID = media.Int64
	if err := json.Unmarshal([]byte(picks), &st.Picks); err != nil {
		return st, err
	}
	return st, json.Unmarshal([]byte(persons), &st.PersonIDs)
}

// SaveGoTreeState stores what was sent for an entry, replacing what was
// stored before.
func (s *Store) SaveGoTreeState(ctx context.Context, st GoTreeState) error {
	if st.PersonIDs == nil {
		st.PersonIDs = []int64{}
	}
	persons, err := json.Marshal(st.PersonIDs)
	if err != nil {
		return err
	}
	if st.Picks == nil {
		st.Picks = map[string]int64{}
	}
	picks, err := json.Marshal(st.Picks)
	if err != nil {
		return err
	}
	var media any
	if st.MediaID > 0 {
		media = st.MediaID
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO gotree_stories (entry_id, story_id, media_id, audio, sent_at,
			remote_updated_at, entry_updated_at, person_ids, picks)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (entry_id) DO UPDATE SET story_id = excluded.story_id, media_id = excluded.media_id,
			audio = excluded.audio, sent_at = excluded.sent_at, remote_updated_at = excluded.remote_updated_at,
			entry_updated_at = excluded.entry_updated_at, person_ids = excluded.person_ids, picks = excluded.picks`,
		st.EntryID, st.StoryID, media, st.Audio, st.SentAt, st.RemoteUpdatedAt, st.EntryUpdatedAt, string(persons),
		string(picks))
	return err
}

// EnsureSetting stores value under name unless a value is stored already,
// and returns the stored one, so concurrent callers agree on it.
func (s *Store) EnsureSetting(ctx context.Context, name, value string) (string, error) {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO settings (name, value) VALUES (?, ?)
		ON CONFLICT (name) DO NOTHING`, name, value); err != nil {
		return "", err
	}
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE name = ?`, name).Scan(&v)
	return v, err
}
