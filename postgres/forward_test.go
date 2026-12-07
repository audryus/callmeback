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

func createTestForward(t testing.TB, s *ForwardService, userID string) *callmeback.Forward {
	t.Helper()
	f := &callmeback.Forward{
		UserID:            userID,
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

// receiveTestCallback sends one request to the callback's URL.
func receiveTestCallback(t testing.TB, s *ForwardService, forwardID string) *callmeback.Callback {
	t.Helper()
	c := &callmeback.Callback{
		Method:      "POST",
		Path:        "/orders",
		Query:       "a=1&b=2",
		Headers:     map[string][]string{"Content-Type": {"application/json"}},
		Body:        []byte(`{"ok":true}`),
		ContentType: "application/json",
		ReceivedAt:  time.Now(),
	}
	if err := s.ReceiveCallback(t.Context(), forwardID, c); err != nil {
		t.Fatal(err)
	}
	return c
}

// liveCallback is the URL-owner check: a callback received at /f/{id} must
// exist and not be deleted.
func receiveAfterDelete(t *testing.T, s *ForwardService, forwardID string) error {
	t.Helper()
	return s.ReceiveCallback(t.Context(), forwardID, &callmeback.Callback{Method: "POST", ReceivedAt: time.Now()})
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
	f := createTestForward(t, s, newUser(t, db))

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
	user := newUser(t, db)

	const tries = 4
	warmPool(t, db, tries)
	errs := make(chan error, tries)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range tries {
		wg.Go(func() {
			<-start
			errs <- s.CreateForward(t.Context(), &callmeback.Forward{UserID: user, URL: testForwardURL, IdempotencyHeader: "Idempotency-Key"})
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

func TestCallbackReceivesOnItsOwnURLAndKeepsWhatItQueued(t *testing.T) {
	db := openTestDB(t)
	forwards := newForwardService(t, db, testKey)
	f := createTestForward(t, forwards, newUser(t, db))

	cb := receiveTestCallback(t, forwards, f.ID)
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

	// Deleting stops the URL; what it queued drains.
	if err := forwards.DeleteForward(t.Context(), f.ID, f.UserID); err != nil {
		t.Fatal(err)
	}
	if err := receiveAfterDelete(t, forwards, f.ID); !errors.Is(err, callmeback.ErrForwardNotFound) {
		t.Errorf("receiving after delete: %v, want ErrForwardNotFound", err)
	}
	if deliveries, _ := forwards.FindDeliveries(t.Context(), f.ID); len(deliveries) != 1 {
		t.Errorf("deliveries = %d after delete, want the queued one", len(deliveries))
	}
}

func TestClaimHoldsAtMostTwoInFlightPerForwardAndCarriesTheRequest(t *testing.T) {
	db := openTestDB(t)
	forwards := newForwardService(t, db, testKey)
	user := newUser(t, db)

	rolledBack(t, db, func(ctx context.Context, q *Queries) {
		forwardID := uuid.NewV4().String()
		sealed, _ := forwards.sealHeaders(forwardID, []callmeback.Header{{Name: "X-Api-Key", Value: "k"}})
		if _, err := q.CreateForward(ctx, CreateForwardParams{ID: forwardID, UserID: user, Url: testForwardURL, IdempotencyHeader: "X-Request-Id", Headers: sealed}); err != nil {
			t.Fatal(err)
		}
		var callbackIDs []string
		for range 5 {
			id := uuid.NewV7().String()
			callbackIDs = append(callbackIDs, id)
			if _, err := q.CreateDelivery(ctx, CreateDeliveryParams{ID: id, ForwardID: forwardID, Method: "PUT", Path: "/x", Query: "q=1", Headers: []byte(`{"X-Sig":["s"]}`), Body: []byte("body"), ReceivedAt: time.Now()}); err != nil {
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
	f := createTestForward(t, forwards, newUser(t, db))
	receiveTestCallback(t, forwards, f.ID)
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

func TestDeletingAnEndpointKeepsTheCallback(t *testing.T) {
	db := openTestDB(t)
	forwards := newForwardService(t, db, testKey)
	endpoints := NewEndpointService(db, discard())
	e := testEndpoint(t, db)
	f := createTestForward(t, forwards, e.UserID)
	receiveTestCallback(t, forwards, f.ID)

	if err := endpoints.DeleteEndpoint(t.Context(), e.ID, e.UserID); err != nil {
		t.Fatal(err)
	}
	got, err := forwards.FindForward(t.Context(), f.ID, f.UserID)
	if err != nil {
		t.Fatalf("the callback went with the endpoint: %v", err)
	}
	if got.DeletedAt != nil {
		t.Error("the endpoint's delete soft-deleted the callback")
	}
	deliveries, err := forwards.FindDeliveries(t.Context(), f.ID)
	if err != nil || len(deliveries) != 1 {
		t.Errorf("deliveries = %d, %v; want the queued one to survive the endpoint", len(deliveries), err)
	}
}

func TestDeletingACallbackIsSoftAndFreesTheLimit(t *testing.T) {
	db := openTestDB(t)
	s := newForwardService(t, db, testKey)
	user := newUser(t, db)
	f := createTestForward(t, s, user)
	receiveTestCallback(t, s, f.ID)

	if err := s.DeleteForward(t.Context(), f.ID, f.UserID); err != nil {
		t.Fatal(err)
	}
	got, err := s.FindForward(t.Context(), f.ID, f.UserID)
	if err != nil || got.DeletedAt == nil {
		t.Fatalf("after delete: %+v, %v; want it kept with deleted_at set", got, err)
	}
	if err := s.DeleteForward(t.Context(), f.ID, f.UserID); !errors.Is(err, callmeback.ErrForwardNotFound) {
		t.Errorf("deleting twice: %v, want ErrForwardNotFound", err)
	}
	// The free plan's limit counts only live callbacks.
	second := &callmeback.Forward{UserID: user, URL: testForwardURL, IdempotencyHeader: "Idempotency-Key"}
	if err := s.CreateForward(t.Context(), second); err != nil {
		t.Fatalf("creating while the deleted one drains: %v", err)
	}
	// The deleted callback's URL queues nothing new.
	if err := receiveAfterDelete(t, s, f.ID); !errors.Is(err, callmeback.ErrForwardNotFound) {
		t.Errorf("receiving on a deleted callback: %v, want ErrForwardNotFound", err)
	}
	deliveries, err := s.FindDeliveries(t.Context(), f.ID)
	if err != nil || len(deliveries) != 1 {
		t.Errorf("deleted callback's deliveries = %d, %v; want only the one queued before the delete", len(deliveries), err)
	}
}

func TestSpentCallbackIsDeletedOnceSentOrAfter24Hours(t *testing.T) {
	db := openTestDB(t)
	s := newForwardService(t, db, testKey)
	user := newUser(t, db)

	f := createTestForward(t, s, user)
	receiveTestCallback(t, s, f.ID)
	if err := s.DeleteForward(t.Context(), f.ID, f.UserID); err != nil {
		t.Fatal(err)
	}
	// before is the age cutoff: 24 h ago reaches nothing just deleted.
	if n, err := s.DeleteSpentForwards(t.Context(), time.Now().Add(-callmeback.DeletedForwardRetention)); err != nil || n != 0 {
		t.Fatalf("purged %d, %v; want 0 while a delivery is pending", n, err)
	}
	deliveries, err := s.FindDeliveries(t.Context(), f.ID)
	if err != nil || len(deliveries) != 1 {
		t.Fatalf("deliveries = %d, %v", len(deliveries), err)
	}
	if err := s.FinishDelivery(t.Context(), deliveries[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if n, err := s.DeleteSpentForwards(t.Context(), time.Now().Add(-callmeback.DeletedForwardRetention)); err != nil || n != 1 {
		t.Fatalf("purged %d, %v; want 1 once everything was sent", n, err)
	}
	if _, err := s.FindForward(t.Context(), f.ID, f.UserID); !errors.Is(err, callmeback.ErrForwardNotFound) {
		t.Errorf("the spent callback is still there: %v", err)
	}

	// Whatever is still pending after 24 h goes too.
	g := createTestForward(t, s, user)
	receiveTestCallback(t, s, g.ID)
	if err := s.DeleteForward(t.Context(), g.ID, g.UserID); err != nil {
		t.Fatal(err)
	}
	if n, err := s.DeleteSpentForwards(t.Context(), time.Now().Add(25*time.Hour)); err != nil || n != 1 {
		t.Fatalf("purged %d, %v; want 1 after 24 h even with a pending delivery", n, err)
	}
}

func TestOldCallbacksAndDeliveriesAreDeletedByAge(t *testing.T) {
	db := openTestDB(t)
	forwards := newForwardService(t, db, testKey)
	callbacks := NewCallbackService(db)
	e := testEndpoint(t, db)
	old := createTestCallback(t, callbacks, e.ID, time.Now().Add(-3*time.Hour))
	fresh := createTestCallback(t, callbacks, e.ID, time.Now())

	f := createTestForward(t, forwards, newUser(t, db))
	receiveTestCallback(t, forwards, f.ID) // becomes the old delivery
	if _, err := db.pool.Exec(t.Context(), "UPDATE callmeback.deliveries SET created_at = now() - interval '25 hours' WHERE forward_id = $1", f.ID); err != nil {
		t.Fatal(err)
	}
	newDelivery := receiveTestCallback(t, forwards, f.ID)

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
	if len(deliveries) != 1 || deliveries[0].CallbackID != newDelivery.ID {
		t.Errorf("deliveries = %+v, want only the new one", deliveries)
	}
}

func TestALocalhostCallbackIsClaimedByItsOwnersBrowserNeverByTheWorker(t *testing.T) {
	db := openTestDB(t)
	owner, other := newUser(t, db), newUser(t, db)

	rolledBack(t, db, func(ctx context.Context, q *Queries) {
		forwardID := uuid.NewV4().String()
		if _, err := q.CreateForward(ctx, CreateForwardParams{ID: forwardID, UserID: owner, Url: "http://localhost:3999/hooks",
			IdempotencyHeader: callmeback.DefaultIdempotencyHeader, Headers: []byte("null"), ViaBrowser: true}); err != nil {
			t.Fatal(err)
		}
		callbackID := uuid.NewV7().String()
		if _, err := q.CreateDelivery(ctx, CreateDeliveryParams{ID: callbackID, ForwardID: forwardID, Method: "POST", Headers: []byte(`{}`), Body: []byte{}, ReceivedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}

		rows, err := q.ClaimDeliveries(ctx, ClaimDeliveriesParams{LeaseSeconds: 60, PerForward: 2, MaxRows: 1000})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.ForwardID == forwardID {
				t.Fatal("the worker claimed a delivery only the owner's browser can send")
			}
		}
		browser := func(user string) []ClaimBrowserDeliveriesRow {
			rows, err := q.ClaimBrowserDeliveries(ctx, ClaimBrowserDeliveriesParams{LeaseSeconds: 30, UserID: user, MaxRows: 5})
			if err != nil {
				t.Fatal(err)
			}
			return rows
		}
		if got := browser(other); len(got) != 0 {
			t.Fatalf("another user's browser claimed %d deliveries", len(got))
		}
		if got := browser(owner); len(got) != 1 || got[0].CallbackID != callbackID {
			t.Fatalf("the owner's browser claimed %+v, want the callback", got)
		}
		if again := browser(owner); len(again) != 0 {
			t.Fatal("a claimed delivery was claimed again within its lease")
		}
	})
}

func TestABrowserAttemptIsRetriedAfterABackoffThenFinishes(t *testing.T) {
	db := openTestDB(t)
	s := newForwardService(t, db, testKey)
	owner := newUser(t, db)
	f := &callmeback.Forward{UserID: owner, URL: "http://localhost:3999/hooks", IdempotencyHeader: callmeback.DefaultIdempotencyHeader, ViaBrowser: true}
	if err := s.CreateForward(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	receiveTestCallback(t, s, f.ID)
	deliveries, _ := s.FindDeliveries(t.Context(), f.ID)
	id := deliveries[0].ID
	attempt := func(user string, code int) (string, error) {
		return s.RecordBrowserAttempt(t.Context(), user, &callmeback.Attempt{DeliveryID: id, StartedAt: time.Now(), StatusCode: code})
	}

	if _, err := attempt(newUser(t, db), 204); !errors.Is(err, callmeback.ErrDeliveryNotFound) {
		t.Fatalf("another user's report: %v, want ErrDeliveryNotFound", err)
	}
	if status, err := attempt(owner, 503); err != nil || status != callmeback.DeliveryPending {
		t.Fatalf("a 503: %q %v, want pending", status, err)
	}
	if jobs, err := s.ClaimBrowserDeliveries(t.Context(), owner, 5, 30*time.Second); err != nil || len(jobs) != 0 {
		t.Fatalf("claimed %d during the backoff (%v)", len(jobs), err)
	}
	if status, err := attempt(owner, 204); err != nil || status != callmeback.DeliveryDelivered {
		t.Fatalf("a 204: %q %v, want delivered", status, err)
	}
	if _, err := attempt(owner, 204); !errors.Is(err, callmeback.ErrDeliveryNotFound) {
		t.Fatalf("a report on a finished delivery: %v, want ErrDeliveryNotFound", err)
	}
	deliveries, _ = s.FindDeliveries(t.Context(), f.ID)
	if d := deliveries[0]; d.Status != callmeback.DeliveryDelivered || len(d.Attempts) != 2 {
		t.Errorf("delivery = %s with %d attempts, want delivered with 2", d.Status, len(d.Attempts))
	}
}
