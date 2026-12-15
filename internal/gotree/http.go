package gotree

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// HTTP talks to a GoTree server with an API token.
type HTTP struct {
	// BaseURL is the GoTree address without /api, e.g.
	// https://tree.example.org.
	BaseURL string
	Token   string
	Client  *http.Client
}

var _ Client = (*HTTP)(nil)

// Health is GoTree's /api/health answer.
type Health struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

func (h *HTTP) url(path string, q url.Values) string {
	u := strings.TrimRight(h.BaseURL, "/") + "/api" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return u
}

func (h *HTTP) client() *http.Client {
	if h.Client != nil {
		return h.Client
	}
	return http.DefaultClient
}

// do sends a request and decodes a JSON answer into out (if not nil).
// The token goes only into the header, so it never shows up in an error.
func (h *HTTP) do(ctx context.Context, method, path string, q url.Values, body io.Reader, contentType string,
	auth bool, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, h.url(path, q), body)
	if err != nil {
		return 0, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	if auth {
		req.Header.Set("Authorization", "Bearer "+h.Token)
	}
	res, err := h.client().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, fmt.Errorf("%w: %w", ErrUnreachable, ctx.Err())
		}
		return 0, fmt.Errorf("%w: %v", ErrUnreachable, redact(err))
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return res.StatusCode, statusError(res)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return res.StatusCode, nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(out); err != nil {
		return res.StatusCode, fmt.Errorf("GoTree %s %s: unexpected answer: %w", method, path, err)
	}
	return res.StatusCode, nil
}

// redact drops the URL from a transport error: its query can hold a name
// searched for, which does not belong in logs.
func redact(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func statusError(res *http.Response) error {
	var body struct {
		Error         string            `json:"error"`
		Fields        map[string]string `json:"fields"`
		MissingScopes []string          `json:"missingScopes"`
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	msg := http.StatusText(res.StatusCode)
	if json.Unmarshal(raw, &body) == nil && body.Error != "" {
		msg = body.Error
		for f, m := range body.Fields {
			msg += fmt.Sprintf("; %s: %s", f, m)
		}
	}
	e := &StatusError{Status: res.StatusCode, Message: msg, MissingScopes: body.MissingScopes}
	switch res.StatusCode {
	case http.StatusNotFound:
		e.kind = ErrNotFound
	case http.StatusUnauthorized:
		e.kind = ErrUnauthorized
	case http.StatusForbidden:
		e.kind = ErrForbidden
	case http.StatusRequestEntityTooLarge:
		e.kind = ErrTooLarge
	case http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusConflict, http.StatusUnsupportedMediaType:
		e.kind = ErrRejected
	}
	return e
}

func (h *HTTP) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	_, err := h.do(ctx, http.MethodGet, path, q, nil, "", true, out)
	return err
}

func (h *HTTP) sendJSON(ctx context.Context, method, path string, in, out any) (int, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return 0, err
	}
	return h.do(ctx, method, path, nil, bytes.NewReader(b), "application/json", true, out)
}

// Health asks GoTree whether it runs; it needs no token.
func (h *HTTP) Health(ctx context.Context) (Health, error) {
	var out Health
	_, err := h.do(ctx, http.MethodGet, "/health", nil, nil, "", false, &out)
	return out, err
}

// SupportsExternalIDs reports whether the server's API description has the
// story upsert by external id, which GoTree got after 0.1.0.
func (h *HTTP) SupportsExternalIDs(ctx context.Context) (bool, error) {
	var doc struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	_, err := h.do(ctx, http.MethodGet, "/openapi.json", nil, nil, "", false, &doc)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, ok := doc.Paths["/api/stories/by-external/{externalId}"]
	return ok, nil
}

// CountPersons checks the token by reading, and returns how many people
// the tree has.
func (h *HTTP) CountPersons(ctx context.Context) (int, error) {
	var out struct {
		Total int `json:"total"`
	}
	err := h.getJSON(ctx, "/persons", url.Values{"limit": {"1"}}, &out)
	return out.Total, err
}

// MissingScopes checks without changing anything what the token lacks
// for the bridge, by GoTree's scope names. Each probe asks for id 0, which
// never exists, and GoTree checks a token's scopes before it looks for the
// record: a token with the scopes gets a 4xx other than 403, one without
// gets 403 with the missing scopes. A plain 403 comes from a GoTree before
// 0.4 refusing a read token's write, or from a user who may not edit the
// tree; that is returned as an error wrapping ErrForbidden.
func (h *HTTP) MissingScopes(ctx context.Context) ([]string, error) {
	probes := []struct {
		method, path string
		q            url.Values
	}{
		{http.MethodGet, "/persons", url.Values{"limit": {"1"}}},
		{http.MethodGet, "/tree/0", nil},
		{http.MethodGet, "/relationship", url.Values{"a": {"0"}, "b": {"0"}}},
		{http.MethodPut, "/stories/0", nil},
		{http.MethodPut, "/media/0", nil},
	}
	var missing []string
	for _, p := range probes {
		var body io.Reader
		contentType := ""
		if p.method != http.MethodGet {
			body, contentType = strings.NewReader("{}"), "application/json"
		}
		_, err := h.do(ctx, p.method, p.path, p.q, body, contentType, true, nil)
		var se *StatusError
		switch {
		case err == nil:
		case errors.As(err, &se) && se.Status == http.StatusForbidden && len(se.MissingScopes) > 0:
			for _, sc := range se.MissingScopes {
				if !slices.Contains(missing, sc) {
					missing = append(missing, sc)
				}
			}
		case errors.Is(err, ErrForbidden), errors.Is(err, ErrUnauthorized):
			return nil, err
		case errors.As(err, &se) && se.Status < 500 && se.Status != http.StatusTooManyRequests:
		default:
			return nil, err
		}
	}
	return missing, nil
}

// SearchPersons implements Client.
func (h *HTTP) SearchPersons(ctx context.Context, query string, limit int) ([]PersonRef, error) {
	var out struct {
		Items []PersonRef `json:"items"`
	}
	err := h.getJSON(ctx, "/persons", url.Values{"q": {query}, "limit": {strconv.Itoa(limit)}}, &out)
	if out.Items == nil {
		out.Items = []PersonRef{}
	}
	return out.Items, err
}

// Person implements Client.
func (h *HTTP) Person(ctx context.Context, id int64) (PersonRef, error) {
	var out PersonRef
	err := h.getJSON(ctx, "/persons/"+strconv.FormatInt(id, 10), nil, &out)
	return out, err
}

// Relatives implements Client.
func (h *HTTP) Relatives(ctx context.Context, id int64, up, down int) ([]PersonRef, error) {
	var out struct {
		Persons map[string]PersonRef `json:"persons"`
	}
	err := h.getJSON(ctx, "/tree/"+strconv.FormatInt(id, 10),
		url.Values{"up": {strconv.Itoa(up)}, "down": {strconv.Itoa(down)}, "siblings": {"1"}}, &out)
	if err != nil {
		return nil, err
	}
	list := make([]PersonRef, 0, len(out.Persons))
	for _, p := range out.Persons {
		list = append(list, p)
	}
	return list, nil
}

// Relationship implements Client.
func (h *HTTP) Relationship(ctx context.Context, a, b int64) (Relationship, error) {
	var out Relationship
	err := h.getJSON(ctx, "/relationship", url.Values{"a": {strconv.FormatInt(a, 10)}, "b": {strconv.FormatInt(b, 10)}},
		&out)
	return out, err
}

func storyPath(externalID string) string {
	return "/stories/by-external/" + url.PathEscape(externalID)
}

// Story implements Client.
func (h *HTTP) Story(ctx context.Context, externalID string) (StoryRef, error) {
	var out StoryRef
	err := h.getJSON(ctx, storyPath(externalID), nil, &out)
	return out, err
}

// PutStory implements Client.
func (h *HTTP) PutStory(ctx context.Context, s Story) (StoryRef, error) {
	if s.ExternalID == "" {
		return StoryRef{}, errors.New("gotree: story without external id")
	}
	var out StoryRef
	_, err := h.sendJSON(ctx, http.MethodPut, storyPath(s.ExternalID), s, &out)
	return out, err
}

// UploadRecording implements Client. The file is streamed, so a long
// recording is never held in memory.
func (h *HTTP) UploadRecording(ctx context.Context, storyID int64, filename string, audio io.Reader) (int64, error) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		fw, err := mw.CreateFormFile("file", filename)
		if err == nil {
			_, err = io.Copy(fw, audio)
		}
		if err == nil {
			err = mw.Close()
		}
		pw.CloseWithError(err)
	}()
	var out struct {
		ID int64 `json:"id"`
	}
	q := url.Values{"entityType": {"story"}, "entityId": {strconv.FormatInt(storyID, 10)}}
	_, err := h.do(ctx, http.MethodPost, "/media", q, pr, mw.FormDataContentType(), true, &out)
	// Unblocks the writer when GoTree answered before reading everything,
	// e.g. with 413.
	pr.CloseWithError(io.ErrClosedPipe)
	return out.ID, err
}

// UpdateRecording implements Client.
func (h *HTTP) UpdateRecording(ctx context.Context, mediaID int64, r Recording) error {
	_, err := h.sendJSON(ctx, http.MethodPut, "/media/"+strconv.FormatInt(mediaID, 10), r, nil)
	return err
}
