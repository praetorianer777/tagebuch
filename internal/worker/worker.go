// Package worker transcribes and classifies queued entries in the
// background, one at a time, so that a CPU-only server stays usable.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"github.com/praetorianer777/tagebuch/internal/ai"
	"github.com/praetorianer777/tagebuch/internal/kin"
	"github.com/praetorianer777/tagebuch/internal/store"
)

// Transcriber turns a recording into text; prompt is a hint such as the
// names the speaker uses.
type Transcriber interface {
	Transcribe(ctx context.Context, path, prompt string) (string, error)
}

// promptNames is how many names a recording's hint carries: Whisper reads
// only about 220 tokens of prompt, and a long list of names makes it hear
// them where none was said.
const promptNames = 40

// Classifier proposes mood, family, persons, kind, period, places and
// topics for a text.
type Classifier interface {
	Classify(ctx context.Context, text string) (ai.Result, error)
}

// Reviewer writes the summary of a week's entries.
type Reviewer interface {
	Review(ctx context.Context, entries []ai.DiaryEntry) (string, error)
}

// Worker processes the queue.
type Worker struct {
	Store       *store.Store
	AudioPath   func(rel string) string
	Transcriber Transcriber
	Classifier  Classifier
	// Reviewer, if set, writes a review of each finished week once it is
	// over; Location says where weeks begin and Now what time it is (nil
	// means time.Now).
	Reviewer Reviewer
	Location *time.Location
	Now      func() time.Time
	Log      *slog.Logger
	// Backoff is how long to wait after a service was unavailable.
	Backoff time.Duration

	wake chan struct{}
}

// New creates a worker.
func New(st *store.Store, audioPath func(string) string, t Transcriber, c Classifier, log *slog.Logger) *Worker {
	return &Worker{Store: st, AudioPath: audioPath, Transcriber: t, Classifier: c, Log: log,
		Backoff: time.Minute, wake: make(chan struct{}, 1)}
}

// Wake tells the worker there is new work.
func (w *Worker) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run processes entries until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	for {
		worked, err := w.Step(ctx)
		if ctx.Err() != nil {
			return
		}
		var wait time.Duration
		switch {
		case errors.Is(err, ai.ErrUnavailable):
			w.Log.Warn("service unavailable, retrying later", "err", err, "in", w.Backoff)
			wait = w.Backoff
		case err != nil:
			w.Log.Error("worker", "err", err)
			wait = w.Backoff
		case worked:
			continue
		default:
			// The periodic check also covers entries whose Wake was missed.
			wait = 5 * time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		case <-time.After(wait):
		}
	}
}

// Step processes one stage of the oldest waiting entry. It reports whether
// there was anything to do; an error means a service was unavailable or
// the database failed, while problems with the entry itself mark it failed.
func (w *Worker) Step(ctx context.Context) (bool, error) {
	e, err := w.Store.NextWork(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return w.review(ctx)
	}
	if err != nil {
		return false, err
	}
	switch e.Status {
	case store.StatusQueued:
		names, err := w.Store.SpokenNames(ctx, e.UserID, promptNames)
		if err != nil {
			return true, err
		}
		start := time.Now()
		prompt := namesPrompt(names)
		text, err := w.Transcriber.Transcribe(ctx, w.AudioPath(e.AudioPath), prompt)
		if err != nil {
			return true, w.fail(ctx, e, err)
		}
		w.Log.Info("transcribed", "entry", e.ID, "secs", time.Since(start).Round(time.Second), "chars", len(text))
		// On silence Whisper may just repeat its prompt.
		if text == "" || (prompt != "" && sameWords(text, prompt)) {
			return true, w.Store.Fail(ctx, e.ID, "No speech was recognised in the recording.")
		}
		return true, w.Store.SaveTranscript(ctx, e.ID, text)
	case store.StatusTranscribed:
		start := time.Now()
		res, err := w.Classifier.Classify(ctx, classifierText(e))
		if err != nil {
			return true, w.fail(ctx, e, err)
		}
		w.Log.Info("classified", "entry", e.ID, "secs", time.Since(start).Round(time.Second), "mood", res.Mood,
			"kind", res.Kind)
		return true, w.Store.SaveClassification(ctx, e.ID, classification(res))
	}
	return false, nil
}

func (w *Worker) fail(ctx context.Context, e store.Entry, err error) error {
	if errors.Is(err, ai.ErrUnavailable) || ctx.Err() != nil {
		return err
	}
	w.Log.Warn("entry failed", "entry", e.ID, "err", err)
	return w.Store.Fail(ctx, e.ID, err.Error())
}

func classification(r ai.Result) store.Classification {
	c := store.Classification{Title: r.Title, Mood: r.Mood, Family: r.Family, Persons: []store.Person{},
		Kind: r.Kind, Period: r.Period, Places: r.Places, Topics: r.Topics}
	seen := map[string]bool{}
	for _, m := range r.Persons {
		if m.Mention == "" || seen[m.Mention] {
			continue
		}
		seen[m.Mention] = true
		p := store.Person{Mention: m.Mention, Relation: kin.RelationOf(m.Mention)}
		if m.Name != nil && strings.TrimSpace(*m.Name) != "" {
			p.Name = strings.TrimSpace(*m.Name)
		} else {
			p.Name = kin.NameOf(m.Mention)
		}
		c.Persons = append(c.Persons, p)
	}
	return c
}

// namesPrompt writes names the way they would appear in a transcript, so
// Whisper takes them as earlier speech rather than as an instruction.
func namesPrompt(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return strings.Join(names, ", ") + "."
}

func sameWords(a, b string) bool {
	words := func(s string) string {
		return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}), " ")
	}
	return words(a) == words(b)
}

// classifierText is the entry as the model sees it: an answer to one of the
// app's questions ("What was your first day at school like?") is often a
// memory only the question makes clear.
func classifierText(e store.Entry) string {
	if e.Prompt == "" {
		return e.Text
	}
	return "(Answering the question: " + e.Prompt + ")\n" + e.Text
}

// review queues the review of last week once it is over and writes the
// oldest pending one. Entries come first: a review waits while recordings
// are being processed.
func (w *Worker) review(ctx context.Context) (bool, error) {
	if w.Reviewer == nil {
		return false, nil
	}
	loc := w.Location
	if loc == nil {
		loc = time.Local
	}
	now := time.Now
	if w.Now != nil {
		now = w.Now
	}
	lastWeek := store.WeekStart(now().In(loc)).AddDate(0, 0, -7).Format(time.DateOnly)
	if _, err := w.Store.QueueReviews(ctx, lastWeek, loc); err != nil {
		return false, err
	}
	r, err := w.Store.NextReview(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	entries, err := w.Store.WeekEntries(ctx, r.UserID, r.Week, loc)
	if err != nil {
		return true, err
	}
	if len(entries) == 0 {
		return true, w.Store.SaveReview(ctx, r.UserID, r.Week, "", 0)
	}
	in := make([]ai.DiaryEntry, 0, len(entries))
	for _, e := range entries {
		at, _ := time.Parse(time.RFC3339, e.RecordedAt)
		in = append(in, ai.DiaryEntry{RecordedAt: at.In(loc), Title: e.Title, Text: e.Text, Mood: e.Mood})
	}
	start := time.Now()
	text, err := w.Reviewer.Review(ctx, in)
	if errors.Is(err, ai.ErrUnavailable) || ctx.Err() != nil {
		return true, err
	}
	if err != nil {
		w.Log.Warn("weekly review failed", "user", r.UserID, "week", r.Week, "err", err)
		return true, w.Store.FailReview(ctx, r.UserID, r.Week, err.Error())
	}
	w.Log.Info("weekly review", "user", r.UserID, "week", r.Week, "entries", len(entries),
		"secs", time.Since(start).Round(time.Second))
	return true, w.Store.SaveReview(ctx, r.UserID, r.Week, text, len(entries))
}
