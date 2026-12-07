package callmeback

import (
	"errors"
	"strings"
	"testing"
)

func TestForwardURLMustBePublicHTTPOrLocalhost(t *testing.T) {
	for _, u := range []string{
		"", "ftp://example.com", "example.com/hook", "https://user:pw@example.com",
		"http://10.1.2.3/x", "http://192.168.0.10", "http://169.254.169.254/latest/meta-data",
		"http://100.101.102.103", "https://" + strings.Repeat("a", MaxForwardURL),
	} {
		f := &Forward{URL: u}
		if err := ValidateForward(f, false); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("%q: err = %v, want ErrInvalidURL", u, err)
		}
	}
	f := &Forward{URL: " https://api.example.com/hooks?x=1 "}
	if err := ValidateForward(f, false); err != nil || f.URL != "https://api.example.com/hooks?x=1" {
		t.Errorf("public URL: err = %v, url = %q", err, f.URL)
	}
}

func TestForwardSendsTheCallbackIDInIdempotencyKeyByDefault(t *testing.T) {
	f := &Forward{URL: "https://example.com"}
	if err := ValidateForward(f, false); err != nil {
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
		if err := ValidateForward(f, false); !errors.Is(err, ErrInvalidHeader) {
			t.Errorf("%s: err = %v, want ErrInvalidHeader", name, err)
		}
	}
	ok := &Forward{URL: "https://example.com", Headers: []Header{{"Authorization", "Bearer abc.def"}, {"X-API-KEY", "xxx"}}}
	if err := ValidateForward(ok, false); err != nil {
		t.Errorf("valid headers: %v", err)
	}
}

func TestASelfHostedServerMayForwardToItsOwnNetwork(t *testing.T) {
	for _, u := range []string{"http://localhost:3000/hook", "http://192.168.0.10/hook", "http://127.0.0.1:8080/"} {
		if err := ValidateForward(&Forward{Name: "dev", URL: u}, true); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
}

// The server can't reach a developer's machine, but their open browser can:
// a localhost callback is sent by the browser.
func TestALocalhostCallbackIsSentByTheOwnersBrowser(t *testing.T) {
	for _, u := range []string{"http://localhost:3000/hook", "http://api.localhost", "http://127.0.0.1:8080/", "http://[::1]/"} {
		f := &Forward{Name: "dev", URL: u}
		if err := ValidateForward(f, false); err != nil || !f.ViaBrowser {
			t.Errorf("%s: err = %v, via browser = %v", u, err, f.ViaBrowser)
		}
	}
	f := &Forward{Name: "prod", URL: "https://api.example.com/hook"}
	if err := ValidateForward(f, false); err != nil || f.ViaBrowser {
		t.Errorf("public URL: err = %v, via browser = %v", err, f.ViaBrowser)
	}
}

// A server allowed to reach private addresses sends localhost callbacks
// itself: localhost is its own machine.
func TestASelfHostedServerSendsLocalhostCallbacksItself(t *testing.T) {
	f := &Forward{Name: "dev", URL: "http://localhost:3000/hook"}
	if err := ValidateForward(f, true); err != nil || f.ViaBrowser {
		t.Errorf("err = %v, via browser = %v", err, f.ViaBrowser)
	}
}

func TestAnAttemptIsRetriedOnlyWhenTheTargetMayAnswerLater(t *testing.T) {
	for _, c := range []struct {
		status, attempts int
		want             string
	}{
		{200, 1, DeliveryDelivered},
		{204, 3, DeliveryDelivered},
		{0, 1, DeliveryPending}, // no answer: server down, or CORS refused
		{503, 2, DeliveryPending},
		{408, 1, DeliveryPending},
		{0, 3, DeliveryFailed}, // no attempt left
		{500, 3, DeliveryFailed},
		{400, 1, DeliveryFailed}, // the target's final answer
		{429, 1, DeliveryFailed},
		{302, 1, DeliveryFailed},
	} {
		if got := AttemptOutcome(c.status, c.attempts, 3); got != c.want {
			t.Errorf("status %d, attempt %d: %s, want %s", c.status, c.attempts, got, c.want)
		}
	}
}
