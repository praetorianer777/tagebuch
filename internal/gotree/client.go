package gotree

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Errors a Client returns for GoTree's answers; StatusError wraps the
// fitting one, so errors.Is works on it.
var (
	// ErrNotFound: GoTree has no such person, story or medium.
	ErrNotFound = errors.New("not found in GoTree")
	// ErrUnauthorized: the token is unknown, expired or revoked.
	ErrUnauthorized = errors.New("GoTree refused the token")
	// ErrForbidden: the token may not do this, e.g. a read token writing,
	// or a token without a scope the request needs (see
	// StatusError.MissingScopes).
	ErrForbidden = errors.New("the GoTree token may not do this")
	// ErrTooLarge: the upload is over GoTree's limit.
	ErrTooLarge = errors.New("too large for GoTree")
	// ErrRejected: GoTree did not accept the input (400, 422).
	ErrRejected = errors.New("GoTree rejected the input")
	// ErrUnreachable: no answer from GoTree at all.
	ErrUnreachable = errors.New("GoTree cannot be reached")
)

// StatusError is a GoTree answer outside 2xx.
type StatusError struct {
	Status int
	// Message is GoTree's "error" text, or the status text.
	Message string
	// MissingScopes is what GoTree says a token lacks for a 403: scopes
	// such as "tree:read", and "private". Empty before GoTree 0.4, and for
	// a refusal that is not about scopes.
	MissingScopes []string
	kind          error
}

func (e *StatusError) Error() string { return fmt.Sprintf("GoTree: %d %s", e.Status, e.Message) }

func (e *StatusError) Unwrap() error { return e.kind }

// StoryRef is GoTree's answer to a stored story.
type StoryRef struct {
	ID         int64  `json:"id"`
	ExternalID string `json:"externalId"`
	UpdatedAt  string `json:"updatedAt"`
	Links      []Link `json:"links"`
}

// Client is what the bridge needs from GoTree, acting with an API token
// bound to one tree (docs/gotree-bridge.md, "API contract").
type Client interface {
	// SearchPersons finds people by name, as GoTree's person search does.
	SearchPersons(ctx context.Context, query string, limit int) ([]PersonRef, error)
	// Person returns one person, to check that a linked account owner
	// still exists.
	Person(ctx context.Context, id int64) (PersonRef, error)
	// Relatives lists the people up to up generations above and down
	// below a person, with the person's siblings, for mentions that have
	// a relation but no name ("Opa").
	Relatives(ctx context.Context, id int64, up, down int) ([]PersonRef, error)
	// Relationship says what person b is to person a.
	Relationship(ctx context.Context, a, b int64) (Relationship, error)
	// Story returns the story with this external id, or ErrNotFound.
	Story(ctx context.Context, externalID string) (StoryRef, error)
	// PutStory creates the story with s.ExternalID or replaces it.
	PutStory(ctx context.Context, s Story) (StoryRef, error)
	// UploadRecording stores an audio file and links it to the story.
	// GoTree keeps one copy per file content, so sending it again returns
	// the same media id.
	UploadRecording(ctx context.Context, storyID int64, filename string, audio io.Reader) (mediaID int64, err error)
	// UpdateRecording sets the title, date and transcript of a recording.
	UpdateRecording(ctx context.Context, mediaID int64, r Recording) error
}
