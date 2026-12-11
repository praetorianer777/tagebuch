package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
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
	res, err := s.Services.Test(ctx, chi.URLParam(r, "service"))
	s.respond(w, http.StatusOK, res, err)
}
