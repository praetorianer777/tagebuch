// Package immich reads photos from an Immich server with a user's API key,
// to link them to diary entries, and notes entries in their descriptions.
package immich

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Errors a caller tells apart.
var (
	// ErrUnreachable: no answer from Immich.
	ErrUnreachable = errors.New("immich: unreachable")
	// ErrKey: Immich refused the API key, or it lacks a permission.
	ErrKey = errors.New("immich: API key refused")
	// ErrNotFound: no such photo, or not one the key may see.
	ErrNotFound = errors.New("immich: not found")
)

// Client talks to Immich as the owner of Key.
type Client struct {
	// BaseURL is the Immich address without /api.
	BaseURL string
	Key     string
	HTTP    *http.Client
}

// Asset is a photo or video as Tagebuch shows it.
type Asset struct {
	ID string `json:"id"`
	// TakenAt is the local time the photo was taken, as Immich has it.
	TakenAt  string `json:"takenAt"`
	Type     string `json:"type"`
	FileName string `json:"fileName"`
}

type assetDTO struct {
	ID               string `json:"id"`
	Type             string `json:"type"`
	OriginalFileName string `json:"originalFileName"`
	LocalDateTime    string `json:"localDateTime"`
	ExifInfo         *struct {
		Description *string `json:"description"`
	} `json:"exifInfo"`
}

func (a assetDTO) asset() Asset {
	return Asset{ID: a.ID, TakenAt: a.LocalDateTime, Type: a.Type, FileName: a.OriginalFileName}
}

func (c *Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) request(ctx context.Context, method, path string, q url.Values, body any) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	u := strings.TrimRight(c.BaseURL, "/") + "/api" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, r)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("x-api-key", c.Key)
	res, err := c.client().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		res.Body.Close()
		return nil, ErrKey
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusBadRequest && strings.Contains(path,
		"/assets/"):
		// Immich answers 400 "Not found or no asset.read access" for
		// assets the key may not see.
		res.Body.Close()
		return nil, ErrNotFound
	case res.StatusCode >= 500:
		res.Body.Close()
		return nil, fmt.Errorf("%w: %s", ErrUnreachable, res.Status)
	case res.StatusCode >= 300:
		b, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		res.Body.Close()
		return nil, fmt.Errorf("immich: %s: %s", res.Status, strings.TrimSpace(string(b)))
	}
	return res, nil
}

func (c *Client) json(ctx context.Context, method, path string, q url.Values, body, out any) error {
	res, err := c.request(ctx, method, path, q, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out); err != nil {
		return fmt.Errorf("immich: unexpected answer: %v", err)
	}
	return nil
}

// Me returns the name of the key's owner; it checks address and key.
func (c *Client) Me(ctx context.Context) (string, error) {
	var me struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := c.json(ctx, http.MethodGet, "/users/me", nil, nil, &me); err != nil {
		return "", err
	}
	return me.Name, nil
}

// Version returns the server's version; it needs no key.
func (c *Client) Version(ctx context.Context) (string, error) {
	var v struct{ Major, Minor, Patch int }
	if err := c.json(ctx, http.MethodGet, "/server/version", nil, nil, &v); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch), nil
}

// Query narrows a search. From and To bound when photos were taken; Text
// searches by what is in them (Immich's smart search); PersonIDs keeps
// photos of one of these people.
type Query struct {
	From, To  time.Time
	Text      string
	PersonIDs []string
	Size      int
}

type searchResponse struct {
	Assets struct {
		Items []assetDTO `json:"items"`
	} `json:"assets"`
}

// Search finds images. The fields used are the ones Immich has had since
// 1.1xx; 3.2 marks them deprecated in favour of a filter object but still
// takes them, and the old servers know nothing else.
func (c *Client) Search(ctx context.Context, q Query) ([]Asset, error) {
	body := map[string]any{"type": "IMAGE", "size": max(1, min(q.Size, 200))}
	if !q.From.IsZero() {
		body["takenAfter"] = q.From.UTC().Format(time.RFC3339)
	}
	if !q.To.IsZero() {
		body["takenBefore"] = q.To.UTC().Format(time.RFC3339)
	}
	path := "/search/metadata"
	if q.Text != "" {
		path = "/search/smart"
		body["query"] = q.Text
	}
	if len(q.PersonIDs) > 0 {
		body["personIds"] = q.PersonIDs
	}
	var res searchResponse
	if err := c.json(ctx, http.MethodPost, path, nil, body, &res); err != nil {
		return nil, err
	}
	out := make([]Asset, 0, len(res.Assets.Items))
	for _, a := range res.Assets.Items {
		out = append(out, a.asset())
	}
	return out, nil
}

// Person is someone Immich's face recognition named.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// People returns the people named exactly name, ignoring case; Immich's
// own search also matches the start of other names.
func (c *Client) People(ctx context.Context, name string) ([]Person, error) {
	var list []Person
	if err := c.json(ctx, http.MethodGet, "/search/person", url.Values{"name": {name}}, nil, &list); err != nil {
		return nil, err
	}
	out := []Person{}
	for _, p := range list {
		if strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(name)) {
			out = append(out, p)
		}
	}
	return out, nil
}

// Asset returns one photo, or ErrNotFound if the key may not see it.
func (c *Client) Asset(ctx context.Context, id string) (Asset, error) {
	var a assetDTO
	if err := c.json(ctx, http.MethodGet, "/assets/"+url.PathEscape(id), nil, nil, &a); err != nil {
		return Asset{}, err
	}
	return a.asset(), nil
}

// Thumbnail opens a photo's image: size "thumbnail" (small) or "preview"
// (screen sized). The caller closes it.
func (c *Client) Thumbnail(ctx context.Context, id, size string) (io.ReadCloser, string, error) {
	res, err := c.request(ctx, http.MethodGet, "/assets/"+url.PathEscape(id)+"/thumbnail",
		url.Values{"size": {size}}, nil)
	if err != nil {
		return nil, "", err
	}
	return res.Body, res.Header.Get("Content-Type"), nil
}

// AddNote appends note to a photo's description unless it is there
// already, keeping what the owner wrote. It reports whether it changed it.
func (c *Client) AddNote(ctx context.Context, id, note string) (bool, error) {
	var a assetDTO
	if err := c.json(ctx, http.MethodGet, "/assets/"+url.PathEscape(id), nil, nil, &a); err != nil {
		return false, err
	}
	desc := ""
	if a.ExifInfo != nil && a.ExifInfo.Description != nil {
		desc = strings.TrimSpace(*a.ExifInfo.Description)
	}
	if strings.Contains(desc, note) {
		return false, nil
	}
	if desc != "" {
		desc += "\n\n"
	}
	body := map[string]any{"description": desc + note}
	err := c.json(ctx, http.MethodPatch, "/assets/"+url.PathEscape(id), nil, body, nil)
	if err != nil && !errors.Is(err, ErrKey) && !errors.Is(err, ErrUnreachable) {
		// Immich before 2.0 updated assets with PUT.
		err = c.json(ctx, http.MethodPut, "/assets/"+url.PathEscape(id), nil, body, nil)
	}
	return err == nil, err
}
