// Package forward sends captured callbacks on to the users' own URLs. It
// drains the deliveries outbox: claims pending deliveries, sends each
// through a resili7 retry pipeline, and records every attempt.
package forward

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sync"
	"syscall"
	"time"

	"github.com/audryus/resili7/retry"
	"github.com/audryus/resili7/rhttp"

	"github.com/audryus/callmeback"
)

const (
	// attemptTimeout bounds one attempt, connection included.
	attemptTimeout = 10 * time.Second

	// lease is how long a claimed delivery is held: longer than its
	// MaxDeliveryAttempts attempts and the backoffs between them, so no
	// other worker claims it while it's being sent.
	lease = 2 * time.Minute

	// pollInterval is how often the outbox is read when it was empty: the
	// longest a callback waits before its first attempt.
	pollInterval = time.Second

	// concurrency is how many deliveries are sent at once.
	concurrency = 32

	// perForward is how many of them may go to one forward: a URL that
	// hangs holds at most this many workers, never all of them.
	perForward = 2
)

// ErrPrivateAddress is a forward whose host resolved to an address that
// isn't public: we never send there (SSRF).
var ErrPrivateAddress = errors.New("forward: address is not public")

// NewHTTPClient returns the client forwards send with: pooled keep-alive
// connections (HTTP/2 when offered), bounded handshakes, no proxy from the
// environment, no redirects, and, unless allowPrivate
// (Config.AllowPrivateTargets), a dialer that refuses any address that
// isn't public. The dialer checks the address it connects to, after DNS,
// so a name that resolves (or rebinds) to a private address is refused too.
func NewHTTPClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   refusePrivate,
	}
	if allowPrivate {
		dialer.Control = nil
	}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          256,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: attemptTimeout,
			ExpectContinueTimeout: time.Second,
		},
		// A redirect is the target's answer: recorded, not followed.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// refusePrivate is the dialer's Control: it runs with the resolved
// ip:port before connecting.
func refusePrivate(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return ErrPrivateAddress
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !callmeback.PublicAddr(ip) {
		return ErrPrivateAddress
	}
	return nil
}

// Worker sends the outbox's deliveries.
type Worker struct {
	deliveries callmeback.DeliveryService
	http       *http.Client
	logger     *slog.Logger

	// MaxAttempts is how many times a delivery is sent
	// (Limits.DeliveryAttempts), MaxDeliveryAttempts by default.
	MaxAttempts int
}

// NewWorker returns a Worker that sends with client: NewHTTPClient in
// production. Each delivery gets MaxAttempts attempts, 1 s then 2 s
// apart, retried on network errors, 408, 425 and 5xx (resili7's default; a
// 429 or other 4xx is the target's final answer).
//
// The pipeline is retry alone: no hedge (it would send a callback twice at
// once), and no breaker, limiter or retry budget, which are shared by every
// destination, so one user's dead URL would stop everyone's deliveries.
// resili7's TryDeadline is left unset: only its HttpHandler enforces it,
// and attempt sends with its own handler, bounding each attempt by its
// context instead.
func NewWorker(client *http.Client, deliveries callmeback.DeliveryService, logger *slog.Logger) *Worker {
	return &Worker{deliveries: deliveries, http: client, logger: logger.With("component", "forward_worker"), MaxAttempts: callmeback.MaxDeliveryAttempts}
}

// retryPolicy retries like resili7's default until ctx is done: a delivery
// interrupted by shutdown stops at once instead of retrying.
func retryPolicy(ctx context.Context, maxAttempts int) *retry.RetryPolicy[*http.Response] {
	return &retry.RetryPolicy[*http.Response]{
		MaxAttempts: maxAttempts,
		Backoff:     retry.ExponentialBackoff,
		ShouldRetry: func(resp *http.Response, err error) bool {
			return ctx.Err() == nil && rhttp.ShouldRetryDefault(resp, err)
		},
	}
}

// Run sends deliveries until ctx is done, then waits for the ones in
// flight. A delivery interrupted by shutdown stays pending and is claimed
// again when its lease ends.
func (w *Worker) Run(ctx context.Context) {
	slots := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	defer wg.Wait()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		free := cap(slots) - len(slots)
		claimed := 0
		if free > 0 {
			jobs := w.claim(ctx, free)
			claimed = len(jobs)
			for _, job := range jobs {
				slots <- struct{}{}
				wg.Go(func() {
					defer func() { <-slots }()
					w.deliver(ctx, job)
				})
			}
		}
		if claimed > 0 && claimed == free {
			continue // the outbox may hold more: claim as slots free up
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// claim takes up to n pending deliveries; none if it fails or panics.
func (w *Worker) claim(ctx context.Context, n int) []*callmeback.DeliveryJob {
	defer callmeback.Recover(w.logger, "claim deliveries")
	jobs, err := w.deliveries.ClaimDeliveries(ctx, n, perForward, lease)
	if err != nil && ctx.Err() == nil {
		w.logger.Error("cannot claim deliveries", slog.Any("error", err))
	}
	return jobs
}

// internalError is the attempt error the owner sees when sending panicked:
// the reason and stack are in the log, not shown to them.
const internalError = "internal error: callmeback could not send this request"

// deliver sends one delivery through the retry pipeline and marks it
// delivered (a 2xx answer) or failed. A panic fails it at once (failPanicked):
// the same bug would hit it again on every claim.
func (w *Worker) deliver(ctx context.Context, job *callmeback.DeliveryJob) {
	defer func() {
		if r := recover(); r != nil {
			logger := w.logger.With(slog.String("delivery_id", job.DeliveryID), slog.String("callback_id", job.Callback.ID))
			callmeback.LogPanic(logger, "delivery", r)
			w.failPanicked(ctx, job, logger)
		}
	}()
	send := rhttp.NewRetryMiddleware(retryPolicy(ctx, w.MaxAttempts))(w.attempt(ctx, job))
	resp, err := send(rhttp.Request{Now: time.Now().UnixNano()})
	if ctx.Err() != nil {
		return // shutting down: left pending for the next claim
	}
	delivered := err == nil && resp != nil && resp.StatusCode >= 200 && resp.StatusCode < 300
	if err := w.deliveries.FinishDelivery(ctx, job.DeliveryID, delivered); err != nil {
		w.logger.Error("cannot finish delivery", slog.String("delivery_id", job.DeliveryID), slog.Any("error", err))
		return
	}
	w.logger.Info("delivery finished", slog.String("delivery_id", job.DeliveryID),
		slog.String("callback_id", job.Callback.ID), slog.Bool("delivered", delivered))
}

// failPanicked records an attempt saying what the owner may know and marks
// the delivery failed. It recovers too: the bug may be in recording or
// finishing, and a second panic must not stop the server. Shutting down,
// the delivery stays pending.
func (w *Worker) failPanicked(ctx context.Context, job *callmeback.DeliveryJob, logger *slog.Logger) {
	defer callmeback.Recover(logger, "fail panicked delivery")
	a := callmeback.Attempt{DeliveryID: job.DeliveryID, StartedAt: time.Now(), Error: internalError}
	if err := w.deliveries.RecordAttempt(ctx, &a); err != nil {
		logger.Error("cannot record attempt", slog.Any("error", err))
	}
	if err := w.deliveries.FinishDelivery(ctx, job.DeliveryID, false); err != nil {
		logger.Error("cannot finish delivery", slog.Any("error", err))
		return
	}
	logger.Info("delivery failed after a panic")
}

// attempt returns the pipeline's handler for job: each call sends the
// callback once, with a fresh body and its own timeout, and records the
// attempt. The answer's body is read (its first MaxAttemptResponseBody
// bytes kept) and closed here, so the connection goes back to the pool.
func (w *Worker) attempt(ctx context.Context, job *callmeback.DeliveryJob) rhttp.Handler {
	return func(rhttp.Request) (*http.Response, error) {
		actx, cancel := context.WithTimeout(ctx, attemptTimeout)
		defer cancel()
		req, err := NewRequest(actx, job)
		if err != nil {
			return nil, err
		}
		a := callmeback.Attempt{DeliveryID: job.DeliveryID, StartedAt: time.Now()}
		resp, err := w.http.Do(req)
		if err != nil {
			a.Error = attemptError(err)
		} else {
			a.StatusCode = resp.StatusCode
			a.ResponseBody, _ = io.ReadAll(io.LimitReader(resp.Body, callmeback.MaxAttemptResponseBody))
			io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
			resp.Body.Close()
			resp.Body = http.NoBody
		}
		a.Duration = time.Since(a.StartedAt)
		if ctx.Err() != nil {
			return resp, err // shutting down: not the target's fault
		}
		if rerr := w.deliveries.RecordAttempt(ctx, &a); rerr != nil {
			w.logger.Error("cannot record attempt", slog.String("delivery_id", job.DeliveryID), slog.Any("error", rerr))
		}
		return resp, err
	}
}

// attemptError says why an attempt got no answer, without the URL (the
// user sees it already).
func attemptError(err error) string {
	switch {
	case errors.Is(err, ErrPrivateAddress):
		return "the address is not public"
	case errors.Is(err, context.DeadlineExceeded):
		return "timed out"
	}
	if ue, ok := errors.AsType[*url.Error](err); ok {
		return ue.Err.Error()
	}
	return err.Error()
}

// skippedHeaders are the captured headers not passed on: they describe the
// connection to us, or the HTTP client sets them. Accept-Encoding is left
// to the client, so it decompresses the answer we keep.
var skippedHeaders = map[string]bool{
	"Host": true, "Content-Length": true, "Transfer-Encoding": true, "Connection": true,
	"Keep-Alive": true, "Upgrade": true, "Te": true, "Trailer": true,
	"Proxy-Authorization": true, "Proxy-Connection": true, "Accept-Encoding": true,
}

// NewRequest builds the request that sends job's callback to its forward:
// the same method, headers and body as captured; the path that followed
// /c/{id} appended to the forward's URL and the query added to its own;
// then the forward's fixed headers, and the callback's ID in its
// idempotency header, which stays the same across retries.
func NewRequest(ctx context.Context, job *callmeback.DeliveryJob) (*http.Request, error) {
	cb := job.Callback
	u, err := url.Parse(job.URL)
	if err != nil {
		return nil, err
	}
	if cb.Path != "" {
		u = u.JoinPath(cb.Path)
	}
	if cb.Query != "" {
		if u.RawQuery != "" {
			u.RawQuery += "&"
		}
		u.RawQuery += cb.Query
	}
	req, err := http.NewRequestWithContext(ctx, cb.Method, u.String(), bytes.NewReader(cb.Body))
	if err != nil {
		return nil, err
	}
	for name, values := range cb.Headers {
		if skippedHeaders[http.CanonicalHeaderKey(name)] {
			continue
		}
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}
	for _, h := range job.Headers {
		req.Header.Set(h.Name, h.Value)
	}
	req.Header.Set(job.IdempotencyHeader, cb.ID)
	return req, nil
}
