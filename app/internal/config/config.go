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
	PeerHost    string
	VIPAddress  string
	DNSName     string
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

	// PeerHost is the other cluster member's hostname (a Docker Compose
	// service name), used for the cluster/HA dashboard to query and control
	// the peer directly. No default: an empty PeerHost just disables the
	// peer half of the cluster view.
	peerHost := os.Getenv("PEER_HOST")

	vipAddress := os.Getenv("VIP_ADDRESS")
	if vipAddress == "" {
		vipAddress = "172.28.1.100"
	}

	dnsName := os.Getenv("DNS_NAME")
	if dnsName == "" {
		dnsName = "lab.local"
	}

	return Config{
		Hostname:    hostname,
		ServerColor: serverColor,
		Port:        port,
		Version:     version,
		PeerHost:    peerHost,
		VIPAddress:  vipAddress,
		DNSName:     dnsName,
	}, nil
}
