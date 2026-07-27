package handlers

import (
	"bytes"
	"embed"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"nginx-lab/internal/middleware"
)

//go:embed templates/homepage.html.tmpl templates/partials/*.tmpl
var homepageFS embed.FS

var homepageTmpl = template.Must(template.ParseFS(homepageFS, "templates/homepage.html.tmpl", "templates/partials/*.tmpl"))

type homepageData struct {
	Hostname    string
	ServerColor string
	Version     string
	Port        string
	AccentColor string
	VIPAddress  string
	DNSName     string
}

var accentColors = map[string]string{
	"blue": "#2959aa",
	"red":  "#8c4351",
}

// accentColorFor maps a server color to a legible accent hex for the light theme.
func accentColorFor(serverColor string) string {
	if c, ok := accentColors[serverColor]; ok {
		return c
	}
	return "#6172b0"
}

// Root serves the HTML dashboard to browsers and the JSON payload to everything else.
func (h *Handlers) Root(w http.ResponseWriter, r *http.Request) {
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		h.Homepage(w, r)
		return
	}

	writeJSON(w, Response{
		Hostname:    h.cfg.Hostname,
		RequestID:   middleware.RequestIDFromContext(r.Context()),
		Time:        time.Now().Format(time.RFC3339),
		ServerColor: h.cfg.ServerColor,
		Message:     "Hello from " + h.cfg.Hostname + "!",
	})
}

// Homepage renders the HTML dashboard. It renders into a buffer first so a
// template failure produces a clean 500 instead of a partially-written
// response with a superfluous trailing error message.
func (h *Handlers) Homepage(w http.ResponseWriter, r *http.Request) {
	data := homepageData{
		Hostname:    h.cfg.Hostname,
		ServerColor: h.cfg.ServerColor,
		Version:     h.cfg.Version,
		Port:        h.cfg.Port,
		AccentColor: accentColorFor(h.cfg.ServerColor),
		VIPAddress:  h.cfg.VIPAddress,
		DNSName:     h.cfg.DNSName,
	}

	var buf bytes.Buffer
	if err := homepageTmpl.Execute(&buf, data); err != nil {
		slog.Error("failed to render homepage template", "error", err)
		http.Error(w, "failed to render homepage", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html")
	if _, err := buf.WriteTo(w); err != nil {
		slog.Error("failed to write homepage response", "error", err)
	}
}
