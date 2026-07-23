// Package handlers implements the demo server's HTTP endpoints.
package handlers

import (
	"net/http"
	"sync"

	"nginx-lab/internal/config"
)

type Response struct {
	Hostname    string `json:"hostname"`
	RequestID   string `json:"request_id"`
	Time        string `json:"time"`
	ServerColor string `json:"server_color"`
	Message     string `json:"message"`
}

// Handlers holds the shared state behind the demo server's endpoints.
type Handlers struct {
	cfg config.Config

	healthMu   sync.RWMutex
	failHealth bool
}

func New(cfg config.Config) *Handlers {
	return &Handlers{cfg: cfg}
}

// Mux builds the routed handler for the whole application.
func (h *Handlers) Mux() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/", h.Root)
	mux.HandleFunc("/health", h.Health)
	mux.HandleFunc("/health/fail", h.ToggleHealth)
	mux.HandleFunc("/health/ok", h.ToggleHealth)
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

	return mux
}
