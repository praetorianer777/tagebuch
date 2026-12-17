// Package store keeps accounts, diary entries and login sessions in SQLite.
package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/praetorianer777/tagebuch/internal/category"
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
	// Group is the mention of several people ("die Kinder") this person was
	// split from; empty for persons mentioned on their own.
	Group string `json:"group,omitempty"`
}

// Entry is one recording with its transcript and classification.
type Entry struct {
	ID       int64  `json:"id"`
	UserID   int64  `json:"userId"`
	Author   string `json:"author"`
	Username string `json:"-"`
	Shared   bool   `json:"shared"`
	// RecordedAt is the day and time the entry is about: when it was
	// recorded, unless the author moved it ("yesterday I …").
	RecordedAt string `json:"recordedAt"`
	// SpokenAt is when the recording was made; it never changes.
	SpokenAt        string  `json:"spokenAt"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
	Status          string  `json:"status"`
	Error           string  `json:"error"`
	AudioPath       string  `json:"-"`
	AudioMime       string  `json:"audioMime"`
	DurationSeconds float64 `json:"durationSeconds"`
	Transcript      string  `json:"transcript"`
	// Prompt is the question the author answered with this recording.
	Prompt string `json:"prompt"`
	// QuestionID is set when the prompt is a question someone in the
	// family asked; Asker is their name.
	QuestionID      *int64   `json:"questionId"`
	Asker           string   `json:"asker,omitempty"`
	Title           string   `json:"title"`
	Text            string   `json:"text"`
	Mood            string   `json:"mood"`
	Family          bool     `json:"family"`
	SuggestedMood   string   `json:"suggestedMood"`
	SuggestedFamily *bool    `json:"suggestedFamily"`
	ConfirmedAt     *string  `json:"confirmedAt"`
	Persons         []Person `json:"persons"`
	// Kind is category.KindDiary or category.KindMemory; Period, a GEDCOM
	// date, is only set for memories.
	Kind   string   `json:"kind"`
	Period string   `json:"period"`
	Places []string `json:"places"`
	// Topics are in the order of category.Topics.
	Topics []string `json:"topics"`
	// The model's proposal; SuggestedKind is empty and SuggestedPlaces and
	// SuggestedTopics are nil for entries classified before it was asked
	// for them.
	SuggestedKind   string   `json:"suggestedKind"`
	SuggestedPeriod string   `json:"suggestedPeriod"`
	SuggestedPlaces []string `json:"suggestedPlaces"`
	SuggestedTopics []string `json:"suggestedTopics"`
	// SuggestedPersons are the persons as the model and the kinship word
	// list proposed them, before the person memory filled in what the
	// owner confirmed earlier; nil for entries classified before they were
	// kept.
	SuggestedPersons []Person `json:"suggestedPersons"`
	// PendingGroups are the group mentions split while the entry is in
	// review; confirming it teaches them to the group memory.
	PendingGroups []GroupSplit `json:"pendingGroups"`
	// GoTree is set once the entry was sent to GoTree. Only its owner may
	// see it; the API drops it for everyone else.
	GoTree *GoTreeSent `json:"gotree,omitempty"`
	// Photos are the ids of the Immich photos linked to the entry, in the
	// author's library.
	Photos []string `json:"photos"`
	// Snippet is, in search results, the text around the matched words,
	// each between MarkStart and MarkEnd; empty when only the title,
	// persons or places matched.
	Snippet string `json:"snippet,omitempty"`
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
	e.transcript, e.title, e.text, e.mood, e.family, e.suggested_mood, e.suggested_family, e.confirmed_at,
	e.kind, e.period, e.suggested_kind, e.suggested_period, e.suggested_places, e.suggested_topics,
	e.suggested_persons, e.pending_groups, e.prompt, e.spoken_at, g.story_id, g.sent_at, g.audio, g.entry_updated_at,
	e.question_id, coalesce((SELECT qu.display_name FROM questions q JOIN users qu ON qu.id = q.from_user_id
		WHERE q.id = e.question_id), '')`

const entryFrom = ` FROM entries e LEFT JOIN users u ON u.id = e.user_id
	LEFT JOIN gotree_stories g ON g.entry_id = e.id`

type scanner interface{ Scan(...any) error }

func scanEntry(row scanner) (Entry, error) {
	var e Entry
	var suggested sql.NullBool
	var confirmed, places, topics, persons, groups sql.NullString
	var storyID sql.NullInt64
	var sentAt, audio, sentVersion sql.NullString
	var questionID sql.NullInt64
	err := row.Scan(&e.ID, &e.UserID, &e.Author, &e.Username, &e.Shared, &e.RecordedAt, &e.CreatedAt, &e.UpdatedAt,
		&e.Status, &e.Error, &e.AudioPath, &e.AudioMime, &e.DurationSeconds, &e.Transcript, &e.Title, &e.Text,
		&e.Mood, &e.Family, &e.SuggestedMood, &suggested, &confirmed,
		&e.Kind, &e.Period, &e.SuggestedKind, &e.SuggestedPeriod, &places, &topics, &persons, &groups, &e.Prompt, &e.SpokenAt,
		&storyID, &sentAt, &audio, &sentVersion, &questionID, &e.Asker)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	if err != nil {
		return e, err
	}
	if places.Valid {
		if err := json.Unmarshal([]byte(places.String), &e.SuggestedPlaces); err != nil {
			return e, fmt.Errorf("entry %d: suggested places: %w", e.ID, err)
		}
	}
	if topics.Valid {
		if err := json.Unmarshal([]byte(topics.String), &e.SuggestedTopics); err != nil {
			return e, fmt.Errorf("entry %d: suggested topics: %w", e.ID, err)
		}
	}
	if persons.Valid {
		if err := json.Unmarshal([]byte(persons.String), &e.SuggestedPersons); err != nil {
			return e, fmt.Errorf("entry %d: suggested persons: %w", e.ID, err)
		}
	}
	e.PendingGroups = []GroupSplit{}
	if groups.Valid {
		if err := json.Unmarshal([]byte(groups.String), &e.PendingGroups); err != nil {
			return e, fmt.Errorf("entry %d: pending groups: %w", e.ID, err)
		}
	}
	if suggested.Valid {
		e.SuggestedFamily = &suggested.Bool
	}
	if confirmed.Valid {
		e.ConfirmedAt = &confirmed.String
	}
	if questionID.Valid {
		e.QuestionID = &questionID.Int64
	}
	if storyID.Valid {
		e.GoTree = &GoTreeSent{StoryID: storyID.Int64, SentAt: sentAt.String, Audio: audio.String,
			Changed: sentVersion.String != e.UpdatedAt}
	}
	e.Persons = []Person{}
	e.Places = []string{}
	e.Topics = []string{}
	e.Photos = []string{}
	return e, nil
}

// NewEntry describes an uploaded recording.
type NewEntry struct {
	UserID          int64
	ClientID        string
	RecordedAt      time.Time
	AudioPath       string
	AudioMime       string
	DurationSeconds float64
	// Prompt is the question the recording answers, if any.
	Prompt string
	// QuestionID is the family question it answers; one that is gone or
	// was asked of someone else is dropped.
	QuestionID int64
}

// MaxPrompt is the longest question an entry keeps, in characters.
const MaxPrompt = 300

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
	question, err := s.questionFor(ctx, in.UserID, in.QuestionID)
	if err != nil {
		return e, false, err
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO entries (user_id, client_id, recorded_at, created_at, updated_at, status, audio_path, audio_mime,
			duration_seconds, spoken_at, prompt, question_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.UserID, clientID, in.RecordedAt.UTC().Format(time.RFC3339), now, now, StatusQueued, in.AudioPath,
		in.AudioMime, in.DurationSeconds, in.RecordedAt.UTC().Format(time.RFC3339),
		clip(strings.Join(strings.Fields(strings.ToValidUTF8(in.Prompt, "")), " "), MaxPrompt), question)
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
	list := []Entry{e}
	err = s.fillDetails(ctx, list, `entry_id = ?`, id)
	return list[0], err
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

// fillDetails loads the persons, places and topics of the listed entries.
// cond selects their rows by entry_id, so a caller can pick them by an id
// list or, for long lists, by owner: an IN list could exceed SQLite's
// variable limit.
func (s *Store) fillDetails(ctx context.Context, list []Entry, cond string, args ...any) error {
	if len(list) == 0 {
		return nil
	}
	index := make(map[int64]*Entry, len(list))
	for i := range list {
		index[list[i].ID] = &list[i]
	}
	rows, err := s.db.QueryContext(ctx, `SELECT entry_id, mention, name, relation, group_mention FROM entry_persons
		WHERE `+cond+` ORDER BY entry_id, position`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var p Person
		if err := rows.Scan(&id, &p.Mention, &p.Name, &p.Relation, &p.Group); err != nil {
			return err
		}
		if e := index[id]; e != nil {
			e.Persons = append(e.Persons, p)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = s.db.QueryContext(ctx, `SELECT entry_id, name FROM entry_places WHERE `+cond+`
		ORDER BY entry_id, position`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return err
		}
		if e := index[id]; e != nil {
			e.Places = append(e.Places, name)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = s.db.QueryContext(ctx, `SELECT entry_id, asset_id FROM entry_photos WHERE `+cond+`
		ORDER BY entry_id, position`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var asset string
		if err := rows.Scan(&id, &asset); err != nil {
			return err
		}
		if e := index[id]; e != nil {
			e.Photos = append(e.Photos, asset)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = s.db.QueryContext(ctx, `SELECT entry_id, topic FROM entry_topics WHERE `+cond, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var topic string
		if err := rows.Scan(&id, &topic); err != nil {
			return err
		}
		if e := index[id]; e != nil {
			e.Topics = append(e.Topics, topic)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, e := range index {
		slices.SortFunc(e.Topics, func(a, b string) int {
			return slices.Index(category.Topics, a) - slices.Index(category.Topics, b)
		})
	}
	return nil
}

func idsCond(list []Entry) (string, []any) {
	args := make([]any, len(list))
	for i, e := range list {
		args[i] = e.ID
	}
	return `entry_id IN (?` + strings.Repeat(",?", len(list)-1) + `)`, args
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
	// Relation narrows Person to this relation. In the own entries it also
	// keeps the more general relations the same person may be listed under
	// (a son also as child); in the family's, relations are each author's
	// own and must match.
	Relation string
	// Kind keeps diary entries or memories.
	Kind string
	// Topic keeps entries with this topic.
	Topic string
	// Place keeps entries naming this place, ignoring case.
	Place string
	// GoTreePending keeps the user's confirmed family entries that are not
	// in GoTree as they are now: never sent, edited since, or sent without
	// the recording that is still to go.
	GoTreePending bool
	// Limit is the page size, at most 500; Offset skips that many entries
	// of the order ListEntries returns.
	Limit  int
	Offset int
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
	if m := matchQuery(f.Query); m != "" {
		where = append(where, `e.id IN (SELECT rowid FROM entries_fts WHERE entries_fts MATCH ?)`)
		args = append(args, m)
	}
	if p := strings.TrimSpace(f.Person); p != "" {
		cond := `(lower(name) = lower(?) OR lower(mention) = lower(?))`
		args = append(args, p, p)
		if f.Relation != "" {
			// A person as the people list groups them, by name or else
			// mention, so the page shows what a correction changes.
			cond = `lower(CASE WHEN name <> '' THEN name ELSE mention END) = lower(?)`
			args = args[:len(args)-1]
			if !kin.Valid(f.Relation) {
				return "", nil, invalid("unknown_relation", map[string]any{"relation": f.Relation},
					"unknown relation %q", f.Relation)
			}
			rels := []string{f.Relation}
			if !f.SharedOnly {
				rels = kin.Covered(f.Relation)
			}
			cond += ` AND relation IN (?` + strings.Repeat(",?", len(rels)-1) + `)`
			for _, r := range rels {
				args = append(args, r)
			}
		}
		where = append(where, `e.id IN (SELECT entry_id FROM entry_persons WHERE `+cond+`)`)
	}
	if f.Kind != "" {
		if !category.ValidKind(f.Kind) {
			return "", nil, unknownKind(f.Kind)
		}
		where = append(where, `e.kind = ?`)
		args = append(args, f.Kind)
	}
	if f.Topic != "" {
		if !category.ValidTopic(f.Topic) {
			return "", nil, unknownTopic(f.Topic)
		}
		where = append(where, `e.id IN (SELECT entry_id FROM entry_topics WHERE topic = ?)`)
		args = append(args, f.Topic)
	}
	if p := strings.Join(strings.Fields(f.Place), " "); p != "" {
		where = append(where, `e.id IN (SELECT entry_id FROM entry_places WHERE lower(name) = lower(?))`)
		args = append(args, p)
	}
	if f.GoTreePending {
		if f.UserID == 0 {
			return "", nil, invalid("list_scope", nil, "only the own entries can be listed by their GoTree state")
		}
		where = append(where, `e.status = ? AND e.family = 1 AND (g.entry_id IS NULL
			OR g.entry_updated_at <> e.updated_at OR g.audio = ?)`)
		args = append(args, StatusConfirmed, AudioPending)
	}
	return strings.Join(where, ` AND `), args, nil
}

// MaxPage is the most entries ListEntries returns at once.
const MaxPage = 500

// ListEntries returns a page of matching entries, newest recording first.
func (s *Store) ListEntries(ctx context.Context, f Filter) ([]Entry, error) {
	where, args, err := f.where()
	if err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit <= 0 || limit > MaxPage {
		limit = MaxPage
	}
	list, err := s.queryEntries(ctx, `SELECT `+entryCols+entryFrom+` WHERE `+where+
		fmt.Sprintf(` ORDER BY e.recorded_at DESC, e.id DESC LIMIT %d OFFSET %d`, limit, max(f.Offset, 0)), args...)
	if err != nil {
		return nil, err
	}
	return list, s.fillSnippets(ctx, list, f.Query)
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
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	if err := rows.Err(); err != nil || len(list) == 0 {
		return list, err
	}
	cond, args := idsCond(list)
	return list, s.fillDetails(ctx, list, cond, args...)
}

// matchQuery turns what someone typed into an FTS5 query: every word has to
// occur, as the start of a word, so "mar umgez" finds "Marie ist
// umgezogen". Quoting each word keeps FTS5 syntax such as AND, NEAR or
// column filters out of the user's hands.
func matchQuery(q string) string {
	words := strings.FieldsFunc(q, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	terms := make([]string, 0, len(words))
	for _, w := range words {
		terms = append(terms, `"`+w+`"*`)
	}
	return strings.Join(terms, " ")
}

// Marks around the matched words in a Snippet; private use characters
// cannot occur in spoken text.
const (
	MarkStart = "\uE000"
	MarkEnd   = "\uE001"
)

// fillSnippets sets the Snippet of entries that a search found: the part
// of the text around the matched words.
func (s *Store) fillSnippets(ctx context.Context, list []Entry, query string) error {
	m := matchQuery(query)
	if m == "" || len(list) == 0 {
		return nil
	}
	cond, args := idsCond(list)
	rows, err := s.db.QueryContext(ctx, `SELECT rowid, snippet(entries_fts, 1, ?, ?, '…', 16) FROM entries_fts
		WHERE entries_fts MATCH ? AND `+strings.Replace(cond, "entry_id", "rowid", 1),
		append([]any{MarkStart, MarkEnd, m}, args...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := map[int64]string{}
	for rows.Next() {
		var id int64
		var snip string
		if err := rows.Scan(&id, &snip); err != nil {
			return err
		}
		byID[id] = snip
	}
	for i := range list {
		if sn := byID[list[i].ID]; strings.Contains(sn, MarkStart) {
			list[i].Snippet = sn
		}
	}
	return rows.Err()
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
	return list, s.fillDetails(ctx, list, `entry_id IN (SELECT id FROM entries WHERE user_id = ?)`, userID)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Relations are as the author sees them; across authors Oma's child
	// and her son's son are different people.
	if f.SharedOnly {
		return list, nil
	}
	return mergeRelations(list), nil
}

// mergeRelations folds a person listed under a general relation into the
// same name under a more specific one, in one author's entries: Paul as child, from "die Kinder",
// and Paul as son are one person. Equal names with unrelated relations,
// such as a grandfather and a grandson of the same name, stay apart.
func mergeRelations(list []PersonCount) []PersonCount {
	out := make([]PersonCount, 0, len(list))
	for _, p := range list {
		merged := false
		for i := range out {
			o := &out[i]
			if !strings.EqualFold(o.Name, p.Name) {
				continue
			}
			if kin.Refines(p.Relation, o.Relation) {
				o.Relation = p.Relation
			} else if !kin.Refines(o.Relation, p.Relation) {
				continue
			}
			// Each count is of distinct entries; one entry naming the person
			// both ways is counted twice, which is rare enough to accept.
			o.Count += p.Count
			if p.Latest > o.Latest {
				o.Latest = p.Latest
			}
			merged = true
			break
		}
		if !merged {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b PersonCount) int {
		return cmp.Or(b.Count-a.Count, strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	return out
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

// Classification is what the model proposed for an entry, with Kind,
// Period, Places and Topics already cleaned up as package category
// describes.
type Classification struct {
	Title   string
	Mood    string
	Family  bool
	Persons []Person
	Kind    string
	Period  string
	Places  []string
	Topics  []string
}

func jsonList(list []string) string {
	if list == nil {
		list = []string{}
	}
	b, _ := json.Marshal(list)
	return string(b)
}

// SaveClassification stores the proposal both as suggestion and as the
// editable values, and puts the entry up for review. The editable persons
// get what the owner confirmed about them before (see person memory), and
// group mentions the owner confirmed are expanded to their members, which
// take precedence; the suggested persons stay as proposed, so corrections
// measure the model.
func (s *Store) SaveClassification(ctx context.Context, id int64, c Classification) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if c.Persons == nil {
		c.Persons = []Person{}
	}
	suggestedPersons, err := json.Marshal(c.Persons)
	if err != nil {
		return err
	}
	var userID int64
	err = tx.QueryRowContext(ctx, `SELECT coalesce(user_id, 0) FROM entries WHERE id = ?`, id).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	persons, err := applyMemory(ctx, tx, userID, c.Persons)
	if err != nil {
		return err
	}
	persons, used, err := expandGroups(ctx, tx, userID, persons)
	if err != nil {
		return err
	}
	pending, err := jsonGroups(used)
	if err != nil {
		return err
	}
	if !category.ValidKind(c.Kind) {
		c.Kind = category.KindDiary
	}
	if c.Kind == category.KindDiary {
		c.Period = ""
	}
	res, err := tx.ExecContext(ctx, `UPDATE entries SET title = ?, mood = ?, family = ?, suggested_mood = ?,
		suggested_family = ?, kind = ?, period = ?, suggested_kind = ?, suggested_period = ?, suggested_places = ?,
		suggested_topics = ?, suggested_persons = ?, pending_groups = ?, status = ?, error = '', updated_at = ?
		WHERE id = ?`,
		c.Title, c.Mood, c.Family, c.Mood, c.Family, c.Kind, c.Period, c.Kind, c.Period, jsonList(c.Places),
		jsonList(c.Topics), string(suggestedPersons), pending, StatusReview, s.stamp(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := replacePersons(ctx, tx, id, persons); err != nil {
		return err
	}
	if err := replaceCategories(ctx, tx, id, c.Places, c.Topics); err != nil {
		return err
	}
	return tx.Commit()
}

func replaceCategories(ctx context.Context, tx *sql.Tx, id int64, places, topics []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM entry_places WHERE entry_id = ?`, id); err != nil {
		return err
	}
	for i, p := range places {
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry_places (entry_id, position, name) VALUES (?, ?, ?)`,
			id, i, p); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM entry_topics WHERE entry_id = ?`, id); err != nil {
		return err
	}
	for _, t := range topics {
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry_topics (entry_id, topic) VALUES (?, ?)`,
			id, t); err != nil {
			return err
		}
	}
	return nil
}

// jsonGroups encodes pending groups for the database, NULL for none.
func jsonGroups(groups []GroupSplit) (any, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(groups)
	return string(b), err
}

func replacePersons(ctx context.Context, tx *sql.Tx, id int64, persons []Person) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM entry_persons WHERE entry_id = ?`, id); err != nil {
		return err
	}
	for i, p := range persons {
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry_persons (entry_id, position, mention, name, relation,
			group_mention) VALUES (?, ?, ?, ?, ?, ?)`, id, i, p.Mention, p.Name, p.Relation, p.Group); err != nil {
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

// RequeueFailed sends every failed entry of the user back to processing,
// to the classifier when the transcript survived. It returns how many.
func (s *Store) RequeueFailed(ctx context.Context, userID int64) (int64, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE entries
		SET status = CASE WHEN transcript = '' THEN ? ELSE ? END, error = '', updated_at = ?
		WHERE user_id = ? AND status = ?`, StatusQueued, StatusTranscribed, s.stamp(), userID, StatusFailed)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

var errProcessing = conflict("entry_processing", nil, "the entry is still being processed")

// EntryInput is what the owner can change on an entry. An empty Kind
// means a diary entry, whose Period is dropped. Groups replaces the
// entry's pending groups; nil keeps them, so that a client which does not
// know about groups cannot drop them.
type EntryInput struct {
	// RecordedAt, RFC 3339, moves the entry to another day; empty keeps it.
	RecordedAt string       `json:"recordedAt,omitempty"`
	Title      string       `json:"title"`
	Text       string       `json:"text"`
	Mood       string       `json:"mood"`
	Family     bool         `json:"family"`
	Shared     bool         `json:"shared"`
	Persons    []Person     `json:"persons"`
	Kind       string       `json:"kind"`
	Period     string       `json:"period"`
	Places     []string     `json:"places"`
	Topics     []string     `json:"topics"`
	Groups     []GroupSplit `json:"groups"`
}

func unknownKind(k string) error {
	return invalid("unknown_kind", map[string]any{"kind": k}, "unknown kind %q", k)
}

func unknownTopic(t string) error {
	return invalid("unknown_topic", map[string]any{"topic": t}, "unknown topic %q", t)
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
		p.Group = strings.Join(strings.Fields(p.Group), " ")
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
	if in.Groups != nil {
		groups, err := cleanSplits(in.Groups)
		if err != nil {
			return err
		}
		in.Groups = groups
	}
	return in.validateCategories()
}

func (in *EntryInput) validateCategories() error {
	if in.Kind == "" {
		in.Kind = category.KindDiary
	}
	if !category.ValidKind(in.Kind) {
		return unknownKind(in.Kind)
	}
	period, err := category.NormalizePeriod(in.Period)
	if err != nil {
		return invalid("invalid_period", map[string]any{"period": in.Period}, "period %q is not a GEDCOM date",
			in.Period)
	}
	in.Period = period
	if in.Kind == category.KindDiary {
		in.Period = ""
	}
	topics, unknown := category.CleanTopics(in.Topics)
	if unknown != "" {
		return unknownTopic(unknown)
	}
	if len(topics) > category.MaxTopics {
		return invalid("too_many_topics", map[string]any{"max": category.MaxTopics}, "at most %d topics",
			category.MaxTopics)
	}
	in.Topics = topics
	in.Places = category.CleanPlaces(in.Places)
	for _, p := range in.Places {
		if len([]rune(p)) > category.MaxPlaceLength {
			return invalid("place_too_long", map[string]any{"max": category.MaxPlaceLength},
				"place names have at most %d characters", category.MaxPlaceLength)
		}
	}
	if len(in.Places) > category.MaxPlaces {
		return invalid("too_many_places", map[string]any{"max": category.MaxPlaces}, "at most %d places",
			category.MaxPlaces)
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
	recorded := e.RecordedAt
	if in.RecordedAt != "" {
		if recorded, err = s.validRecordedAt(in.RecordedAt); err != nil {
			return Entry{}, err
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE entries SET title = ?, text = ?, mood = ?, family = ?, shared = ?,
		kind = ?, period = ?, recorded_at = ?, updated_at = ? WHERE id = ? AND status NOT IN (?, ?)`, in.Title,
		in.Text, in.Mood, in.Family, in.Shared, in.Kind, in.Period, recorded, s.stamp(), id, StatusQueued,
		StatusTranscribed)
	if err != nil {
		return Entry{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Entry{}, errProcessing
	}
	if err := replacePersons(ctx, tx, id, in.Persons); err != nil {
		return Entry{}, err
	}
	if err := replaceCategories(ctx, tx, id, in.Places, in.Topics); err != nil {
		return Entry{}, err
	}
	if e.Status == StatusConfirmed {
		if err := correctMemory(ctx, tx, userID, e.Persons, in.Persons, s.stamp()); err != nil {
			return Entry{}, err
		}
	}
	// A confirmed entry has taught the memory already; splits made later
	// are kept in its persons only.
	if in.Groups != nil && e.Status != StatusConfirmed {
		pending, err := jsonGroups(withSources(in.Groups, e.PendingGroups))
		if err != nil {
			return Entry{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE entries SET pending_groups = ? WHERE id = ?`, pending,
			id); err != nil {
			return Entry{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	return s.Entry(ctx, id)
}

// Confirm marks one of the user's reviewed entries as final and remembers
// the relations and names of its persons, and the group mentions split in
// it, for the user's next entries.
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
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return e, err
		}
		defer tx.Rollback()
		now := s.stamp()
		// The status condition keeps a requeue between the check above and
		// this update from being overwritten.
		res, err := tx.ExecContext(ctx, `UPDATE entries SET status = ?, confirmed_at = ?, updated_at = ?,
			pending_groups = NULL WHERE id = ? AND status = ?`, StatusConfirmed, now, now, id, StatusReview)
		if err != nil {
			return e, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return e, conflict("not_in_review", nil, "only entries in review can be confirmed")
		}
		if err := remember(ctx, tx, userID, e.Persons, e.PendingGroups, now); err != nil {
			return e, err
		}
		if err := rememberGroups(ctx, tx, userID, e.PendingGroups, now); err != nil {
			return e, err
		}
		if err := tx.Commit(); err != nil {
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

// YearCount is how many diary entries a user recorded in a year.
type YearCount struct {
	Year    int `json:"year"`
	Entries int `json:"entries"`
}

// DiaryYears counts a user's diary entries per year, oldest year first.
// offset is the user's offset from UTC, so New Year's Eve stays in its
// year.
func (s *Store) DiaryYears(ctx context.Context, userID int64, offset time.Duration) ([]YearCount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT CAST(strftime('%Y', recorded_at, ?) AS INTEGER) AS y, count(*)
		FROM entries WHERE user_id = ? AND kind = 'diary' GROUP BY y ORDER BY y`,
		fmt.Sprintf("%+d minutes", int(offset.Minutes())), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []YearCount{}
	for rows.Next() {
		var c YearCount
		if err := rows.Scan(&c.Year, &c.Entries); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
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

// clip cuts s to at most n characters.
func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// OnThisDay returns the user's confirmed entries recorded on the calendar
// day monthDay ("12-15") of years before year, newest first. offsetMinutes
// is the reader's offset from UTC, so that an entry recorded at half past
// midnight counts for the day the author lived it.
func (s *Store) OnThisDay(ctx context.Context, userID int64, monthDay string, year, offsetMinutes int) ([]Entry,
	error) {
	shift := fmt.Sprintf("%+d minutes", offsetMinutes)
	return s.queryEntries(ctx, `SELECT `+entryCols+entryFrom+` WHERE e.user_id = ? AND e.status = ?
		AND strftime('%m-%d', e.recorded_at, ?) = ? AND CAST(strftime('%Y', e.recorded_at, ?) AS INTEGER) < ?
		ORDER BY e.recorded_at DESC LIMIT 20`, userID, StatusConfirmed, shift, monthDay, shift, year)
}

// validRecordedAt checks a new date for an entry: from 1800, as old as a
// family's memories go, up to a day ahead of now for clocks that are off.
// It returns the time in UTC as stored.
func (s *Store) validRecordedAt(v string) (string, error) {
	at, err := time.Parse(time.RFC3339, v)
	if err != nil || at.Year() < 1800 || at.After(s.now().Add(24*time.Hour)) {
		return "", invalid("invalid_recorded_at", map[string]any{"recordedAt": v},
			"recordedAt: want an RFC 3339 time from 1800 up to now")
	}
	return at.UTC().Format(time.RFC3339), nil
}
