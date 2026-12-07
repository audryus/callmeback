package postgres

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/audryus/callmeback"
)

func createTestEndpoint(t testing.TB, s *EndpointService, userID, name string) *callmeback.Endpoint {
	t.Helper()
	e := &callmeback.Endpoint{UserID: userID, Name: name}
	if err := s.CreateEndpoint(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestUserSeesOnlyTheirEndpoints(t *testing.T) {
	db := openTestDB(t)
	s := NewEndpointService(db, discard())
	ana, bob := newUser(t, db), newUser(t, db)
	mine := createTestEndpoint(t, s, ana, "stripe")
	createTestEndpoint(t, s, bob, "bob's")

	got, err := s.FindEndpointsByUser(t.Context(), ana)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != mine.ID || got[0].Name != "stripe" {
		t.Errorf("got %+v", got)
	}
}

func TestFreeUserGetsOneEndpointEvenWhenCreatingAtOnce(t *testing.T) {
	db := openTestDB(t)
	s := NewEndpointService(db, discard())
	ana := newUser(t, db)

	const tries = 4 // pgxpool's smallest default size
	warmPool(t, db, tries)
	errs := make(chan error, tries)
	start := make(chan struct{}) // all at once, to race the limit check
	var wg sync.WaitGroup
	for range tries {
		wg.Go(func() {
			<-start
			errs <- s.CreateEndpoint(t.Context(), &callmeback.Endpoint{UserID: ana})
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
		case !errors.Is(err, callmeback.ErrEndpointLimit):
			t.Errorf("unexpected error: %v", err)
		}
	}
	if created != callmeback.MaxEndpointsPerUser {
		t.Errorf("created %d endpoints, want %d", created, callmeback.MaxEndpointsPerUser)
	}
}

func TestEndpointIDsAreUnguessableUUIDv4(t *testing.T) {
	db := openTestDB(t)
	e := createTestEndpoint(t, NewEndpointService(db, discard()), newUser(t, db), "")
	if len(e.ID) != 36 || e.ID[14] != '4' {
		t.Errorf("id %q is not a UUIDv4", e.ID)
	}
}

func TestEndpointCountsItsCallbacksAndLastArrival(t *testing.T) {
	db := openTestDB(t)
	s := NewEndpointService(db, discard())
	e := createTestEndpoint(t, s, newUser(t, db), "")

	got, err := s.FindEndpoint(t.Context(), e.ID)
	if err != nil || got.CallbackCount != 0 || got.LastCallbackAt != nil {
		t.Fatalf("new endpoint: %+v, %v", got, err)
	}

	at := time.Now().Truncate(time.Microsecond)
	createTestCallback(t, NewCallbackService(db), e.ID, at)
	got, err = s.FindEndpoint(t.Context(), e.ID)
	if err != nil || got.CallbackCount != 1 || got.LastCallbackAt == nil || !got.LastCallbackAt.Equal(at) {
		t.Errorf("after a callback: %+v, %v", got, err)
	}
}

func TestUserCannotDeleteAnotherUsersEndpoint(t *testing.T) {
	db := openTestDB(t)
	s := NewEndpointService(db, discard())
	e := createTestEndpoint(t, s, newUser(t, db), "")

	if err := s.DeleteEndpoint(t.Context(), e.ID, newUser(t, db)); !errors.Is(err, callmeback.ErrEndpointNotFound) {
		t.Errorf("err = %v, want ErrEndpointNotFound", err)
	}
	if _, err := s.FindEndpoint(t.Context(), e.ID); err != nil {
		t.Errorf("endpoint gone: %v", err)
	}
}

func TestDeletingAnEndpointDeletesItsCallbacks(t *testing.T) {
	db := openTestDB(t)
	s := NewEndpointService(db, discard())
	e := createTestEndpoint(t, s, newUser(t, db), "")
	createTestCallback(t, NewCallbackService(db), e.ID, time.Now())

	if err := s.DeleteEndpoint(t.Context(), e.ID, e.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FindEndpoint(t.Context(), e.ID); !errors.Is(err, callmeback.ErrEndpointNotFound) {
		t.Errorf("err = %v, want ErrEndpointNotFound", err)
	}
	var n int
	db.pool.QueryRow(t.Context(), "SELECT count(*) FROM callmeback.callbacks WHERE endpoint_id = $1", e.ID).Scan(&n)
	if n != 0 {
		t.Errorf("%d callbacks left", n)
	}
}

func TestServerSetsHowManyEndpointsAUserMayHave(t *testing.T) {
	db := openTestDB(t)
	s := NewEndpointService(db, discard())
	s.MaxPerUser = 2
	ana := newUser(t, db)

	for i := range 2 {
		if err := s.CreateEndpoint(t.Context(), &callmeback.Endpoint{UserID: ana}); err != nil {
			t.Fatalf("endpoint %d: %v", i+1, err)
		}
	}
	if err := s.CreateEndpoint(t.Context(), &callmeback.Endpoint{UserID: ana}); !errors.Is(err, callmeback.ErrEndpointLimit) {
		t.Fatalf("third endpoint: err = %v, want ErrEndpointLimit", err)
	}
}
