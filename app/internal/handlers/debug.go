package handlers

import (
	"errors"
	"io"
	"net/http"
	"strings"
)

// maxEchoBodyBytes bounds how much of a POST body /echo will read — plenty
// for a demo payload, not enough to make an otherwise-uncapped endpoint a
// resource-exhaustion vector.
const maxEchoBodyBytes = 1 << 20 // 1 MiB

// Headers shows all request headers — used to debug what a reverse proxy sends through.
func (h *Handlers) Headers(w http.ResponseWriter, r *http.Request) {
	headers := make(map[string]string)
	for name, values := range r.Header {
		headers[name] = strings.Join(values, ", ")
	}

	writeJSON(w, headers)
}

// Echo echoes back the request body — used to debug proxy buffering of POST requests.
func (h *Handlers) Echo(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxEchoBodyBytes)

	body, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "failed to read body", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]interface{}{
		"method":  r.Method,
		"headers": r.Header,
		"body":    string(body),
	})
}
