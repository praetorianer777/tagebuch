package api

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func (c *client) answer(clientID string, question int64, out *store.Entry) {
	c.e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("clientId", clientID)
	_ = mw.WriteField("recordedAt", "2026-12-11T13:42:05+01:00")
	_ = mw.WriteField("prompt", "Wie war deine Hochzeit?")
	_ = mw.WriteField("question", fmt.Sprint(question))
	fw, _ := mw.CreateFormFile("audio", "aufnahme.webm")
	_, _ = fw.Write(webm)
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, c.e.srv.URL+"/api/entries", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	c.do(req, http.StatusCreated, out)
}

func TestFamilyQuestions(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	var oma store.User
	admin.call("POST", "/api/users", store.UserInput{Username: "oma", DisplayName: "Oma Hilde", Password: "kuchen123"},
		http.StatusCreated, &oma)
	o := e.login("oma", "kuchen123")

	var members []store.Member
	admin.call("GET", "/api/members", nil, http.StatusOK, &members)
	if len(members) != 1 || members[0].DisplayName != "Oma Hilde" {
		t.Fatalf("members: %+v", members)
	}

	admin.fail("POST", "/api/questions", map[string]any{"to": oma.ID, "text": "  "}, http.StatusBadRequest, "question_empty")
	admin.fail("POST", "/api/questions", map[string]any{"to": 999, "text": "Hallo?"}, http.StatusBadRequest, "question_to")
	o.fail("POST", "/api/questions", map[string]any{"to": oma.ID, "text": "Hallo?"}, http.StatusBadRequest, "question_self")
	var q store.Question
	admin.call("POST", "/api/questions", map[string]any{"to": oma.ID, "text": " Wie war deine\nHochzeit? "},
		http.StatusCreated, &q)
	if q.Text != "Wie war deine Hochzeit?" || q.To.DisplayName != "Oma Hilde" || q.Answered {
		t.Fatalf("asked: %+v", q)
	}
	select {
	case n := <-e.asked:
		if n.ID != q.ID || n.To.ID != oma.ID || n.From.DisplayName != "admin" {
			t.Errorf("reported: %+v", n)
		}
	case <-time.After(5 * time.Second):
		t.Error("the new question was not reported")
	}
	if len(e.asked) != 0 {
		t.Errorf("refused questions reported: %d", len(e.asked))
	}

	var qs store.Questions
	o.call("GET", "/api/questions", nil, http.StatusOK, &qs)
	if len(qs.Received) != 1 || len(qs.Asked) != 0 || qs.Received[0].From.DisplayName != "admin" {
		t.Fatalf("oma's questions: %+v", qs)
	}

	var entry store.Entry
	o.answer("a-1", q.ID, &entry)
	if entry.QuestionID == nil || *entry.QuestionID != q.ID || entry.Asker != "admin" {
		t.Fatalf("answer: %+v", entry)
	}
	o.call("GET", "/api/questions", nil, http.StatusOK, &qs)
	if r := qs.Received[0]; !r.Answered || len(r.Answers) != 1 || r.Answers[0] != entry.ID {
		t.Fatalf("answered for oma: %+v", r)
	}
	// Private answers stay hidden from the asker, even that they exist.
	admin.call("GET", "/api/questions", nil, http.StatusOK, &qs)
	if a := qs.Asked[0]; a.Answered || len(a.Answers) != 0 {
		t.Fatalf("private answer shown to asker: %+v", a)
	}

	e.work()
	path := fmt.Sprintf("/api/entries/%d", entry.ID)
	o.call("GET", path, nil, http.StatusOK, &entry)
	o.call("PUT", path, store.EntryInput{Title: "Die Hochzeit", Text: entry.Text, Mood: "positive", Shared: true,
		Persons: entry.Persons, Kind: entry.Kind, Period: entry.Period}, http.StatusOK, nil)
	o.call("POST", path+"/confirm", nil, http.StatusOK, nil)
	admin.call("GET", "/api/questions", nil, http.StatusOK, &qs)
	if a := qs.Asked[0]; len(a.Answers) != 1 || a.Answers[0] != entry.ID {
		t.Fatalf("shared answer: %+v", a)
	}

	// A question asked of someone else does not attach.
	var mine store.Question
	o.call("POST", "/api/questions", map[string]any{"to": 1, "text": "Und deine?"}, http.StatusCreated, &mine)
	var other store.Entry
	o.answer("a-2", mine.ID, &other)
	if other.QuestionID != nil {
		t.Fatalf("attached to a question asked of someone else: %+v", other)
	}

	qpath := fmt.Sprintf("/api/questions/%d", q.ID)
	admin.call("PUT", qpath+"/declined", map[string]bool{"declined": true}, http.StatusNotFound, nil)
	o.call("PUT", qpath+"/declined", map[string]bool{"declined": true}, http.StatusOK, nil)
	o.call("GET", "/api/questions", nil, http.StatusOK, &qs)
	if !qs.Received[0].Declined {
		t.Fatalf("not declined: %+v", qs.Received[0])
	}

	o.call("DELETE", qpath, nil, http.StatusNotFound, nil)
	admin.call("DELETE", qpath, nil, http.StatusOK, nil)
	o.call("GET", path, nil, http.StatusOK, &entry)
	if entry.QuestionID != nil || entry.Prompt != "Wie war deine Hochzeit?" {
		t.Fatalf("entry after withdrawing: %+v", entry)
	}
}
