// Package healer implements autonomous service recovery with cooldowns and escalation.
package healer

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/enopax/ops-bot/internal/config"
	"github.com/enopax/ops-bot/pkg/types"
)

// restartRecord tracks restart history for a single service.
type restartRecord struct {
	count    int
	lastTime time.Time
}

// Healer decides whether to restart services or escalate to humans.
type Healer struct {
	runtime  types.Runtime
	notifier types.Notifier
	configs  map[string]*config.RestartConfig
	logger   *slog.Logger

	mu       sync.Mutex
	restarts map[string]*restartRecord
}

// New creates a new Healer.
func New(rt types.Runtime, notifier types.Notifier, services []config.ServiceConfig, logger *slog.Logger) *Healer {
	configs := make(map[string]*config.RestartConfig)
	for _, svc := range services {
		if svc.Restart != nil {
			configs[svc.Name] = svc.Restart
		}
	}

	return &Healer{
		runtime:  rt,
		notifier: notifier,
		configs:  configs,
		logger:   logger.With("module", "healer"),
		restarts: make(map[string]*restartRecord),
	}
}

// HandleUnhealthy processes an unhealthy service status.
// Returns true if the service was restarted, false if escalated or skipped.
func (h *Healer) HandleUnhealthy(ctx context.Context, status *types.ServiceStatus) (bool, error) {
	name := status.Name
	cfg, exists := h.configs[name]
	if !exists || !cfg.Enabled {
		h.logger.Info("restart not configured, escalating", "service", name)
		return false, h.escalate(ctx, status, "restart not enabled for this service")
	}

	h.mu.Lock()
	record, exists := h.restarts[name]
	if !exists {
		record = &restartRecord{}
		h.restarts[name] = record
	}
	h.mu.Unlock()

	// Check cooldown
	if time.Since(record.lastTime) < cfg.Cooldown {
		h.logger.Info("in cooldown period, skipping restart",
			"service", name,
			"cooldown_remaining", cfg.Cooldown-time.Since(record.lastTime),
		)
		return false, nil
	}

	// Check max retries
	// Reset counter if enough time has passed (2x cooldown = fresh start)
	if time.Since(record.lastTime) > cfg.Cooldown*2 {
		record.count = 0
	}

	if record.count >= cfg.MaxRetries {
		h.logger.Warn("max retries reached, escalating",
			"service", name,
			"retries", record.count,
			"max", cfg.MaxRetries,
		)
		record.count = 0 // Reset so we try again after human reviews
		return false, h.escalate(ctx, status, fmt.Sprintf("restarted %d times without recovery", cfg.MaxRetries))
	}

	// Attempt restart
	h.logger.Info("attempting restart", "service", name, "attempt", record.count+1)
	if err := h.runtime.Restart(ctx, name); err != nil {
		h.logger.Error("restart failed", "service", name, "error", err)
		return false, h.escalate(ctx, status, fmt.Sprintf("restart command failed: %v", err))
	}

	h.mu.Lock()
	record.count++
	record.lastTime = time.Now()
	h.mu.Unlock()

	h.logger.Info("restart successful", "service", name, "attempt", record.count)
	return true, nil
}

// escalate creates a GitHub Issue for human review.
func (h *Healer) escalate(ctx context.Context, status *types.ServiceStatus, reason string) error {
	if h.notifier == nil {
		h.logger.Warn("no notifier configured, cannot escalate", "service", status.Name)
		return nil
	}

	title := fmt.Sprintf("[ops-bot] %s is unhealthy", status.Name)
	body := fmt.Sprintf(`## Service Unhealthy: %s

**State:** %s
**Since:** %s
**Message:** %s

**Reason for escalation:** %s

---
*This issue was created automatically by ops-bot.*
`, status.Name, status.State, status.LastCheck.Format(time.RFC3339), status.Message, reason)

	// Check if there's already an open issue for this service
	label := fmt.Sprintf("service:%s", status.Name)
	existingID, err := h.notifier.FindOpenIssue(ctx, label)
	if err != nil {
		h.logger.Warn("failed to check for existing issue", "error", err)
	}

	if existingID > 0 {
		// Add comment to existing issue
		return h.notifier.UpdateIssue(ctx, existingID, fmt.Sprintf("Still unhealthy: %s\nReason: %s", status.Message, reason))
	}

	_, err = h.notifier.CreateIssue(ctx, title, body, []string{"ops-bot", "automated", label})
	return err
}
