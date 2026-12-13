package api

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/praetorianer777/tagebuch/internal/archive"
	"github.com/praetorianer777/tagebuch/internal/backup"
	"github.com/praetorianer777/tagebuch/internal/store"
)

// exportedMemory is people.json.
type exportedMemory struct {
	People []store.KnownPerson `json:"people"`
	Groups []store.PersonGroup `json:"groups"`
}

type exportedEntry struct {
	store.Entry
	Audio    string `json:"audio"`
	Markdown string `json:"markdown"`
}

// export streams the user's own entries as a ZIP: per entry the recording
// and a Markdown file, plus entries.json and people.json, the person and
// group memory. Shared entries of others are not part of it; they belong to
// their authors' exports.
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r)
	entries, err := s.Store.AllEntries(r.Context(), user.ID)
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	people, err := s.Store.KnownPersons(r.Context(), user.ID)
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	groups, err := s.Store.KnownGroups(r.Context(), user.ID)
	if err != nil {
		s.respond(w, 0, nil, err)
		return
	}
	list := make([]exportedEntry, len(entries))
	for i, e := range entries {
		// The account folder is dropped: it may still carry an old username.
		dir := path.Base(path.Dir(filepath.ToSlash(e.AudioPath)))
		audio := path.Join(dir, path.Base(filepath.ToSlash(e.AudioPath)))
		list[i] = exportedEntry{Entry: e, Audio: audio, Markdown: strings.TrimSuffix(audio, path.Ext(audio)) + ".md"}
	}

	attachment(w, "tagebuch-"+user.Username)
	zw := zip.NewWriter(w)
	fail := func(err error) {
		s.Log.Error("export aborted", "user", user.Username, "err", err)
	}
	jw, err := zw.CreateHeader(&zip.FileHeader{Name: "entries.json", Method: zip.Deflate, Modified: time.Now()})
	if err != nil {
		fail(err)
		return
	}
	enc := json.NewEncoder(jw)
	enc.SetIndent("", "  ")
	if err := enc.Encode(list); err != nil {
		fail(err)
		return
	}
	pw, err := zw.CreateHeader(&zip.FileHeader{Name: "people.json", Method: zip.Deflate, Modified: time.Now()})
	if err != nil {
		fail(err)
		return
	}
	enc = json.NewEncoder(pw)
	enc.SetIndent("", "  ")
	if err := enc.Encode(exportedMemory{People: people, Groups: groups}); err != nil {
		fail(err)
		return
	}
	for _, e := range list {
		if r.Context().Err() != nil {
			return
		}
		mw, err := zw.CreateHeader(&zip.FileHeader{Name: e.Markdown, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			fail(err)
			return
		}
		if _, err := mw.Write([]byte(archive.Markdown(e.Entry))); err != nil {
			fail(err)
			return
		}
		err = backup.AddFile(zw, s.Archive.Path(e.AudioPath), e.Audio, zip.Store)
		if errors.Is(err, fs.ErrNotExist) {
			s.Log.Warn("export: recording missing", "entry", e.ID)
			continue
		}
		if err != nil {
			fail(err)
			return
		}
	}
	if err := zw.Close(); err != nil {
		fail(err)
	}
}

// backup streams the full backup: database snapshot and journal directory.
func (s *Server) backup(w http.ResponseWriter, r *http.Request) {
	attachment(w, "tagebuch-backup")
	cw := &countingWriter{w: w}
	err := backup.Write(r.Context(), cw, s.Store, s.Archive.Root, s.DataDir)
	switch {
	case err != nil && cw.n == 0:
		w.Header().Del("Content-Disposition")
		s.respond(w, 0, nil, err)
	case err != nil:
		s.Log.Error("backup aborted", "err", err)
	}
}

// countingWriter tells whether the response has started, i.e. whether an
// error can still be reported with a status code.
type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func attachment(w http.ResponseWriter, prefix string) {
	name := prefix + "-" + time.Now().Format("2006-01-02") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
}
