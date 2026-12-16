package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/praetorianer777/tagebuch/internal/ai"
	"github.com/praetorianer777/tagebuch/internal/archive"
	"github.com/praetorianer777/tagebuch/internal/bridge"
	"github.com/praetorianer777/tagebuch/internal/db"
	"github.com/praetorianer777/tagebuch/internal/services"
	"github.com/praetorianer777/tagebuch/internal/store"
	"github.com/praetorianer777/tagebuch/internal/worker"
)

type fakeSTT struct{ text string }

func (f fakeSTT) Transcribe(_ context.Context, path, _ string) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	return f.text, nil
}

type fakeLLM struct{}

func (fakeLLM) Classify(context.Context, string) (ai.Result, error) {
	name := "Gertrud"
	return ai.Result{Title: "Fotoalbum bei Oma", Mood: "positive", Family: true, Persons: []ai.Mention{
		{Mention: "Uroma Gertrud", Name: &name}, {Mention: "Greta"},
	}, Kind: "memory", Period: "ABT 1940", Places: []string{"Breslau"}, Topics: []string{"family", "history"}}, nil
}

type env struct {
	t      *testing.T
	srv    *httptest.Server
	worker *worker.Worker
	store  *store.Store
	root   string
	// asked receives the questions the server reported as new.
	asked chan store.Question
}

// client is one browser with its own login.
type client struct {
	e    *env
	http *http.Client
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(context.Background(), filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st := store.New(conn)
	if _, err := st.CreateFirstAdmin(context.Background(), "admin", "geheim123"); err != nil {
		t.Fatal(err)
	}
	arch := archive.Archive{Root: filepath.Join(dir, "journal")}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	w := worker.New(st, arch.Path, fakeSTT{text: "Heute hat mir Uroma Gertrud das Fotoalbum gezeigt."}, fakeLLM{}, log)
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer geheim" {
			http.Error(w, "no key", http.StatusUnauthorized)
			return
		}
		content := `{"title":"Cake","mood":"positive","family":true,"persons":[]}`
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": content}})
	}))
	t.Cleanup(llm.Close)
	svc := &services.Manager{Store: st, Defaults: map[string]string{
		services.STTURL: "http://127.0.0.1:1", services.STTModel: "whisper", services.LLMAPI: "ollama",
		services.LLMURL: llm.URL, services.LLMModel: "qwen", services.LLMKey: "geheim",
	}}
	asked := make(chan store.Question, 10)
	s := &Server{
		Asked:   func(_ context.Context, q store.Question) { asked <- q },
		Version: "1.2.3",
		Store:   st, Archive: arch, DataDir: dir, Services: svc, MaxUpload: 1 << 20, Log: log, Wake: func() {},
		Bridge:         &bridge.Bridge{Store: st, Settings: svc.Current, AudioPath: arch.Path, Location: time.UTC},
		VAPIDPublicKey: "BTestKey",
		Frontend:       fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Tagebuch</title>")}},
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, worker: w, store: st, root: arch.Root, asked: asked}
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, http: &http.Client{Jar: jar}}
}

func (e *env) login(username, password string) *client {
	e.t.Helper()
	c := e.client()
	c.call("POST", "/api/auth/login", map[string]string{"username": username, "password": password}, http.StatusOK, nil)
	return c
}

func (c *client) call(method, path string, body any, want int, out any) {
	c.e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.e.srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	c.do(req, want, out)
}

func (c *client) do(req *http.Request, want int, out any) {
	c.e.t.Helper()
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		c.e.t.Fatalf("%s %s: status %d, want %d: %s", req.Method, req.URL.Path, res.StatusCode, want, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			c.e.t.Fatalf("decode %s: %v", b, err)
		}
	}
}

// fail makes a request that must fail with the given status and error code.
func (c *client) fail(method, path string, body any, want int, code string) errorBody {
	c.e.t.Helper()
	var got errorBody
	c.call(method, path, body, want, &got)
	if got.Code != code || got.Error == "" {
		c.e.t.Fatalf("%s %s: error %+v, want code %q", method, path, got, code)
	}
	return got
}

// A minimal WebM (EBML) header is enough for content sniffing.
var webm = append([]byte{0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42, 0x86, 0x81, 0x01, 0x42, 0x82, 0x84, 'w', 'e', 'b', 'm'},
	bytes.Repeat([]byte{0}, 600)...)

func (c *client) upload(clientID string, audio []byte, want int, out any) {
	c.e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("clientId", clientID)
	_ = mw.WriteField("recordedAt", "2026-12-11T13:42:05+01:00")
	_ = mw.WriteField("duration", "12.5")
	fw, _ := mw.CreateFormFile("audio", "aufnahme.webm")
	_, _ = fw.Write(audio)
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, c.e.srv.URL+"/api/entries", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	c.do(req, want, out)
}

func (e *env) work() {
	e.t.Helper()
	for {
		worked, err := e.worker.Step(context.Background())
		if err != nil {
			e.t.Fatal(err)
		}
		if !worked {
			return
		}
	}
}

func TestLoginRequired(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	c.fail("GET", "/api/entries", nil, http.StatusUnauthorized, "login_required")
	c.fail("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "falsch"},
		http.StatusUnauthorized, "wrong_credentials")
	c.fail("POST", "/api/auth/login", nil, http.StatusBadRequest, "invalid_json")
	c.call("POST", "/api/auth/login", map[string]string{"username": "Admin", "password": "geheim123"}, http.StatusOK, nil)
	var state struct {
		LoggedIn bool       `json:"loggedIn"`
		User     store.User `json:"user"`
		Version  string     `json:"version"`
	}
	c.call("GET", "/api/auth/state", nil, http.StatusOK, &state)
	if !state.LoggedIn || state.User.Username != "admin" || !state.User.IsAdmin || state.Version != "1.2.3" {
		t.Fatalf("state: %+v", state)
	}
	c.call("POST", "/api/auth/logout", nil, http.StatusOK, nil)
	c.call("GET", "/api/entries", nil, http.StatusUnauthorized, nil)
}

func TestRecordReviewConfirm(t *testing.T) {
	e := newEnv(t)
	c := e.login("admin", "geheim123")

	var created store.Entry
	c.upload("c-1", webm, http.StatusCreated, &created)
	if created.Status != store.StatusQueued || created.AudioMime != "audio/webm" || created.DurationSeconds != 12.5 {
		t.Fatalf("created: %+v", created)
	}
	var again store.Entry
	c.upload("c-1", webm, http.StatusOK, &again)
	if again.ID != created.ID {
		t.Fatalf("repeated upload created entry %d, want %d", again.ID, created.ID)
	}
	var unsupported errorBody
	c.upload("c-2", []byte("not audio at all"), http.StatusUnsupportedMediaType, &unsupported)
	if unsupported.Code != "unsupported_audio" {
		t.Fatalf("unsupported upload: %+v", unsupported)
	}

	c.fail("PUT", fmt.Sprintf("/api/entries/%d", created.ID), store.EntryInput{Text: "x"}, http.StatusConflict,
		"entry_processing")
	c.fail("POST", fmt.Sprintf("/api/entries/%d/confirm", created.ID), nil, http.StatusConflict, "not_in_review")
	c.fail("GET", "/api/entries/999", nil, http.StatusNotFound, "not_found")
	c.fail("GET", "/api/entries/abc", nil, http.StatusNotFound, "not_found")
	c.fail("GET", "/api/nope", nil, http.StatusNotFound, "not_found")

	e.work()
	var got store.Entry
	c.call("GET", fmt.Sprintf("/api/entries/%d", created.ID), nil, http.StatusOK, &got)
	if got.Status != store.StatusReview || got.Mood != "positive" || !got.Family || got.SuggestedMood != "positive" {
		t.Fatalf("after work: %+v", got)
	}
	if len(got.Persons) != 2 || got.Persons[0].Relation != "great-grandmother" || got.Persons[0].Name != "Gertrud" ||
		got.Persons[1].Relation != "unknown" {
		t.Fatalf("persons: %+v", got.Persons)
	}

	in := store.EntryInput{Title: got.Title, Text: got.Text, Mood: "informative", Family: true, Persons: []store.Person{
		got.Persons[0], {Mention: "Greta", Name: "Greta", Relation: "daughter"},
	}}
	c.call("PUT", fmt.Sprintf("/api/entries/%d", created.ID), in, http.StatusOK, nil)
	bad := in
	bad.Persons = []store.Person{{Mention: "Greta", Relation: "daughterx"}}
	res := c.fail("PUT", fmt.Sprintf("/api/entries/%d", created.ID), bad, http.StatusBadRequest, "unknown_relation")
	if res.Params["relation"] != "daughterx" {
		t.Fatalf("params: %+v", res.Params)
	}
	bad.Persons, bad.Mood = nil, "happy"
	c.fail("PUT", fmt.Sprintf("/api/entries/%d", created.ID), bad, http.StatusBadRequest, "unknown_mood")

	if got.Kind != "memory" || got.Period != "ABT 1940" || got.SuggestedKind != "memory" ||
		!slices.Equal(got.Places, []string{"Breslau"}) || !slices.Equal(got.SuggestedTopics, []string{"family", "history"}) {
		t.Fatalf("categories after work: %+v", got)
	}
	bad.Mood, bad.Kind = "positive", "story"
	c.fail("PUT", fmt.Sprintf("/api/entries/%d", created.ID), bad, http.StatusBadRequest, "unknown_kind")
	bad.Kind, bad.Period = "memory", "around 1940"
	res = c.fail("PUT", fmt.Sprintf("/api/entries/%d", created.ID), bad, http.StatusBadRequest, "invalid_period")
	if res.Params["period"] != "around 1940" {
		t.Fatalf("params: %+v", res.Params)
	}
	bad.Period, bad.Topics = "", []string{"family", "war"}
	c.fail("PUT", fmt.Sprintf("/api/entries/%d", created.ID), bad, http.StatusBadRequest, "unknown_topic")
	bad.Topics = []string{"family", "history", "travel", "home"}
	res = c.fail("PUT", fmt.Sprintf("/api/entries/%d", created.ID), bad, http.StatusBadRequest, "too_many_topics")
	if res.Params["max"] != float64(3) {
		t.Fatalf("params: %+v", res.Params)
	}

	in.Kind, in.Period = "memory", "bet 1938 and 1942"
	in.Places, in.Topics = []string{"Breslau", "Riesengebirge"}, []string{"history", "travel"}
	var updated store.Entry
	c.call("PUT", fmt.Sprintf("/api/entries/%d", created.ID), in, http.StatusOK, &updated)
	if updated.Period != "BET 1938 AND 1942" || updated.SuggestedPeriod != "ABT 1940" ||
		!slices.Equal(updated.Topics, []string{"travel", "history"}) {
		t.Fatalf("updated: %+v", updated)
	}
	oldClient := map[string]any{"title": in.Title, "text": in.Text, "mood": in.Mood, "family": true, "persons": in.Persons}
	c.call("PUT", fmt.Sprintf("/api/entries/%d", created.ID), oldClient, http.StatusOK, &updated)
	if updated.Kind != "memory" || updated.Period != "BET 1938 AND 1942" ||
		!slices.Equal(updated.Places, []string{"Breslau", "Riesengebirge"}) || len(updated.Topics) != 2 {
		t.Fatalf("save without the new fields changed them: %+v", updated)
	}

	var confirmed store.Entry
	c.call("POST", fmt.Sprintf("/api/entries/%d/confirm", created.ID), nil, http.StatusOK, &confirmed)
	if confirmed.Status != store.StatusConfirmed || confirmed.Mood != "informative" || confirmed.SuggestedMood != "positive" {
		t.Fatalf("confirmed: %+v", confirmed)
	}
	if confirmed.Kind != "memory" || !slices.Equal(confirmed.Places, []string{"Breslau", "Riesengebirge"}) {
		t.Fatalf("confirmed categories: %+v", confirmed)
	}
	md, err := filepath.Glob(filepath.Join(e.root, "admin", "*", "*.md"))
	if err != nil || len(md) != 1 {
		t.Fatalf("markdown files: %v %v", md, err)
	}
	b, _ := os.ReadFile(md[0])
	for _, want := range []string{"mood: informative", "relation: daughter", "Uroma Gertrud", "# Fotoalbum bei Oma",
		`author: "admin"`, "shared: false", "kind: memory", `period: "BET 1938 AND 1942"`,
		`places: ["Breslau", "Riesengebirge"]`, "topics: [travel, history]"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("markdown lacks %q:\n%s", want, b)
		}
	}

	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/api/entries/%d/audio", e.srv.URL, created.ID), nil)
	req.Header.Set("Range", "bytes=0-3")
	audio, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	audio.Body.Close()
	if audio.StatusCode != http.StatusPartialContent || audio.Header.Get("Content-Type") != "audio/webm" ||
		audio.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("audio: %d %s %q", audio.StatusCode, audio.Header.Get("Content-Type"), audio.Header.Get("Cache-Control"))
	}

	var list []store.Entry
	c.call("GET", "/api/entries?q=gertrud&status=confirmed", nil, http.StatusOK, &list)
	if len(list) != 1 {
		t.Fatalf("search: %+v", list)
	}
	for query, want := range map[string]int{
		"kind=memory":                 1,
		"kind=diary":                  0,
		"topic=travel":                1,
		"topic=family":                0,
		"place=riesengebirge":         1,
		"place=Riesen":                0,
		"q=riesen":                    1,
		"kind=memory&topic=history":   1,
		"kind=memory&place=Leipzig":   0,
		"scope=family&kind=memory":    0,
		"status=confirmed&topic=work": 0,
	} {
		c.call("GET", "/api/entries?"+query, nil, http.StatusOK, &list)
		if len(list) != want {
			t.Errorf("%s: %d entries, want %d", query, len(list), want)
		}
	}
	c.fail("GET", "/api/entries?topic=war", nil, http.StatusBadRequest, "unknown_topic")
	c.fail("GET", "/api/entries?kind=story", nil, http.StatusBadRequest, "unknown_kind")

	c.call("DELETE", fmt.Sprintf("/api/entries/%d", created.ID), nil, http.StatusOK, nil)
	left, _ := filepath.Glob(filepath.Join(e.root, "admin", "*", "*"))
	if len(left) != 0 {
		t.Fatalf("files left after delete: %v", left)
	}
}

func TestPrivateAndShared(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	var oma store.User
	admin.call("POST", "/api/users", store.UserInput{Username: "oma", DisplayName: "Oma Hilde", Password: "kuchen123"},
		http.StatusCreated, &oma)
	o := e.login("oma", "kuchen123")
	o.fail("GET", "/api/users", nil, http.StatusForbidden, "admins_only")

	var entry store.Entry
	o.upload("o-1", webm, http.StatusCreated, &entry)
	e.work()
	path := fmt.Sprintf("/api/entries/%d", entry.ID)

	// Private: the admin sees nothing of it and cannot change it.
	admin.call("GET", path, nil, http.StatusNotFound, nil)
	admin.call("GET", path+"/audio", nil, http.StatusNotFound, nil)
	admin.call("POST", path+"/confirm", nil, http.StatusNotFound, nil)
	admin.call("DELETE", path, nil, http.StatusNotFound, nil)
	var list []store.Entry
	admin.call("GET", "/api/entries", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("admin sees others' entries: %+v", list)
	}
	o.upload("o-1", webm, http.StatusOK, nil)
	var inUse errorBody
	admin.upload("o-1", webm, http.StatusConflict, &inUse)
	if inUse.Code != "client_id_in_use" {
		t.Fatalf("foreign client id: %+v", inUse)
	}

	var got store.Entry
	o.call("GET", path, nil, http.StatusOK, &got)
	in := store.EntryInput{Title: got.Title, Text: got.Text, Mood: got.Mood, Family: true, Shared: true, Persons: got.Persons}
	o.call("PUT", path, in, http.StatusOK, nil)

	// Shared but not confirmed yet: still private.
	admin.call("GET", "/api/entries?scope=family", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("unconfirmed shared entry visible: %+v", list)
	}
	o.call("POST", path+"/confirm", nil, http.StatusOK, nil)
	admin.call("GET", "/api/entries?scope=family", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].Author != "Oma Hilde" {
		t.Fatalf("family list: %+v", list)
	}
	admin.call("GET", path, nil, http.StatusOK, nil)
	admin.call("GET", path+"/audio", nil, http.StatusOK, nil)
	admin.call("PUT", path, in, http.StatusNotFound, nil)
	if _, err := os.Stat(filepath.Join(e.root, "oma")); err != nil {
		t.Fatalf("oma's folder: %v", err)
	}

	// Deleting the account takes its entries and files along.
	admin.call("DELETE", fmt.Sprintf("/api/users/%d", oma.ID), nil, http.StatusOK, nil)
	admin.call("GET", "/api/entries?scope=family", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("entries of deleted account: %+v", list)
	}
	left, _ := filepath.Glob(filepath.Join(e.root, "oma", "*", "*"))
	if len(left) != 0 {
		t.Fatalf("files left: %v", left)
	}
	o.call("GET", "/api/entries", nil, http.StatusUnauthorized, nil)
}

func TestPersons(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	admin.call("POST", "/api/users", store.UserInput{Username: "oma", DisplayName: "Oma Hilde", Password: "kuchen123"},
		http.StatusCreated, nil)
	o := e.login("oma", "kuchen123")

	entry := func(c *client, clientID string, shared, confirm bool, persons ...store.Person) {
		t.Helper()
		var created store.Entry
		c.upload(clientID, webm, http.StatusCreated, &created)
		e.work()
		path := fmt.Sprintf("/api/entries/%d", created.ID)
		var got store.Entry
		c.call("GET", path, nil, http.StatusOK, &got)
		if persons == nil {
			persons = got.Persons
		}
		in := store.EntryInput{Title: got.Title, Text: got.Text, Mood: "positive", Shared: shared, Persons: persons}
		c.call("PUT", path, in, http.StatusOK, nil)
		if confirm {
			c.call("POST", path+"/confirm", nil, http.StatusOK, nil)
		}
	}
	persons := func(c *client, scope string) map[string]store.PersonCount {
		t.Helper()
		var list []store.PersonCount
		c.call("GET", "/api/persons?scope="+scope, nil, http.StatusOK, &list)
		out := map[string]store.PersonCount{}
		for _, p := range list {
			out[strings.ToLower(p.Name)+"/"+p.Relation] = p
		}
		if len(out) != len(list) {
			t.Fatalf("%s: duplicate groups: %+v", scope, list)
		}
		return out
	}
	count := func(c *client, query string) int {
		t.Helper()
		var list []store.Entry
		c.call("GET", "/api/entries?"+query, nil, http.StatusOK, &list)
		return len(list)
	}

	// The fake model finds "Uroma Gertrud" (Gertrud) and "Greta".
	entry(o, "o-shared", true, true)
	entry(o, "o-unconfirmed", true, false, store.Person{Mention: "Sam", Relation: "brother"})
	entry(o, "o-private", false, true, store.Person{Mention: "Pia", Relation: "sister"})
	entry(admin, "a-1", false, true,
		store.Person{Mention: "Uroma", Name: "gertrud", Relation: "great-grandmother"},
		store.Person{Mention: "Greta", Name: "Greta", Relation: "daughter"})
	entry(admin, "a-draft", false, false, store.Person{Mention: "Dora", Relation: "aunt"})

	mine := persons(admin, "mine")
	if len(mine) != 2 || mine["gertrud/great-grandmother"].Count != 1 || mine["greta/daughter"].Count != 1 {
		t.Fatalf("admin's own persons: %+v", mine)
	}
	if mine["gertrud/great-grandmother"].Latest != "2026-12-11T12:42:05Z" {
		t.Fatalf("latest: %+v", mine["gertrud/great-grandmother"])
	}
	family := persons(admin, "family")
	if len(family) != 2 || family["gertrud/great-grandmother"].Count != 1 || family["greta/unknown"].Count != 1 {
		t.Fatalf("family persons before sharing: %+v", family)
	}
	if own := persons(o, "mine"); len(own) != 3 || own["pia/sister"].Count != 1 || own["sam/brother"].Count != 0 {
		t.Fatalf("oma's own persons: %+v", own)
	}

	var list []store.Entry
	admin.call("GET", "/api/entries?status=confirmed", nil, http.StatusOK, &list)
	in := store.EntryInput{Title: list[0].Title, Text: list[0].Text, Mood: list[0].Mood, Shared: true,
		Persons: list[0].Persons}
	admin.call("PUT", fmt.Sprintf("/api/entries/%d", list[0].ID), in, http.StatusOK, nil)

	// Same name in another case groups together; another relation does not.
	family = persons(o, "family")
	if len(family) != 3 || family["gertrud/great-grandmother"].Count != 2 || family["greta/daughter"].Count != 1 ||
		family["greta/unknown"].Count != 1 {
		t.Fatalf("family persons: %+v", family)
	}
	var ranked []store.PersonCount
	o.call("GET", "/api/persons?scope=family", nil, http.StatusOK, &ranked)
	if !strings.EqualFold(ranked[0].Name, "gertrud") || ranked[1].Relation != "daughter" {
		t.Fatalf("order: %+v", ranked)
	}

	for query, want := range map[string]int{
		"scope=family&person=GERTRUD":               2,
		"scope=family&person=uroma":                 1,
		"scope=family&person=gertrud&mood=negative": 0,
		"scope=family&person=Pia":                   0,
		"scope=family&person=Sam":                   0,
		"person=Pia":                                0,
		"person=Sam":                                0,
		"person=Dora":                               1,
		"person=Dora&status=confirmed":              0,
		"person=Gert":                               0,
	} {
		if got := count(admin, query); got != want {
			t.Errorf("admin %s: %d entries, want %d", query, got, want)
		}
	}
	if got := count(o, "person=pia&status=confirmed"); got != 1 {
		t.Errorf("oma's own person filter: %d entries", got)
	}
}

func TestAccounts(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	var me struct {
		User store.User `json:"user"`
	}
	admin.call("GET", "/api/auth/state", nil, http.StatusOK, &me)

	admin.fail("POST", "/api/users", store.UserInput{Username: "Bad Name", Password: "lang genug"}, http.StatusBadRequest,
		"invalid_username")
	short := admin.fail("POST", "/api/users", store.UserInput{Username: "ben", Password: "kurz"}, http.StatusBadRequest,
		"password_too_short")
	if short.Params["min"] != float64(store.MinPasswordLength) || strings.HasPrefix(short.Error, "invalid") {
		t.Fatalf("short password: %+v", short)
	}
	var ben store.User
	admin.call("POST", "/api/users", store.UserInput{Username: "ben", Password: "lang genug"}, http.StatusCreated, &ben)
	taken := admin.fail("POST", "/api/users", store.UserInput{Username: "BEN", Password: "lang genug"},
		http.StatusConflict, "username_taken")
	if taken.Params["username"] != "ben" {
		t.Fatalf("taken: %+v", taken)
	}

	admin.fail("PUT", fmt.Sprintf("/api/users/%d", me.User.ID), store.UserInput{DisplayName: "Theo"},
		http.StatusConflict, "last_admin")
	admin.fail("DELETE", fmt.Sprintf("/api/users/%d", me.User.ID), nil, http.StatusConflict, "delete_self")

	b := e.login("ben", "lang genug")
	b.fail("PUT", "/api/me/password", map[string]string{"current": "falsch", "new": "noch länger"},
		http.StatusBadRequest, "wrong_current_password")
	b.call("PUT", "/api/me/password", map[string]string{"current": "lang genug", "new": "noch länger"}, http.StatusOK, nil)
	b.call("GET", "/api/entries", nil, http.StatusOK, nil)
	e.login("ben", "noch länger")

	other := e.login("ben", "noch länger")
	admin.call("PUT", fmt.Sprintf("/api/users/%d", ben.ID),
		store.UserInput{DisplayName: "Ben", Password: "zurückgesetzt"}, http.StatusOK, nil)
	other.call("GET", "/api/entries", nil, http.StatusUnauthorized, nil)
}

func TestSettings(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	admin.call("POST", "/api/users", store.UserInput{Username: "ben", Password: "lang genug"}, http.StatusCreated, nil)
	e.login("ben", "lang genug").call("GET", "/api/settings", nil, http.StatusForbidden, nil)

	find := func(list []services.Setting, name string) services.Setting {
		for _, s := range list {
			if s.Name == name {
				return s
			}
		}
		t.Fatalf("no setting %s in %+v", name, list)
		return services.Setting{}
	}
	var list []services.Setting
	admin.call("GET", "/api/settings", nil, http.StatusOK, &list)
	if key := find(list, services.LLMKey); key.Value != "" || key.Default != "" || !key.Set || key.Overridden {
		t.Fatalf("secret leaked or wrong: %+v", key)
	}
	var res services.TestResult
	admin.call("POST", "/api/settings/test/llm", nil, http.StatusOK, &res)
	if !res.OK || !strings.Contains(res.Detail, "Cake") {
		t.Fatalf("llm test: %+v", res)
	}
	admin.call("POST", "/api/settings/test/stt", nil, http.StatusOK, &res)
	if res.OK {
		t.Fatalf("stt test against a closed port passed: %+v", res)
	}

	wrong, model := "falsch", "llama"
	admin.call("PUT", "/api/settings", map[string]*string{services.LLMKey: &wrong, services.LLMModel: &model},
		http.StatusOK, &list)
	if m := find(list, services.LLMModel); m.Value != "llama" || m.Default != "qwen" || !m.Overridden {
		t.Fatalf("model: %+v", m)
	}
	admin.call("POST", "/api/settings/test/llm", nil, http.StatusOK, &res)
	if res.OK {
		t.Fatalf("wrong key still works: %+v", res)
	}
	admin.call("PUT", "/api/settings", map[string]*string{services.LLMKey: nil}, http.StatusOK, &list)
	if key := find(list, services.LLMKey); key.Overridden || !key.Set {
		t.Fatalf("key after reset: %+v", key)
	}
	admin.call("POST", "/api/settings/test/llm", nil, http.StatusOK, &res)
	if !res.OK {
		t.Fatalf("after reset: %+v", res)
	}

	bad := "gemini"
	choice := admin.fail("PUT", "/api/settings", map[string]*string{services.LLMAPI: &bad}, http.StatusBadRequest,
		"setting_choice")
	if choice.Params["name"] != services.LLMAPI || choice.Params["value"] != "gemini" {
		t.Fatalf("choice: %+v", choice)
	}
	badURL, empty := "ftp://x", ""
	admin.fail("PUT", "/api/settings", map[string]*string{services.STTURL: &badURL}, http.StatusBadRequest, "setting_url")
	admin.fail("PUT", "/api/settings", map[string]*string{services.LLMModel: &empty}, http.StatusBadRequest,
		"setting_empty")
	admin.fail("PUT", "/api/settings", map[string]*string{"nope": &bad}, http.StatusBadRequest, "unknown_setting")
	admin.fail("POST", "/api/settings/test/nope", nil, http.StatusBadRequest, "unknown_service")
}

func TestSPAFallback(t *testing.T) {
	e := newEnv(t)
	res, err := e.client().http.Get(e.srv.URL + "/eintrag/5")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(string(b), "Tagebuch") {
		t.Fatalf("spa: %d %s", res.StatusCode, b)
	}
}

func TestResetPassword(t *testing.T) {
	e := newEnv(t)
	c := e.login("admin", "geheim123")
	password, err := e.store.ResetPassword(context.Background(), "ADMIN")
	if err != nil || len(password) < 12 {
		t.Fatalf("reset: %q %v", password, err)
	}
	c.call("GET", "/api/entries", nil, http.StatusUnauthorized, nil)
	e.login("admin", password)
	if _, err := e.store.ResetPassword(context.Background(), "nobody"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown account: %v", err)
	}
}

func (c *client) zip(path string) map[string][]byte {
	c.e.t.Helper()
	res, err := c.http.Get(c.e.srv.URL + path)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		c.e.t.Fatalf("GET %s: %d %v %s", path, res.StatusCode, res.Header, b)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		c.e.t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			c.e.t.Fatal(err)
		}
		files[f.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	return files
}

func TestExportOnlyOwnEntries(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	admin.call("POST", "/api/users", store.UserInput{Username: "oma", DisplayName: "Oma Hilde", Password: "kuchen123"},
		http.StatusCreated, nil)
	o := e.login("oma", "kuchen123")
	var shared store.Entry
	o.upload("o-1", webm, http.StatusCreated, &shared)
	var mine store.Entry
	admin.upload("a-1", webm, http.StatusCreated, &mine)
	e.work()
	path := fmt.Sprintf("/api/entries/%d", shared.ID)
	o.call("GET", path, nil, http.StatusOK, &shared)
	o.call("PUT", path, store.EntryInput{Title: "Omas Geheimnis", Text: shared.Text, Mood: shared.Mood, Shared: true,
		Persons: shared.Persons}, http.StatusOK, nil)
	o.call("POST", path+"/confirm", nil, http.StatusOK, nil)
	var family []store.Entry
	admin.call("GET", "/api/entries?scope=family", nil, http.StatusOK, &family)
	if len(family) != 1 {
		t.Fatalf("shared entry not visible to admin: %+v", family)
	}

	e.client().call("GET", "/api/export", nil, http.StatusUnauthorized, nil)
	files := admin.zip("/api/export")
	var list []struct {
		ID              int64    `json:"id"`
		Status          string   `json:"status"`
		Audio           string   `json:"audio"`
		Markdown        string   `json:"markdown"`
		Kind            string   `json:"kind"`
		Period          string   `json:"period"`
		Places          []string `json:"places"`
		SuggestedTopics []string `json:"suggestedTopics"`
	}
	if err := json.Unmarshal(files["entries.json"], &list); err != nil {
		t.Fatalf("entries.json: %v", err)
	}
	if len(list) != 1 || list[0].ID != mine.ID || list[0].Status != store.StatusReview {
		t.Fatalf("export lists %+v, want only entry %d", list, mine.ID)
	}
	if list[0].Kind != "memory" || list[0].Period != "ABT 1940" || !slices.Equal(list[0].Places, []string{"Breslau"}) ||
		!slices.Equal(list[0].SuggestedTopics, []string{"family", "history"}) {
		t.Fatalf("export lacks the categories: %+v", list[0])
	}
	if !bytes.Equal(files[list[0].Audio], webm) {
		t.Fatalf("recording %q missing or different", list[0].Audio)
	}
	if !strings.Contains(string(files[list[0].Markdown]), "Fotoalbum") {
		t.Fatalf("markdown %q: %s", list[0].Markdown, files[list[0].Markdown])
	}
	if len(files) != 5 || strings.TrimSpace(string(files["people.json"])) != "[]" ||
		strings.TrimSpace(string(files["groups.json"])) != "[]" {
		t.Fatalf("export has %d files, want 5; people.json: %s; groups.json: %s", len(files), files["people.json"],
			files["groups.json"])
	}
	for name, b := range files {
		if strings.Contains(string(b), "Omas Geheimnis") || strings.Contains(name, "oma") {
			t.Fatalf("oma's entry leaked into the admin's export: %s", name)
		}
	}

	files = o.zip("/api/export")
	if err := json.Unmarshal(files["entries.json"], &list); err != nil || len(list) != 1 || list[0].ID != shared.ID {
		t.Fatalf("oma's export: %+v %v", list, err)
	}
	var people []store.KnownPerson
	if err := json.Unmarshal(files["people.json"], &people); err != nil || len(people) != 2 ||
		people[0].Key != "gertrud" || people[1].Key != "uroma gertrud" ||
		people[1].Relation != "great-grandmother" {
		t.Fatalf("oma's people.json: %+v %v", people, err)
	}
}

func TestBackup(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	admin.call("POST", "/api/users", store.UserInput{Username: "oma", Password: "kuchen123"}, http.StatusCreated, nil)
	o := e.login("oma", "kuchen123")
	o.call("GET", "/api/backup", nil, http.StatusForbidden, nil)
	e.client().call("GET", "/api/backup", nil, http.StatusUnauthorized, nil)
	o.upload("o-1", webm, http.StatusCreated, nil)

	files := admin.zip("/api/backup")
	recordings := 0
	for name, b := range files {
		if strings.HasPrefix(name, "journal/oma/") && bytes.Equal(b, webm) {
			recordings++
		}
	}
	if recordings != 1 {
		t.Fatalf("backup has %d recordings of oma, want 1: %v", recordings, slices.Collect(maps.Keys(files)))
	}
	dbFile := filepath.Join(t.TempDir(), "restored.db")
	if err := os.WriteFile(dbFile, files["tagebuch.db"], 0o600); err != nil {
		t.Fatal(err)
	}
	conn, err := db.OpenExisting(context.Background(), dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var users int
	if err := conn.QueryRow(`SELECT count(*) FROM users`).Scan(&users); err != nil || users != 2 {
		t.Fatalf("users in backup: %d, %v", users, err)
	}
	if _, err := db.OpenExisting(context.Background(), filepath.Join(t.TempDir(), "missing.db")); err == nil {
		t.Fatal("OpenExisting created a missing database")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(e.root), ".backup-*")); len(left) != 0 {
		t.Fatalf("snapshot left behind: %v", left)
	}
}

// fakeOllama knows the models in have and can pull "qwen"; any other pull
// fails the way Ollama does for an unknown model.
func fakeOllama(t *testing.T) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	have := []string{"llama3:latest"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/api/tags":
			models := []map[string]string{}
			for _, m := range have {
				models = append(models, map[string]string{"name": m, "model": m})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"models": models})
		case "/api/pull":
			var req struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			_, _ = fmt.Fprintln(w, `{"status":"pulling manifest"}`)
			if req.Model != "qwen" {
				_, _ = fmt.Fprintln(w, `{"error":"pull model manifest: file does not exist"}`)
				return
			}
			_, _ = fmt.Fprintln(w, `{"status":"pulling abc","digest":"sha256:abc","total":200,"completed":50}`)
			_, _ = fmt.Fprintln(w, `{"status":"pulling abc","digest":"sha256:abc","total":200,"completed":200}`)
			_, _ = fmt.Fprintln(w, `{"status":"success"}`)
			have = append(have, "qwen:latest")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (c *client) pull(want int) []pullLine {
	c.e.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, c.e.srv.URL+"/api/settings/pull", nil)
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		b, _ := io.ReadAll(res.Body)
		c.e.t.Fatalf("pull: status %d, want %d: %s", res.StatusCode, want, b)
	}
	if want != http.StatusOK {
		return nil
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/x-ndjson" {
		c.e.t.Fatalf("pull: content type %q", ct)
	}
	var lines []pullLine
	dec := json.NewDecoder(res.Body)
	for dec.More() {
		var l pullLine
		if err := dec.Decode(&l); err != nil {
			c.e.t.Fatal(err)
		}
		lines = append(lines, l)
	}
	return lines
}

func TestModelPull(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	admin.call("POST", "/api/users", store.UserInput{Username: "ben", Password: "lang genug"}, http.StatusCreated, nil)
	ben := e.login("ben", "lang genug")
	ben.call("GET", "/api/settings/model", nil, http.StatusForbidden, nil)
	ben.pull(http.StatusForbidden)

	ollama := fakeOllama(t)
	admin.call("PUT", "/api/settings", map[string]*string{services.LLMURL: &ollama.URL}, http.StatusOK, nil)
	var st services.ModelStatus
	admin.call("GET", "/api/settings/model", nil, http.StatusOK, &st)
	if st.Present || st.Model != "qwen" || st.Error != "" {
		t.Fatalf("before pull: %+v", st)
	}

	lines := admin.pull(http.StatusOK)
	last := lines[len(lines)-1]
	if len(lines) != 4 || lines[1].Completed != 50 || lines[1].Total != 200 || !last.Done || last.Error != "" ||
		last.Status != "success" {
		t.Fatalf("pull lines: %+v", lines)
	}
	admin.call("GET", "/api/settings/model", nil, http.StatusOK, &st)
	if !st.Present || st.Pulling {
		t.Fatalf("after pull: %+v", st)
	}

	missing := "nope"
	admin.call("PUT", "/api/settings", map[string]*string{services.LLMModel: &missing}, http.StatusOK, nil)
	lines = admin.pull(http.StatusOK)
	last = lines[len(lines)-1]
	if !last.Done || !strings.Contains(last.Error, "file does not exist") {
		t.Fatalf("failed pull: %+v", lines)
	}

	closed := "http://127.0.0.1:1"
	admin.call("PUT", "/api/settings", map[string]*string{services.LLMURL: &closed}, http.StatusOK, nil)
	admin.call("GET", "/api/settings/model", nil, http.StatusOK, &st)
	if st.Present || st.Error == "" {
		t.Fatalf("unreachable: %+v", st)
	}
	lines = admin.pull(http.StatusOK)
	if len(lines) != 1 || !lines[0].Done || lines[0].Error == "" {
		t.Fatalf("unreachable pull: %+v", lines)
	}

	openai := "openai"
	admin.call("PUT", "/api/settings", map[string]*string{services.LLMAPI: &openai}, http.StatusOK, nil)
	admin.call("GET", "/api/settings/model", nil, http.StatusBadRequest, nil)
	admin.pull(http.StatusBadRequest)
}

func TestRetryFailed(t *testing.T) {
	e := newEnv(t)
	c := e.login("admin", "geheim123")
	ctx := context.Background()

	var transcribed, untouched store.Entry
	c.upload("r-1", webm, http.StatusCreated, &transcribed)
	e.work()
	c.upload("r-2", webm, http.StatusCreated, &untouched)
	for _, id := range []int64{transcribed.ID, untouched.ID} {
		if err := e.store.Fail(ctx, id, "model not found"); err != nil {
			t.Fatal(err)
		}
	}

	var res struct{ Requeued int64 }
	c.call("POST", "/api/entries/retry-failed", nil, http.StatusOK, &res)
	if res.Requeued != 2 {
		t.Fatalf("requeued %d, want 2", res.Requeued)
	}
	for id, want := range map[int64]string{transcribed.ID: store.StatusTranscribed, untouched.ID: store.StatusQueued} {
		var got store.Entry
		c.call("GET", fmt.Sprintf("/api/entries/%d", id), nil, http.StatusOK, &got)
		if got.Status != want || got.Error != "" {
			t.Fatalf("entry %d: status %q error %q, want %q", id, got.Status, got.Error, want)
		}
	}
	c.call("POST", "/api/entries/retry-failed", nil, http.StatusOK, &res)
	if res.Requeued != 0 {
		t.Fatalf("second retry requeued %d", res.Requeued)
	}
	e.client().fail("POST", "/api/entries/retry-failed", nil, http.StatusUnauthorized, "login_required")
}

// omaConfirms has a second account confirm an entry, correcting the mood
// and Greta's relation.
func omaConfirms(t *testing.T) (e *env, admin, o *client) {
	t.Helper()
	e = newEnv(t)
	admin = e.login("admin", "geheim123")
	admin.call("POST", "/api/users", store.UserInput{Username: "oma", DisplayName: "Oma Hilde", Password: "kuchen123"},
		http.StatusCreated, nil)
	o = e.login("oma", "kuchen123")
	var entry store.Entry
	o.upload("o-1", webm, http.StatusCreated, &entry)
	e.work()
	path := fmt.Sprintf("/api/entries/%d", entry.ID)
	o.call("GET", path, nil, http.StatusOK, &entry)
	persons := []store.Person{entry.Persons[0], {Mention: "Greta", Name: "Greta", Relation: "daughter"}}
	o.call("PUT", path, store.EntryInput{Title: "Omas Geheimnis", Text: entry.Text, Mood: "informative",
		Persons: persons, Kind: entry.Kind, Period: entry.Period, Places: entry.Places, Topics: entry.Topics},
		http.StatusOK, nil)
	o.call("POST", path+"/confirm", nil, http.StatusOK, nil)
	return e, admin, o
}

func TestKnownPeople(t *testing.T) {
	_, admin, o := omaConfirms(t)
	var people []store.KnownPerson
	o.call("GET", "/api/me/people", nil, http.StatusOK, &people)
	if len(people) != 3 || people[0].Key != "gertrud" || people[1].Key != "greta" ||
		people[1].Relation != "daughter" || people[2].Key != "uroma gertrud" {
		t.Fatalf("oma's people: %+v", people)
	}
	admin.call("GET", "/api/me/people", nil, http.StatusOK, &people)
	if len(people) != 0 {
		t.Fatalf("admin sees oma's people: %+v", people)
	}
	admin.fail("DELETE", "/api/me/people/greta", nil, http.StatusNotFound, "unknown_person_memory")
	o.call("DELETE", "/api/me/people/uroma%20gertrud", nil, http.StatusOK, nil)
	o.call("DELETE", "/api/me/people/greta", nil, http.StatusOK, nil)
	o.fail("DELETE", "/api/me/people/greta", nil, http.StatusNotFound, "unknown_person_memory")
	o.call("GET", "/api/me/people", nil, http.StatusOK, &people)
	if len(people) != 1 || people[0].Key != "gertrud" {
		t.Fatalf("after deleting: %+v", people)
	}
}

func TestCorrectionStats(t *testing.T) {
	e, admin, o := omaConfirms(t)
	o.fail("GET", "/api/stats/corrections", nil, http.StatusForbidden, "admins_only")
	admin.fail("GET", "/api/stats/corrections?since=gestern", nil, http.StatusBadRequest, "invalid_since")
	res, err := admin.http.Get(e.srv.URL + "/api/stats/corrections")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	res.Body.Close()
	for _, private := range []string{"Omas Geheimnis", "Gertrud", "Greta", "Breslau", "Fotoalbum"} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("stats reveal %q: %s", private, raw)
		}
	}
	var stats store.CorrectionStats
	if err := json.Unmarshal(raw, &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Mood.Total != 1 || stats.Mood.Changed != 1 || stats.Mood.Changes[0] != (store.ChangeCount{
		From: "positive", To: "informative", Count: 1}) || stats.Persons.Total != 1 ||
		stats.Persons.RelationChanged != 1 || stats.Kind.Changed != 0 {
		t.Fatalf("stats: %s", raw)
	}
}

func TestGroups(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	admin.call("POST", "/api/users", store.UserInput{Username: "oma", DisplayName: "Oma Hilde", Password: "kuchen123"},
		http.StatusCreated, nil)
	o := e.login("oma", "kuchen123")
	var entry store.Entry
	o.upload("o-1", webm, http.StatusCreated, &entry)
	e.work()
	path := fmt.Sprintf("/api/entries/%d", entry.ID)
	o.call("GET", path, nil, http.StatusOK, &entry)

	kids := []store.GroupMember{{Name: "Greta", Relation: "daughter"}, {Name: "Max", Relation: "son"}}
	in := store.EntryInput{Title: entry.Title, Text: entry.Text, Mood: entry.Mood, Kind: entry.Kind,
		Period: entry.Period, Places: entry.Places, Topics: entry.Topics, Persons: []store.Person{
			entry.Persons[0],
			{Mention: "die Kinder", Name: "Greta", Relation: "daughter", Group: "die Kinder"},
			{Mention: "die Kinder", Name: "Max", Relation: "son", Group: "die Kinder"},
		}}
	in.Groups = []store.GroupSplit{{Mention: "die Kinder"}}
	o.fail("PUT", path, in, http.StatusBadRequest, "group_empty")
	in.Groups = []store.GroupSplit{{Mention: "die Kinder", Members: []store.GroupMember{{Name: "Greta",
		Relation: "enkelin"}}}}
	o.fail("PUT", path, in, http.StatusBadRequest, "unknown_relation")
	in.Groups = []store.GroupSplit{{Mention: "die Kinder", Members: kids}}
	o.call("PUT", path, in, http.StatusOK, &entry)
	if len(entry.PendingGroups) != 1 || entry.Persons[1].Group != "die Kinder" {
		t.Fatalf("after saving: %+v", entry)
	}

	// A web app from before groups sends no groups field: the split stays.
	old := map[string]any{"title": entry.Title, "text": entry.Text, "mood": entry.Mood, "persons": entry.Persons}
	o.call("PUT", path, old, http.StatusOK, &entry)
	if len(entry.PendingGroups) != 1 || entry.Kind != "memory" {
		t.Fatalf("old client: %+v", entry)
	}
	o.call("POST", path+"/confirm", nil, http.StatusOK, &entry)

	var list []store.PersonGroup
	o.call("GET", "/api/me/groups", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].Key != "kinder" || list[0].Count != 1 || !slices.Equal(list[0].Members, kids) {
		t.Fatalf("oma's groups: %+v", list)
	}
	admin.call("GET", "/api/me/groups", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("admin sees oma's groups: %+v", list)
	}
	admin.fail("PUT", "/api/me/groups/die%20kinder", map[string]any{"members": kids}, http.StatusNotFound,
		"unknown_group")
	admin.fail("DELETE", "/api/me/groups/die%20kinder", nil, http.StatusNotFound, "unknown_group")
	o.fail("PUT", "/api/me/groups/die%20kinder", map[string]any{"members": []any{}}, http.StatusBadRequest,
		"group_empty")
	o.fail("PUT", "/api/me/groups/die%20kinder", map[string]any{"members": []map[string]string{{"name": ""}}},
		http.StatusBadRequest, "group_member_empty")
	three := append(slices.Clone(kids), store.GroupMember{Name: "Tom", Relation: "grandson"})
	var g store.PersonGroup
	o.call("PUT", "/api/me/groups/die%20kinder", map[string]any{"members": three}, http.StatusOK, &g)
	if g.Key != "kinder" || g.Count != 1 || !slices.Equal(g.Members, three) {
		t.Fatalf("edited group: %+v", g)
	}

	files := o.zip("/api/export")
	var exported []store.PersonGroup
	if err := json.Unmarshal(files["groups.json"], &exported); err != nil || len(exported) != 1 ||
		!slices.Equal(exported[0].Members, three) {
		t.Fatalf("groups.json: %+v %v", exported, err)
	}
	var people []store.KnownPerson
	if err := json.Unmarshal(files["people.json"], &people); err != nil {
		t.Fatalf("people.json is no longer a list: %v", err)
	}

	o.call("DELETE", "/api/me/groups/die%20kinder", nil, http.StatusOK, nil)
	o.fail("DELETE", "/api/me/groups/die%20kinder", nil, http.StatusNotFound, "unknown_group")
	o.call("GET", "/api/me/groups", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("after deleting: %+v", list)
	}
}

func TestCorrectPersonEndpoint(t *testing.T) {
	e, admin, o := omaConfirms(t)
	var list []store.Entry
	o.call("GET", "/api/entries?person=greta&relation=daughter", nil, http.StatusOK, &list)
	if len(list) != 1 {
		t.Fatalf("greta as daughter: %d", len(list))
	}
	o.call("GET", "/api/entries?person=greta&relation=son", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("greta as son: %d", len(list))
	}
	o.fail("GET", "/api/entries?person=greta&relation=tochter", nil, http.StatusBadRequest, "unknown_relation")

	var res struct {
		Changed int `json:"changed"`
	}
	in := store.PersonCorrection{Name: "Greta", Relation: "daughter", NewName: "Margarete", NewRelation: "daughter"}
	admin.call("PUT", "/api/persons", in, http.StatusOK, &res)
	if res.Changed != 0 {
		t.Fatalf("admin changed oma's entries: %d", res.Changed)
	}
	o.call("PUT", "/api/persons", in, http.StatusOK, &res)
	if res.Changed != 1 {
		t.Fatalf("changed: %d", res.Changed)
	}
	o.call("GET", "/api/entries?person=margarete&relation=daughter", nil, http.StatusOK, &list)
	if len(list) != 1 {
		t.Fatalf("after renaming: %d", len(list))
	}
	md, err := filepath.Glob(filepath.Join(e.root, "oma", "*", "*.md"))
	if err != nil || len(md) != 1 {
		t.Fatalf("markdown files: %v %v", md, err)
	}
	if b, _ := os.ReadFile(md[0]); !strings.Contains(string(b), "Margarete") {
		t.Errorf("journal file not rewritten:\n%s", b)
	}
	in.NewName = ""
	o.fail("PUT", "/api/persons", in, http.StatusBadRequest, "person_name")
}

func TestPasswordGuessingIsLimited(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	c := e.client()
	wrong := map[string]string{"username": "Admin", "password": "falsch123"}
	for range 4 {
		c.fail("POST", "/api/auth/login", wrong, http.StatusUnauthorized, "wrong_credentials")
	}
	// A right password gives its token back, so the owner is not punished
	// for typos before it.
	e.login("admin", "geheim123")
	c.fail("POST", "/api/auth/login", wrong, http.StatusUnauthorized, "wrong_credentials")
	got := c.fail("POST", "/api/auth/login", wrong, http.StatusTooManyRequests, "too_many_attempts")
	if got.Params["seconds"] == nil {
		t.Errorf("no wait: %+v", got)
	}
	c.fail("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "geheim123"},
		http.StatusTooManyRequests, "too_many_attempts")
	// Other accounts are not locked by guesses at this one.
	c.fail("POST", "/api/auth/login", map[string]string{"username": "oma", "password": "x"},
		http.StatusUnauthorized, "wrong_credentials")

	for range 5 {
		admin.fail("PUT", "/api/me/password", map[string]string{"current": "falsch123", "new": "neu12345"},
			http.StatusBadRequest, "wrong_current_password")
	}
	admin.fail("PUT", "/api/me/password", map[string]string{"current": "geheim123", "new": "neu12345"},
		http.StatusTooManyRequests, "too_many_attempts")
}
