// Package deployer handles cloning upstream repos, applying patches, and deploying.
package deployer

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"

	"github.com/enopax/ops-bot/internal/config"
	"github.com/enopax/ops-bot/pkg/types"
)

// Deployer manages upstream repo cloning, patching, and deployment.
type Deployer struct {
	upstream *config.UpstreamConfig
	runtime  types.Runtime
	logger   *slog.Logger
}

// New creates a new Deployer.
func New(upstream *config.UpstreamConfig, rt types.Runtime, logger *slog.Logger) *Deployer {
	return &Deployer{
		upstream: upstream,
		runtime:  rt,
		logger:   logger.With("module", "deployer"),
	}
}

// Deploy runs the full deployment process:
// 1. Clone or update upstream (if configured)
// 2. Apply patches
// 3. Pull images
// 4. Deploy via runtime
func (d *Deployer) Deploy(ctx context.Context) error {
	if d.upstream != nil {
		if err := d.syncUpstream(ctx); err != nil {
			return fmt.Errorf("sync upstream: %w", err)
		}

		if err := d.applyPatches(ctx); err != nil {
			return fmt.Errorf("apply patches: %w", err)
		}
	}

	d.logger.Info("pulling images")
	if err := d.runtime.Pull(ctx); err != nil {
		return fmt.Errorf("pull images: %w", err)
	}

	d.logger.Info("deploying stack")
	if err := d.runtime.Deploy(ctx); err != nil {
		return fmt.Errorf("deploy: %w", err)
	}

	d.logger.Info("deployment complete")
	return nil
}

func (d *Deployer) syncUpstream(ctx context.Context) error {
	path := d.upstream.Path

	if _, err := os.Stat(path + "/.git"); os.IsNotExist(err) {
		d.logger.Info("cloning upstream", "repo", d.upstream.Repo, "path", path)
		cmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", d.upstream.Repo, path)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git clone: %w\n%s", err, string(out))
		}
		return nil
	}

	d.logger.Info("updating upstream", "strategy", d.upstream.Strategy, "path", path)

	switch d.upstream.Strategy {
	case "reset", "":
		// Fetch + reset --hard (always clean state)
		fetch := exec.CommandContext(ctx, "git", "-C", path, "fetch", "origin")
		if out, err := fetch.CombinedOutput(); err != nil {
			return fmt.Errorf("git fetch: %w\n%s", err, string(out))
		}
		reset := exec.CommandContext(ctx, "git", "-C", path, "reset", "--hard", "origin/main")
		if out, err := reset.CombinedOutput(); err != nil {
			return fmt.Errorf("git reset: %w\n%s", err, string(out))
		}
	case "pull":
		cmd := exec.CommandContext(ctx, "git", "-C", path, "pull", "--ff-only")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git pull: %w\n%s", err, string(out))
		}
	default:
		return fmt.Errorf("unknown strategy: %s", d.upstream.Strategy)
	}

	return nil
}

func (d *Deployer) applyPatches(ctx context.Context) error {
	if d.upstream == nil {
		return nil
	}

	for _, patch := range d.upstream.Patches {
		filePath := d.upstream.Path + "/" + patch.File

		d.logger.Info("applying patch",
			"file", patch.File,
			"description", patch.Description,
		)

		content, err := os.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("read %s: %w", patch.File, err)
		}

		if !strings.Contains(string(content), patch.Find) {
			return fmt.Errorf("patch precondition failed: %q not found in %s", patch.Find, patch.File)
		}

		patched := strings.Replace(string(content), patch.Find, patch.Replace, 1)
		if err := os.WriteFile(filePath, []byte(patched), 0644); err != nil {
			return fmt.Errorf("write %s: %w", patch.File, err)
		}
	}

	return nil
}
