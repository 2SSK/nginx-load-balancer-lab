package main

import (
	"log"
	"net/http"

	"nginx-lab/internal/config"
	"nginx-lab/internal/handlers"
	"nginx-lab/internal/middleware"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	h := handlers.New(cfg)

	log.Printf("Server starting on : %s", cfg.Port)
	log.Printf("Hostname : %s", cfg.Hostname)
	log.Printf("Server Color: %s", cfg.ServerColor)

	log.Fatal(http.ListenAndServe(":"+cfg.Port, middleware.RequestID(h.Mux())))
}
