package postgres

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/audryus/callmeback"
)

func createTestCallback(t *testing.T, s *CallbackService, endpointID string, at time.Time) *callmeback.Callback {
	t.Helper()
	c := &callmeback.Callback{
		EndpointID:  endpointID,
		Method:      "POST",
		Path:        "/orders",
		Query:       "a=1&b=2",
		Headers:     map[string][]string{"Content-Type": {"application/json"}, "X-Sig": {"one", "two"}},
		Body:        []byte(`{"ok":true}`),
		ContentType: "application/json",
		RemoteAddr:  "203.0.113.7",
		ReceivedAt:  at,
	}
	if err := s.CreateCallback(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	return c
}

func testEndpoint(t testing.TB, db *DB) *callmeback.Endpoint {
	t.Helper()
	return createTestEndpoint(t, NewEndpointService(db, discard()), newUser(t, db), "")
}

// fillEndpoint stores n callbacks in endpointID in one statement, oldest
// first, and returns their IDs.
func fillEndpoint(t testing.TB, db *DB, endpointID string, n int) []string {
	t.Helper()
	ids := make([]string, n)
	for i := range ids {
		ids[i] = uuid.NewV7().String()
	}
	_, err := db.pool.Exec(t.Context(), `
		INSERT INTO callmeback.callbacks (id, endpoint_id, method, path, query, headers, body, content_type, remote_addr, received_at)
		SELECT id, $2, 'POST', '', '', '{}', '', '', '', now() FROM unnest($1::uuid[]) id`, ids, endpointID)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestCallbackIsStoredExactlyAsItArrived(t *testing.T) {
	db := openTestDB(t)
	s := NewCallbackService(db)
	e := testEndpoint(t, db)
	want := createTestCallback(t, s, e.ID, time.Now().Truncate(time.Microsecond))

	got, err := s.FindCallback(t.Context(), e.ID, want.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.ReceivedAt.Equal(want.ReceivedAt) {
		t.Errorf("received at %v, want %v", got.ReceivedAt, want.ReceivedAt)
	}
	got.ReceivedAt = want.ReceivedAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestCallbackIsNotReadableThroughAnotherEndpoint(t *testing.T) {
	db := openTestDB(t)
	s := NewCallbackService(db)
	c := createTestCallback(t, s, testEndpoint(t, db).ID, time.Now())

	if _, err := s.FindCallback(t.Context(), testEndpoint(t, db).ID, c.ID); !errors.Is(err, callmeback.ErrCallbackNotFound) {
		t.Errorf("err = %v, want ErrCallbackNotFound", err)
	}
}

func TestCallbackToDeletedEndpointIsEndpointNotFound(t *testing.T) {
	db := openTestDB(t)
	err := NewCallbackService(db).CreateCallback(t.Context(), &callmeback.Callback{
		EndpointID: uuid.NewV4().String(), Headers: map[string][]string{}, Body: []byte{}, ReceivedAt: time.Now(),
	})
	if !errors.Is(err, callmeback.ErrEndpointNotFound) {
		t.Errorf("err = %v, want ErrEndpointNotFound", err)
	}
}

func TestPollingReturnsOnlyNewerCallbacksNewestFirst(t *testing.T) {
	db := openTestDB(t)
	s := NewCallbackService(db)
	e := testEndpoint(t, db)
	first := createTestCallback(t, s, e.ID, time.Now())
	second := createTestCallback(t, s, e.ID, time.Now())
	third := createTestCallback(t, s, e.ID, time.Now())

	all, err := s.FindCallbacks(t.Context(), callmeback.CallbackFilter{EndpointID: e.ID})
	if err != nil || len(all) != 3 || all[0].ID != third.ID || all[2].ID != first.ID {
		t.Fatalf("all: %+v, %v", all, err)
	}
	if all[0].Size != int64(len(third.Body)) {
		t.Errorf("size %d, want %d", all[0].Size, len(third.Body))
	}
	newer, err := s.FindCallbacks(t.Context(), callmeback.CallbackFilter{EndpointID: e.ID, After: first.ID})
	if err != nil || len(newer) != 2 || newer[0].ID != third.ID || newer[1].ID != second.ID {
		t.Errorf("after first: %+v, %v", newer, err)
	}
}

func TestEndpointKeepsOnlyItsNewestCallbacks(t *testing.T) {
	db := openTestDB(t)
	s := NewCallbackService(db)
	e := testEndpoint(t, db)

	// Fill the endpoint, then let CreateCallback trim it.
	ids := fillEndpoint(t, db, e.ID, callmeback.MaxCallbacksPerEndpoint)
	newest := createTestCallback(t, s, e.ID, time.Now())

	var n int
	var oldestGone bool
	db.pool.QueryRow(t.Context(), `SELECT count(*), bool_and(id <> $2) FROM callmeback.callbacks WHERE endpoint_id = $1`, e.ID, ids[0]).Scan(&n, &oldestGone)
	if n != callmeback.MaxCallbacksPerEndpoint || !oldestGone {
		t.Errorf("%d callbacks, oldest gone %v", n, oldestGone)
	}
	if _, err := s.FindCallback(t.Context(), e.ID, newest.ID); err != nil {
		t.Errorf("newest trimmed: %v", err)
	}
}

func TestClearingAnEndpointDeletesAllItsCallbacks(t *testing.T) {
	db := openTestDB(t)
	s := NewCallbackService(db)
	e := testEndpoint(t, db)
	createTestCallback(t, s, e.ID, time.Now())
	createTestCallback(t, s, e.ID, time.Now())

	if err := s.DeleteCallbacks(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.FindCallbacks(t.Context(), callmeback.CallbackFilter{EndpointID: e.ID}); err != nil || len(got) != 0 {
		t.Errorf("got %d, %v", len(got), err)
	}
}

// Senders racing on one endpoint, at the limit: every callback is stored
// or trimmed, never lost to an error, and the endpoint ends with exactly
// MaxCallbacksPerEndpoint.
func TestConcurrentCallbacksKeepTheLimit(t *testing.T) {
	db := openTestDB(t)
	s := NewCallbackService(db)
	e := testEndpoint(t, db)
	fillEndpoint(t, db, e.ID, callmeback.MaxCallbacksPerEndpoint)

	const senders = 4 // pgxpool's smallest default size
	warmPool(t, db, senders)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range senders * 5 {
		wg.Go(func() {
			<-start
			c := &callmeback.Callback{EndpointID: e.ID, Method: "POST", Body: []byte("{}"), ReceivedAt: time.Now()}
			if err := s.CreateCallback(t.Context(), c); err != nil {
				t.Errorf("create: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()

	var n int
	db.pool.QueryRow(t.Context(), `SELECT count(*) FROM callmeback.callbacks WHERE endpoint_id = $1`, e.ID).Scan(&n)
	if n != callmeback.MaxCallbacksPerEndpoint {
		t.Errorf("%d callbacks, want %d", n, callmeback.MaxCallbacksPerEndpoint)
	}
	got, err := NewEndpointService(db, discard()).FindEndpoint(t.Context(), e.ID)
	if err != nil || got.LastCallbackAt == nil {
		t.Errorf("last arrival not recorded: %+v, %v", got, err)
	}
}
