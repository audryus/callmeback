package http

import (
	"context"
	"strings"
	"testing"
	"uuid"

	"github.com/gofiber/fiber/v3"
	"github.com/valyala/fasthttp"

	"github.com/audryus/callmeback"
)

// The hot paths: every callback goes through handleCapture, and every open
// inspector polls the callback list. Run with `make bench`; `make escape`
// shows what these handlers move to the heap. Requests go straight to the
// fasthttp handler, so the numbers are the server's, not a network's.

// discardCallbacks stores nothing, so the benchmark measures the handler.
type discardCallbacks struct{ callmeback.CallbackService }

func (discardCallbacks) CreateCallback(_ context.Context, c *callmeback.Callback) error {
	c.ID = uuid.NewV7().String()
	return nil
}

// serve runs one request through handler, as Fiber does for a connection.
func serve(b *testing.B, handler fasthttp.RequestHandler, ctx *fasthttp.RequestCtx, want int) {
	handler(ctx)
	if got := ctx.Response.StatusCode(); got != want {
		b.Fatalf("status %d, want %d: %s", got, want, ctx.Response.Body())
	}
}

func BenchmarkCapture(b *testing.B) {
	for _, size := range []struct {
		name string
		body string
	}{
		{"empty", ""},
		{"1KiB_json", `{"data":"` + strings.Repeat("x", 1013) + `"}`},
		{"64KiB_json", `{"data":"` + strings.Repeat("x", 64<<10-12) + `"}`},
	} {
		b.Run(size.name, func(b *testing.B) {
			// handleCapture alone: the rate limiter would stop a benchmark.
			s := &Server{CallbackService: discardCallbacks{}}
			app := fiber.New(fiber.Config{BodyLimit: callmeback.MaxCallbackBody, Immutable: true})
			app.All("/c/:id/*", s.handleCapture)
			handler := app.Handler()
			path := "/c/" + uuid.NewV4().String() + "/orders?source=bench"

			var ctx fasthttp.RequestCtx
			b.ReportAllocs()
			b.SetBytes(int64(len(size.body)))
			for b.Loop() {
				ctx.Request.Reset()
				ctx.Response.Reset()
				ctx.Request.Header.SetMethod("POST")
				ctx.Request.SetRequestURI(path)
				ctx.Request.Header.SetContentType("application/json")
				ctx.Request.Header.Set("X-Signature", "sig-abc123")
				ctx.Request.SetBodyString(size.body)
				serve(b, handler, &ctx, 200)
			}
		})
	}
}

// BenchmarkPollCallbacks is one inspector poll through the whole /api
// stack (middleware included) that finds nothing new: the common case.
func BenchmarkPollCallbacks(b *testing.B) {
	ts := newTestServer(stubDB{})
	e := &callmeback.Endpoint{UserID: "u1"}
	if err := ts.endpoints.CreateEndpoint(b.Context(), e); err != nil {
		b.Fatal(err)
	}
	newest := &callmeback.Callback{EndpointID: e.ID, Method: "POST", Body: []byte("{}")}
	if err := ts.endpoints.CreateCallback(b.Context(), newest); err != nil {
		b.Fatal(err)
	}
	handler := ts.app.Handler()
	path := "/api/endpoints/" + e.ID + "/callbacks?after=" + newest.ID

	var ctx fasthttp.RequestCtx
	b.ReportAllocs()
	for b.Loop() {
		ctx.Request.Reset()
		ctx.Response.Reset()
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI(path)
		serve(b, handler, &ctx, 200)
	}
}

// BenchmarkCallbackResponse is opening one request in the inspector:
// headers and a 16 KiB body, as text and as base64.
func BenchmarkCallbackResponse(b *testing.B) {
	for _, kind := range []struct {
		name string
		body []byte
	}{
		{"utf8", []byte(strings.Repeat("x", 16<<10))},
		{"binary", append([]byte{0xff, 0xfe}, make([]byte, 16<<10)...)},
	} {
		b.Run(kind.name, func(b *testing.B) {
			ts := newTestServer(stubDB{})
			e := &callmeback.Endpoint{UserID: "u1"}
			if err := ts.endpoints.CreateEndpoint(b.Context(), e); err != nil {
				b.Fatal(err)
			}
			cb := &callmeback.Callback{
				EndpointID: e.ID, Method: "POST", Body: kind.body,
				Headers: map[string][]string{"Content-Type": {"application/json"}, "X-Signature": {"sig-abc123"}},
			}
			if err := ts.endpoints.CreateCallback(b.Context(), cb); err != nil {
				b.Fatal(err)
			}
			handler := ts.app.Handler()
			path := "/api/endpoints/" + e.ID + "/callbacks/" + cb.ID

			var ctx fasthttp.RequestCtx
			b.ReportAllocs()
			b.SetBytes(int64(len(kind.body)))
			for b.Loop() {
				ctx.Request.Reset()
				ctx.Response.Reset()
				ctx.Request.Header.SetMethod("GET")
				ctx.Request.SetRequestURI(path)
				serve(b, handler, &ctx, 200)
			}
		})
	}
}
