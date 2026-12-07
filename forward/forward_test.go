package forward

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/audryus/callmeback"
)

// stubDeliveries records what the worker reports.
type stubDeliveries struct {
	mu       sync.Mutex
	attempts []callmeback.Attempt
	finished map[string]bool // delivery ID → delivered
}

func (s *stubDeliveries) ClaimDeliveries(context.Context, int, int, time.Duration) ([]*callmeback.DeliveryJob, error) {
	return nil, nil
}

func (s *stubDeliveries) RecordAttempt(_ context.Context, a *callmeback.Attempt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attempts = append(s.attempts, *a)
	return nil
}

func (s *stubDeliveries) FinishDelivery(_ context.Context, id string, delivered bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished == nil {
		s.finished = map[string]bool{}
	}
	s.finished[id] = delivered
	return nil
}

func (s *stubDeliveries) DeleteDeliveriesBefore(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func (s *stubDeliveries) DeleteSpentForwards(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func newJob(url string) *callmeback.DeliveryJob {
	return &callmeback.DeliveryJob{
		DeliveryID:        "d1",
		URL:               url,
		IdempotencyHeader: callmeback.DefaultIdempotencyHeader,
		Callback: &callmeback.Callback{
			ID:      "0192f0c4-7a2b-7c3d-8e4f-5a6b7c8d9e0f",
			Method:  http.MethodPost,
			Headers: map[string][]string{"Content-Type": {"application/json"}},
			Body:    []byte(`{"paid":true}`),
		},
	}
}

// answers serves the statuses in order, the last one from then on, and
// records each request's idempotency key.
func answers(t *testing.T, statuses ...int) (*httptest.Server, *[]string) {
	var mu sync.Mutex
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		status := statuses[min(len(keys), len(statuses))-1]
		mu.Unlock()
		w.WriteHeader(status)
		io.WriteString(w, "answer")
	}))
	t.Cleanup(srv.Close)
	return srv, &keys
}

func TestServerErrorsAreRetriedWithTheSameIdempotencyKeyAndEveryAttemptKept(t *testing.T) {
	t.Parallel()
	srv, keys := answers(t, 503, 502, 200)
	store := &stubDeliveries{}
	job := newJob(srv.URL)

	NewWorker(srv.Client(), store, slog.New(slog.DiscardHandler)).deliver(t.Context(), job)

	if !store.finished["d1"] {
		t.Fatalf("finished = %v, want delivered", store.finished)
	}
	var got []int
	for _, a := range store.attempts {
		got = append(got, a.StatusCode)
	}
	if len(got) != 3 || got[0] != 503 || got[1] != 502 || got[2] != 200 {
		t.Fatalf("attempt statuses = %v, want [503 502 200]", got)
	}
	if string(store.attempts[2].ResponseBody) != "answer" {
		t.Errorf("response body = %q", store.attempts[2].ResponseBody)
	}
	for _, k := range *keys {
		if k != job.Callback.ID {
			t.Fatalf("idempotency keys = %v, want the callback ID every time", *keys)
		}
	}
}

func TestDeliveryFailsAfterMaxAttempts(t *testing.T) {
	t.Parallel()
	srv, _ := answers(t, 500)
	store := &stubDeliveries{}

	start := time.Now()
	NewWorker(srv.Client(), store, slog.New(slog.DiscardHandler)).deliver(t.Context(), newJob(srv.URL))
	elapsed := time.Since(start)

	if delivered, ok := store.finished["d1"]; !ok || delivered {
		t.Fatalf("finished = %v, want failed", store.finished)
	}
	if len(store.attempts) != callmeback.MaxDeliveryAttempts {
		t.Fatalf("attempts = %d, want %d", len(store.attempts), callmeback.MaxDeliveryAttempts)
	}
	// Backoffs of 1 s and 2 s, then done: no further backoff after the last
	// attempt (4 s more), which would hold the lease and delay shutdown.
	if elapsed > 5*time.Second {
		t.Fatalf("delivery took %v, want it finished right after the last attempt", elapsed)
	}
}

func TestClientErrorIsTheTargetsFinalAnswer(t *testing.T) {
	t.Parallel()
	srv, _ := answers(t, 401)
	store := &stubDeliveries{}

	NewWorker(srv.Client(), store, slog.New(slog.DiscardHandler)).deliver(t.Context(), newJob(srv.URL))

	if delivered, ok := store.finished["d1"]; !ok || delivered {
		t.Fatalf("finished = %v, want failed", store.finished)
	}
	if len(store.attempts) != 1 || store.attempts[0].StatusCode != 401 {
		t.Fatalf("attempts = %+v, want one 401", store.attempts)
	}
}

func TestForwardedRequestIsTheCallbackPlusTheForwardsHeaders(t *testing.T) {
	job := newJob("https://example.com/hooks?source=cmb")
	job.IdempotencyHeader = "X-Request-Id"
	job.Headers = []callmeback.Header{{Name: "Authorization", Value: "Bearer secret"}, {Name: "X-Api-Key", Value: "k"}}
	job.Callback.Path = "/stripe/events"
	job.Callback.Query = "a=1"
	job.Callback.Headers["Authorization"] = []string{"Bearer from-sender"}
	job.Callback.Headers["Host"] = []string{"callmeback.example"}
	job.Callback.Headers["X-Signature"] = []string{"sig"}

	req, err := NewRequest(t.Context(), job)
	if err != nil {
		t.Fatal(err)
	}

	if req.Method != http.MethodPost {
		t.Errorf("method = %s", req.Method)
	}
	if got := req.URL.String(); got != "https://example.com/hooks/stripe/events?source=cmb&a=1" {
		t.Errorf("url = %s", got)
	}
	for name, want := range map[string]string{
		"Authorization": "Bearer secret", // the forward's fixed header wins
		"X-Api-Key":     "k",
		"X-Signature":   "sig", // the sender's headers pass through
		"Content-Type":  "application/json",
		"X-Request-Id":  job.Callback.ID,
	} {
		if got := req.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if req.Header.Get("Host") != "" || req.Host != "example.com" {
		t.Errorf("Host = %q (header %q), want the target's", req.Host, req.Header.Get("Host"))
	}
	body, _ := io.ReadAll(req.Body)
	if string(body) != `{"paid":true}` {
		t.Errorf("body = %q", body)
	}
}

func TestClientRefusesPrivateAddresses(t *testing.T) {
	var reached atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer srv.Close()

	_, err := NewHTTPClient(false).Get(srv.URL) // 127.0.0.1
	if !errors.Is(err, ErrPrivateAddress) || reached.Load() {
		t.Fatalf("err = %v, reached = %v; want ErrPrivateAddress before connecting", err, reached.Load())
	}
	for _, addr := range []string{"10.0.0.1:80", "192.168.1.1:443", "169.254.169.254:80", "100.100.1.1:80", "[::1]:80", "[::ffff:127.0.0.1]:80", "0.0.0.0:80"} {
		if refusePrivate("tcp", addr, nil) == nil {
			t.Errorf("%s was allowed", addr)
		}
	}
	if err := refusePrivate("tcp", "93.184.215.14:443", nil); err != nil {
		t.Errorf("a public address was refused: %v", err)
	}
}

func TestShutdownLeavesTheDeliveryPending(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	store := &stubDeliveries{}
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)

	NewWorker(srv.Client(), store, slog.New(slog.DiscardHandler)).deliver(ctx, newJob(srv.URL))

	if len(store.finished) != 0 || len(store.attempts) != 0 {
		t.Fatalf("finished = %v, attempts = %d; an interrupted delivery must stay pending", store.finished, len(store.attempts))
	}
}

func TestASelfHostedServerReachesPrivateAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()
	resp, err := NewHTTPClient(true).Get(srv.URL) // 127.0.0.1
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

// panicky claims two deliveries once; recording "boom"'s first attempt
// panics, as a bug in the worker would.
type panicky struct {
	stubDeliveries
	url      string
	claimed  atomic.Bool
	panicked atomic.Bool
}

func (p *panicky) ClaimDeliveries(context.Context, int, int, time.Duration) ([]*callmeback.DeliveryJob, error) {
	if p.claimed.Swap(true) {
		return nil, nil
	}
	return []*callmeback.DeliveryJob{p.job("boom"), p.job("d2")}, nil
}

func (p *panicky) job(id string) *callmeback.DeliveryJob {
	j := newJob(p.url)
	j.DeliveryID = id
	return j
}

func (p *panicky) RecordAttempt(ctx context.Context, a *callmeback.Attempt) error {
	if a.DeliveryID == "boom" && !p.panicked.Swap(true) {
		panic("a bug recording " + a.DeliveryID)
	}
	return p.stubDeliveries.RecordAttempt(ctx, a)
}

// syncBuffer is a log the worker's goroutines write to at once.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestAPanickingDeliveryFailsAtOnceWithItsReasonLoggedAndTheWorkerGoesOn(t *testing.T) {
	srv, _ := answers(t, 200)
	store := &panicky{url: srv.URL}
	var logs syncBuffer
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			store.mu.Lock()
			if len(store.finished) == 2 {
				cancel()
			}
			store.mu.Unlock()
			time.Sleep(10 * time.Millisecond)
		}
	}()

	NewWorker(srv.Client(), store, slog.New(slog.NewTextHandler(&logs, nil))).Run(ctx) // returns: the process is alive

	if delivered, ok := store.finished["boom"]; !ok || delivered {
		t.Errorf("the panicked delivery was not failed: %v", store.finished)
	}
	if !store.finished["d2"] {
		t.Errorf("the other delivery was not delivered: %v", store.finished)
	}
	var shown string
	for _, a := range store.attempts {
		if a.DeliveryID == "boom" {
			shown = a.Error
		}
	}
	if shown != internalError {
		t.Errorf("the owner sees %q, want %q", shown, internalError)
	}
	if out := logs.String(); !strings.Contains(out, `panic="a bug recording boom"`) || !strings.Contains(out, "delivery_id=boom") ||
		!strings.Contains(out, "forward_test.go") {
		t.Errorf("the panic's reason, delivery and stack are not logged:\n%s", out)
	}
}
