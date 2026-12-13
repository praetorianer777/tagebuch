package store

import (
	"errors"
	"fmt"
)

// Errors the API maps to HTTP status codes.
var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid")
	ErrConflict = errors.New("conflict")
	// ErrUpstream: a service the request needed, such as GoTree, failed.
	ErrUpstream = errors.New("upstream service failed")
)

// Error is an error with a stable, machine-readable code, so that clients
// can show it in their own language. It wraps its Kind (ErrInvalid,
// ErrConflict, ErrNotFound or ErrUpstream), so errors.Is keeps working.
type Error struct {
	Kind error
	// Code identifies the error, e.g. "username_taken".
	Code string
	// Message is the English text.
	Message string
	// Params holds the values the message refers to, e.g. the username.
	Params map[string]any
}

// NewError returns an *Error of the given kind.
func NewError(kind error, code, message string, params map[string]any) *Error {
	return &Error{Kind: kind, Code: code, Message: message, Params: params}
}

func (e *Error) Error() string { return e.Kind.Error() + ": " + e.Message }

func (e *Error) Unwrap() error { return e.Kind }

func invalid(code string, params map[string]any, format string, args ...any) error {
	return NewError(ErrInvalid, code, fmt.Sprintf(format, args...), params)
}

func conflict(code string, params map[string]any, format string, args ...any) error {
	return NewError(ErrConflict, code, fmt.Sprintf(format, args...), params)
}
