// Package archive keeps recordings and confirmed entries as plain files, so
// the diary stays readable without this app: one folder per account and
// year, each entry as Markdown with YAML front matter next to its recording.
package archive

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/praetorianer777/tagebuch/internal/store"
)

// Archive is the journal directory.
type Archive struct {
	Root string
}

// SaveAudio stores a recording in the account's folder under a name
// derived from when it was recorded and returns its path relative to Root.
// The path is kept in the database, so renaming an account later does not
// break it.
func (a Archive) SaveAudio(r io.Reader, username string, recorded time.Time, ext string) (string, error) {
	suffix := make([]byte, 3)
	if _, err := rand.Read(suffix); err != nil {
		return "", err
	}
	local := recorded.Local()
	rel := filepath.Join(filepath.Base(filepath.Clean("/"+username)), local.Format("2006"), local.Format("2006-01-02_150405")+"_"+hex.EncodeToString(suffix)+ext)
	full := filepath.Join(a.Root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return "", err
	}
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(full)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(full)
		return "", err
	}
	return rel, nil
}

// Path returns the absolute path of a file relative to Root.
func (a Archive) Path(rel string) string { return filepath.Join(a.Root, rel) }

func markdownPath(audioRel string) string {
	return strings.TrimSuffix(audioRel, filepath.Ext(audioRel)) + ".md"
}

// Markdown renders a confirmed entry.
func Markdown(e store.Entry) string {
	q := func(s string) string {
		b, _ := json.Marshal(s)
		return string(b)
	}
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "id: %d\n", e.ID)
	recorded := e.RecordedAt
	if t, err := time.Parse(time.RFC3339, e.RecordedAt); err == nil {
		recorded = t.Local().Format(time.RFC3339)
	}
	fmt.Fprintf(&b, "author: %s\n", q(e.Author))
	fmt.Fprintf(&b, "recorded: %s\n", recorded)
	fmt.Fprintf(&b, "title: %s\n", q(e.Title))
	fmt.Fprintf(&b, "mood: %s\n", e.Mood)
	fmt.Fprintf(&b, "family: %t\n", e.Family)
	fmt.Fprintf(&b, "shared: %t\n", e.Shared)
	kind := e.Kind
	if kind == "" {
		kind = "diary"
	}
	fmt.Fprintf(&b, "kind: %s\n", kind)
	if e.Period != "" {
		fmt.Fprintf(&b, "period: %s\n", q(e.Period))
	}
	places := make([]string, len(e.Places))
	for i, p := range e.Places {
		places[i] = q(p)
	}
	fmt.Fprintf(&b, "places: [%s]\n", strings.Join(places, ", "))
	fmt.Fprintf(&b, "topics: [%s]\n", strings.Join(e.Topics, ", "))
	if len(e.Persons) == 0 {
		b.WriteString("persons: []\n")
	} else {
		b.WriteString("persons:\n")
		for _, p := range e.Persons {
			fmt.Fprintf(&b, "  - mention: %s\n    name: %s\n    relation: %s\n", q(p.Mention), q(p.Name), p.Relation)
		}
	}
	fmt.Fprintf(&b, "audio: %s\n", q(filepath.Base(e.AudioPath)))
	fmt.Fprintf(&b, "duration_seconds: %.0f\n", e.DurationSeconds)
	b.WriteString("---\n\n")
	if e.Title != "" {
		fmt.Fprintf(&b, "# %s\n\n", e.Title)
	}
	b.WriteString(strings.TrimSpace(e.Text))
	b.WriteString("\n")
	return b.String()
}

// WriteMarkdown writes or replaces the Markdown file of a confirmed entry.
func (a Archive) WriteMarkdown(e store.Entry) error {
	full := a.Path(markdownPath(e.AudioPath))
	tmp, err := os.CreateTemp(filepath.Dir(full), ".entry-*.md")
	if err != nil {
		return err
	}
	if _, err := tmp.WriteString(Markdown(e)); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o640); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), full)
}

// Remove deletes the recording and Markdown file of an entry.
func (a Archive) Remove(e store.Entry) error {
	var errs []error
	for _, rel := range []string{e.AudioPath, markdownPath(e.AudioPath)} {
		if err := os.Remove(a.Path(rel)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
