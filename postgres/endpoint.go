package postgres

import (
	"context"
	"errors"
	"log/slog"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/audryus/callmeback"
)

var _ callmeback.EndpointService = (*EndpointService)(nil)

// EndpointService stores the endpoints.
type EndpointService struct {
	db     *DB
	logger *slog.Logger

	// MaxPerUser is how many endpoints a user may have
	// (Limits.EndpointsPerUser), MaxEndpointsPerUser by default.
	MaxPerUser int
}

// NewEndpointService returns an EndpointService on db.
func NewEndpointService(db *DB, logger *slog.Logger) *EndpointService {
	return &EndpointService{db: db, logger: logger.With("component", "endpoint_service"), MaxPerUser: callmeback.MaxEndpointsPerUser}
}

// CreateEndpoint stores e with a new random ID: a UUIDv4, as the ID is the
// only secret of its URL. It refuses one past MaxPerUser.
func (s *EndpointService) CreateEndpoint(ctx context.Context, e *callmeback.Endpoint) error {
	err := NewTxManager(s.db).Within(ctx, func(ctx context.Context) error {
		q := New(s.db.Acquire(ctx))
		if err := q.LockUserEndpoints(ctx, e.UserID); err != nil {
			return err
		}
		n, err := q.CountEndpointsByUser(ctx, e.UserID)
		if err != nil {
			return err
		}
		if n >= int64(s.MaxPerUser) {
			return callmeback.ErrEndpointLimit
		}
		e.ID = uuid.NewV4().String()
		e.CreatedAt, err = q.CreateEndpoint(ctx, CreateEndpointParams{ID: e.ID, UserID: e.UserID, Name: e.Name})
		return err
	})
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "endpoint created",
		slog.String("endpoint_id", e.ID), slog.String("user_id", e.UserID))
	return nil
}

// FindEndpoint returns the endpoint id, whoever owns it.
func (s *EndpointService) FindEndpoint(ctx context.Context, id string) (*callmeback.Endpoint, error) {
	row, err := New(s.db.Acquire(ctx)).GetEndpoint(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, callmeback.ErrEndpointNotFound
	} else if err != nil {
		return nil, err
	}
	return endpointFromRow(ListEndpointsByUserRow(row)), nil
}

// FindEndpointsByUser returns userID's endpoints, newest first.
func (s *EndpointService) FindEndpointsByUser(ctx context.Context, userID string) ([]*callmeback.Endpoint, error) {
	rows, err := New(s.db.Acquire(ctx)).ListEndpointsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	endpoints := make([]*callmeback.Endpoint, len(rows))
	for i, row := range rows {
		endpoints[i] = endpointFromRow(row)
	}
	return endpoints, nil
}

// DeleteEndpoint deletes userID's endpoint id and its callbacks. Another
// user's endpoint is ErrEndpointNotFound, as if it didn't exist.
func (s *EndpointService) DeleteEndpoint(ctx context.Context, id, userID string) error {
	n, err := New(s.db.Acquire(ctx)).DeleteEndpoint(ctx, DeleteEndpointParams{ID: id, UserID: userID})
	if err != nil {
		return err
	}
	if n == 0 {
		return callmeback.ErrEndpointNotFound
	}
	s.logger.InfoContext(ctx, "endpoint deleted",
		slog.String("endpoint_id", id), slog.String("user_id", userID))
	return nil
}

// endpointFromRow returns the endpoint of a row; GetEndpoint rows convert to
// ListEndpointsByUserRow, having the same columns.
func endpointFromRow(row ListEndpointsByUserRow) *callmeback.Endpoint {
	return &callmeback.Endpoint{
		ID:             row.ID,
		UserID:         row.UserID,
		Name:           row.Name,
		CreatedAt:      row.CreatedAt,
		CallbackCount:  row.CallbackCount,
		LastCallbackAt: row.LastCallbackAt,
	}
}
