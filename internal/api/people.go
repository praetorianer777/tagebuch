package api

import (
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func (s *Server) knownPersons(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.KnownPersons(r.Context(), userFrom(r).ID)
	s.respond(w, http.StatusOK, list, err)
}

// pathKey returns the memory key of the URL. chi matches on the escaped
// path when there is one, so the parameter is still escaped then.
func pathKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	key := chi.URLParam(r, "key")
	if r.URL.RawPath != "" {
		unescaped, err := url.PathUnescape(key)
		if err != nil {
			writeError(w, http.StatusNotFound, "not_found", "not found")
			return "", false
		}
		key = unescaped
	}
	return key, true
}

func (s *Server) forgetPerson(w http.ResponseWriter, r *http.Request) {
	key, ok := pathKey(w, r)
	if !ok {
		return
	}
	err := s.Store.ForgetPerson(r.Context(), userFrom(r).ID, key)
	s.respond(w, http.StatusOK, map[string]bool{"deleted": err == nil}, err)
}

func (s *Server) knownGroups(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.KnownGroups(r.Context(), userFrom(r).ID)
	s.respond(w, http.StatusOK, list, err)
}

func (s *Server) updateGroup(w http.ResponseWriter, r *http.Request) {
	key, ok := pathKey(w, r)
	if !ok {
		return
	}
	var in struct {
		Members []store.GroupMember `json:"members"`
	}
	if !decode(w, r, &in) {
		return
	}
	g, err := s.Store.UpdateGroup(r.Context(), userFrom(r).ID, key, in.Members)
	s.respond(w, http.StatusOK, g, err)
}

func (s *Server) forgetGroup(w http.ResponseWriter, r *http.Request) {
	key, ok := pathKey(w, r)
	if !ok {
		return
	}
	err := s.Store.ForgetGroup(r.Context(), userFrom(r).ID, key)
	s.respond(w, http.StatusOK, map[string]bool{"deleted": err == nil}, err)
}
