package http

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/audryus/callmeback"
)

func TestEmailCodeSignsInWithAnHttpOnlyStrictCookieScopedToTheAPI(t *testing.T) {
	ts := newTestServer(stubDB{})
	resp := ts.do(t, request("POST", "/api/auth/email/verify", `{"email":" ana@example.com ","code":"123456"}`, ""))
	if resp.StatusCode != 200 || !strings.Contains(resp.body, `"email":"ana@example.com"`) {
		t.Fatalf("%d %s", resp.StatusCode, resp.body)
	}
	c := cookie(resp, sessionCookie)
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/api" {
		t.Fatalf("session cookie %+v", c)
	}

	me := ts.do(t, request("GET", "/api/auth/me", "", c.Value))
	if me.StatusCode != 200 || !strings.Contains(me.body, `"email":"ana@example.com"`) {
		t.Errorf("me: %d %s", me.StatusCode, me.body)
	}
}

func TestSignInRefusesMalformedEmailsAndCodes(t *testing.T) {
	ts := newTestServer(stubDB{})
	for _, body := range []string{
		`{"email":"Ana <ana@example.com>","code":"123456"}`,
		`{"email":"ana@localhost","code":"123456"}`,
		`{"email":"ana@example.com","code":"12ab56"}`,
		`not json`,
	} {
		resp := ts.do(t, request("POST", "/api/auth/email/verify", body, ""))
		if resp.StatusCode != 400 || !strings.Contains(resp.body, callmeback.CodeInvalidRequest) {
			t.Errorf("%s: %d %s", body, resp.StatusCode, resp.body)
		}
	}
	if resp := ts.do(t, request("POST", "/api/auth/email", `{"email":"nope"}`, "")); resp.StatusCode != 400 {
		t.Errorf("send code to a bad email: %d", resp.StatusCode)
	}
}

func TestWrongEmailCodeIsRefused(t *testing.T) {
	ts := newTestServer(stubDB{})
	resp := ts.do(t, request("POST", "/api/auth/email/verify", `{"email":"ana@example.com","code":"000000"}`, ""))
	if resp.StatusCode != 401 || !strings.Contains(resp.body, callmeback.CodeInvalidCode) || cookie(resp, sessionCookie) != nil {
		t.Errorf("%d %s", resp.StatusCode, resp.body)
	}
}

func TestAPIRequiresSignIn(t *testing.T) {
	ts := newTestServer(stubDB{})
	for _, path := range []string{"/api/auth/me", "/api/endpoints"} {
		resp := ts.do(t, request("GET", path, "", ""))
		if resp.StatusCode != 401 || !strings.Contains(resp.body, callmeback.CodeSignInRequired) {
			t.Errorf("%s: %d %s", path, resp.StatusCode, resp.body)
		}
	}
}

func TestUnknownSessionTokenIsClearedFromTheBrowser(t *testing.T) {
	ts := newTestServer(stubDB{})
	resp := ts.do(t, request("GET", "/api/auth/me", "", "forged"))
	if c := cookie(resp, sessionCookie); resp.StatusCode != 401 || c == nil || c.MaxAge >= 0 {
		t.Errorf("%d, cookie %+v", resp.StatusCode, c)
	}
}

func TestSessionAboutToExpireIsRefreshed(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	for _, s := range ts.sessions.byHash {
		s.AccessExpiresAt = time.Now().Add(10 * time.Second)
	}
	if resp := ts.do(t, request("GET", "/api/auth/me", "", token)); resp.StatusCode != 200 {
		t.Fatalf("%d %s", resp.StatusCode, resp.body)
	}
	if ts.auth.refreshed != 1 {
		t.Errorf("refreshed %d times", ts.auth.refreshed)
	}
	if s, _ := ts.sessions.FindSession(t.Context(), callmeback.HashToken(token)); s.AccessToken != "refreshed" {
		t.Error("refreshed tokens not stored")
	}
}

func TestSessionWhoseRefreshSupabaseRefusesEnds(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	for _, s := range ts.sessions.byHash {
		s.AccessExpiresAt = time.Now()
	}
	ts.auth.refreshErr = callmeback.ErrUnauthorized

	if resp := ts.do(t, request("GET", "/api/auth/me", "", token)); resp.StatusCode != 401 {
		t.Fatalf("%d %s", resp.StatusCode, resp.body)
	}
	if _, err := ts.sessions.FindSession(t.Context(), callmeback.HashToken(token)); !errors.Is(err, callmeback.ErrUnauthorized) {
		t.Error("refused session kept")
	}
}

func TestSignOutEndsBothSessionsAndClearsTheCookie(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")

	resp := ts.do(t, request("POST", "/api/auth/signout", "", token))
	if c := cookie(resp, sessionCookie); resp.StatusCode != 204 || c == nil || c.MaxAge >= 0 {
		t.Fatalf("%d, cookie %+v", resp.StatusCode, c)
	}
	if len(ts.auth.signedOut) != 1 || ts.auth.signedOut[0] != "access" {
		t.Errorf("supabase sign-outs: %v", ts.auth.signedOut)
	}
	if resp := ts.do(t, request("GET", "/api/auth/me", "", token)); resp.StatusCode != 401 {
		t.Errorf("token still works: %d", resp.StatusCode)
	}
	if resp := ts.do(t, request("POST", "/api/auth/signout", "", token)); resp.StatusCode != 204 {
		t.Errorf("second sign-out: %d", resp.StatusCode)
	}
}

// oauthStart starts a sign-in with provider and returns the response.
func oauthStart(t *testing.T, ts *testServer, query string) response {
	t.Helper()
	return ts.do(t, request("GET", "/api/auth/oauth/"+query, "", ""))
}

func TestOAuthSignInSendsTheBrowserToTheProviderWithPKCE(t *testing.T) {
	ts := newTestServer(stubDB{})
	resp := oauthStart(t, ts, "github?return_to=/app/e/x")
	if resp.StatusCode != 302 {
		t.Fatalf("%d %s", resp.StatusCode, resp.body)
	}
	to, _ := url.Parse(resp.Header.Get("Location"))
	if to.Query().Get("provider") != "github" || to.Query().Get("redirect_to") != testPublicURL+"/api/auth/callback" ||
		to.Query().Get("code_challenge") == "" {
		t.Errorf("redirect to %s", to)
	}
	c := cookie(resp, oauthCookie)
	if c == nil || c.SameSite != http.SameSiteLaxMode || c.Path != oauthCallbackPath || !c.HttpOnly {
		t.Errorf("oauth cookie %+v", c)
	}
	if resp := oauthStart(t, ts, "myspace"); resp.StatusCode != 400 {
		t.Errorf("unknown provider: %d", resp.StatusCode)
	}
}

// oauthCallback starts a sign-in returning to returnTo, then comes back
// with query, as the provider would.
func oauthCallback(t *testing.T, ts *testServer, returnTo, query string) response {
	t.Helper()
	start := oauthStart(t, ts, "google?return_to="+url.QueryEscape(returnTo))
	req := request("GET", "/api/auth/callback?"+query, "", "")
	req.AddCookie(cookie(start, oauthCookie))
	return ts.do(t, req)
}

func TestOAuthCallbackSignsInAndReturnsToThePage(t *testing.T) {
	ts := newTestServer(stubDB{})
	resp := oauthCallback(t, ts, "/app/e/x", "code=good")
	if resp.StatusCode != 302 || resp.Header.Get("Location") != testPublicURL+"/app/e/x" {
		t.Fatalf("%d to %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	if c := cookie(resp, sessionCookie); c == nil || c.Value == "" {
		t.Error("no session cookie")
	}
	if ts.auth.lastVerifer == "" {
		t.Error("code exchanged without the verifier")
	}
}

func TestOAuthNeverReturnsToAnotherSite(t *testing.T) {
	ts := newTestServer(stubDB{})
	for _, returnTo := range []string{"//evil.com", "/\\evil.com", "https://evil.com", "evil"} {
		resp := oauthCallback(t, ts, returnTo, "code=good")
		if got := resp.Header.Get("Location"); got != testPublicURL+"/app" {
			t.Errorf("return_to %q went to %s", returnTo, got)
		}
	}
}

func TestFailedOAuthReturnsToSignInWithTheReason(t *testing.T) {
	ts := newTestServer(stubDB{})
	for query, code := range map[string]string{
		"error=access_denied": callmeback.CodeSignInFailed,
		"code=bad":            callmeback.CodeInvalidCode,
	} {
		resp := oauthCallback(t, ts, "/app", query)
		to, _ := url.Parse(resp.Header.Get("Location"))
		if resp.StatusCode != 302 || to.Path != "/signin" || to.Query().Get("auth_error") != code {
			t.Errorf("%s: %d to %s", query, resp.StatusCode, to)
		}
		if cookie(resp, sessionCookie) != nil {
			t.Errorf("%s: signed in", query)
		}
	}
}

// The visitor chose a language before going to the provider; a failure
// brings them back to the sign-in page in that language, still headed where
// they were going.
func TestFailedOAuthKeepsTheVisitorsLanguage(t *testing.T) {
	ts := newTestServer(stubDB{})
	for returnTo, signIn := range map[string]string{
		"/pt-BR/app":         "/pt-BR/signin",
		"/de/e/abc?tab=body": "/de/signin",
		"/app":               "/signin",
		"/devices":           "/signin", // not /de: only a whole segment is a language
	} {
		resp := oauthCallback(t, ts, returnTo, "error=access_denied")
		to, _ := url.Parse(resp.Header.Get("Location"))
		if to.Path != signIn || to.Query().Get("return_to") != returnTo {
			t.Errorf("from %s: went to %s", returnTo, to)
		}
	}
}

func TestCrossOriginWritesToTheAPIAreRefused(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")

	req := request("POST", "/api/endpoints", `{}`, token)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://evil.com")
	if resp := ts.do(t, req); resp.StatusCode != 403 {
		t.Errorf("cross-site: %d", resp.StatusCode)
	}

	req = request("POST", "/api/endpoints", `{}`, token)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if resp := ts.do(t, req); resp.StatusCode != 201 {
		t.Errorf("same-origin: %d %s", resp.StatusCode, resp.body)
	}
}

func newSelfHostedServer() *testServer {
	ts := newTestServer(stubDB{})
	ts.LocalUser = &callmeback.LocalUser
	return ts
}

func TestSelfHostedServerNeedsNoSignIn(t *testing.T) {
	ts := newSelfHostedServer()
	resp := ts.do(t, request("POST", "/api/endpoints", `{"name":"mine"}`, ""))
	if resp.StatusCode != 201 {
		t.Fatalf("create without a session: %d %s", resp.StatusCode, resp.body)
	}
	me := ts.do(t, request("GET", "/api/auth/me", "", ""))
	if me.StatusCode != 200 || !strings.Contains(me.body, `"self_hosted":true`) {
		t.Fatalf("me: %d %s", me.StatusCode, me.body)
	}
}

func TestSelfHostedServerHasNoSignInRoutes(t *testing.T) {
	ts := newSelfHostedServer()
	for _, req := range []*http.Request{
		request("POST", "/api/auth/email", `{"email":"ana@example.com"}`, ""),
		request("GET", "/api/auth/oauth/github", "", ""),
		request("POST", "/api/auth/signout", "", ""),
	} {
		if resp := ts.do(t, req); resp.StatusCode != 404 {
			t.Errorf("%s %s = %d, want 404", req.Method, req.URL.Path, resp.StatusCode)
		}
	}
}
