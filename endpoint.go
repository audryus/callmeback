package callmeback

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxEndpointName is the longest endpoint name, in characters.
const MaxEndpointName = 60

// Endpoint is a URL that captures callbacks: PublicURL + "/c/" + ID. Its ID
// is a random UUID (v4), so nobody can guess it; it is the only thing that
// protects who may send to it. Only its owner reads what arrived.
type Endpoint struct {
	ID        string
	UserID    string
	Name      string // optional label, "" when unnamed
	CreatedAt time.Time

	// Read with the endpoint, not stored on it.
	CallbackCount  int64
	LastCallbackAt *time.Time
}

// ValidateEndpointName trims name and checks its length: empty is allowed
// (unnamed), at most MaxEndpointName characters.
func ValidateEndpointName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxEndpointName {
		return "", ErrInvalidRequest
	}
	return name, nil
}

// EndpointService stores the endpoints.
type EndpointService interface {
	// CreateEndpoint stores e, setting its ID and CreatedAt.
	CreateEndpoint(ctx context.Context, e *Endpoint) error

	// FindEndpoint returns the endpoint id, or ErrEndpointNotFound. It does
	// not check the owner: callers compare UserID.
	FindEndpoint(ctx context.Context, id string) (*Endpoint, error)

	// FindEndpointsByUser returns the user's endpoints, newest first.
	FindEndpointsByUser(ctx context.Context, userID string) ([]*Endpoint, error)

	// DeleteEndpoint deletes the endpoint id of userID and its callbacks.
	// Returns ErrEndpointNotFound if the user has no such endpoint.
	DeleteEndpoint(ctx context.Context, id, userID string) error
}
