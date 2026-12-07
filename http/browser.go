package http

import (
	"context"
	"encoding/base64"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"

	"github.com/audryus/callmeback"
	"github.com/audryus/callmeback/forward"
)

// Browser delivery: a callback whose URL is on its owner's machine
// (localhost) is sent by the owner's open app, which the server can't
// reach. The app claims what is queued, sends it with fetch, and reports
// each attempt; the server decides what follows (AttemptOutcome).
const (
	// browserClaimRows is the most deliveries one claim hands a tab.
	browserClaimRows = 5
	// browserLease is how long a tab holds what it claimed: its attempts
	// (10 s each at most) fit, and a closed tab's claims come back soon.
	browserLease = 30 * time.Second
	// maxAttemptError is the longest error text a browser may report.
	maxAttemptError = 300
	// maxAttemptDuration bounds a reported attempt's duration.
	maxAttemptDuration = time.Minute
)

// browserRequest is a delivery as the browser sends it: the request built
// as the worker would (forward.NewRequest), headers as [name, value] pairs,
// the body in standard base64.
type browserRequest struct {
	ID      string      `json:"id"`
	Method  string      `json:"method"`
	URL     string      `json:"url"`
	Headers [][2]string `json:"headers"`
	Body    string      `json:"body"`
}

// handleClaimBrowserDeliveries hands the signed-in user's tab up to
// browserClaimRows queued requests of their localhost callbacks to send.
// Fixed header values go to the owner's browser here, since it sends them.
func (s *Server) handleClaimBrowserDeliveries(c fiber.Ctx) error {
	jobs, err := s.ForwardService.ClaimBrowserDeliveries(c.Context(), userFrom(c).ID, browserClaimRows, browserLease)
	if err != nil {
		return err
	}
	out := make([]browserRequest, 0, len(jobs))
	for _, job := range jobs {
		req, err := forward.NewRequest(context.Background(), job)
		if err != nil {
			return err
		}
		r := browserRequest{ID: job.DeliveryID, Method: req.Method, URL: req.URL.String(),
			Headers: [][2]string{}, Body: base64.StdEncoding.EncodeToString(job.Callback.Body)}
		for name, values := range req.Header {
			for _, v := range values {
				r.Headers = append(r.Headers, [2]string{name, v})
			}
		}
		out = append(out, r)
	}
	return c.JSON(fiber.Map{"deliveries": out})
}

// handleBrowserAttempt records what the browser got sending a delivery and
// answers the delivery's status: delivered, failed, or pending (the tab
// claims it again after a backoff).
func (s *Server) handleBrowserAttempt(c fiber.Ctx) error {
	id, ok := parseID(c.Params("id"))
	if !ok {
		return callmeback.ErrDeliveryNotFound
	}
	var body struct {
		StatusCode   int    `json:"status_code"` // 0: no answer
		Error        string `json:"error"`
		ResponseBody string `json:"response_body"`
		DurationMs   int64  `json:"duration_ms"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return callmeback.ErrInvalidRequest
	}
	// Bounded in milliseconds: converted first, a huge value would wrap.
	if (body.StatusCode != 0 && (body.StatusCode < 100 || body.StatusCode > 599)) ||
		body.DurationMs < 0 || body.DurationMs > maxAttemptDuration.Milliseconds() || !utf8.ValidString(body.Error) {
		return callmeback.ErrInvalidRequest
	}
	duration := time.Duration(body.DurationMs) * time.Millisecond
	a := &callmeback.Attempt{
		DeliveryID:   id,
		StartedAt:    time.Now().Add(-duration),
		Duration:     duration,
		StatusCode:   body.StatusCode,
		Error:        truncate(body.Error, maxAttemptError),
		ResponseBody: []byte(truncate(body.ResponseBody, callmeback.MaxAttemptResponseBody)),
	}
	status, err := s.ForwardService.RecordBrowserAttempt(c.Context(), userFrom(c).ID, a)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"status": status})
}

// truncate cuts s to at most n bytes, on a rune boundary.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
