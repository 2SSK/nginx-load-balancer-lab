// Package handlers implements the demo server's HTTP endpoints.
package handlers

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"nginx-lab/internal/config"
	"nginx-lab/internal/middleware"
)

// Response is the JSON payload served by the root endpoint for non-browser clients.
type Response struct {
	Hostname    string `json:"hostname"`
	RequestID   string `json:"request_id"`
	Time        string `json:"time"`
	ServerColor string `json:"server_color"`
	Message     string `json:"message"`
}

// maxConcurrentStress bounds how many /cpu and /memory requests may run at
// once. Each request already caps its own resource use, but with no
// concurrency limit those per-request caps multiply: enough simultaneous
// requests turn a "capped demo" into a real host-level resource exhaustion.
const maxConcurrentStress = 4

// Handlers holds the shared state behind the demo server's endpoints.
type Handlers struct {
	cfg config.Config

	healthMu   sync.RWMutex
	failHealth bool

	stressSem chan struct{}
}

// New builds a Handlers ready to serve requests for the given configuration.
func New(cfg config.Config) *Handlers {
	return &Handlers{
		cfg:       cfg,
		stressSem: make(chan struct{}, maxConcurrentStress),
	}
}

// Mux builds the routed handler for the whole application.
func (h *Handlers) Mux() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/", h.Root)
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/health/fail", h.FailHealth)
	mux.HandleFunc("/health/ok", h.OKHealth)
	mux.HandleFunc("/ready", h.Ready)
	mux.HandleFunc("/env", h.Env)
	mux.HandleFunc("/headers", h.Headers)
	mux.HandleFunc("/echo", h.Echo)
	mux.HandleFunc("/delay/", h.Delay)
	mux.HandleFunc("/random-error", h.RandomError)
	mux.HandleFunc("/status/", h.Status)
	mux.HandleFunc("/cpu", h.CPU)
	mux.HandleFunc("/memory", h.Memory)
	mux.HandleFunc("/crash", h.Crash)
	mux.HandleFunc("/hang/on", h.HangOn)
	mux.HandleFunc("/hang/off", h.HangOff)
	mux.HandleFunc("/cluster/node", h.ClusterNode)
	mux.HandleFunc("/cluster/status", h.ClusterStatus)
	mux.HandleFunc("/cluster/peer/hang/on", h.PeerHangOn)
	mux.HandleFunc("/cluster/peer/hang/off", h.PeerHangOff)
	mux.HandleFunc("/cluster/peer/crash", h.PeerCrash)
	mux.HandleFunc("/cluster/target/hang/on", h.TargetHangOn)
	mux.HandleFunc("/cluster/target/hang/off", h.TargetHangOff)
	mux.HandleFunc("/cluster/vrrp", h.VRRPState)

	// Register VRRP gauge metric lazily, wired to the holdsVIP check.
	middleware.RegisterVRRPGauge(h.holdsVIP)

	mux.Handle("/metrics", promhttp.Handler())

	return mux
}

// requireMethod reports whether r.Method matches method, writing a 405 (with
// the correct Allow header) and returning false otherwise.
//
// This can't be done via ServeMux's "METHOD /path" pattern syntax alone: the
// app also registers a catch-all "/" handler (for the root JSON/dashboard
// route), and a bare "/" pattern matches every method at every path. Given
// both "POST /crash" and "/" as candidates, a GET request doesn't match the
// former (wrong method) and does match the latter, so ServeMux picks "/" —
// it never reaches the "no method matched" case that triggers an automatic
// 405. Checking the method inside the handler sidesteps that entirely.
func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method != method {
		w.Header().Set("Allow", method)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	return true
}

// writeJSON writes v as a JSON response body, logging (rather than silently
// discarding) any encode failure — most commonly a client disconnecting
// mid-response.
func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("failed to write json response", "error", err)
	}
}

// writeJSONStatus is writeJSON with an explicit status code, for handlers
// that need to report something other than 200.
func writeJSONStatus(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("failed to write json response", "error", err)
	}
}
