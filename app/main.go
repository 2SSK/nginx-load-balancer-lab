package main

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Response struct {
	Hostname    string `json:"hostname"`
	RequestID   string `json:"request_id"`
	Time        string `json:"time"`
	ServerColor string `json:"server_color"`
	Message     string `json:"message"`
}

var (
	hostname    string
	serverColor string
	port        string
	version     string
)

// contextKey avoids collisions with context keys from other packages (go vet flags bare string keys).
type contextKey string

const requestIDKey contextKey = "request_id"

func generateRequestID() string {
	b := make([]byte, 8)
	_, err := cryptorand.Read(b)
	if err != nil {
		return "unknown"
	}

	return hex.EncodeToString(b)
}

func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), requestIDKey, generateRequestID())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

var (
	healthMu   sync.RWMutex
	failHealth bool
)

func healthHandler(w http.ResponseWriter, r *http.Request) {
	healthMu.RLock()
	unhealthy := failHealth
	healthMu.RUnlock()

	if unhealthy {
		http.Error(w, "unhealthy", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "healthy")
}

func readyHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "ready")
}

func envHandler(w http.ResponseWriter, r *http.Request) {
	env := map[string]string{
		"hostname": hostname,
		"color":    serverColor,
		"port":     port,
		"version":  version,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(env)
}

// delayHandler sleeps for N seconds before responding — used to test timeouts and graceful shutdown.
func delayHandler(w http.ResponseWriter, r *http.Request) {
	secondsStr := strings.TrimPrefix(r.URL.Path, "/delay/")

	seconds, err := strconv.Atoi(secondsStr)
	if err != nil || seconds < 0 || seconds > 30 {
		http.Error(w, "invalid delay: must be 0-30 seconds", http.StatusBadRequest)
		return
	}

	time.Sleep(time.Duration(seconds) * time.Second)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "delay completed",
		"seconds": seconds,
	})
}

// randomErrorHandler returns 200 or 500 randomly — used to test retry logic and error handling.
func randomErrorHandler(w http.ResponseWriter, r *http.Request) {
	if rand.Intn(2) == 0 {
		http.Error(w, "random error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "success",
	})
}

// statusHandler returns the requested HTTP status code — used to test how nginx handles different responses.
func statusHandler(w http.ResponseWriter, r *http.Request) {
	codeStr := strings.TrimPrefix(r.URL.Path, "/status/")

	code, err := strconv.Atoi(codeStr)
	if err != nil || code < 100 || code > 599 {
		http.Error(w, "invalid status code: must be 100-599", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": code,
	})
}

func main() {
	// Read hostname from environment variable
	hostname = os.Getenv("HOSTNAME")
	if hostname == "" {
		var err error
		hostname, err = os.Hostname()
		if err != nil {
			log.Fatalf("Failed to get hostname: %v", err)
		}

	}

	// Read server color from environment variable
	serverColor = os.Getenv("SERVER_COLOR")
	if serverColor == "" {
		serverColor = "default"
	}

	// Read port from environment variable
	port = os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Read version from environment variable
	version = os.Getenv("VERSION")
	if version == "" {
		version = "v1.0.0"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		requestID, _ := r.Context().Value(requestIDKey).(string)

		resp := Response{
			Hostname:    hostname,
			RequestID:   requestID,
			Time:        time.Now().Format(time.RFC3339),
			ServerColor: serverColor,
			Message:     "Hello from " + hostname + "!",
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/ready", readyHandler)
	mux.HandleFunc("/env", envHandler)
	mux.HandleFunc("/delay/", delayHandler)
	mux.HandleFunc("/random-error", randomErrorHandler)
	mux.HandleFunc("/status/", statusHandler)

	log.Printf("Server starting on : %s", port)
	log.Printf("Hostname : %s", hostname)
	log.Printf("Server Color: %s", serverColor)

	log.Fatal(http.ListenAndServe(":"+port, requestIDMiddleware(mux)))
}
