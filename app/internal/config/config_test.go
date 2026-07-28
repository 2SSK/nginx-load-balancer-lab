package config

import (
	"os"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	// Unset any env vars that might interfere
	for _, k := range []string{"HOSTNAME", "SERVER_COLOR", "PORT", "VERSION", "PEER_HOST", "VIP_ADDRESS", "DNS_NAME"} {
		os.Unsetenv(k)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("default port = %q, want %q", cfg.Port, "8080")
	}
	if cfg.Version != "v1.0.0" {
		t.Errorf("default version = %q, want %q", cfg.Version, "v1.0.0")
	}
	if cfg.VIPAddress != "172.28.0.200" {
		t.Errorf("default VIPAddress = %q, want %q", cfg.VIPAddress, "172.28.0.200")
	}
	if cfg.DNSName != "lab.local" {
		t.Errorf("default DNSName = %q, want %q", cfg.DNSName, "lab.local")
	}
	if cfg.ServerColor != "default" {
		t.Errorf("default ServerColor = %q, want %q", cfg.ServerColor, "default")
	}
	if cfg.Hostname == "" {
		t.Error("default Hostname should not be empty (falls back to OS hostname)")
	}
}

func TestLoadFromEnv(t *testing.T) {
	os.Setenv("HOSTNAME", "test-server")
	os.Setenv("SERVER_COLOR", "green")
	os.Setenv("PORT", "9090")
	os.Setenv("VERSION", "v2.0.0")
	os.Setenv("PEER_HOST", "test-peer")
	os.Setenv("VIP_ADDRESS", "10.0.0.1")
	os.Setenv("DNS_NAME", "test.local")
	defer func() {
		for _, k := range []string{"HOSTNAME", "SERVER_COLOR", "PORT", "VERSION", "PEER_HOST", "VIP_ADDRESS", "DNS_NAME"} {
			os.Unsetenv(k)
		}
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	tests := []struct {
		got, want string
		name      string
	}{
		{cfg.Hostname, "test-server", "Hostname"},
		{cfg.ServerColor, "green", "ServerColor"},
		{cfg.Port, "9090", "Port"},
		{cfg.Version, "v2.0.0", "Version"},
		{cfg.PeerHost, "test-peer", "PeerHost"},
		{cfg.VIPAddress, "10.0.0.1", "VIPAddress"},
		{cfg.DNSName, "test.local", "DNSName"},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("Config.%s = %q, want %q", tt.name, tt.got, tt.want)
		}
	}
}

func TestHostnameFallback(t *testing.T) {
	os.Unsetenv("HOSTNAME")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.Hostname == "" {
		t.Error("Hostname should fall back to OS hostname, got empty string")
	}
}
