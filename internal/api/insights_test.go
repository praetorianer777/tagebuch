package api

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"testing"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func (c *client) uploadAt(clientID, recordedAt, prompt string) store.Entry {
	c.e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("clientId", clientID)
	_ = mw.WriteField("recordedAt", recordedAt)
	if prompt != "" {
		_ = mw.WriteField("prompt", prompt)
	}
	fw, _ := mw.CreateFormFile("audio", "aufnahme.webm")
	_, _ = fw.Write(webm)
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, c.e.srv.URL+"/api/entries", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	var e store.Entry
	c.do(req, http.StatusCreated, &e)
	return e
}

func (c *client) confirmEntry(id int64) {
	c.e.t.Helper()
	c.e.work()
	c.call("POST", fmt.Sprintf("/api/entries/%d/confirm", id), nil, http.StatusOK, nil)
}

func TestPromptIsKept(t *testing.T) {
	e := newEnv(t)
	c := e.login("admin", "geheim123")
	created := c.uploadAt("p-1", "2026-12-11T13:42:05+01:00", "  Wie war dein\nerster Schultag? ")
	if created.Prompt != "Wie war dein erster Schultag?" {
		t.Fatalf("prompt: %q", created.Prompt)
	}
	c.uploadAt("p-2", "2026-12-12T13:42:05+01:00", "Wie war dein erster Schultag?")
	c.uploadAt("p-3", "2026-12-12T14:42:05+01:00", "")
	var answered []store.AnsweredPrompt
	c.call("GET", "/api/me/prompts", nil, http.StatusOK, &answered)
	if len(answered) != 1 || answered[0].Prompt != "Wie war dein erster Schultag?" || answered[0].At == "" {
		t.Fatalf("answered: %+v", answered)
	}
}

func TestOnThisDay(t *testing.T) {
	e := newEnv(t)
	c := e.login("admin", "geheim123")
	// 00:30 in Berlin on 15 December is still the 14th in UTC.
	late := c.uploadAt("d-1", "2025-12-15T00:30:00+01:00", "")
	c.confirmEntry(late.ID)
	other := c.uploadAt("d-2", "2025-12-16T12:00:00+01:00", "")
	c.confirmEntry(other.ID)
	unconfirmed := c.uploadAt("d-3", "2024-12-15T12:00:00+01:00", "")
	e.work()
	this := c.uploadAt("d-4", "2026-12-15T09:00:00+01:00", "")
	c.confirmEntry(this.ID)

	var list []store.Entry
	c.call("GET", "/api/entries/on-this-day?day=12-15&year=2026&offset=60", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != late.ID {
		t.Fatalf("on this day in Berlin: %+v (unconfirmed %d)", list, unconfirmed.ID)
	}
	c.call("GET", "/api/entries/on-this-day?day=12-15&year=2026&offset=0", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("in UTC the entry belongs to the 14th: %+v", list)
	}

	c.call("GET", "/api/entries/on-this-day?day=12-16&year=2026&offset=60", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != other.ID {
		t.Fatalf("16th: %+v", list)
	}
	for _, q := range []string{"day=13-01&year=2026&offset=0", "day=12-15&year=x&offset=0",
		"day=12-15&year=2026&offset=5000", "day=1215&year=2026&offset=0"} {
		c.fail("GET", "/api/entries/on-this-day?"+q, nil, http.StatusBadRequest, "invalid_day")
	}
}

func TestMoodsAndReviews(t *testing.T) {
	e := newEnv(t)
	c := e.login("admin", "geheim123")
	a := c.uploadAt("m-1", "2026-12-14T23:30:00+01:00", "")
	c.confirmEntry(a.ID)
	b := c.uploadAt("m-2", "2026-12-15T09:00:00+01:00", "")
	c.confirmEntry(b.ID)

	var st store.MoodStats
	c.call("GET", "/api/me/moods?from=2026-12-01&to=2026-12-15&offset=60", nil, http.StatusOK, &st)
	if len(st.Days) != 2 || st.Days[0].Day != "2026-12-14" || st.Days[0].Positive != 1 || st.Days[1].Day != "2026-12-15" {
		t.Fatalf("days: %+v", st.Days)
	}
	if len(st.Topics) != 2 || st.Topics[0].Key != "family" || st.Topics[0].Positive != 2 {
		t.Fatalf("topics: %+v", st.Topics)
	}
	if len(st.Persons) != 2 || st.Persons[0].Key != "Gertrud" || st.Persons[0].Positive != 2 {
		t.Fatalf("persons: %+v", st.Persons)
	}
	c.call("GET", "/api/me/moods?from=2026-12-15&to=2026-12-15&offset=60", nil, http.StatusOK, &st)
	if len(st.Days) != 1 {
		t.Fatalf("one day: %+v", st.Days)
	}
	for _, q := range []string{"from=2026-12-15&to=2026-12-01&offset=0", "from=x&to=2026-12-01&offset=0",
		"from=2020-01-01&to=2026-12-01&offset=0", "from=2026-12-01&to=2026-12-15"} {
		c.fail("GET", "/api/me/moods?"+q, nil, http.StatusBadRequest, "invalid_range")
	}

	var rev store.WeeklyReview
	c.call("POST", "/api/me/reviews/2026-12-14", nil, http.StatusOK, &rev)
	if rev.Status != store.ReviewPending || rev.Week != "2026-12-14" {
		t.Fatalf("requested: %+v", rev)
	}
	c.fail("POST", "/api/me/reviews/2026-12-15", nil, http.StatusBadRequest, "invalid_week")
	var list struct {
		Reviews  []store.WeeklyReview `json:"reviews"`
		ThisWeek string               `json:"thisWeek"`
	}
	c.call("GET", "/api/me/reviews", nil, http.StatusOK, &list)
	if len(list.Reviews) != 1 || list.ThisWeek == "" {
		t.Fatalf("reviews: %+v", list)
	}
}

func TestPatternsEndpoints(t *testing.T) {
	e := newEnv(t)
	c := e.login("admin", "geheim123")
	c.fail("GET", "/api/me/patterns", nil, http.StatusBadRequest, "invalid_offset")
	var p store.Patterns
	c.call("GET", "/api/me/patterns?offset=60", nil, http.StatusOK, &p)
	if len(p.Patterns) != 0 || p.Dismissed != 0 {
		t.Fatalf("empty diary: %+v", p)
	}
	c.fail("POST", "/api/me/patterns/dismissed", map[string]string{"key": ""}, http.StatusBadRequest, "invalid_pattern")
	c.call("POST", "/api/me/patterns/dismissed", map[string]string{"key": "kind:absent"}, http.StatusOK, nil)
	c.call("GET", "/api/me/patterns?offset=60", nil, http.StatusOK, &p)
	if p.Dismissed != 1 {
		t.Fatalf("dismissed: %+v", p)
	}
	c.call("DELETE", "/api/me/patterns/dismissed", nil, http.StatusOK, nil)
	c.call("GET", "/api/me/patterns?offset=60", nil, http.StatusOK, &p)
	if p.Dismissed != 0 {
		t.Fatalf("restored: %+v", p)
	}
}

func TestDiaryYearsEndpoint(t *testing.T) {
	e := newEnv(t)
	c := e.login("admin", "geheim123")
	var years []store.YearCount
	c.call("GET", "/api/me/years?offset=60", nil, http.StatusOK, &years)
	if years == nil || len(years) != 0 {
		t.Fatalf("no entries: %+v", years)
	}
	c.fail("GET", "/api/me/years", nil, http.StatusBadRequest, "invalid_offset")
	c.fail("GET", "/api/me/years?offset=2000", nil, http.StatusBadRequest, "invalid_offset")
}
