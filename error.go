package callmeback

// Application error codes, sent to clients as error.code. They are part of
// the API: renaming one breaks the frontend. http/error.go maps each to a
// status.
const (
	CodeInternal         = "INTERNAL_ERROR"
	CodeInvalidRequest   = "INVALID_REQUEST"
	CodeUnauthorized     = "UNAUTHORIZED"
	CodeForbidden        = "FORBIDDEN"
	CodeNotFound         = "NOT_FOUND"
	CodeInvalidCode      = "INVALID_CODE"
	CodeTooManyRequests  = "TOO_MANY_REQUESTS"
	CodeSignInRequired   = "SIGN_IN_REQUIRED"
	CodeSignInFailed     = "SIGN_IN_FAILED"
	CodeEndpointNotFound = "ENDPOINT_NOT_FOUND"
	CodeCallbackNotFound = "CALLBACK_NOT_FOUND"
	CodePayloadTooLarge  = "PAYLOAD_TOO_LARGE"
	CodeEndpointLimit    = "ENDPOINT_LIMIT"
	CodeForwardNotFound  = "FORWARD_NOT_FOUND"
	CodeForwardLimit     = "FORWARD_LIMIT"
	CodeInvalidURL       = "INVALID_URL"
	CodeInvalidHeader    = "INVALID_HEADER"
	CodeDeliveryNotFound = "DELIVERY_NOT_FOUND"
)

// Error is an application error. Code is machine-readable and Message is safe
// to show to the user. It knows nothing about HTTP.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}

// Errors returned by the services and handlers. Compare with errors.Is; the
// http package turns them into responses, anything else into ErrInternal.
var (
	ErrInternal         = &Error{CodeInternal, "An internal error occurred."}
	ErrInvalidRequest   = &Error{CodeInvalidRequest, "The request is invalid."}
	ErrUnauthorized     = &Error{CodeUnauthorized, "Missing or invalid token."}
	ErrForbidden        = &Error{CodeForbidden, "Requests from this origin are not allowed."}
	ErrNotFound         = &Error{CodeNotFound, "Not found."}
	ErrInvalidCode      = &Error{CodeInvalidCode, "The code is wrong or has expired."}
	ErrTooManyRequests  = &Error{CodeTooManyRequests, "Too many attempts. Try again later."}
	ErrSignInRequired   = &Error{CodeSignInRequired, "Sign in to continue."}
	ErrSignInFailed     = &Error{CodeSignInFailed, "The sign-in was cancelled or failed."}
	ErrEndpointNotFound = &Error{CodeEndpointNotFound, "This endpoint doesn't exist."}
	ErrCallbackNotFound = &Error{CodeCallbackNotFound, "This callback doesn't exist."}
	ErrPayloadTooLarge  = &Error{CodePayloadTooLarge, "The body is larger than 1 MiB."}
	ErrEndpointLimit    = &Error{CodeEndpointLimit, "You have reached the endpoint limit. Delete one to create another."}
	ErrForwardNotFound  = &Error{CodeForwardNotFound, "This callback doesn't exist."}
	ErrForwardLimit     = &Error{CodeForwardLimit, "You have reached the callback limit. Delete one to create another."}
	ErrInvalidURL       = &Error{CodeInvalidURL, "The URL must be a public http or https address, or localhost."}
	// ErrDeliveryNotFound: not a pending request of the user's browser-sent
	// callbacks (sent, failed, deleted, or someone else's).
	ErrDeliveryNotFound = &Error{CodeDeliveryNotFound, "This request is not waiting to be sent."}
	ErrInvalidHeader    = &Error{CodeInvalidHeader, "A header name or value is not allowed."}
)
