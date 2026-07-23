package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// Headers shows all request headers — used to debug what a reverse proxy sends through.
func (h *Handlers) Headers(w http.ResponseWriter, r *http.Request) {
	headers := make(map[string]string)
	for name, values := range r.Header {
		headers[name] = strings.Join(values, ", ")
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(headers)
}

// Echo echoes back the request body — used to debug proxy buffering of POST requests.
func (h *Handlers) Echo(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read body", http.StatusInternalServerError)
		return
	}
	defer r.Body.Close()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"method":  r.Method,
		"headers": r.Header,
		"body":    string(body),
	})
}
