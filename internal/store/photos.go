package store

import (
	"context"
	"strings"
)

// MaxPhotos is how many photos an entry can link.
const MaxPhotos = 30

// SetPhotos links the Immich photos ids to an entry of userID, in this
// order, replacing those linked before. Linking does not count as an edit:
// the entry's text and classification stay as they were.
func (s *Store) SetPhotos(ctx context.Context, id, userID int64, ids []string) (Entry, error) {
	if _, err := s.own(ctx, id, userID); err != nil {
		return Entry{}, err
	}
	clean := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, a := range ids {
		a = strings.TrimSpace(a)
		if a == "" || seen[a] {
			continue
		}
		if len(a) > 64 {
			return Entry{}, invalid("invalid_photo", map[string]any{"id": a[:64]}, "invalid photo id")
		}
		seen[a] = true
		clean = append(clean, a)
	}
	if len(clean) > MaxPhotos {
		return Entry{}, invalid("too_many_photos", map[string]any{"max": MaxPhotos}, "at most %d photos", MaxPhotos)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM entry_photos WHERE entry_id = ?`, id); err != nil {
		return Entry{}, err
	}
	for i, a := range clean {
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry_photos (entry_id, position, asset_id) VALUES (?, ?, ?)`,
			id, i, a); err != nil {
			return Entry{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	return s.Entry(ctx, id)
}

// ImmichKey returns the Immich API key of an account, or "".
func (s *Store) ImmichKey(ctx context.Context, userID int64) (string, error) {
	var key string
	err := s.db.QueryRowContext(ctx, `SELECT immich_key FROM users WHERE id = ?`, userID).Scan(&key)
	return key, err
}

// SetImmichKey stores an account's Immich API key; "" removes it.
func (s *Store) SetImmichKey(ctx context.Context, userID int64, key string) error {
	return s.exec(ctx, `UPDATE users SET immich_key = ? WHERE id = ?`, strings.TrimSpace(key), userID)
}
