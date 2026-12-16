package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/praetorianer777/tagebuch/internal/bridge"
	"github.com/praetorianer777/tagebuch/internal/gotree"
	"github.com/praetorianer777/tagebuch/internal/gotree/gotreetest"
	"github.com/praetorianer777/tagebuch/internal/services"
	"github.com/praetorianer777/tagebuch/internal/store"
)

func (c *client) setGoTree(url, token string) {
	c.e.t.Helper()
	c.call("PUT", "/api/settings", map[string]*string{services.GoTreeURL: &url, services.GoTreeToken: &token},
		http.StatusOK, nil)
}

func (c *client) raw(method, path string) string {
	c.e.t.Helper()
	req, _ := http.NewRequest(method, c.e.srv.URL+path, nil)
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func TestGoTreeSettings(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin", "geheim123")
	admin.call("POST", "/api/users", store.UserInput{Username: "ben", Password: "lang genug"}, http.StatusCreated, nil)
	ben := e.login("ben", "lang genug")
	ben.fail("POST", "/api/settings/test/gotree", nil, http.StatusForbidden, "admins_only")
	ben.fail("PUT", "/api/settings", map[string]string{services.GoTreeURL: "http://evil"}, http.StatusForbidden,
		"admins_only")

	test := func(want string) services.TestResult {
		t.Helper()
		var res services.TestResult
		admin.call("POST", "/api/settings/test/gotree", nil, http.StatusOK, &res)
		if res.Code != want || res.OK != (want == "gotree_ok") {
			t.Fatalf("test: %+v, want %s", res, want)
		}
		return res
	}
	test("gotree_off")

	fake := gotreetest.New(t)
	fake.AddPerson(1, "Hilde", "Weber", "F")
	admin.setGoTree(fake.URL, gotreetest.EditToken)
	if res := test("gotree_ok"); res.Params["persons"] != float64(1) || res.Params["version"] != "0.2.0" {
		t.Fatalf("ok: %+v", res)
	}
	for _, path := range []string{"/api/settings", "/api/auth/state", "/api/me/gotree"} {
		if body := admin.raw("GET", path); strings.Contains(body, gotreetest.EditToken) {
			t.Fatalf("%s shows the token: %s", path, body)
		}
	}
	admin.setGoTree(fake.URL, gotreetest.ReadToken)
	test("gotree_read_only")
	admin.setGoTree(fake.URL, gotreetest.ScopedToken)
	fake.Do(func(f *gotreetest.Server) { f.Scopes = gotreetest.Companion })
	if res := test("gotree_missing_scopes"); res.Params["scopes"] != "tree:read, private" {
		t.Fatalf("companion preset: %+v", res)
	}
	fake.Do(func(f *gotreetest.Server) {
		f.Scopes = append(slices.Clone(gotreetest.Companion), "tree:read", "private")
	})
	test("gotree_ok")
	admin.setGoTree(fake.URL, "gotree_wrong")
	test("gotree_bad_token")
	admin.setGoTree("http://127.0.0.1:1", gotreetest.EditToken)
	test("gotree_unreachable")
	admin.setGoTree(fake.URL, gotreetest.EditToken)
	fake.Do(func(f *gotreetest.Server) { f.Old = true })
	test("gotree_too_old")

	bad := "ftp://tree"
	admin.fail("PUT", "/api/settings", map[string]*string{services.GoTreeURL: &bad}, http.StatusBadRequest,
		"setting_url")
	off := ""
	admin.call("PUT", "/api/settings", map[string]*string{services.GoTreeURL: &off}, http.StatusOK, nil)
	test("gotree_off")
}

// goTreeSetup has Oma confirm a family memory mentioning Uroma Gertrud,
// Greta and Opa, with a GoTree that has them, and Oma linked to herself.
func goTreeSetup(t *testing.T) (e *env, admin, o *client, fake *gotreetest.Server, path string) {
	t.Helper()
	e, admin, o = omaConfirms(t)
	fake = gotreetest.New(t)
	fake.AddPerson(1, "Hilde", "Weber", "F")
	fake.AddPerson(2, "Gertrud", "Alt", "F")
	fake.AddPerson(3, "Gertrud", "Jung", "F")
	fake.AddPerson(4, "Greta", "Weber", "F")
	fake.AddPerson(5, "Greta", "Klein", "F")
	fake.AddPerson(6, "Karl", "Weber", "M")
	fake.AddPerson(7, "Otto", "Alt", "M")
	fake.Relate(1, 2, "blood", 3, 0)
	fake.Relate(1, 4, "blood", 0, 1)
	fake.Relate(1, 5, "blood", 1, 2)
	fake.Relate(1, 6, "blood", 2, 0)
	fake.Do(func(f *gotreetest.Server) { f.Trees[1] = []int64{2, 4, 6} })

	var list []store.Entry
	o.call("GET", "/api/entries?status=confirmed", nil, http.StatusOK, &list)
	entry := list[0]
	path = fmt.Sprintf("/api/entries/%d", entry.ID)
	entry.Persons = append(entry.Persons, store.Person{Mention: "Opa", Relation: "grandfather"})
	o.call("PUT", path, store.EntryInput{Title: entry.Title, Text: entry.Text, Mood: entry.Mood, Family: true,
		Persons: entry.Persons, Kind: entry.Kind, Period: entry.Period, Places: entry.Places, Topics: entry.Topics},
		http.StatusOK, nil)

	var me bridge.Me
	o.call("GET", "/api/me/gotree", nil, http.StatusOK, &me)
	if me.Configured || me.Person != nil {
		t.Fatalf("me before setup: %+v", me)
	}
	o.fail("GET", path+"/gotree", nil, http.StatusConflict, "gotree_off")

	admin.setGoTree(fake.URL, gotreetest.EditToken)
	o.fail("GET", path+"/gotree", nil, http.StatusConflict, "gotree_no_person")
	o.fail("POST", path+"/gotree", bridge.SendInput{}, http.StatusConflict, "gotree_no_person")
	var found []bridge.Person
	o.call("GET", "/api/me/gotree/persons?q=hil", nil, http.StatusOK, &found)
	if len(found) != 1 || found[0].ID != 1 || found[0].Name != "Hilde Weber" {
		t.Fatalf("search: %+v", found)
	}
	o.fail("PUT", "/api/me/gotree", map[string]int64{"personId": 99}, http.StatusBadRequest, "gotree_unknown_person")
	o.call("PUT", "/api/me/gotree", map[string]int64{"personId": 1}, http.StatusOK, &me)
	if !me.Configured || me.Person == nil || me.Person.ID != 1 || me.Person.Name != "Hilde Weber" {
		t.Fatalf("me: %+v", me)
	}

	return e, admin, o, fake, path
}

func mentionOf(t *testing.T, p bridge.Preview, relation string) bridge.Mention {
	t.Helper()
	for _, m := range p.Mentions {
		if m.Relation == relation {
			return m
		}
	}
	t.Fatalf("no %s in %+v", relation, p.Mentions)
	return bridge.Mention{}
}

func ids(list []bridge.Person) []int64 {
	out := []int64{}
	for _, p := range list {
		out = append(out, p.ID)
	}
	return out
}

func linkIDs(links []gotree.Link) []int64 {
	out := []int64{}
	for _, l := range links {
		out = append(out, l.EntityID)
	}
	slices.Sort(out)
	return out
}

func TestGoTreeSend(t *testing.T) {
	e, admin, o, fake, path := goTreeSetup(t)

	admin.fail("GET", path+"/gotree", nil, http.StatusNotFound, "not_found")
	admin.fail("POST", path+"/gotree", bridge.SendInput{}, http.StatusNotFound, "not_found")

	var p bridge.Preview
	o.call("GET", path+"/gotree", nil, http.StatusOK, &p)
	if p.Kind != "memory" || p.Date != "ABT 1940" || p.Privacy != "private" || p.Author.ID != 1 || p.Sent != nil ||
		len(p.Mentions) != 3 {
		t.Fatalf("preview: %+v", p)
	}
	gertrud, greta, opa := mentionOf(t, p, "great-grandmother"), mentionOf(t, p, "daughter"),
		mentionOf(t, p, "grandfather")
	if !slices.Equal(ids(gertrud.Candidates), []int64{2}) || !slices.Equal(ids(gertrud.Others), []int64{3}) ||
		gertrud.Selected != 2 || gertrud.Source != "match" {
		t.Fatalf("gertrud: %+v", gertrud)
	}
	if !slices.Equal(ids(greta.Candidates), []int64{4}) || !slices.Equal(ids(greta.Others), []int64{5}) ||
		greta.Selected != 4 {
		t.Fatalf("greta: %+v", greta)
	}
	if !slices.Equal(ids(opa.Candidates), []int64{6}) || len(opa.Others) != 0 || opa.Selected != 6 {
		t.Fatalf("opa: %+v", opa)
	}

	// Oma knows better than the tree which Greta she meant, and leaves Opa out.
	send := bridge.SendInput{Persons: []bridge.Pick{
		{Name: gertrud.Name, Relation: gertrud.Relation, PersonID: 2},
		{Name: greta.Name, Relation: greta.Relation, PersonID: 5},
		{Name: opa.Name, Relation: opa.Relation, PersonID: 0},
	}}
	var res bridge.Result
	o.call("POST", path+"/gotree", send, http.StatusOK, &res)
	if res.Audio != store.AudioSent || res.StoryID == 0 || res.Entry.GoTree == nil || res.Entry.GoTree.Changed {
		t.Fatalf("send: %+v", res)
	}
	settings, _ := e.store.Settings(context.Background())
	ext := gotree.ExternalID(settings[bridge.SourceSetting], res.Entry.ID)
	if len(settings[bridge.SourceSetting]) < 8 {
		t.Fatalf("source: %q", settings[bridge.SourceSetting])
	}
	fake.Do(func(f *gotreetest.Server) {
		st := f.Stories[ext]
		if st == nil || st.ID != res.StoryID {
			t.Fatalf("stories: %+v", f.Stories)
		}
		if st.Input["authorId"] != float64(1) || st.Input["privacy"] != "private" || st.Input["kind"] != "memory" ||
			st.Input["date"] != "ABT 1940" || st.Input["title"] != "Omas Geheimnis" {
			t.Errorf("story: %+v", st.Input)
		}
		if got := linkIDs(st.Links); !slices.Equal(got, []int64{2, 5}) {
			t.Errorf("links: %v", got)
		}
		if len(st.Media) != 1 {
			t.Fatalf("media: %v", st.Media)
		}
		m := f.Media[st.Media[0]]
		if m.Kind != "audio" || !strings.HasSuffix(m.Name, ".weba") || m.Metadata.Transcript == "" ||
			m.Metadata.Title != "Omas Geheimnis" || m.Metadata.Date != "11 DEC 2026" {
			t.Errorf("medium: %+v", m)
		}
	})
	var pending []store.Entry
	o.call("GET", "/api/entries?gotree=pending", nil, http.StatusOK, &pending)
	if len(pending) != 0 {
		t.Fatalf("pending after sending: %+v", pending)
	}

	o.call("GET", path+"/gotree", nil, http.StatusOK, &p)
	if l := mentionOf(t, p, "daughter"); l.Selected != 5 || l.Source != "sent" {
		t.Fatalf("greta as sent: %+v", l)
	}
	if o := mentionOf(t, p, "grandfather"); o.Selected != 0 || o.Source != "sent" {
		t.Fatalf("opa left out last time is proposed again: %+v", o)
	}
	if p.Sent == nil || p.Sent.StoryID != res.StoryID || p.Sent.ChangedHere || p.Sent.ChangedThere ||
		p.Sent.GoneThere {
		t.Fatalf("sent: %+v", p.Sent)
	}

	// Someone links Otto in GoTree; sending again must ask, then keep him.
	fake.EditStory(ext, 7)
	o.call("GET", path+"/gotree", nil, http.StatusOK, &p)
	if !p.Sent.ChangedThere {
		t.Fatalf("edit in GoTree not noticed: %+v", p.Sent)
	}
	send.Persons[1].PersonID = 4
	o.fail("POST", path+"/gotree", send, http.StatusConflict, "gotree_changed_there")
	send.Overwrite = true
	var again bridge.Result
	o.call("POST", path+"/gotree", send, http.StatusOK, &again)
	if again.StoryID != res.StoryID {
		t.Fatalf("second send made story %d, want %d", again.StoryID, res.StoryID)
	}
	fake.Do(func(f *gotreetest.Server) {
		if len(f.Stories) != 1 {
			t.Errorf("stories: %d", len(f.Stories))
		}
		if got := linkIDs(f.Stories[ext].Links); !slices.Equal(got, []int64{2, 4, 7}) {
			t.Errorf("links after resend: %v", got)
		}
		if len(f.Media) != 1 {
			t.Errorf("recording uploaded twice: %d", len(f.Media))
		}
	})
	o.call("GET", path+"/gotree", nil, http.StatusOK, &p)
	if p.Sent.ChangedThere {
		t.Fatalf("own send counted as an edit in GoTree: %+v", p.Sent)
	}

	// An edit in Tagebuch after the send.
	st, _ := e.store.GoTreeState(context.Background(), res.Entry.ID)
	st.EntryUpdatedAt = "2000-01-01T00:00:00Z"
	if err := e.store.SaveGoTreeState(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	o.call("GET", "/api/entries?gotree=pending", nil, http.StatusOK, &pending)
	if len(pending) != 1 || pending[0].GoTree == nil || !pending[0].GoTree.Changed {
		t.Fatalf("pending after an edit: %+v", pending)
	}

	// Once shared, others see the entry but not its GoTree state.
	var entry store.Entry
	o.call("GET", path, nil, http.StatusOK, &entry)
	o.call("PUT", path, store.EntryInput{Title: entry.Title, Text: entry.Text, Mood: entry.Mood, Family: true,
		Shared: true, Persons: entry.Persons, Kind: entry.Kind, Period: entry.Period, Places: entry.Places,
		Topics: entry.Topics}, http.StatusOK, nil)
	if body := admin.raw("GET", "/api/entries?scope=family"); !strings.Contains(body, "Omas Geheimnis") ||
		strings.Contains(body, "gotree") {
		t.Fatalf("family list: %s", body)
	}
	if body := admin.raw("GET", path); strings.Contains(body, "gotree") {
		t.Fatalf("shared entry: %s", body)
	}
	o.call("GET", path+"/gotree", nil, http.StatusOK, &p)
	if p.Privacy != "family" {
		t.Fatalf("shared entry privacy: %s", p.Privacy)
	}
}

// A resend starts from the author's picks for this entry, also a person
// left out; only people added to the entry since are matched afresh.
func TestGoTreeResendKeepsPicks(t *testing.T) {
	_, _, o, fake, path := goTreeSetup(t)
	fake.AddPerson(8, "Max", "Weber", "M")
	fake.Relate(1, 8, "blood", 0, 1)
	var entry store.Entry
	o.call("GET", path, nil, http.StatusOK, &entry)
	edit := func(persons []store.Person) {
		t.Helper()
		o.call("PUT", path, store.EntryInput{Title: entry.Title, Text: entry.Text + " Nachtrag.", Mood: entry.Mood,
			Family: true, Persons: persons, Kind: entry.Kind, Period: entry.Period, Places: entry.Places,
			Topics: entry.Topics}, http.StatusOK, nil)
	}
	edit(append(entry.Persons, store.Person{Mention: "Max", Name: "Max", Relation: "son"}))

	var p bridge.Preview
	o.call("GET", path+"/gotree", nil, http.StatusOK, &p)
	if m := mentionOf(t, p, "son"); m.Selected != 8 || m.Source != "match" {
		t.Fatalf("max before sending: %+v", m)
	}
	// Max goes out, Greta goes to the niece; the other mentions are not sent
	// at all, which leaves them out too.
	var res bridge.Result
	o.call("POST", path+"/gotree", bridge.SendInput{Persons: []bridge.Pick{
		{Name: "Max", Relation: "son", PersonID: 0},
		{Name: "Greta", Relation: "daughter", PersonID: 5},
		{Name: "Gertrud", Relation: "great-grandmother", PersonID: 2},
	}}, http.StatusOK, &res)
	fake.Do(func(f *gotreetest.Server) {
		for _, st := range f.Stories {
			if got := linkIDs(st.Links); !slices.Equal(got, []int64{2, 5}) {
				t.Errorf("links: %v", got)
			}
		}
	})

	o.call("GET", path, nil, http.StatusOK, &entry)
	edit(append(entry.Persons, store.Person{Mention: "Karl", Name: "Karl", Relation: "grandfather"}))
	o.call("GET", path+"/gotree", nil, http.StatusOK, &p)
	if m := mentionOf(t, p, "son"); m.Selected != 0 || m.Source != "sent" {
		t.Fatalf("max left out last time: %+v", m)
	}
	for _, m := range p.Mentions {
		switch {
		case m.Relation == "daughter" && (m.Selected != 5 || m.Source != "sent"):
			t.Fatalf("greta as sent: %+v", m)
		case m.Relation == "grandfather" && m.Name == "" && (m.Selected != 0 || m.Source != "sent"):
			t.Fatalf("opa not sent last time: %+v", m)
		case m.Name == "Karl" && (m.Selected != 6 || m.Source != "match"):
			t.Fatalf("karl, new since the send: %+v", m)
		}
	}
}

func TestGoTreeFailures(t *testing.T) {
	e, admin, o, fake, path := goTreeSetup(t)
	send := bridge.SendInput{}

	// The story goes over, the recording does not: the next send completes it.
	fake.Do(func(f *gotreetest.Server) { f.FailUploads = true })
	body := o.fail("POST", path+"/gotree", send, http.StatusBadGateway, "gotree_failed")
	if body.Params["status"] != float64(500) || body.Params["detail"] != "disk full" {
		t.Fatalf("failed upload: %+v", body)
	}
	var pending []store.Entry
	o.call("GET", "/api/entries?gotree=pending", nil, http.StatusOK, &pending)
	if len(pending) != 1 || pending[0].GoTree == nil || pending[0].GoTree.Audio != store.AudioPending {
		t.Fatalf("pending after a failed upload: %+v", pending)
	}
	storyID := pending[0].GoTree.StoryID
	fake.Do(func(f *gotreetest.Server) { f.FailUploads = false })
	var res bridge.Result
	o.call("POST", path+"/gotree", send, http.StatusOK, &res)
	if res.StoryID != storyID || res.Audio != store.AudioSent {
		t.Fatalf("completing send: %+v", res)
	}

	// Over GoTree's upload limit the story goes without the recording.
	fake.Do(func(f *gotreetest.Server) {
		f.UploadLimit = 10
		f.Media = map[int64]*gotreetest.Medium{}
	})
	if err := e.store.SaveGoTreeState(context.Background(), store.GoTreeState{EntryID: res.Entry.ID,
		StoryID: storyID, Audio: store.AudioSent, SentAt: "x", RemoteUpdatedAt: "x", EntryUpdatedAt: "x"}); err != nil {
		t.Fatal(err)
	}
	fake.Do(func(f *gotreetest.Server) {
		for _, st := range f.Stories {
			st.Media = nil
		}
	})
	o.fail("POST", path+"/gotree", send, http.StatusConflict, "gotree_changed_there")
	send.Overwrite = true
	o.call("POST", path+"/gotree", send, http.StatusOK, &res)
	if res.Audio != store.AudioTooLarge || res.Entry.GoTree.Audio != store.AudioTooLarge {
		t.Fatalf("too large: %+v", res)
	}

	admin.setGoTree(fake.URL, gotreetest.ReadToken)
	o.fail("POST", path+"/gotree", send, http.StatusBadGateway, "gotree_read_only")
	admin.setGoTree(fake.URL, gotreetest.ScopedToken)
	fake.Do(func(f *gotreetest.Server) { f.Scopes = gotreetest.Companion })
	o.fail("GET", path+"/gotree", nil, http.StatusBadGateway, "gotree_missing_scopes")
	admin.setGoTree(fake.URL, "gotree_wrong")
	o.fail("GET", path+"/gotree", nil, http.StatusBadGateway, "gotree_bad_token")
	admin.setGoTree("http://127.0.0.1:1", gotreetest.EditToken)
	o.fail("POST", path+"/gotree", send, http.StatusBadGateway, "gotree_unreachable")
	admin.setGoTree(fake.URL, gotreetest.EditToken)

	fake.Do(func(f *gotreetest.Server) { delete(f.Persons, 1) })
	o.fail("GET", path+"/gotree", nil, http.StatusConflict, "gotree_person_gone")
	fake.AddPerson(1, "Hilde", "Weber", "F")

	var entry store.Entry
	o.call("GET", path, nil, http.StatusOK, &entry)
	o.call("PUT", path, store.EntryInput{Title: entry.Title, Text: entry.Text, Mood: entry.Mood, Family: false,
		Persons: entry.Persons, Kind: entry.Kind, Period: entry.Period, Places: entry.Places, Topics: entry.Topics},
		http.StatusOK, nil)
	o.fail("GET", path+"/gotree", nil, http.StatusConflict, "gotree_not_eligible")
	o.fail("POST", path+"/gotree", send, http.StatusConflict, "gotree_not_eligible")
	fake.Do(func(f *gotreetest.Server) {
		if len(f.Stories) != 1 {
			t.Errorf("story removed when the entry stopped being family: %d", len(f.Stories))
		}
	})

	o.call("DELETE", "/api/me/gotree", nil, http.StatusOK, nil)
	var me bridge.Me
	o.call("GET", "/api/me/gotree", nil, http.StatusOK, &me)
	if me.Person != nil {
		t.Fatalf("me after removing: %+v", me)
	}
}

// After a failed recording step or a failed read-back, sending again must
// not be taken for overwriting an edit made in GoTree.
func TestGoTreeNoFalseEditAfterFailures(t *testing.T) {
	_, _, o, fake, path := goTreeSetup(t)
	send := bridge.SendInput{}
	var p bridge.Preview

	fake.Do(func(f *gotreetest.Server) { f.FailMediaUpdates = true })
	o.fail("POST", path+"/gotree", send, http.StatusBadGateway, "gotree_failed")
	fake.Do(func(f *gotreetest.Server) { f.FailMediaUpdates = false })
	o.call("GET", path+"/gotree", nil, http.StatusOK, &p)
	if p.Sent == nil || p.Sent.ChangedThere || p.Sent.Audio != store.AudioPending {
		t.Fatalf("after a failed metadata update: %+v", p.Sent)
	}
	var res bridge.Result
	o.call("POST", path+"/gotree", send, http.StatusOK, &res)
	if res.Audio != store.AudioSent {
		t.Fatalf("completing: %+v", res)
	}

	// The read-back after the send fails: the state stays unverified.
	calls := 0
	fake.Do(func(f *gotreetest.Server) {
		f.FailStoryGet = func(int) bool { calls++; return calls == 2 }
		for _, st := range f.Stories {
			st.Media = nil
		}
	})
	o.call("POST", path+"/gotree", send, http.StatusOK, &res)
	fake.Do(func(f *gotreetest.Server) { f.FailStoryGet = nil })
	o.call("GET", path+"/gotree", nil, http.StatusOK, &p)
	if p.Sent.ChangedThere {
		t.Fatalf("unverified state taken for an edit in GoTree: %+v", p.Sent)
	}
	o.call("POST", path+"/gotree", send, http.StatusOK, &res)

	// The next send verified it again, so real edits show.
	var ext string
	fake.Do(func(f *gotreetest.Server) {
		for k := range f.Stories {
			ext = k
		}
	})
	fake.EditStory(ext, 7)
	o.call("GET", path+"/gotree", nil, http.StatusOK, &p)
	if !p.Sent.ChangedThere {
		t.Fatalf("edit in GoTree after a verified send not noticed: %+v", p.Sent)
	}
}

// A resend with nothing to upload keeps the recording sent before.
func TestGoTreeResendKeepsRecording(t *testing.T) {
	e, _, o, fake, path := goTreeSetup(t)
	var res bridge.Result
	o.call("POST", path+"/gotree", bridge.SendInput{}, http.StatusOK, &res)
	first, err := e.store.GoTreeState(context.Background(), res.Entry.ID)
	if err != nil || first.MediaID == 0 || first.Audio != store.AudioSent {
		t.Fatalf("first send: %+v %v", first, err)
	}
	var entry store.Entry
	o.call("GET", path, nil, http.StatusOK, &entry)
	retitle := func(title string) {
		t.Helper()
		o.call("PUT", path, store.EntryInput{Title: title, Text: entry.Text, Mood: entry.Mood, Family: true,
			Persons: entry.Persons, Kind: entry.Kind, Period: entry.Period, Places: entry.Places,
			Topics: entry.Topics}, http.StatusOK, nil)
	}
	check := func(title string) {
		t.Helper()
		st, _ := e.store.GoTreeState(context.Background(), res.Entry.ID)
		if res.Audio != store.AudioSent || st.Audio != store.AudioSent || st.MediaID != first.MediaID {
			t.Fatalf("recording dropped: result %+v, state %+v", res, st)
		}
		fake.Do(func(f *gotreetest.Server) {
			if m := f.Media[first.MediaID]; m.Metadata.Title != title {
				t.Errorf("metadata not updated: %+v", m.Metadata)
			}
		})
	}

	fake.Do(func(f *gotreetest.Server) { f.UploadLimit = 10 })
	retitle("Zu groß")
	o.call("POST", path+"/gotree", bridge.SendInput{Overwrite: true}, http.StatusOK, &res)
	check("Zu groß")

	stored, _ := e.store.Entry(context.Background(), res.Entry.ID)
	if err := os.Remove(filepath.Join(e.root, stored.AudioPath)); err != nil {
		t.Fatal(err)
	}
	retitle("Ohne Datei")
	o.call("POST", path+"/gotree", bridge.SendInput{Overwrite: true}, http.StatusOK, &res)
	check("Ohne Datei")
}

func TestBirthYearComesFromGoTree(t *testing.T) {
	_, admin, o, fake, _ := goTreeSetup(t)
	var me bridge.Me
	o.call("GET", "/api/me/gotree", nil, http.StatusOK, &me)
	if me.Person == nil || me.Person.BirthYear != 0 {
		t.Fatalf("me without a birth date: %+v", me.Person)
	}

	// A birth date entered in GoTree after Oma linked herself is picked up.
	fake.Do(func(f *gotreetest.Server) {
		p := f.Persons[1]
		p.BirthDate = "ABT 1931"
		f.Persons[1] = p
	})
	o.call("GET", "/api/me/gotree", nil, http.StatusOK, &me)
	if me.Person == nil || me.Person.BirthYear != 1931 {
		t.Fatalf("me: %+v", me.Person)
	}
	var members []store.Member
	admin.call("GET", "/api/members", nil, http.StatusOK, &members)
	if len(members) != 1 || members[0].BirthYear != 1931 {
		t.Fatalf("members: %+v", members)
	}

	// Once known, the year stays while GoTree is away.
	admin.setGoTree("http://127.0.0.1:1", gotreetest.EditToken)
	o.call("GET", "/api/me/gotree", nil, http.StatusOK, &me)
	if me.Person == nil || me.Person.BirthYear != 1931 {
		t.Fatalf("me with GoTree away: %+v", me.Person)
	}
}
