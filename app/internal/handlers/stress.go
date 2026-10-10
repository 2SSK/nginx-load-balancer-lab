package handlers

import (
	"crypto/subtle"
	"math/rand"
	"net/http"
	"os"
	"runtime"
	"time"
)

// crashToken is the required token for the /crash endpoint, populated from
// the CRASH_TOKEN env var at startup. When CRASH_TOKEN is unset (the
// default), /crash returns 403 Forbidden — this prevents accidental
// process termination in shared or exposed environments. Set CRASH_TOKEN
// to a non-empty value to enable the endpoint:
//
//	export CRASH_TOKEN=$(openssl rand -hex 16)
//	curl -X POST -H "X-Crash-Token: $CRASH_TOKEN" https://localhost:8443/crash
var crashToken = os.Getenv("CRASH_TOKEN")

// requireCrashToken reports whether the request carries a valid crash token
// (either because no token is configured, or because the X-Crash-Token
// header matches). This prevents unauthorised process termination in shared
// or exposed environments while keeping the lab easy to use locally.
// The comparison is constant-time (crypto/subtle) so a timing side channel
// can't leak the token character by character.
func requireCrashToken(w http.ResponseWriter, r *http.Request) bool {
	if crashToken == "" {
		http.Error(w, "crash disabled: set CRASH_TOKEN env var", http.StatusForbidden)
		return false
	}
	got := r.Header.Get("X-Crash-Token")
	if subtle.ConstantTimeCompare([]byte(got), []byte(crashToken)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}
	return true
}

// acquireStressSlot bounds how many /cpu and /memory requests may run at
// once. Each request already caps its own resource use, but with no
// concurrency limit those per-request caps multiply: enough simultaneous
// requests turn a "capped demo" into real host-level resource exhaustion.
// It reports whether a slot was acquired; the caller is responsible for
// releasing it.
func (h *Handlers) acquireStressSlot(w http.ResponseWriter) bool {
	select {
	case h.stressSem <- struct{}{}:
		return true
	default:
		http.Error(w, "too many concurrent stress requests, try again shortly", http.StatusTooManyRequests)
		return false
	}
}

// releaseStressSlot returns a slot acquired by acquireStressSlot.
func (h *Handlers) releaseStressSlot() {
	<-h.stressSem
}

// CPU burns CPU for N seconds — used to test how nginx handles slow
// responses. The burn loop checks for a cancelled request context so an
// abandoned or proxy-timed-out client doesn't keep it running for nothing.
func (h *Handlers) CPU(w http.ResponseWriter, r *http.Request) {
	if !h.acquireStressSlot(w) {
		return
	}
	defer h.releaseStressSlot()

	seconds := queryIntWithDefault(r, "seconds", 1, 1, 10)

	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-r.Context().Done():
			return
		default:
		}
		_ = rand.Float64()
	}

	writeJSON(w, map[string]interface{}{
		"message": "cpu burn completed",
		"seconds": seconds,
	})
}

// Memory allocates N MB of memory — used to test memory limits in Docker.
// Shares CPU's concurrency slot for the same reason: an unbounded number of
// concurrent allocations would defeat the per-request cap.
func (h *Handlers) Memory(w http.ResponseWriter, r *http.Request) {
	if !h.acquireStressSlot(w) {
		return
	}
	defer h.releaseStressSlot()

	mb := queryIntWithDefault(r, "mb", 10, 1, 100)

	data := make([]byte, mb*1024*1024)
	_ = data

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	writeJSON(w, map[string]interface{}{
		"message": "memory allocated",
		"mb":      mb,
		// total_alloc is lifetime cumulative bytes allocated (never
		// decreases); heap_alloc_mb is what's actually live right now —
		// the more useful signal when probing a memory limit.
		"total_alloc":   m.TotalAlloc / 1024 / 1024,
		"heap_alloc_mb": m.HeapAlloc / 1024 / 1024,
	})
}

// Crash terminates the process — used to test container restart behavior.
// Requires POST and a matching X-Crash-Token header; disabled (403) entirely
// when CRASH_TOKEN is unset.
func (h *Handlers) Crash(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	if !requireCrashToken(w, r) {
		return
	}

	writeJSON(w, map[string]interface{}{
		"message": "crashing...",
	})

	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}

	os.Exit(1)
}
