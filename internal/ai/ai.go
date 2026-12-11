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
)

// ErrUnavailable marks failures that say nothing about the entry itself
// (service down, overloaded, model loading): the worker waits and tries the
// same entry again instead of marking it failed.
var ErrUnavailable = errors.New("service unavailable")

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
	if res.StatusCode >= 500 || res.StatusCode == http.StatusTooManyRequests {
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

// Transcribe returns the text spoken in the audio file at path.
func (t Transcriber) Transcribe(ctx context.Context, path string) (string, error) {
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
// negative, informative.
type Result struct {
	Title   string
	Mood    string
	Family  bool
	Persons []Mention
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

var schema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"title":  map[string]any{"type": "string"},
		"mood":   map[string]any{"type": "string", "enum": moods},
		"family": map[string]any{"type": "boolean"},
		"persons": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mention": map[string]any{"type": "string"},
					"name":    map[string]any{"type": []string{"string", "null"}},
				},
				"required":             []string{"mention", "name"},
				"additionalProperties": false,
			},
		},
	},
	"required":             []string{"title", "mood", "family", "persons"},
	"additionalProperties": false,
}

const prompt = `You classify spoken diary entries. The speaker is "I". The entry may be in any language.

title – a short heading for the entry, at most six words, in the language of the entry.

mood – which feeling prevails:
- positive: a pleasant, happy or relieving experience
- negative: a stressful, sad, annoying or frightening experience
- informative: factual information or a note for later, without a clear feeling

family – does the entry concern the speaker's own family (including ancestors and the family's pets)? Friends, colleagues, neighbours and bosses do not count.

persons – every mentioned family member and family pet, once each. Friends, colleagues, neighbours, doctors and club mates do NOT belong here.
- mention: the mention exactly as in the text, with the kinship word, e.g. "Tante Inge", "Opa", "meine Frau", "my wife", "Grandpa Joe", "our dog Max"
- name: the first name if the text gives it, otherwise null

Entry:
`

// Classify proposes title, mood, family and mentioned persons for text.
func (c Classifier) Classify(ctx context.Context, text string) (Result, error) {
	messages := []map[string]string{{"role": "user", "content": prompt + text}}
	path := "/api/chat"
	request := map[string]any{
		"model":      c.Model,
		"messages":   messages,
		"format":     schema,
		"stream":     false,
		"think":      false,
		"keep_alive": "5m",
		"options":    map[string]any{"temperature": 0},
	}
	if c.API == APIOpenAI {
		path = "/v1/chat/completions"
		request = map[string]any{
			"model":       c.Model,
			"messages":    messages,
			"temperature": 0,
			"response_format": map[string]any{
				"type":        "json_schema",
				"json_schema": map[string]any{"name": "entry", "strict": true, "schema": schema},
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
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.URL, "/")+path,
		bytes.NewReader(body))
	if err != nil {
		return Result{}, err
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
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	if err := doJSON(client, req, &res); err != nil {
		return Result{}, fmt.Errorf("classification: %w", err)
	}
	content := res.Message.Content
	if c.API == APIOpenAI {
		if len(res.Choices) == 0 {
			return Result{}, errors.New("classification: answer without choices")
		}
		content = res.Choices[0].Message.Content
	}
	var out struct {
		Title   string    `json:"title"`
		Mood    string    `json:"mood"`
		Family  bool      `json:"family"`
		Persons []Mention `json:"persons"`
	}
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return Result{}, fmt.Errorf("classification: model answer is not the expected JSON: %v", err)
	}
	if !slices.Contains(moods, out.Mood) {
		return Result{}, fmt.Errorf("classification: unknown mood %q", out.Mood)
	}
	return Result{Title: strings.TrimSpace(out.Title), Mood: out.Mood, Family: out.Family, Persons: out.Persons}, nil
}
