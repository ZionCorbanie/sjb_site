package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// runServer starts the HTTP server and blocks until an interrupt/termination
// signal is received, then shuts the HTTP server down gracefully.
func runServer(logger *slog.Logger, port string, handler http.Handler) {
	srv := &http.Server{
		Addr:    port,
		Handler: handler,
	}

	go func() {
		err := srv.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			logger.Info("Server shutdown complete")
		} else if err != nil {
			logger.Error("Server error", slog.Any("err", err))
			os.Exit(1)
		}
	}()

	logger.Info("Server started", slog.String("port", port), slog.String("env", os.Getenv("env")))

	killSig := make(chan os.Signal, 1)
	signal.Notify(killSig, os.Interrupt, syscall.SIGTERM)
	<-killSig

	logger.Info("Shutting down server")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	shutdownErr := srv.Shutdown(ctx)
	cancel()
	if shutdownErr != nil {
		logger.Error("Server shutdown failed", slog.Any("err", shutdownErr))
		os.Exit(1)
	}

	logger.Info("Server shutdown complete")
}
