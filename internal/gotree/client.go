package gotree

import (
	"context"
	"errors"
	"io"
)

// ErrNotFound is returned by a Client when GoTree has no such person or
// story.
var ErrNotFound = errors.New("not found in GoTree")

// StoryRef is GoTree's answer to a stored story.
type StoryRef struct {
	ID         int64  `json:"id"`
	ExternalID string `json:"externalId"`
	UpdatedAt  string `json:"updatedAt"`
}

// Client is what the bridge needs from GoTree, acting with an API token
// bound to one tree (docs/gotree-bridge.md, "API contract").
type Client interface {
	// SearchPersons finds people by name, as GoTree's person search does.
	SearchPersons(ctx context.Context, query string) ([]PersonRef, error)
	// Person returns one person, to check that a linked account owner
	// still exists.
	Person(ctx context.Context, id int64) (PersonRef, error)
	// Relatives lists the people up to up generations above and down
	// below a person, with the person's siblings, for mentions that have
	// a relation but no name ("Opa").
	Relatives(ctx context.Context, id int64, up, down int) ([]PersonRef, error)
	// Relationship says what person b is to person a.
	Relationship(ctx context.Context, a, b int64) (Relationship, error)
	// PutStory creates the story with s.ExternalID or replaces it.
	PutStory(ctx context.Context, s Story) (StoryRef, error)
	// DeleteStory removes the story with this external id; a story that
	// does not exist is not an error.
	DeleteStory(ctx context.Context, externalID string) error
	// UploadRecording stores an audio file and links it to the story.
	// GoTree keeps one copy per file content, so sending it again returns
	// the same media id.
	UploadRecording(ctx context.Context, storyID int64, filename string, audio io.Reader) (mediaID int64, err error)
	// UpdateRecording sets the title, date and transcript of a recording.
	UpdateRecording(ctx context.Context, mediaID int64, r Recording) error
}
