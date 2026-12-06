package http

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/audryus/callmeback"
)

// capturePrefix starts every endpoint's URL: PublicURL/c/{id}.
const capturePrefix = "/c/"

// handleCapture stores any request to /c/{id} or /c/{id}/..., whatever its
// method, exactly as it arrived, and answers 200 so the sender counts it
// delivered. Unknown endpoints are 404; bodies over MaxCallbackBody are 413,
// refused before they are read (Fiber's BodyLimit).
func (s *Server) handleCapture(c fiber.Ctx) error {
	id, ok := parseID(c.Params("id"))
	if !ok {
		return callmeback.ErrEndpointNotFound
	}
	path := c.Params("*")
	if path != "" {
		path = "/" + path
	}

	// As sent: not decompressed. With Immutable, BodyRaw is already a copy
	// that outlives the handler (BenchmarkCapture shows one body-sized
	// allocation). Never nil: pgx sends nil as NULL.
	body := c.BodyRaw()
	if len(body) > callmeback.MaxCallbackBody {
		return callmeback.ErrPayloadTooLarge
	}
	if body == nil {
		body = []byte{}
	}
	cb := &callmeback.Callback{
		EndpointID:  id,
		Method:      c.Method(),
		Path:        path,
		Query:       string(c.Request().URI().QueryString()),
		Headers:     c.GetReqHeaders(),
		Body:        body,
		ContentType: c.Get(fiber.HeaderContentType),
		RemoteAddr:  c.IP(),
		ReceivedAt:  time.Now(),
	}
	if err := s.CallbackService.CreateCallback(c.Context(), cb); err != nil {
		return err
	}
	return c.JSON(captureResponse{OK: true, ID: cb.ID})
}

// captureResponse tells the sender its callback was stored. A struct, not a
// fiber.Map: this answers every callback (see make escape).
type captureResponse struct {
	OK bool   `json:"ok"`
	ID string `json:"id"`
}
