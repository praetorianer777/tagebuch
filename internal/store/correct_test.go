package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func TestCorrectPerson(t *testing.T) {
	st, user := setup(t)
	ctx := context.Background()
	other, err := st.CreateUser(ctx, store.UserInput{Username: "oma", DisplayName: "Oma", Password: "geheim123"})
	if err != nil {
		t.Fatal(err)
	}
	asSon := confirmWith(t, st, classified(t, st, user, store.Classification{}),
		[]store.Person{{Mention: "Pauli", Name: "Pauli", Relation: "son"}})
	asChild := confirmWith(t, st, classified(t, st, user, store.Classification{}),
		[]store.Person{{Mention: "Pauli", Relation: "child"}, {Mention: "Greta", Relation: "daughter"}})
	grandpa := confirmWith(t, st, classified(t, st, user, store.Classification{}),
		[]store.Person{{Mention: "Opa Pauli", Name: "Pauli", Relation: "grandfather"}})
	omas := confirmWith(t, st, classified(t, st, other.ID, store.Classification{}),
		[]store.Person{{Mention: "Pauli", Name: "Pauli", Relation: "son"}})

	st.SetNow(func() time.Time { return time.Now().Add(time.Hour) })
	ids, err := st.CorrectPerson(ctx, user, store.PersonCorrection{Name: "pauli", Relation: "son",
		NewName: " Konrad ", NewRelation: "son"})
	if err != nil || len(ids) != 2 {
		t.Fatalf("corrected %v: %v", ids, err)
	}
	for _, c := range []struct {
		e      store.Entry
		name   string
		reason string
	}{
		{asSon, "Konrad", "as son"},
		{asChild, "Konrad", "as child"},
		{grandpa, "Pauli", "the grandfather is someone else"},
		{omas, "Pauli", "another author's entries stay"},
	} {
		got, err := st.Entry(ctx, c.e.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Persons[0].Name != c.name {
			t.Errorf("%s: %+v", c.reason, got.Persons)
		}
		if c.name == "Konrad" && (got.Persons[0].Relation != "son" || got.UpdatedAt == c.e.UpdatedAt) {
			t.Errorf("%s: %+v, updated %s", c.reason, got.Persons[0], got.UpdatedAt)
		}
	}
	if got, _ := st.Entry(ctx, asChild.ID); got.Persons[1].Relation != "daughter" {
		t.Errorf("Greta changed: %+v", got.Persons)
	}
	if got, _ := st.Entry(ctx, asChild.ID); got.Persons[0].Mention != "Pauli" {
		t.Errorf("the mention is what was said and stays: %+v", got.Persons)
	}

	found, err := st.ListEntries(ctx, store.Filter{UserID: user, Query: "Konrad"})
	if err != nil || len(found) != 2 {
		t.Errorf("search finds the new name: %d %v", len(found), err)
	}
	list, err := st.Persons(ctx, store.Filter{UserID: user})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]int{}
	for _, p := range list {
		names[p.Name+"/"+p.Relation] = p.Count
	}
	if names["Konrad/son"] != 2 || names["Pauli/grandfather"] != 1 || len(names) != 3 {
		t.Errorf("persons: %v", names)
	}
	mem := known(t, st, user)
	// "Pauli" was last confirmed as the grandfather, so it stays his.
	if mem["konrad"].Name != "Konrad" || mem["konrad"].Relation != "son" || mem["pauli"].Relation != "grandfather" {
		t.Errorf("memory: %+v", mem)
	}

	for _, c := range []store.PersonCorrection{
		{Name: "Konrad", Relation: "son", NewName: " ", NewRelation: "son"},
		{Name: "Konrad", Relation: "sohn", NewName: "Paul", NewRelation: "son"},
		{Name: "Konrad", Relation: "son", NewName: "Paul", NewRelation: "sohn"},
	} {
		if _, err := st.CorrectPerson(ctx, user, c); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestPersonFilterByRelation(t *testing.T) {
	st, user := setup(t)
	confirmWith(t, st, classified(t, st, user, store.Classification{}),
		[]store.Person{{Mention: "Paul", Name: "Paul", Relation: "son"}})
	confirmWith(t, st, classified(t, st, user, store.Classification{}),
		[]store.Person{{Mention: "Paul", Relation: "child"}})
	confirmWith(t, st, classified(t, st, user, store.Classification{}),
		[]store.Person{{Mention: "Opa Paul", Name: "Paul", Relation: "grandfather"}})
	for rel, want := range map[string]int{"": 3, "son": 2, "child": 1, "grandfather": 1} {
		got, err := st.ListEntries(context.Background(), store.Filter{UserID: user, Person: "paul", Relation: rel})
		if err != nil || len(got) != want {
			t.Errorf("%q: %d, want %d (%v)", rel, len(got), want, err)
		}
	}
	if _, err := st.ListEntries(context.Background(), store.Filter{UserID: user, Person: "paul",
		Relation: "sohn"}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("unknown relation: %v", err)
	}
}

func TestCorrectPersonInGroups(t *testing.T) {
	st, user := setup(t)
	e := classified(t, st, user, store.Classification{Persons: []store.Person{{Mention: "die Kinder",
		Relation: "child"}}})
	split := []store.Person{
		{Mention: "die Kinder", Name: "Greta", Relation: "daughter", Group: "die Kinder"},
		{Mention: "die Kinder", Name: "Max", Relation: "son", Group: "die Kinder"},
	}
	save(t, st, e, split, []store.GroupSplit{{Mention: "die Kinder", Members: kids}})
	if _, err := st.Confirm(context.Background(), e.ID, user); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CorrectPerson(context.Background(), user, store.PersonCorrection{Name: "Max", Relation: "son",
		NewName: "Maximilian", NewRelation: "son"}); err != nil {
		t.Fatal(err)
	}
	got := groups(t, st, user)["kinder"].Members
	want := []store.GroupMember{{Name: "Greta", Relation: "daughter"}, {Name: "Maximilian", Relation: "son"}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("group members: %+v", got)
	}
}

func TestPersonPageMatchesWhatACorrectionChanges(t *testing.T) {
	st, user := setup(t)
	ctx := context.Background()
	confirmWith(t, st, classified(t, st, user, store.Classification{}),
		[]store.Person{{Mention: "Paul", Relation: "son"}})
	confirmWith(t, st, classified(t, st, user, store.Classification{}),
		[]store.Person{{Mention: "Paul", Name: "Paul Meier", Relation: "son"}})
	page, err := st.ListEntries(ctx, store.Filter{UserID: user, Person: "Paul", Relation: "son"})
	if err != nil {
		t.Fatal(err)
	}
	ids, err := st.CorrectPerson(ctx, user, store.PersonCorrection{Name: "Paul", Relation: "son",
		NewName: "Paulus", NewRelation: "son"})
	if err != nil || len(page) != 1 || len(ids) != 1 || page[0].ID != ids[0] {
		t.Errorf("page %d entries, correction %v: %v", len(page), ids, err)
	}
}
