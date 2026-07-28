package handlers

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"nginx-lab/internal/middleware"
)

// peerHTTPClient has a short timeout so a hung or unreachable peer can never
// block this server's own cluster endpoints for long.
var peerHTTPClient = &http.Client{Timeout: 3 * time.Second}

// NodeStatus describes one server's current state for the cluster/HA view.
type NodeStatus struct {
	Hostname    string `json:"hostname"`
	ServerColor string `json:"server_color"`
	Reachable   bool   `json:"reachable"`
	Healthy     bool   `json:"healthy"`
	Hung        bool   `json:"hung"`
	HoldsVIP    bool   `json:"holds_vip"`
}

// holdsVIP reports whether the VIP is currently assigned to any local
// interface — i.e. whether keepalived has made this node MASTER.
func (h *Handlers) holdsVIP() bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		slog.Error("failed to read interface addresses", "error", err)
		return false
	}
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if ok && ipNet.IP.String() == h.cfg.VIPAddress {
			return true
		}
	}
	return false
}

func (h *Handlers) selfStatus() NodeStatus {
	h.healthMu.RLock()
	healthy := !h.failHealth
	h.healthMu.RUnlock()

	return NodeStatus{
		Hostname:    h.cfg.Hostname,
		ServerColor: h.cfg.ServerColor,
		Reachable:   true,
		Healthy:     healthy,
		Hung:        middleware.IsHung(),
		HoldsVIP:    h.holdsVIP(),
	}
}

// ClusterNode reports this server's own status — served both to the local
// dashboard and to the peer server's /cluster/status.
func (h *Handlers) ClusterNode(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, h.selfStatus())
}

func (h *Handlers) fetchPeerStatus(ctx context.Context) NodeStatus {
	if h.cfg.PeerHost == "" {
		return NodeStatus{Reachable: false}
	}

	url := "http://" + h.cfg.PeerHost + ":" + h.cfg.Port + "/cluster/node"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return NodeStatus{Hostname: h.cfg.PeerHost, Reachable: false}
	}

	resp, err := peerHTTPClient.Do(req)
	if err != nil {
		return NodeStatus{Hostname: h.cfg.PeerHost, Reachable: false}
	}
	defer func() { _ = resp.Body.Close() }()

	var status NodeStatus
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		return NodeStatus{Hostname: h.cfg.PeerHost, Reachable: false}
	}
	status.Reachable = true
	return status
}

// ClusterStatus combines this server's own status with its peer's, for the
// cluster/HA dashboard view.
func (h *Handlers) ClusterStatus(w http.ResponseWriter, r *http.Request) {
	peer := h.fetchPeerStatus(r.Context())

	writeJSON(w, map[string]interface{}{
		"self": h.selfStatus(),
		"peer": peer,
	})
}

// proxyToPeer forwards a POST to the peer's own endpoint at path and relays
// its response back to the caller — this is what lets one dashboard control
// both servers regardless of which one is currently rendering the page.
func (h *Handlers) proxyToPeer(w http.ResponseWriter, r *http.Request, path string) {
	if h.cfg.PeerHost == "" {
		http.Error(w, "no peer configured", http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	url := "http://" + h.cfg.PeerHost + ":" + h.cfg.Port + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		http.Error(w, "failed to build peer request", http.StatusInternalServerError)
		return
	}

	resp, err := peerHTTPClient.Do(req)
	if err != nil {
		http.Error(w, "peer unreachable: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, resp.Body); err != nil {
		slog.Error("failed to relay peer response", "error", err)
	}
}

// PeerHangOn simulates a hang on the PEER server, controlled from this one.
func (h *Handlers) PeerHangOn(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	h.proxyToPeer(w, r, "/hang/on")
}

// PeerHangOff clears the peer's simulated hang.
func (h *Handlers) PeerHangOff(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	h.proxyToPeer(w, r, "/hang/off")
}

// PeerCrash terminates the peer's process, controlled from this one.
func (h *Handlers) PeerCrash(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	h.proxyToPeer(w, r, "/crash")
}

// allowedTarget reports whether host is a known cluster member that we are
// allowed to target with hang/crash actions. This prevents the "host" query
// parameter from being abused as an open proxy or SSRF vector.
func (h *Handlers) allowedTarget(host string) bool {
	return host == h.cfg.Hostname || host == h.cfg.PeerHost
}

// targetAction runs a hang on/off action against a specific node named by the
// "host" query parameter, regardless of which server actually received this
// request.
//
// This exists because the dashboard is reached through nginx's load
// balancer, so a plain "/hang/off" or "/cluster/peer/hang/off" call is
// itself subject to round robin — it can land on either backend, and
// "peer" only means "the other one, relative to whichever backend
// happened to answer THIS request", not "the specific node the user
// clicked". Naming the target explicitly and letting whichever backend
// receives the request figure out "is that me, or my peer?" makes the
// action deterministic no matter which one nginx picked.
func (h *Handlers) targetAction(w http.ResponseWriter, r *http.Request, hang bool) {
	target := r.URL.Query().Get("host")

	if !h.allowedTarget(target) {
		http.Error(w, "unknown or disallowed target host: "+target, http.StatusBadRequest)
		return
	}

	switch target {
	case h.cfg.Hostname:
		// Handled locally. This path is always exempt from Hang (see
		// isHangExempt), so it never blocks even if this node is the one
		// currently being un-hung.
		middleware.SetHung(hang)
		if hang {
			writeJSON(w, map[string]string{"message": "hung"})
		} else {
			writeJSON(w, map[string]string{"message": "recovered"})
		}
	case h.cfg.PeerHost:
		path := "/hang/off"
		if hang {
			path = "/hang/on"
		}
		h.proxyToPeer(w, r, path)
	}
}

// TargetHangOn simulates a hang on whichever node "host" names — itself or
// its peer — regardless of which server receives this request.
func (h *Handlers) TargetHangOn(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	h.targetAction(w, r, true)
}

// TargetHangOff clears the hang on whichever node "host" names.
func (h *Handlers) TargetHangOff(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	h.targetAction(w, r, false)
}

// VRRPState reports this node's keepalived VRRP state (MASTER or BACKUP).
// Unlike /cluster/node, this endpoint returns only the VRRP-specific data so
// Prometheus can scrape it without the overhead of the full node status.
func (h *Handlers) VRRPState(w http.ResponseWriter, r *http.Request) {
	state := "BACKUP"
	if h.holdsVIP() {
		state = "MASTER"
	}
	writeJSON(w, map[string]interface{}{
		"hostname": h.cfg.Hostname,
		"state":    state,
		"vip":      h.cfg.VIPAddress,
	})
}
