package http

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/audryus/callmeback"
)

func (ts *testServer) createForward(t *testing.T, token, body string) forwardResponse {
	t.Helper()
	resp := ts.do(t, request("POST", "/api/forwards", body, token))
	if resp.StatusCode != 201 {
		t.Fatalf("create forward: %d %s", resp.StatusCode, resp.body)
	}
	var f forwardResponse
	if err := json.Unmarshal([]byte(resp.body), &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestForwardHeaderValuesNeverGoBackToTheBrowser(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")

	f := ts.createForward(t, token, `{"name":"prod","url":"https://api.example.com/hooks",
		"headers":[{"name":"Authorization","value":"Bearer top-secret"}]}`)

	if f.IdempotencyHeader != callmeback.DefaultIdempotencyHeader || len(f.HeaderNames) != 1 || f.HeaderNames[0] != "Authorization" {
		t.Errorf("forward = %+v", f)
	}
	for _, path := range []string{"/api/forwards", "/api/forwards/" + f.ID} {
		resp := ts.do(t, request("GET", path, "", token))
		if resp.StatusCode != 200 || strings.Contains(resp.body, "top-secret") {
			t.Errorf("GET %s: %d %s", path, resp.StatusCode, resp.body)
		}
	}
	if stored := ts.forwards.byID[f.ID]; stored.Headers[0].Value != "Bearer top-secret" {
		t.Errorf("the value was not kept for sending: %+v", stored.Headers)
	}
}

func TestOnlyTheOwnerSeesOrDeletesAForward(t *testing.T) {
	ts := newTestServer(stubDB{})
	owner := ts.signIn(t, "ana@example.com")
	f := ts.createForward(t, owner, `{"url":"https://api.example.com/hooks"}`)
	other := ts.signIn(t, "bob@example.com")

	for _, method := range []string{"GET", "DELETE"} {
		resp := ts.do(t, request(method, "/api/forwards/"+f.ID, "", other))
		if resp.StatusCode != 404 || !strings.Contains(resp.body, callmeback.CodeForwardNotFound) {
			t.Errorf("%s by another user: %d %s", method, resp.StatusCode, resp.body)
		}
	}
	if resp := ts.do(t, request("GET", "/api/forwards/"+f.ID, "", "")); resp.StatusCode != 401 {
		t.Errorf("GET signed out: %d", resp.StatusCode)
	}
	if resp := ts.do(t, request("DELETE", "/api/forwards/"+f.ID, "", owner)); resp.StatusCode != 204 {
		t.Errorf("DELETE by owner: %d %s", resp.StatusCode, resp.body)
	}
	// Deleting is soft: the callback and its history stay readable.
	resp := ts.do(t, request("GET", "/api/forwards/"+f.ID, "", owner))
	if resp.StatusCode != 200 || !strings.Contains(resp.body, `"deleted_at":"`) {
		t.Errorf("GET after DELETE: %d %s, want 200 with deleted_at", resp.StatusCode, resp.body)
	}
}

func TestCallbackReceivesOnItsOwnURL(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	f := ts.createForward(t, token, `{"url":"https://api.example.com/hooks"}`)

	resp := ts.do(t, request("POST", "/f/"+f.ID+"/orders?x=1", `{"ok":true}`, ""))
	if resp.StatusCode != 200 {
		t.Fatalf("receive: %d %s", resp.StatusCode, resp.body)
	}
	received := ts.forwards.received
	if len(received) != 1 {
		t.Fatalf("received %d requests, want 1", len(received))
	}
	if r := received[0]; r.Method != "POST" || r.Path != "/orders" || r.Query != "x=1" || string(r.Body) != `{"ok":true}` {
		t.Errorf("received = %+v", r)
	}

	// Deleting stops the URL.
	if resp := ts.do(t, request("DELETE", "/api/forwards/"+f.ID, "", token)); resp.StatusCode != 204 {
		t.Fatalf("delete: %d %s", resp.StatusCode, resp.body)
	}
	if resp := ts.do(t, request("POST", "/f/"+f.ID, "", "")); resp.StatusCode != 404 {
		t.Errorf("receive after delete: %d, want 404", resp.StatusCode)
	}
	if resp := ts.do(t, request("POST", "/f/00000000-0000-4000-8000-000000000000", "", "")); resp.StatusCode != 404 {
		t.Errorf("unknown callback: %d, want 404", resp.StatusCode)
	}
}

func TestForwardRefusesPrivateURLsAndInjectedHeaders(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")

	for body, code := range map[string]string{
		`{"url":"http://169.254.169.254/latest/meta-data"}`:                                  callmeback.CodeInvalidURL,
		`{"url":"https://x.example","headers":[{"name":"X-Key","value":"a\r\nX-Admin: 1"}]}`: callmeback.CodeInvalidHeader,
	} {
		resp := ts.do(t, request("POST", "/api/forwards", body, token))
		if resp.StatusCode != 400 || !strings.Contains(resp.body, code) {
			t.Errorf("%s: %d %s, want 400 %s", body, resp.StatusCode, resp.body, code)
		}
	}
}

func TestALocalhostCallbackIsHandedToItsOwnersBrowser(t *testing.T) {
	ts := newTestServer(stubDB{})
	owner := ts.signIn(t, "ana@example.com")
	f := ts.createForward(t, owner, `{"url":"http://localhost:3000/hooks",
		"headers":[{"name":"Authorization","value":"Bearer dev-key"}]}`)
	if !f.ViaBrowser {
		t.Fatalf("a localhost callback is not marked as sent by the browser: %+v", f)
	}
	if resp := ts.do(t, request("POST", "/f/"+f.ID+"/orders?x=1", `{"ok":true}`, "")); resp.StatusCode != 200 {
		t.Fatalf("receive: %d %s", resp.StatusCode, resp.body)
	}

	// Another user's tab gets nothing.
	other := ts.signIn(t, "bob@example.com")
	if resp := ts.do(t, request("POST", "/api/deliveries/claim", "", other)); !strings.Contains(resp.body, `"deliveries":[]`) {
		t.Errorf("another user claimed: %d %s", resp.StatusCode, resp.body)
	}

	resp := ts.do(t, request("POST", "/api/deliveries/claim", "", owner))
	var got struct{ Deliveries []browserRequest }
	if err := json.Unmarshal([]byte(resp.body), &got); err != nil || len(got.Deliveries) != 1 {
		t.Fatalf("claim: %d %s", resp.StatusCode, resp.body)
	}
	d := got.Deliveries[0]
	headers := map[string]string{}
	for _, h := range d.Headers {
		headers[h[0]] = h[1]
	}
	// The owner's browser sends it as the server would: path, query, the
	// fixed header (its value too: the browser sends it), the idempotency key.
	if d.Method != "POST" || d.URL != "http://localhost:3000/hooks/orders?x=1" || d.Body != "eyJvayI6dHJ1ZX0=" ||
		headers["Authorization"] != "Bearer dev-key" || headers[callmeback.DefaultIdempotencyHeader] == "" {
		t.Errorf("delivery = %+v", d)
	}

	// Only the owner reports attempts; a 2xx delivers.
	path := "/api/deliveries/" + d.ID + "/attempts"
	if resp := ts.do(t, request("POST", path, `{"status_code":204}`, other)); resp.StatusCode != 404 {
		t.Errorf("attempt by another user: %d %s", resp.StatusCode, resp.body)
	}
	if resp := ts.do(t, request("POST", path, `{"status_code":503,"duration_ms":12}`, owner)); !strings.Contains(resp.body, `"status":"pending"`) {
		t.Errorf("a 503 is not retried: %d %s", resp.StatusCode, resp.body)
	}
	if resp := ts.do(t, request("POST", path, `{"status_code":204,"response_body":"ok"}`, owner)); !strings.Contains(resp.body, `"status":"delivered"`) {
		t.Errorf("a 204 is not delivered: %d %s", resp.StatusCode, resp.body)
	}
	if resp := ts.do(t, request("POST", path, `{"status_code":204}`, owner)); resp.StatusCode != 404 {
		t.Errorf("attempt on a finished delivery: %d %s", resp.StatusCode, resp.body)
	}
}

func TestABrowserCannotReportANonsenseAttempt(t *testing.T) {
	ts := newTestServer(stubDB{})
	owner := ts.signIn(t, "ana@example.com")
	path := "/api/deliveries/00000000-0000-4000-8000-000000000000/attempts"
	for _, body := range []string{`{"status_code":42}`, `{"status_code":200,"duration_ms":-1}`, `{"status_code":200,"duration_ms":3600000}`,
		// 2^58 + 1000 ms wraps to one second once multiplied into nanoseconds.
		`{"status_code":200,"duration_ms":288230376151712744}`, `nope`} {
		if resp := ts.do(t, request("POST", path, body, owner)); resp.StatusCode != 400 {
			t.Errorf("%s: %d %s, want 400", body, resp.StatusCode, resp.body)
		}
	}
}

func TestTruncateKeepsWholeCharacters(t *testing.T) {
	if got := truncate("aé", 2); got != "a" {
		t.Errorf("truncate = %q, want %q", got, "a")
	}
	if got := truncate("abc", 5); got != "abc" {
		t.Errorf("truncate = %q", got)
	}
}
