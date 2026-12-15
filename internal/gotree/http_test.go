package gotree_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/praetorianer777/tagebuch/internal/gotree"
	"github.com/praetorianer777/tagebuch/internal/gotree/gotreetest"
)

func TestHTTP(t *testing.T) {
	ctx := context.Background()
	fake := gotreetest.New(t)
	fake.AddPerson(1, "Hilde", "Weber", "F")
	fake.AddPerson(2, "Greta", "Weber", "F")
	fake.Relate(1, 2, "blood", 0, 1)
	c := &gotree.HTTP{BaseURL: fake.URL + "/", Token: gotreetest.EditToken}

	if ok, err := c.SupportsExternalIDs(ctx); !ok || err != nil {
		t.Fatalf("external ids: %v %v", ok, err)
	}
	if missing, err := c.MissingScopes(ctx); len(missing) != 0 || err != nil {
		t.Fatalf("edit token: %v %v", missing, err)
	}
	found, err := c.SearchPersons(ctx, "greta", 20)
	if err != nil || len(found) != 1 || found[0].ID != 2 || found[0].Sex != "F" {
		t.Fatalf("search: %+v %v", found, err)
	}
	if _, err := c.Person(ctx, 9); !errors.Is(err, gotree.ErrNotFound) {
		t.Fatalf("missing person: %v", err)
	}
	rel, err := c.Relationship(ctx, 1, 2)
	if err != nil || !gotree.Fits("daughter", "F", rel) {
		t.Fatalf("relationship: %+v %v", rel, err)
	}

	// A slash or a space in the external id must stay one path segment.
	ext := "tagebuch:a b/c:1"
	if _, err := c.Story(ctx, ext); !errors.Is(err, gotree.ErrNotFound) {
		t.Fatalf("story before: %v", err)
	}
	author := int64(1)
	s := gotree.Story{ExternalID: ext, Title: "Kuchen", Kind: "diary", Privacy: "family", AuthorID: &author,
		Links: []gotree.Link{{EntityType: "person", EntityID: 2}}}
	first, err := c.PutStory(ctx, s)
	if err != nil || first.ID == 0 || len(first.Links) != 1 {
		t.Fatalf("put: %+v %v", first, err)
	}
	again, err := c.PutStory(ctx, s)
	if err != nil || again.ID != first.ID || again.UpdatedAt == first.UpdatedAt {
		t.Fatalf("put again: %+v %v", again, err)
	}
	s.Title = ""
	_, err = c.PutStory(ctx, s)
	if !errors.Is(err, gotree.ErrRejected) || !strings.Contains(err.Error(), "title") {
		t.Fatalf("invalid story: %v", err)
	}

	webm := append([]byte("\x1a\x45\xdf\xa3"), bytes.Repeat([]byte{1}, 100)...)
	name := gotree.UploadName("journal/oma/2026/rec.webm", "audio/webm")
	id, err := c.UploadRecording(ctx, first.ID, name, bytes.NewReader(webm))
	if err != nil || id == 0 {
		t.Fatalf("upload: %d %v", id, err)
	}
	same, err := c.UploadRecording(ctx, first.ID, name, bytes.NewReader(webm))
	if err != nil || same != id {
		t.Fatalf("upload again: %d %v", same, err)
	}
	if err := c.UpdateRecording(ctx, id, gotree.Recording{Title: "Kuchen", Transcript: "kuchen"}); err != nil {
		t.Fatal(err)
	}
	fake.Do(func(f *gotreetest.Server) {
		m := f.Media[id]
		if m.Kind != "audio" || m.Name != "rec.weba" || m.Metadata.Transcript != "kuchen" {
			t.Errorf("medium: %+v", m)
		}
	})
	fake.Do(func(f *gotreetest.Server) { f.UploadLimit = 10 })
	if _, err := c.UploadRecording(ctx, first.ID, "big.weba", bytes.NewReader(append(webm, 2))); !errors.Is(err,
		gotree.ErrTooLarge) {
		t.Fatalf("too large: %v", err)
	}

	read := &gotree.HTTP{BaseURL: fake.URL, Token: gotreetest.ReadToken}
	if _, err := read.MissingScopes(ctx); !errors.Is(err, gotree.ErrForbidden) {
		t.Fatalf("read token: %v", err)
	}
	if _, err := read.PutStory(ctx, s); !errors.Is(err, gotree.ErrForbidden) {
		t.Fatalf("read token writes: %v", err)
	}
	bad := &gotree.HTTP{BaseURL: fake.URL, Token: "gotree_wrong"}
	if _, err := bad.CountPersons(ctx); !errors.Is(err, gotree.ErrUnauthorized) {
		t.Fatalf("bad token: %v", err)
	}
	if _, err := bad.MissingScopes(ctx); !errors.Is(err, gotree.ErrUnauthorized) {
		t.Fatalf("bad token edit check: %v", err)
	}
	gone := &gotree.HTTP{BaseURL: "http://127.0.0.1:1", Token: gotreetest.EditToken}
	if _, err := gone.Health(ctx); !errors.Is(err, gotree.ErrUnreachable) {
		t.Fatalf("unreachable: %v", err)
	}

	fake.Do(func(f *gotreetest.Server) { f.Old = true })
	if ok, err := c.SupportsExternalIDs(ctx); ok || err != nil {
		t.Fatalf("old GoTree: %v %v", ok, err)
	}
}

func TestUploadName(t *testing.T) {
	for _, tc := range []struct{ path, mime, want string }{
		{"journal/oma/2026/2026-12-11-1342.webm", "audio/webm", "2026-12-11-1342.weba"},
		{"journal/oma/2026/a.m4a", "audio/mp4", "a.m4a"},
		{"journal/oma/2026/a.ogg", "audio/ogg", "a.ogg"},
	} {
		if got := gotree.UploadName(tc.path, tc.mime); got != tc.want {
			t.Errorf("UploadName(%q, %q) = %q, want %q", tc.path, tc.mime, got, tc.want)
		}
	}
}

func TestChoiceKeyAndMayBe(t *testing.T) {
	if gotree.ChoiceKey(gotree.Mention{Name: "Greta", Relation: "daughter"}) ==
		gotree.ChoiceKey(gotree.Mention{Name: "Greta", Relation: "cousin"}) {
		t.Error("choice keys of different relations collide")
	}
	if got := gotree.ChoiceKey(gotree.Mention{Relation: "grandfather"}); got != "|grandfather" {
		t.Errorf("relation-only key %q", got)
	}
	if gotree.MayBe("grandmother", "M") || !gotree.MayBe("grandmother", "U") || !gotree.MayBe("cousin", "M") ||
		!gotree.MayBe("unknown", "F") || gotree.MayBe("pet", "F") {
		t.Error("MayBe")
	}
	if gotree.Shaped("unknown") || gotree.Shaped("other") || !gotree.Shaped("cousin") || !gotree.Shaped("aunt") {
		t.Error("Shaped")
	}
}

func TestMissingScopes(t *testing.T) {
	ctx := context.Background()
	fake := gotreetest.New(t)
	fake.AddPerson(1, "Hilde", "Weber", "F")
	c := &gotree.HTTP{BaseURL: fake.URL, Token: gotreetest.ScopedToken}

	fake.Do(func(f *gotreetest.Server) { f.Scopes = gotreetest.Companion })
	missing, err := c.MissingScopes(ctx)
	if err != nil || !slices.Equal(missing, []string{"tree:read", "private"}) {
		t.Fatalf("companion preset: %v %v", missing, err)
	}
	_, err = c.Relatives(ctx, 1, 2, 2)
	var se *gotree.StatusError
	if !errors.As(err, &se) || !errors.Is(err, gotree.ErrForbidden) || !slices.Equal(se.MissingScopes, []string{"tree:read"}) {
		t.Fatalf("relatives without tree:read: %v", err)
	}

	fake.Do(func(f *gotreetest.Server) {
		f.Scopes = append(slices.Clone(gotreetest.Companion), "tree:read", "private")
	})
	if missing, err := c.MissingScopes(ctx); len(missing) != 0 || err != nil {
		t.Fatalf("enough scopes: %v %v", missing, err)
	}
	fake.Do(func(f *gotreetest.Server) {
		f.Scopes = []string{"persons:read", "tree:read", "private", "stories:read"}
	})
	if missing, err := c.MissingScopes(ctx); !slices.Equal(missing, []string{"stories:write", "media:write"}) || err != nil {
		t.Fatalf("read scopes only: %v %v", missing, err)
	}
	fake.Do(func(f *gotreetest.Server) {
		if len(f.Stories) != 0 || len(f.Media) != 0 {
			t.Errorf("the check stored something: %v %v", f.Stories, f.Media)
		}
	})
}
