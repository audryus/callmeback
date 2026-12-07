package http

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
	"uuid"

	"github.com/audryus/callmeback"
)

const testPublicURL = "https://cmb.example.com"

type stubDB struct {
	callmeback.Database
	err error
}

func (d stubDB) Ping(context.Context) error { return d.err }

// stubTx runs the work without a transaction.
type stubTx struct{}

func (stubTx) Within(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

// stubAuth plays Supabase: it accepts code "123456", the oauth code "good"
// with any verifier, and refreshes unless refreshErr is set.
type stubAuth struct {
	refreshErr  error
	refreshed   int
	signedOut   []string
	lastVerifer string
}

func (a *stubAuth) SendEmailCode(context.Context, string) error { return nil }

func (a *stubAuth) VerifyEmailCode(_ context.Context, email, code string) (*callmeback.Session, error) {
	if code != "123456" {
		return nil, callmeback.ErrInvalidCode
	}
	return supabaseSession(email), nil
}

func (a *stubAuth) OAuthURL(p callmeback.Provider, redirectTo, challenge string) string {
	return "https://supabase.test/authorize?provider=" + string(p) + "&redirect_to=" + redirectTo + "&code_challenge=" + challenge
}

func (a *stubAuth) ExchangeOAuthCode(_ context.Context, code, verifier string) (*callmeback.Session, error) {
	a.lastVerifer = verifier
	if code != "good" {
		return nil, callmeback.ErrInvalidCode
	}
	return supabaseSession("oauth@example.com"), nil
}

func (a *stubAuth) Refresh(_ context.Context, s *callmeback.Session) error {
	if a.refreshErr != nil {
		return a.refreshErr
	}
	a.refreshed++
	s.AccessToken, s.AccessExpiresAt = "refreshed", time.Now().Add(time.Hour)
	return nil
}

func (a *stubAuth) SignOut(_ context.Context, accessToken string) error {
	a.signedOut = append(a.signedOut, accessToken)
	return nil
}

func supabaseSession(email string) *callmeback.Session {
	return &callmeback.Session{
		User:            callmeback.User{ID: "user-" + email, Email: email},
		AccessToken:     "access",
		RefreshToken:    "refresh",
		AccessExpiresAt: time.Now().Add(time.Hour),
	}
}

// memSessions is a SessionService in memory.
type memSessions struct {
	mu     sync.Mutex
	byHash map[string]*callmeback.Session
}

func (m *memSessions) CreateSession(_ context.Context, s *callmeback.Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := *s
	m.byHash[string(s.TokenHash)] = &c
	return nil
}

func (m *memSessions) FindSession(_ context.Context, hash []byte) (*callmeback.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.byHash[string(hash)]
	if !ok || time.Now().After(s.ExpiresAt) {
		return nil, callmeback.ErrUnauthorized
	}
	c := *s
	return &c, nil
}

func (m *memSessions) LockSession(_ context.Context, id string) (*callmeback.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.byHash {
		if s.ID == id {
			c := *s
			return &c, nil
		}
	}
	return nil, callmeback.ErrUnauthorized
}

func (m *memSessions) UpdateSessionTokens(_ context.Context, s *callmeback.Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := *s
	m.byHash[string(s.TokenHash)] = &c
	return nil
}

func (m *memSessions) DeleteSession(_ context.Context, hash []byte) (*callmeback.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.byHash[string(hash)]
	if !ok {
		return nil, callmeback.ErrUnauthorized
	}
	delete(m.byHash, string(hash))
	return s, nil
}

func (m *memSessions) DeleteExpiredSessions(context.Context, time.Time) (int64, error) { return 0, nil }

// memEndpoints is an EndpointService and a CallbackService in memory.
type memEndpoints struct {
	mu        sync.Mutex
	endpoints map[string]*callmeback.Endpoint
	callbacks map[string][]*callmeback.Callback // newest last
}

func (m *memEndpoints) CreateEndpoint(_ context.Context, e *callmeback.Endpoint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, other := range m.endpoints {
		if other.UserID == e.UserID {
			return callmeback.ErrEndpointLimit // MaxEndpointsPerUser is 1
		}
	}
	e.ID, e.CreatedAt = uuid.NewV4().String(), time.Now()
	m.endpoints[e.ID] = e
	return nil
}

func (m *memEndpoints) FindEndpoint(_ context.Context, id string) (*callmeback.Endpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.endpoints[id]
	if !ok {
		return nil, callmeback.ErrEndpointNotFound
	}
	return e, nil
}

func (m *memEndpoints) FindEndpointsByUser(_ context.Context, userID string) ([]*callmeback.Endpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*callmeback.Endpoint
	for _, e := range m.endpoints {
		if e.UserID == userID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *memEndpoints) DeleteEndpoint(_ context.Context, id, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.endpoints[id]
	if !ok || e.UserID != userID {
		return callmeback.ErrEndpointNotFound
	}
	delete(m.endpoints, id)
	delete(m.callbacks, id)
	return nil
}

func (m *memEndpoints) CreateCallback(_ context.Context, c *callmeback.Callback) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.endpoints[c.EndpointID]; !ok {
		return callmeback.ErrEndpointNotFound
	}
	c.ID = uuid.NewV7().String()
	m.callbacks[c.EndpointID] = append(m.callbacks[c.EndpointID], c)
	return nil
}

func (m *memEndpoints) FindCallbacks(_ context.Context, f callmeback.CallbackFilter) ([]*callmeback.CallbackSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*callmeback.CallbackSummary
	for _, c := range m.callbacks[f.EndpointID] {
		if c.ID > f.After {
			out = append([]*callmeback.CallbackSummary{{ID: c.ID, Method: c.Method, Size: int64(len(c.Body))}}, out...)
		}
	}
	return out, nil
}

func (m *memEndpoints) FindCallback(_ context.Context, endpointID, id string) (*callmeback.Callback, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.callbacks[endpointID] {
		if c.ID == id {
			return c, nil
		}
	}
	return nil, callmeback.ErrCallbackNotFound
}

func (m *memEndpoints) DeleteCallbacks(_ context.Context, endpointID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.callbacks, endpointID)
	return nil
}

func (m *memEndpoints) DeleteCallbacksBefore(context.Context, time.Time) (int64, error) {
	return 0, nil
}

// testServer is a Server on stubs, with handles on them.
type testServer struct {
	*Server
	auth      *stubAuth
	sessions  *memSessions
	endpoints *memEndpoints
	forwards  *memForwards
}

// memForwards is a ForwardService in memory. It doesn't check the limit
// or the endpoint's owner: postgres tests cover those.
type memForwards struct {
	mu       sync.Mutex
	byID     map[string]*callmeback.Forward
	received []*callmeback.Callback // requests received on /f/
	queued   []browserJob           // what localhost callbacks still send
	attempts []*callmeback.Attempt  // attempts browsers reported
}

// browserJob is a queued delivery of a localhost callback.
type browserJob struct {
	userID string
	job    *callmeback.DeliveryJob
	tries  int
}

func (m *memForwards) CreateForward(_ context.Context, f *callmeback.Forward) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f.ID = uuid.NewV4().String()
	f.CreatedAt = time.Now()
	copy := *f
	m.byID[f.ID] = &copy
	return nil
}

func (m *memForwards) ReceiveCallback(_ context.Context, id string, c *callmeback.Callback) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.byID[id]
	if f == nil || f.DeletedAt != nil {
		return callmeback.ErrForwardNotFound
	}
	c.ID = uuid.NewV7().String()
	copy := *c
	m.received = append(m.received, &copy)
	if f.ViaBrowser {
		m.queued = append(m.queued, browserJob{userID: f.UserID, job: &callmeback.DeliveryJob{
			DeliveryID: uuid.NewV7().String(), URL: f.URL, IdempotencyHeader: f.IdempotencyHeader,
			Headers: f.Headers, Callback: &copy,
		}})
	}
	return nil
}

// ClaimBrowserDeliveries hands out userID's queued jobs; it has no leases.
func (m *memForwards) ClaimBrowserDeliveries(_ context.Context, userID string, n int, _ time.Duration) ([]*callmeback.DeliveryJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*callmeback.DeliveryJob
	for _, q := range m.queued {
		if q.userID == userID && len(out) < n {
			out = append(out, q.job)
		}
	}
	return out, nil
}

func (m *memForwards) RecordBrowserAttempt(_ context.Context, userID string, a *callmeback.Attempt) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, q := range m.queued {
		if q.userID != userID || q.job.DeliveryID != a.DeliveryID {
			continue
		}
		m.attempts = append(m.attempts, a)
		m.queued[i].tries++
		status := callmeback.AttemptOutcome(a.StatusCode, m.queued[i].tries, callmeback.MaxDeliveryAttempts)
		if status != callmeback.DeliveryPending {
			m.queued = append(m.queued[:i], m.queued[i+1:]...)
		}
		return status, nil
	}
	return "", callmeback.ErrDeliveryNotFound
}

func (m *memForwards) FindForwardsByUser(_ context.Context, userID string) ([]*callmeback.Forward, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*callmeback.Forward
	for _, f := range m.byID {
		if f.UserID == userID {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *memForwards) FindForward(_ context.Context, id, userID string) (*callmeback.Forward, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.byID[id]
	if f == nil || f.UserID != userID {
		return nil, callmeback.ErrForwardNotFound
	}
	return f, nil
}

func (m *memForwards) DeleteForward(_ context.Context, id, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.byID[id]
	if f == nil || f.UserID != userID || f.DeletedAt != nil {
		return callmeback.ErrForwardNotFound
	}
	now := time.Now()
	f.DeletedAt = &now
	return nil
}

func (m *memForwards) FindDeliveries(context.Context, string) ([]*callmeback.Delivery, error) {
	return nil, nil
}

func newTestServer(db stubDB) *testServer {
	frontend := fstest.MapFS{
		"index.html":    {Data: []byte("<html>spa</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
	ts := &testServer{
		Server:    NewServer(":0", frontend, slog.New(slog.DiscardHandler)),
		auth:      &stubAuth{},
		sessions:  &memSessions{byHash: map[string]*callmeback.Session{}},
		endpoints: &memEndpoints{endpoints: map[string]*callmeback.Endpoint{}, callbacks: map[string][]*callmeback.Callback{}},
		forwards:  &memForwards{byID: map[string]*callmeback.Forward{}},
	}
	ts.PublicURL = testPublicURL
	ts.Database = db
	ts.TxManager = stubTx{}
	ts.SignInService = ts.auth
	ts.SignOutService = ts.auth
	ts.SessionService = ts.sessions
	ts.EndpointService = ts.endpoints
	ts.CallbackService = ts.endpoints
	ts.ForwardService = ts.forwards
	return ts
}

// response is what a test request got.
type response struct {
	*http.Response
	body string
}

// do sends req and reads the whole response.
func (ts *testServer) do(t *testing.T, req *http.Request) response {
	t.Helper()
	resp, err := ts.app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return response{resp, string(body)}
}

// request builds a request with a JSON body (when body isn't "") and, when
// token isn't "", the session cookie.
func request(method, path, body, token string) *http.Request {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	}
	return req
}

// signIn signs email in with an email code and returns the session token.
func (ts *testServer) signIn(t *testing.T, email string) string {
	t.Helper()
	resp := ts.do(t, request("POST", "/api/auth/email/verify", `{"email":"`+email+`","code":"123456"}`, ""))
	c := cookie(resp, sessionCookie)
	if resp.StatusCode != 200 || c == nil || c.Value == "" {
		t.Fatalf("sign in: %d %s", resp.StatusCode, resp.body)
	}
	return c.Value
}

// cookie returns the cookie name the response set, or nil.
func cookie(resp response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func get(t *testing.T, s *testServer, path string) (int, string) {
	t.Helper()
	resp := s.do(t, request("GET", path, "", ""))
	return resp.StatusCode, resp.body
}
