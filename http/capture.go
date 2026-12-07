package http

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/audryus/callmeback"
)

// capturePrefix starts every endpoint's URL: PublicURL/c/{id}.
const capturePrefix = "/c/"

// forwardPrefix starts every callback's URL: PublicURL/f/{id}.
const forwardPrefix = "/f/"

// handleCapture stores any request to /c/{id} or /c/{id}/..., whatever its
// method, exactly as it arrived, and answers 200 so the sender counts it
// delivered. Unknown endpoints are 404; bodies over MaxCallbackBody are 413,
// refused before they are read (Fiber's BodyLimit).
func (s *Server) handleCapture(c fiber.Ctx) error {
	id, ok := parseID(c.Params("id"))
	if !ok {
		return callmeback.ErrEndpointNotFound
	}
	cb, err := capturedRequest(c)
	if err != nil {
		return err
	}
	cb.EndpointID = id
	if err := s.CallbackService.CreateCallback(c.Context(), cb); err != nil {
		return err
	}
	return c.JSON(captureResponse{OK: true, ID: cb.ID})
}

// handleForwardCapture queues any request to /f/{id} or /f/{id}/... for
// delivery to the callback's URL, and answers 200. Unknown or deleted
// callbacks are 404; bodies over MaxCallbackBody are 413.
func (s *Server) handleForwardCapture(c fiber.Ctx) error {
	id, ok := parseID(c.Params("id"))
	if !ok {
		return callmeback.ErrForwardNotFound
	}
	cb, err := capturedRequest(c)
	if err != nil {
		return err
	}
	if err := s.ForwardService.ReceiveCallback(c.Context(), id, cb); err != nil {
		return err
	}
	return c.JSON(captureResponse{OK: true, ID: cb.ID})
}

// capturedRequest reads the request as it arrived, exactly as sent: not
// decompressed. With Immutable, BodyRaw is already a copy that outlives the
// handler (BenchmarkCapture shows one body-sized allocation). Never nil:
// pgx sends nil as NULL.
func capturedRequest(c fiber.Ctx) (*callmeback.Callback, error) {
	path := c.Params("*")
	if path != "" {
		path = "/" + path
	}
	body := c.BodyRaw()
	if len(body) > callmeback.MaxCallbackBody {
		return nil, callmeback.ErrPayloadTooLarge
	}
	if body == nil {
		body = []byte{}
	}
	return &callmeback.Callback{
		Method:      c.Method(),
		Path:        path,
		Query:       string(c.Request().URI().QueryString()),
		Headers:     c.GetReqHeaders(),
		Body:        body,
		ContentType: c.Get(fiber.HeaderContentType),
		RemoteAddr:  c.IP(),
		ReceivedAt:  time.Now(),
	}, nil
}

// captureResponse tells the sender its request was stored. A struct, not a
// fiber.Map: this answers every capture (see make escape).
type captureResponse struct {
	OK bool   `json:"ok"`
	ID string `json:"id"`
}
