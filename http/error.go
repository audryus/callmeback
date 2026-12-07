package http

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v3"

	"github.com/audryus/callmeback"
)

// statusByCode maps application error codes to HTTP status codes. It is the
// only place statuses are chosen for errors; a code missing here answers 500.
var statusByCode = map[string]int{
	callmeback.CodeInternal:         fiber.StatusInternalServerError,
	callmeback.CodeInvalidRequest:   fiber.StatusBadRequest,
	callmeback.CodeUnauthorized:     fiber.StatusUnauthorized,
	callmeback.CodeForbidden:        fiber.StatusForbidden,
	callmeback.CodeNotFound:         fiber.StatusNotFound,
	callmeback.CodeInvalidCode:      fiber.StatusUnauthorized,
	callmeback.CodeTooManyRequests:  fiber.StatusTooManyRequests,
	callmeback.CodeSignInRequired:   fiber.StatusUnauthorized,
	callmeback.CodeSignInFailed:     fiber.StatusUnauthorized,
	callmeback.CodeEndpointNotFound: fiber.StatusNotFound,
	callmeback.CodeCallbackNotFound: fiber.StatusNotFound,
	callmeback.CodePayloadTooLarge:  fiber.StatusRequestEntityTooLarge,
	callmeback.CodeEndpointLimit:    fiber.StatusConflict,
	callmeback.CodeForwardNotFound:  fiber.StatusNotFound,
	callmeback.CodeForwardLimit:     fiber.StatusConflict,
	callmeback.CodeDeliveryNotFound: fiber.StatusNotFound,
	callmeback.CodeInvalidURL:       fiber.StatusBadRequest,
	callmeback.CodeInvalidHeader:    fiber.StatusBadRequest,
}

// errorBody is the body of every error response:
// {"error": {"code": ..., "message": ...}}.
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error errorBody `json:"error"`
}

// appError returns the application error err is, and whether it is one.
// Fiber's own errors (unknown route, body over BodyLimit) become theirs.
func appError(err error) (*callmeback.Error, bool) {
	if appErr, ok := errors.AsType[*callmeback.Error](err); ok {
		return appErr, true
	}
	if fe, ok := errors.AsType[*fiber.Error](err); ok {
		switch fe.Code {
		case fiber.StatusNotFound:
			return callmeback.ErrNotFound, true
		case fiber.StatusRequestEntityTooLarge:
			return callmeback.ErrPayloadTooLarge, true
		case fiber.StatusMethodNotAllowed, fiber.StatusBadRequest:
			return callmeback.ErrInvalidRequest, true
		}
	}
	return callmeback.ErrInternal, false
}

// status returns the HTTP status of err.
func status(err error) int {
	appErr, _ := appError(err)
	if code, ok := statusByCode[appErr.Code]; ok {
		return code
	}
	return fiber.StatusInternalServerError
}

// handleError is Fiber's ErrorHandler: it writes err as a JSON response.
// Unknown errors become a generic INTERNAL_ERROR; their details are only
// logged.
func (s *Server) handleError(c fiber.Ctx, err error) error {
	log := s.log.With("method", c.Method(), "path", c.Path())

	// An application error is expected (bad input, signed out, ...): INFO.
	// Anything else is a bug or an outage: ERROR, its cause hidden from the
	// client.
	appErr, ok := appError(err)
	if ok {
		log.InfoContext(c.Context(), "request failed", slog.Any("error", err))
	} else {
		log.ErrorContext(c.Context(), "unexpected error", slog.Any("error", err))
	}
	return c.Status(status(err)).JSON(errorResponse{Error: errorBody{Code: appErr.Code, Message: appErr.Message}})
}
