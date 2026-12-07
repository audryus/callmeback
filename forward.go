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
// must be http or https, without credentials, and not point at a private
// address by IP; the forward package checks again the address it dials,
// since a name can resolve anywhere.
func ValidateForward(f *Forward) error {
	f.Name = strings.TrimSpace(f.Name)
	f.URL = strings.TrimSpace(f.URL)
	if !utf8.ValidString(f.Name) || utf8.RuneCountInString(f.Name) > MaxForwardName {
		return ErrInvalidRequest
	}
	if err := validateForwardURL(f.URL); err != nil {
		return err
	}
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

func validateForwardURL(raw string) error {
	if raw == "" || len(raw) > MaxForwardURL {
		return ErrInvalidURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Fragment != "" {
		return ErrInvalidURL
	}
	host := u.Hostname()
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return ErrInvalidURL
	}
	if ip, err := netip.ParseAddr(host); err == nil && !PublicAddr(ip) {
		return ErrInvalidURL
	}
	return nil
}

// PublicAddr reports whether ip is on the public internet: not loopback,
// private, link-local (cloud metadata), CGNAT (Tailscale), multicast or
// unspecified. Forwards only ever reach public addresses.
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
