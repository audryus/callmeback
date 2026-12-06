package http

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/valyala/fasthttp"

	"github.com/audryus/callmeback"
)

func TestCallbackIsCapturedExactlyAsSent(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	e := ts.createEndpoint(t, token, "")

	req := httptest.NewRequest("PUT", "/c/"+e.ID+"/orders/42?status=paid&x=1", strings.NewReader(`{"paid":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Add("X-Signature", "abc")
	// A system's callback comes from its own servers, another site.
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if resp := ts.do(t, req); resp.StatusCode != 200 {
		t.Fatalf("capture: %d %s", resp.StatusCode, resp.body)
	}

	list := ts.do(t, request("GET", "/api/endpoints/"+e.ID+"/callbacks", "", token))
	var summaries struct{ Callbacks []callbackSummaryResponse }
	json.Unmarshal([]byte(list.body), &summaries)
	if len(summaries.Callbacks) != 1 {
		t.Fatalf("list: %s", list.body)
	}

	resp := ts.do(t, request("GET", "/api/endpoints/"+e.ID+"/callbacks/"+summaries.Callbacks[0].ID, "", token))
	var got callbackResponse
	json.Unmarshal([]byte(resp.body), &got)
	if got.Method != "PUT" || got.Path != "/orders/42" || got.Query != "status=paid&x=1" ||
		got.Body != `{"paid":true}` || got.BodyEncoding != "utf8" || got.ContentType != "application/json" {
		t.Errorf("got %+v from %d %s", got, resp.StatusCode, resp.body)
	}
	if !reflect.DeepEqual(got.Headers["X-Signature"], []string{"abc"}) {
		t.Errorf("headers %v", got.Headers)
	}
}

func TestBinaryBodyIsShownInBase64(t *testing.T) {
	ts := newTestServer(stubDB{})
	token := ts.signIn(t, "ana@example.com")
	e := ts.createEndpoint(t, token, "")
	raw := []byte{0xff, 0x00, 0xfe}
	ts.do(t, httptest.NewRequest("POST", "/c/"+e.ID, bytes.NewReader(raw)))

	cb := ts.endpoints.callbacks[e.ID][0]
	resp := ts.do(t, request("GET", "/api/endpoints/"+e.ID+"/callbacks/"+cb.ID, "", token))
	var got callbackResponse
	json.Unmarshal([]byte(resp.body), &got)
	if got.BodyEncoding != "base64" || got.Body != base64.StdEncoding.EncodeToString(raw) {
		t.Errorf("got %+v", got)
	}
}

func TestCaptureToUnknownEndpointIsNotFound(t *testing.T) {
	ts := newTestServer(stubDB{})
	for _, path := range []string{"/c/0190a0d4-0000-4000-8000-000000000000", "/c/nope", "/c/nope/deeper"} {
		if resp := ts.do(t, httptest.NewRequest("POST", path, nil)); resp.StatusCode != 404 {
			t.Errorf("%s: %d %s", path, resp.StatusCode, resp.body)
		}
	}
}

// declareBody sends a POST to path over a real connection declaring a body
// of size bytes, without sending it, and returns the status of the answer.
// The server must answer before reading the body. (Fiber's app.Test fails
// instead of answering when a body is over BodyLimit.)
func (ts *testServer) declareBody(t *testing.T, path string, size int) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go ts.app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true})
	t.Cleanup(func() { ts.app.Shutdown() })

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: x\r\nContent-Length: %d\r\n\r\n", path, size)
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestBodyOver1MiBIsRefusedBeforeItIsRead(t *testing.T) {
	ts := newTestServer(stubDB{})
	e := ts.createEndpoint(t, ts.signIn(t, "ana@example.com"), "")

	if code := ts.declareBody(t, "/c/"+e.ID, callmeback.MaxCallbackBody+1); code != 413 {
		t.Errorf("status %d", code)
	}
	if len(ts.endpoints.callbacks[e.ID]) != 0 {
		t.Error("stored anyway")
	}
	exact := bytes.Repeat([]byte("a"), callmeback.MaxCallbackBody)
	if resp := ts.do(t, httptest.NewRequest("POST", "/c/"+e.ID, bytes.NewReader(exact))); resp.StatusCode != 200 {
		t.Errorf("exactly 1 MiB: %d", resp.StatusCode)
	}
}

// Fiber reuses a connection's buffers for its next request: nothing stored
// from a callback (body, path, query, headers) may change when the next one
// arrives.
func TestStoredBodySurvivesTheNextRequest(t *testing.T) {
	ts := newTestServer(stubDB{})
	e := ts.createEndpoint(t, ts.signIn(t, "ana@example.com"), "")
	handler := ts.app.Handler()

	var ctx fasthttp.RequestCtx // one connection, two requests
	for _, r := range []struct{ path, sig, body string }{
		{"/first?n=1111", "sig-1111", `{"first":1111}`},
		{"/other?n=2222", "sig-2222", `{"other":2222}`},
	} {
		ctx.Request.Reset()
		ctx.Response.Reset()
		ctx.Request.Header.SetMethod("POST")
		ctx.Request.SetRequestURI("/c/" + e.ID + r.path)
		ctx.Request.Header.Set("X-Signature", r.sig)
		ctx.Request.SetBodyString(r.body)
		handler(&ctx)
		if ctx.Response.StatusCode() != 200 {
			t.Fatalf("capture: %d %s", ctx.Response.StatusCode(), ctx.Response.Body())
		}
	}
	stored := ts.endpoints.callbacks[e.ID]
	if len(stored) != 2 {
		t.Fatalf("stored %d callbacks", len(stored))
	}
	first := stored[0]
	if string(first.Body) != `{"first":1111}` || first.Path != "/first" || first.Query != "n=1111" ||
		!reflect.DeepEqual(first.Headers["X-Signature"], []string{"sig-1111"}) {
		t.Errorf("first callback is now %s %s?%s %v", first.Body, first.Path, first.Query, first.Headers["X-Signature"])
	}
}

// Many senders at once, under -race: every callback is stored whole, with
// its own body and headers.
func TestConcurrentCallbacksAreStoredIntact(t *testing.T) {
	ts := newTestServer(stubDB{})
	e := ts.createEndpoint(t, ts.signIn(t, "ana@example.com"), "")

	const senders = 50
	var wg sync.WaitGroup
	for i := range senders {
		wg.Go(func() {
			req := request("POST", "/c/"+e.ID, fmt.Sprintf(`{"n":%d}`, i), "")
			req.Header.Set("X-N", strconv.Itoa(i))
			if resp := ts.do(t, req); resp.StatusCode != 200 {
				t.Errorf("sender %d: %d %s", i, resp.StatusCode, resp.body)
			}
		})
	}
	wg.Wait()

	seen := map[string]bool{}
	for _, cb := range ts.endpoints.callbacks[e.ID] {
		n := cb.Headers["X-N"]
		if len(n) != 1 || string(cb.Body) != `{"n":`+n[0]+`}` {
			t.Errorf("header %v with body %q", n, cb.Body)
			continue
		}
		seen[n[0]] = true
	}
	if len(seen) != senders {
		t.Errorf("stored %d distinct callbacks, want %d", len(seen), senders)
	}
}
