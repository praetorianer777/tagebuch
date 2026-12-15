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
