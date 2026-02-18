// Package monitor implements health checking and metrics collection.
package monitor

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/enopax/ops-bot/internal/config"
	"github.com/enopax/ops-bot/pkg/types"
)

// Monitor continuously checks service health.
type Monitor struct {
	services []config.ServiceConfig
	runtime  types.Runtime
	logger   *slog.Logger
	client   *http.Client

	mu       sync.RWMutex
	statuses map[string]*types.ServiceStatus
}

// New creates a new Monitor.
func New(services []config.ServiceConfig, rt types.Runtime, logger *slog.Logger) *Monitor {
	return &Monitor{
		services: services,
		runtime:  rt,
		logger:   logger.With("module", "monitor"),
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		statuses: make(map[string]*types.ServiceStatus),
	}
}

// CheckAll runs health checks on all configured services.
func (m *Monitor) CheckAll(ctx context.Context) map[string]*types.ServiceStatus {
	var wg sync.WaitGroup
	results := make(map[string]*types.ServiceStatus)
	var mu sync.Mutex

	for _, svc := range m.services {
		wg.Add(1)
		go func(s config.ServiceConfig) {
			defer wg.Done()
			status := m.check(ctx, s)
			mu.Lock()
			results[s.Name] = status
			mu.Unlock()
		}(svc)
	}

	wg.Wait()

	// Update stored statuses
	m.mu.Lock()
	for name, status := range results {
		m.statuses[name] = status
	}
	m.mu.Unlock()

	return results
}

// GetStatus returns the last known status of a service.
func (m *Monitor) GetStatus(name string) *types.ServiceStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.statuses[name]
}

// GetAllStatuses returns the last known status of all services.
func (m *Monitor) GetAllStatuses() map[string]*types.ServiceStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	copy := make(map[string]*types.ServiceStatus, len(m.statuses))
	for k, v := range m.statuses {
		copy[k] = v
	}
	return copy
}

func (m *Monitor) check(ctx context.Context, svc config.ServiceConfig) *types.ServiceStatus {
	status := &types.ServiceStatus{
		Name:      svc.Name,
		LastCheck: time.Now(),
	}

	timeout := svc.Health.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}

	var err error
	if svc.Health.HTTP != "" {
		err = m.checkHTTP(ctx, svc.Health.HTTP, timeout)
	} else if svc.Health.TCP != "" {
		err = m.checkTCP(ctx, svc.Health.TCP, timeout)
	}

	if err != nil {
		status.State = types.StateUnhealthy
		status.Message = err.Error()
		m.logger.Warn("health check failed", "service", svc.Name, "error", err)
	} else {
		status.State = types.StateHealthy
		status.Message = "OK"
		m.logger.Debug("health check passed", "service", svc.Name)
	}

	return status
}

func (m *Monitor) checkHTTP(ctx context.Context, url string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("http probe: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return fmt.Errorf("http probe: status %d", resp.StatusCode)
	}
	return nil
}

func (m *Monitor) checkTCP(ctx context.Context, addr string, timeout time.Duration) error {
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("tcp probe %s: %w", addr, err)
	}
	conn.Close()
	return nil
}
