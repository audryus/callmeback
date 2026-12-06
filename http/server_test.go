package http

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

type stubDB struct{ err error }

func (stubDB) Open() error                  { return nil }
func (d stubDB) Ping(context.Context) error { return d.err }
func (stubDB) Close()                       {}

func newTestServer(db stubDB) *Server {
	frontend := fstest.MapFS{
		"index.html":    {Data: []byte("<html>spa</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
	s := NewServer(":0", frontend, slog.New(slog.DiscardHandler))
	s.Database = db
	return s
}

func get(t *testing.T, s *Server, path string) (int, string) {
	t.Helper()
	resp, err := s.app.Test(httptest.NewRequest("GET", path, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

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
