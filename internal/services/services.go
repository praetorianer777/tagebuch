// Package services connects the transcription and language model services
// with the settings for them, which also hold where GoTree is: the environment gives the defaults, an admin
// can override each one in the app. Every call reads the current settings,
// so a change applies to the next entry without a restart.
package services

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/praetorianer777/tagebuch/internal/ai"
	"github.com/praetorianer777/tagebuch/internal/store"
)

// Setting names, as stored and as the API uses them.
const (
	STTURL      = "sttUrl"
	STTModel    = "sttModel"
	STTLanguage = "sttLanguage"
	STTKey      = "sttKey"
	LLMAPI      = "llmApi"
	LLMURL      = "llmUrl"
	LLMModel    = "llmModel"
	LLMKey      = "llmKey"
	GoTreeURL   = "gotreeUrl"
	GoTreeToken = "gotreeToken"
	ImmichURL   = "immichUrl"
)

// Names are all settings, in the order the app shows them.
var Names = []string{STTURL, STTModel, STTLanguage, STTKey, LLMAPI, LLMURL, LLMModel, LLMKey, GoTreeURL, GoTreeToken,
	ImmichURL}

// Secret reports whether a setting must never be sent back to a browser.
func Secret(name string) bool { return name == STTKey || name == LLMKey || name == GoTreeToken }

// Manager is the transcriber and classifier the worker uses.
type Manager struct {
	Store    *store.Store
	Defaults map[string]string
	Client   *http.Client

	pulling atomic.Bool
}

// Setting is one setting as an admin sees it. Secrets have empty Value and
// Default; Set and DefaultSet say whether there is one.
type Setting struct {
	Name       string `json:"name"`
	Value      string `json:"value"`
	Default    string `json:"default"`
	Overridden bool   `json:"overridden"`
	Secret     bool   `json:"secret"`
	Set        bool   `json:"set"`
	DefaultSet bool   `json:"defaultSet"`
}

// Current returns the settings in effect.
func (m *Manager) Current(ctx context.Context) (map[string]string, error) {
	stored, err := m.Store.Settings(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, n := range Names {
		out[n] = m.Defaults[n]
		if v, ok := stored[n]; ok {
			out[n] = v
		}
	}
	return out, nil
}

// List returns the settings for the admin page.
func (m *Manager) List(ctx context.Context) ([]Setting, error) {
	stored, err := m.Store.Settings(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]Setting, 0, len(Names))
	for _, n := range Names {
		s := Setting{Name: n, Value: m.Defaults[n], Default: m.Defaults[n], Secret: Secret(n)}
		if v, ok := stored[n]; ok {
			s.Value, s.Overridden = v, true
		}
		s.Set, s.DefaultSet = s.Value != "", s.Default != ""
		if s.Secret {
			s.Value, s.Default = "", ""
		}
		list = append(list, s)
	}
	return list, nil
}

// Update overrides settings; a nil value goes back to the default.
func (m *Manager) Update(ctx context.Context, changes map[string]*string) error {
	for name, v := range changes {
		if !slices.Contains(Names, name) {
			return store.NewError(store.ErrInvalid, "unknown_setting", fmt.Sprintf("unknown setting %q", name),
				map[string]any{"name": name})
		}
		if v == nil {
			continue
		}
		if err := validate(name, *v); err != nil {
			return err
		}
	}
	return m.Store.SaveSettings(ctx, changes)
}

func validate(name, v string) error {
	params := map[string]any{"name": name, "value": v}
	switch name {
	case GoTreeURL, ImmichURL:
		if v == "" {
			return nil
		}
		fallthrough
	case STTURL, LLMURL:
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return store.NewError(store.ErrInvalid, "setting_url",
				fmt.Sprintf("%s: want an http(s) URL, got %q", name, v), params)
		}
	case STTModel, LLMModel:
		if v == "" {
			return store.NewError(store.ErrInvalid, "setting_empty", name+": must not be empty", params)
		}
	case LLMAPI:
		if v != ai.APIOllama && v != ai.APIOpenAI {
			params["options"] = ai.APIOllama + ", " + ai.APIOpenAI
			return store.NewError(store.ErrInvalid, "setting_choice",
				fmt.Sprintf("%s: want %s or %s, got %q", name, ai.APIOllama, ai.APIOpenAI, v), params)
		}
	}
	return nil
}

func (m *Manager) transcriber(ctx context.Context) (ai.Transcriber, error) {
	c, err := m.Current(ctx)
	if err != nil {
		return ai.Transcriber{}, err
	}
	lang := c[STTLanguage]
	if lang == "auto" {
		lang = ""
	}
	return ai.Transcriber{URL: c[STTURL], Model: c[STTModel], Key: c[STTKey], Language: lang, Client: m.Client}, nil
}

func (m *Manager) classifier(ctx context.Context) (ai.Classifier, error) {
	c, err := m.Current(ctx)
	if err != nil {
		return ai.Classifier{}, err
	}
	return ai.Classifier{API: c[LLMAPI], URL: c[LLMURL], Model: c[LLMModel], Key: c[LLMKey], Client: m.Client}, nil
}

// Transcribe uses the transcription service currently set.
func (m *Manager) Transcribe(ctx context.Context, path, prompt string) (string, error) {
	t, err := m.transcriber(ctx)
	if err != nil {
		return "", err
	}
	return t.Transcribe(ctx, path, prompt)
}

// Classify uses the language model currently set.
func (m *Manager) Classify(ctx context.Context, text string) (ai.Result, error) {
	c, err := m.classifier(ctx)
	if err != nil {
		return ai.Result{}, err
	}
	return c.Classify(ctx, text)
}

// Review writes a weekly review with the language model currently set.
func (m *Manager) Review(ctx context.Context, entries []ai.DiaryEntry) (string, error) {
	c, err := m.classifier(ctx)
	if err != nil {
		return "", err
	}
	return c.Review(ctx, entries)
}

// TestResult is what a connection test reports. Code and Params, when
// set, let the app show Detail in its own language.
type TestResult struct {
	OK      bool           `json:"ok"`
	Detail  string         `json:"detail"`
	Seconds float64        `json:"seconds"`
	Code    string         `json:"code,omitempty"`
	Params  map[string]any `json:"params,omitempty"`
}

// Test sends a small request to the "stt" or "llm" service.
func (m *Manager) Test(ctx context.Context, target string) (TestResult, error) {
	start := time.Now()
	var detail string
	var err error
	switch target {
	case "stt":
		detail, err = m.testSTT(ctx)
	case "llm":
		var r ai.Result
		r, err = m.Classify(ctx, "Today my sister Anna visited me and we baked a cake together.")
		detail = fmt.Sprintf("%s · %s", r.Title, r.Mood)
	default:
		return TestResult{}, store.NewError(store.ErrInvalid, "unknown_service",
			fmt.Sprintf("unknown service %q", target), map[string]any{"service": target})
	}
	res := TestResult{OK: err == nil, Detail: detail, Seconds: time.Since(start).Seconds()}
	if err != nil {
		res.Detail = err.Error()
	}
	return res, nil
}

// testSTT sends one second of silence: enough to see that the service
// answers, without shipping a recording.
func (m *Manager) testSTT(ctx context.Context) (string, error) {
	dir, err := os.MkdirTemp("", "tagebuch-test")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "silence.wav")
	if err := os.WriteFile(path, silence(16000), 0o600); err != nil {
		return "", err
	}
	text, err := m.Transcribe(ctx, path, "")
	if err != nil {
		return "", err
	}
	if text == "" {
		return "OK", nil
	}
	return fmt.Sprintf("OK (%q)", text), nil
}

// silence is a one-second 16-bit mono WAV file.
func silence(rate int) []byte {
	data := rate * 2
	b := make([]byte, 44+data)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+data))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(data))
	return b
}
