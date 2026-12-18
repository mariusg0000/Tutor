// Package errorutil provides shared HTTP JSON response writing and request
// body parsing helpers used by the server handlers.
package errorutil

import (
	"encoding/json"
	"net/http"
)

// maxBodyBytes is the maximum accepted request body size (10 MiB).
const maxBodyBytes = 10 << 20

// WriteJSON writes v as a JSON response body with the given status code.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	body, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = w.Write(body)
}

// WriteError writes a JSON error response body {"error":"<code>"}.
func WriteError(w http.ResponseWriter, status int, code string) {
	WriteJSON(w, status, map[string]string{"error": code})
}

// ParseJSONBody decodes the request body into dst, rejecting unknown fields
// and bodies larger than 10 MiB. Any parse failure returns an error.
func ParseJSONBody(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst)
}
