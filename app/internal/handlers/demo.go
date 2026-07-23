package handlers

import (
	"math/rand"
	"net/http"
	"time"
)

// Delay sleeps for N seconds before responding — used to test timeouts and
// graceful shutdown. If the client (or a proxy in front of it) gives up
// before the delay elapses, the handler aborts instead of sleeping to
// completion for no one.
func (h *Handlers) Delay(w http.ResponseWriter, r *http.Request) {
	seconds, ok := parsePathInt(r.URL.Path, "/delay/", 0, 30)
	if !ok {
		http.Error(w, "invalid delay: must be 0-30 seconds", http.StatusBadRequest)
		return
	}

	select {
	case <-time.After(time.Duration(seconds) * time.Second):
	case <-r.Context().Done():
		return
	}

	writeJSON(w, map[string]interface{}{
		"message": "delay completed",
		"seconds": seconds,
	})
}

// RandomError returns 200 or 500 randomly — used to test retry logic and error handling.
func (h *Handlers) RandomError(w http.ResponseWriter, r *http.Request) {
	if rand.Intn(2) == 0 {
		http.Error(w, "random error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]interface{}{
		"message": "success",
	})
}

// Status returns the requested HTTP status code — used to test how nginx handles different responses.
func (h *Handlers) Status(w http.ResponseWriter, r *http.Request) {
	code, ok := parsePathInt(r.URL.Path, "/status/", 100, 599)
	if !ok {
		http.Error(w, "invalid status code: must be 100-599", http.StatusBadRequest)
		return
	}

	writeJSONStatus(w, code, map[string]interface{}{
		"status": code,
	})
}
