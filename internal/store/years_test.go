package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func TestDiaryYears(t *testing.T) {
	st, user := setup(t)
	ctx := context.Background()
	for _, at := range []string{"2024-06-01T10:00:00Z", "2025-03-01T10:00:00Z", "2025-12-31T23:30:00Z"} {
		recorded, _ := time.Parse(time.RFC3339, at)
		if _, _, err := st.CreateEntry(ctx, store.NewEntry{UserID: user, RecordedAt: recorded, AudioPath: "a.webm",
			AudioMime: "audio/webm"}); err != nil {
			t.Fatal(err)
		}
	}
	classified(t, st, user, store.Classification{Kind: "memory"})

	got, err := st.DiaryYears(ctx, user, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != (store.YearCount{Year: 2024, Entries: 1}) ||
		got[1] != (store.YearCount{Year: 2025, Entries: 2}) {
		t.Errorf("UTC: %+v", got)
	}
	// 00:30 on New Year's Day in Berlin.
	got, err = st.DiaryYears(ctx, user, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[1] != (store.YearCount{Year: 2025, Entries: 1}) ||
		got[2] != (store.YearCount{Year: 2026, Entries: 1}) {
		t.Errorf("Berlin: %+v", got)
	}
	if got, err := st.DiaryYears(ctx, user+1, 0); err != nil || len(got) != 0 {
		t.Errorf("another user: %+v %v", got, err)
	}
}

func TestBirthYearOfTheGoTreePerson(t *testing.T) {
	st, user := setup(t)
	ctx := context.Background()
	other, err := st.CreateUser(ctx, store.UserInput{Username: "enkel", DisplayName: "Enkel", Password: "geheim123"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetGoTreePerson(ctx, user, store.GoTreePerson{ID: 4, Name: "Hilde", BirthYear: 1931}); err != nil {
		t.Fatal(err)
	}
	if p, err := st.GoTreePerson(ctx, user); err != nil || p.BirthYear != 1931 {
		t.Fatalf("person: %+v %v", p, err)
	}
	members, err := st.Members(ctx, other.ID)
	if err != nil || len(members) != 1 || members[0].BirthYear != 1931 {
		t.Fatalf("members: %+v %v", members, err)
	}
	if err := st.SetGoTreePerson(ctx, user, store.GoTreePerson{BirthYear: 1931}); err != nil {
		t.Fatal(err)
	}
	if members, _ := st.Members(ctx, other.ID); members[0].BirthYear != 0 {
		t.Errorf("birth year kept without a person: %+v", members)
	}
}
