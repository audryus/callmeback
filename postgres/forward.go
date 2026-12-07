package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/audryus/callmeback"
)

var (
	_ callmeback.ForwardService  = (*ForwardService)(nil)
	_ callmeback.DeliveryService = (*ForwardService)(nil)
)

// ForwardService stores the forwards, with their fixed headers encrypted,
// and is the outbox of their deliveries.
type ForwardService struct {
	db     *DB
	sealer *callmeback.Sealer
	logger *slog.Logger

	// MaxPerUser is how many live forwards a user may have
	// (Limits.ForwardsPerUser), MaxForwardsPerUser by default.
	MaxPerUser int

	// KeepAttempts is how many attempts a delivery keeps, the last
	// (Limits.DeliveryAttempts), MaxDeliveryAttempts by default.
	KeepAttempts int
}

// forwardKeyInfo derives the headers' key from the session key, so each
// key encrypts one kind of data. Changing the session key makes every
// forward's headers unreadable: their deliveries then fail.
const forwardKeyInfo = "callmeback forward headers v1"

// NewForwardService returns a ForwardService whose headers are encrypted
// with a key derived from sessionKey, 32 bytes (AES-256-GCM).
func NewForwardService(db *DB, sessionKey []byte, logger *slog.Logger) (*ForwardService, error) {
	if len(sessionKey) != 32 {
		return nil, fmt.Errorf("session key is %d bytes, want 32", len(sessionKey))
	}
	key, err := callmeback.DeriveKey(sessionKey, forwardKeyInfo)
	if err != nil {
		return nil, err
	}
	sealer, err := callmeback.NewSealer(key)
	if err != nil {
		return nil, err
	}
	return &ForwardService{
		db: db, sealer: sealer, logger: logger.With("component", "forward_service"),
		MaxPerUser: callmeback.MaxForwardsPerUser, KeepAttempts: callmeback.MaxDeliveryAttempts,
	}, nil
}

// sealHeaders encrypts headers bound to the forward's ID, so sealed headers
// copied to another forward don't open.
func (s *ForwardService) sealHeaders(forwardID string, headers []callmeback.Header) ([]byte, error) {
	plain, err := json.Marshal(headers)
	if err != nil {
		return nil, err
	}
	return s.sealer.Seal(plain, forwardID), nil
}

// openHeaders decrypts what sealHeaders returned.
func (s *ForwardService) openHeaders(forwardID string, sealed []byte) ([]callmeback.Header, error) {
	plain, err := s.sealer.Open(sealed, forwardID)
	if err != nil {
		return nil, fmt.Errorf("forward headers: %w", err)
	}
	var headers []callmeback.Header
	if err := json.Unmarshal(plain, &headers); err != nil {
		return nil, fmt.Errorf("forward headers: %w", err)
	}
	return headers, nil
}

// CreateForward stores f under the user's forward lock, so concurrent
// creates can't pass MaxPerUser.
func (s *ForwardService) CreateForward(ctx context.Context, f *callmeback.Forward) error {
	err := NewTxManager(s.db).Within(ctx, func(ctx context.Context) error {
		q := New(s.db.Acquire(ctx))
		if err := q.LockUserForwards(ctx, f.UserID); err != nil {
			return err
		}
		n, err := q.CountForwardsByUser(ctx, f.UserID)
		if err != nil {
			return err
		}
		if n >= int64(s.MaxPerUser) {
			return callmeback.ErrForwardLimit
		}
		f.ID = uuid.NewV4().String()
		sealed, err := s.sealHeaders(f.ID, f.Headers)
		if err != nil {
			return err
		}
		f.CreatedAt, err = q.CreateForward(ctx, CreateForwardParams{
			ID:                f.ID,
			UserID:            f.UserID,
			Name:              f.Name,
			Url:               f.URL,
			IdempotencyHeader: f.IdempotencyHeader,
			Headers:           sealed,
			ViaBrowser:        f.ViaBrowser,
		})
		return err
	})
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "forward created",
		slog.String("forward_id", f.ID), slog.String("user_id", f.UserID))
	return nil
}

// ReceiveCallback queues a request received at the callback's URL for
// delivery to it, with a copy of the request. Its ID is the delivery's
// (UUIDv7) and goes out as the idempotency key. A deleted or unknown
// callback is ErrForwardNotFound: its URL stops working, while what it
// already queued still drains.
func (s *ForwardService) ReceiveCallback(ctx context.Context, id string, c *callmeback.Callback) error {
	c.ID = uuid.NewV7().String()
	headers, err := json.Marshal(c.Headers)
	if err != nil {
		return fmt.Errorf("marshal headers: %w", err)
	}
	_, err = New(s.db.Acquire(ctx)).CreateDelivery(ctx, CreateDeliveryParams{
		ID:         c.ID,
		ForwardID:  id,
		Method:     c.Method,
		Path:       c.Path,
		Query:      c.Query,
		Headers:    headers,
		Body:       c.Body,
		ReceivedAt: c.ReceivedAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return callmeback.ErrForwardNotFound
	}
	return err
}

// FindForwardsByUser returns the user's forwards, newest first.
func (s *ForwardService) FindForwardsByUser(ctx context.Context, userID string) ([]*callmeback.Forward, error) {
	rows, err := New(s.db.Acquire(ctx)).ListForwardsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	forwards := make([]*callmeback.Forward, len(rows))
	for i, row := range rows {
		if forwards[i], err = s.forward(row); err != nil {
			return nil, err
		}
	}
	return forwards, nil
}

// FindForward returns one of the user's forwards, or ErrForwardNotFound.
func (s *ForwardService) FindForward(ctx context.Context, id, userID string) (*callmeback.Forward, error) {
	row, err := New(s.db.Acquire(ctx)).GetForward(ctx, GetForwardParams{ID: id, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, callmeback.ErrForwardNotFound
	} else if err != nil {
		return nil, err
	}
	return s.forward(row)
}

func (s *ForwardService) forward(row CallmebackForward) (*callmeback.Forward, error) {
	headers, err := s.openHeaders(row.ID, row.Headers)
	if err != nil {
		return nil, err
	}
	return &callmeback.Forward{
		ID:                row.ID,
		UserID:            row.UserID,
		Name:              row.Name,
		URL:               row.Url,
		IdempotencyHeader: row.IdempotencyHeader,
		Headers:           headers,
		CreatedAt:         row.CreatedAt,
		DeletedAt:         row.DeletedAt,
		ViaBrowser:        row.ViaBrowser,
	}, nil
}

// DeleteForward soft-deletes one of the user's forwards: nothing new is
// queued for it, what is queued is still sent, and its history stays
// readable until the outbox is empty or DeletedForwardRetention passes.
func (s *ForwardService) DeleteForward(ctx context.Context, id, userID string) error {
	n, err := New(s.db.Acquire(ctx)).DeleteForward(ctx, DeleteForwardParams{ID: id, UserID: userID})
	if err != nil {
		return err
	}
	if n == 0 {
		return callmeback.ErrForwardNotFound
	}
	return nil
}

// FindDeliveries returns a forward's deliveries, newest first, each with
// its attempts, in two queries.
func (s *ForwardService) FindDeliveries(ctx context.Context, forwardID string) ([]*callmeback.Delivery, error) {
	q := New(s.db.Acquire(ctx))
	rows, err := q.ListDeliveries(ctx, forwardID)
	if err != nil {
		return nil, err
	}
	attempts, err := q.ListAttemptsByForward(ctx, forwardID)
	if err != nil {
		return nil, err
	}
	deliveries := make([]*callmeback.Delivery, len(rows))
	byID := make(map[string]*callmeback.Delivery, len(rows))
	for i, row := range rows {
		deliveries[i] = &callmeback.Delivery{
			ID:         row.ID,
			ForwardID:  row.ForwardID,
			CallbackID: row.CallbackID,
			Method:     row.Method,
			Path:       row.Path,
			ReceivedAt: row.ReceivedAt,
			Status:     row.Status,
			CreatedAt:  row.CreatedAt,
			FinishedAt: row.FinishedAt,
		}
		byID[row.ID] = deliveries[i]
	}
	for _, a := range attempts {
		d := byID[a.DeliveryID]
		if d == nil {
			continue // queued after ListDeliveries read
		}
		var status int
		if a.StatusCode != nil {
			status = int(*a.StatusCode)
		}
		d.Attempts = append(d.Attempts, callmeback.Attempt{
			DeliveryID:   a.DeliveryID,
			StartedAt:    a.StartedAt,
			Duration:     time.Duration(a.DurationMs) * time.Millisecond,
			StatusCode:   status,
			Error:        a.Error,
			ResponseBody: a.ResponseBody,
		})
	}
	return deliveries, nil
}

// ClaimDeliveries holds up to n pending deliveries for lease, at most
// perForward in flight per forward, and reads what they send. Claims are
// serialized (LockClaims), so the per-forward limit holds across workers. A delivery whose headers don't open (the session key changed)
// fails at once: it can never be sent as the user configured it.
func (s *ForwardService) ClaimDeliveries(ctx context.Context, n, perForward int, lease time.Duration) ([]*callmeback.DeliveryJob, error) {
	var rows []ClaimDeliveriesRow
	err := NewTxManager(s.db).Within(ctx, func(ctx context.Context) error {
		q := New(s.db.Acquire(ctx))
		if err := q.LockClaims(ctx); err != nil {
			return err
		}
		var err error
		rows, err = q.ClaimDeliveries(ctx, ClaimDeliveriesParams{
			LeaseSeconds: int32(lease / time.Second),
			PerForward:   int32(perForward),
			MaxRows:      int32(n),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.jobs(ctx, rows)
}

// jobs reads what claimed deliveries send. A delivery whose headers don't
// open fails at once.
func (s *ForwardService) jobs(ctx context.Context, rows []ClaimDeliveriesRow) ([]*callmeback.DeliveryJob, error) {
	jobs := make([]*callmeback.DeliveryJob, 0, len(rows))
	for _, row := range rows {
		headers, err := s.openHeaders(row.ForwardID, row.ForwardHeaders)
		if err != nil {
			s.logger.ErrorContext(ctx, "cannot open forward headers", slog.String("forward_id", row.ForwardID), slog.Any("error", err))
			if err := s.FinishDelivery(ctx, row.ID, false); err != nil {
				return nil, err
			}
			continue
		}
		var callbackHeaders map[string][]string
		if err := json.Unmarshal(row.Headers, &callbackHeaders); err != nil {
			return nil, fmt.Errorf("unmarshal headers: %w", err)
		}
		jobs = append(jobs, &callmeback.DeliveryJob{
			DeliveryID:        row.ID,
			URL:               row.Url,
			IdempotencyHeader: row.IdempotencyHeader,
			Headers:           headers,
			Callback: &callmeback.Callback{
				ID:         row.CallbackID,
				Method:     row.Method,
				Path:       row.Path,
				Query:      row.Query,
				Headers:    callbackHeaders,
				Body:       row.Body,
				ReceivedAt: row.ReceivedAt,
			},
		})
	}
	return jobs, nil
}

// browserRetryBase is the wait before a browser retries a delivery,
// doubled after each failed attempt: 1 s, 2 s, like the worker's.
const browserRetryBase = time.Second

// ClaimBrowserDeliveries holds up to n pending deliveries of the user's
// via_browser forwards for lease and reads what they send.
func (s *ForwardService) ClaimBrowserDeliveries(ctx context.Context, userID string, n int, lease time.Duration) ([]*callmeback.DeliveryJob, error) {
	rows, err := New(s.db.Acquire(ctx)).ClaimBrowserDeliveries(ctx, ClaimBrowserDeliveriesParams{
		LeaseSeconds: int32(lease / time.Second),
		UserID:       userID,
		MaxRows:      int32(n),
	})
	if err != nil {
		return nil, err
	}
	claimed := make([]ClaimDeliveriesRow, len(rows))
	for i, row := range rows {
		claimed[i] = ClaimDeliveriesRow(row)
	}
	return s.jobs(ctx, claimed)
}

// RecordBrowserAttempt stores a browser's attempt, then finishes the
// delivery or holds it back for a backoff, all under the delivery's row
// lock, so two reports can't both count as the last attempt.
func (s *ForwardService) RecordBrowserAttempt(ctx context.Context, userID string, a *callmeback.Attempt) (string, error) {
	var status string
	err := NewTxManager(s.db).Within(ctx, func(ctx context.Context) error {
		q := New(s.db.Acquire(ctx))
		row, err := q.LockBrowserDelivery(ctx, LockBrowserDeliveryParams{ID: a.DeliveryID, UserID: userID})
		if errors.Is(err, pgx.ErrNoRows) {
			return callmeback.ErrDeliveryNotFound
		} else if err != nil {
			return err
		}
		if err := s.insertAttempt(ctx, q, a); err != nil {
			return err
		}
		attempts := int(row.Attempts) + 1
		status = callmeback.AttemptOutcome(a.StatusCode, attempts, s.KeepAttempts)
		if status == callmeback.DeliveryPending {
			wait := browserRetryBase << (attempts - 1)
			return q.HoldDelivery(ctx, HoldDeliveryParams{ID: a.DeliveryID, Seconds: int32(wait / time.Second)})
		}
		return q.FinishDelivery(ctx, FinishDeliveryParams{ID: a.DeliveryID, Status: status})
	})
	return status, err
}

// RecordAttempt stores a and deletes the delivery's attempts beyond the
// newest KeepAttempts, in one transaction. A delivery deleted
// meanwhile (its callback trimmed, its forward deleted) is not an error.
func (s *ForwardService) RecordAttempt(ctx context.Context, a *callmeback.Attempt) error {
	return NewTxManager(s.db).Within(ctx, func(ctx context.Context) error {
		return s.insertAttempt(ctx, New(s.db.Acquire(ctx)), a)
	})
}

// insertAttempt stores a and trims the delivery's attempts with q, in the
// caller's transaction.
func (s *ForwardService) insertAttempt(ctx context.Context, q *Queries, a *callmeback.Attempt) error {
	var status *int32
	if a.StatusCode != 0 {
		code := int32(a.StatusCode)
		status = &code
	}
	body := a.ResponseBody
	if body == nil {
		body = []byte{} // pgx sends nil as NULL
	}
	err := q.InsertAttempt(ctx, InsertAttemptParams{
		ID:           uuid.NewV7().String(),
		DeliveryID:   a.DeliveryID,
		StartedAt:    a.StartedAt,
		DurationMs:   int32(a.Duration / time.Millisecond),
		StatusCode:   status,
		Error:        a.Error,
		ResponseBody: body,
	})
	if isForeignKeyViolation(err) {
		return nil
	} else if err != nil {
		return err
	}
	return q.TrimAttempts(ctx, TrimAttemptsParams{DeliveryID: a.DeliveryID, Keep: int32(s.KeepAttempts)})
}

// FinishDelivery marks the delivery delivered or failed.
func (s *ForwardService) FinishDelivery(ctx context.Context, id string, delivered bool) error {
	status := callmeback.DeliveryFailed
	if delivered {
		status = callmeback.DeliveryDelivered
	}
	return New(s.db.Acquire(ctx)).FinishDelivery(ctx, FinishDeliveryParams{ID: id, Status: status})
}

// DeleteDeliveriesBefore deletes the deliveries queued before before, with
// their attempts, and returns how many.
func (s *ForwardService) DeleteDeliveriesBefore(ctx context.Context, before time.Time) (int64, error) {
	return New(s.db.Acquire(ctx)).DeleteDeliveriesBefore(ctx, before)
}

// DeleteSpentForwards deletes the soft-deleted forwards that have nothing
// left to send or were deleted before before, with their deliveries and
// attempts, and returns how many.
func (s *ForwardService) DeleteSpentForwards(ctx context.Context, before time.Time) (int64, error) {
	return New(s.db.Acquire(ctx)).DeleteSpentForwards(ctx, before)
}
