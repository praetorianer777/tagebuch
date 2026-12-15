package store_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func confirmWith(t *testing.T, st *store.Store, e store.Entry, persons []store.Person) store.Entry {
	t.Helper()
	ctx := context.Background()
	in := store.EntryInput{Text: e.Text, Mood: e.Mood, Family: e.Family, Persons: persons, Kind: e.Kind,
		Period: e.Period, Places: e.Places, Topics: e.Topics}
	if _, err := st.UpdateEntry(ctx, e.ID, e.UserID, in); err != nil {
		t.Fatal(err)
	}
	got, err := st.Confirm(ctx, e.ID, e.UserID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func known(t *testing.T, st *store.Store, uid int64) map[string]store.KnownPerson {
	t.Helper()
	list, err := st.KnownPersons(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.KnownPerson{}
	for _, p := range list {
		p.UpdatedAt = ""
		out[p.Key] = p
	}
	return out
}

func TestPersonMemory(t *testing.T) {
	st, anna := setup(t)
	ctx := context.Background()
	bob, err := st.CreateUser(ctx, store.UserInput{Username: "bob", Password: "geheim123"})
	if err != nil {
		t.Fatal(err)
	}

	e := classified(t, st, anna, store.Classification{Persons: []store.Person{
		{Mention: "Papa", Relation: "father"}, {Mention: "Greta", Relation: "unknown"},
		{Mention: "Oma  Gertrud", Name: "Gertrud", Relation: "grandmother"}, {Mention: "Fritz", Relation: "unknown"},
	}})
	confirmWith(t, st, e, []store.Person{
		{Mention: "Papa", Relation: "father"}, {Mention: "Greta", Name: "Greta", Relation: "daughter"},
		{Mention: "Oma  Gertrud", Name: "Gertrud", Relation: "great-grandmother"},
		{Mention: "Fritz", Relation: "unknown"},
	})
	want := map[string]store.KnownPerson{
		"papa":        {Key: "papa", Relation: "father", Count: 1},
		"greta":        {Key: "greta", Name: "Greta", Relation: "daughter", Count: 1},
		"oma gertrud": {Key: "oma gertrud", Name: "Gertrud", Relation: "great-grandmother", Count: 1},
		"gertrud":     {Key: "gertrud", Name: "Gertrud", Relation: "great-grandmother", Count: 1},
	}
	if got := known(t, st, anna); !reflect.DeepEqual(got, want) {
		t.Fatalf("after first confirmation:\n got %+v\nwant %+v", got, want)
	}

	// The memory beats the word list and fills empty names; the suggestion
	// keeps what the model proposed.
	proposed := []store.Person{
		{Mention: "Greta", Relation: "unknown"}, {Mention: "die Kleine", Name: "Greta", Relation: "unknown"},
		{Mention: "OMA GERTRUD", Relation: "grandmother"}, {Mention: "Papa", Name: "Klaus", Relation: "father"},
		{Mention: "Fritz", Relation: "unknown"},
	}
	e2 := classified(t, st, anna, store.Classification{Persons: proposed})
	wantPersons := []store.Person{
		{Mention: "Greta", Name: "Greta", Relation: "daughter"},
		{Mention: "die Kleine", Name: "Greta", Relation: "daughter"},
		{Mention: "OMA GERTRUD", Name: "Gertrud", Relation: "great-grandmother"},
		{Mention: "Papa", Name: "Klaus", Relation: "father"},
		{Mention: "Fritz", Relation: "unknown"},
	}
	if !reflect.DeepEqual(e2.Persons, wantPersons) || !reflect.DeepEqual(e2.SuggestedPersons, proposed) {
		t.Fatalf("second entry:\npersons   %+v\nsuggested %+v", e2.Persons, e2.SuggestedPersons)
	}

	// Another account's entry is untouched.
	b := classified(t, st, bob.ID, store.Classification{Persons: []store.Person{{Mention: "Greta", Relation: "unknown"}}})
	if b.Persons[0].Relation != "unknown" || b.Persons[0].Name != "" {
		t.Fatalf("bob's entry used anna's memory: %+v", b.Persons)
	}

	// The latest confirmation wins and counts; an empty name keeps the old one.
	persons := append([]store.Person(nil), e2.Persons...)
	persons[0].Relation = "niece"
	confirmWith(t, st, e2, persons[:1:1])
	got := known(t, st, anna)
	if got["greta"] != (store.KnownPerson{Key: "greta", Name: "Greta", Relation: "niece", Count: 2}) ||
		got["papa"].Count != 1 || got["fritz"] != (store.KnownPerson{}) {
		t.Fatalf("after second confirmation: %+v", got)
	}
	e3 := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "Papa", Relation: "father"}}})
	confirmWith(t, st, e3, []store.Person{{Mention: "Papa", Relation: "father"}})
	if p := known(t, st, anna)["papa"]; p.Count != 2 || p.Name != "" {
		t.Fatalf("papa: %+v", p)
	}
	if len(known(t, st, bob.ID)) != 0 {
		t.Fatal("bob has a memory without confirming anything")
	}

	if err := st.ForgetPerson(ctx, bob.ID, "papa"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("bob forgot anna's papa: %v", err)
	}
	if err := st.ForgetPerson(ctx, anna, " GRETA "); err != nil {
		t.Fatal(err)
	}
	var coded *store.Error
	if err := st.ForgetPerson(ctx, anna, "greta"); !errors.As(err, &coded) || coded.Code != "unknown_person_memory" ||
		!errors.Is(err, store.ErrNotFound) {
		t.Fatalf("forgetting twice: %v", err)
	}
	if _, ok := known(t, st, anna)["papa"]; !ok {
		t.Fatal("papa forgotten too")
	}

	if _, err := st.DeleteUser(ctx, anna); err != nil {
		t.Fatal(err)
	}
	if len(known(t, st, anna)) != 0 {
		t.Fatal("memory outlived the account")
	}
}

func TestMemoryKeyFoldsArticlesAndPlurals(t *testing.T) {
	for in, want := range map[string]string{
		"die Kinder": "kinder", "mit den Kindern": "kinder", "meine  Kinder": "kinder", "den Enkeln": "enkel",
		"unsere Eltern": "elter", "Eltern": "elter", "Oma Gertrud": "oma gertrud", "the kids": "kids",
		"Die": "die", "Papa": "papa",
	} {
		if got := store.MemoryKey(in); got != want {
			t.Errorf("MemoryKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSpokenNames(t *testing.T) {
	st, anna := setup(t)
	ctx := context.Background()
	bob, err := st.CreateUser(ctx, store.UserInput{Username: "bob", Password: "geheim123"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		e := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "Marie", Relation: "partner"}}})
		confirmWith(t, st, e, []store.Person{{Mention: "Marie", Name: "Marie", Relation: "partner"},
			{Mention: "Oma", Relation: "grandmother"}})
	}
	e := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "die Kinder", Relation: "child"}}})
	e = save(t, st, e, []store.Person{
		{Mention: "die Kinder", Name: "Paul", Relation: "son", Group: "die Kinder"},
		{Mention: "die Kinder", Name: "Marie", Relation: "partner", Group: "die Kinder"},
	}, []store.GroupSplit{{Mention: "die Kinder", Members: []store.GroupMember{
		{Name: "Paul", Relation: "son"}, {Name: "Marie", Relation: "partner"}}}})
	if _, err := st.Confirm(ctx, e.ID, anna); err != nil {
		t.Fatal(err)
	}
	b := classified(t, st, bob.ID, store.Classification{Persons: []store.Person{{Mention: "Gerd", Relation: "father"}}})
	confirmWith(t, st, b, []store.Person{{Mention: "Gerd", Name: "Gerd", Relation: "father"}})

	got, err := st.SpokenNames(ctx, anna, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"Marie", "Paul"}) {
		t.Fatalf("names: %q", got)
	}
	if got, _ := st.SpokenNames(ctx, anna, 1); !reflect.DeepEqual(got, []string{"Marie"}) {
		t.Fatalf("limited: %q", got)
	}
	if got, _ := st.SpokenNames(ctx, bob.ID, 10); !reflect.DeepEqual(got, []string{"Gerd"}) {
		t.Fatalf("bob: %q", got)
	}
}

func TestCorrectingAConfirmedEntryFixesTheMemory(t *testing.T) {
	st, anna := setup(t)
	ctx := context.Background()
	e := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "Marie", Relation: "unknown"}}})
	e = confirmWith(t, st, e, []store.Person{{Mention: "Marie", Name: "Neumann", Relation: "partner"}})
	want := map[string]store.KnownPerson{
		"marie":    {Key: "marie", Name: "Neumann", Relation: "partner", Count: 1},
		"neumann": {Key: "neumann", Name: "Neumann", Relation: "partner", Count: 1},
	}
	if got := known(t, st, anna); !reflect.DeepEqual(got, want) {
		t.Fatalf("after confirming the slip:\n got %+v\nwant %+v", got, want)
	}

	in := store.EntryInput{Text: e.Text, Mood: e.Mood, Persons: []store.Person{
		{Mention: "Marie", Name: "Marie", Relation: "partner"}}, Kind: e.Kind}
	if _, err := st.UpdateEntry(ctx, e.ID, anna, in); err != nil {
		t.Fatal(err)
	}
	want = map[string]store.KnownPerson{"marie": {Key: "marie", Name: "Marie", Relation: "partner", Count: 1}}
	if got := known(t, st, anna); !reflect.DeepEqual(got, want) {
		t.Fatalf("after the correction:\n got %+v\nwant %+v", got, want)
	}

	// Saving again without a change, or changing only the text, teaches nothing.
	in.Text = "Marie ist umgezogen."
	if _, err := st.UpdateEntry(ctx, e.ID, anna, in); err != nil {
		t.Fatal(err)
	}
	if got := known(t, st, anna); !reflect.DeepEqual(got, want) {
		t.Fatalf("after an unrelated edit:\n got %+v\nwant %+v", got, want)
	}
}
