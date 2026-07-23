package handlers

import (
	"fmt"
	"net/http"
)

func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	h.healthMu.RLock()
	unhealthy := h.failHealth
	h.healthMu.RUnlock()

	if unhealthy {
		http.Error(w, "unhealthy", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "healthy")
}

// ToggleHealth flips failHealth based on whether /health/fail or /health/ok was hit.
func (h *Handlers) ToggleHealth(w http.ResponseWriter, r *http.Request) {
	h.healthMu.Lock()
	defer h.healthMu.Unlock()

	if r.URL.Path == "/health/fail" {
		h.failHealth = true
		fmt.Fprintln(w, "Health set to FAIL")
	} else {
		h.failHealth = false
		fmt.Fprintln(w, "Health set to OK")
	}
}

func (h *Handlers) Ready(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "ready")
}
