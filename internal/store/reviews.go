package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Weekly review states.
const (
	ReviewPending = "pending"
	ReviewDone    = "done"
	ReviewFailed  = "failed"
)

// WeeklyReview is the language model's summary of one week of an account's
// confirmed entries.
type WeeklyReview struct {
	UserID int64 `json:"-"`
	// Week is the Monday the week starts on, as YYYY-MM-DD.
	Week      string `json:"week"`
	Status    string `json:"status"`
	Text      string `json:"text"`
	Entries   int    `json:"entries"`
	Error     string `json:"error"`
	UpdatedAt string `json:"updatedAt"`
}

// WeekStart is the Monday 00:00 of the week t falls in, in t's location.
func WeekStart(t time.Time) time.Time {
	d := (int(t.Weekday()) + 6) % 7
	y, m, day := t.Date()
	return time.Date(y, m, day-d, 0, 0, 0, 0, t.Location())
}

// weekRange is the start and end, in UTC as stored, of the week starting
// on the Monday week in loc.
func weekRange(week string, loc *time.Location) (from, to string, err error) {
	start, err := time.ParseInLocation(time.DateOnly, week, loc)
	if err != nil || !WeekStart(start).Equal(start) {
		return "", "", invalid("invalid_week", map[string]any{"week": week}, "week: want the date of a Monday")
	}
	return start.UTC().Format(time.RFC3339), start.AddDate(0, 0, 7).UTC().Format(time.RFC3339), nil
}

// QueueReviews asks for a review of the week starting on Monday week for
// every account that confirmed entries recorded in it and has none yet.
// It returns how many were queued.
func (s *Store) QueueReviews(ctx context.Context, week string, loc *time.Location) (int64, error) {
	from, to, err := weekRange(week, loc)
	if err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO weekly_reviews (user_id, week, status, updated_at)
		SELECT DISTINCT user_id, ?, ?, ? FROM entries
		WHERE user_id IS NOT NULL AND status = ? AND recorded_at >= ? AND recorded_at < ?`,
		week, ReviewPending, s.stamp(), StatusConfirmed, from, to)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// RequestReview asks for the review of a week to be written, or written
// again.
func (s *Store) RequestReview(ctx context.Context, userID int64, week string, loc *time.Location) (WeeklyReview,
	error) {
	if _, _, err := weekRange(week, loc); err != nil {
		return WeeklyReview{}, err
	}
	if err := s.exec(ctx, `INSERT INTO weekly_reviews (user_id, week, status, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id, week) DO UPDATE SET status = excluded.status, error = '',
		updated_at = excluded.updated_at`, userID, week, ReviewPending, s.stamp()); err != nil {
		return WeeklyReview{}, err
	}
	return s.review(ctx, userID, week)
}

// NextReview returns the oldest pending review, or ErrNotFound.
func (s *Store) NextReview(ctx context.Context) (WeeklyReview, error) {
	return scanReview(s.db.QueryRowContext(ctx, `SELECT `+reviewCols+` FROM weekly_reviews WHERE status = ?
		ORDER BY updated_at, user_id LIMIT 1`, ReviewPending))
}

// WeekEntries returns an account's confirmed entries recorded in the week
// starting on Monday week, oldest first.
func (s *Store) WeekEntries(ctx context.Context, userID int64, week string, loc *time.Location) ([]Entry, error) {
	from, to, err := weekRange(week, loc)
	if err != nil {
		return nil, err
	}
	return s.queryEntries(ctx, `SELECT `+entryCols+entryFrom+` WHERE e.user_id = ? AND e.status = ?
		AND e.recorded_at >= ? AND e.recorded_at < ? ORDER BY e.recorded_at, e.id`, userID, StatusConfirmed, from, to)
}

// SaveReview stores a written review; a week without entries any more
// drops it.
func (s *Store) SaveReview(ctx context.Context, userID int64, week, text string, entries int) error {
	if entries == 0 {
		return s.exec(ctx, `DELETE FROM weekly_reviews WHERE user_id = ? AND week = ?`, userID, week)
	}
	return s.exec(ctx, `UPDATE weekly_reviews SET status = ?, text = ?, entries = ?, error = '', updated_at = ?
		WHERE user_id = ? AND week = ?`, ReviewDone, text, entries, s.stamp(), userID, week)
}

// FailReview records why a review could not be written.
func (s *Store) FailReview(ctx context.Context, userID int64, week, reason string) error {
	return s.exec(ctx, `UPDATE weekly_reviews SET status = ?, error = ?, updated_at = ? WHERE user_id = ? AND week = ?`,
		ReviewFailed, reason, s.stamp(), userID, week)
}

// Reviews lists an account's reviews, newest week first.
func (s *Store) Reviews(ctx context.Context, userID int64) ([]WeeklyReview, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+reviewCols+` FROM weekly_reviews WHERE user_id = ?
		ORDER BY week DESC LIMIT 104`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []WeeklyReview{}
	for rows.Next() {
		r, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

func (s *Store) review(ctx context.Context, userID int64, week string) (WeeklyReview, error) {
	return scanReview(s.db.QueryRowContext(ctx, `SELECT `+reviewCols+` FROM weekly_reviews
		WHERE user_id = ? AND week = ?`, userID, week))
}

const reviewCols = `user_id, week, status, text, entries, error, updated_at`

func scanReview(row scanner) (WeeklyReview, error) {
	var r WeeklyReview
	err := row.Scan(&r.UserID, &r.Week, &r.Status, &r.Text, &r.Entries, &r.Error, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}
