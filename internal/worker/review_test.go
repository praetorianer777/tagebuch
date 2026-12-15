package worker

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/ai"
	"github.com/praetorianer777/tagebuch/internal/store"
)

type reviewFunc func([]ai.DiaryEntry) (string, error)

func (f reviewFunc) Review(_ context.Context, e []ai.DiaryEntry) (string, error) { return f(e) }

func TestWeeklyReview(t *testing.T) {
	ctx := context.Background()
	w, st, _ := setup(t,
		func() (string, error) { return "Heute war Marie beim Arzt.", nil },
		func() (ai.Result, error) { return ai.Result{Title: "Arzt", Mood: "positive"}, nil })
	berlin, _ := time.LoadLocation("Europe/Berlin")
	w.Location = berlin
	// Monday 15 December 2026, 08:00: the week of 7 December is over.
	w.Now = func() time.Time { return time.Date(2026, 12, 15, 8, 0, 0, 0, berlin) }
	var got []ai.DiaryEntry
	reviews := 0
	w.Reviewer = reviewFunc(func(e []ai.DiaryEntry) (string, error) {
		reviews++
		got = e
		if reviews == 2 {
			return "", fmt.Errorf("review: %w: down", ai.ErrUnavailable)
		}
		return "Eine gute Woche.", nil
	})

	uid := int64(1)
	add := func(at time.Time) {
		e, _, err := st.CreateEntry(ctx, store.NewEntry{UserID: uid, RecordedAt: at, AudioPath: "a.webm",
			AudioMime: "audio/webm"})
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := w.Step(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := st.Confirm(ctx, e.ID, uid); err != nil {
			t.Fatal(err)
		}
	}
	// The entry setup created is still to be processed and is this week's.
	for range 2 {
		if _, err := w.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	add(time.Date(2026, 12, 7, 0, 30, 0, 0, berlin))  // Monday, early: last week
	add(time.Date(2026, 12, 13, 23, 0, 0, 0, berlin)) // Sunday night: last week
	add(time.Date(2026, 12, 6, 12, 0, 0, 0, berlin))  // the week before

	worked, err := w.Step(ctx)
	if err != nil || !worked || reviews != 1 || len(got) != 2 || got[0].Title != "Arzt" ||
		got[0].RecordedAt.Location() != berlin {
		t.Fatalf("review: worked %v, %v, %d calls, entries %+v", worked, err, reviews, got)
	}
	list, err := st.Reviews(ctx, uid)
	if err != nil || len(list) != 1 || list[0].Week != "2026-12-07" || list[0].Status != store.ReviewDone ||
		list[0].Text != "Eine gute Woche." || list[0].Entries != 2 {
		t.Fatalf("reviews: %+v %v", list, err)
	}
	if worked, err := w.Step(ctx); worked || err != nil {
		t.Fatalf("a written week is not written again: %v %v", worked, err)
	}

	// Asked again, a model that is down keeps it pending.
	if _, err := st.RequestReview(ctx, uid, "2026-12-07", berlin); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Step(ctx); !errors.Is(err, ai.ErrUnavailable) {
		t.Fatalf("unavailable: %v", err)
	}
	if list, _ := st.Reviews(ctx, uid); list[0].Status != store.ReviewPending || list[0].Text != "Eine gute Woche." {
		t.Fatalf("after unavailable: %+v", list[0])
	}
	if _, err := st.RequestReview(ctx, uid, "2026-12-08", berlin); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("a Tuesday as week: %v", err)
	}
}
