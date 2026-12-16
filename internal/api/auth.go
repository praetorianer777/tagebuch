package api

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func (s *Server) authState(w http.ResponseWriter, r *http.Request) {
	u, ok := s.sessionUser(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"loggedIn": false, "version": s.Version})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"loggedIn": true, "user": u, "version": s.Version})
}

func (s *Server) cookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: cookieName, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid JSON")
		return false
	}
	return true
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	key := "login:" + strings.ToLower(strings.TrimSpace(in.Username))
	if !s.attempt(w, key) {
		return
	}
	u, err := s.Store.Authenticate(r.Context(), in.Username, in.Password)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "wrong_credentials", "wrong username or password")
		return
	}
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	s.attempts.give(key, s.now())
	token, err := s.Store.CreateSession(r.Context(), u.ID)
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	http.SetCookie(w, s.cookie(r, token, int(store.SessionTTL/time.Second)))
	writeJSON(w, http.StatusOK, map[string]any{"loggedIn": true, "user": u})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := s.Store.DeleteSession(r.Context(), c.Value); err != nil {
			s.respond(w, 0, nil, err)
			return
		}
	}
	http.SetCookie(w, s.cookie(r, "", -1))
	writeJSON(w, http.StatusOK, map[string]bool{"loggedIn": false})
}

func currentToken(r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decode(w, r, &in) {
		return
	}
	// Someone holding a session must not be able to guess the current
	// password faster than at the login.
	key := "password:" + strconv.FormatInt(userFrom(r).ID, 10)
	if !s.attempt(w, key) {
		return
	}
	err := s.Store.ChangePassword(r.Context(), userFrom(r).ID, in.Current, in.New, currentToken(r))
	if err == nil {
		s.attempts.give(key, s.now())
	}
	s.respond(w, http.StatusOK, map[string]bool{"changed": err == nil}, err)
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListUsers(r.Context())
	s.respond(w, http.StatusOK, list, err)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in store.UserInput
	if !decode(w, r, &in) {
		return
	}
	u, err := s.Store.CreateUser(r.Context(), in)
	s.respond(w, http.StatusCreated, u, err)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in store.UserInput
	if !decode(w, r, &in) {
		return
	}
	u, err := s.Store.UpdateUser(r.Context(), id, in, currentToken(r))
	s.respond(w, http.StatusOK, u, err)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if id == userFrom(r).ID {
		writeError(w, http.StatusConflict, "delete_self", "you cannot delete your own account")
		return
	}
	entries, err := s.Store.DeleteUser(r.Context(), id)
	if err == nil {
		for _, e := range entries {
			if ferr := s.Archive.Remove(e); ferr != nil {
				s.Log.Warn("could not remove files of deleted entry", "entry", e.ID, "err", ferr)
			}
		}
		s.Log.Info("account deleted", "user", id, "entries", len(entries), "by", userFrom(r).Username)
	}
	s.respond(w, http.StatusOK, map[string]int{"deletedEntries": len(entries)}, err)
}

// attempt takes a token for one password check under key; when none is
// left it answers 429 and returns false.
func (s *Server) attempt(w http.ResponseWriter, key string) bool {
	now := s.now()
	for _, l := range []struct {
		limiter *limiter
		key     string
	}{{s.anyAttempt, "*"}, {s.attempts, key}} {
		if ok, wait := l.limiter.take(l.key, now); !ok {
			secs := int(math.Ceil(wait.Seconds()))
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			writeJSON(w, http.StatusTooManyRequests, errorBody{Error: "too many attempts, try again later",
				Code: "too_many_attempts", Params: map[string]any{"seconds": secs}})
			return false
		}
	}
	return true
}
