// Package docker implements the Runtime interface for Docker Compose.
package docker

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"

	"github.com/enopax/ops-bot/pkg/types"
)

// Runtime manages services via Docker Compose.
type Runtime struct {
	composeFile string
	workDir     string
	logger      *slog.Logger
}

// New creates a Docker Compose runtime.
func New(composeFile, workDir string, logger *slog.Logger) *Runtime {
	return &Runtime{
		composeFile: composeFile,
		workDir:     workDir,
		logger:      logger.With("runtime", "docker-compose"),
	}
}

func (r *Runtime) Name() string { return "docker-compose" }

func (r *Runtime) Deploy(ctx context.Context) error {
	r.logger.Info("deploying stack")
	_, err := r.compose(ctx, "up", "-d")
	return err
}

func (r *Runtime) Restart(ctx context.Context, service string) error {
	r.logger.Info("restarting service", "service", service)
	_, err := r.compose(ctx, "restart", service)
	return err
}

func (r *Runtime) Stop(ctx context.Context, service string) error {
	r.logger.Info("stopping service", "service", service)
	_, err := r.compose(ctx, "stop", service)
	return err
}

func (r *Runtime) Start(ctx context.Context, service string) error {
	r.logger.Info("starting service", "service", service)
	_, err := r.compose(ctx, "start", service)
	return err
}

func (r *Runtime) Status(ctx context.Context) ([]types.ServiceStatus, error) {
	out, err := r.compose(ctx, "ps", "--format", "{{.Name}}\t{{.State}}\t{{.Status}}")
	if err != nil {
		return nil, err
	}

	var statuses []types.ServiceStatus
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 2 {
			continue
		}

		state := types.StateUnknown
		switch {
		case strings.Contains(parts[1], "running"):
			state = types.StateHealthy
		case strings.Contains(parts[1], "restarting"):
			state = types.StateRestarting
		case strings.Contains(parts[1], "exited"), strings.Contains(parts[1], "dead"):
			state = types.StateDown
		}

		msg := ""
		if len(parts) >= 3 {
			msg = parts[2]
		}

		statuses = append(statuses, types.ServiceStatus{
			Name:      parts[0],
			State:     state,
			LastCheck: time.Now(),
			Message:   msg,
		})
	}
	return statuses, nil
}

func (r *Runtime) Logs(ctx context.Context, service string, lines int) (string, error) {
	return r.compose(ctx, "logs", "--tail", fmt.Sprintf("%d", lines), "--no-color", service)
}

func (r *Runtime) Pull(ctx context.Context) error {
	_, err := r.compose(ctx, "pull")
	return err
}

func (r *Runtime) Exec(ctx context.Context, service string, cmd []string) (string, error) {
	args := append([]string{"exec", "-T", service}, cmd...)
	return r.compose(ctx, args...)
}

// compose runs a docker compose command and returns stdout.
func (r *Runtime) compose(ctx context.Context, args ...string) (string, error) {
	fullArgs := []string{"compose"}
	if r.composeFile != "" {
		fullArgs = append(fullArgs, "-f", r.composeFile)
	}
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(ctx, "docker", fullArgs...)
	cmd.Dir = r.workDir

	r.logger.Debug("running command", "cmd", cmd.String())

	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("docker compose %s: %w\noutput: %s", args[0], err, string(out))
	}
	return string(out), nil
}
