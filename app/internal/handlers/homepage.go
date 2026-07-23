package handlers

import (
	"embed"
	"encoding/json"
	"html/template"
	"net/http"
	"strings"
	"time"

	"nginx-lab/internal/middleware"
)

//go:embed templates/homepage.html.tmpl
var homepageFS embed.FS

var homepageTmpl = template.Must(template.ParseFS(homepageFS, "templates/homepage.html.tmpl"))

type homepageData struct {
	Hostname    string
	ServerColor string
	Version     string
	Port        string
	AccentColor string
}

var accentColors = map[string]string{
	"blue": "#2959aa",
	"red":  "#8c4351",
}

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

	resp := Response{
		Hostname:    h.cfg.Hostname,
		RequestID:   middleware.RequestIDFromContext(r.Context()),
		Time:        time.Now().Format(time.RFC3339),
		ServerColor: h.cfg.ServerColor,
		Message:     "Hello from " + h.cfg.Hostname + "!",
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (h *Handlers) Homepage(w http.ResponseWriter, r *http.Request) {
	data := homepageData{
		Hostname:    h.cfg.Hostname,
		ServerColor: h.cfg.ServerColor,
		Version:     h.cfg.Version,
		Port:        h.cfg.Port,
		AccentColor: accentColorFor(h.cfg.ServerColor),
	}

	w.Header().Set("Content-Type", "text/html")
	if err := homepageTmpl.Execute(w, data); err != nil {
		http.Error(w, "failed to render homepage", http.StatusInternalServerError)
	}
}
