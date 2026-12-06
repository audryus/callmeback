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
	e := ts.createEndpoint(t, token, "")

	f := ts.createForward(t, token, `{"endpoint_id":"`+e.ID+`","name":"prod","url":"https://api.example.com/hooks",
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
	e := ts.createEndpoint(t, owner, "")
	f := ts.createForward(t, owner, `{"endpoint_id":"`+e.ID+`","url":"https://api.example.com/hooks"}`)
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
}

func TestForwardRefusesPrivateURLsAndInjectedHeaders(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	e := ts.createEndpoint(t, token, "")

	for body, code := range map[string]string{
		`{"endpoint_id":"` + e.ID + `","url":"http://169.254.169.254/latest/meta-data"}`:                                  callmeback.CodeInvalidURL,
		`{"endpoint_id":"` + e.ID + `","url":"https://x.example","headers":[{"name":"X-Key","value":"a\r\nX-Admin: 1"}]}`: callmeback.CodeInvalidHeader,
	} {
		resp := ts.do(t, request("POST", "/api/forwards", body, token))
		if resp.StatusCode != 400 || !strings.Contains(resp.body, code) {
			t.Errorf("%s: %d %s, want 400 %s", body, resp.StatusCode, resp.body, code)
		}
	}
}
