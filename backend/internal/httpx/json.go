package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

// MaxBodyBytes is the largest request body DecodeJSON accepts.
const MaxBodyBytes = 1 << 20

// WriteJSON writes v as a JSON response. It returns an error only if v cannot
// be encoded, in which case nothing has been written.
func WriteJSON(w http.ResponseWriter, status int, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode response: %w", err)
	}
	write(w, "application/json", status, body)
	return nil
}

func write(w http.ResponseWriter, contentType string, status int, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	// A write error means the client has gone away; there is nothing to do.
	_, _ = w.Write(body)
}

// DecodeJSON reads a single JSON value from the request body into dst. Unknown
// fields are rejected. Returned errors are *Error values.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	// Requiring a JSON content type also stops cross-site HTML forms.
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return NewError(http.StatusUnsupportedMediaType, "Content-Type must be application/json")
	}

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return decodeError(err)
		}
		return NewError(http.StatusBadRequest, "body must contain a single JSON value")
	}
	return nil
}

func decodeError(err error) *Error {
	var (
		syntax   *json.SyntaxError
		badType  *json.UnmarshalTypeError
		tooLarge *http.MaxBytesError
	)
	status, detail := http.StatusBadRequest, "invalid JSON body"
	switch {
	case errors.As(err, &tooLarge):
		status, detail = http.StatusRequestEntityTooLarge, "body is too large"
	case errors.Is(err, io.EOF):
		detail = "body must not be empty"
	case errors.Is(err, io.ErrUnexpectedEOF), errors.As(err, &syntax):
		detail = "body is malformed JSON"
	case errors.As(err, &badType):
		detail = fmt.Sprintf("wrong type for field %q", badType.Field)
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		detail = strings.TrimPrefix(err.Error(), "json: ")
	}
	return &Error{Status: status, Detail: detail, Err: err}
}
