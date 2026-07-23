package handlers

import (
	"encoding/json"
	"net/http"
)

func (h *Handlers) Env(w http.ResponseWriter, r *http.Request) {
	env := map[string]string{
		"hostname": h.cfg.Hostname,
		"color":    h.cfg.ServerColor,
		"port":     h.cfg.Port,
		"version":  h.cfg.Version,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(env)
}
