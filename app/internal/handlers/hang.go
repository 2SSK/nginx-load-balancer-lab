package handlers

import (
	"fmt"
	"log/slog"
	"net/http"

	"nginx-lab/internal/middleware"
)

// HangOn makes the server simulate being unresponsive (a hang, not a clean
// crash) — for testing nginx's load-balancer failover and keepalived's
// health-tracked failover against a realistic "backend is stuck" scenario,
// as opposed to /crash's clean process exit.
func (h *Handlers) HangOn(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	middleware.SetHung(true)
	if _, err := fmt.Fprintln(w, "App is now HUNG — simulating an unresponsive server"); err != nil {
		slog.Error("failed to write hang response", "error", err)
	}
}

// HangOff clears the hang simulation, restoring normal responses.
func (h *Handlers) HangOff(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	middleware.SetHung(false)
	if _, err := fmt.Fprintln(w, "App is responsive again"); err != nil {
		slog.Error("failed to write hang response", "error", err)
	}
}
