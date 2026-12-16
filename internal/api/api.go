// Package api serves the JSON API and the embedded web app.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/praetorianer777/tagebuch/internal/archive"
	"github.com/praetorianer777/tagebuch/internal/bridge"
	"github.com/praetorianer777/tagebuch/internal/services"
	"github.com/praetorianer777/tagebuch/internal/store"
)

const cookieName = "tagebuch_session"

// Server holds what the handlers need.
type Server struct {
	Store   *store.Store
	Archive archive.Archive
	// DataDir holds the database; backups put their snapshot there.
	DataDir  string
	Services *services.Manager
	// Bridge sends family entries to GoTree.
	Bridge    *bridge.Bridge
	MaxUpload int64
	Frontend  fs.FS
	Log       *slog.Logger
	// Wake tells the worker that an entry is waiting.
	Wake func()
	// Asked is told of every new question, after it is saved; nil means
	// nobody is notified.
	Asked func(context.Context, store.Question)
	// VAPIDPublicKey is the key browsers subscribe to pushes with.
	VAPIDPublicKey string
	// Version is the release the server was built from, shown in the app.
	Version string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Location is where weeks of the weekly review begin; nil means
	// time.Local, as for the worker.
	Location *time.Location

	// Password checks: per account, and for all accounts together so many
	// made-up names cannot keep the CPU busy with PBKDF2.
	attempts, anyAttempt *limiter
}

// Handler returns the HTTP handler for the whole app.
func (s *Server) Handler() http.Handler {
	s.attempts = newLimiter(5, 20*time.Second)
	s.anyAttempt = newLimiter(20, time.Second)
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)
	r.Route("/api", func(r chi.Router) {
		r.Use(middleware.NoCache)
		// Refuses state-changing requests from other origins (CSRF).
		r.Use(http.NewCrossOriginProtection().Handler)
		r.Get("/auth/state", s.authState)
		r.Post("/auth/login", s.login)
		r.Post("/auth/logout", s.logout)
		r.Group(func(r chi.Router) {
			r.Use(s.requireUser)
			r.Put("/me/password", s.changePassword)
			r.Get("/me/reminder", s.getReminder)
			r.Put("/me/reminder", s.putReminder)
			r.Delete("/me/reminder", s.deleteReminder)
			r.Get("/me/people", s.knownPersons)
			r.Get("/me/prompts", s.answeredPrompts)
			r.Delete("/me/people/{key}", s.forgetPerson)
			r.Get("/me/groups", s.knownGroups)
			r.Put("/me/groups/{key}", s.updateGroup)
			r.Delete("/me/groups/{key}", s.forgetGroup)
			r.Get("/me/reviews", s.reviews)
			r.Post("/me/reviews/{week}", s.requestReview)
			r.Get("/me/moods", s.moods)
			r.Get("/me/patterns", s.patterns)
			r.Get("/me/years", s.diaryYears)
			r.Post("/me/patterns/dismissed", s.dismissPattern)
			r.Delete("/me/patterns/dismissed", s.restorePatterns)
			r.Get("/me/immich", s.myImmich)
			r.Put("/me/immich", s.setImmichKey)
			r.Delete("/me/immich", s.clearImmichKey)
			r.Get("/me/immich/search", s.searchImmich)
			r.Get("/me/immich/assets/{asset}/thumbnail", s.immichThumbnail)
			r.Get("/me/gotree", s.myGoTree)
			r.Put("/me/gotree", s.setGoTreePerson)
			r.Delete("/me/gotree", s.clearGoTreePerson)
			r.Get("/me/gotree/persons", s.searchGoTree)
			r.Get("/status", s.status)
			r.Get("/entries", s.listEntries)
			r.Post("/entries", s.createEntry)
			r.Post("/entries/retry-failed", s.retryFailed)
			r.Get("/entries/on-this-day", s.onThisDay)
			r.Get("/entries/{id}", s.getEntry)
			r.Put("/entries/{id}", s.updateEntry)
			r.Delete("/entries/{id}", s.deleteEntry)
			r.Get("/entries/{id}/audio", s.audio)
			r.Put("/entries/{id}/photos", s.setPhotos)
			r.Post("/entries/{id}/photos/note", s.noteInImmich)
			r.Get("/entries/{id}/photos/{asset}", s.entryPhoto)
			r.Get("/persons", s.listPersons)
			r.Put("/persons", s.correctPerson)
			r.Get("/members", s.members)
			r.Get("/questions", s.listQuestions)
			r.Post("/questions", s.ask)
			r.Delete("/questions/{id}", s.withdraw)
			r.Put("/questions/{id}/declined", s.decline)
			r.Post("/entries/{id}/confirm", s.confirm)
			r.Post("/entries/{id}/process", s.process)
			r.Get("/entries/{id}/gotree", s.goTreePreview)
			r.Post("/entries/{id}/gotree", s.sendToGoTree)
			r.Get("/export", s.export)
			r.Group(func(r chi.Router) {
				r.Use(requireAdmin)
				r.Get("/users", s.listUsers)
				r.Post("/users", s.createUser)
				r.Put("/users/{id}", s.updateUser)
				r.Delete("/users/{id}", s.deleteUser)
				r.Get("/settings", s.listSettings)
				r.Put("/settings", s.updateSettings)
				r.Post("/settings/test/{service}", s.testSettings)
				r.Get("/settings/model", s.modelStatus)
				r.Post("/settings/pull", s.pullModel)
				r.Get("/backup", s.backup)
				r.Get("/stats/corrections", s.correctionStats)
			})
		})
		r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "not_found", "not found")
		})
	})
	r.Handle("/*", s.spa())
	return r
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; media-src 'self' blob:; "+
			"style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		h.Set("Permissions-Policy", "microphone=(self), camera=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

type ctxKey struct{}

func userFrom(r *http.Request) store.User {
	u, _ := r.Context().Value(ctxKey{}).(store.User)
	return u
}

func (s *Server) sessionUser(r *http.Request) (store.User, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return store.User{}, false
	}
	u, err := s.Store.UserForSession(r.Context(), c.Value)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.Log.Error("session lookup", "err", err)
	}
	return u, err == nil
}

func (s *Server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := s.sessionUser(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "login_required", "login required")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

func requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !userFrom(r).IsAdmin {
			writeError(w, http.StatusForbidden, "admins_only", "admins only")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// errorBody is the JSON body of every failed request. Error stays English
// for older clients; Code and Params let the web app translate it.
type errorBody struct {
	Error  string         `json:"error"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, errorBody{Error: msg, Code: code})
}

func writeCoded(w http.ResponseWriter, status int, e *store.Error) {
	writeJSON(w, status, errorBody{Error: e.Message, Code: e.Code, Params: e.Params})
}

func (s *Server) respond(w http.ResponseWriter, status int, v any, err error) {
	if err == nil {
		writeJSON(w, status, v)
		return
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, store.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, store.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, store.ErrUpstream):
		status = http.StatusBadGateway
	default:
		s.Log.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	var coded *store.Error
	switch {
	case errors.As(err, &coded):
		writeCoded(w, status, coded)
	case status == http.StatusNotFound:
		writeError(w, status, "not_found", "not found")
	case status == http.StatusBadRequest:
		writeError(w, status, "invalid", err.Error())
	case status == http.StatusBadGateway:
		s.Log.Warn("upstream failed", "err", err)
		writeError(w, status, "upstream", "a service the request needs failed")
	default:
		writeError(w, status, "conflict", err.Error())
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "not_found", "not found")
		return 0, false
	}
	return id, true
}

func (s *Server) spa() http.Handler {
	files := http.FileServerFS(s.Frontend)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if info, err := fs.Stat(s.Frontend, path); err == nil && !info.IsDir() {
				if strings.HasPrefix(path, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "no-cache")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(s.Frontend, "index.html")
		if err != nil {
			http.Error(w, "frontend not built: run make build", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}
