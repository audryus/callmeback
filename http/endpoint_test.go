package http

import (
	"encoding/json"
	"strings"
	"testing"
	"uuid"

	"github.com/audryus/callmeback"
)

// createEndpoint creates an endpoint for token's user and returns it.
func (ts *testServer) createEndpoint(t *testing.T, token, body string) endpointResponse {
	t.Helper()
	resp := ts.do(t, request("POST", "/api/endpoints", body, token))
	if resp.StatusCode != 201 {
		t.Fatalf("create endpoint: %d %s", resp.StatusCode, resp.body)
	}
	var e endpointResponse
	if err := json.Unmarshal([]byte(resp.body), &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestNewEndpointGivesTheURLToPasteIntoTheSender(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	e := ts.createEndpoint(t, token, `{"name":"  stripe  "}`)
	if e.URL != testPublicURL+"/c/"+e.ID || e.Name != "stripe" {
		t.Errorf("%+v", e)
	}
	if unnamed := ts.createEndpoint(t, token, ""); unnamed.Name != "" {
		t.Errorf("unnamed: %+v", unnamed)
	}

	resp := ts.do(t, request("GET", "/api/endpoints", "", token))
	if resp.StatusCode != 200 || strings.Count(resp.body, `"url"`) != 2 {
		t.Errorf("list: %d %s", resp.StatusCode, resp.body)
	}
}

func TestEndpointNameIsLimited(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	name := strings.Repeat("é", callmeback.MaxEndpointName+1)
	if resp := ts.do(t, request("POST", "/api/endpoints", `{"name":"`+name+`"}`, token)); resp.StatusCode != 400 {
		t.Errorf("%d %s", resp.StatusCode, resp.body)
	}
}

func TestOtherUsersEndpointsLookMissing(t *testing.T) {
	ts := newTestServer(stubDB{})
	e := ts.createEndpoint(t, ts.signIn(t, "ana@example.com"), "")
	bob := ts.signIn(t, "bob@example.com")

	for _, r := range []struct{ method, path string }{
		{"GET", "/api/endpoints/" + e.ID},
		{"DELETE", "/api/endpoints/" + e.ID},
		{"GET", "/api/endpoints/" + e.ID + "/callbacks"},
		{"DELETE", "/api/endpoints/" + e.ID + "/callbacks"},
		{"GET", "/api/endpoints/" + e.ID + "/callbacks/" + uuid.NewV7().String()},
	} {
		resp := ts.do(t, request(r.method, r.path, "", bob))
		if resp.StatusCode != 404 || !strings.Contains(resp.body, callmeback.CodeEndpointNotFound) {
			t.Errorf("%s %s: %d %s", r.method, r.path, resp.StatusCode, resp.body)
		}
	}
	if resp := ts.do(t, request("GET", "/api/endpoints/"+e.ID, "", "")); resp.StatusCode != 401 {
		t.Errorf("signed out: %d", resp.StatusCode)
	}
}

func TestMalformedIDsAreNotFound(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	e := ts.createEndpoint(t, token, "")
	for _, path := range []string{"/api/endpoints/nope", "/api/endpoints/" + e.ID + "/callbacks/nope"} {
		if resp := ts.do(t, request("GET", path, "", token)); resp.StatusCode != 404 {
			t.Errorf("%s: %d %s", path, resp.StatusCode, resp.body)
		}
	}
	if resp := ts.do(t, request("GET", "/api/endpoints/"+e.ID+"/callbacks?after=nope", "", token)); resp.StatusCode != 400 {
		t.Errorf("bad after: %d", resp.StatusCode)
	}
}

func TestDeletedEndpointStopsCapturing(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	e := ts.createEndpoint(t, token, "")
	if resp := ts.do(t, request("DELETE", "/api/endpoints/"+e.ID, "", token)); resp.StatusCode != 204 {
		t.Fatalf("delete: %d %s", resp.StatusCode, resp.body)
	}
	if resp := ts.do(t, request("POST", "/c/"+e.ID, `{}`, "")); resp.StatusCode != 404 {
		t.Errorf("capture after delete: %d", resp.StatusCode)
	}
}
