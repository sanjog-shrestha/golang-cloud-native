package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type HealthResponse struct {
	Status string    `json:"status"`
	Time   time.Time `json:"Time"`
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	resp := HealthResponse{
		Status: "ok",
		Time:   time.Now().UTC(),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler)

	srv := &http.Server{
		Addr:         ":8080",
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	// Channel to capture server errors from the goroutine.
	serverErrors := make(chan error, 1)

	// Start the server in a separate goroutine so main() can
	// continue and listen for shutdown signals.
	go func() {
		log.Println("server starting on :8000")
		serverErrors <- srv.ListenAndServe()
	}()

	// Channel to listen for OS interrupt/termination signals.
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	// Block here until either the server fails or a signal arrives.
	select {
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server failed: %v", err)
		}
	case sig := <-shutdown:
		log.Printf("shutdown started: signal %v", sig)

		// Give in-flight requests up to 10 seconds to complete.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		// Stop accepting new connections; wait for active ones to finish.
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
			// Force-close if graceful shutdown couldn't complete in time.
			srv.Close()
		}

		log.Println("shutdown complete")
	}
}
