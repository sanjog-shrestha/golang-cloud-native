package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

type ReadinessCheck func(ctx context.Context) error

type Health struct {
	mu     sync.RWMutex
	ready  bool
	checks map[string]ReadinessCheck
}

func NewHealth() *Health {
	return &Health{
		ready:  false,
		checks: make(map[string]ReadinessCheck),
	}
}

func (h *Health) SetReady(ready bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ready = ready
}

func (h *Health) AddCheck(name string, check ReadinessCheck) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.checks[name] = check
}

func (h *Health) LivenessHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "alive"})
	}
}

func (h *Health) ReadinessHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h.mu.RLock()
		ready := h.ready
		checks := make(map[string]ReadinessCheck, len(h.checks))
		for name, check := range h.checks {
			checks[name] = check
		}
		h.mu.RUnlock()

		w.Header().Set("Content-Type", "application/json")

		if !ready {
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(map[string]any{
				"status": "not ready",
				"reason": "service is starting or shutting down",
			})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		results := make(map[string]string)
		allHealthy := true

		for name, check := range checks {
			if err := check(ctx); err != nil {
				results[name] = "unhealthy: " + err.Error()
				allHealthy = false
			} else {
				results[name] = "healthy"
			}
		}

		status := http.StatusOK
		overall := "ready"
		if !allHealthy {
			status = http.StatusServiceUnavailable
			overall = "degraded"
		}

		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]any{
			"status": overall,
			"checks": results,
		})
	}
}
