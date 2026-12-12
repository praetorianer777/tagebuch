package api

import (
	"net/http"
	"time"

	"github.com/praetorianer777/tagebuch/internal/store"
)

var errSince = store.NewError(store.ErrInvalid, "invalid_since", "since: want YYYY-MM-DD", nil)

// correctionStats tells admins how often the model's suggestions were
// corrected, over all accounts but without any content of the entries.
func (s *Server) correctionStats(w http.ResponseWriter, r *http.Request) {
	var since time.Time
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.DateOnly, v)
		if err != nil {
			s.respond(w, 0, nil, errSince)
			return
		}
		since = t
	}
	st, err := s.Store.CorrectionStats(r.Context(), since)
	s.respond(w, http.StatusOK, st, err)
}
