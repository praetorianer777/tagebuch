package gotree

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/kin"
	"github.com/praetorianer777/tagebuch/internal/store"
)

func confirmed() store.Entry {
	at := "2026-12-11T09:30:00Z"
	return store.Entry{
		ID:          42,
		UserID:      1,
		Status:      store.StatusConfirmed,
		ConfirmedAt: &at,
		RecordedAt:  "2026-12-10T23:30:00Z",
		Title:       "  Visit  to Uroma ",
		Text:        "We visited Uroma Gertrud.\n\nShe told us about the war.",
		Transcript:  "we visited uroma gertrud she told us about the war",
		Mood:        "positive",
		Family:      true,
		Shared:      true,
		Persons: []store.Person{
			{Mention: "Uroma Gertrud", Name: "Gertrud", Relation: "great-grandmother"},
			{Mention: "Opa", Name: "", Relation: "grandfather"},
			{Mention: "Greta", Name: "Greta", Relation: kin.Unknown},
			{Mention: "unser Hund Bello", Name: "Bello", Relation: "pet"},
			{Mention: "die Kleine", Name: "", Relation: kin.Unknown},
			{Mention: "Gertrud", Name: "Gertrud", Relation: "great-grandmother"},
		},
	}
}

func TestFromEntry(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no time zone data:", err)
	}
	got, err := FromEntry(confirmed(), Mapping{
		Source:   "home",
		Location: berlin,
		AuthorID: 7,
		Persons: map[Mention]int64{
			{Name: "Gertrud", Relation: "great-grandmother"}: 3,
			{Name: "Greta", Relation: kin.Unknown}:            9,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	author := int64(7)
	want := Story{
		ExternalID: "tagebuch:home:42",
		Title:      "Visit to Uroma",
		Text:       "We visited Uroma Gertrud.\n\nShe told us about the war.",
		Date:       "11 DEC 2026",
		Kind:       KindDiary,
		Mood:       "positive",
		Privacy:    PrivacyFamily,
		AuthorID:   &author,
		Links:      []Link{{"person", 3}, {"person", 9}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestFromEntryJSON(t *testing.T) {
	s, err := FromEntry(confirmed(), Mapping{Source: "home"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"externalId":"tagebuch:home:42","title":"Visit to Uroma",` +
		`"text":"We visited Uroma Gertrud.\n\nShe told us about the war.","date":"10 DEC 2026",` +
		`"kind":"diary","mood":"positive","privacy":"family","authorId":null,"links":[]}`
	if string(b) != want {
		t.Errorf("got  %s\nwant %s", b, want)
	}
}

func TestFromEntryPrivacyAndMood(t *testing.T) {
	e := confirmed()
	e.Shared = false
	e.Mood = "angry"
	s, err := FromEntry(e, Mapping{Source: "home"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Privacy != PrivacyPrivate || s.Mood != "" {
		t.Errorf("privacy %q mood %q", s.Privacy, s.Mood)
	}
}

func TestFromEntryTitle(t *testing.T) {
	e := confirmed()
	e.Title = ""
	e.Text = strings.Repeat("word ", 40)
	s, err := FromEntry(e, Mapping{Source: "home"})
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(s.Title)); n > 80 || !strings.HasSuffix(s.Title, "word…") {
		t.Errorf("title %q (%d runes)", s.Title, n)
	}

	e.Title = strings.Repeat("ä", 250)
	if s, _ = FromEntry(e, Mapping{Source: "home"}); len([]rune(s.Title)) != maxTitle {
		t.Errorf("long title clipped to %d runes", len([]rune(s.Title)))
	}

	e.Title, e.Text = " ", ""
	if _, err := FromEntry(e, Mapping{Source: "home"}); err == nil {
		t.Error("an entry without title and text was accepted")
	}
}

func TestFromEntryRefuses(t *testing.T) {
	cases := map[string]func(*store.Entry){
		"in review":  func(e *store.Entry) { e.Status = store.StatusReview },
		"not family": func(e *store.Entry) { e.Family = false },
	}
	for name, change := range cases {
		e := confirmed()
		change(&e)
		if _, err := FromEntry(e, Mapping{Source: "home"}); !errors.Is(err, ErrNotEligible) {
			t.Errorf("%s: err %v", name, err)
		}
	}
	if _, err := FromEntry(confirmed(), Mapping{}); err == nil {
		t.Error("no source accepted")
	}
	e := confirmed()
	e.RecordedAt = "yesterday"
	if _, err := FromEntry(e, Mapping{Source: "home"}); err == nil {
		t.Error("bad recording time accepted")
	}
	e = confirmed()
	e.Text = strings.Repeat("x", maxText+1)
	if _, err := FromEntry(e, Mapping{Source: "home"}); err == nil {
		t.Error("over-long text accepted")
	}
}

func TestMentions(t *testing.T) {
	want := []Mention{
		{"Gertrud", "great-grandmother"},
		{"", "grandfather"},
		{"Greta", kin.Unknown},
	}
	if got := Mentions(confirmed()); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

// Persons split from a group mention are ordinary persons: each member is
// looked up and linked on its own.
func TestFromEntryGroup(t *testing.T) {
	e := confirmed()
	e.Persons = []store.Person{
		{Mention: "die Kinder", Name: "Greta", Relation: "daughter", Group: "die Kinder"},
		{Mention: "die Kinder", Name: "Max", Relation: "son", Group: "die Kinder"},
		{Mention: "Oma und Opa", Relation: "grandmother", Group: "Oma und Opa"},
	}
	want := []Mention{{"Greta", "daughter"}, {"Max", "son"}, {"", "grandmother"}}
	if got := Mentions(e); !reflect.DeepEqual(got, want) {
		t.Fatalf("mentions: %+v", got)
	}
	s, err := FromEntry(e, Mapping{Source: "home", Persons: map[Mention]int64{want[0]: 4, want[1]: 5, want[2]: 6}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Links, []Link{{"person", 4}, {"person", 5}, {"person", 6}}) {
		t.Fatalf("links: %+v", s.Links)
	}
}

func TestRecordingFromEntry(t *testing.T) {
	e := confirmed()
	s, err := FromEntry(e, Mapping{Source: "home"})
	if err != nil {
		t.Fatal(err)
	}
	want := Recording{Title: s.Title, Date: s.Date, Transcript: s.Text}
	if s.Text == e.Transcript {
		t.Fatal("fixture: the corrected text must differ from Whisper's transcript")
	}
	if got := RecordingFromEntry(e, s, nil); got != want {
		t.Errorf("got %+v", got)
	}

	e.Kind, e.Period = "memory", "ABT 1940"
	if s, err = FromEntry(e, Mapping{Source: "home"}); err != nil {
		t.Fatal(err)
	}
	if got := RecordingFromEntry(e, s, nil); got.Date != "10 DEC 2026" {
		t.Errorf("recording of a memory dated %q, want the recording day", got.Date)
	}
}

func TestFromEntryMemory(t *testing.T) {
	e := confirmed()
	e.Kind, e.Period = "memory", "BET 1960 AND 1969"
	e.Places = []string{"Breslau"}
	s, err := FromEntry(e, Mapping{Source: "home"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Kind != KindMemory || s.Date != "BET 1960 AND 1969" {
		t.Errorf("kind %q date %q", s.Kind, s.Date)
	}

	e.Period = ""
	if s, _ = FromEntry(e, Mapping{Source: "home"}); s.Kind != KindMemory || s.Date != "" {
		t.Errorf("memory without period: kind %q date %q", s.Kind, s.Date)
	}

	e.Kind, e.Period = "diary", ""
	if s, _ = FromEntry(e, Mapping{Source: "home"}); s.Kind != KindDiary || s.Date != "10 DEC 2026" {
		t.Errorf("diary: kind %q date %q", s.Kind, s.Date)
	}
}
