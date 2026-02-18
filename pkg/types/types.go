// Package types defines shared interfaces and types used across ops-bot modules.
package types

import (
	"context"
	"time"
)

// ServiceState represents the observed state of a managed service.
type ServiceState string

const (
	StateHealthy     ServiceState = "healthy"
	StateUnhealthy   ServiceState = "unhealthy"
	StateRestarting  ServiceState = "restarting"
	StateDown        ServiceState = "down"
	StateUnknown     ServiceState = "unknown"
)

// ServiceStatus holds the current status of a single service.
type ServiceStatus struct {
	Name         string
	State        ServiceState
	Since        time.Time
	RestartCount int
	LastCheck    time.Time
	Message      string
}

// HealthCheck defines how to probe a service.
type HealthCheck struct {
	// HTTP URL to probe (expects 2xx).
	HTTP string
	// TCP address to probe (host:port).
	TCP string
	// Interval between checks.
	Interval time.Duration
	// Timeout for a single check.
	Timeout time.Duration
}

// BackupResult holds the outcome of a backup run.
type BackupResult struct {
	Type      string    // "local" or "restic"
	StartTime time.Time
	EndTime   time.Time
	Success   bool
	SizeBytes int64
	Error     string
}

// Event records an action taken by ops-bot.
type Event struct {
	Time        time.Time
	Module      string // "healer", "backup", "deployer", etc.
	Action      string // "restart", "backup", "deploy", "escalate"
	Service     string // target service, if applicable
	Description string
	Success     bool
	Error       string
}

// Runtime abstracts the container/orchestration layer.
type Runtime interface {
	// Deploy runs the full deployment (compose up / kubectl apply).
	Deploy(ctx context.Context) error

	// Restart restarts a single service.
	Restart(ctx context.Context, service string) error

	// Stop stops a single service.
	Stop(ctx context.Context, service string) error

	// Start starts a single service.
	Start(ctx context.Context, service string) error

	// Status returns the status of all managed services.
	Status(ctx context.Context) ([]ServiceStatus, error)

	// Logs returns recent logs for a service.
	Logs(ctx context.Context, service string, lines int) (string, error)

	// Pull pulls the latest images.
	Pull(ctx context.Context) error

	// Exec runs a command inside a service container.
	Exec(ctx context.Context, service string, cmd []string) (string, error)

	// Name returns the runtime type ("docker-compose", "kubernetes").
	Name() string
}

// Notifier sends notifications to humans.
type Notifier interface {
	// CreateIssue opens a new issue. Returns the issue URL.
	CreateIssue(ctx context.Context, title, body string, labels []string) (string, error)

	// UpdateIssue adds a comment to an existing issue.
	UpdateIssue(ctx context.Context, issueID int, comment string) error

	// CloseIssue closes an issue with a comment.
	CloseIssue(ctx context.Context, issueID int, comment string) error

	// FindOpenIssue finds an open issue by label. Returns issue ID or 0.
	FindOpenIssue(ctx context.Context, label string) (int, error)
}

// Severity indicates how urgent a problem is.
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
	SeverityEmergency Severity = "emergency"
)
