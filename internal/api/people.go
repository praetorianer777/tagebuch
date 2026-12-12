package api

import (
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
)

func (s *Server) knownPersons(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.KnownPersons(r.Context(), userFrom(r).ID)
	s.respond(w, http.StatusOK, list, err)
}

func (s *Server) forgetPerson(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	// chi matches on the escaped path when there is one, so the parameter
	// is still escaped then.
	if r.URL.RawPath != "" {
		unescaped, err := url.PathUnescape(key)
		if err != nil {
			writeError(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		key = unescaped
	}
	err := s.Store.ForgetPerson(r.Context(), userFrom(r).ID, key)
	s.respond(w, http.StatusOK, map[string]bool{"deleted": err == nil}, err)
}
