package handlers

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Delay sleeps for N seconds before responding — used to test timeouts and graceful shutdown.
func (h *Handlers) Delay(w http.ResponseWriter, r *http.Request) {
	secondsStr := strings.TrimPrefix(r.URL.Path, "/delay/")

	seconds, err := strconv.Atoi(secondsStr)
	if err != nil || seconds < 0 || seconds > 30 {
		http.Error(w, "invalid delay: must be 0-30 seconds", http.StatusBadRequest)
		return
	}

	time.Sleep(time.Duration(seconds) * time.Second)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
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

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "success",
	})
}

// Status returns the requested HTTP status code — used to test how nginx handles different responses.
func (h *Handlers) Status(w http.ResponseWriter, r *http.Request) {
	codeStr := strings.TrimPrefix(r.URL.Path, "/status/")

	code, err := strconv.Atoi(codeStr)
	if err != nil || code < 100 || code > 599 {
		http.Error(w, "invalid status code: must be 100-599", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": code,
	})
}
