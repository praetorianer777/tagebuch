package store_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/db"
	"github.com/praetorianer777/tagebuch/internal/store"
)

func TestCorrectionStats(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st := store.New(conn)
	var users []int64
	for _, name := range []string{"anna", "bob"} {
		u, err := st.CreateUser(ctx, store.UserInput{Username: name, Password: "geheim123"})
		if err != nil {
			t.Fatal(err)
		}
		users = append(users, u.ID)
	}
	anna, bob := users[0], users[1]

	e1 := classified(t, st, anna, store.Classification{Mood: "positive", Family: true, Kind: "memory",
		Period: "ABT 1940", Places: []string{"Breslau", "Oder"}, Topics: []string{"history", "family"},
		Persons: []store.Person{{Mention: "Uroma Gertrud", Name: "Gertrud", Relation: "great-grandmother"},
			{Mention: "Greta", Relation: "unknown"}}})
	in := store.EntryInput{Text: e1.Text, Mood: "negative", Kind: "memory", Places: []string{"breslau", "Görlitz"},
		Topics: []string{"family", "travel"}, Persons: []store.Person{e1.Persons[0],
			{Mention: "Greta", Relation: "daughter"}, {Mention: "Papa", Relation: "father"}}}
	if _, err := st.UpdateEntry(ctx, e1.ID, anna, in); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Confirm(ctx, e1.ID, anna); err != nil {
		t.Fatal(err)
	}

	e2 := classified(t, st, anna, store.Classification{Mood: "positive", Kind: "diary"})
	confirmWith(t, st, e2, e2.Persons)

	// Unconfirmed entries do not count, however much was changed.
	e3 := classified(t, st, anna, store.Classification{Mood: "positive", Kind: "diary"})
	if _, err := st.UpdateEntry(ctx, e3.ID, anna, store.EntryInput{Text: e3.Text, Mood: "negative",
		Kind: "memory", Period: "1950", Places: []string{"Rom"}}); err != nil {
		t.Fatal(err)
	}

	e4 := classified(t, st, bob, store.Classification{Mood: "informative", Kind: "diary"})
	if _, err := st.UpdateEntry(ctx, e4.ID, bob, store.EntryInput{Text: e4.Text, Mood: "positive",
		Kind: "memory", Period: "1975"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Confirm(ctx, e4.ID, bob); err != nil {
		t.Fatal(err)
	}

	// Classified before kind, places, topics and persons were suggested:
	// it only counts for mood and family.
	e5 := classified(t, st, bob, store.Classification{Mood: "negative"})
	if _, err := conn.ExecContext(ctx, `UPDATE entries SET suggested_kind = '', suggested_period = '',
		suggested_places = NULL, suggested_topics = NULL, suggested_persons = NULL WHERE id = ?`, e5.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateEntry(ctx, e5.ID, bob, store.EntryInput{Text: e5.Text, Mood: "negative",
		Kind: "memory", Places: []string{"Paris"}, Topics: []string{"travel"},
		Persons: []store.Person{{Mention: "Tante Inge", Relation: "aunt"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Confirm(ctx, e5.ID, bob); err != nil {
		t.Fatal(err)
	}

	// A confirmed entry from before any suggestions counts nowhere.
	e6 := classified(t, st, bob, store.Classification{Mood: "negative"})
	if _, err := conn.ExecContext(ctx, `UPDATE entries SET suggested_mood = '', suggested_family = NULL,
		suggested_kind = '', suggested_places = NULL, suggested_topics = NULL, suggested_persons = NULL,
		mood = 'positive' WHERE id = ?`, e6.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Confirm(ctx, e6.ID, bob); err != nil {
		t.Fatal(err)
	}

	got, err := st.CorrectionStats(ctx, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	none := []store.ChangeCount{}
	want := store.CorrectionStats{
		Mood: store.FieldStats{Total: 4, Changed: 2, Changes: []store.ChangeCount{
			{From: "informative", To: "positive", Count: 1}, {From: "positive", To: "negative", Count: 1}}},
		Family: store.FieldStats{Total: 4, Changed: 1, Changes: []store.ChangeCount{{From: "yes", To: "no", Count: 1}}},
		Kind: store.FieldStats{Total: 3, Changed: 1, Changes: []store.ChangeCount{
			{From: "diary", To: "memory", Count: 1}}},
		Period: store.PeriodStats{FieldStats: store.FieldStats{Total: 3, Changed: 2, Changes: none},
			Cleared: 1, Added: 1},
		Places: store.PlaceStats{FieldStats: store.FieldStats{Total: 3, Changed: 1, Changes: none},
			EntriesRemoved: 1, EntriesAdded: 1, Removed: 1, Added: 1},
		Topics: store.TopicStats{FieldStats: store.FieldStats{Total: 3, Changed: 1, Changes: none},
			Removed: []store.TopicCount{{Topic: "history", Count: 1}},
			Added:   []store.TopicCount{{Topic: "travel", Count: 1}}},
		Persons: store.PersonStats{FieldStats: store.FieldStats{Total: 3, Changed: 1, Changes: []store.ChangeCount{
			{From: "unknown", To: "daughter", Count: 1}}}, EntriesAdded: 1, RelationChanged: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stats:\n got %+v\nwant %+v", got, want)
	}

	later, err := st.CorrectionStats(ctx, time.Now().AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if later.Since == "" || later.Mood.Total != 0 || later.Persons.Total != 0 {
		t.Fatalf("since tomorrow: %+v", later)
	}
	today, err := st.CorrectionStats(ctx, time.Now().UTC().Truncate(24*time.Hour))
	if err != nil || today.Mood.Total != 4 {
		t.Fatalf("since today: %+v %v", today, err)
	}
}
