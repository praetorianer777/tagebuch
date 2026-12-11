package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/praetorianer777/tagebuch/internal/ai"
	"github.com/praetorianer777/tagebuch/internal/db"
	"github.com/praetorianer777/tagebuch/internal/store"
)

func TestPullOutlivesCaller(t *testing.T) {
	conn, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	started, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintln(w, `{"status":"pulling manifest"}`)
		w.(http.Flusher).Flush()
		close(started)
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = fmt.Fprintln(w, `{"status":"success"}`)
	}))
	defer srv.Close()
	m := &Manager{Store: store.New(conn), Defaults: map[string]string{LLMAPI: ai.APIOllama, LLMURL: srv.URL, LLMModel: "m"}}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- m.Pull(ctx, func(ai.PullProgress) {}) }()
	<-started
	if err := m.Pull(context.Background(), func(ai.PullProgress) {}); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("second pull: got %v", err)
	}
	cancel()
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("pull after the caller left: %v", err)
	}
	if m.pulling.Load() {
		t.Fatal("still marked as pulling")
	}
}
