package middleware

import (
	"log/slog"
	"net/http"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (rec *statusRecorder) WriteHeader(code int) {
	rec.statusCode = code
	rec.ResponseWriter.WriteHeader(code)
}

// Flush delegates to the underlying ResponseWriter's Flusher, if it has one.
//
// Embedding http.ResponseWriter as an interface field only promotes methods
// declared on that interface (Header/Write/WriteHeader) — Flush is declared
// on http.Flusher, a separate interface, so it is never promoted automatically.
// Without this method, a handler doing w.(http.Flusher) against a wrapped
// writer panics even though the real underlying writer supports flushing.
func (rec *statusRecorder) Flush() {
	if f, ok := rec.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Logging logs method, path, remote address, status code, request ID, and
// duration for every request. Field values are passed to slog as structured
// attributes (not interpolated into a format string), so request-controlled
// values like the path can't forge or corrupt log lines.
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		wrapped := &statusRecorder{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(wrapped, r)

		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"remote_addr", r.RemoteAddr,
			"status", wrapped.statusCode,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", RequestIDFromContext(r.Context()),
		)
	})
}
