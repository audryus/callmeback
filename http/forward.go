package http

import (
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"

	"github.com/audryus/callmeback"
)

// forwardResponse is a forward. Its fixed headers are secrets: only their
// names go back, never their values.
type forwardResponse struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	URL               string     `json:"url"`
	IdempotencyHeader string     `json:"idempotency_header"`
	HeaderNames       []string   `json:"header_names"`
	CreatedAt         time.Time  `json:"created_at"`
	DeletedAt         *time.Time `json:"deleted_at"`
	ViaBrowser        bool       `json:"via_browser"` // sent by the owner's open app
}

func newForwardResponse(f *callmeback.Forward) *forwardResponse {
	names := make([]string, len(f.Headers))
	for i, h := range f.Headers {
		names[i] = h.Name
	}
	return &forwardResponse{
		ID:                f.ID,
		Name:              f.Name,
		URL:               f.URL,
		IdempotencyHeader: f.IdempotencyHeader,
		HeaderNames:       names,
		CreatedAt:         f.CreatedAt,
		DeletedAt:         f.DeletedAt,
		ViaBrowser:        f.ViaBrowser,
	}
}

// deliveryResponse is a delivery with its attempts, oldest first.
type deliveryResponse struct {
	ID         string            `json:"id"`
	CallbackID string            `json:"callback_id"`
	Method     string            `json:"method"`
	Path       string            `json:"path"`
	ReceivedAt time.Time         `json:"received_at"`
	Status     string            `json:"status"`
	CreatedAt  time.Time         `json:"created_at"`
	FinishedAt *time.Time        `json:"finished_at"`
	Attempts   []attemptResponse `json:"attempts"`
}

// attemptResponse is one try. StatusCode is 0 when no answer came; Body is
// the start of the answer, as text when it is valid UTF-8 (BodyEncoding
// "utf8"), else in standard base64 ("base64").
type attemptResponse struct {
	StartedAt    time.Time `json:"started_at"`
	DurationMs   int64     `json:"duration_ms"`
	StatusCode   int       `json:"status_code"`
	Error        string    `json:"error"`
	Body         any       `json:"body"`
	BodyEncoding string    `json:"body_encoding"`
}

// handleListForwards returns the user's forwards, newest first.
func (s *Server) handleListForwards(c fiber.Ctx) error {
	forwards, err := s.ForwardService.FindForwardsByUser(c.Context(), userFrom(c).ID)
	if err != nil {
		return err
	}
	out := make([]*forwardResponse, len(forwards))
	for i, f := range forwards {
		out[i] = newForwardResponse(f)
	}
	return c.JSON(fiber.Map{"forwards": out})
}

// handleCreateForward creates a forward: a URL of the user's own that
// receives on /f/{id} and sends on to the target URL.
func (s *Server) handleCreateForward(c fiber.Ctx) error {
	var body struct {
		Name              string `json:"name"`
		URL               string `json:"url"`
		IdempotencyHeader string `json:"idempotency_header"`
		Headers           []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"headers"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return callmeback.ErrInvalidRequest
	}
	f := &callmeback.Forward{
		UserID:            userFrom(c).ID,
		Name:              body.Name,
		URL:               body.URL,
		IdempotencyHeader: body.IdempotencyHeader,
		Headers:           make([]callmeback.Header, len(body.Headers)),
	}
	for i, h := range body.Headers {
		f.Headers[i] = callmeback.Header{Name: h.Name, Value: h.Value}
	}
	if err := callmeback.ValidateForward(f, s.AllowPrivateTargets); err != nil {
		return err
	}
	if err := s.ForwardService.CreateForward(c.Context(), f); err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(newForwardResponse(f))
}

// handleGetForward returns one of the user's forwards with its deliveries,
// newest first. Another user's forward is FORWARD_NOT_FOUND.
func (s *Server) handleGetForward(c fiber.Ctx) error {
	id, ok := parseID(c.Params("id"))
	if !ok {
		return callmeback.ErrForwardNotFound
	}
	f, err := s.ForwardService.FindForward(c.Context(), id, userFrom(c).ID)
	if err != nil {
		return err
	}
	deliveries, err := s.ForwardService.FindDeliveries(c.Context(), f.ID)
	if err != nil {
		return err
	}
	out := make([]deliveryResponse, len(deliveries))
	for i, d := range deliveries {
		out[i] = deliveryResponse{
			ID:         d.ID,
			CallbackID: d.CallbackID,
			Method:     d.Method,
			Path:       d.Path,
			ReceivedAt: d.ReceivedAt,
			Status:     d.Status,
			CreatedAt:  d.CreatedAt,
			FinishedAt: d.FinishedAt,
			Attempts:   make([]attemptResponse, len(d.Attempts)),
		}
		for j, a := range d.Attempts {
			ar := attemptResponse{
				StartedAt:    a.StartedAt,
				DurationMs:   a.Duration.Milliseconds(),
				StatusCode:   a.StatusCode,
				Error:        a.Error,
				Body:         string(a.ResponseBody),
				BodyEncoding: "utf8",
			}
			if !utf8.Valid(a.ResponseBody) {
				ar.Body, ar.BodyEncoding = a.ResponseBody, "base64"
			}
			out[i].Attempts[j] = ar
		}
	}
	return c.JSON(fiber.Map{"forward": newForwardResponse(f), "deliveries": out})
}

// handleDeleteForward soft-deletes one of the user's forwards: nothing new
// is queued for it, what is queued is still sent, and its history stays
// readable until it is spent or 24 h pass.
func (s *Server) handleDeleteForward(c fiber.Ctx) error {
	id, ok := parseID(c.Params("id"))
	if !ok {
		return callmeback.ErrForwardNotFound
	}
	if err := s.ForwardService.DeleteForward(c.Context(), id, userFrom(c).ID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}
