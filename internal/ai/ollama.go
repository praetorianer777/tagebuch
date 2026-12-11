package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// PullProgress is one line of Ollama's /api/pull stream. Total and Completed
// count bytes of the layer named in Status and are zero for steps without a
// download.
type PullProgress struct {
	Status    string `json:"status"`
	Digest    string `json:"digest,omitempty"`
	Total     int64  `json:"total,omitempty"`
	Completed int64  `json:"completed,omitempty"`
}

// ModelPresent reports whether Ollama at c.URL has c.Model, asking /api/tags.
func (c Classifier) ModelPresent(ctx context.Context) (bool, error) {
	req, err := c.ollamaRequest(ctx, http.MethodGet, "/api/tags", nil)
	if err != nil {
		return false, err
	}
	var res struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := doJSON(c.client(), req, &res); err != nil {
		return false, fmt.Errorf("model list: %w", err)
	}
	want := fullModelName(c.Model)
	for _, m := range res.Models {
		if fullModelName(m.Name) == want || fullModelName(m.Model) == want {
			return true, nil
		}
	}
	return false, nil
}

// fullModelName adds the tag Ollama assumes when a name has none, so that
// "llama3" matches "llama3:latest".
func fullModelName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name[strings.LastIndex(name, "/")+1:], ":") {
		return name
	}
	return name + ":latest"
}

// PullModel makes Ollama at c.URL download c.Model and calls progress for
// every step Ollama reports. It returns nil once Ollama reports success, or
// an error from Ollama or ctx.
func (c Classifier) PullModel(ctx context.Context, progress func(PullProgress)) error {
	body, err := json.Marshal(map[string]any{"model": c.Model, "stream": true})
	if err != nil {
		return err
	}
	req, err := c.ollamaRequest(ctx, http.MethodPost, "/api/pull", body)
	if err != nil {
		return err
	}
	// A download of several GB can outlast the shared client's timeout,
	// which is meant for single requests; ctx bounds the pull instead.
	client := *c.client()
	client.Timeout = 0
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		return fmt.Errorf("pull: %w: %v", ErrUnavailable, err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		return fmt.Errorf("pull: %s: %s", res.Status, ollamaError(b))
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var p struct {
			PullProgress
			Error string `json:"error"`
		}
		if err := json.Unmarshal(line, &p); err != nil {
			return fmt.Errorf("pull: unexpected answer: %v", err)
		}
		if p.Error != "" {
			return fmt.Errorf("pull: %s", p.Error)
		}
		if p.Status == "success" {
			return nil
		}
		progress(p.PullProgress)
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("pull: %w", err)
	}
	return errors.New("pull: Ollama ended the download without success")
}

func ollamaError(body []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error != "" {
		return e.Error
	}
	return snippet(body)
}

func (c Classifier) ollamaRequest(ctx context.Context, method, path string, body []byte) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.URL, "/")+path, rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	return req, nil
}

func (c Classifier) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return http.DefaultClient
}
