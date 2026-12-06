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

	raw := c.BodyRaw() // as sent: not decompressed
	if len(raw) > callmeback.MaxCallbackBody {
		return callmeback.ErrPayloadTooLarge
	}
	// Fiber reuses the body's memory once the handler returns (Immutable
	// covers only strings). Never nil: pgx sends nil as NULL.
	body := append([]byte{}, raw...)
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
	return c.JSON(fiber.Map{"ok": true, "id": cb.ID})
}
