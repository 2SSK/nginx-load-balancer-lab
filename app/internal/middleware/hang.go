package middleware

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	hangMu sync.RWMutex
	hung   bool
)

// SetHung toggles whether the app simulates being unresponsive.
func SetHung(v bool) {
	hangMu.Lock()
	hung = v
	hangMu.Unlock()
}

// IsHung reports whether hang simulation is currently active.
func IsHung() bool {
	hangMu.RLock()
	defer hangMu.RUnlock()
	return hung
}

// hangExemptPaths must always respond immediately even while hang simulation
// is active — otherwise there'd be no way to turn it back off over HTTP.
var hangExemptPaths = map[string]bool{
	"/hang/on":  true,
	"/hang/off": true,
}

// isHangExempt reports whether path must bypass hang simulation. Everything
// under /cluster/ is exempt too: those are the cluster monitoring/control
// endpoints (this node's own status, and proxying on/off to the peer) — they
// need to keep responding even while THIS node is simulating a hang, both so
// the dashboard can show "this node is hung" live and so the peer can still
// be controlled from a page being served by the hung node.
func isHangExempt(path string) bool {
	return hangExemptPaths[path] || strings.HasPrefix(path, "/cluster/")
}

// Hang simulates a completely unresponsive server (a hung process, not a
// clean crash) when active: every request except the on/off toggle routes
// blocks until the client or proxy gives up. This intentionally also affects
// /health and /ready, so it exercises the container healthcheck and
// keepalived's track_script the same way a real hang would — not just
// nginx's load-balancer failover.
func Hang(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isHangExempt(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		if IsHung() {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(time.Hour):
			}
		}

		next.ServeHTTP(w, r)
	})
}
