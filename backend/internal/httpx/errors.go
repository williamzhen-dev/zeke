// Package httpx holds the HTTP plumbing shared by all handlers.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// Error is an error whose status and detail are safe to show to the client.
type Error struct {
	Status int
	Detail string
	// Err is the underlying cause, never sent to the client.
	Err error
}

// NewError returns a client-facing error.
func NewError(status int, detail string) *Error {
	return &Error{Status: status, Detail: detail}
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Detail + ": " + e.Err.Error()
	}
	return e.Detail
}

func (e *Error) Unwrap() error { return e.Err }

// Problem is an RFC 9457 problem details body.
type Problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// WriteProblem writes an application/problem+json response.
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, detail string) {
	body, err := json.Marshal(Problem{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Detail:    detail,
		RequestID: RequestIDFrom(r.Context()),
	})
	if err != nil { // unreachable: Problem holds only strings and ints
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	write(w, "application/problem+json", status, body)
}

// HandlerFunc is an HTTP handler that reports failure by returning an error.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// Handler adapts h to an http.HandlerFunc, turning returned errors into
// problem responses. h must not write a response if it returns an error.
func Handler(logger *slog.Logger, h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := h(w, r)
		if err == nil {
			return
		}

		status, detail := http.StatusInternalServerError, ""
		var httpErr *Error
		switch {
		case errors.As(err, &httpErr):
			status, detail = httpErr.Status, httpErr.Detail
		case errors.Is(err, context.DeadlineExceeded):
			status, detail = http.StatusGatewayTimeout, "request timed out"
		}

		if status >= http.StatusInternalServerError {
			logger.ErrorContext(r.Context(), "request failed",
				"error", err, "request_id", RequestIDFrom(r.Context()))
		}
		WriteProblem(w, r, status, detail)
	}
}
