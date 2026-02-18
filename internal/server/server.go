// Package server provides a lightweight HTTP API for ops-bot status and health.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/enopax/ops-bot/internal/monitor"
)

// Server provides HTTP endpoints for ops-bot.
type Server struct {
	monitor *monitor.Monitor
	logger  *slog.Logger
	addr    string
	started time.Time
}

// New creates a new HTTP server.
func New(addr string, mon *monitor.Monitor, logger *slog.Logger) *Server {
	return &Server{
		monitor: mon,
		logger:  logger.With("module", "server"),
		addr:    addr,
		started: time.Now(),
	}
}

// Run starts the HTTP server. Blocks until ctx is cancelled.
func (s *Server) Run(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /status", s.handleStatus)

	srv := &http.Server{
		Addr:    s.addr,
		Handler: mux,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	s.logger.Info("http server starting", "addr", s.addr)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return fmt.Errorf("http server: %w", err)
	}
	return nil
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"uptime": time.Since(s.started).String(),
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	statuses := s.monitor.GetAllStatuses()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"uptime":   time.Since(s.started).String(),
		"services": statuses,
	})
}
