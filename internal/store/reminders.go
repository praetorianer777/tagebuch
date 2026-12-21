package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// VAPIDKeys is the key pair the server signs Web Push requests with,
// base64url encoded as the Push API expects them.
type VAPIDKeys struct {
	Public  string
	Private string
}

// EnsureVAPIDKeys stores the given pair unless one is stored already and
// returns the stored pair, so the keys are created once and never replaced.
func (s *Store) EnsureVAPIDKeys(ctx context.Context, generated VAPIDKeys) (VAPIDKeys, error) {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO vapid_keys (id, public_key, private_key) VALUES (1, ?, ?)
		ON CONFLICT (id) DO NOTHING`, generated.Public, generated.Private); err != nil {
		return VAPIDKeys{}, err
	}
	var k VAPIDKeys
	err := s.db.QueryRowContext(ctx, `SELECT public_key, private_key FROM vapid_keys WHERE id = 1`).
		Scan(&k.Public, &k.Private)
	return k, err
}

// Reminder is the daily reminder of one device: its push subscription and
// when to send it.
type Reminder struct {
	Endpoint string `json:"-"`
	UserID   int64  `json:"-"`
	P256dh   string `json:"-"`
	Auth     string `json:"-"`
	// Time is the local time of day, HH:MM.
	Time string `json:"time"`
	// SecondTime is another time of day, or empty.
	SecondTime string `json:"secondTime"`
	TimeZone   string `json:"timeZone"`
	Origin     string `json:"-"`
	Title      string `json:"-"`
	Body       string `json:"-"`
	// MorningBody replaces Body before noon unless it is empty.
	MorningBody string `json:"-"`
	// QuestionTitle heads the notification of a question from the family.
	QuestionTitle string `json:"-"`
	// LastSlot is the local date and reminder time (YYYY-MM-DD HH:MM) last
	// sent or skipped.
	LastSlot string `json:"-"`
}

var timeOfDay = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

func decodedLen(key string) int {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(key, "="))
	if err != nil {
		return -1
	}
	return len(b)
}

func (r *Reminder) validate() error {
	u, err := url.Parse(r.Endpoint)
	switch {
	case err != nil || u.Scheme != "https" || u.Host == "" || len(r.Endpoint) > 2000:
		return invalid("push_endpoint", nil, "the push endpoint must be a public https URL")
	// An uncompressed P-256 point and a 16-byte secret, RFC 8291.
	case decodedLen(r.P256dh) != 65 || decodedLen(r.Auth) != 16:
		return invalid("push_keys", nil, "invalid push subscription keys")
	case !timeOfDay.MatchString(r.Time) || (r.SecondTime != "" && !timeOfDay.MatchString(r.SecondTime)):
		return invalid("reminder_time", nil, "time must be HH:MM")
	case r.Title == "" || r.Body == "" || utf8.RuneCountInString(r.Title) > 100 || utf8.RuneCountInString(r.Body) > 300 ||
		utf8.RuneCountInString(r.QuestionTitle) > 100 || utf8.RuneCountInString(r.MorningBody) > 300:
		return invalid("reminder_text", nil, "title and body must be 1 to 100 and 1 to 300 characters")
	}
	if _, err := time.LoadLocation(r.TimeZone); err != nil || r.TimeZone == "" {
		return invalid("unknown_time_zone", map[string]any{"timeZone": r.TimeZone}, "unknown time zone %q", r.TimeZone)
	}
	return nil
}

const reminderCols = `endpoint, user_id, p256dh, auth, remind_at, time_zone, origin, title, body, last_day, question_title,
	second_at, morning_body`

func scanReminder(row scanner) (Reminder, error) {
	var r Reminder
	err := row.Scan(&r.Endpoint, &r.UserID, &r.P256dh, &r.Auth, &r.Time, &r.TimeZone, &r.Origin, &r.Title, &r.Body,
		&r.LastSlot, &r.QuestionTitle, &r.SecondTime, &r.MorningBody)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// SaveReminder creates or replaces the reminder of a device. A device
// another account had subscribed before moves to this one.
func (s *Store) SaveReminder(ctx context.Context, r Reminder) (Reminder, error) {
	if err := r.validate(); err != nil {
		return r, err
	}
	if r.SecondTime == r.Time {
		r.SecondTime = ""
	}
	now := s.stamp()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO push_subscriptions (`+reminderCols+`, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (endpoint) DO UPDATE SET user_id = excluded.user_id, p256dh = excluded.p256dh,
			auth = excluded.auth, remind_at = excluded.remind_at, time_zone = excluded.time_zone,
			origin = excluded.origin, title = excluded.title, body = excluded.body, last_day = excluded.last_day,
			question_title = excluded.question_title, second_at = excluded.second_at,
			morning_body = excluded.morning_body, updated_at = excluded.updated_at`,
		r.Endpoint, r.UserID, r.P256dh, r.Auth, r.Time, r.TimeZone, r.Origin, r.Title, r.Body, r.LastSlot, r.QuestionTitle,
		r.SecondTime, r.MorningBody, now, now)
	return r, err
}

// ReminderFor returns the reminder of a user's device.
func (s *Store) ReminderFor(ctx context.Context, userID int64, endpoint string) (Reminder, error) {
	return scanReminder(s.db.QueryRowContext(ctx, `SELECT `+reminderCols+` FROM push_subscriptions
		WHERE endpoint = ? AND user_id = ?`, endpoint, userID))
}

// DeleteReminder turns the reminder of a user's device off; deleting one
// that does not exist is not an error.
func (s *Store) DeleteReminder(ctx context.Context, userID int64, endpoint string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = ? AND user_id = ?`, endpoint, userID)
	return err
}

// Reminders returns the reminders of all devices.
func (s *Store) Reminders(ctx context.Context) ([]Reminder, error) {
	return s.reminders(ctx, `SELECT `+reminderCols+` FROM push_subscriptions ORDER BY endpoint`)
}

// RemindersOf returns the reminders of a user's devices.
func (s *Store) RemindersOf(ctx context.Context, userID int64) ([]Reminder, error) {
	return s.reminders(ctx, `SELECT `+reminderCols+` FROM push_subscriptions WHERE user_id = ? ORDER BY endpoint`,
		userID)
}

func (s *Store) reminders(ctx context.Context, query string, args ...any) ([]Reminder, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reminder
	for rows.Next() {
		r, err := scanReminder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// MarkReminded records the slot (see Reminder.LastSlot) that was handled.
func (s *Store) MarkReminded(ctx context.Context, endpoint, slot string) error {
	return s.exec(ctx, `UPDATE push_subscriptions SET last_day = ? WHERE endpoint = ?`, slot, endpoint)
}

// RemoveSubscription drops a subscription the push service no longer knows.
func (s *Store) RemoveSubscription(ctx context.Context, endpoint string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = ?`, endpoint)
	return err
}

// RecordedBetween reports whether the user recorded anything in [from, to).
func (s *Store) RecordedBetween(ctx context.Context, userID int64, from, to time.Time) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM entries
		WHERE user_id = ? AND recorded_at >= ? AND recorded_at < ?)`,
		userID, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339)).Scan(&found)
	return found, err
}
