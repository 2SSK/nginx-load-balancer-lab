package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

type Response struct {
	Hostname    string `json:"hostname"`
	RequestID   string `json:"request_id"`
	Time        string `json:"time"`
	ServerColor string `json:"server_color"`
	Message     string `json:"message"`
}

func generateRequestID() string {
	b := make([]byte, 8)
	_, err := rand.Read(b)
	if err != nil {
		return "unknown"
	}

	return hex.EncodeToString(b)
}

func main() {
	// Read hostname from environment variable
	hostname := os.Getenv("HOSTNAME")
	if hostname == "" {
		var err error
		hostname, err = os.Hostname()
		if err != nil {
			log.Fatalf("Failed to get hostname: %v", err)
		}

	}

	// Read server color from environment variable
	serverColor := os.Getenv("SERVER_COLOR")
	if serverColor == "" {
		serverColor = "default"
	}

	// Read port from environment variable
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		resp := Response{
			Hostname:    hostname,
			RequestID:   generateRequestID(),
			Time:        time.Now().Format(time.RFC3339),
			ServerColor: serverColor,
			Message:     "Hello from " + hostname + "!",
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	log.Printf("Server starting on : %s", port)
	log.Printf("Hostname : %s", hostname)
	log.Printf("Server Color: %s", serverColor)

	log.Fatal(http.ListenAndServe(":"+port, nil))
}
