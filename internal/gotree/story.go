// Package gotree prepares the hand-over of confirmed family entries to
// GoTree, the family tree app, as stories, and talks to GoTree's API.
// docs/gotree-bridge.md describes the flow and the API contract.
package gotree

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/praetorianer777/tagebuch/internal/category"
	"github.com/praetorianer777/tagebuch/internal/kin"
	"github.com/praetorianer777/tagebuch/internal/store"
)

// Story kinds and privacy values, as GoTree defines them.
const (
	KindDiary      = "diary"
	KindMemory     = "memory"
	PrivacyPrivate = "private"
	PrivacyFamily  = "family"
)

// GoTree's limits for a story.
const (
	maxTitle = 200
	maxText  = 200000
)

// ErrNotEligible is returned for entries that are not handed over: only
// confirmed family entries are.
var ErrNotEligible = errors.New("only confirmed family entries go to GoTree")

// Link is a person, family or event in GoTree a story is about.
type Link struct {
	EntityType string `json:"entityType"`
	EntityID   int64  `json:"entityId"`
}

// Story is what Tagebuch sends to GoTree for one entry: GoTree's story
// input plus ExternalID, which makes sending the same entry again replace
// the story instead of adding a second one.
type Story struct {
	ExternalID string `json:"externalId"`
	Title      string `json:"title"`
	// Text is GoTree Markdown; the entry's text goes in unchanged.
	Text string `json:"text"`
	// Date is a GEDCOM date: the recording day ("11 DEC 2026") for a
	// diary entry, the period ("ABT 1940") for a memory, empty for a
	// memory whose period is unknown.
	Date     string `json:"date"`
	Kind     string `json:"kind"`
	Mood     string `json:"mood"`
	Privacy  string `json:"privacy"`
	AuthorID *int64 `json:"authorId"`
	Links    []Link `json:"links"`
}

// Recording is the metadata of the entry's audio file in GoTree's media
// library, which carries the entry's text as its transcript.
type Recording struct {
	Title       string `json:"title"`
	Date        string `json:"date"`
	Description string `json:"description"`
	Transcript  string `json:"transcript"`
}

// Mention is a person of an entry, as GoTree person search needs it.
type Mention struct {
	Name     string
	Relation string
}

// Mapping holds what FromEntry needs beyond the entry itself.
type Mapping struct {
	// Source identifies this Tagebuch installation in external ids.
	Source string
	// Location is the time zone the entry's date is taken in; nil means
	// UTC.
	Location *time.Location
	// AuthorID is the GoTree person of the entry's author; 0 if the
	// account is not linked to one.
	AuthorID int64
	// Persons are the mentions already matched to GoTree persons; the
	// others are left out of the story's links.
	Persons map[Mention]int64
}

// ExternalID is the stable id of an entry in GoTree.
func ExternalID(source string, entryID int64) string {
	return fmt.Sprintf("tagebuch:%s:%d", source, entryID)
}

// ChoiceKey is the key under which an account's pick of a GoTree person
// for a mention is remembered. The relation is part of it, so that Greta the
// daughter and Greta the cousin stay apart.
func ChoiceKey(m Mention) string {
	return store.MemoryKey(m.Name) + "|" + m.Relation
}

// UploadName is the file name a recording is sent to GoTree under. GoTree
// takes a WebM file for a video unless its name ends in .weba.
func UploadName(audioPath, mime string) string {
	base := filepath.Base(audioPath)
	if mime == "audio/webm" {
		return strings.TrimSuffix(base, filepath.Ext(base)) + ".weba"
	}
	return base
}

// Eligible reports whether an entry may be handed over.
func Eligible(e store.Entry) bool {
	return e.Status == store.StatusConfirmed && e.Family
}

// Mentions lists the entry's people to look up in GoTree, without
// duplicates. Pets are not in the tree, and a mention with neither name
// nor relation gives a search nothing to go on.
func Mentions(e store.Entry) []Mention {
	var out []Mention
	for _, p := range e.Persons {
		m := Mention{Name: strings.Join(strings.Fields(p.Name), " "), Relation: p.Relation}
		if m.Relation == "" {
			m.Relation = kin.Unknown
		}
		if m.Relation == "pet" || (m.Name == "" && (m.Relation == kin.Unknown || m.Relation == "other")) {
			continue
		}
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// FromEntry builds the story for an eligible entry.
func FromEntry(e store.Entry, m Mapping) (Story, error) {
	if !Eligible(e) {
		return Story{}, ErrNotEligible
	}
	if m.Source == "" {
		return Story{}, errors.New("gotree: no source for the external id")
	}
	date, err := gedcomDate(e.RecordedAt, m.Location)
	if err != nil {
		return Story{}, err
	}
	kind := KindDiary
	if e.Kind == category.KindMemory {
		kind, date = KindMemory, e.Period
	}
	text := strings.TrimSpace(e.Text)
	if utf8.RuneCountInString(text) > maxText {
		return Story{}, fmt.Errorf("gotree: entry %d is longer than GoTree allows", e.ID)
	}
	title := clip(strings.Join(strings.Fields(e.Title), " "), maxTitle)
	if title == "" {
		title = clip(strings.Join(strings.Fields(text), " "), 80)
	}
	if title == "" {
		return Story{}, fmt.Errorf("gotree: entry %d has neither title nor text", e.ID)
	}
	mood := ""
	if slices.Contains(store.Moods, e.Mood) {
		mood = e.Mood
	}
	privacy := PrivacyPrivate
	if e.Shared {
		privacy = PrivacyFamily
	}
	s := Story{
		ExternalID: ExternalID(m.Source, e.ID),
		Title:      title,
		Text:       text,
		Date:       date,
		Kind:       kind,
		Mood:       mood,
		Privacy:    privacy,
		Links:      []Link{},
	}
	if m.AuthorID != 0 {
		id := m.AuthorID
		s.AuthorID = &id
	}
	for _, mention := range Mentions(e) {
		id, ok := m.Persons[mention]
		if !ok || id == 0 {
			continue
		}
		l := Link{EntityType: "person", EntityID: id}
		if !slices.Contains(s.Links, l) {
			s.Links = append(s.Links, l)
		}
	}
	return s, nil
}

// RecordingFromEntry builds the media metadata for the entry's audio. The
// transcript is the author's corrected text: Whisper's own misheard names
// such as "Schürgen" for "Jürgen" have no use next to the recording itself.
// The date is the recording day in loc (nil means UTC), also for a memory,
// whose story is dated by the period it tells of.
func RecordingFromEntry(e store.Entry, s Story, loc *time.Location) Recording {
	date, err := gedcomDate(e.RecordedAt, loc)
	if err != nil {
		date = ""
	}
	return Recording{
		Title:      s.Title,
		Date:       date,
		Transcript: s.Text,
	}
}

// gedcomDate gives the day an entry was recorded on. The day is taken in
// loc, not UTC: a recording made at half past midnight in Berlin belongs
// to that day, not the one before.
func gedcomDate(recordedAt string, loc *time.Location) (string, error) {
	t, err := time.Parse(time.RFC3339, recordedAt)
	if err != nil {
		return "", fmt.Errorf("gotree: recording time %q: %w", recordedAt, err)
	}
	if loc == nil {
		loc = time.UTC
	}
	return strings.ToUpper(t.In(loc).Format("2 Jan 2006")), nil
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)[:n]
	if i := strings.LastIndexByte(string(r), ' '); i > 0 {
		return strings.TrimRight(string(r)[:i], " ,;:.-") + "…"
	}
	return string(r[:n-1]) + "…"
}
