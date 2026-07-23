// Package config loads server configuration from environment variables.
package config

import (
	"fmt"
	"os"
)

// Config holds the server's runtime configuration, resolved from environment variables.
type Config struct {
	Hostname    string
	ServerColor string
	Port        string
	Version     string
}

// Load resolves Config from environment variables, falling back to sane
// defaults (and the OS hostname) for anything unset.
func Load() (Config, error) {
	hostname := os.Getenv("HOSTNAME")
	if hostname == "" {
		h, err := os.Hostname()
		if err != nil {
			return Config{}, fmt.Errorf("resolve hostname: %w", err)
		}
		hostname = h
	}

	serverColor := os.Getenv("SERVER_COLOR")
	if serverColor == "" {
		serverColor = "default"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	version := os.Getenv("VERSION")
	if version == "" {
		version = "v1.0.0"
	}

	return Config{
		Hostname:    hostname,
		ServerColor: serverColor,
		Port:        port,
		Version:     version,
	}, nil
}
