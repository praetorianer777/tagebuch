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
	if t.Language != "" {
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

// Classifier asks a model in Ollama, constrained to a JSON schema.
type Classifier struct {
	URL    string
	Model  string
	Client *http.Client
}

// The German labels are what eval/ measured; they are mapped to the
// English values GoTree uses.
var moodValues = map[string]string{"positiv": "positive", "negativ": "negative", "informativ": "informative"}

var schema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"title":  map[string]any{"type": "string"},
		"mood":   map[string]any{"type": "string", "enum": []string{"positiv", "negativ", "informativ"}},
		"family": map[string]any{"type": "boolean"},
		"persons": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mention": map[string]any{"type": "string"},
					"name":    map[string]any{"type": []string{"string", "null"}},
				},
				"required": []string{"mention", "name"},
			},
		},
	},
	"required": []string{"title", "mood", "family", "persons"},
}

const prompt = `Du ordnest gesprochene Tagebucheinträge ein. Der Sprecher ist "ich".

title – eine kurze Überschrift für den Eintrag, höchstens sechs Wörter.

mood – welche Gefühlslage überwiegt:
- positiv: erfreuliches, schönes oder erleichterndes Erlebnis
- negativ: belastendes, trauriges, ärgerliches oder beängstigendes Erlebnis
- informativ: sachliche Information oder Notiz für später, ohne deutliche Gefühlslage

family – betrifft der Eintrag die eigene Familie (auch Vorfahren und Haustiere der Familie)? Freunde, Kollegen, Nachbarn, Vorgesetzte zählen nicht.

persons – jedes erwähnte Familienmitglied und Haustier der Familie einmal. Freunde, Kollegen, Nachbarn, Ärzte und Vereinskameraden gehören NICHT dazu.
- mention: die Erwähnung genau wie im Text, mit Verwandtschaftswort, z. B. "Tante Inge", "Opa", "meine Frau", "unser Hund Bello"
- name: Vorname, falls im Text genannt, sonst null

Eintrag:
`

// Classify proposes title, mood, family and mentioned persons for text.
func (c Classifier) Classify(ctx context.Context, text string) (Result, error) {
	body, err := json.Marshal(map[string]any{
		"model":      c.Model,
		"messages":   []map[string]string{{"role": "user", "content": prompt + text}},
		"format":     schema,
		"stream":     false,
		"think":      false,
		"keep_alive": "5m",
		"options":    map[string]any{"temperature": 0},
	})
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.URL, "/")+"/api/chat",
		bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	var res struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	if err := doJSON(client, req, &res); err != nil {
		return Result{}, fmt.Errorf("classification: %w", err)
	}
	var out struct {
		Title   string    `json:"title"`
		Mood    string    `json:"mood"`
		Family  bool      `json:"family"`
		Persons []Mention `json:"persons"`
	}
	if err := json.Unmarshal([]byte(res.Message.Content), &out); err != nil {
		return Result{}, fmt.Errorf("classification: model answer is not the expected JSON: %v", err)
	}
	mood, ok := moodValues[out.Mood]
	if !ok {
		return Result{}, fmt.Errorf("classification: unknown mood %q", out.Mood)
	}
	return Result{Title: strings.TrimSpace(out.Title), Mood: mood, Family: out.Family, Persons: out.Persons}, nil
}
