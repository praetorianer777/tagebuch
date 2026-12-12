package archive

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/praetorianer777/tagebuch/internal/db"
	"github.com/praetorianer777/tagebuch/internal/store"
)

func TestUpgradeMarkdown(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conn, err := db.Open(ctx, filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st := store.New(conn)
	if _, err := st.CreateFirstAdmin(ctx, "anna", "geheim123"); err != nil {
		t.Fatal(err)
	}
	user, err := st.Authenticate(ctx, "anna", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	arch := Archive{Root: filepath.Join(dir, "journal")}
	recorded := time.Date(2025, 3, 1, 9, 30, 0, 0, time.UTC)

	entry := func(audioPath string, confirm bool) store.Entry {
		t.Helper()
		e, _, err := st.CreateEntry(ctx, store.NewEntry{UserID: user.ID, RecordedAt: recorded, AudioPath: audioPath,
			AudioMime: "audio/webm"})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SaveTranscript(ctx, e.ID, "Heute war Oma zu Besuch."); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveClassification(ctx, e.ID, store.Classification{Title: "Besuch", Mood: "positive",
			Persons: []store.Person{{Mention: "Oma", Relation: "grandmother"}}, Kind: "memory", Period: "ABT 1940",
			Places: []string{"Breslau", "Ostsee"}, Topics: []string{"history", "family"}}); err != nil {
			t.Fatal(err)
		}
		if confirm {
			if e, err = st.Confirm(ctx, e.ID, user.ID); err != nil {
				t.Fatal(err)
			}
		}
		return e
	}
	save := func() string {
		t.Helper()
		rel, err := arch.SaveAudio(strings.NewReader("audio"), "anna", recorded, ".webm")
		if err != nil {
			t.Fatal(err)
		}
		return rel
	}

	old := entry(save(), true)
	oldMD := arch.Path(markdownPath(old.AudioPath))
	if err := os.WriteFile(oldMD, []byte("---\nstimmung: positiv\nfamilie: true\n---\n\nHeute war Oma zu Besuch.\n"),
		0o640); err != nil {
		t.Fatal(err)
	}
	review := entry(save(), false)
	// The folder of this one is gone, so its file cannot be written.
	broken := entry(filepath.Join("anna", "1999", "gone.webm"), true)

	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	if err := arch.UpgradeMarkdown(ctx, st, log); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(oldMD)
	if strings.Contains(string(b), "stimmung") || !strings.Contains(string(b), "mood: positive") ||
		!strings.Contains(string(b), "relation: grandmother") {
		t.Fatalf("not rewritten:\n%s", b)
	}
	for _, want := range []string{"kind: memory\n", `period: "ABT 1940"` + "\n", `places: ["Breslau", "Ostsee"]` + "\n",
		"topics: [family, history]\n"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("front matter lacks %q:\n%s", want, b)
		}
	}
	if _, err := os.Stat(arch.Path(markdownPath(review.AudioPath))); !os.IsNotExist(err) {
		t.Fatalf("markdown written for an entry in review: %v", err)
	}
	if !strings.Contains(logs.String(), "rewritten=1 failed=1") || !strings.Contains(logs.String(), "could not rewrite") {
		t.Fatalf("log:\n%s", logs.String())
	}
	if v, _ := st.Meta(ctx, markdownVersionKey); v != "" {
		t.Fatalf("version stored despite a failure: %q", v)
	}

	if err := os.MkdirAll(filepath.Dir(arch.Path(broken.AudioPath)), 0o750); err != nil {
		t.Fatal(err)
	}
	logs.Reset()
	if err := arch.UpgradeMarkdown(ctx, st, log); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "rewritten=2 failed=0") {
		t.Fatalf("log:\n%s", logs.String())
	}
	if v, _ := st.Meta(ctx, markdownVersionKey); v != strconv.Itoa(MarkdownVersion) {
		t.Fatalf("version: %q", v)
	}

	// Once the version is stored, files are left alone.
	if err := os.WriteFile(oldMD, []byte("edited by hand\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	logs.Reset()
	if err := arch.UpgradeMarkdown(ctx, st, log); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(oldMD); string(b) != "edited by hand\n" || logs.Len() != 0 {
		t.Fatalf("rewritten again: %q, log %q", b, logs.String())
	}
}

func TestMarkdownDiary(t *testing.T) {
	md := Markdown(store.Entry{ID: 1, Kind: "diary", Mood: "informative", RecordedAt: "2026-12-11T12:00:00Z",
		AudioPath: "anna/2026/a.webm", Text: "Einkaufen.", Places: []string{}, Topics: []string{"everyday"}})
	for _, want := range []string{"kind: diary\n", "places: []\n", "topics: [everyday]\n"} {
		if !strings.Contains(md, want) {
			t.Errorf("lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "period:") {
		t.Errorf("period written for a diary entry:\n%s", md)
	}
}
