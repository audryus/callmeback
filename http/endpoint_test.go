package http

import (
	"encoding/json"
	"strings"
	"testing"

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
	if e.URL != testPublicURL+"/c/"+e.ID || e.Name != "stripe" || !e.Owner {
		t.Errorf("%+v", e)
	}

	resp := ts.do(t, request("GET", "/api/endpoints", "", token))
	if resp.StatusCode != 200 || strings.Count(resp.body, `"url"`) != 1 {
		t.Errorf("list: %d %s", resp.StatusCode, resp.body)
	}
}

func TestFreeUserHasOneEndpoint(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	e := ts.createEndpoint(t, token, "")

	resp := ts.do(t, request("POST", "/api/endpoints", "", token))
	if resp.StatusCode != 409 || !strings.Contains(resp.body, callmeback.CodeEndpointLimit) {
		t.Fatalf("second endpoint: %d %s", resp.StatusCode, resp.body)
	}

	// Deleting it frees the slot.
	if resp := ts.do(t, request("DELETE", "/api/endpoints/"+e.ID, "", token)); resp.StatusCode != 204 {
		t.Fatalf("delete: %d %s", resp.StatusCode, resp.body)
	}
	ts.createEndpoint(t, token, "")
}

func TestEndpointNameIsLimited(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	name := strings.Repeat("é", callmeback.MaxEndpointName+1)
	if resp := ts.do(t, request("POST", "/api/endpoints", `{"name":"`+name+`"}`, token)); resp.StatusCode != 400 {
		t.Errorf("%d %s", resp.StatusCode, resp.body)
	}
}

func TestAnyoneWithTheLinkReadsAnEndpoint(t *testing.T) {
	ts := newTestServer(stubDB{})
	e := ts.createEndpoint(t, ts.signIn(t, "ana@example.com"), "")
	cb := ts.do(t, request("POST", "/c/"+e.ID, `{"paid":true}`, ""))
	var captured struct{ ID string }
	if err := json.Unmarshal([]byte(cb.body), &captured); err != nil {
		t.Fatal(err)
	}
	bob := ts.signIn(t, "bob@example.com")

	for _, token := range []string{"", bob} { // signed out, another user
		for _, path := range []string{
			"/api/endpoints/" + e.ID,
			"/api/endpoints/" + e.ID + "/callbacks",
			"/api/endpoints/" + e.ID + "/callbacks/" + captured.ID,
		} {
			resp := ts.do(t, request("GET", path, "", token))
			if resp.StatusCode != 200 {
				t.Errorf("%q GET %s: %d %s", token, path, resp.StatusCode, resp.body)
			}
			if strings.Contains(resp.body, `"owner":true`) {
				t.Errorf("%q GET %s: says owner", token, path)
			}
		}
	}
	if resp := ts.do(t, request("GET", "/api/endpoints/"+e.ID+"/callbacks/"+captured.ID, "", "")); !strings.Contains(resp.body, `{\"paid\":true}`) {
		t.Errorf("body not shown: %s", resp.body)
	}
}

func TestOnlyTheOwnerClearsOrDeletesAnEndpoint(t *testing.T) {
	ts := newTestServer(stubDB{})
	e := ts.createEndpoint(t, ts.signIn(t, "ana@example.com"), "")
	bob := ts.signIn(t, "bob@example.com")

	for _, path := range []string{"/api/endpoints/" + e.ID, "/api/endpoints/" + e.ID + "/callbacks"} {
		if resp := ts.do(t, request("DELETE", path, "", bob)); resp.StatusCode != 404 {
			t.Errorf("other user DELETE %s: %d %s", path, resp.StatusCode, resp.body)
		}
		if resp := ts.do(t, request("DELETE", path, "", "")); resp.StatusCode != 401 {
			t.Errorf("signed out DELETE %s: %d %s", path, resp.StatusCode, resp.body)
		}
	}
	if resp := ts.do(t, request("GET", "/api/endpoints/"+e.ID, "", "")); resp.StatusCode != 200 {
		t.Errorf("endpoint gone after refused deletes: %d", resp.StatusCode)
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
