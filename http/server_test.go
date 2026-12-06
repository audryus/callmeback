package http

import (
	"errors"
	"testing"
)

func TestRoutes(t *testing.T) {
	s := newTestServer(stubDB{})
	tests := []struct {
		name, path string
		wantCode   int
		wantBody   string
	}{
		{"health is ok when the database answers", "/api/health", 200, `{"status":"ok"}`},
		{"unknown api routes are 404, not the SPA", "/api/nope", 404, ""},
		{"root serves the SPA", "/", 200, "<html>spa</html>"},
		{"assets are served from the embedded build", "/assets/app.js", 200, "console.log(1)"},
		{"client-side routes fall back to the SPA", "/some/client/route", 200, "<html>spa</html>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := get(t, s, tt.path)
			if code != tt.wantCode {
				t.Fatalf("status = %d, want %d", code, tt.wantCode)
			}
			if tt.wantBody != "" && body != tt.wantBody {
				t.Fatalf("body = %q, want %q", body, tt.wantBody)
			}
		})
	}
}

func TestHealthFailsWhenDatabaseIsUnreachable(t *testing.T) {
	code, body := get(t, newTestServer(stubDB{err: errors.New("down")}), "/api/health")
	if code != 503 || body != `{"status":"nok"}` {
		t.Fatalf("got %d %q", code, body)
	}
}
