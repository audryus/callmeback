package http

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/audryus/callmeback"
)

func TestEmailCodesAreRateLimitedPerClient(t *testing.T) {
	ts := newTestServer(stubDB{})
	send := func(ip string) int {
		req := request("POST", "/api/auth/email", `{"email":"ana@example.com"}`, "")
		req.RemoteAddr = ip + ":1234"
		return ts.do(t, req).StatusCode
	}
	for i := range emailCodesPerMinute {
		if code := send("203.0.113.1"); code != 204 {
			t.Fatalf("request %d: %d", i, code)
		}
	}
	if code := send("203.0.113.1"); code != 429 {
		t.Errorf("over the limit: %d", code)
	}
}

func TestCapturesAreRateLimitedPerEndpoint(t *testing.T) {
	ts := newTestServer(stubDB{})
	noisy := ts.createEndpoint(t, ts.signIn(t, "ana@example.com"), "")
	quiet := ts.createEndpoint(t, ts.signIn(t, "bob@example.com"), "")
	for range callmeback.CapturesPerMinute {
		ts.do(t, httptest.NewRequest("POST", "/c/"+noisy.ID, nil))
	}
	resp := ts.do(t, httptest.NewRequest("POST", "/c/"+noisy.ID, nil))
	if resp.StatusCode != 429 || !strings.Contains(resp.body, "TOO_MANY_REQUESTS") || resp.Header.Get("Retry-After") == "" {
		t.Errorf("noisy endpoint: %d %s", resp.StatusCode, resp.body)
	}
	if code := ts.do(t, httptest.NewRequest("POST", "/c/"+quiet.ID, nil)).StatusCode; code != 200 {
		t.Errorf("another endpoint was limited too: %d", code)
	}
}

func TestHashedAssetsAreCachedButIndexIsNot(t *testing.T) {
	ts := newTestServer(stubDB{})
	asset := ts.do(t, request("GET", "/assets/app.js", "", ""))
	if !strings.Contains(asset.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("asset Cache-Control %q", asset.Header.Get("Cache-Control"))
	}
	for _, path := range []string{"/", "/app"} {
		if cc := ts.do(t, request("GET", path, "", "")).Header.Get("Cache-Control"); strings.Contains(cc, "immutable") {
			t.Errorf("%s cached: %q", path, cc)
		}
	}
}

func TestPagesCannotBeFramed(t *testing.T) {
	ts := newTestServer(stubDB{})
	csp := ts.do(t, request("GET", "/", "", "")).Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("CSP %q", csp)
	}
}
