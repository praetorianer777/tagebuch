package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/praetorianer777/tagebuch/internal/ai"
	"github.com/praetorianer777/tagebuch/internal/store"
)

func (s *Server) listSettings(w http.ResponseWriter, r *http.Request) {
	list, err := s.Services.List(r.Context())
	s.respond(w, http.StatusOK, list, err)
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var changes map[string]*string
	if !decode(w, r, &changes) {
		return
	}
	err := s.Services.Update(r.Context(), changes)
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	s.Log.Info("settings changed", "by", userFrom(r).Username, "count", len(changes))
	// Entries held back because a service was unreachable get another try
	// with the new settings.
	s.Wake()
	s.listSettings(w, r)
}

func (s *Server) testSettings(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	if chi.URLParam(r, "service") == "immich" {
		writeJSON(w, http.StatusOK, s.testImmich(ctx))
		return
	}
	if chi.URLParam(r, "service") == "gotree" {
		writeJSON(w, http.StatusOK, s.Bridge.Test(ctx))
		return
	}
	res, err := s.Services.Test(ctx, chi.URLParam(r, "service"))
	s.respond(w, http.StatusOK, res, err)
}

func (s *Server) modelStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	st, err := s.Services.Model(ctx)
	s.respond(w, http.StatusOK, st, err)
}

// pullLine is one line of the newline-delimited JSON that pullModel sends:
// progress lines, then one line with Done set and, on failure, Error.
type pullLine struct {
	ai.PullProgress
	Done  bool   `json:"done,omitempty"`
	Error string `json:"error,omitempty"`
}

func (s *Server) pullModel(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	started := false
	send := func(l pullLine) {
		if !started {
			started = true
			w.Header().Set("Content-Type", "application/x-ndjson")
			// Keeps reverse proxies such as nginx from holding the progress back.
			w.Header().Set("X-Accel-Buffering", "no")
			w.WriteHeader(http.StatusOK)
		}
		// Once the browser is gone writes fail; the download goes on anyway.
		if err := json.NewEncoder(w).Encode(l); err == nil {
			_ = rc.Flush()
		}
	}
	user := userFrom(r).Username
	err := s.Services.Pull(r.Context(), func(p ai.PullProgress) { send(pullLine{PullProgress: p}) })
	if !started && (errors.Is(err, store.ErrInvalid) || errors.Is(err, store.ErrConflict)) {
		s.respond(w, 0, nil, err)
		return
	}
	if err != nil {
		s.Log.Warn("model download failed", "by", user, "err", err)
		send(pullLine{Done: true, Error: err.Error()})
		return
	}
	s.Log.Info("model downloaded", "by", user)
	send(pullLine{PullProgress: ai.PullProgress{Status: "success"}, Done: true})
}
