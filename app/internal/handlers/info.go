package handlers

import "net/http"

// Env reports the server's resolved configuration.
func (h *Handlers) Env(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]string{
		"hostname": h.cfg.Hostname,
		"color":    h.cfg.ServerColor,
		"port":     h.cfg.Port,
		"version":  h.cfg.Version,
	})
}
