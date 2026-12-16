package api

import (
	"context"
	"net/http"
)

func (s *Server) members(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Members(r.Context(), userFrom(r).ID)
	s.respond(w, http.StatusOK, list, err)
}

func (s *Server) listQuestions(w http.ResponseWriter, r *http.Request) {
	q, err := s.Store.QuestionsOf(r.Context(), userFrom(r).ID)
	s.respond(w, http.StatusOK, q, err)
}

func (s *Server) ask(w http.ResponseWriter, r *http.Request) {
	var in struct {
		To   int64  `json:"to"`
		Text string `json:"text"`
	}
	if !decode(w, r, &in) {
		return
	}
	q, err := s.Store.Ask(r.Context(), userFrom(r).ID, in.To, in.Text)
	if err == nil && s.Asked != nil {
		go s.Asked(context.WithoutCancel(r.Context()), q)
	}
	s.respond(w, http.StatusCreated, q, err)
}

func (s *Server) withdraw(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	s.respond(w, http.StatusOK, map[string]bool{"withdrawn": true}, s.Store.Withdraw(r.Context(), userFrom(r).ID, id))
}

func (s *Server) decline(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Declined bool `json:"declined"`
	}
	if !decode(w, r, &in) {
		return
	}
	s.respond(w, http.StatusOK, map[string]bool{"declined": in.Declined}, s.Store.Decline(r.Context(), userFrom(r).ID, id, in.Declined))
}
