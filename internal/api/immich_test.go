package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/praetorianer777/tagebuch/internal/store"
)

// fakeImmich has the photos "p1" to "p3" for key "k-oma" and "x9" for
// "k-other"; Gertrud is on p2.
type fakeImmich struct {
	mu     sync.Mutex
	descs  map[string]string
	bodies []map[string]any
}

func (f *fakeImmich) owner(id string) string {
	if id == "x9" {
		return "k-other"
	}
	if id == "p1" || id == "p2" || id == "p3" {
		return "k-oma"
	}
	return ""
}

func newFakeImmich(t *testing.T) (*fakeImmich, *httptest.Server) {
	f := &fakeImmich{descs: map[string]string{"p1": "Ostsee"}}
	asset := func(id string) map[string]any {
		return map[string]any{"id": id, "type": "IMAGE", "originalFileName": id + ".jpg",
			"localDateTime": "2026-12-14T15:00:00.000Z", "exifInfo": map[string]any{"description": f.descs[id]}}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/server/version", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]int{"major": 2, "minor": 4, "patch": 1})
	})
	authed := func(h func(w http.ResponseWriter, r *http.Request, key string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get("x-api-key")
			if key != "k-oma" && key != "k-other" {
				http.Error(w, `{"message":"Invalid API key"}`, http.StatusUnauthorized)
				return
			}
			h(w, r, key)
		}
	}
	mux.HandleFunc("GET /api/users/me", authed(func(w http.ResponseWriter, _ *http.Request, key string) {
		_ = json.NewEncoder(w).Encode(map[string]string{"name": strings.TrimPrefix(key, "k-")})
	}))
	search := authed(func(w http.ResponseWriter, r *http.Request, key string) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.bodies = append(f.bodies, body)
		f.mu.Unlock()
		items := []any{}
		ids := []string{"p1", "p2", "p3"}
		if body["personIds"] != nil {
			ids = []string{"p2"}
		}
		if key == "k-oma" {
			for _, id := range ids {
				items = append(items, asset(id))
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"assets": map[string]any{"items": items}})
	})
	mux.HandleFunc("POST /api/search/metadata", search)
	mux.HandleFunc("POST /api/search/smart", search)
	mux.HandleFunc("GET /api/search/person", authed(func(w http.ResponseWriter, r *http.Request, _ string) {
		list := []map[string]string{}
		if n := r.URL.Query().Get("name"); strings.HasPrefix("gertrud", strings.ToLower(n)) {
			list = append(list, map[string]string{"id": "per-1", "name": "Gertrud"},
				map[string]string{"id": "per-2", "name": "Gertrude"})
		}
		_ = json.NewEncoder(w).Encode(list)
	}))
	mux.HandleFunc("GET /api/assets/{id}", authed(func(w http.ResponseWriter, r *http.Request, key string) {
		if f.owner(r.PathValue("id")) != key {
			http.Error(w, `{"message":"Not found or no asset.read access"}`, http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(asset(r.PathValue("id")))
	}))
	mux.HandleFunc("PATCH /api/assets/{id}", authed(func(w http.ResponseWriter, r *http.Request, key string) {
		var body struct{ Description string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.descs[r.PathValue("id")] = body.Description
		f.mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "{}")
	}))
	mux.HandleFunc("GET /api/assets/{id}/thumbnail", authed(func(w http.ResponseWriter, r *http.Request, key string) {
		if f.owner(r.PathValue("id")) != key {
			http.Error(w, "no", http.StatusBadRequest)
			return
		}
		if r.PathValue("id") == "p3" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<script>alert(1)</script>")
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		_, _ = io.WriteString(w, "WEBP:"+r.PathValue("id")+":"+r.URL.Query().Get("size"))
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return f, srv
}

func (c *client) get(path string) (int, string) {
	c.e.t.Helper()
	res, err := c.http.Get(c.e.srv.URL + path)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestImmichPhotos(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	f, im := newFakeImmich(t)

	var st immichState
	admin.call("GET", "/api/me/immich", nil, http.StatusOK, &st)
	if st.Configured {
		t.Fatalf("not set up yet: %+v", st)
	}
	admin.call("PUT", "/api/settings", map[string]string{"immichUrl": im.URL}, http.StatusOK, nil)
	var test struct {
		OK   bool   `json:"ok"`
		Code string `json:"code"`
	}
	admin.call("POST", "/api/settings/test/immich", nil, http.StatusOK, &test)
	if !test.OK || test.Code != "immich_ok" {
		t.Fatalf("test: %+v", test)
	}

	admin.call("POST", "/api/users", store.UserInput{Username: "oma", DisplayName: "Oma", Password: "kuchen123"},
		http.StatusCreated, nil)
	o := e.login("oma", "kuchen123")
	o.call("GET", "/api/me/immich", nil, http.StatusOK, &st)
	if !st.Configured || st.Connected {
		t.Fatalf("no key yet: %+v", st)
	}
	o.fail("GET", "/api/me/immich/search", nil, http.StatusBadRequest, "immich_no_key")
	o.fail("PUT", "/api/me/immich", map[string]string{"key": "wrong"}, http.StatusBadRequest, "immich_key")
	o.call("PUT", "/api/me/immich", map[string]string{"key": " k-oma "}, http.StatusOK, &st)
	if !st.Connected || st.Name != "oma" {
		t.Fatalf("connected: %+v", st)
	}
	// The key never comes back.
	if _, body := o.get("/api/me/immich"); strings.Contains(body, "k-oma") {
		t.Fatalf("key sent back: %s", body)
	}

	var found []map[string]string
	o.call("GET", "/api/me/immich/search?from=2026-12-14T00:00:00%2B01:00&to=2026-12-15T00:00:00%2B01:00", nil,
		http.StatusOK, &found)
	if len(found) != 3 || found[0]["takenAt"] == "" {
		t.Fatalf("by date: %+v", found)
	}
	if b := f.bodies[len(f.bodies)-1]; b["takenAfter"] != "2026-12-13T23:00:00Z" || b["type"] != "IMAGE" {
		t.Fatalf("search body: %+v", b)
	}
	o.call("GET", "/api/me/immich/search?persons=Gertrud,Nobody", nil, http.StatusOK, &found)
	if len(found) != 1 || found[0]["id"] != "p2" {
		t.Fatalf("by person (exact name only): %+v", found)
	}
	o.call("GET", "/api/me/immich/search?q=Zuckert%C3%BCte", nil, http.StatusOK, &found)
	if f.bodies[len(f.bodies)-1]["query"] != "Zuckertüte" {
		t.Fatalf("smart search: %+v", f.bodies[len(f.bodies)-1])
	}
	if code, body := o.get("/api/me/immich/assets/p1/thumbnail"); code != http.StatusOK ||
		body != "WEBP:p1:thumbnail" {
		t.Fatalf("own thumbnail: %d %s", code, body)
	}

	var entry store.Entry
	o.upload("i-1", webm, http.StatusCreated, &entry)
	e.work()
	path := fmt.Sprintf("/api/entries/%d", entry.ID)
	o.fail("PUT", path+"/photos", map[string][]string{"photos": {"p1", "x9"}}, http.StatusNotFound, "not_found")
	admin.fail("PUT", path+"/photos", map[string][]string{"photos": {"p1"}}, http.StatusNotFound, "not_found")
	o.call("PUT", path+"/photos", map[string][]string{"photos": {"p2", "p1", "p2", "p3"}}, http.StatusOK, &entry)
	if strings.Join(entry.Photos, ",") != "p2,p1,p3" {
		t.Fatalf("photos: %v", entry.Photos)
	}

	if code, body := o.get(path + "/photos/p1?size=preview"); code != http.StatusOK || body != "WEBP:p1:preview" {
		t.Fatalf("entry photo: %d %s", code, body)
	}
	if res, err := o.http.Get(e.srv.URL + path + "/photos/p1"); err != nil ||
		res.Header.Get("Cache-Control") != "private, no-store" {
		t.Errorf("entry photo kept in the browser cache: %v %v", err, res.Header)
	} else {
		res.Body.Close()
	}
	if code, body := o.get(path + "/photos/p3"); code == http.StatusOK || strings.Contains(body, "script") {
		t.Fatalf("not an image: %d %s", code, body)
	}
	if code, _ := o.get(path + "/photos/x9"); code != http.StatusNotFound {
		t.Fatalf("not linked: %d", code)
	}
	// Private: nobody else gets the photos; shared and confirmed: the family does.
	if code, _ := admin.get(path + "/photos/p1"); code != http.StatusNotFound {
		t.Fatalf("private photo for the admin: %d", code)
	}
	var got store.Entry
	o.call("GET", path, nil, http.StatusOK, &got)
	o.call("PUT", path, store.EntryInput{Title: got.Title, Text: got.Text, Mood: "positive", Shared: true,
		Persons: got.Persons}, http.StatusOK, nil)
	o.call("POST", path+"/confirm", nil, http.StatusOK, nil)
	if code, body := admin.get(path + "/photos/p1"); code != http.StatusOK || body != "WEBP:p1:thumbnail" {
		t.Fatalf("shared photo for the family: %d %s", code, body)
	}
	o.call("GET", path, nil, http.StatusOK, &got)
	if len(got.Photos) != 3 {
		t.Fatalf("photos kept through edit and confirm: %v", got.Photos)
	}

	var noted map[string]int
	o.call("POST", path+"/photos/note", map[string]string{"note": "Tagebuch: Besuch bei Oma (14.12.2026)"},
		http.StatusOK, &noted)
	if noted["changed"] != 3 || f.descs["p1"] != "Ostsee\n\nTagebuch: Besuch bei Oma (14.12.2026)" ||
		f.descs["p2"] != "Tagebuch: Besuch bei Oma (14.12.2026)" {
		t.Fatalf("noted: %v %q", noted, f.descs)
	}
	o.call("POST", path+"/photos/note", map[string]string{"note": "Tagebuch: Besuch bei Oma (14.12.2026)"},
		http.StatusOK, &noted)
	if noted["changed"] != 0 {
		t.Fatalf("noted twice: %v", noted)
	}
	admin.fail("POST", path+"/photos/note", map[string]string{"note": "x"}, http.StatusNotFound, "not_found")

	o.call("DELETE", "/api/me/immich", nil, http.StatusOK, &st)
	if st.Connected || !st.Configured {
		t.Fatalf("after removing the key: %+v", st)
	}
	if code, _ := admin.get(path + "/photos/p1"); code == http.StatusOK {
		t.Fatal("photo served without the author's key")
	}
}
