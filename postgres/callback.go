package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/audryus/callmeback"
)

var _ callmeback.CallbackService = (*CallbackService)(nil)

// CallbackService stores the requests the endpoints received.
type CallbackService struct {
	db *DB

	// Keep is how many callbacks an endpoint keeps, the newest
	// (Limits.CallbacksPerEndpoint), MaxCallbacksPerEndpoint by default.
	Keep int
}

// NewCallbackService returns a CallbackService on db.
func NewCallbackService(db *DB) *CallbackService {
	return &CallbackService{db: db, Keep: callmeback.MaxCallbacksPerEndpoint}
}

// CreateCallback stores c with a new UUIDv7 ID, records its arrival on the
// endpoint, queues a delivery to each of its forwards (the outbox), and
// deletes the
// endpoint's callbacks beyond the newest Keep, all in
// one transaction. An endpoint deleted
// meanwhile is ErrEndpointNotFound.
func (s *CallbackService) CreateCallback(ctx context.Context, c *callmeback.Callback) error {
	c.ID = uuid.NewV7().String()
	headers, err := json.Marshal(c.Headers)
	if err != nil {
		return fmt.Errorf("marshal headers: %w", err)
	}
	return NewTxManager(s.db).Within(ctx, func(ctx context.Context) error {
		q := New(s.db.Acquire(ctx))
		err := q.InsertCallback(ctx, InsertCallbackParams{
			ID:          c.ID,
			EndpointID:  c.EndpointID,
			Method:      c.Method,
			Path:        c.Path,
			Query:       c.Query,
			Headers:     headers,
			Body:        c.Body,
			ContentType: c.ContentType,
			RemoteAddr:  c.RemoteAddr,
			ReceivedAt:  c.ReceivedAt,
		})
		if isForeignKeyViolation(err) {
			return callmeback.ErrEndpointNotFound
		} else if err != nil {
			return err
		}
		if err := q.TouchEndpoint(ctx, TouchEndpointParams{ID: c.EndpointID, LastCallbackAt: &c.ReceivedAt}); err != nil {
			return err
		}
		return q.TrimCallbacks(ctx, TrimCallbacksParams{EndpointID: c.EndpointID, Keep: int32(s.Keep)})
	})
}

// FindCallbacks returns an endpoint's callbacks, newest first, at most
// f.Limit (MaxCallbacksPage when 0 or larger); with f.After, only those
// that arrived after it.
func (s *CallbackService) FindCallbacks(ctx context.Context, f callmeback.CallbackFilter) ([]*callmeback.CallbackSummary, error) {
	limit := f.Limit
	if limit <= 0 || limit > callmeback.MaxCallbacksPage {
		limit = callmeback.MaxCallbacksPage
	}
	var after *string
	if f.After != "" {
		after = &f.After
	}
	rows, err := New(s.db.Acquire(ctx)).ListCallbacks(ctx, ListCallbacksParams{
		EndpointID: f.EndpointID,
		After:      after,
		MaxRows:    int32(limit),
	})
	if err != nil {
		return nil, err
	}
	summaries := make([]*callmeback.CallbackSummary, len(rows))
	for i, row := range rows {
		summaries[i] = &callmeback.CallbackSummary{
			ID:          row.ID,
			Method:      row.Method,
			Path:        row.Path,
			Query:       row.Query,
			ContentType: row.ContentType,
			Size:        row.Size,
			ReceivedAt:  row.ReceivedAt,
		}
	}
	return summaries, nil
}

// FindCallback returns the callback id of an endpoint, or
// ErrCallbackNotFound.
func (s *CallbackService) FindCallback(ctx context.Context, endpointID, id string) (*callmeback.Callback, error) {
	row, err := New(s.db.Acquire(ctx)).GetCallback(ctx, GetCallbackParams{EndpointID: endpointID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, callmeback.ErrCallbackNotFound
	} else if err != nil {
		return nil, err
	}
	var headers map[string][]string
	if err := json.Unmarshal(row.Headers, &headers); err != nil {
		return nil, fmt.Errorf("unmarshal headers: %w", err)
	}
	return &callmeback.Callback{
		ID:          row.ID,
		EndpointID:  row.EndpointID,
		Method:      row.Method,
		Path:        row.Path,
		Query:       row.Query,
		Headers:     headers,
		Body:        row.Body,
		ContentType: row.ContentType,
		RemoteAddr:  row.RemoteAddr,
		ReceivedAt:  row.ReceivedAt,
	}, nil
}

// DeleteCallbacks deletes every callback of an endpoint.
func (s *CallbackService) DeleteCallbacks(ctx context.Context, endpointID string) error {
	return New(s.db.Acquire(ctx)).DeleteCallbacks(ctx, endpointID)
}

// DeleteCallbacksBefore deletes the callbacks that arrived before before,
// and returns how many.
func (s *CallbackService) DeleteCallbacksBefore(ctx context.Context, before time.Time) (int64, error) {
	return New(s.db.Acquire(ctx)).DeleteCallbacksBefore(ctx, before)
}
