package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/ai"
	"github.com/praetorianer777/tagebuch/internal/db"
	"github.com/praetorianer777/tagebuch/internal/store"
)

type sttFunc func() (string, error)

func (f sttFunc) Transcribe(context.Context, string, string) (string, error) { return f() }

type llmFunc func() (ai.Result, error)

func (f llmFunc) Classify(context.Context, string) (ai.Result, error) { return f() }

func setup(t *testing.T, stt sttFunc, llm llmFunc) (*Worker, *store.Store, int64) {
	t.Helper()
	conn, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st := store.New(conn)
	u, err := st.CreateUser(context.Background(), store.UserInput{Username: "anna", Password: "geheim123"})
	if err != nil {
		t.Fatal(err)
	}
	e, _, err := st.CreateEntry(context.Background(), store.NewEntry{UserID: u.ID, RecordedAt: time.Now(),
		AudioPath: "a.webm", AudioMime: "audio/webm"})
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(st, func(rel string) string { return rel }, stt, llm, log), st, e.ID
}

func TestUnavailableKeepsEntryQueued(t *testing.T) {
	w, st, id := setup(t,
		func() (string, error) { return "", fmt.Errorf("transcription: %w: down", ai.ErrUnavailable) },
		func() (ai.Result, error) { return ai.Result{}, nil })
	if _, err := w.Step(context.Background()); !errors.Is(err, ai.ErrUnavailable) {
		t.Fatalf("got %v", err)
	}
	e, _ := st.Entry(context.Background(), id)
	if e.Status != store.StatusQueued {
		t.Fatalf("status %s, want queued", e.Status)
	}
}

func TestBadAnswerFailsAndRetryClassifiesAgain(t *testing.T) {
	calls := 0
	w, st, id := setup(t,
		func() (string, error) { return "Mama hat angerufen.", nil },
		func() (ai.Result, error) {
			calls++
			if calls == 1 {
				return ai.Result{}, errors.New("model answer is not the expected JSON")
			}
			return ai.Result{Mood: "positive", Family: true, Persons: []ai.Mention{{Mention: "Mama"}, {Mention: "Mama"}},
				Kind: "memory", Period: "1975", Places: []string{"Dresden"}, Topics: []string{"family"}}, nil
		})
	ctx := context.Background()
	for range 2 {
		if _, err := w.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	e, _ := st.Entry(ctx, id)
	if e.Status != store.StatusFailed || e.Transcript != "Mama hat angerufen." {
		t.Fatalf("after failure: %+v", e)
	}
	if err := st.Requeue(ctx, id, e.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Step(ctx); err != nil {
		t.Fatal(err)
	}
	e, _ = st.Entry(ctx, id)
	if e.Status != store.StatusReview || len(e.Persons) != 1 || e.Persons[0].Relation != "mother" {
		t.Fatalf("after retry: %+v", e)
	}
	if e.Kind != "memory" || e.SuggestedKind != "memory" || e.Period != "1975" || e.SuggestedPeriod != "1975" ||
		len(e.SuggestedPlaces) != 1 || e.Places[0] != "Dresden" || len(e.SuggestedTopics) != 1 ||
		e.Topics[0] != "family" {
		t.Fatalf("categories after retry: %+v", e)
	}
}

func TestEmptyTranscriptFails(t *testing.T) {
	w, st, id := setup(t,
		func() (string, error) { return "", nil },
		func() (ai.Result, error) { return ai.Result{}, nil })
	if _, err := w.Step(context.Background()); err != nil {
		t.Fatal(err)
	}
	e, _ := st.Entry(context.Background(), id)
	if e.Status != store.StatusFailed || e.Error == "" {
		t.Fatalf("got %+v", e)
	}
}

func TestPersonMemoryBeatsWordList(t *testing.T) {
	w, st, id := setup(t,
		func() (string, error) { return "Oma und Tante Inge waren da.", nil },
		func() (ai.Result, error) {
			return ai.Result{Mood: "positive", Persons: []ai.Mention{{Mention: "Oma"}, {Mention: "Tante Inge"}}}, nil
		})
	ctx := context.Background()
	for range 2 {
		if _, err := w.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	e, _ := st.Entry(ctx, id)
	if e.Persons[0].Relation != "grandmother" || e.Persons[1].Name != "Inge" || e.Persons[1].Relation != "aunt" {
		t.Fatalf("first entry: %+v", e.Persons)
	}
	confirmed := []store.Person{{Mention: "Oma", Name: "Hilde", Relation: "great-grandmother"},
		{Mention: "Tante Inge", Name: "Inge", Relation: "mother-in-law"}}
	if _, err := st.UpdateEntry(ctx, id, e.UserID, store.EntryInput{Text: e.Text, Mood: "positive",
		Persons: confirmed}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Confirm(ctx, id, e.UserID); err != nil {
		t.Fatal(err)
	}

	next, _, err := st.CreateEntry(ctx, store.NewEntry{UserID: e.UserID, RecordedAt: time.Now(),
		AudioPath: "b.webm", AudioMime: "audio/webm"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := w.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	next, _ = st.Entry(ctx, next.ID)
	if next.Status != store.StatusReview || len(next.Persons) != 2 {
		t.Fatalf("second entry: %+v", next)
	}
	if next.Persons[0] != confirmed[0] || next.Persons[1] != confirmed[1] {
		t.Fatalf("memory not applied: %+v", next.Persons)
	}
	if next.SuggestedPersons[0].Relation != "grandmother" || next.SuggestedPersons[0].Name != "" ||
		next.SuggestedPersons[1].Relation != "aunt" {
		t.Fatalf("suggestion changed by the memory: %+v", next.SuggestedPersons)
	}
}

func TestGroupExpandsInNextEntry(t *testing.T) {
	w, st, id := setup(t,
		func() (string, error) { return "Die Kinder waren mit Oma im Zoo.", nil },
		func() (ai.Result, error) {
			return ai.Result{Mood: "positive", Persons: []ai.Mention{{Mention: "Die Kinder"}, {Mention: "Oma"}}}, nil
		})
	ctx := context.Background()
	for range 2 {
		if _, err := w.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	e, _ := st.Entry(ctx, id)
	if len(e.Persons) != 2 || e.Persons[0].Relation != "child" {
		t.Fatalf("first entry: %+v", e.Persons)
	}
	kids := []store.GroupMember{{Name: "Greta", Relation: "daughter"}, {Name: "Max", Relation: "son"}}
	split := []store.Person{
		{Mention: "Die Kinder", Name: "Greta", Relation: "daughter", Group: "Die Kinder"},
		{Mention: "Die Kinder", Name: "Max", Relation: "son", Group: "Die Kinder"},
		e.Persons[1],
	}
	if _, err := st.UpdateEntry(ctx, id, e.UserID, store.EntryInput{Text: e.Text, Mood: "positive", Persons: split,
		Groups: []store.GroupSplit{{Mention: "Die Kinder", Members: kids}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Confirm(ctx, id, e.UserID); err != nil {
		t.Fatal(err)
	}

	next, _, err := st.CreateEntry(ctx, store.NewEntry{UserID: e.UserID, RecordedAt: time.Now(),
		AudioPath: "b.webm", AudioMime: "audio/webm"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := w.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	next, _ = st.Entry(ctx, next.ID)
	if next.Status != store.StatusReview || len(next.Persons) != 3 || next.Persons[0] != split[0] ||
		next.Persons[1] != split[1] || next.Persons[2].Mention != "Oma" {
		t.Fatalf("group not expanded: %+v", next.Persons)
	}
	if len(next.SuggestedPersons) != 2 || next.SuggestedPersons[0].Relation != "child" ||
		next.SuggestedPersons[0].Group != "" {
		t.Fatalf("suggestion changed by the group: %+v", next.SuggestedPersons)
	}
}

type promptSTT struct {
	prompts *[]string
	echo    bool
}

func (p promptSTT) Transcribe(_ context.Context, _, prompt string) (string, error) {
	*p.prompts = append(*p.prompts, prompt)
	if p.echo && prompt != "" {
		return " marie! ", nil
	}
	return "Heute mit Marie im Park.", nil
}

func TestTranscriptionGetsTheAuthorsNames(t *testing.T) {
	var prompts []string
	w, st, _ := setup(t, nil, func() (ai.Result, error) { return ai.Result{}, nil })
	w.Transcriber = promptSTT{prompts: &prompts}
	ctx := context.Background()
	if _, err := w.Step(ctx); err != nil {
		t.Fatal(err)
	}
	first, err := st.NextWork(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveClassification(ctx, first.ID, store.Classification{Mood: "positive", Kind: "diary",
		Persons: []store.Person{{Mention: "Marie", Relation: "partner"}}}); err != nil {
		t.Fatal(err)
	}
	first, _ = st.Entry(ctx, first.ID)
	in := store.EntryInput{Text: first.Text, Mood: first.Mood, Kind: first.Kind, Family: true,
		Persons: []store.Person{{Mention: "Marie", Name: "Marie", Relation: "partner"}}}
	if _, err := st.UpdateEntry(ctx, first.ID, first.UserID, in); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Confirm(ctx, first.ID, first.UserID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.CreateEntry(ctx, store.NewEntry{UserID: first.UserID, RecordedAt: time.Now(),
		AudioPath: "b.webm", AudioMime: "audio/webm"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if len(prompts) != 2 || prompts[0] != "" || prompts[1] != "Marie." {
		t.Fatalf("prompts: %q", prompts)
	}

	// Whisper repeating the names on a silent recording is no speech.
	w.Transcriber = promptSTT{prompts: &prompts, echo: true}
	third, _, err := st.CreateEntry(ctx, store.NewEntry{UserID: first.UserID, RecordedAt: time.Now(),
		AudioPath: "c.webm", AudioMime: "audio/webm"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := w.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := st.Entry(ctx, third.ID); got.Status != store.StatusFailed {
		t.Fatalf("echoed prompt: status %s, text %q", got.Status, got.Text)
	}
}

func TestClassifierTextNamesTheQuestion(t *testing.T) {
	if got := classifierText(store.Entry{Text: "Heute war schön."}); got != "Heute war schön." {
		t.Errorf("without a question: %q", got)
	}
	got := classifierText(store.Entry{Text: "Das war 1985.", Prompt: "Wie war dein erster Schultag?"})
	if got != "(Answering the question: Wie war dein erster Schultag?)\nDas war 1985." {
		t.Errorf("with a question: %q", got)
	}
}
