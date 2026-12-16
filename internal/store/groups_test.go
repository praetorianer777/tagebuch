package store_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func groups(t *testing.T, st *store.Store, uid int64) map[string]store.PersonGroup {
	t.Helper()
	list, err := st.KnownGroups(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.PersonGroup{}
	for _, g := range list {
		g.UpdatedAt = ""
		out[g.Key] = g
	}
	return out
}

func save(t *testing.T, st *store.Store, e store.Entry, persons []store.Person, splits []store.GroupSplit) store.Entry {
	t.Helper()
	in := store.EntryInput{Text: e.Text, Mood: e.Mood, Family: e.Family, Persons: persons, Kind: e.Kind,
		Period: e.Period, Places: e.Places, Topics: e.Topics, Groups: splits}
	got, err := st.UpdateEntry(context.Background(), e.ID, e.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func code(err error) string {
	var coded *store.Error
	if errors.As(err, &coded) {
		return coded.Code
	}
	return ""
}

var kids = []store.GroupMember{{Name: "Greta", Relation: "daughter"}, {Name: "Max", Relation: "son"}}

func TestGroupMemory(t *testing.T) {
	st, anna := setup(t)
	ctx := context.Background()
	bob, err := st.CreateUser(ctx, store.UserInput{Username: "bob", Password: "geheim123"})
	if err != nil {
		t.Fatal(err)
	}

	// Confirmed without splitting, "die Kinder" is one child in the person
	// memory; the group learnt below must win over it.
	e0 := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "die Kinder",
		Relation: "child"}}})
	confirmWith(t, st, e0, e0.Persons)

	e1 := classified(t, st, anna, store.Classification{Persons: []store.Person{
		{Mention: "die Kinder", Relation: "child"}, {Mention: "Papa", Relation: "father"}}})
	split := []store.Person{
		{Mention: "die Kinder", Name: "Greta", Relation: "daughter", Group: "die Kinder"},
		{Mention: "die Kinder", Name: "Max", Relation: "son", Group: "die Kinder"},
		{Mention: "Papa", Relation: "father"},
	}
	saved := save(t, st, e1, split, []store.GroupSplit{{Mention: " die  Kinder ", Members: kids}})
	if !reflect.DeepEqual(saved.Persons, split) ||
		!reflect.DeepEqual(saved.PendingGroups, []store.GroupSplit{{Mention: "die Kinder", Members: kids,
			Source: store.SourceSplit}}) {
		t.Fatalf("saved: %+v / %+v", saved.Persons, saved.PendingGroups)
	}
	if len(groups(t, st, anna)) != 0 {
		t.Fatal("learnt before confirming")
	}

	// An old client sends no groups: the pending ones stay.
	old := save(t, st, saved, split, nil)
	if len(old.PendingGroups) != 1 {
		t.Fatalf("old client dropped the pending groups: %+v", old.PendingGroups)
	}
	got, err := st.Confirm(ctx, e1.ID, anna)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.PendingGroups) != 0 {
		t.Fatalf("pending groups not cleared: %+v", got.PendingGroups)
	}
	wantGroups := map[string]store.PersonGroup{"kinder": {Key: "kinder", Members: kids, Count: 1}}
	if got := groups(t, st, anna); !reflect.DeepEqual(got, wantGroups) {
		t.Fatalf("groups after confirming:\n got %+v\nwant %+v", got, wantGroups)
	}
	people := known(t, st, anna)
	if people["greta"].Relation != "daughter" || people["max"].Relation != "son" || people["greta"].Count != 1 ||
		people["kinder"].Relation != "child" || people["kinder"].Count != 1 {
		t.Fatalf("person memory: %+v", people)
	}

	// The next entry expands the group in place of the person memory, and
	// leaves out Greta, who is mentioned on her own.
	proposed := []store.Person{
		{Mention: "Oma", Relation: "grandmother"}, {Mention: "DIE KINDER", Relation: "child"},
		{Mention: "die Kleine", Name: "Greta", Relation: "unknown"},
	}
	e2 := classified(t, st, anna, store.Classification{Persons: proposed})
	want := []store.Person{
		{Mention: "Oma", Relation: "grandmother"},
		{Mention: "DIE KINDER", Name: "Max", Relation: "son", Group: "DIE KINDER"},
		{Mention: "die Kleine", Name: "Greta", Relation: "daughter"},
	}
	if !reflect.DeepEqual(e2.Persons, want) || !reflect.DeepEqual(e2.SuggestedPersons, proposed) {
		t.Fatalf("second entry:\npersons   %+v\nsuggested %+v", e2.Persons, e2.SuggestedPersons)
	}
	if !reflect.DeepEqual(e2.PendingGroups, []store.GroupSplit{{Mention: "DIE KINDER", Members: kids,
		Source: store.SourceMemory}}) {
		t.Fatalf("expanded group not pending: %+v", e2.PendingGroups)
	}

	// Another account's entry is untouched.
	b := classified(t, st, bob.ID, store.Classification{Persons: []store.Person{{Mention: "die Kinder",
		Relation: "child"}}})
	if len(b.Persons) != 1 || b.Persons[0].Group != "" || len(b.PendingGroups) != 0 {
		t.Fatalf("bob's entry used anna's groups: %+v", b)
	}

	// Confirming the expanded entry counts the group; adding someone to an
	// expanded group grows it.
	confirmWith(t, st, e2, e2.Persons)
	if g := groups(t, st, anna)["kinder"]; g.Count != 2 || !reflect.DeepEqual(g.Members, kids) {
		t.Fatalf("after second confirmation: %+v", g)
	}
	e3 := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "die Kinder",
		Relation: "child"}}})
	three := append(append([]store.GroupMember(nil), kids...), store.GroupMember{Name: "Tom", Relation: "grandson"})
	save(t, st, e3, e3.Persons, []store.GroupSplit{{Mention: "die Kinder", Members: three}})
	if _, err := st.Confirm(ctx, e3.ID, anna); err != nil {
		t.Fatal(err)
	}
	if g := groups(t, st, anna)["kinder"]; g.Count != 3 || !reflect.DeepEqual(g.Members, three) {
		t.Fatalf("after third confirmation: %+v", g)
	}
	if known(t, st, anna)["tom"].Relation != "grandson" {
		t.Fatal("named member not learnt as a person")
	}

	// Empty groups clear what is pending; a confirmed entry keeps none.
	e4 := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "die Kinder"}}})
	if len(e4.PendingGroups) != 1 {
		t.Fatalf("e4: %+v", e4.PendingGroups)
	}
	if cleared := save(t, st, e4, e4.Persons, []store.GroupSplit{}); len(cleared.PendingGroups) != 0 {
		t.Fatalf("not cleared: %+v", cleared.PendingGroups)
	}
	c := save(t, st, got, got.Persons, []store.GroupSplit{{Mention: "die Kinder", Members: kids}})
	if len(c.PendingGroups) != 0 {
		t.Fatalf("confirmed entry got pending groups: %+v", c.PendingGroups)
	}

	if _, err := st.DeleteUser(ctx, anna); err != nil {
		t.Fatal(err)
	}
	if len(groups(t, st, anna)) != 0 {
		t.Fatal("groups outlived the account")
	}
}

func TestGroupValidation(t *testing.T) {
	st, anna := setup(t)
	e := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "Oma und Opa"}}})
	in := store.EntryInput{Text: e.Text, Mood: e.Mood, Persons: e.Persons}
	for _, tc := range []struct {
		splits []store.GroupSplit
		code   string
	}{
		{[]store.GroupSplit{{Mention: "Oma und Opa"}}, "group_empty"},
		{[]store.GroupSplit{{Mention: " ", Members: kids}}, "group_mention_empty"},
		{[]store.GroupSplit{{Mention: "Oma und Opa", Members: []store.GroupMember{{Relation: "grandmother"},
			{Name: " "}}}}, "group_member_empty"},
		{[]store.GroupSplit{{Mention: "Oma und Opa", Members: []store.GroupMember{{Relation: "oma"}}}},
			"unknown_relation"},
	} {
		in.Groups = tc.splits
		_, err := st.UpdateEntry(context.Background(), e.ID, anna, in)
		if code(err) != tc.code || !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%+v: got %v, want %s", tc.splits, err, tc.code)
		}
	}

	// Unnamed members are fine; the same name twice is kept once.
	in.Groups = []store.GroupSplit{{Mention: "Oma und Opa", Members: []store.GroupMember{
		{Relation: "grandmother"}, {Name: "Karl", Relation: "grandfather"}, {Name: " karl ", Relation: "unknown"}}}}
	got, err := st.UpdateEntry(context.Background(), e.ID, anna, in)
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.GroupMember{{Relation: "grandmother"}, {Name: "Karl", Relation: "grandfather"}}; !reflect.DeepEqual(
		got.PendingGroups[0].Members, want) {
		t.Fatalf("members: %+v", got.PendingGroups[0].Members)
	}
}

func TestEditGroups(t *testing.T) {
	st, anna := setup(t)
	ctx := context.Background()
	bob, err := st.CreateUser(ctx, store.UserInput{Username: "bob", Password: "geheim123"})
	if err != nil {
		t.Fatal(err)
	}
	e := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "die Kinder"}}})
	save(t, st, e, e.Persons, []store.GroupSplit{{Mention: "die Kinder", Members: kids}})
	if _, err := st.Confirm(ctx, e.ID, anna); err != nil {
		t.Fatal(err)
	}

	if _, err := st.UpdateGroup(ctx, bob.ID, "kinder", kids); code(err) != "unknown_group" ||
		!errors.Is(err, store.ErrNotFound) {
		t.Fatalf("bob edited anna's group: %v", err)
	}
	if _, err := st.UpdateGroup(ctx, anna, "kinder", nil); code(err) != "group_empty" {
		t.Fatalf("emptied: %v", err)
	}
	members := []store.GroupMember{{Name: "Greta", Relation: "niece"}}
	g, err := st.UpdateGroup(ctx, anna, " Die Kinder ", members)
	if err != nil || g.Key != "kinder" || g.Count != 1 || !reflect.DeepEqual(g.Members, members) {
		t.Fatalf("update: %+v %v", g, err)
	}
	if got := groups(t, st, anna)["kinder"]; !reflect.DeepEqual(got.Members, members) {
		t.Fatalf("stored: %+v", got)
	}

	if err := st.ForgetGroup(ctx, bob.ID, "kinder"); code(err) != "unknown_group" {
		t.Fatalf("bob forgot anna's group: %v", err)
	}
	if err := st.ForgetGroup(ctx, anna, "DIE KINDER"); err != nil {
		t.Fatal(err)
	}
	if err := st.ForgetGroup(ctx, anna, "kinder"); code(err) != "unknown_group" {
		t.Fatalf("forgetting twice: %v", err)
	}
}

func TestMemoryExpansionDoesNotShrink(t *testing.T) {
	st, anna := setup(t)
	ctx := context.Background()
	learn := func(members []store.GroupMember) {
		e := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "die Kinder"}}})
		save(t, st, e, e.Persons, []store.GroupSplit{{Mention: "die Kinder", Members: members,
			Source: store.SourceSplit}})
		if _, err := st.Confirm(ctx, e.ID, anna); err != nil {
			t.Fatal(err)
		}
	}
	learn(kids)

	// Max was not there that day: the remembered group stays as it was.
	e := classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "die Kinder"}}})
	if e.PendingGroups[0].Source != store.SourceMemory {
		t.Fatalf("pending: %+v", e.PendingGroups)
	}
	save(t, st, e, e.Persons[:1], []store.GroupSplit{{Mention: "die Kinder", Members: kids[:1]}})
	if _, err := st.Confirm(ctx, e.ID, anna); err != nil {
		t.Fatal(err)
	}
	if g := groups(t, st, anna)["kinder"]; g.Count != 1 || !reflect.DeepEqual(g.Members, kids) {
		t.Fatalf("shrunk: %+v", g)
	}

	// Someone added to the expansion grows the group.
	e = classified(t, st, anna, store.Classification{Persons: []store.Person{{Mention: "die Kinder"}}})
	more := append(append([]store.GroupMember(nil), kids...), store.GroupMember{Name: "Tom", Relation: "son"})
	saved := save(t, st, e, e.Persons, []store.GroupSplit{{Mention: "die Kinder", Members: more}})
	if saved.PendingGroups[0].Source != store.SourceMemory {
		t.Fatalf("source lost on saving: %+v", saved.PendingGroups)
	}
	if _, err := st.Confirm(ctx, e.ID, anna); err != nil {
		t.Fatal(err)
	}
	if g := groups(t, st, anna)["kinder"]; g.Count != 2 || !reflect.DeepEqual(g.Members, more) {
		t.Fatalf("not grown: %+v", g)
	}

	// An explicit split replaces the group, smaller or not.
	learn(kids[1:])
	if g := groups(t, st, anna)["kinder"]; g.Count != 3 || !reflect.DeepEqual(g.Members, kids[1:]) {
		t.Fatalf("split did not replace: %+v", g)
	}
}

// Paul is known as a son; the group "die Kinder" only knows its members as
// children. Neither the entries nor the memory may lose that he is a son,
// and the people list shows him once.
func TestGroupKeepsTheSpecificRelation(t *testing.T) {
	st, uid := setup(t)
	ctx := context.Background()
	e0 := classified(t, st, uid, store.Classification{Persons: []store.Person{{Mention: "Paul", Relation: "son"}}})
	confirmWith(t, st, e0, []store.Person{{Mention: "Paul", Name: "Paul", Relation: "son"}})

	e1 := classified(t, st, uid, store.Classification{Persons: []store.Person{{Mention: "die Kinder", Relation: "child"}}})
	members := []store.GroupMember{{Name: "Paul", Relation: "child"}, {Name: "Greta", Relation: "child"}}
	split := []store.Person{
		{Mention: "die Kinder", Name: "Paul", Relation: "child", Group: "die Kinder"},
		{Mention: "die Kinder", Name: "Greta", Relation: "child", Group: "die Kinder"},
	}
	saved := save(t, st, e1, split, []store.GroupSplit{{Mention: "die Kinder", Members: members}})
	if _, err := st.Confirm(ctx, saved.ID, uid); err != nil {
		t.Fatal(err)
	}
	if got := known(t, st, uid)["paul"].Relation; got != "son" {
		t.Fatalf("memory: Paul is %q", got)
	}

	e2 := classified(t, st, uid, store.Classification{Persons: []store.Person{{Mention: "die Kinder", Relation: "child"}}})
	if e2.Persons[0].Name != "Paul" || e2.Persons[0].Relation != "son" || e2.Persons[1].Relation != "child" {
		t.Fatalf("expanded: %+v", e2.Persons)
	}

	list, err := st.Persons(ctx, store.Filter{UserID: uid, Statuses: []string{store.StatusConfirmed}})
	if err != nil {
		t.Fatal(err)
	}
	var paul []store.PersonCount
	for _, p := range list {
		if p.Name == "Paul" {
			paul = append(paul, p)
		}
	}
	if len(paul) != 1 || paul[0].Relation != "son" || paul[0].Count != 2 {
		t.Fatalf("people list: %+v", list)
	}
}
