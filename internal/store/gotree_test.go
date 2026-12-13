package store_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func TestGoTreePerson(t *testing.T) {
	st, uid := setup(t)
	ctx := context.Background()
	if p, err := st.GoTreePerson(ctx, uid); err != nil || p.ID != 0 || p.Name != "" {
		t.Fatalf("before: %+v %v", p, err)
	}
	if err := st.SetGoTreePerson(ctx, uid, store.GoTreePerson{ID: 7, Name: "Hilde Weber"}); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.GoTreePerson(ctx, uid); p.ID != 7 || p.Name != "Hilde Weber" {
		t.Fatalf("set: %+v", p)
	}
	if err := st.SetGoTreePerson(ctx, uid, store.GoTreePerson{Name: "ignored"}); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.GoTreePerson(ctx, uid); p.ID != 0 || p.Name != "" {
		t.Fatalf("cleared: %+v", p)
	}
	if err := st.SetGoTreePerson(ctx, 999, store.GoTreePerson{ID: 1}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown account: %v", err)
	}
}

func TestGoTreeChoices(t *testing.T) {
	st, uid := setup(t)
	ctx := context.Background()
	if err := st.SaveGoTreeChoices(ctx, uid, map[string]int64{"greta|daughter": 3, "|grandfather": 4}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveGoTreeChoices(ctx, uid, map[string]int64{"greta|daughter": 5, "|grandfather": 0}); err != nil {
		t.Fatal(err)
	}
	got, err := st.GoTreeChoices(ctx, uid)
	if err != nil || !reflect.DeepEqual(got, map[string]int64{"greta|daughter": 5}) {
		t.Fatalf("choices: %+v %v", got, err)
	}
}

func TestGoTreeState(t *testing.T) {
	st, uid := setup(t)
	ctx := context.Background()
	e := confirmWith(t, st, classified(t, st, uid, store.Classification{Family: true}), nil)
	other := confirmWith(t, st, classified(t, st, uid, store.Classification{Family: false}), nil)
	pending := func() []int64 {
		t.Helper()
		list, err := st.ListEntries(ctx, store.Filter{UserID: uid, GoTreePending: true})
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, x := range list {
			ids = append(ids, x.ID)
		}
		return ids
	}
	if _, err := st.GoTreeState(ctx, e.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("state before: %v", err)
	}
	if got := pending(); !reflect.DeepEqual(got, []int64{e.ID}) {
		t.Fatalf("pending before sending: %v (family entry %d, other %d)", got, e.ID, other.ID)
	}

	sent := store.GoTreeState{EntryID: e.ID, StoryID: 17, Audio: store.AudioPending, SentAt: "2026-12-13T10:00:00Z",
		RemoteUpdatedAt: "r1", EntryUpdatedAt: e.UpdatedAt, PersonIDs: []int64{3, 4},
		Picks: map[string]int64{"greta|daughter": 3, "gertrud|great-grandmother": 4, "max|son": 0}}
	if err := st.SaveGoTreeState(ctx, sent); err != nil {
		t.Fatal(err)
	}
	if got := pending(); !reflect.DeepEqual(got, []int64{e.ID}) {
		t.Fatalf("pending while the recording is missing: %v", got)
	}
	sent.Audio, sent.MediaID = store.AudioSent, 21
	if err := st.SaveGoTreeState(ctx, sent); err != nil {
		t.Fatal(err)
	}
	got, err := st.GoTreeState(ctx, e.ID)
	if err != nil || !reflect.DeepEqual(got, sent) {
		t.Fatalf("state: %+v %v", got, err)
	}
	if got := pending(); len(got) != 0 {
		t.Fatalf("pending after sending: %v", got)
	}
	entry, _ := st.Entry(ctx, e.ID)
	if entry.GoTree == nil || entry.GoTree.StoryID != 17 || entry.GoTree.Changed || entry.GoTree.Audio != "sent" {
		t.Fatalf("entry state: %+v", entry.GoTree)
	}
	if o, _ := st.Entry(ctx, other.ID); o.GoTree != nil {
		t.Fatalf("unsent entry has a state: %+v", o.GoTree)
	}

	sent.EntryUpdatedAt = "2000-01-01T00:00:00Z"
	if err := st.SaveGoTreeState(ctx, sent); err != nil {
		t.Fatal(err)
	}
	if entry, _ := st.Entry(ctx, e.ID); !entry.GoTree.Changed {
		t.Fatalf("edited entry not marked: %+v", entry.GoTree)
	}
	if got := pending(); !reflect.DeepEqual(got, []int64{e.ID}) {
		t.Fatalf("pending after an edit: %v", got)
	}
	if _, err := st.ListEntries(ctx, store.Filter{SharedOnly: true, GoTreePending: true}); err == nil {
		t.Fatal("GoTree filter over the shared entries of everyone")
	}

	if _, err := st.DeleteEntry(ctx, e.ID, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GoTreeState(ctx, e.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("state after deleting the entry: %v", err)
	}
}

func TestEnsureSetting(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	first, err := st.EnsureSetting(ctx, "gotreeSource", "abc")
	if err != nil || first != "abc" {
		t.Fatalf("first: %q %v", first, err)
	}
	if again, _ := st.EnsureSetting(ctx, "gotreeSource", "xyz"); again != "abc" {
		t.Fatalf("second: %q", again)
	}
}
