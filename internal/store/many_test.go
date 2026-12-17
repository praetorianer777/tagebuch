package store_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/db"
	"github.com/praetorianer777/tagebuch/internal/store"
)

// The invented family the many-entries data is about.
var (
	family = []store.Person{
		{Mention: "Greta", Name: "Greta", Relation: "daughter"},
		{Mention: "Max", Name: "Max", Relation: "son"},
		{Mention: "Paul", Name: "Paul", Relation: "son"},
		{Mention: "Marie", Name: "Marie", Relation: "partner"},
		{Mention: "Mama", Name: "Ilse", Relation: "mother"},
		{Mention: "Papa", Name: "Heinz", Relation: "father"},
		{Mention: "Opa Karl", Name: "Karl", Relation: "grandfather"},
		{Mention: "Oma Frieda", Name: "Frieda", Relation: "grandmother"},
		{Mention: "Tante Rosi", Name: "Rosi", Relation: "aunt"},
		{Mention: "Onkel Kurt", Name: "Kurt", Relation: "uncle"},
		{Mention: "Lena", Name: "Lena", Relation: "sister"},
		{Mention: "Jonas", Name: "Jonas", Relation: "brother"},
		{Mention: "Bello", Name: "Bello", Relation: "pet"},
	}
	friends = []string{"Tim", "Sarah", "Jan", "Nora", "Ole", "Pia", "Ben", "Mia", "Leo", "Ida", "Finn", "Ella",
		"Tom", "Lotta", "Emil", "Hanna", "Moritz", "Clara", "Felix", "Wiebke"}
	places = []string{"Bremen", "Hamburg", "Ostsee", "Harz", "Garten", "Schule", "Büro", "Italien", "Dänemark",
		"Spielplatz", "Krankenhaus", "Bahnhof", "Nordsee", "Berlin", "Schwimmbad"}
	topics = []string{"children", "family", "work", "health", "school", "travel", "celebration", "home", "friends",
		"hobby", "history", "everyday"}
	moods   = []string{"positive", "positive", "positive", "informative", "informative", "negative"}
	doings  = []string{"waren im", "haben im", "sind zum", "haben uns am", "war mit allen im"}
	endings = []string{"Es war ein schöner Tag.", "Alle waren müde.", "Es hat die ganze Zeit geregnet.",
		"Wir haben viel gelacht.", "Danach gab es Kuchen.", "Das war anstrengend.", "Ich war froh, als es vorbei war."}
)

func pick[T any](r *rand.Rand, list []T) T { return list[r.IntN(len(list))] }

// fill records diaryDays days of diary entries, ending yesterday, and
// memories that tell about the years from 1950 on, as confirmed entries of
// user, all shared when shared is set. The same seed gives the same entries.
func fill(t testing.TB, st *store.Store, user int64, diaryDays, memories int, shared bool, seed uint64) int {
	t.Helper()
	ctx := context.Background()
	r := rand.New(rand.NewPCG(seed, seed))
	end := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	n := 0
	add := func(at time.Time, memory bool) {
		e, _, err := st.CreateEntry(ctx, store.NewEntry{UserID: user, RecordedAt: at,
			AudioPath: fmt.Sprintf("demo/%d-%d.webm", user, n), AudioMime: "audio/webm", DurationSeconds: 30 + r.Float64()*200})
		if err != nil {
			t.Fatal(err)
		}
		var persons []store.Person
		for range 1 + r.IntN(3) {
			p := pick(r, family)
			if r.IntN(3) == 0 {
				p = store.Person{Mention: pick(r, friends), Name: "", Relation: "other"}
			}
			persons = append(persons, p)
		}
		place := pick(r, places)
		text := fmt.Sprintf("%s und ich %s %s. %s", persons[0].Mention, pick(r, doings), place, pick(r, endings))
		in := store.EntryInput{
			Title:   fmt.Sprintf("%s in %s", persons[0].Mention, place),
			Text:    text,
			Mood:    pick(r, moods),
			Family:  r.IntN(2) == 0,
			Shared:  shared,
			Persons: dedupe(persons),
			Kind:    "diary",
			Places:  []string{place},
			Topics:  []string{pick(r, topics)},
		}
		if memory {
			in.Kind = "memory"
			year := 1950 + r.IntN(70)
			in.Period = fmt.Sprint(year)
			if r.IntN(3) == 0 {
				in.Period = fmt.Sprintf("ABT %d", year)
			}
			in.Title = fmt.Sprintf("Damals in %s", place)
			in.Topics = []string{"history"}
		}
		if err := st.SaveTranscript(ctx, e.ID, text); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveClassification(ctx, e.ID, store.Classification{Mood: in.Mood, Kind: in.Kind}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.UpdateEntry(ctx, e.ID, user, in); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Confirm(ctx, e.ID, user); err != nil {
			t.Fatal(err)
		}
		n++
	}
	for d := diaryDays; d > 0; d-- {
		// Most days one entry, some none, some two.
		for range []int{0, 1, 1, 1, 1, 2}[r.IntN(6)] {
			add(end.AddDate(0, 0, -d).Add(time.Duration(r.IntN(10*60))*time.Minute), false)
		}
	}
	for range memories {
		add(end.AddDate(0, 0, -r.IntN(diaryDays+1)), true)
	}
	return n
}

func dedupe(list []store.Person) []store.Person {
	seen := map[string]bool{}
	out := list[:0]
	for _, p := range list {
		if k := strings.ToLower(p.Mention); !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}

// TestSeedDemo fills a database for looking at the app with many entries:
//
//	TAGEBUCH_DEMO_DIR=/tmp/demo TAGEBUCH_DEMO_PASSWORD=… go test ./internal/store -run TestSeedDemo
//	TAGEBUCH_DATA_DIR=/tmp/demo ./tagebuch
//
// It creates the admin "anna" with eight years of diary and 400 memories,
// and "oma" with 300 shared memories.
func TestSeedDemo(t *testing.T) {
	dir, password := os.Getenv("TAGEBUCH_DEMO_DIR"), os.Getenv("TAGEBUCH_DEMO_PASSWORD")
	if dir == "" || password == "" {
		t.Skip("set TAGEBUCH_DEMO_DIR and TAGEBUCH_DEMO_PASSWORD to fill a demo database")
	}
	ctx := context.Background()
	conn, err := db.Open(ctx, filepath.Join(dir, "tagebuch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	st := store.New(conn)
	anna, err := st.CreateUser(ctx, store.UserInput{Username: "anna", DisplayName: "Anna", Password: password,
		IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	oma, err := st.CreateUser(ctx, store.UserInput{Username: "oma", DisplayName: "Oma Frieda", Password: password})
	if err != nil {
		t.Fatal(err)
	}
	n := fill(t, st, anna.ID, 8*365, 400, false, 1)
	n += fill(t, st, oma.ID, 0, 300, true, 2)
	t.Logf("%d entries in %s", n, dir)
}

func TestPagesReachEveryEntry(t *testing.T) {
	st, uid := setup(t)
	ctx := context.Background()
	n := fill(t, st, uid, 700, 100, false, 3)

	seen := map[int64]bool{}
	last := ""
	for offset := 0; ; offset += 100 {
		page, err := st.ListEntries(ctx, store.Filter{UserID: uid, Limit: 100, Offset: offset})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range page {
			if seen[e.ID] {
				t.Fatalf("entry %d on two pages", e.ID)
			}
			if last != "" && e.RecordedAt > last {
				t.Fatalf("entry %d at %s after %s: pages out of order", e.ID, e.RecordedAt, last)
			}
			seen[e.ID], last = true, e.RecordedAt
		}
		if len(page) < 100 {
			break
		}
	}
	if len(seen) != n {
		t.Fatalf("pages reached %d of %d entries", len(seen), n)
	}

	all, err := st.ListEntries(ctx, store.Filter{UserID: uid, Limit: 10_000})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != store.MaxPage {
		t.Fatalf("one call returned %d entries, want the cap of %d", len(all), store.MaxPage)
	}
}
