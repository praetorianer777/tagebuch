package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/praetorianer777/tagebuch/internal/immich"
	"github.com/praetorianer777/tagebuch/internal/services"
	"github.com/praetorianer777/tagebuch/internal/store"
)

var (
	errImmichOff = store.NewError(store.ErrInvalid, "immich_off", "Immich is not set up", nil)
	errNoKey     = store.NewError(store.ErrInvalid, "immich_no_key", "no Immich API key for this account", nil)
	errImmichKey = store.NewError(store.ErrInvalid, "immich_key", "Immich refused the API key", nil)
	errImmichOut = store.NewError(store.ErrUpstream, "immich_unreachable", "Immich cannot be reached", nil)
	errNotLinked = store.NewError(store.ErrNotFound, "not_found", "not found", nil)
)

func (s *Server) immichURL(ctx context.Context) (string, error) {
	c, err := s.Services.Current(ctx)
	if err != nil {
		return "", err
	}
	if u := strings.TrimSpace(c[services.ImmichURL]); u != "" {
		return u, nil
	}
	return "", errImmichOff
}

// immichFor is the Immich client with userID's own key.
func (s *Server) immichFor(ctx context.Context, userID int64) (*immich.Client, error) {
	u, err := s.immichURL(ctx)
	if err != nil {
		return nil, err
	}
	key, err := s.Store.ImmichKey(ctx, userID)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, errNoKey
	}
	return &immich.Client{BaseURL: u, Key: key, HTTP: s.Services.Client}, nil
}

// immichErr turns client errors into ones the app can show.
func immichErr(err error) error {
	switch {
	case errors.Is(err, immich.ErrKey):
		return errImmichKey
	case errors.Is(err, immich.ErrNotFound):
		return errNotLinked
	case errors.Is(err, immich.ErrUnreachable), errors.Is(err, context.DeadlineExceeded):
		return errImmichOut
	}
	return err
}

type immichState struct {
	// Configured: an admin set the Immich address.
	Configured bool `json:"configured"`
	// Connected: this account has a key that works.
	Connected bool   `json:"connected"`
	Name      string `json:"name,omitempty"`
	Error     string `json:"error,omitempty"`
}

func (s *Server) myImmich(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	c, err := s.immichFor(ctx, userFrom(r).ID)
	switch {
	case errors.Is(err, errImmichOff):
		writeJSON(w, http.StatusOK, immichState{})
		return
	case errors.Is(err, errNoKey):
		writeJSON(w, http.StatusOK, immichState{Configured: true})
		return
	case err != nil:
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	name, err := c.Me(ctx)
	st := immichState{Configured: true, Connected: err == nil, Name: name}
	var coded *store.Error
	if errors.As(immichErr(err), &coded) {
		st.Error = coded.Code
	}
	writeJSON(w, http.StatusOK, st)
}

// setImmichKey checks a key against Immich before keeping it.
func (s *Server) setImmichKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, err := s.immichURL(r.Context())
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	in.Key = strings.TrimSpace(in.Key)
	if in.Key == "" || len(in.Key) > 200 {
		s.respond(w, http.StatusOK, nil, errImmichKey)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	name, err := (&immich.Client{BaseURL: u, Key: in.Key, HTTP: s.Services.Client}).Me(ctx)
	if err != nil {
		s.respond(w, http.StatusOK, nil, immichErr(err))
		return
	}
	err = s.Store.SetImmichKey(r.Context(), userFrom(r).ID, in.Key)
	s.respond(w, http.StatusOK, immichState{Configured: true, Connected: true, Name: name}, err)
}

func (s *Server) clearImmichKey(w http.ResponseWriter, r *http.Request) {
	err := s.Store.SetImmichKey(r.Context(), userFrom(r).ID, "")
	_, urlErr := s.immichURL(r.Context())
	s.respond(w, http.StatusOK, immichState{Configured: urlErr == nil}, err)
}

// searchImmich looks for photos in the user's own library: taken between
// from and to (RFC 3339), showing what q describes, or showing one of the
// people named in persons (comma separated, as Immich's face recognition
// names them).
func (s *Server) searchImmich(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	c, err := s.immichFor(ctx, userFrom(r).ID)
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	q := r.URL.Query()
	var query immich.Query
	for name, t := range map[string]*time.Time{"from": &query.From, "to": &query.To} {
		if v := q.Get(name); v != "" {
			if *t, err = time.Parse(time.RFC3339, v); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_range", name+": want RFC 3339")
				return
			}
		}
	}
	query.Text = strings.TrimSpace(q.Get("q"))
	query.Size = 60
	found := []immich.Asset{}
	var names []string
	for _, n := range strings.Split(q.Get("persons"), ",") {
		if n = strings.TrimSpace(n); n != "" && len(names) < 5 {
			names = append(names, n)
		}
	}
	// One search per person: Immich keeps only photos showing all of the
	// people given in one search.
	for _, n := range names {
		people, err := c.People(ctx, n)
		if err != nil {
			s.respond(w, http.StatusOK, nil, immichErr(err))
			return
		}
		for _, p := range people {
			pq := query
			pq.PersonIDs, pq.Size = []string{p.ID}, 30
			list, err := c.Search(ctx, pq)
			if err != nil {
				s.respond(w, http.StatusOK, nil, immichErr(err))
				return
			}
			found = append(found, list...)
		}
	}
	if len(names) == 0 || query.Text != "" {
		list, err := c.Search(ctx, query)
		if err != nil {
			s.respond(w, http.StatusOK, nil, immichErr(err))
			return
		}
		found = append(found, list...)
	}
	seen := map[string]bool{}
	out := found[:0]
	for _, a := range found {
		if !seen[a.ID] {
			seen[a.ID] = true
			out = append(out, a)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// immichThumbnail serves a photo of the user's own library, for choosing.
func (s *Server) immichThumbnail(w http.ResponseWriter, r *http.Request) {
	c, err := s.immichFor(r.Context(), userFrom(r).ID)
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	s.servePhoto(w, r, c, chi.URLParam(r, "asset"), "private, max-age=86400")
}

// entryPhoto serves a photo linked to an entry to everyone who may read
// the entry, from its author's library.
func (s *Server) entryPhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := s.Store.EntryFor(r.Context(), id, userFrom(r).ID)
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	asset := chi.URLParam(r, "asset")
	if !slices.Contains(e.Photos, asset) {
		s.respond(w, http.StatusOK, nil, errNotLinked)
		return
	}
	c, err := s.immichFor(r.Context(), e.UserID)
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	// Not kept in the browser: whoever opens the app on a shared device
	// later, or after the entry is no longer shared, would see it.
	s.servePhoto(w, r, c, asset, "private, no-store")
}

var photoTypes = []string{"image/jpeg", "image/webp", "image/png", "image/avif", "image/heic"}

func (s *Server) servePhoto(w http.ResponseWriter, r *http.Request, c *immich.Client, asset, cache string) {
	size := "thumbnail"
	if r.URL.Query().Get("size") == "preview" {
		size = "preview"
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	body, typ, err := c.Thumbnail(ctx, asset, size)
	if err != nil {
		s.respond(w, http.StatusOK, nil, immichErr(err))
		return
	}
	defer body.Close()
	// Only images go out under the app's origin, whatever Immich says.
	if t, _, _ := strings.Cut(typ, ";"); !slices.Contains(photoTypes, strings.TrimSpace(t)) {
		s.respond(w, http.StatusOK, nil, errImmichOut)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", cache)
	_, _ = io.Copy(w, io.LimitReader(body, 50<<20))
}

// setPhotos links photos to the user's own entry. Photos not linked before
// are checked against the user's library, so only their own can be linked.
func (s *Server) setPhotos(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Photos []string `json:"photos"`
	}
	if !decode(w, r, &in) {
		return
	}
	user := userFrom(r)
	e, err := s.Store.EntryFor(r.Context(), id, user.ID)
	if err == nil && e.UserID != user.ID {
		err = store.ErrNotFound
	}
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	if len(in.Photos) > store.MaxPhotos {
		_, err = s.Store.SetPhotos(r.Context(), id, user.ID, in.Photos)
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var c *immich.Client
	for _, a := range in.Photos {
		if slices.Contains(e.Photos, a) {
			continue
		}
		if c == nil {
			if c, err = s.immichFor(ctx, user.ID); err != nil {
				s.respond(w, http.StatusOK, nil, err)
				return
			}
		}
		if _, err := c.Asset(ctx, a); err != nil {
			s.respond(w, http.StatusOK, nil, immichErr(err))
			return
		}
	}
	e, err = s.Store.SetPhotos(r.Context(), id, user.ID, in.Photos)
	s.respond(w, http.StatusOK, e, err)
}

// noteInImmich adds the entry's title and date to the description of each
// linked photo in Immich, after what is there already.
func (s *Server) noteInImmich(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	if !decode(w, r, &in) {
		return
	}
	user := userFrom(r)
	e, err := s.Store.EntryFor(r.Context(), id, user.ID)
	if err == nil && e.UserID != user.ID {
		err = store.ErrNotFound
	}
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	note := strings.Join(strings.Fields(in.Note), " ")
	if note == "" || len([]rune(note)) > 300 {
		writeError(w, http.StatusBadRequest, "invalid_note", "note: 1 to 300 characters")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	c, err := s.immichFor(ctx, user.ID)
	if err != nil {
		s.respond(w, http.StatusOK, nil, err)
		return
	}
	changed := 0
	for _, a := range e.Photos {
		ok, err := c.AddNote(ctx, a, note)
		if err != nil {
			s.respond(w, http.StatusOK, nil, immichErr(err))
			return
		}
		if ok {
			changed++
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"changed": changed, "photos": len(e.Photos)})
}

func (s *Server) testImmich(ctx context.Context) services.TestResult {
	start := time.Now()
	u, err := s.immichURL(ctx)
	if err != nil {
		return services.TestResult{Detail: err.Error(), Code: "immich_off"}
	}
	v, err := (&immich.Client{BaseURL: u, HTTP: s.Services.Client}).Version(ctx)
	res := services.TestResult{OK: err == nil, Seconds: time.Since(start).Seconds()}
	if err != nil {
		res.Detail, res.Code = err.Error(), "immich_unreachable"
		return res
	}
	res.Detail, res.Code, res.Params = "Immich "+v, "immich_ok", map[string]any{"version": v}
	return res
}
