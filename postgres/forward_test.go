package postgres

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/audryus/callmeback"
)

// testForwardURL is where test forwards point: a running dev server's
// worker may claim committed test deliveries, and its client refuses this
// address, so nothing leaves the machine.
const testForwardURL = "http://127.0.0.1:9/hooks"

func newForwardService(t testing.TB, db *DB, key string) *ForwardService {
	t.Helper()
	s, err := NewForwardService(db, []byte(key), discard())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func createTestForward(t testing.TB, s *ForwardService, e *callmeback.Endpoint) *callmeback.Forward {
	t.Helper()
	f := &callmeback.Forward{
		UserID:            e.UserID,
		EndpointID:        e.ID,
		Name:              "prod",
		URL:               testForwardURL,
		IdempotencyHeader: callmeback.DefaultIdempotencyHeader,
		Headers:           []callmeback.Header{{Name: "Authorization", Value: "Bearer top-secret"}},
	}
	if err := s.CreateForward(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	return f
}

// rolledBack runs fn in a transaction that is always rolled back, so a
// running worker never sees its rows.
func rolledBack(t *testing.T, db *DB, fn func(ctx context.Context, q *Queries)) {
	t.Helper()
	errRollback := errors.New("rollback")
	err := NewTxManager(db).Within(t.Context(), func(ctx context.Context) error {
		fn(ctx, New(db.Acquire(ctx)))
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
}

func TestForwardHeadersAreEncryptedAtRestAndReadBackIntact(t *testing.T) {
	db := openTestDB(t)
	s := newForwardService(t, db, testKey)
	f := createTestForward(t, s, testEndpoint(t, db))

	var stored []byte
	if err := db.pool.QueryRow(t.Context(), "SELECT headers FROM callmeback.forwards WHERE id = $1", f.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte("top-secret")) {
		t.Fatal("the header value is stored in clear")
	}
	got, err := s.FindForward(t.Context(), f.ID, f.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Headers) != 1 || got.Headers[0] != f.Headers[0] || got.IdempotencyHeader != "Idempotency-Key" {
		t.Errorf("forward = %+v", got)
	}
	if _, err := newForwardService(t, db, "another key, also 32 bytes long!").FindForward(t.Context(), f.ID, f.UserID); err == nil {
		t.Error("the headers opened under another key")
	}
}

func TestFreeUserGetsOneForwardEvenWhenCreatingAtOnce(t *testing.T) {
	db := openTestDB(t)
	s := newForwardService(t, db, testKey)
	e := testEndpoint(t, db)

	const tries = 4
	warmPool(t, db, tries)
	errs := make(chan error, tries)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range tries {
		wg.Go(func() {
			<-start
			errs <- s.CreateForward(t.Context(), &callmeback.Forward{UserID: e.UserID, EndpointID: e.ID, URL: testForwardURL, IdempotencyHeader: "Idempotency-Key"})
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	created := 0
	for err := range errs {
		switch {
		case err == nil:
			created++
		case !errors.Is(err, callmeback.ErrForwardLimit):
			t.Errorf("unexpected error: %v", err)
		}
	}
	if created != callmeback.MaxForwardsPerUser {
		t.Errorf("created %d forwards, want %d", created, callmeback.MaxForwardsPerUser)
	}
}

func TestForwardOnlyFromTheUsersOwnEndpoint(t *testing.T) {
	db := openTestDB(t)
	s := newForwardService(t, db, testKey)
	someoneElses := testEndpoint(t, db)

	err := s.CreateForward(t.Context(), &callmeback.Forward{UserID: newUser(t, db), EndpointID: someoneElses.ID, URL: testForwardURL})
	if !errors.Is(err, callmeback.ErrEndpointNotFound) {
		t.Fatalf("err = %v, want ErrEndpointNotFound", err)
	}
}

func TestCaptureQueuesADeliveryThatOutlivesTheCallback(t *testing.T) {
	db := openTestDB(t)
	forwards := newForwardService(t, db, testKey)
	callbacks := NewCallbackService(db)
	e := testEndpoint(t, db)
	f := createTestForward(t, forwards, e)

	cb := createTestCallback(t, callbacks, e.ID, time.Now())
	if err := callbacks.DeleteCallbacks(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}

	deliveries, err := forwards.FindDeliveries(t.Context(), f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(deliveries) != 1 {
		t.Fatalf("deliveries = %d, want 1", len(deliveries))
	}
	d := deliveries[0]
	if d.CallbackID != cb.ID || d.Method != "POST" || d.Path != "/orders" || d.Status != callmeback.DeliveryPending {
		t.Errorf("delivery = %+v", d)
	}
}

func TestClaimHoldsAtMostTwoInFlightPerForwardAndCarriesTheRequest(t *testing.T) {
	db := openTestDB(t)
	forwards := newForwardService(t, db, testKey)
	e := testEndpoint(t, db)

	rolledBack(t, db, func(ctx context.Context, q *Queries) {
		forwardID := uuid.NewV4().String()
		sealed, _ := forwards.sealHeaders(forwardID, []callmeback.Header{{Name: "X-Api-Key", Value: "k"}})
		if _, err := q.CreateForward(ctx, CreateForwardParams{ID: forwardID, UserID: e.UserID, EndpointID: e.ID, Url: testForwardURL, IdempotencyHeader: "X-Request-Id", Headers: sealed}); err != nil {
			t.Fatal(err)
		}
		var callbackIDs []string
		for range 5 {
			id := uuid.NewV7().String()
			callbackIDs = append(callbackIDs, id)
			if err := q.InsertCallback(ctx, InsertCallbackParams{ID: id, EndpointID: e.ID, Method: "PUT", Path: "/x", Query: "q=1", Headers: []byte(`{"X-Sig":["s"]}`), Body: []byte("body"), ReceivedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}

		claim := func() []ClaimDeliveriesRow {
			rows, err := q.ClaimDeliveries(ctx, ClaimDeliveriesParams{LeaseSeconds: 60, PerForward: 2, MaxRows: 100})
			if err != nil {
				t.Fatal(err)
			}
			var ours []ClaimDeliveriesRow
			for _, r := range rows {
				if r.ForwardID == forwardID {
					ours = append(ours, r)
				}
			}
			return ours
		}
		first := claim()
		if len(first) != 2 {
			t.Fatalf("first claim took %d of the forward's deliveries, want 2", len(first))
		}
		if r := first[0]; r.CallbackID != callbackIDs[0] || r.Method != "PUT" || r.Path != "/x" || r.Query != "q=1" ||
			string(r.Body) != "body" || r.IdempotencyHeader != "X-Request-Id" || r.Url != testForwardURL {
			t.Errorf("claimed = %+v, want the oldest callback's request", r)
		}
		if again := claim(); len(again) != 0 {
			t.Fatalf("claimed %d more while two are in flight", len(again))
		}
		if err := q.FinishDelivery(ctx, FinishDeliveryParams{ID: first[0].ID, Status: callmeback.DeliveryDelivered}); err != nil {
			t.Fatal(err)
		}
		if next := claim(); len(next) != 1 || next[0].CallbackID != callbackIDs[2] {
			t.Fatalf("after one finished, claimed %+v, want the third callback alone", next)
		}
	})
}

func TestDeliveryKeepsItsLastThreeAttempts(t *testing.T) {
	db := openTestDB(t)
	forwards := newForwardService(t, db, testKey)
	callbacks := NewCallbackService(db)
	e := testEndpoint(t, db)
	f := createTestForward(t, forwards, e)
	createTestCallback(t, callbacks, e.ID, time.Now())
	deliveries, _ := forwards.FindDeliveries(t.Context(), f.ID)
	id := deliveries[0].ID

	for code := 500; code < 505; code++ {
		if err := forwards.RecordAttempt(t.Context(), &callmeback.Attempt{DeliveryID: id, StartedAt: time.Now(), StatusCode: code}); err != nil {
			t.Fatal(err)
		}
	}
	if err := forwards.FinishDelivery(t.Context(), id, false); err != nil {
		t.Fatal(err)
	}

	deliveries, _ = forwards.FindDeliveries(t.Context(), f.ID)
	d := deliveries[0]
	var codes []int
	for _, a := range d.Attempts {
		codes = append(codes, a.StatusCode)
	}
	if len(codes) != 3 || codes[0] != 502 || codes[2] != 504 || d.Status != callmeback.DeliveryFailed || d.FinishedAt == nil {
		t.Errorf("status %s, attempts %v; want failed with [502 503 504]", d.Status, codes)
	}
}

func TestOldCallbacksAndDeliveriesAreDeletedByAge(t *testing.T) {
	db := openTestDB(t)
	forwards := newForwardService(t, db, testKey)
	callbacks := NewCallbackService(db)
	e := testEndpoint(t, db)
	f := createTestForward(t, forwards, e)
	old := createTestCallback(t, callbacks, e.ID, time.Now().Add(-3*time.Hour))
	fresh := createTestCallback(t, callbacks, e.ID, time.Now())
	if _, err := db.pool.Exec(t.Context(), "UPDATE callmeback.deliveries SET created_at = now() - interval '25 hours' WHERE callback_id = $1", old.ID); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	if _, err := callbacks.DeleteCallbacksBefore(t.Context(), now.Add(-callmeback.MessageRetention)); err != nil {
		t.Fatal(err)
	}
	if _, err := forwards.DeleteDeliveriesBefore(t.Context(), now.Add(-callmeback.DeliveryRetention)); err != nil {
		t.Fatal(err)
	}

	if _, err := callbacks.FindCallback(t.Context(), e.ID, old.ID); !errors.Is(err, callmeback.ErrCallbackNotFound) {
		t.Errorf("a 3-hour-old callback is still there: %v", err)
	}
	if _, err := callbacks.FindCallback(t.Context(), e.ID, fresh.ID); err != nil {
		t.Errorf("the new callback is gone: %v", err)
	}
	deliveries, _ := forwards.FindDeliveries(t.Context(), f.ID)
	if len(deliveries) != 1 || deliveries[0].CallbackID != fresh.ID {
		t.Errorf("deliveries = %+v, want only the new one", deliveries)
	}
}
