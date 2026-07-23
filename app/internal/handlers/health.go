package handlers

import (
	"fmt"
	"log/slog"
	"net/http"
)

// Health reports 200 unless FailHealth has toggled the server unhealthy.
func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	h.healthMu.RLock()
	unhealthy := h.failHealth
	h.healthMu.RUnlock()

	if unhealthy {
		http.Error(w, "unhealthy", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprintln(w, "healthy"); err != nil {
		slog.Error("failed to write health response", "error", err)
	}
}

// FailHealth makes subsequent Health calls report unhealthy, for failover testing.
func (h *Handlers) FailHealth(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	h.healthMu.Lock()
	h.failHealth = true
	h.healthMu.Unlock()

	if _, err := fmt.Fprintln(w, "Health set to FAIL"); err != nil {
		slog.Error("failed to write health toggle response", "error", err)
	}
}

// OKHealth makes subsequent Health calls report healthy again.
func (h *Handlers) OKHealth(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	h.healthMu.Lock()
	h.failHealth = false
	h.healthMu.Unlock()

	if _, err := fmt.Fprintln(w, "Health set to OK"); err != nil {
		slog.Error("failed to write health toggle response", "error", err)
	}
}

// Ready reports whether the server is ready to accept traffic.
func (h *Handlers) Ready(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprintln(w, "ready"); err != nil {
		slog.Error("failed to write ready response", "error", err)
	}
}
