package handlers

import (
	"crypto/subtle"
	"fmt"
	"log/slog"
	"net/http"
	"os"
)

// healthToken gates the /health/fail and /health/ok endpoints. When set to a
// non-empty value, callers must provide an X-Health-Token header matching this
// value. When empty (the default), the endpoints are accessible without a token
// for lab convenience.
var healthToken = os.Getenv("HEALTH_TOKEN")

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

// requireHealthToken checks whether the request carries a valid health token.
// If healthToken is set and does not match, returns 403 Forbidden.
// The comparison is constant-time (crypto/subtle) so a timing side channel
// can't leak the token character by character.
func requireHealthToken(w http.ResponseWriter, r *http.Request) bool {
	if healthToken == "" {
		return true
	}
	got := r.Header.Get("X-Health-Token")
	if subtle.ConstantTimeCompare([]byte(got), []byte(healthToken)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}
	return true
}

// FailHealth makes subsequent Health calls report unhealthy, for failover testing.
// Requires POST and, if HEALTH_TOKEN is set, a matching X-Health-Token header.
func (h *Handlers) FailHealth(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if !requireHealthToken(w, r) {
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
// Requires POST and, if HEALTH_TOKEN is set, a matching X-Health-Token header.
func (h *Handlers) OKHealth(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if !requireHealthToken(w, r) {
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
