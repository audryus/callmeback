package callmeback

import (
	"context"
	"time"
)

// Limits on what an endpoint keeps. They are product rules: change them here.
const (
	// MaxCallbackBody is the largest body captured; larger requests are
	// refused with 413 before they are read.
	MaxCallbackBody = 1 << 20 // 1 MiB

	// MaxCallbacksPerEndpoint is how many callbacks an endpoint keeps;
	// storing a new one deletes the oldest beyond it.
	MaxCallbacksPerEndpoint = 10

	// MaxCallbacksPage is the most callbacks one list call returns.
	MaxCallbacksPage = 100

	// MessageRetention is how long a callback is kept: older ones are
	// deleted by a periodic cleanup, whatever MaxCallbacksPerEndpoint.
	MessageRetention = 2 * time.Hour

	// CapturesPerMinute is how many requests one endpoint or callback URL
	// accepts a minute, whoever sends.
	CapturesPerMinute = 120
)

// Callback is one HTTP request received by an endpoint, stored as it arrived.
type Callback struct {
	ID         string // UUIDv7: sorts by arrival
	EndpointID string

	Method string
	// Path is what followed /c/{id}, "" when nothing did; Query is the raw
	// query string, without "?".
	Path        string
	Query       string
	Headers     map[string][]string
	Body        []byte
	ContentType string
	RemoteAddr  string
	ReceivedAt  time.Time
}

// CallbackFilter selects an endpoint's callbacks, newest first.
type CallbackFilter struct {
	EndpointID string
	// After, when set, returns only callbacks newer than this callback ID,
	// for polling.
	After string
	Limit int
}

// CallbackService stores the callbacks.
type CallbackService interface {
	// CreateCallback stores c, setting its ID, queues its delivery to each
	// forward of the endpoint, and deletes the endpoint's oldest callbacks
	// beyond MaxCallbacksPerEndpoint.
	CreateCallback(ctx context.Context, c *Callback) error

	// FindCallbacks returns the callbacks the filter selects, as summaries:
	// no headers or body.
	FindCallbacks(ctx context.Context, f CallbackFilter) ([]*CallbackSummary, error)

	// FindCallback returns the callback id of endpointID, with headers and
	// body, or ErrCallbackNotFound.
	FindCallback(ctx context.Context, endpointID, id string) (*Callback, error)

	// DeleteCallbacks deletes every callback of endpointID.
	DeleteCallbacks(ctx context.Context, endpointID string) error

	// DeleteCallbacksBefore deletes the callbacks that arrived before
	// before, and returns how many.
	DeleteCallbacksBefore(ctx context.Context, before time.Time) (int64, error)
}

// CallbackSummary is a Callback in a list: no headers or body.
type CallbackSummary struct {
	ID          string
	Method      string
	Path        string
	Query       string
	ContentType string
	Size        int64
	ReceivedAt  time.Time
}
