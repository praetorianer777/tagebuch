package archive

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/praetorianer777/tagebuch/internal/store"
)

// MarkdownVersion is the format WriteMarkdown writes. Version 1 has the
// English front matter of 0.2.0; files from before have German keys.
// Version 2 adds kind, period, places and topics.
const MarkdownVersion = 2

const markdownVersionKey = "markdown_version"

// UpgradeMarkdown rewrites the Markdown file of every confirmed entry when
// the files were last written in an older format, then records the current
// one. An entry that cannot be written is logged and skipped; the version
// is then not recorded, so the next start tries again.
func (a Archive) UpgradeMarkdown(ctx context.Context, st *store.Store, log *slog.Logger) error {
	v, err := st.Meta(ctx, markdownVersionKey)
	if err != nil {
		return err
	}
	if n, _ := strconv.Atoi(v); n >= MarkdownVersion {
		return nil
	}
	entries, err := st.ConfirmedEntries(ctx)
	if err != nil {
		return err
	}
	failed := 0
	for _, e := range entries {
		if err := a.WriteMarkdown(e); err != nil {
			log.Warn("could not rewrite markdown file", "entry", e.ID, "err", err)
			failed++
		}
	}
	log.Info("rewrote markdown files", "format", MarkdownVersion, "rewritten", len(entries)-failed,
		"failed", failed)
	if failed > 0 {
		return nil
	}
	return st.SetMeta(ctx, markdownVersionKey, strconv.Itoa(MarkdownVersion))
}
