package callmeback

import (
	"context"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits on forwards. They are product rules: change them here.
const (
	// MaxForwardsPerUser is how many forwards a user may have: the free
	// plan's one.
	MaxForwardsPerUser = 1

	// MaxForwardName is the longest forward name, in characters.
	MaxForwardName = 60

	// MaxForwardURL is the longest target URL, in bytes.
	MaxForwardURL = 2048

	// MaxForwardHeaders is how many fixed headers a forward may send.
	MaxForwardHeaders = 10

	// MaxForwardHeaderValue is the longest fixed header value, in bytes.
	MaxForwardHeaderValue = 4096

	// MaxDeliveryAttempts is how many times a callback is sent before its
	// delivery fails; every attempt is kept.
	MaxDeliveryAttempts = 3

	// MaxDeliveryAttemptsLimit is the most attempts a server may configure:
	// 5 attempts of up to 10 s with their backoffs fit in the worker's
	// 2-minute lease, so no other worker claims a delivery still being sent.
	MaxDeliveryAttemptsLimit = 5

	// DeliveryRetention is how long a delivery is kept: older ones are
	// deleted by a periodic cleanup. Longer than MessageRetention, so
	// deliveries hold their own copy of the request.
	DeliveryRetention = 24 * time.Hour

	// DeletedForwardRetention is how long a soft-deleted callback is kept:
	// until what it queued is sent, or this long, whichever comes first.
	DeletedForwardRetention = 24 * time.Hour

	// MaxAttemptResponseBody is how much of the target's answer an attempt
	// keeps.
	MaxAttemptResponseBody = 1024

	// DefaultIdempotencyHeader carries the callback's ID when the user names
	// no other header: the IETF draft's name (draft-ietf-httpapi-
	// idempotency-key-header), the one Stripe and most APIs read.
	DefaultIdempotencyHeader = "Idempotency-Key"
)

// Forward receives requests on its own URL, PublicURL + "/f/" + ID, and
// sends them on to the user's own URL, adding fixed headers (an API key, a
// bearer token). It is independent of an endpoint: endpoints capture and
// show, callbacks forward. The headers are secrets: they are stored
// encrypted and never sent back to the browser.
//
// Every attempt carries the request's ID (a UUID) in IdempotencyHeader, so
// the target can drop a request it already processed when a retry repeats
// it.
type Forward struct {
	ID                string
	UserID            string
	Name              string
	URL               string
	IdempotencyHeader string // DefaultIdempotencyHeader when left empty
	Headers           []Header
	CreatedAt         time.Time
	// DeletedAt is set once the callback is deleted: nothing new is queued
	// for it, what is queued is still sent, and the row is removed when the
	// outbox is empty or DeletedForwardRetention passes.
	DeletedAt *time.Time
	// ViaBrowser: the owner's open browser sends this callback's requests,
	// not the server, because its URL is on the owner's own machine
	// (BrowserTarget). Set by ValidateForward when created.
	ViaBrowser bool
}

// BrowserTarget reports whether rawURL points at the machine of whoever
// opens it (localhost, *.localhost, 127.0.0.0/8, [::1]). The server can't
// reach those, but the owner's browser can: browsers let an https page call
// http://localhost, while other private addresses (192.168.x...) are
// blocked as mixed content.
func BrowserTarget(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return loopbackHost(u.Hostname())
}

func loopbackHost(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

// AttemptOutcome is what follows an attempt that got statusCode (0: no
// answer) as the delivery's attempts-th, of at most maxAttempts: delivered
// on a 2xx, failed on another 4xx or when no attempt is left, else pending
// to be tried again. 408, 425 and 5xx are worth retrying, like the
// worker's (see forward.NewWorker).
func AttemptOutcome(statusCode, attempts, maxAttempts int) string {
	switch {
	case statusCode >= 200 && statusCode < 300:
		return DeliveryDelivered
	case statusCode >= 400 && statusCode < 500 && statusCode != 408 && statusCode != 425:
		return DeliveryFailed
	case statusCode >= 300 && statusCode < 400:
		return DeliveryFailed // a redirect is the target's answer
	case attempts >= maxAttempts:
		return DeliveryFailed
	}
	return DeliveryPending
}

// Header is one fixed header a forward adds to what it sends.
type Header struct {
	Name  string
	Value string
}

// Delivery statuses.
const (
	DeliveryPending   = "pending"
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// Delivery is one callback sent, or still to be sent, to a forward's URL.
// Deliveries are the outbox: storing a callback queues one per forward of
// its endpoint, in the same transaction, with a copy of the request, since
// a delivery is kept longer (DeliveryRetention) than its callback.
type Delivery struct {
	ID         string
	ForwardID  string
	CallbackID string // the request's ID, sent as the idempotency key
	Method     string
	Path       string
	ReceivedAt time.Time
	Status     string
	Attempts   []Attempt // oldest first
	CreatedAt  time.Time
	FinishedAt *time.Time
}

// Attempt is one try at sending a delivery. StatusCode is 0 when no answer
// came back; Error then says why.
type Attempt struct {
	DeliveryID   string
	StartedAt    time.Time
	Duration     time.Duration
	StatusCode   int
	Error        string
	ResponseBody []byte // the first MaxAttemptResponseBody bytes
}

// DeliveryJob is a claimed delivery with what it sends.
type DeliveryJob struct {
	DeliveryID        string
	URL               string
	IdempotencyHeader string
	Headers           []Header
	Callback          *Callback
}

// ForwardService stores the users' forwards and receives what is sent to
// them.
type ForwardService interface {
	// CreateForward stores f, setting its ID and CreatedAt. Returns
	// ErrForwardLimit if f.UserID already has MaxForwardsPerUser.
	CreateForward(ctx context.Context, f *Forward) error

	// ReceiveCallback queues c for delivery to the forward id's URL,
	// setting its ID. Returns ErrForwardNotFound if the callback doesn't
	// exist or was deleted.
	ReceiveCallback(ctx context.Context, id string, c *Callback) error

	// FindForwardsByUser returns the user's forwards, newest first.
	FindForwardsByUser(ctx context.Context, userID string) ([]*Forward, error)

	// FindForward returns the forward id of userID, or ErrForwardNotFound.
	FindForward(ctx context.Context, id, userID string) (*Forward, error)

	// DeleteForward soft-deletes the forward id of userID: nothing new is
	// queued for it, what is queued is still sent, and its history stays
	// readable until the outbox is empty or DeletedForwardRetention passes.
	// Returns ErrForwardNotFound if the user has no such forward.
	DeleteForward(ctx context.Context, id, userID string) error

	// FindDeliveries returns a forward's deliveries with their attempts,
	// newest first.
	FindDeliveries(ctx context.Context, forwardID string) ([]*Delivery, error)

	// ClaimBrowserDeliveries takes up to n pending deliveries of userID's
	// ViaBrowser forwards that nobody holds, oldest first, and holds them
	// for lease: two open tabs never send the same one at once.
	ClaimBrowserDeliveries(ctx context.Context, userID string, n int, lease time.Duration) ([]*DeliveryJob, error)

	// RecordBrowserAttempt stores an attempt the browser made and returns
	// the delivery's status after it (AttemptOutcome). Still pending, the
	// delivery is held back a backoff before it may be claimed again.
	// Returns ErrDeliveryNotFound unless a.DeliveryID is a pending delivery
	// of userID's ViaBrowser forward.
	RecordBrowserAttempt(ctx context.Context, userID string, a *Attempt) (string, error)
}

// DeliveryService is the outbox the forward worker drains.
type DeliveryService interface {
	// ClaimDeliveries takes up to n pending deliveries nobody holds, at
	// most perForward in flight for any forward, and holds them for lease;
	// a worker that dies leaves them to be claimed again once the lease
	// ends.
	ClaimDeliveries(ctx context.Context, n, perForward int, lease time.Duration) ([]*DeliveryJob, error)

	// RecordAttempt stores a, keeping the delivery's newest
	// MaxDeliveryAttempts.
	RecordAttempt(ctx context.Context, a *Attempt) error

	// FinishDelivery marks the delivery delivered or failed.
	FinishDelivery(ctx context.Context, id string, delivered bool) error

	// DeleteDeliveriesBefore deletes the deliveries queued before before,
	// with their attempts, and returns how many.
	DeleteDeliveriesBefore(ctx context.Context, before time.Time) (int64, error)

	// DeleteSpentForwards deletes the soft-deleted forwards that have
	// nothing left to send or were deleted before before, with their
	// deliveries and attempts.
	DeleteSpentForwards(ctx context.Context, before time.Time) (int64, error)
}

// ValidateForward trims f's fields, fills in the default idempotency header
// and checks everything. The URL
// must be http or https, without credentials, and, unless allowPrivate
// (Config.AllowPrivateTargets), not point at a private address by IP; the
// forward package checks again the address it dials, since a name can
// resolve anywhere.
//
// A localhost URL is allowed: unless the server may reach private
// addresses itself (allowPrivate), it marks f ViaBrowser.
func ValidateForward(f *Forward, allowPrivate bool) error {
	f.Name = strings.TrimSpace(f.Name)
	f.URL = strings.TrimSpace(f.URL)
	if !utf8.ValidString(f.Name) || utf8.RuneCountInString(f.Name) > MaxForwardName {
		return ErrInvalidRequest
	}
	if err := validateForwardURL(f.URL, allowPrivate); err != nil {
		return err
	}
	f.ViaBrowser = !allowPrivate && BrowserTarget(f.URL)
	f.IdempotencyHeader = strings.TrimSpace(f.IdempotencyHeader)
	if f.IdempotencyHeader == "" {
		f.IdempotencyHeader = DefaultIdempotencyHeader
	}
	if !validHeaderName(f.IdempotencyHeader) {
		return ErrInvalidHeader
	}
	if len(f.Headers) > MaxForwardHeaders {
		return ErrInvalidRequest
	}
	// One value per name: a fixed header can't hide the idempotency key or
	// another fixed header.
	seen := map[string]bool{strings.ToLower(f.IdempotencyHeader): true}
	for i := range f.Headers {
		h := &f.Headers[i]
		h.Name = strings.TrimSpace(h.Name)
		key := strings.ToLower(h.Name)
		if !validHeaderName(h.Name) || !validHeaderValue(h.Value) || seen[key] {
			return ErrInvalidHeader
		}
		seen[key] = true
	}
	return nil
}

func validateForwardURL(raw string, allowPrivate bool) error {
	if raw == "" || len(raw) > MaxForwardURL {
		return ErrInvalidURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Fragment != "" {
		return ErrInvalidURL
	}
	host := u.Hostname()
	if allowPrivate || loopbackHost(host) {
		return nil // localhost: the owner's browser sends it
	}
	if ip, err := netip.ParseAddr(host); err == nil && !PublicAddr(ip) {
		return ErrInvalidURL
	}
	return nil
}

// PublicAddr reports whether ip is on the public internet: not loopback,
// private, link-local (cloud metadata), CGNAT (Tailscale), multicast or
// unspecified. Forwards reach only public addresses, unless the server
// allows private ones (Config.AllowPrivateTargets).
func PublicAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !cgnat.Contains(ip)
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// reservedHeaders are set by the HTTP client or describe the connection;
// a forward can't replace them.
var reservedHeaders = map[string]bool{
	"host": true, "content-length": true, "transfer-encoding": true,
	"connection": true, "keep-alive": true, "upgrade": true, "te": true,
	"trailer": true, "proxy-authorization": true, "proxy-connection": true,
}

// validHeaderName is a token (RFC 9110) of at most 100 bytes that isn't
// reserved.
func validHeaderName(name string) bool {
	if name == "" || len(name) > 100 || reservedHeaders[strings.ToLower(name)] {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0 {
			continue
		}
		return false
	}
	return true
}

// validHeaderValue has no control characters (so no CR/LF to inject other
// headers) and fits MaxForwardHeaderValue.
func validHeaderValue(v string) bool {
	if len(v) > MaxForwardHeaderValue || !utf8.ValidString(v) {
		return false
	}
	for _, r := range v {
		if r < 0x20 && r != '\t' || r == 0x7f {
			return false
		}
	}
	return true
}
