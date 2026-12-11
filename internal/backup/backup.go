// Package backup writes the full backup of the data directory as a ZIP:
// a consistent copy of the database plus the journal directory, laid out
// like the data directory so a restore is unpacking it there.
package backup

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/praetorianer777/tagebuch/internal/store"
)

// DBName is the database's name in the ZIP, the same as in the data directory.
const DBName = "tagebuch.db"

// Write streams the backup to w. The database snapshot is made in tmpDir,
// which should have room for a copy of it, and removed afterwards.
func Write(ctx context.Context, w io.Writer, st *store.Store, journalDir, tmpDir string) error {
	dir, err := os.MkdirTemp(tmpDir, ".backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	snapshot := filepath.Join(dir, DBName)
	if err := st.SnapshotTo(ctx, snapshot); err != nil {
		return err
	}

	zw := zip.NewWriter(w)
	if err := AddFile(zw, snapshot, DBName, zip.Deflate); err != nil {
		return err
	}
	// The snapshot is in the ZIP now; no need to keep the copy around while
	// the recordings are written.
	if err := os.Remove(snapshot); err != nil {
		return err
	}
	err = filepath.WalkDir(journalDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Dotfiles are half-written Markdown files (see archive.WriteMarkdown).
		if strings.HasPrefix(d.Name(), ".") || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(journalDir, path)
		if err != nil {
			return err
		}
		method := zip.Deflate
		if !strings.EqualFold(filepath.Ext(path), ".md") {
			method = zip.Store
		}
		err = AddFile(zw, path, "journal/"+filepath.ToSlash(rel), method)
		// An entry deleted while the backup runs is simply missing from it.
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	return zw.Close()
}

// AddFile copies a file into the ZIP. Recordings are already compressed,
// so callers pass zip.Store for them.
func AddFile(zw *zip.Writer, path, name string, method uint16) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	h := &zip.FileHeader{Name: name, Method: method, Modified: info.ModTime()}
	h.SetMode(0o640)
	out, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	return err
}
