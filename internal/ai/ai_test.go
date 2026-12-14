package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestTranscribe(t *testing.T) {
	var prompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" || r.FormValue("language") != "de" || r.FormValue("model") != "m" ||
			r.FormValue("prompt") != prompt {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if _, _, err := r.FormFile("file"); err != nil {
			http.Error(w, "no file", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"text": " Hallo Welt. "})
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "a.webm")
	_ = os.WriteFile(path, []byte("audio"), 0o600)
	for _, prompt = range []string{"Marie, Paul.", ""} {
		text, err := Transcriber{URL: srv.URL, Model: "m", Language: "de"}.Transcribe(context.Background(), path, prompt)
		if err != nil || text != "Hallo Welt." {
			t.Fatalf("prompt %q: got %q, %v", prompt, text, err)
		}
	}
}

func TestUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "loading", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	_, err := Classifier{URL: srv.URL, Model: "m"}.Classify(context.Background(), "x")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("503: got %v", err)
	}
	srv.Close()
	_, err = Classifier{URL: srv.URL, Model: "m"}.Classify(context.Background(), "x")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("connection refused: got %v", err)
	}
}

func TestSetupErrorsWait(t *testing.T) {
	for status, wait := range map[int]bool{
		http.StatusNotFound: true, http.StatusUnauthorized: true, http.StatusForbidden: true,
		http.StatusBadRequest: false, http.StatusRequestEntityTooLarge: false,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"error":"model \"m\" not found"}`, status)
		}))
		_, err := Classifier{URL: srv.URL, Model: "m"}.Classify(context.Background(), "x")
		srv.Close()
		if err == nil || errors.Is(err, ErrUnavailable) != wait {
			t.Errorf("%d: got %v, want waiting %v", status, err, wait)
		}
	}
}

func TestClassify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model  string         `json:"model"`
			Format map[string]any `json:"format"`
			Think  bool           `json:"think"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if r.URL.Path != "/api/chat" || req.Model != "m" || req.Format == nil || req.Think {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		content := `{"title":"Einschulung","mood":"positive","family":true,"persons":[{"mention":"Greta","name":"Greta"}]}`
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": content}})
	}))
	defer srv.Close()
	res, err := Classifier{URL: srv.URL, Model: "m"}.Classify(context.Background(), "Greta wurde eingeschult.")
	if err != nil {
		t.Fatal(err)
	}
	if res.Mood != "positive" || !res.Family || res.Title != "Einschulung" || len(res.Persons) != 1 {
		t.Fatalf("got %+v", res)
	}
}

func TestClassifyOpenAI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model          string `json:"model"`
			ResponseFormat struct {
				Type       string `json:"type"`
				JSONSchema struct {
					Schema map[string]any `json:"schema"`
				} `json:"json_schema"`
			} `json:"response_format"`
			Kwargs map[string]bool `json:"chat_template_kwargs"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" || req.Model != "m" ||
			req.ResponseFormat.Type != "json_schema" || req.ResponseFormat.JSONSchema.Schema == nil ||
			req.Kwargs["enable_thinking"] {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		content := `{"title":"Streit","mood":"negative","family":false,"persons":[]}`
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
	}))
	defer srv.Close()
	c := Classifier{API: APIOpenAI, URL: srv.URL + "/", Model: "m", Key: "k"}
	res, err := c.Classify(context.Background(), "Trouble with the neighbour, and it is not over.")
	if err != nil {
		t.Fatal(err)
	}
	if res.Mood != "negative" || res.Family || res.Title != "Streit" {
		t.Fatalf("got %+v", res)
	}
}
