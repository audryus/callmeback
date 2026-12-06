package postgres

import (
	"testing"
	"time"

	"github.com/audryus/callmeback"
)

// Against the test database (skipped without CALLMEBACK_TEST_DATABASE_URL):
// the numbers include the network round trips, which is what a request pays.

// BenchmarkCreateCallback is one capture's database work: insert, touch the
// endpoint and trim, in one transaction, on a full endpoint (so the trim
// deletes every time, the steady state of a busy endpoint).
func BenchmarkCreateCallback(b *testing.B) {
	db := openTestDB(b)
	s := NewCallbackService(db)
	e := testEndpoint(b, db)
	fillEndpoint(b, db, e.ID, callmeback.MaxCallbacksPerEndpoint)
	body := []byte(`{"order":42,"paid":true}`)
	headers := map[string][]string{"Content-Type": {"application/json"}, "X-Signature": {"sig-abc123"}}

	b.ReportAllocs()
	for b.Loop() {
		c := &callmeback.Callback{EndpointID: e.ID, Method: "POST", Headers: headers, Body: body, ReceivedAt: time.Now()}
		if err := s.CreateCallback(b.Context(), c); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPollCallbacks is one inspector poll that finds nothing new, on a
// full endpoint: what every open inspector costs every 2 seconds.
func BenchmarkPollCallbacks(b *testing.B) {
	db := openTestDB(b)
	s := NewCallbackService(db)
	e := testEndpoint(b, db)
	ids := fillEndpoint(b, db, e.ID, callmeback.MaxCallbacksPerEndpoint)
	f := callmeback.CallbackFilter{EndpointID: e.ID, After: ids[len(ids)-1]}

	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.FindCallbacks(b.Context(), f); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkFirstPage is opening the inspector on a full endpoint: the
// newest MaxCallbacksPage summaries.
func BenchmarkFirstPage(b *testing.B) {
	db := openTestDB(b)
	s := NewCallbackService(db)
	e := testEndpoint(b, db)
	fillEndpoint(b, db, e.ID, callmeback.MaxCallbacksPerEndpoint)
	f := callmeback.CallbackFilter{EndpointID: e.ID}

	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.FindCallbacks(b.Context(), f); err != nil {
			b.Fatal(err)
		}
	}
}
