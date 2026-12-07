package http

import (
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/gofiber/fiber/v3"

	"github.com/audryus/callmeback"
)

// endpointResponse is an endpoint, with the URL to give the system that
// sends callbacks.
type endpointResponse struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	URL            string     `json:"url"`
	CreatedAt      time.Time  `json:"created_at"`
	CallbackCount  int64      `json:"callback_count"`
	LastCallbackAt *time.Time `json:"last_callback_at"`
	Owner          bool       `json:"owner"` // the signed-in user may clear and delete it
	Keep           int        `json:"keep"`  // how many requests it keeps, the newest
}

func (s *Server) endpointResponse(c fiber.Ctx, e *callmeback.Endpoint) *endpointResponse {
	user := userFrom(c)
	return &endpointResponse{
		Owner:          user != nil && user.ID == e.UserID,
		Keep:           s.Limits.CallbacksPerEndpoint,
		ID:             e.ID,
		Name:           e.Name,
		URL:            s.PublicURL + capturePrefix + e.ID,
		CreatedAt:      e.CreatedAt,
		CallbackCount:  e.CallbackCount,
		LastCallbackAt: e.LastCallbackAt,
	}
}

// callbackSummaryResponse is a callback in a list: no headers or body.
type callbackSummaryResponse struct {
	ID          string    `json:"id"`
	Method      string    `json:"method"`
	Path        string    `json:"path"`
	Query       string    `json:"query"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	ReceivedAt  time.Time `json:"received_at"`
}

// callbackResponse is a whole callback. Body is the body as text when it is
// valid UTF-8 (BodyEncoding "utf8"), else in standard base64 ("base64").
type callbackResponse struct {
	ID           string              `json:"id"`
	Method       string              `json:"method"`
	Path         string              `json:"path"`
	Query        string              `json:"query"`
	Headers      map[string][]string `json:"headers"`
	Body         any                 `json:"body"`
	BodyEncoding string              `json:"body_encoding"`
	ContentType  string              `json:"content_type"`
	RemoteAddr   string              `json:"remote_addr"`
	ReceivedAt   time.Time           `json:"received_at"`
}

// handleListEndpoints returns the user's endpoints, newest first.
func (s *Server) handleListEndpoints(c fiber.Ctx) error {
	endpoints, err := s.EndpointService.FindEndpointsByUser(c.Context(), userFrom(c).ID)
	if err != nil {
		return err
	}
	out := make([]*endpointResponse, len(endpoints))
	for i, e := range endpoints {
		out[i] = s.endpointResponse(c, e)
	}
	return c.JSON(fiber.Map{"endpoints": out})
}

// handleCreateEndpoint creates an endpoint for the user, with an optional
// name.
func (s *Server) handleCreateEndpoint(c fiber.Ctx) error {
	var body struct {
		Name string `json:"name"`
	}
	if len(c.Body()) > 0 {
		if err := c.Bind().JSON(&body); err != nil {
			return callmeback.ErrInvalidRequest
		}
	}
	name, err := callmeback.ValidateEndpointName(body.Name)
	if err != nil {
		return err
	}
	e := &callmeback.Endpoint{UserID: userFrom(c).ID, Name: name}
	if err := s.EndpointService.CreateEndpoint(c.Context(), e); err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(s.endpointResponse(c, e))
}

// handleGetEndpoint returns an endpoint to anyone with its link.
func (s *Server) handleGetEndpoint(c fiber.Ctx) error {
	e, err := s.endpoint(c)
	if err != nil {
		return err
	}
	return c.JSON(s.endpointResponse(c, e))
}

// handleDeleteEndpoint deletes one of the user's endpoints and its
// callbacks; its URL stops capturing at once.
func (s *Server) handleDeleteEndpoint(c fiber.Ctx) error {
	id, ok := parseID(c.Params("id"))
	if !ok {
		return callmeback.ErrEndpointNotFound
	}
	if err := s.EndpointService.DeleteEndpoint(c.Context(), id, userFrom(c).ID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// handleListCallbacks returns an endpoint's callbacks, newest first, at most
// MaxCallbacksPage. With ?after=<callback id>, only the newer ones: the
// frontend polls with the newest it has. Anyone with the link may read them.
func (s *Server) handleListCallbacks(c fiber.Ctx) error {
	e, err := s.endpoint(c)
	if err != nil {
		return err
	}
	after := c.Query("after")
	if after != "" {
		var ok bool
		if after, ok = parseID(after); !ok {
			return callmeback.ErrInvalidRequest
		}
	}
	callbacks, err := s.CallbackService.FindCallbacks(c.Context(), callmeback.CallbackFilter{EndpointID: e.ID, After: after})
	if err != nil {
		return err
	}
	out := make([]callbackSummaryResponse, len(callbacks)) // one allocation, not one per item
	for i, cb := range callbacks {
		out[i] = callbackSummaryResponse{
			ID:          cb.ID,
			Method:      cb.Method,
			Path:        cb.Path,
			Query:       cb.Query,
			ContentType: cb.ContentType,
			Size:        cb.Size,
			ReceivedAt:  cb.ReceivedAt,
		}
	}
	return c.JSON(fiber.Map{"callbacks": out})
}

// handleGetCallback returns one callback of an endpoint, with its headers
// and body, to anyone with the endpoint's link.
func (s *Server) handleGetCallback(c fiber.Ctx) error {
	e, err := s.endpoint(c)
	if err != nil {
		return err
	}
	id, ok := parseID(c.Params("cid"))
	if !ok {
		return callmeback.ErrCallbackNotFound
	}
	cb, err := s.CallbackService.FindCallback(c.Context(), e.ID, id)
	if err != nil {
		return err
	}
	out := &callbackResponse{
		ID:           cb.ID,
		Method:       cb.Method,
		Path:         cb.Path,
		Query:        cb.Query,
		Headers:      cb.Headers,
		Body:         string(cb.Body),
		BodyEncoding: "utf8",
		ContentType:  cb.ContentType,
		RemoteAddr:   cb.RemoteAddr,
		ReceivedAt:   cb.ReceivedAt,
	}
	if !utf8.Valid(cb.Body) {
		// encoding/json writes []byte in standard base64.
		out.Body, out.BodyEncoding = cb.Body, "base64"
	}
	return c.JSON(out)
}

// handleDeleteCallbacks empties one of the user's endpoints.
func (s *Server) handleDeleteCallbacks(c fiber.Ctx) error {
	e, err := s.ownEndpoint(c)
	if err != nil {
		return err
	}
	if err := s.CallbackService.DeleteCallbacks(c.Context(), e.ID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// endpoint returns the endpoint of the path's :id, whoever owns it.
func (s *Server) endpoint(c fiber.Ctx) (*callmeback.Endpoint, error) {
	id, ok := parseID(c.Params("id"))
	if !ok {
		return nil, callmeback.ErrEndpointNotFound
	}
	return s.EndpointService.FindEndpoint(c.Context(), id)
}

// ownEndpoint returns the endpoint of the path's :id if the user owns it.
// Another user's endpoint is ENDPOINT_NOT_FOUND: only its owner changes it.
func (s *Server) ownEndpoint(c fiber.Ctx) (*callmeback.Endpoint, error) {
	e, err := s.endpoint(c)
	if err != nil {
		return nil, err
	}
	if e.UserID != userFrom(c).ID {
		return nil, callmeback.ErrEndpointNotFound
	}
	return e, nil
}

// parseID returns s in canonical form if it is a UUID. IDs reach Postgres
// only through here, so a malformed one is a 404, not a database error.
func parseID(s string) (string, bool) {
	id, err := uuid.Parse(s)
	if err != nil {
		return "", false
	}
	return id.String(), true
}
