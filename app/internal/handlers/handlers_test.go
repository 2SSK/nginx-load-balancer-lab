package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nginx-lab/internal/config"
)

func newTestHandlers() *Handlers {
	cfg := config.Config{
		Hostname:    "test-server",
		ServerColor: "blue",
		Port:        "8080",
		Version:     "v1.0.0",
		PeerHost:    "test-peer",
		VIPAddress:  "172.28.0.200",
		DNSName:     "lab.local",
	}
	return New(cfg)
}

func TestRootJSON(t *testing.T) {
	h := newTestHandlers()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()

	h.Mux().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var resp Response
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.Hostname != "test-server" {
		t.Errorf("hostname = %q, want %q", resp.Hostname, "test-server")
	}
	if resp.ServerColor != "blue" {
		t.Errorf("server_color = %q, want %q", resp.ServerColor, "blue")
	}
}

func TestHealth(t *testing.T) {
	h := newTestHandlers()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()

	h.Mux().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHealthFail(t *testing.T) {
	h := newTestHandlers()

	// Toggle health to fail
	req := httptest.NewRequest(http.MethodPost, "/health/fail", nil)
	w := httptest.NewRecorder()
	h.Mux().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("POST /health/fail status = %d, want %d", w.Code, http.StatusOK)
	}

	// Verify health now returns 500
	req = httptest.NewRequest(http.MethodGet, "/health", nil)
	w = httptest.NewRecorder()
	h.Mux().ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("health after fail status = %d, want %d", w.Code, http.StatusInternalServerError)
	}

	// Toggle health back to OK
	req = httptest.NewRequest(http.MethodPost, "/health/ok", nil)
	w = httptest.NewRecorder()
	h.Mux().ServeHTTP(w, req)

	req = httptest.NewRequest(http.MethodGet, "/health", nil)
	w = httptest.NewRecorder()
	h.Mux().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("health after ok status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestReady(t *testing.T) {
	h := newTestHandlers()
	req := httptest.NewRequest(http.MethodGet, "/ready", nil)
	w := httptest.NewRecorder()

	h.Mux().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestEnvEndpoint(t *testing.T) {
	h := newTestHandlers()
	req := httptest.NewRequest(http.MethodGet, "/env", nil)
	w := httptest.NewRecorder()

	h.Mux().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var data map[string]string
	if err := json.NewDecoder(w.Body).Decode(&data); err != nil {
		t.Fatalf("failed to decode /env: %v", err)
	}

	if data["hostname"] != "test-server" {
		t.Errorf("hostname = %q, want %q", data["hostname"], "test-server")
	}
	if data["color"] != "blue" {
		t.Errorf("color = %q, want %q", data["color"], "blue")
	}
}

func TestRequireMethod(t *testing.T) {
	h := newTestHandlers()

	// POST-only endpoint should reject GET
	req := httptest.NewRequest(http.MethodGet, "/crash", nil)
	w := httptest.NewRecorder()
	h.Mux().ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /crash status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}

	allow := w.Header().Get("Allow")
	if allow != "POST" {
		t.Errorf("Allow header = %q, want %q", allow, "POST")
	}
}

func TestStatusEndpoint(t *testing.T) {
	h := newTestHandlers()

	tests := []int{200, 301, 404, 500, 502}
	for _, code := range tests {
		req := httptest.NewRequest(http.MethodGet, "/status/"+itoa(code), nil)
		w := httptest.NewRecorder()
		h.Mux().ServeHTTP(w, req)

		if w.Code != code {
			t.Errorf("/status/%d status = %d, want %d", code, w.Code, code)
		}
	}
}

func TestInvalidStatus(t *testing.T) {
	h := newTestHandlers()

	req := httptest.NewRequest(http.MethodGet, "/status/999", nil)
	w := httptest.NewRecorder()
	h.Mux().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status for out-of-range = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHangOnOff(t *testing.T) {
	h := newTestHandlers()

	// Turn hang on
	req := httptest.NewRequest(http.MethodPost, "/hang/on", nil)
	w := httptest.NewRecorder()
	h.Mux().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("POST /hang/on status = %d, want %d", w.Code, http.StatusOK)
	}

	// Turn hang off
	req = httptest.NewRequest(http.MethodPost, "/hang/off", nil)
	w = httptest.NewRecorder()
	h.Mux().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("POST /hang/off status = %d, want %d", w.Code, http.StatusOK)
	}
}

// itoa is a small helper to avoid importing strconv in tests.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [3]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
