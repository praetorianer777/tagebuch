// Package store keeps accounts, diary entries and login sessions in SQLite.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/praetorianer777/tagebuch/internal/kin"
)

// Entry statuses.
const (
	StatusQueued      = "queued"
	StatusTranscribed = "transcribed"
	StatusReview      = "review"
	StatusConfirmed   = "confirmed"
	StatusFailed      = "failed"
)

// Moods, the same values GoTree uses for stories.
var Moods = []string{"positive", "negative", "informative"}

// Person is a family member mentioned in an entry.
type Person struct {
	Mention  string `json:"mention"`
	Name     string `json:"name"`
	Relation string `json:"relation"`
}

// Entry is one recording with its transcript and classification.
type Entry struct {
	ID              int64    `json:"id"`
	UserID          int64    `json:"userId"`
	Author          string   `json:"author"`
	Username        string   `json:"-"`
	Shared          bool     `json:"shared"`
	RecordedAt      string   `json:"recordedAt"`
	CreatedAt       string   `json:"createdAt"`
	UpdatedAt       string   `json:"updatedAt"`
	Status          string   `json:"status"`
	Error           string   `json:"error"`
	AudioPath       string   `json:"-"`
	AudioMime       string   `json:"audioMime"`
	DurationSeconds float64  `json:"durationSeconds"`
	Transcript      string   `json:"transcript"`
	Title           string   `json:"title"`
	Text            string   `json:"text"`
	Mood            string   `json:"mood"`
	Family          bool     `json:"family"`
	SuggestedMood   string   `json:"suggestedMood"`
	SuggestedFamily *bool    `json:"suggestedFamily"`
	ConfirmedAt     *string  `json:"confirmedAt"`
	Persons         []Person `json:"persons"`
}

// VisibleTo reports whether a user may read the entry: its owner always,
// everyone else once it is shared and confirmed.
func (e Entry) VisibleTo(userID int64) bool {
	return e.UserID == userID || (e.Shared && e.Status == StatusConfirmed)
}

// Store is the database access layer.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// New wraps an open, migrated database.
func New(db *sql.DB) *Store {
	return &Store{db: db, now: time.Now}
}

func (s *Store) stamp() string { return s.now().UTC().Format(time.RFC3339) }

const entryCols = `e.id, coalesce(e.user_id, 0), coalesce(u.display_name, ''), coalesce(u.username, ''), e.shared,
	e.recorded_at, e.created_at, e.updated_at, e.status, e.error, e.audio_path, e.audio_mime, e.duration_seconds,
	e.transcript, e.title, e.text, e.mood, e.family, e.suggested_mood, e.suggested_family, e.confirmed_at`

const entryFrom = ` FROM entries e LEFT JOIN users u ON u.id = e.user_id`

type scanner interface{ Scan(...any) error }

func scanEntry(row scanner) (Entry, error) {
	var e Entry
	var suggested sql.NullBool
	var confirmed sql.NullString
	err := row.Scan(&e.ID, &e.UserID, &e.Author, &e.Username, &e.Shared, &e.RecordedAt, &e.CreatedAt, &e.UpdatedAt,
		&e.Status, &e.Error, &e.AudioPath, &e.AudioMime, &e.DurationSeconds, &e.Transcript, &e.Title, &e.Text,
		&e.Mood, &e.Family, &e.SuggestedMood, &suggested, &confirmed)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	if suggested.Valid {
		e.SuggestedFamily = &suggested.Bool
	}
	if confirmed.Valid {
		e.ConfirmedAt = &confirmed.String
	}
	e.Persons = []Person{}
	return e, err
}

// NewEntry describes an uploaded recording.
type NewEntry struct {
	UserID          int64
	ClientID        string
	RecordedAt      time.Time
	AudioPath       string
	AudioMime       string
	DurationSeconds float64
}

// CreateEntry queues a recording for transcription. A repeated ClientID
// of the same user returns the existing entry and created=false.
func (s *Store) CreateEntry(ctx context.Context, in NewEntry) (e Entry, created bool, err error) {
	if in.ClientID != "" {
		var id, owner int64
		err := s.db.QueryRowContext(ctx, `SELECT id, coalesce(user_id, 0) FROM entries WHERE client_id = ?`,
			in.ClientID).Scan(&id, &owner)
		switch {
		case err == nil && owner == in.UserID:
			e, err := s.Entry(ctx, id)
			return e, false, err
		case err == nil:
			return e, false, conflict("client_id_in_use", nil, "client id in use")
		case !errors.Is(err, sql.ErrNoRows):
			return e, false, err
		}
	}
	now := s.stamp()
	var clientID any
	if in.ClientID != "" {
		clientID = in.ClientID
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO entries (user_id, client_id, recorded_at, created_at, updated_at, status, audio_path, audio_mime,
			duration_seconds)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.UserID, clientID, in.RecordedAt.UTC().Format(time.RFC3339), now, now, StatusQueued, in.AudioPath,
		in.AudioMime, in.DurationSeconds)
	if err != nil {
		return e, false, err
	}
	id, _ := res.LastInsertId()
	e, err = s.Entry(ctx, id)
	return e, true, err
}

// Entry returns one entry with its persons, regardless of who may see it.
func (s *Store) Entry(ctx context.Context, id int64) (Entry, error) {
	e, err := scanEntry(s.db.QueryRowContext(ctx, `SELECT `+entryCols+entryFrom+` WHERE e.id = ?`, id))
	if err != nil {
		return e, err
	}
	persons, err := s.persons(ctx, []int64{id})
	e.Persons = append(e.Persons, persons[id]...)
	return e, err
}

// EntryFor returns an entry the user may read, or ErrNotFound.
func (s *Store) EntryFor(ctx context.Context, id, userID int64) (Entry, error) {
	e, err := s.Entry(ctx, id)
	if err == nil && !e.VisibleTo(userID) {
		return Entry{}, ErrNotFound
	}
	return e, err
}

// own returns an entry of the user, or ErrNotFound when it belongs to
// someone else: changing another user's entry looks like it does not exist.
func (s *Store) own(ctx context.Context, id, userID int64) (Entry, error) {
	e, err := s.Entry(ctx, id)
	if err == nil && e.UserID != userID {
		return Entry{}, ErrNotFound
	}
	return e, err
}

func (s *Store) persons(ctx context.Context, ids []int64) (map[int64][]Person, error) {
	out := map[int64][]Person{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, `SELECT entry_id, mention, name, relation FROM entry_persons
		WHERE entry_id IN (?`+strings.Repeat(",?", len(ids)-1)+`) ORDER BY entry_id, position`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var p Person
		if err := rows.Scan(&id, &p.Mention, &p.Name, &p.Relation); err != nil {
			return nil, err
		}
		out[id] = append(out[id], p)
	}
	return out, rows.Err()
}

// Filter narrows ListEntries and Persons; zero values do not filter,
// except that either UserID or SharedOnly must be set.
type Filter struct {
	// UserID lists that user's own entries.
	UserID int64
	// SharedOnly lists the confirmed, shared entries of everyone.
	SharedOnly bool
	Statuses   []string
	Mood       string
	Family     *bool
	Query      string
	// Person keeps entries mentioning someone with this name or mention,
	// ignoring case.
	Person string
	Limit  int
}

// where is the single place that decides which entries a filter may see.
func (f Filter) where() (string, []any, error) {
	var where []string
	var args []any
	switch {
	case f.SharedOnly:
		where = append(where, `e.shared = 1 AND e.status = ?`)
		args = append(args, StatusConfirmed)
	case f.UserID != 0:
		where = append(where, `e.user_id = ?`)
		args = append(args, f.UserID)
	default:
		return "", nil, invalid("list_scope", nil, "list needs a user or the shared entries")
	}
	if len(f.Statuses) > 0 {
		where = append(where, `e.status IN (?`+strings.Repeat(",?", len(f.Statuses)-1)+`)`)
		for _, st := range f.Statuses {
			args = append(args, st)
		}
	}
	if f.Mood != "" {
		where = append(where, `e.mood = ?`)
		args = append(args, f.Mood)
	}
	if f.Family != nil {
		where = append(where, `e.family = ?`)
		args = append(args, *f.Family)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, `(e.text LIKE ? ESCAPE '\' OR e.title LIKE ? ESCAPE '\' OR e.id IN
			(SELECT entry_id FROM entry_persons WHERE mention LIKE ? ESCAPE '\' OR name LIKE ? ESCAPE '\'))`)
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
		args = append(args, like, like, like, like)
	}
	if p := strings.TrimSpace(f.Person); p != "" {
		where = append(where, `e.id IN (SELECT entry_id FROM entry_persons WHERE lower(name) = lower(?)
			OR lower(mention) = lower(?))`)
		args = append(args, p, p)
	}
	return strings.Join(where, ` AND `), args, nil
}

// ListEntries returns matching entries, newest recording first.
func (s *Store) ListEntries(ctx context.Context, f Filter) ([]Entry, error) {
	where, args, err := f.where()
	if err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	return s.queryEntries(ctx, `SELECT `+entryCols+entryFrom+` WHERE `+where+
		fmt.Sprintf(` ORDER BY e.recorded_at DESC, e.id DESC LIMIT %d`, limit), args...)
}

// ConfirmedEntries returns the confirmed entries of all accounts, private
// ones included, for maintenance of the files.
func (s *Store) ConfirmedEntries(ctx context.Context) ([]Entry, error) {
	return s.queryEntries(ctx, `SELECT `+entryCols+entryFrom+` WHERE e.status = ? ORDER BY e.id`, StatusConfirmed)
}

func (s *Store) queryEntries(ctx context.Context, query string, args ...any) ([]Entry, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Entry{}
	var ids []int64
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
		ids = append(ids, e.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	persons, err := s.persons(ctx, ids)
	for i := range list {
		list[i].Persons = append(list[i].Persons, persons[list[i].ID]...)
	}
	return list, err
}

// AllEntries returns every entry of the user, oldest recording first,
// without the limit of ListEntries.
func (s *Store) AllEntries(ctx context.Context, userID int64) ([]Entry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+entryCols+entryFrom+` WHERE e.user_id = ?
		ORDER BY e.recorded_at, e.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Entry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// One query by owner instead of an IN list, which could exceed SQLite's
	// variable limit for a long diary.
	prows, err := s.db.QueryContext(ctx, `SELECT p.entry_id, p.mention, p.name, p.relation FROM entry_persons p
		JOIN entries e ON e.id = p.entry_id WHERE e.user_id = ? ORDER BY p.entry_id, p.position`, userID)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	persons := map[int64][]Person{}
	for prows.Next() {
		var id int64
		var p Person
		if err := prows.Scan(&id, &p.Mention, &p.Name, &p.Relation); err != nil {
			return nil, err
		}
		persons[id] = append(persons[id], p)
	}
	for i := range list {
		list[i].Persons = append(list[i].Persons, persons[list[i].ID]...)
	}
	return list, prows.Err()
}

// SnapshotTo writes a consistent copy of the whole database to path, which
// must not exist yet. It works while other connections write.
func (s *Store) SnapshotTo(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}

// PersonCount is someone mentioned in the entries of a filter.
type PersonCount struct {
	// Name is the name if one was given, otherwise the mention, spelled
	// as in the latest entry.
	Name     string `json:"name"`
	Relation string `json:"relation"`
	Count    int    `json:"count"`
	// Latest is when the latest of those entries was recorded.
	Latest string `json:"latest"`
}

// Persons lists the people mentioned in the entries matching the filter,
// grouped by name (ignoring case) and relation, most frequent first.
func (s *Store) Persons(ctx context.Context, f Filter) ([]PersonCount, error) {
	where, args, err := f.where()
	if err != nil {
		return nil, err
	}
	// SQLite takes the bare column who from the row that holds max(), so
	// a group shows the spelling of its latest entry.
	rows, err := s.db.QueryContext(ctx, `
		SELECT CASE WHEN p.name <> '' THEN p.name ELSE p.mention END AS who, p.relation, count(DISTINCT e.id),
			max(e.recorded_at)
		FROM entries e JOIN entry_persons p ON p.entry_id = e.id
		WHERE `+where+`
		GROUP BY lower(who), p.relation
		ORDER BY count(DISTINCT e.id) DESC, lower(who), p.relation`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []PersonCount{}
	for rows.Next() {
		var p PersonCount
		if err := rows.Scan(&p.Name, &p.Relation, &p.Count, &p.Latest); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// NextWork returns the oldest entry of any user waiting for transcription
// or classification, or ErrNotFound.
func (s *Store) NextWork(ctx context.Context) (Entry, error) {
	return scanEntry(s.db.QueryRowContext(ctx, `SELECT `+entryCols+entryFrom+`
		WHERE e.status IN (?, ?) ORDER BY e.created_at, e.id LIMIT 1`, StatusQueued, StatusTranscribed))
}

// SaveTranscript stores the transcription and hands the entry on to
// classification.
func (s *Store) SaveTranscript(ctx context.Context, id int64, transcript string) error {
	transcript = strings.TrimSpace(transcript)
	return s.exec(ctx, `UPDATE entries SET transcript = ?, text = CASE WHEN text = '' THEN ? ELSE text END,
		status = ?, error = '', updated_at = ? WHERE id = ?`,
		transcript, transcript, StatusTranscribed, s.stamp(), id)
}

// Classification is what the model proposed for an entry.
type Classification struct {
	Title   string
	Mood    string
	Family  bool
	Persons []Person
}

// SaveClassification stores the proposal both as suggestion and as the
// editable values, and puts the entry up for review.
func (s *Store) SaveClassification(ctx context.Context, id int64, c Classification) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE entries SET title = ?, mood = ?, family = ?, suggested_mood = ?,
		suggested_family = ?, status = ?, error = '', updated_at = ? WHERE id = ?`,
		c.Title, c.Mood, c.Family, c.Mood, c.Family, StatusReview, s.stamp(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := replacePersons(ctx, tx, id, c.Persons); err != nil {
		return err
	}
	return tx.Commit()
}

func replacePersons(ctx context.Context, tx *sql.Tx, id int64, persons []Person) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM entry_persons WHERE entry_id = ?`, id); err != nil {
		return err
	}
	for i, p := range persons {
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry_persons (entry_id, position, mention, name, relation)
			VALUES (?, ?, ?, ?, ?)`, id, i, p.Mention, p.Name, p.Relation); err != nil {
			return err
		}
	}
	return nil
}

// Fail records why processing gave up.
func (s *Store) Fail(ctx context.Context, id int64, reason string) error {
	return s.exec(ctx, `UPDATE entries SET status = ?, error = ?, updated_at = ? WHERE id = ?`,
		StatusFailed, reason, s.stamp(), id)
}

// Requeue processes one of the user's entries again: transcription if
// there is no transcript yet, otherwise classification of the current text.
func (s *Store) Requeue(ctx context.Context, id, userID int64) error {
	e, err := s.own(ctx, id, userID)
	if err != nil {
		return err
	}
	if e.Status != StatusReview && e.Status != StatusFailed {
		return conflict("not_reprocessable", nil, "only entries in review or failed can be processed again")
	}
	next := StatusTranscribed
	if e.Transcript == "" {
		next = StatusQueued
	}
	return s.exec(ctx, `UPDATE entries SET status = ?, error = '', updated_at = ? WHERE id = ?`, next, s.stamp(), id)
}

var errProcessing = conflict("entry_processing", nil, "the entry is still being processed")

// EntryInput is what the owner can change on an entry.
type EntryInput struct {
	Title   string   `json:"title"`
	Text    string   `json:"text"`
	Mood    string   `json:"mood"`
	Family  bool     `json:"family"`
	Shared  bool     `json:"shared"`
	Persons []Person `json:"persons"`
}

func (in *EntryInput) validate() error {
	in.Title = strings.Join(strings.Fields(in.Title), " ")
	in.Text = strings.TrimSpace(in.Text)
	if in.Mood != "" && !slices.Contains(Moods, in.Mood) {
		return invalid("unknown_mood", map[string]any{"mood": in.Mood}, "unknown mood %q", in.Mood)
	}
	for i := range in.Persons {
		p := &in.Persons[i]
		p.Mention, p.Name = strings.TrimSpace(p.Mention), strings.TrimSpace(p.Name)
		if p.Mention == "" && p.Name == "" {
			return invalid("person_empty", map[string]any{"number": i + 1}, "person %d has neither mention nor name", i+1)
		}
		if p.Mention == "" {
			p.Mention = p.Name
		}
		if p.Relation == "" {
			p.Relation = kin.Unknown
		}
		if !kin.Valid(p.Relation) {
			return invalid("unknown_relation", map[string]any{"relation": p.Relation}, "unknown relation %q", p.Relation)
		}
	}
	return nil
}

// UpdateEntry saves the owner's edits. Entries still being processed
// cannot be edited, since the worker would overwrite the changes.
func (s *Store) UpdateEntry(ctx context.Context, id, userID int64, in EntryInput) (Entry, error) {
	if err := in.validate(); err != nil {
		return Entry{}, err
	}
	e, err := s.own(ctx, id, userID)
	if err != nil {
		return Entry{}, err
	}
	if e.Status == StatusQueued || e.Status == StatusTranscribed {
		return Entry{}, errProcessing
	}
	if e.Status == StatusConfirmed && in.Mood == "" {
		return Entry{}, invalid("mood_required", nil, "a confirmed entry needs a mood")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, err
	}
	defer tx.Rollback()
	// The status condition closes the gap to the worker requeueing the
	// entry between the check above and this update.
	res, err := tx.ExecContext(ctx, `UPDATE entries SET title = ?, text = ?, mood = ?, family = ?, shared = ?,
		updated_at = ? WHERE id = ? AND status NOT IN (?, ?)`, in.Title, in.Text, in.Mood, in.Family, in.Shared,
		s.stamp(), id, StatusQueued, StatusTranscribed)
	if err != nil {
		return Entry{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Entry{}, errProcessing
	}
	if err := replacePersons(ctx, tx, id, in.Persons); err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	return s.Entry(ctx, id)
}

// Confirm marks one of the user's reviewed entries as final.
func (s *Store) Confirm(ctx context.Context, id, userID int64) (Entry, error) {
	e, err := s.own(ctx, id, userID)
	if err != nil {
		return e, err
	}
	if e.Status != StatusReview && e.Status != StatusConfirmed {
		return e, conflict("not_in_review", nil, "only entries in review can be confirmed")
	}
	if e.Mood == "" {
		return e, invalid("mood_required", nil, "choose a mood before confirming")
	}
	if strings.TrimSpace(e.Text) == "" {
		return e, invalid("text_required", nil, "the entry has no text")
	}
	if e.Status == StatusReview {
		now := s.stamp()
		if err := s.exec(ctx, `UPDATE entries SET status = ?, confirmed_at = ?, updated_at = ? WHERE id = ?`,
			StatusConfirmed, now, now, id); err != nil {
			return e, err
		}
	}
	return s.Entry(ctx, id)
}

// DeleteEntry removes one of the user's entries and returns it, so the
// caller can delete its files.
func (s *Store) DeleteEntry(ctx context.Context, id, userID int64) (Entry, error) {
	e, err := s.own(ctx, id, userID)
	if err != nil {
		return e, err
	}
	return e, s.exec(ctx, `DELETE FROM entries WHERE id = ?`, id)
}

// Counts returns how many entries a user has per status.
func (s *Store) Counts(ctx context.Context, userID int64) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT status, count(*) FROM entries WHERE user_id = ? GROUP BY status`,
		userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{StatusQueued: 0, StatusTranscribed: 0, StatusReview: 0, StatusConfirmed: 0, StatusFailed: 0}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

func (s *Store) exec(ctx context.Context, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
