package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReview(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		asked = req.Messages[0].Content
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{
			"content": `{"review":"  Eine schöne Woche mit Marie.  "}`}})
	}))
	defer srv.Close()
	c := Classifier{API: APIOllama, URL: srv.URL, Model: "m"}
	day := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	got, err := c.Review(context.Background(), []DiaryEntry{
		{RecordedAt: day, Title: "Marie ist umgezogen", Text: "Heute haben wir es erfahren, und wir freuen uns.", Mood: "positive"},
		{RecordedAt: day.AddDate(0, 0, 2), Title: "Arzt", Text: "Der Termin war gut und das Herz schlägt.", Mood: "informative"},
	})
	if err != nil || got != "Eine schöne Woche mit Marie." {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, want := range []string{"Write in German", "[Monday 14 December] Marie ist umgezogen (mood: positive)",
		"[Wednesday 16 December] Arzt", "das Herz schlägt"} {
		if !strings.Contains(asked, want) {
			t.Errorf("prompt lacks %q:\n%s", want, asked)
		}
	}
	if _, err := c.Review(context.Background(), nil); err == nil {
		t.Error("review of no entries")
	}
}
