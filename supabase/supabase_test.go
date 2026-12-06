package supabase_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/audryus/callmeback"
	"github.com/audryus/callmeback/supabase"
)

// fakeAuth answers every request with status and body, remembering the last
// request and its body.
type fakeAuth struct {
	status int
	body   string
	req    *http.Request
	sent   map[string]any
}

func newFake(t *testing.T, status int, body string) (*fakeAuth, *supabase.Client) {
	f := &fakeAuth{status: status, body: body}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.req = r
		f.sent = nil
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &f.sent)
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, f.body)
	}))
	t.Cleanup(srv.Close)
	return f, supabase.NewClient(srv.URL+"/", "pk", slog.New(slog.DiscardHandler))
}

const sessionJSON = `{"access_token":"at","token_type":"bearer","expires_in":3600,
	"expires_at":1800000000,"refresh_token":"rt","user":{"id":"u1","email":"ana@x.com"}}`

func TestRightEmailCodeGivesTheUsersSession(t *testing.T) {
	f, c := newFake(t, 200, sessionJSON)

	s, err := c.VerifyEmailCode(context.Background(), "ana@x.com", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if s.AccessToken != "at" || s.RefreshToken != "rt" || s.User != (callmeback.User{ID: "u1", Email: "ana@x.com"}) ||
		!s.AccessExpiresAt.Equal(time.Unix(1800000000, 0)) {
		t.Errorf("session = %+v", s)
	}
	if f.req.URL.Path != "/auth/v1/verify" || f.sent["type"] != "email" || f.sent["token"] != "123456" ||
		f.req.Header.Get("apikey") != "pk" {
		t.Errorf("sent %s %v", f.req.URL, f.sent)
	}
}

// The first sign-in creates the account: there is no sign-up.
func TestEmailCodeIsSentToNewAndExistingAccounts(t *testing.T) {
	f, c := newFake(t, 200, `{}`)

	if err := c.SendEmailCode(context.Background(), "ana@x.com"); err != nil {
		t.Fatal(err)
	}
	if f.req.URL.Path != "/auth/v1/otp" || f.sent["email"] != "ana@x.com" || f.sent["create_user"] != true {
		t.Errorf("sent %s %v", f.req.URL, f.sent)
	}
}

func TestSupabaseRefusalsBecomeTheirApplicationErrors(t *testing.T) {
	for _, tt := range []struct {
		status int
		body   string
		want   error
	}{
		{403, `{"code":403,"error_code":"otp_expired","msg":"Token has expired or is invalid"}`, callmeback.ErrInvalidCode},
		{404, `{"code":404,"error_code":"flow_state_not_found","msg":"invalid flow state"}`, callmeback.ErrInvalidCode},
		{429, `{"code":429,"error_code":"over_email_send_rate_limit","msg":"wait"}`, callmeback.ErrTooManyRequests},
		{429, `not json`, callmeback.ErrTooManyRequests},
		{400, `{"code":400,"error_code":"validation_failed","msg":"bad email"}`, callmeback.ErrInvalidRequest},
	} {
		_, c := newFake(t, tt.status, tt.body)
		_, err := c.VerifyEmailCode(context.Background(), "ana@x.com", "123456")
		if !errors.Is(err, tt.want) {
			t.Errorf("%d %s: err = %v, want %v", tt.status, tt.body, err, tt.want)
		}
	}
}

// An unexplained failure is an outage, not the user's fault: it must not
// look like an application error.
func TestUnexplainedSupabaseFailureIsNotAnApplicationError(t *testing.T) {
	_, c := newFake(t, 500, `{"code":500,"error_code":"unexpected_failure","msg":"db down"}`)

	err := c.SendEmailCode(context.Background(), "ana@x.com")
	if _, ok := errors.AsType[*callmeback.Error](err); err == nil || ok {
		t.Errorf("err = %v", err)
	}
}

func TestAnswerWithoutASessionIsAnError(t *testing.T) {
	_, c := newFake(t, 200, `{"id":"u1","email":"ana@x.com"}`)

	if _, err := c.ExchangeOAuthCode(context.Background(), "code", "verifier"); err == nil {
		t.Error("no error")
	}
}

func TestOAuthCodeIsExchangedWithItsVerifier(t *testing.T) {
	f, c := newFake(t, 200, sessionJSON)

	s, err := c.ExchangeOAuthCode(context.Background(), "code", "verifier")
	if err != nil || s.User.ID != "u1" {
		t.Fatalf("session %+v, err %v", s, err)
	}
	if f.req.URL.Path != "/auth/v1/token" || f.req.URL.Query().Get("grant_type") != "pkce" ||
		f.sent["auth_code"] != "code" || f.sent["code_verifier"] != "verifier" {
		t.Errorf("sent %s %v", f.req.URL, f.sent)
	}
}

func TestOAuthURLAsksForPKCEAndMicrosoftForTheEmail(t *testing.T) {
	_, c := newFake(t, 200, "")

	for _, tt := range []struct {
		provider callmeback.Provider
		scopes   string
	}{{callmeback.ProviderGoogle, ""}, {callmeback.ProviderMicrosoft, "email"}} {
		u, err := url.Parse(c.OAuthURL(tt.provider, "https://api.x/cb", "chal"))
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if u.Path != "/auth/v1/authorize" || q.Get("provider") != string(tt.provider) ||
			q.Get("redirect_to") != "https://api.x/cb" || q.Get("code_challenge") != "chal" ||
			q.Get("code_challenge_method") != "s256" || q.Get("scopes") != tt.scopes {
			t.Errorf("url = %s", u)
		}
	}
}

func TestRefreshReplacesTheTokens(t *testing.T) {
	f, c := newFake(t, 200, sessionJSON)
	s := &callmeback.Session{ID: "s1", User: callmeback.User{ID: "u1", Email: "old@x.com"},
		AccessToken: "old-at", RefreshToken: "old-rt"}

	if err := c.Refresh(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	if s.ID != "s1" || s.AccessToken != "at" || s.RefreshToken != "rt" || s.User.Email != "ana@x.com" ||
		!s.AccessExpiresAt.Equal(time.Unix(1800000000, 0)) {
		t.Errorf("session = %+v", s)
	}
	if f.req.URL.Query().Get("grant_type") != "refresh_token" || f.sent["refresh_token"] != "old-rt" {
		t.Errorf("sent %s %v", f.req.URL, f.sent)
	}
}

// Supabase ended the session (signed out elsewhere, user banned or deleted):
// ours must end too.
func TestRefusedRefreshIsUnauthorized(t *testing.T) {
	for _, body := range []string{
		`{"code":400,"error_code":"refresh_token_not_found","msg":"Invalid Refresh Token: Refresh Token Not Found"}`,
		`{"code":400,"error_code":"refresh_token_already_used","msg":"Invalid Refresh Token: Already Used"}`,
		`{"code":403,"error_code":"user_banned","msg":"User is banned"}`,
	} {
		_, c := newFake(t, 400, body)
		s := &callmeback.Session{User: callmeback.User{ID: "u1"}, RefreshToken: "rt"}
		if err := c.Refresh(context.Background(), s); !errors.Is(err, callmeback.ErrUnauthorized) {
			t.Errorf("%s: err = %v", body, err)
		}
	}
}

func TestRefreshForAnotherUserIsRefused(t *testing.T) {
	_, c := newFake(t, 200, sessionJSON)
	s := &callmeback.Session{User: callmeback.User{ID: "u2"}, AccessToken: "old-at", RefreshToken: "old-rt"}

	if err := c.Refresh(context.Background(), s); err == nil || s.AccessToken != "old-at" {
		t.Errorf("err = %v, session = %+v", err, s)
	}
}

func TestSignOutEndsOnlyThisSession(t *testing.T) {
	f, c := newFake(t, 204, "")

	if err := c.SignOut(context.Background(), "at"); err != nil {
		t.Fatal(err)
	}
	if f.req.URL.Path != "/auth/v1/logout" || f.req.URL.Query().Get("scope") != "local" ||
		f.req.Header.Get("Authorization") != "Bearer at" {
		t.Errorf("sent %s", f.req.URL)
	}
}

// A retried or late sign-out must still succeed.
func TestSigningOutAnEndedSessionSucceeds(t *testing.T) {
	_, c := newFake(t, 403, `{"code":403,"error_code":"session_not_found","msg":"gone"}`)

	if err := c.SignOut(context.Background(), "at"); err != nil {
		t.Error(err)
	}
}

// localClient is a client of the Supabase in .env; the test is skipped
// without it (run with: set -a; . ./.env; set +a; go test ./supabase).
func localClient(t *testing.T) *supabase.Client {
	url := os.Getenv("CALLMEBACK_SUPABASE_URL")
	key := os.Getenv("CALLMEBACK_SUPABASE_PUBLISHABLE_KEY")
	if url == "" || key == "" {
		t.Skip("CALLMEBACK_SUPABASE_URL or CALLMEBACK_SUPABASE_PUBLISHABLE_KEY not set")
	}
	return supabase.NewClient(url, key, slog.New(slog.DiscardHandler))
}

// The real Supabase speaks the errors errorsByCode expects. Only requests
// without side effects: nothing is sent and no account is made.
func TestRealSupabaseRefusesUnknownCodesAndTokens(t *testing.T) {
	c := localClient(t)
	ctx := context.Background()

	if _, err := c.VerifyEmailCode(ctx, "nobody@example.com", "000000"); !errors.Is(err, callmeback.ErrInvalidCode) {
		t.Errorf("wrong email code: err = %v", err)
	}
	if _, err := c.ExchangeOAuthCode(ctx, "00000000-0000-0000-0000-000000000000", strings.Repeat("a", 43)); !errors.Is(err, callmeback.ErrInvalidCode) {
		t.Errorf("unknown oauth code: err = %v", err)
	}
	for _, token := range []string{"not-a-refresh-token", "abcdefghijkl"} {
		s := &callmeback.Session{User: callmeback.User{ID: "u1"}, RefreshToken: token}
		if err := c.Refresh(ctx, s); !errors.Is(err, callmeback.ErrUnauthorized) {
			t.Errorf("refresh token %q: err = %v", token, err)
		}
	}
}

func TestMalformedStoredRefreshTokenEndsTheSession(t *testing.T) {
	_, c := newFake(t, 400, `{"code":400,"error_code":"validation_failed","msg":"Refresh token is not valid"}`)
	s := &callmeback.Session{User: callmeback.User{ID: "u1"}, RefreshToken: "x"}

	err := c.Refresh(context.Background(), s)
	if !errors.Is(err, callmeback.ErrUnauthorized) || errors.Is(err, callmeback.ErrInvalidRequest) {
		t.Errorf("err = %v, want only ErrUnauthorized", err)
	}
}
