package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// DiaryEntry is one confirmed entry as a weekly review reads it.
type DiaryEntry struct {
	RecordedAt time.Time
	Title      string
	Text       string
	Mood       string
}

var reviewSchema = map[string]any{
	"type":                 "object",
	"properties":           map[string]any{"review": map[string]any{"type": "string"}},
	"required":             []string{"review"},
	"additionalProperties": false,
}

const reviewPrompt = `You write the weekly review of a spoken diary. Its author reads it at the end of the week.
Write in %s. Speak to the author alone, in the second person singular (German "du", never "ihr").
In three to five sentences: what happened this week, who was part of it, how the week felt overall, and one thing
that went well.
Strict rules:
- Every statement must come from an entry below. Do not add events, causes, places or feelings the entries do
  not state, and do not combine two entries into one event.
- Name days only as the entries give them.
- No advice, no headings, no lists.

Entries of the week, oldest first:
`

// Review writes a short summary of a week's diary entries, in the
// language they are in.
func (c Classifier) Review(ctx context.Context, entries []DiaryEntry) (string, error) {
	if len(entries) == 0 {
		return "", errors.New("review: no entries")
	}
	var b strings.Builder
	all := make([]string, 0, len(entries))
	for _, e := range entries {
		fmt.Fprintf(&b, "\n[%s] %s (mood: %s)\n%s\n", e.RecordedAt.Format("Monday 2 January"), e.Title, e.Mood,
			strings.TrimSpace(e.Text))
		all = append(all, e.Text)
	}
	lang := "the language of the entries"
	if l := language(strings.Join(all, "\n")); l != "" {
		lang = l + ", the language of the entries"
	}
	// Any temperature made the 9B model invent events ("Marie's birthday
	// party") that no entry mentions.
	content, err := c.chat(ctx, fmt.Sprintf(reviewPrompt, lang)+b.String(), "review", reviewSchema, 0)
	if err != nil {
		return "", fmt.Errorf("review: %w", err)
	}
	var out struct {
		Review string `json:"review"`
	}
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return "", fmt.Errorf("review: model answer is not the expected JSON: %v", err)
	}
	if out.Review = strings.TrimSpace(out.Review); out.Review == "" {
		return "", errors.New("review: the model wrote nothing")
	}
	return out.Review, nil
}
