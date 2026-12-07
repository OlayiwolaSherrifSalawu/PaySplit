package httpserver

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

const maxBodyBytes = 1 << 20 // 1 MiB: no legitimate API request is bigger

// ErrorBody is the one error shape every API response uses.
type ErrorBody struct {
	Error   string            `json:"error"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	WriteJSON(w, status, ErrorBody{Error: code, Message: message, Fields: fields})
}

// DecodeJSON reads one JSON object into dst. On failure it writes the error
// response itself and returns false, so handlers just `return`.
//
// Requiring Content-Type: application/json is also a CSRF layer: a plain
// HTML form on another site can't send that header without a CORS preflight.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		WriteError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send JSON with Content-Type: application/json.", nil)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields() // a stray "role":"admin" is rejected, not ignored
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			WriteError(w, http.StatusRequestEntityTooLarge, "body_too_large", "Request body is too large.", nil)
			return false
		}
		WriteError(w, http.StatusBadRequest, "bad_request", "Request body is not valid JSON for this endpoint.", nil)
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		WriteError(w, http.StatusBadRequest, "bad_request", "Send exactly one JSON object.", nil)
		return false
	}
	return true
}
