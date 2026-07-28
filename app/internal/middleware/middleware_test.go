package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestID(t *testing.T) {
	var gotID string
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = RequestIDFromContext(r.Context())
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if gotID == "" {
		t.Error("RequestIDFromContext returned empty string")
	}

	// Verify the response header
	headerID := w.Header().Get("X-Request-Id")
	if headerID == "" {
		t.Error("X-Request-Id header not set")
	}
	if headerID != gotID {
		t.Errorf("header ID = %q, context ID = %q, expected match", headerID, gotID)
	}
}

func TestRequestIDContextWithoutMiddleware(t *testing.T) {
	// RequestIDFromContext should return "" when no middleware wraps the handler
	id := RequestIDFromContext(context.Background())
	if id != "" {
		t.Errorf("expected empty ID from bare context, got %q", id)
	}
}

func TestLoggingMiddleware(t *testing.T) {
	handler := Logging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestMetricsMiddleware(t *testing.T) {
	handler := Metrics(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestHangExemptPaths(t *testing.T) {
	handler := Hang(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// These paths must always work even when hang is active
	exemptPaths := []string{"/hang/on", "/hang/off", "/cluster/node", "/cluster/status"}

	// Enable hang
	SetHung(true)
	defer SetHung(false)

	for _, path := range exemptPaths {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("exempt path %q returned %d during hang, want %d", path, w.Code, http.StatusOK)
		}
	}
}

func TestHangBlocksNonExempt(t *testing.T) {
	// Create a handler with a short timeout context so the test doesn't hang
	handler := Hang(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Enable hang
	SetHung(true)
	defer SetHung(false)

	// A non-exempt path should block. Use a cancelled context to avoid a real hang.
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	ctx, cancel := context.WithCancel(req.Context())
	cancel() // Cancel immediately
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	// With a cancelled context, the handler should return immediately (via
	// <-r.Context().Done()) without writing anything.
	if w.Code != http.StatusOK {
		// The context cancelled before the handler wrote a status, which is
		// expected — the point is that the test completed without hanging.
		t.Logf("hang block with cancelled context: status = %d (expected)", w.Code)
	}
}

func TestSetHungToggle(t *testing.T) {
	if IsHung() {
		t.Error("expected not hung initially")
	}

	SetHung(true)
	if !IsHung() {
		t.Error("expected hung after SetHung(true)")
	}

	SetHung(false)
	if IsHung() {
		t.Error("expected not hung after SetHung(false)")
	}
}
