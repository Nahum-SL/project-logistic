// Package httpx holds the HTTP mechanics shared by every module handler:
// strict JSON decoding, JSON and error responses, and parsing of path and
// query values.
//
// It deliberately contains no module-specific public messages and no mapping
// from domain errors to status codes. Each module keeps those, because they
// are part of that module's API contract.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// MaxRequestBodyBytes is the largest request body DecodeJSON accepts.
const MaxRequestBodyBytes = 1 << 20

// ErrInvalidID is returned by ParsePathID for anything that is not a
// positive unsigned 64-bit integer.
var ErrInvalidID = errors.New("ID must be a positive integer")

// ErrorResponse is the JSON body of every error response.
type ErrorResponse struct {
	Error string `json:"error"`
}

// WriteJSON writes value as a JSON response with the given status.
func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	// The status line is already on the wire. If encoding fails there is no
	// safe HTTP recovery, so the error is intentionally dropped.
	_ = json.NewEncoder(w).Encode(value)
}

// WriteError writes message as an ErrorResponse with the given status.
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, ErrorResponse{
		Error: message,
	})
}

// IsJSONContentType reports whether the Content-Type header value is
// application/json, ignoring case and parameters such as charset.
func IsJSONContentType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)

	return err == nil && strings.EqualFold(mediaType, "application/json")
}

// DecodeJSON decodes exactly one JSON value from the request body into
// destination. It limits the body to MaxRequestBodyBytes, rejects unknown
// fields, and rejects any content after the first value.
//
// When the body exceeds the limit the returned error wraps
// *http.MaxBytesError, so callers can detect it with errors.As.
func DecodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBodyBytes)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("decode request body: %w", err)
	}

	var extra any

	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request body must contain a single JSON value")
		}

		return fmt.Errorf("decode trailing JSON: %w", err)
	}

	return nil
}

// ParsePathID parses a path value as a positive unsigned integer.
func ParsePathID(value string) (uint64, error) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		return 0, ErrInvalidID
	}

	return id, nil
}

// ParseQueryInt reads an optional integer query parameter. A missing
// parameter yields 0. A repeated or non-integer parameter is an error whose
// message is safe to show to clients: it names the key but never echoes the
// supplied value.
func ParseQueryInt(query url.Values, key string) (int, error) {
	values, exists := query[key]
	if !exists {
		return 0, nil
	}

	if len(values) != 1 {
		return 0, fmt.Errorf("query parameter %q must not be repeated", key)
	}

	value, err := strconv.Atoi(values[0])
	if err != nil {
		return 0, fmt.Errorf("query parameter %q must be an integer", key)
	}

	return value, nil
}
