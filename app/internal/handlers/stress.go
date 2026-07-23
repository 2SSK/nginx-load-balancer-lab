package handlers

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"time"
)

// CPU burns CPU for N seconds — used to test how nginx handles slow responses.
func (h *Handlers) CPU(w http.ResponseWriter, r *http.Request) {
	secondsStr := r.URL.Query().Get("seconds")
	seconds, err := strconv.Atoi(secondsStr)
	if err != nil || seconds < 1 || seconds > 10 {
		seconds = 1
	}

	start := time.Now()
	for time.Since(start) < time.Duration(seconds)*time.Second {
		_ = rand.Float64()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "cpu burn completed",
		"seconds": seconds,
	})
}

// Memory allocates N MB of memory — used to test memory limits in Docker.
func (h *Handlers) Memory(w http.ResponseWriter, r *http.Request) {
	mbStr := r.URL.Query().Get("mb")
	mb, err := strconv.Atoi(mbStr)
	if err != nil || mb < 1 || mb > 100 {
		mb = 10
	}

	data := make([]byte, mb*1024*1024)
	_ = data

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":     "memory allocated",
		"mb":          mb,
		"total_alloc": m.TotalAlloc / 1024 / 1024,
	})
}

// Crash terminates the process — used to test container restart behavior.
func (h *Handlers) Crash(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "crashing...",
	})

	w.(http.Flusher).Flush()

	os.Exit(1)
}
