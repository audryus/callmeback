package callmeback

import (
	"errors"
	"strings"
	"testing"
)

func TestForwardURLMustBePublicHTTP(t *testing.T) {
	for _, u := range []string{
		"", "ftp://example.com", "example.com/hook", "https://user:pw@example.com",
		"http://localhost:8080", "http://api.localhost", "http://127.0.0.1", "http://10.1.2.3/x",
		"http://192.168.0.10", "http://169.254.169.254/latest/meta-data", "http://100.101.102.103",
		"http://[::1]/", "https://" + strings.Repeat("a", MaxForwardURL),
	} {
		f := &Forward{URL: u}
		if err := ValidateForward(f); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("%q: err = %v, want ErrInvalidURL", u, err)
		}
	}
	f := &Forward{URL: " https://api.example.com/hooks?x=1 "}
	if err := ValidateForward(f); err != nil || f.URL != "https://api.example.com/hooks?x=1" {
		t.Errorf("public URL: err = %v, url = %q", err, f.URL)
	}
}

func TestForwardSendsTheCallbackIDInIdempotencyKeyByDefault(t *testing.T) {
	f := &Forward{URL: "https://example.com"}
	if err := ValidateForward(f); err != nil {
		t.Fatal(err)
	}
	if f.IdempotencyHeader != "Idempotency-Key" {
		t.Errorf("idempotency header = %q", f.IdempotencyHeader)
	}
}

func TestForwardHeadersCannotInjectOrHideHeaders(t *testing.T) {
	for name, f := range map[string]*Forward{
		"CRLF in value":             {Headers: []Header{{"X-Api-Key", "k\r\nX-Admin: 1"}}},
		"space in name":             {Headers: []Header{{"X Api", "k"}}},
		"Host":                      {Headers: []Header{{"Host", "internal"}}},
		"Content-Length":            {Headers: []Header{{"content-length", "0"}}},
		"twice":                     {Headers: []Header{{"X-Api-Key", "a"}, {"x-api-key", "b"}}},
		"hides the idempotency key": {IdempotencyHeader: "X-Request-Id", Headers: []Header{{"X-Request-ID", "fixed"}}},
		"reserved idempotency name": {IdempotencyHeader: "Transfer-Encoding"},
	} {
		f.URL = "https://example.com"
		if err := ValidateForward(f); !errors.Is(err, ErrInvalidHeader) {
			t.Errorf("%s: err = %v, want ErrInvalidHeader", name, err)
		}
	}
	ok := &Forward{URL: "https://example.com", Headers: []Header{{"Authorization", "Bearer abc.def"}, {"X-API-KEY", "xxx"}}}
	if err := ValidateForward(ok); err != nil {
		t.Errorf("valid headers: %v", err)
	}
}
