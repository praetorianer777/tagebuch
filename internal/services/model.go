package services

import (
	"context"
	"fmt"
	"time"

	"github.com/praetorianer777/tagebuch/internal/ai"
	"github.com/praetorianer777/tagebuch/internal/store"
)

// pullTimeout bounds a model download that no browser watches any more.
const pullTimeout = 6 * time.Hour

// ModelStatus says whether the language model is on the Ollama server.
// Error is set when Ollama could not be asked.
type ModelStatus struct {
	Model   string `json:"model"`
	Present bool   `json:"present"`
	Pulling bool   `json:"pulling"`
	Error   string `json:"error,omitempty"`
}

func (m *Manager) ollama(ctx context.Context) (ai.Classifier, error) {
	c, err := m.classifier(ctx)
	if err != nil {
		return ai.Classifier{}, err
	}
	if c.API != ai.APIOllama {
		return ai.Classifier{}, store.NewError(store.ErrInvalid, "pull_needs_ollama",
			fmt.Sprintf("models can only be downloaded through the %s interface, not %q", ai.APIOllama, c.API),
			map[string]any{"api": c.API})
	}
	return c, nil
}

// Model reports whether the configured model is on the Ollama server.
func (m *Manager) Model(ctx context.Context) (ModelStatus, error) {
	c, err := m.ollama(ctx)
	if err != nil {
		return ModelStatus{}, err
	}
	st := ModelStatus{Model: c.Model, Pulling: m.pulling.Load()}
	st.Present, err = c.ModelPresent(ctx)
	if err != nil {
		st.Error = err.Error()
	}
	return st, nil
}

// Pull makes Ollama download the configured model and reports its progress.
// Errors wrapping store.ErrInvalid or store.ErrConflict come before any
// progress; others may come after.
func (m *Manager) Pull(ctx context.Context, progress func(ai.PullProgress)) error {
	c, err := m.ollama(ctx)
	if err != nil {
		return err
	}
	if !m.pulling.CompareAndSwap(false, true) {
		return store.NewError(store.ErrConflict, "pull_running", "a model download is already running", nil)
	}
	defer m.pulling.Store(false)
	// Ollama stops a pull when its client goes away. A model is several GB
	// and a phone that locks its screen drops the connection, so the
	// download goes on without the browser; the model status shows when it
	// is done. Ollama would resume a cancelled pull, but only once someone
	// starts it again.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pullTimeout)
	defer cancel()
	return c.PullModel(ctx, progress)
}
