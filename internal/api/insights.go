package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/praetorianer777/tagebuch/internal/store"
)

func (s *Server) location() *time.Location {
	if s.Location != nil {
		return s.Location
	}
	return time.Local
}

func (s *Server) reviews(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Reviews(r.Context(), userFrom(r).ID)
	s.respond(w, http.StatusOK, map[string]any{
		"reviews":  list,
		"thisWeek": store.WeekStart(s.now().In(s.location())).Format(time.DateOnly),
	}, err)
}

// requestReview has the review of a week written, or written again.
func (s *Server) requestReview(w http.ResponseWriter, r *http.Request) {
	rev, err := s.Store.RequestReview(r.Context(), userFrom(r).ID, chi.URLParam(r, "week"), s.location())
	if err == nil {
		s.Wake()
	}
	s.respond(w, http.StatusOK, rev, err)
}

// moods counts the moods of the user's entries between from and to (local
// dates, to included) at offset minutes east of UTC.
func (s *Server) moods(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, errO := strconv.Atoi(q.Get("offset"))
	from, errF := time.Parse(time.DateOnly, q.Get("from"))
	to, errT := time.Parse(time.DateOnly, q.Get("to"))
	if errO != nil || errF != nil || errT != nil || offset < -16*60 || offset > 16*60 || to.Before(from) ||
		to.Sub(from) > 3*366*24*time.Hour {
		writeError(w, http.StatusBadRequest, "invalid_range", "want from and to as YYYY-MM-DD and offset in minutes")
		return
	}
	shift := time.Duration(offset) * time.Minute
	st, err := s.Store.MoodStats(r.Context(), userFrom(r).ID, from.Add(-shift), to.AddDate(0, 0, 1).Add(-shift), offset)
	s.respond(w, http.StatusOK, st, err)
}

// utcOffset reads the user's offset from UTC in minutes from the query.
func utcOffset(w http.ResponseWriter, r *http.Request) (time.Duration, bool) {
	offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if err != nil || offset < -16*60 || offset > 16*60 {
		writeError(w, http.StatusBadRequest, "invalid_offset", "want offset in minutes")
		return 0, false
	}
	return time.Duration(offset) * time.Minute, true
}

func (s *Server) patterns(w http.ResponseWriter, r *http.Request) {
	offset, ok := utcOffset(w, r)
	if !ok {
		return
	}
	p, err := s.Store.Patterns(r.Context(), userFrom(r).ID, offset)
	s.respond(w, http.StatusOK, p, err)
}

func (s *Server) diaryYears(w http.ResponseWriter, r *http.Request) {
	offset, ok := utcOffset(w, r)
	if !ok {
		return
	}
	years, err := s.Store.DiaryYears(r.Context(), userFrom(r).ID, offset)
	s.respond(w, http.StatusOK, years, err)
}

func (s *Server) dismissPattern(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if !decode(w, r, &in) {
		return
	}
	err := s.Store.DismissPattern(r.Context(), userFrom(r).ID, in.Key)
	s.respond(w, http.StatusOK, map[string]bool{"dismissed": err == nil}, err)
}

func (s *Server) restorePatterns(w http.ResponseWriter, r *http.Request) {
	err := s.Store.RestorePatterns(r.Context(), userFrom(r).ID)
	s.respond(w, http.StatusOK, map[string]bool{"restored": err == nil}, err)
}
