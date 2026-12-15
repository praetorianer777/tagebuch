package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func TestSearch(t *testing.T) {
	st, uid := setup(t)
	ctx := context.Background()
	a := classified(t, st, uid, store.Classification{Places: []string{"Leipzig"}})
	if _, err := st.UpdateEntry(ctx, a.ID, uid, store.EntryInput{Title: "Besuch", Mood: "positive",
		Text:    "Heute war Jürgen zum Übernachten da. Marie ist umgezogen, wir freuen uns sehr.",
		Persons: []store.Person{{Mention: "mein Bruder", Name: "Jürgen", Relation: "brother"}},
		Places:  []string{"Leipzig"}}); err != nil {
		t.Fatal(err)
	}
	b := classified(t, st, uid, store.Classification{})

	search := func(q string) []store.Entry {
		t.Helper()
		list, err := st.ListEntries(ctx, store.Filter{UserID: uid, Query: q})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		return list
	}
	for q, want := range map[string]int{
		"jurgen":            1,
		"JÜRGEN":            1,
		"mar umgez":        1,
		"marie breslau":    0,
		"bruder":           1,
		"leipzig":          1,
		"breslau":          1,
		"damals":           1,
		`"NEAR(x` + "\x00": 0,
		"AND":              0,
		"ü":                1,
	} {
		if got := len(search(q)); got != want {
			t.Errorf("%q: %d entries, want %d", q, got, want)
		}
	}

	list := search("umgezogen")
	if len(list) != 1 || !strings.Contains(list[0].Snippet, store.MarkStart+"umgezogen"+store.MarkEnd) {
		t.Fatalf("snippet: %+v", list)
	}
	if list := search("bruder"); list[0].Snippet != "" {
		t.Errorf("snippet without a match in the text: %q", list[0].Snippet)
	}

	if _, err := st.UpdateEntry(ctx, a.ID, uid, store.EntryInput{Text: "Nichts mehr davon.", Mood: "positive"}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"jürgen", "bruder", "leipzig"} {
		if got := search(q); len(got) != 0 {
			t.Errorf("%q still found after the edit", q)
		}
	}
	if _, err := st.DeleteEntry(ctx, b.ID, uid); err != nil {
		t.Fatal(err)
	}
	if got := search("damals"); len(got) != 0 {
		t.Errorf("deleted entry found: %+v", got)
	}
}
