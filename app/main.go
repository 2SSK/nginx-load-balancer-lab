package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nginx-lab/internal/config"
	"nginx-lab/internal/handlers"
	"nginx-lab/internal/middleware"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	h := handlers.New(cfg)

	// RequestID must wrap Logging (not the other way around): RequestID
	// attaches the ID to a *new* request via r.WithContext and passes that
	// downstream, so Logging only sees the ID-bearing context if it runs
	// inside RequestID, not outside it. Hang sits innermost, right around
	// the mux, so a simulated hang still gets logged/measured once the
	// client or proxy eventually gives up.
	handler := middleware.RequestID(middleware.Logging(middleware.Metrics(middleware.Hang(h.Mux()))))

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: handler,

		// Sized so a normal client can't stall the server indefinitely
		// (Slowloris-style), while staying above /delay's 30s max so a
		// legitimate slow demo response isn't clipped mid-write.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      35 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("server starting", "port", cfg.Port, "hostname", cfg.Hostname, "color", cfg.ServerColor)

		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	// Graceful shutdown on SIGINT/SIGTERM.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit

	slog.Info("received signal, shutting down gracefully", "signal", sig.String())

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("server forced to shutdown", "error", err)
		os.Exit(1)
	}

	slog.Info("server stopped")
}
