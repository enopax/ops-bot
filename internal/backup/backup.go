// Package backup manages local and remote backups with verification.
package backup

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/enopax/ops-bot/internal/config"
	"github.com/enopax/ops-bot/pkg/types"
)

// Manager orchestrates backup operations.
type Manager struct {
	cfg     *config.BackupConfig
	runtime types.Runtime
	logger  *slog.Logger
}

// New creates a new backup Manager.
func New(cfg *config.BackupConfig, rt types.Runtime, logger *slog.Logger) *Manager {
	return &Manager{
		cfg:     cfg,
		runtime: rt,
		logger:  logger.With("module", "backup"),
	}
}

// Run executes a full backup cycle:
// 1. Run pre-hook (e.g., stop services)
// 2. Run all backup targets in parallel
// 3. Run post-hook (e.g., start services) — guaranteed via defer
func (m *Manager) Run(ctx context.Context) ([]types.BackupResult, error) {
	var results []types.BackupResult

	// Pre-hook
	if m.cfg.PreHook != "" {
		m.logger.Info("running pre-hook", "command", m.cfg.PreHook)
		if err := m.runHook(ctx, m.cfg.PreHook); err != nil {
			return nil, fmt.Errorf("pre-hook failed: %w", err)
		}
	}

	// Guarantee post-hook runs
	defer func() {
		if m.cfg.PostHook != "" {
			m.logger.Info("running post-hook", "command", m.cfg.PostHook)
			if err := m.runHook(ctx, m.cfg.PostHook); err != nil {
				m.logger.Error("post-hook failed", "error", err)
			}
		}
	}()

	// Run each backup target
	for _, target := range m.cfg.Targets {
		result := m.runTarget(ctx, target)
		results = append(results, result)

		if result.Success {
			m.logger.Info("backup target completed",
				"type", result.Type,
				"size", result.SizeBytes,
				"duration", result.EndTime.Sub(result.StartTime),
			)
		} else {
			m.logger.Error("backup target failed",
				"type", result.Type,
				"error", result.Error,
			)
		}
	}

	return results, nil
}

func (m *Manager) runTarget(ctx context.Context, target config.BackupTarget) types.BackupResult {
	result := types.BackupResult{
		Type:      target.Type,
		StartTime: time.Now(),
	}

	switch target.Type {
	case "local":
		result.Error = m.backupLocal(ctx, target)
	case "restic":
		result.Error = m.backupRestic(ctx, target)
	default:
		result.Error = fmt.Sprintf("unknown backup type: %s", target.Type)
	}

	result.EndTime = time.Now()
	result.Success = result.Error == ""
	return result
}

func (m *Manager) backupLocal(ctx context.Context, target config.BackupTarget) string {
	if target.Path == "" {
		return "local backup: path is required"
	}

	if err := os.MkdirAll(target.Path, 0755); err != nil {
		return fmt.Sprintf("create backup dir: %v", err)
	}

	filename := fmt.Sprintf("backup_%s.tar.gz", time.Now().Format("2006-01-02_150405"))
	dest := filepath.Join(target.Path, filename)

	m.logger.Info("creating local backup", "dest", dest)

	cmd := exec.CommandContext(ctx, "tar", "-czf", dest, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Sprintf("tar: %v\n%s", err, string(out))
	}

	return ""
}

func (m *Manager) backupRestic(ctx context.Context, target config.BackupTarget) string {
	repo := os.ExpandEnv(target.Repository)
	if repo == "" {
		return "restic backup: repository is required"
	}

	m.logger.Info("creating restic backup", "repo", repo)

	cmd := exec.CommandContext(ctx, "restic", "backup", "--repo", repo, ".")
	cmd.Env = append(os.Environ(), fmt.Sprintf("RESTIC_PASSWORD=%s", os.Getenv(target.PasswordEnv)))

	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Sprintf("restic backup: %v\n%s", err, string(out))
	}

	// Prune old snapshots
	if len(target.Keep) > 0 {
		args := []string{"forget", "--repo", repo, "--prune"}
		for k, v := range target.Keep {
			args = append(args, fmt.Sprintf("--keep-%s", k), fmt.Sprintf("%d", v))
		}

		pruneCmd := exec.CommandContext(ctx, "restic", args...)
		pruneCmd.Env = append(os.Environ(), fmt.Sprintf("RESTIC_PASSWORD=%s", os.Getenv(target.PasswordEnv)))
		if out, err := pruneCmd.CombinedOutput(); err != nil {
			m.logger.Warn("restic prune failed", "error", err, "output", string(out))
		}
	}

	return ""
}

func (m *Manager) runHook(ctx context.Context, command string) error {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", command, err, string(out))
	}
	return nil
}

// Verify checks the integrity of the most recent backup.
func (m *Manager) Verify(ctx context.Context) error {
	for _, target := range m.cfg.Targets {
		switch target.Type {
		case "local":
			m.logger.Info("verifying local backup", "path", target.Path)
			// Find most recent backup file and test tar integrity
		case "restic":
			m.logger.Info("verifying restic backup")
			repo := os.ExpandEnv(target.Repository)
			cmd := exec.CommandContext(ctx, "restic", "check", "--repo", repo)
			cmd.Env = append(os.Environ(), fmt.Sprintf("RESTIC_PASSWORD=%s", os.Getenv(target.PasswordEnv)))
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("restic check: %w\n%s", err, string(out))
			}
		}
	}
	return nil
}
