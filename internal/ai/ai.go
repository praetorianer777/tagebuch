// Package ai talks to the transcription service and to Ollama.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/praetorianer777/tagebuch/internal/category"
)

// ErrUnavailable marks failures that say nothing about the entry itself
// (service down, overloaded, model loading): the worker waits and tries the
// same entry again instead of marking it failed.
var ErrUnavailable = errors.New("service unavailable")

// unavailableStatus lists answers below 500 that point at the setup rather
// than at the entry: a model not downloaded yet (Ollama answers 404), a
// wrong path or key. Entries wait for the fix instead of failing one by one.
var unavailableStatus = map[int]bool{
	http.StatusUnauthorized:    true,
	http.StatusForbidden:       true,
	http.StatusNotFound:        true,
	http.StatusRequestTimeout:  true,
	http.StatusTooManyRequests: true,
}

func doJSON(client *http.Client, req *http.Request, out any) error {
	res, err := client.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			return err
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if res.StatusCode >= 500 || unavailableStatus[res.StatusCode] {
		return fmt.Errorf("%w: %s: %s", ErrUnavailable, res.Status, snippet(body))
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s: %s", res.Status, snippet(body))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("unexpected answer: %v", err)
	}
	return nil
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

// Transcriber uses an OpenAI-compatible /v1/audio/transcriptions endpoint.
type Transcriber struct {
	URL      string
	Model    string
	Key      string
	Language string
	Client   *http.Client
}

// Transcribe returns the text spoken in the audio file at path. prompt, if
// not empty, is text the service treats as said before the recording, such
// as names it should spell the way the family does.
func (t Transcriber) Transcribe(ctx context.Context, path, prompt string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", filepath.Base(path))
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(part, f); err != nil {
		return "", err
	}
	fields := map[string]string{"model": t.Model, "response_format": "json"}
	if t.Language != "" && t.Language != "auto" {
		fields["language"] = t.Language
	}
	if prompt != "" {
		fields["prompt"] = prompt
	}
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			return "", err
		}
	}
	if err := mw.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(t.URL, "/")+"/v1/audio/transcriptions", &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if t.Key != "" {
		req.Header.Set("Authorization", "Bearer "+t.Key)
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := doJSON(t.client(), req, &out); err != nil {
		return "", fmt.Errorf("transcription: %w", err)
	}
	return strings.TrimSpace(out.Text), nil
}

func (t Transcriber) client() *http.Client {
	if t.Client != nil {
		return t.Client
	}
	return http.DefaultClient
}

// Mention is a family member as the model found them in the text.
type Mention struct {
	Mention string  `json:"mention"`
	Name    *string `json:"name"`
}

// Result is the model's proposal for an entry. Mood is one of positive,
// negative, informative; Kind, Period, Places and Topics are cleaned up as
// described in package category, so invalid values from the model are
// dropped rather than failing the entry.
type Result struct {
	Title   string
	Mood    string
	Family  bool
	Persons []Mention
	Kind    string
	Period  string
	Places  []string
	Topics  []string
}

// Classifier asks a language model for a proposal, constrained to a JSON
// schema.
type Classifier struct {
	// API is APIOllama for Ollama's own /api/chat, or APIOpenAI for any
	// OpenAI-compatible /v1/chat/completions (llama.cpp's llama-server,
	// vLLM, LM Studio, OpenAI).
	API    string
	URL    string
	Model  string
	Key    string
	Client *http.Client
}

// The two kinds of language model servers Classifier can talk to.
const (
	APIOllama = "ollama"
	APIOpenAI = "openai"
)

// The stored values; the web app translates them. The prompt is English
// for entries in any language, the title comes in the entry's language.
var moods = []string{"positive", "negative", "informative"}

// periodPattern constrains period to the GEDCOM dates category accepts;
// without it the model wrote "1960-1989" or "1975-05-12".
var periodPattern = func() string {
	d := `(([0-9]{1,2} )?(JAN|FEB|MAR|APR|MAY|JUN|JUL|AUG|SEP|OCT|NOV|DEC) )?[0-9]{3,4}`
	return `^(|((ABT|CAL|EST|BEF|AFT|TO) )?` + d + `|BET ` + d + ` AND ` + d + `|FROM ` + d + `( TO ` + d + `)?)$`
}()

// ordered keeps the properties in the order the model should fill them:
// Ollama generates fields in schema order, and a Go map would serialise
// them alphabetically, putting family before persons and kind. Deciding
// family after naming the persons and the kind kept memories about
// relatives from being marked as not concerning the family.
type ordered []field

type field struct {
	name   string
	schema any
}

func (o ordered) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(f.name)
		v, err := json.Marshal(f.schema)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

var properties = ordered{
	{"title", map[string]any{"type": "string"}},
	{"kind", map[string]any{"type": "string", "enum": category.Kinds}},
	{"period", map[string]any{"type": "string", "pattern": periodPattern}},
	{"persons", map[string]any{
		"type": "array",
		"items": map[string]any{
			"type": "object",
			"properties": ordered{
				{"mention", map[string]any{"type": "string"}},
				{"name", map[string]any{"type": []string{"string", "null"}}},
			},
			"required":             []string{"mention", "name"},
			"additionalProperties": false,
		},
	}},
	{"family", map[string]any{"type": "boolean"}},
	{"mood", map[string]any{"type": "string", "enum": moods}},
	{"places", map[string]any{"type": "array", "items": map[string]any{"type": "string"}}},
	{"topics", map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": category.Topics}}},
}

var schema = map[string]any{
	"type":       "object",
	"properties": properties,
	// OpenAI's strict mode wants every property required; "none" is an
	// empty string or array.
	"required":             []string{"title", "kind", "period", "persons", "family", "mood", "places", "topics"},
	"additionalProperties": false,
}

var prompt = `You classify spoken diary entries. The speaker is "I". The entry may be in any language.

title – a short heading for the entry, at most six words, in %s.

mood – which feeling prevails:
- positive: a pleasant, happy or relieving experience
- negative: a stressful, sad, annoying or frightening experience
- informative: neutral – an ordinary day, facts or a note for later, without a clear feeling either way
With mixed feelings, choose the one that weighs more; informative only when there is no clear feeling.

family – does the entry concern the speaker's own family (including ancestors and the family's pets)? Memories and stories about relatives or the family's past count as family too, also the speaker's own childhood with their parents or grandparents. Friends, colleagues, neighbours and bosses do not count.

persons – every mentioned family member and family pet, once each. Friends, colleagues, neighbours, doctors and club mates do NOT belong here.
- mention: the mention exactly as in the text, with the kinship word, e.g. "Tante Inge", "Opa", "meine Frau", "my wife", "Grandpa Joe", "our dog Max"
- name: the first name if the text gives it, otherwise null

kind – what the entry is about:
- diary: the speaker's present: what happened today or recently, plans, notes for later
- memory: the entry recounts the past, usually long before the recording: childhood stories, a grandparent telling about the war, family history, "back when the children were small". A memory told or remembered today is still a memory.

period – only for memory: when the recounted events took place, as a GEDCOM date: "1944", "ABT 1940" (about), "BET 1960 AND 1969" (between, also for a decade), "FROM 1950 TO 1990" (a stretch of time), "BEF 1950", "AFT 1950", "MAY 1985", "12 MAY 1985". Write years spoken as words as digits. Use "" for diary entries and when the text names no year or decade.

places – named places in the entry, as written there: cities, villages, regions, countries, rivers, seas, mountains, named sights, e.g. "Breslau", "Ostsee", "Erzgebirge". At most five. Not generic places such as school, office, home or "at grandma's", and not companies or people.

topics – one to three that fit the entry best:
` + topicList + `
Entry:
`

// promptFor names the entry's language for the title where it is clear.
func promptFor(text string) string {
	lang := "the language of the entry"
	if l := language(text); l != "" {
		lang = l + ", the language of the entry"
	}
	return strings.Replace(prompt, "%s", lang, 1)
}

var topicHelp = map[string]string{
	"children":    "the speaker's children or grandchildren, raising them",
	"family":      "relatives, family life, family events",
	"work":        "job, colleagues, career, earning a living",
	"health":      "illness, doctors, hospital, death, fitness",
	"school":      "school, kindergarten, university, apprenticeship, exams",
	"travel":      "trips, holidays, excursions, moving far away",
	"celebration": "birthdays, weddings, holidays such as Christmas, parties",
	"home":        "house, flat, garden, repairs, neighbours",
	"friends":     "friends and acquaintances",
	"hobby":       "sports, clubs, games, pastimes",
	"history":     "family history, ancestors, historical events such as the war",
	"everyday":    "errands, chores, admin, an ordinary day",
}

var topicList = func() string {
	var b strings.Builder
	for _, t := range category.Topics {
		fmt.Fprintf(&b, "- %s: %s\n", t, topicHelp[t])
	}
	return b.String()
}()

// Classify proposes title, mood, family and mentioned persons for text.
func (c Classifier) Classify(ctx context.Context, text string) (Result, error) {
	content, err := c.chat(ctx, promptFor(text)+text, "entry", schema, 0)
	if err != nil {
		return Result{}, fmt.Errorf("classification: %w", err)
	}
	var out struct {
		Title   string    `json:"title"`
		Mood    string    `json:"mood"`
		Family  bool      `json:"family"`
		Persons []Mention `json:"persons"`
		Kind    string    `json:"kind"`
		Period  string    `json:"period"`
		Places  []string  `json:"places"`
		Topics  []string  `json:"topics"`
	}
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return Result{}, fmt.Errorf("classification: model answer is not the expected JSON: %v", err)
	}
	if !slices.Contains(moods, out.Mood) {
		return Result{}, fmt.Errorf("classification: unknown mood %q", out.Mood)
	}
	r := Result{Title: strings.TrimSpace(out.Title), Mood: out.Mood, Family: out.Family, Persons: out.Persons,
		Kind: out.Kind, Places: []string{}}
	if !category.ValidKind(r.Kind) {
		r.Kind = category.KindDiary
	}
	if r.Kind == category.KindMemory {
		r.Period, _ = category.NormalizePeriod(out.Period)
	}
	for _, p := range category.CleanPlaces(out.Places) {
		if len([]rune(p)) <= category.MaxPlaceLength {
			r.Places = append(r.Places, p)
		}
	}
	if len(r.Places) > category.MaxPlaces {
		r.Places = r.Places[:category.MaxPlaces]
	}
	r.Topics, _ = category.CleanTopics(out.Topics)
	if len(r.Topics) > category.MaxTopics {
		r.Topics = r.Topics[:category.MaxTopics]
	}
	return r, nil
}

// chat sends one user message and returns the model's answer, constrained
// to the JSON schema named name.
func (c Classifier) chat(ctx context.Context, content, name string, schema any, temperature float64) (string,
	error) {
	messages := []map[string]string{{"role": "user", "content": content}}
	path := "/api/chat"
	request := map[string]any{
		"model":      c.Model,
		"messages":   messages,
		"format":     schema,
		"stream":     false,
		"think":      false,
		"keep_alive": "5m",
		"options":    map[string]any{"temperature": temperature},
	}
	if c.API == APIOpenAI {
		path = "/v1/chat/completions"
		request = map[string]any{
			"model":       c.Model,
			"messages":    messages,
			"temperature": temperature,
			"response_format": map[string]any{
				"type":        "json_schema",
				"json_schema": map[string]any{"name": name, "strict": true, "schema": schema},
			},
		}
		// Thinking costs much time and was not better in eval/. llama-server
		// passes this to the chat template (Qwen, DeepSeek and others honour
		// it); OpenAI itself rejects unknown fields, so it is left out there.
		if !strings.Contains(c.URL, "api.openai.com") {
			request["chat_template_kwargs"] = map[string]any{"enable_thinking": false}
		}
	}
	body, err := json.Marshal(request)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.URL, "/")+path,
		bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	var res struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := doJSON(c.client(), req, &res); err != nil {
		return "", err
	}
	if c.API == APIOpenAI {
		if len(res.Choices) == 0 {
			return "", errors.New("answer without choices")
		}
		return res.Choices[0].Message.Content, nil
	}
	return res.Message.Content, nil
}
