package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelPresent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" || r.Header.Get("Authorization") != "Bearer k" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprint(w, `{"models":[{"name":"qwen3.5:4b","model":"qwen3.5:4b"},{"name":"llama3:latest","model":"llama3:latest"}]}`)
	}))
	defer srv.Close()
	for model, want := range map[string]bool{"qwen3.5:4b": true, "llama3": true, "qwen3.5:9b": false, "qwen3.5": false} {
		got, err := Classifier{URL: srv.URL, Model: model, Key: "k"}.ModelPresent(context.Background())
		if err != nil || got != want {
			t.Errorf("%s: got %v, %v, want %v", model, got, err, want)
		}
	}
}

func fakePull(t *testing.T, lines ...string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if r.URL.Path != "/api/pull" || r.Method != http.MethodPost || req.Model != "m" || !req.Stream {
			http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
			return
		}
		for _, l := range lines {
			_, _ = fmt.Fprintln(w, l)
			w.(http.Flusher).Flush()
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPullModel(t *testing.T) {
	srv := fakePull(t,
		`{"status":"pulling manifest"}`,
		`{"status":"pulling abc","digest":"sha256:abc","total":100,"completed":40}`,
		`{"status":"pulling abc","digest":"sha256:abc","total":100,"completed":100}`,
		`{"status":"verifying sha256 digest"}`,
		`{"status":"success"}`,
	)
	var got []PullProgress
	err := Classifier{URL: srv.URL, Model: "m"}.PullModel(context.Background(), func(p PullProgress) { got = append(got, p) })
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[1].Completed != 40 || got[1].Total != 100 || got[3].Status != "verifying sha256 digest" {
		t.Fatalf("got %+v", got)
	}
}

func TestPullModelErrors(t *testing.T) {
	inStream := fakePull(t, `{"status":"pulling manifest"}`, `{"error":"pull model manifest: file does not exist"}`)
	err := Classifier{URL: inStream.URL, Model: "m"}.PullModel(context.Background(), func(PullProgress) {})
	if err == nil || !strings.Contains(err.Error(), "file does not exist") {
		t.Fatalf("error in stream: got %v", err)
	}

	cut := fakePull(t, `{"status":"pulling manifest"}`)
	err = Classifier{URL: cut.URL, Model: "m"}.PullModel(context.Background(), func(PullProgress) {})
	if err == nil || !strings.Contains(err.Error(), "without success") {
		t.Fatalf("stream ended early: got %v", err)
	}

	err = Classifier{URL: cut.URL, Model: "other"}.PullModel(context.Background(), func(PullProgress) {})
	if err == nil || !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "bad request") {
		t.Fatalf("status 400: got %v", err)
	}
}
