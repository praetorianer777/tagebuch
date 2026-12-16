package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/db"
	"github.com/praetorianer777/tagebuch/internal/store"
)

func setup(t *testing.T) (*store.Store, int64) {
	t.Helper()
	conn, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st := store.New(conn)
	u, err := st.CreateUser(context.Background(), store.UserInput{Username: "anna", Password: "geheim123"})
	if err != nil {
		t.Fatal(err)
	}
	return st, u.ID
}

func classified(t *testing.T, st *store.Store, userID int64, c store.Classification) store.Entry {
	t.Helper()
	ctx := context.Background()
	e, _, err := st.CreateEntry(ctx, store.NewEntry{UserID: userID, RecordedAt: time.Now(), AudioPath: "a.webm",
		AudioMime: "audio/webm"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveTranscript(ctx, e.ID, "Damals in Breslau."); err != nil {
		t.Fatal(err)
	}
	if c.Mood == "" {
		c.Mood = "positive"
	}
	if err := st.SaveClassification(ctx, e.ID, c); err != nil {
		t.Fatal(err)
	}
	e, err = st.Entry(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestClassificationKeepsSuggestions(t *testing.T) {
	st, uid := setup(t)
	ctx := context.Background()
	e := classified(t, st, uid, store.Classification{Kind: "memory", Period: "ABT 1940",
		Places: []string{"Breslau", "Oder"}, Topics: []string{"history", "family"}})
	if e.Kind != "memory" || e.Period != "ABT 1940" || e.SuggestedKind != "memory" || e.SuggestedPeriod != "ABT 1940" {
		t.Fatalf("kind/period: %+v", e)
	}
	if !reflect.DeepEqual(e.Places, []string{"Breslau", "Oder"}) ||
		!reflect.DeepEqual(e.SuggestedPlaces, []string{"Breslau", "Oder"}) {
		t.Fatalf("places %v suggested %v", e.Places, e.SuggestedPlaces)
	}
	// Topics come back in the order of category.Topics, suggestions as given.
	if !reflect.DeepEqual(e.Topics, []string{"family", "history"}) ||
		!reflect.DeepEqual(e.SuggestedTopics, []string{"history", "family"}) {
		t.Fatalf("topics %v suggested %v", e.Topics, e.SuggestedTopics)
	}

	in := store.EntryInput{Text: e.Text, Mood: "positive", Kind: "memory", Period: " bet 1960  and 1969 ",
		Places: []string{" Ostsee ", "ostsee", "Rügen"}, Topics: []string{"travel"}}
	got, err := st.UpdateEntry(ctx, e.ID, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Period != "BET 1960 AND 1969" || !reflect.DeepEqual(got.Places, []string{"Ostsee", "Rügen"}) ||
		!reflect.DeepEqual(got.Topics, []string{"travel"}) {
		t.Fatalf("after update: %+v", got)
	}
	if got.SuggestedPeriod != "ABT 1940" || !reflect.DeepEqual(got.SuggestedPlaces, []string{"Breslau", "Oder"}) {
		t.Fatalf("suggestions changed by an edit: %+v", got)
	}

	in.Kind = ""
	if got, err = st.UpdateEntry(ctx, e.ID, uid, in); err != nil || got.Kind != "diary" || got.Period != "" {
		t.Fatalf("diary keeps no period: %+v %v", got, err)
	}

	list, err := st.AllEntries(ctx, uid)
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0].Places, []string{"Ostsee", "Rügen"}) {
		t.Fatalf("all entries: %+v %v", list, err)
	}
}

func TestEntryBeforeCategories(t *testing.T) {
	st, uid := setup(t)
	e, _, err := st.CreateEntry(context.Background(), store.NewEntry{UserID: uid, RecordedAt: time.Now(),
		AudioPath: "a.webm", AudioMime: "audio/webm"})
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != "diary" || e.SuggestedKind != "" || e.Places == nil || e.Topics == nil ||
		e.SuggestedPlaces != nil || e.SuggestedTopics != nil {
		t.Fatalf("new entry: %+v", e)
	}
}

func TestUpdateValidatesCategories(t *testing.T) {
	st, uid := setup(t)
	e := classified(t, st, uid, store.Classification{})
	long := make([]rune, 101)
	for i := range long {
		long[i] = 'a'
	}
	for _, tc := range []struct {
		name   string
		change func(*store.EntryInput)
		code   string
		params map[string]any
	}{
		{"kind", func(in *store.EntryInput) { in.Kind = "story" }, "unknown_kind", map[string]any{"kind": "story"}},
		{"period", func(in *store.EntryInput) { in.Kind, in.Period = "memory", "1960-1969" }, "invalid_period",
			map[string]any{"period": "1960-1969"}},
		{"topic", func(in *store.EntryInput) { in.Topics = []string{"work", "war"} }, "unknown_topic",
			map[string]any{"topic": "war"}},
		{"topics", func(in *store.EntryInput) { in.Topics = []string{"work", "home", "hobby", "school"} },
			"too_many_topics", map[string]any{"max": 3}},
		{"places", func(in *store.EntryInput) { in.Places = []string{"a", "b", "c", "d", "e", "f"} },
			"too_many_places", map[string]any{"max": 5}},
		{"place", func(in *store.EntryInput) { in.Places = []string{string(long)} }, "place_too_long",
			map[string]any{"max": 100}},
	} {
		in := store.EntryInput{Text: e.Text, Mood: "positive"}
		tc.change(&in)
		_, err := st.UpdateEntry(context.Background(), e.ID, uid, in)
		var coded *store.Error
		if !errors.As(err, &coded) || !errors.Is(err, store.ErrInvalid) || coded.Code != tc.code ||
			!reflect.DeepEqual(coded.Params, tc.params) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// A diary entry drops a period even if it is not a valid date.
	in := store.EntryInput{Text: e.Text, Mood: "positive", Kind: "diary", Period: "ABT 1940",
		Places: []string{"a", "A", "b", "c", "d", "e"}}
	if got, err := st.UpdateEntry(context.Background(), e.ID, uid, in); err != nil || got.Period != "" ||
		len(got.Places) != 5 {
		t.Fatalf("diary with period, duplicate place: %+v %v", got, err)
	}
}

func TestFilterCategories(t *testing.T) {
	st, uid := setup(t)
	ctx := context.Background()
	classified(t, st, uid, store.Classification{Kind: "memory", Period: "1944", Places: []string{"Breslau"},
		Topics: []string{"history"}})
	classified(t, st, uid, store.Classification{Kind: "diary", Places: []string{"Leipzig", "Neue Welt"},
		Topics: []string{"work", "everyday"}})
	classified(t, st, uid, store.Classification{Kind: "memory", Topics: []string{"family", "history"}})

	for _, tc := range []struct {
		f    store.Filter
		want int
	}{
		{store.Filter{Kind: "memory"}, 2},
		{store.Filter{Kind: "diary"}, 1},
		{store.Filter{Topic: "history"}, 2},
		{store.Filter{Topic: "history", Kind: "diary"}, 0},
		{store.Filter{Place: "breslau"}, 1},
		{store.Filter{Place: " neue  WELT "}, 1},
		{store.Filter{Place: "Bres"}, 0},
		{store.Filter{Query: "leip"}, 1},
		{store.Filter{Query: "welt"}, 1},
	} {
		tc.f.UserID = uid
		list, err := st.ListEntries(ctx, tc.f)
		if err != nil || len(list) != tc.want {
			t.Errorf("%+v: %d entries, want %d (%v)", tc.f, len(list), tc.want, err)
		}
	}
	list, err := st.ListEntries(ctx, store.Filter{UserID: uid})
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %v", err)
	}
	for _, e := range list {
		if len(e.Topics) == 0 {
			t.Errorf("entry %d listed without topics", e.ID)
		}
	}
	if !reflect.DeepEqual(list[1].Places, []string{"Leipzig", "Neue Welt"}) ||
		!reflect.DeepEqual(list[1].Topics, []string{"work", "everyday"}) {
		t.Errorf("second entry: %v %v", list[1].Places, list[1].Topics)
	}

	for _, f := range []store.Filter{{UserID: uid, Kind: "story"}, {UserID: uid, Topic: "war"}} {
		if _, err := st.ListEntries(ctx, f); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%+v: %v", f, err)
		}
	}
}

func TestPatternsCanBeDismissed(t *testing.T) {
	st, uid := setup(t)
	ctx := context.Background()
	for _, period := range []string{"1962", "1965", "1985"} {
		e := classified(t, st, uid, store.Classification{Kind: "memory", Period: period})
		if _, err := st.Confirm(ctx, e.ID, uid); err != nil {
			t.Fatal(err)
		}
	}
	first := func() string {
		t.Helper()
		p, err := st.Patterns(ctx, uid, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Patterns) == 0 {
			return ""
		}
		return p.Patterns[0].Key
	}
	if got := first(); got != "decade_gap:1970" {
		t.Fatalf("first: %q", got)
	}
	if err := st.DismissPattern(ctx, uid, "decade_gap:1970"); err != nil {
		t.Fatal(err)
	}
	if got := first(); got != "decade_gap:1990" {
		t.Fatalf("after dismissing: %q", got)
	}
	if err := st.DismissPattern(ctx, uid, "kind:decade_gap"); err != nil {
		t.Fatal(err)
	}
	if got := first(); got != "" {
		t.Fatalf("kind off: %q", got)
	}
	if err := st.RestorePatterns(ctx, uid); err != nil {
		t.Fatal(err)
	}
	if got := first(); got != "decade_gap:1970" {
		t.Fatalf("restored: %q", got)
	}
}
