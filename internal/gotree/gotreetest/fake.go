// Package gotreetest is a fake GoTree server for tests: the endpoints the
// bridge uses, with tokens, the story upsert by external id and media that
// are kept once per content.
package gotreetest

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/gotree"
)

// Tokens the fake accepts.
const (
	EditToken = "gotree_edit"
	ReadToken = "gotree_read"
	// ScopedToken has only the scopes in Server.Scopes and answers like
	// GoTree 0.4: a 403 names the missing scopes.
	ScopedToken = "gotree_scoped"
)

// Companion is the scopes of GoTree's preset "Companion app: stories and
// recordings".
var Companion = []string{"stories:write", "media:write", "persons:read"}

// Story is a story as the fake keeps it.
type Story struct {
	ID         int64
	ExternalID string
	Input      map[string]any
	Links      []gotree.Link
	UpdatedAt  time.Time
	Media      []int64
}

// Medium is an uploaded file.
type Medium struct {
	ID       int64
	Name     string
	Kind     string
	Size     int
	Metadata gotree.Recording
}

// Server is the fake. Lock mu (via Do) to read or change its state while
// the server runs.
type Server struct {
	*httptest.Server
	mu sync.Mutex

	Version string
	// Old makes it a GoTree without stories by external id.
	Old bool
	// UploadLimit is the largest file accepted; 0 means no limit.
	UploadLimit int
	// Scopes is what ScopedToken may do; "private" is the private flag.
	Scopes []string
	// FailUploads makes uploads answer 500.
	FailUploads bool
	// FailMediaUpdates makes PUT /api/media/{id} answer 500.
	FailMediaUpdates bool
	// FailStoryGet, if set, is asked before each GET of a story by
	// external id with the number of that GET (from 1); true answers 500.
	FailStoryGet func(n int) bool
	storyGets    int

	Persons       map[int64]gotree.PersonRef
	Relationships map[[2]int64]gotree.Relationship
	// Trees lists the relatives /api/tree returns for a person.
	Trees   map[int64][]int64
	Stories map[string]*Story
	Media   map[int64]*Medium

	byHash   map[[32]byte]int64
	nextID   int64
	clock    time.Time
	Requests []string
}

// New starts a fake GoTree that stops with the test.
func New(t *testing.T) *Server {
	s := &Server{Version: "0.2.0", Persons: map[int64]gotree.PersonRef{},
		Relationships: map[[2]int64]gotree.Relationship{}, Trees: map[int64][]int64{}, Stories: map[string]*Story{},
		Media: map[int64]*Medium{}, byHash: map[[32]byte]int64{}, nextID: 100,
		clock: time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		s.json(w, http.StatusOK, map[string]string{"status": "ok", "version": s.Version, "database": "ok"})
	})
	mux.HandleFunc("GET /api/openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		paths := map[string]any{"/api/stories": map[string]any{}}
		if !s.Old {
			paths["/api/stories/by-external/{externalId}"] = map[string]any{}
		}
		s.json(w, http.StatusOK, map[string]any{"openapi": "3.1.0", "paths": paths})
	})
	mux.HandleFunc("GET /api/persons", s.authed(s.searchPersons, "persons:read"))
	mux.HandleFunc("GET /api/persons/{id}", s.authed(s.person, "persons:read"))
	mux.HandleFunc("GET /api/tree/{id}", s.authed(s.tree, "tree:read"))
	mux.HandleFunc("GET /api/relationship", s.authed(s.relationship, "tree:read", "private"))
	mux.HandleFunc("GET /api/stories/by-external/{ext}", s.authed(s.getStory, "stories:read"))
	mux.HandleFunc("PUT /api/stories/by-external/{ext}", s.authed(s.putStory, "stories:write"))
	mux.HandleFunc("PUT /api/stories/{id}", s.authed(func(w http.ResponseWriter, _ *http.Request) {
		s.fail(w, http.StatusNotFound, "not found")
	}, "stories:write"))
	mux.HandleFunc("POST /api/media", s.authed(s.upload, "media:write"))
	mux.HandleFunc("PUT /api/media/{id}", s.authed(s.updateMedium, "media:write"))
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

// Do runs f with the fake's state locked.
func (s *Server) Do(f func(s *Server)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s)
}

// AddPerson adds a person to the tree.
func (s *Server) AddPerson(id int64, given, surname, sex string) {
	s.Do(func(s *Server) {
		s.Persons[id] = gotree.PersonRef{ID: id, GivenNames: given, Surname: surname, Sex: sex}
	})
}

// Relate sets what b is to a in GoTree's terms.
func (s *Server) Relate(a, b int64, kind string, up, down int) {
	s.Do(func(s *Server) {
		r := gotree.Relationship{Kind: kind}
		if kind == "blood" || kind == "spouse_of_relative" || kind == "relative_of_spouse" {
			r.Kinship = &gotree.Kinship{Up: up, Down: down}
		}
		s.Relationships[[2]int64{a, b}] = r
	})
}

// EditStory changes a story as a GoTree user would, linking it to
// another person.
func (s *Server) EditStory(externalID string, personID int64) {
	s.Do(func(s *Server) {
		st := s.Stories[externalID]
		st.Links = append(st.Links, gotree.Link{EntityType: "person", EntityID: personID})
		st.UpdatedAt = s.tick()
	})
}

func (s *Server) tick() time.Time {
	s.clock = s.clock.Add(time.Second)
	return s.clock
}

func (s *Server) json(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) fail(w http.ResponseWriter, status int, msg string) {
	s.json(w, status, map[string]string{"error": msg})
}

func (s *Server) authed(h http.HandlerFunc, scopes ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || (token != EditToken && token != ReadToken && token != ScopedToken) {
			s.fail(w, http.StatusUnauthorized, "invalid, expired or revoked API token")
			return
		}
		if token == ReadToken && r.Method != http.MethodGet {
			s.fail(w, http.StatusForbidden, "you can only view this tree")
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if token == ScopedToken {
			var missing []string
			for _, sc := range scopes {
				area, _, _ := strings.Cut(sc, ":")
				if !slices.Contains(s.Scopes, sc) && !slices.Contains(s.Scopes, area+":write") {
					missing = append(missing, sc)
				}
			}
			if len(missing) > 0 {
				s.json(w, http.StatusForbidden, map[string]any{
					"error": "this API token lacks " + strings.Join(missing, ", "), "missingScopes": missing})
				return
			}
		}
		s.Requests = append(s.Requests, r.Method+" "+r.URL.Path)
		h(w, r)
	}
}

func (s *Server) searchPersons(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(r.URL.Query().Get("q"))
	items := []gotree.PersonRef{}
	for _, p := range s.Persons {
		for _, word := range strings.Fields(strings.ToLower(p.GivenNames + " " + p.Surname)) {
			if strings.HasPrefix(word, q) {
				items = append(items, p)
				break
			}
		}
	}
	slices.SortFunc(items, func(a, b gotree.PersonRef) int { return int(a.ID - b.ID) })
	if limit, _ := strconv.Atoi(r.URL.Query().Get("limit")); limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	s.json(w, http.StatusOK, map[string]any{"items": items, "total": len(s.Persons)})
}

func (s *Server) person(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	p, ok := s.Persons[id]
	if !ok {
		s.fail(w, http.StatusNotFound, "not found")
		return
	}
	s.json(w, http.StatusOK, p)
}

func (s *Server) tree(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if _, ok := s.Persons[id]; !ok {
		s.fail(w, http.StatusNotFound, "not found")
		return
	}
	persons := map[string]gotree.PersonRef{strconv.FormatInt(id, 10): s.Persons[id]}
	for _, rel := range s.Trees[id] {
		persons[strconv.FormatInt(rel, 10)] = s.Persons[rel]
	}
	s.json(w, http.StatusOK, map[string]any{"rootId": id, "persons": persons, "families": []any{}, "truncated": false})
}

func (s *Server) relationship(w http.ResponseWriter, r *http.Request) {
	a, _ := strconv.ParseInt(r.URL.Query().Get("a"), 10, 64)
	b, _ := strconv.ParseInt(r.URL.Query().Get("b"), 10, 64)
	rel, ok := s.Relationships[[2]int64{a, b}]
	if !ok {
		rel = gotree.Relationship{Kind: "none"}
		if a == b {
			rel.Kind = "self"
		}
	}
	s.json(w, http.StatusOK, rel)
}

func (s *Server) storyJSON(st *Story) map[string]any {
	links := make([]map[string]any, 0, len(st.Links))
	for _, l := range st.Links {
		links = append(links, map[string]any{"entityType": l.EntityType, "entityId": l.EntityID,
			"persons": []any{}})
	}
	out := map[string]any{"id": st.ID, "externalId": st.ExternalID, "links": links,
		"updatedAt": st.UpdatedAt.Format(time.RFC3339Nano), "createdAt": "2026-12-01T00:00:00Z"}
	for _, k := range []string{"title", "text", "date", "kind", "mood", "privacy"} {
		out[k] = st.Input[k]
	}
	return out
}

func (s *Server) getStory(w http.ResponseWriter, r *http.Request) {
	s.storyGets++
	if s.FailStoryGet != nil && s.FailStoryGet(s.storyGets) {
		s.fail(w, http.StatusInternalServerError, "database busy")
		return
	}
	if s.Old {
		s.fail(w, http.StatusNotFound, "not found")
		return
	}
	st, ok := s.Stories[r.PathValue("ext")]
	if !ok {
		s.fail(w, http.StatusNotFound, "not found")
		return
	}
	s.json(w, http.StatusOK, s.storyJSON(st))
}

func (s *Server) putStory(w http.ResponseWriter, r *http.Request) {
	ext := r.PathValue("ext")
	if s.Old {
		s.fail(w, http.StatusNotFound, "not found")
		return
	}
	var in map[string]any
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&in); err != nil {
		s.fail(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	allowed := []string{"externalId", "title", "text", "date", "placeId", "kind", "mood", "authorId", "privacy", "links"}
	for k := range in {
		if !slices.Contains(allowed, k) {
			s.fail(w, http.StatusBadRequest, "unknown field "+k)
			return
		}
	}
	if id, _ := in["externalId"].(string); id != "" && id != ext {
		s.fail(w, http.StatusUnprocessableEntity, "externalId differs from the path")
		return
	}
	if title, _ := in["title"].(string); title == "" {
		s.json(w, http.StatusUnprocessableEntity, map[string]any{"error": "invalid input",
			"fields": map[string]string{"title": "required"}})
		return
	}
	if a, ok := in["authorId"].(float64); ok {
		if _, found := s.Persons[int64(a)]; !found {
			s.json(w, http.StatusUnprocessableEntity, map[string]any{"error": "invalid input",
				"fields": map[string]string{"authorId": "no such person"}})
			return
		}
	}
	var links []gotree.Link
	raw, _ := json.Marshal(in["links"])
	_ = json.Unmarshal(raw, &links)
	for _, l := range links {
		if _, found := s.Persons[l.EntityID]; l.EntityType == "person" && !found {
			s.fail(w, http.StatusUnprocessableEntity, fmt.Sprintf("no person %d", l.EntityID))
			return
		}
	}
	status := http.StatusOK
	st, ok := s.Stories[ext]
	if !ok {
		s.nextID++
		st = &Story{ID: s.nextID, ExternalID: ext}
		s.Stories[ext] = st
		status = http.StatusCreated
	}
	st.Input, st.Links, st.UpdatedAt = in, links, s.tick()
	s.json(w, status, s.storyJSON(st))
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if s.FailUploads {
		s.fail(w, http.StatusInternalServerError, "disk full")
		return
	}
	f, h, err := r.FormFile("file")
	if err != nil {
		s.fail(w, http.StatusBadRequest, "no file")
		return
	}
	data, _ := io.ReadAll(f)
	if s.UploadLimit > 0 && len(data) > s.UploadLimit {
		s.fail(w, http.StatusRequestEntityTooLarge, "file too large")
		return
	}
	var st *Story
	if r.URL.Query().Get("entityType") == "story" {
		id, _ := strconv.ParseInt(r.URL.Query().Get("entityId"), 10, 64)
		for _, x := range s.Stories {
			if x.ID == id {
				st = x
			}
		}
		if st == nil {
			s.fail(w, http.StatusNotFound, "not found")
			return
		}
	}
	sum := sha256.Sum256(data)
	status := http.StatusOK
	id, ok := s.byHash[sum]
	if !ok {
		s.nextID++
		id = s.nextID
		kind := "audio"
		// GoTree's sniffing: WebM is a video unless the name says .weba.
		if len(data) > 4 && string(data[:4]) == "\x1a\x45\xdf\xa3" && !strings.HasSuffix(h.Filename, ".weba") {
			kind = "video"
		}
		s.Media[id] = &Medium{ID: id, Name: h.Filename, Kind: kind, Size: len(data)}
		s.byHash[sum] = id
		status = http.StatusCreated
	}
	if st != nil && !slices.Contains(st.Media, id) {
		st.Media = append(st.Media, id)
		// Linking a medium may count as a change of the story in GoTree.
		st.UpdatedAt = s.tick()
	}
	s.json(w, status, map[string]any{"id": id, "kind": s.Media[id].Kind, "originalName": s.Media[id].Name})
}

func (s *Server) updateMedium(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	m, ok := s.Media[id]
	if !ok {
		s.fail(w, http.StatusNotFound, "not found")
		return
	}
	if s.FailMediaUpdates {
		s.fail(w, http.StatusInternalServerError, "disk full")
		return
	}
	var in gotree.Recording
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		s.fail(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	m.Metadata = in
	s.json(w, http.StatusOK, map[string]any{"id": id})
}
