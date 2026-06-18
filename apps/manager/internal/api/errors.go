package api

import "net/http"

// APIError is a handler-returned error that carries the HTTP status to send
// to the client and an optional internal cause logged server-side.
// The cause is never included in the response body.
type APIError struct {
	Status  int
	Message string
	cause   error
}

func (e *APIError) Error() string { return e.Message }
func (e *APIError) Unwrap() error { return e.cause }

func ErrBadRequest(msg string) *APIError {
	return &APIError{Status: http.StatusBadRequest, Message: msg}
}

func ErrNotFound(msg string) *APIError {
	return &APIError{Status: http.StatusNotFound, Message: msg}
}

func ErrInternal(msg string, cause error) *APIError {
	return &APIError{Status: http.StatusInternalServerError, Message: msg, cause: cause}
}

func ErrUnavailable(msg string, cause error) *APIError {
	return &APIError{Status: http.StatusServiceUnavailable, Message: msg, cause: cause}
}
