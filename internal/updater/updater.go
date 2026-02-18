// Package updater checks for available updates from upstream sources.
package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os/exec"
	"strings"

	"github.com/enopax/ops-bot/internal/config"
	"github.com/enopax/ops-bot/pkg/types"
)

// UpdateInfo holds information about an available update.
type UpdateInfo struct {
	Source         string // "github-release" or "git-sha"
	Repo           string
	CurrentVersion string
	LatestVersion  string
	HasUpdate      bool
	Details        string
}

// Checker checks for updates from configured sources.
type Checker struct {
	sources  []config.UpdateSource
	notifier types.Notifier
	logger   *slog.Logger
	client   *http.Client
}

// New creates a new update Checker.
func New(cfg *config.UpdateConfig, notifier types.Notifier, logger *slog.Logger) *Checker {
	return &Checker{
		sources:  cfg.Sources,
		notifier: notifier,
		logger:   logger.With("module", "updater"),
		client:   &http.Client{},
	}
}

// Check checks all configured sources for updates.
func (c *Checker) Check(ctx context.Context) ([]UpdateInfo, error) {
	var updates []UpdateInfo

	for _, source := range c.sources {
		info, err := c.checkSource(ctx, source)
		if err != nil {
			c.logger.Error("update check failed", "source", source.Type, "repo", source.Repo, "error", err)
			continue
		}
		updates = append(updates, info)
	}

	return updates, nil
}

// CheckAndNotify checks for updates and creates GitHub Issues for any found.
func (c *Checker) CheckAndNotify(ctx context.Context) error {
	updates, err := c.Check(ctx)
	if err != nil {
		return err
	}

	var pending []UpdateInfo
	for _, u := range updates {
		if u.HasUpdate {
			pending = append(pending, u)
		}
	}

	if len(pending) == 0 {
		c.logger.Info("all up to date")
		return nil
	}

	// Create or update GitHub Issue
	title := "[ops-bot] Updates available"
	body := "## Available Updates\n\n"
	for _, u := range pending {
		body += fmt.Sprintf("### %s (%s)\n- **Current:** %s\n- **Latest:** %s\n- %s\n\n",
			u.Repo, u.Source, u.CurrentVersion, u.LatestVersion, u.Details)
	}
	body += "---\n*This issue was created automatically by ops-bot.*\n"

	if c.notifier != nil {
		_, err := c.notifier.CreateIssue(ctx, title, body, []string{"ops-bot", "update"})
		return err
	}

	return nil
}

func (c *Checker) checkSource(ctx context.Context, source config.UpdateSource) (UpdateInfo, error) {
	info := UpdateInfo{
		Source: source.Type,
		Repo:   source.Repo,
	}

	// Get current version
	if source.CurrentCommand != "" {
		cmd := exec.CommandContext(ctx, "sh", "-c", source.CurrentCommand)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return info, fmt.Errorf("get current version: %w", err)
		}
		info.CurrentVersion = strings.TrimSpace(string(out))
	}

	switch source.Type {
	case "github-release":
		latest, err := c.latestGitHubRelease(ctx, source.Repo)
		if err != nil {
			return info, err
		}
		info.LatestVersion = latest
		info.HasUpdate = info.CurrentVersion != latest
		if info.HasUpdate {
			info.Details = fmt.Sprintf("New release available: %s → %s", info.CurrentVersion, latest)
		}

	case "git-sha":
		latest, err := c.latestGitSHA(ctx, source.Repo)
		if err != nil {
			return info, err
		}
		info.LatestVersion = latest
		info.HasUpdate = !strings.HasPrefix(latest, info.CurrentVersion) && !strings.HasPrefix(info.CurrentVersion, latest)
		if info.HasUpdate {
			info.Details = fmt.Sprintf("New commits: %.8s → %.8s", info.CurrentVersion, latest)
		}

	default:
		return info, fmt.Errorf("unknown source type: %s", source.Type)
	}

	return info, nil
}

func (c *Checker) latestGitHubRelease(ctx context.Context, repo string) (string, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("github api: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	var release struct {
		TagName string `json:"tag_name"`
	}
	if err := json.Unmarshal(body, &release); err != nil {
		return "", fmt.Errorf("parse release: %w", err)
	}

	return release.TagName, nil
}

func (c *Checker) latestGitSHA(ctx context.Context, repo string) (string, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/commits?per_page=1", repo)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("github api: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	var commits []struct {
		SHA string `json:"sha"`
	}
	if err := json.Unmarshal(body, &commits); err != nil {
		return "", fmt.Errorf("parse commits: %w", err)
	}

	if len(commits) == 0 {
		return "", fmt.Errorf("no commits found for %s", repo)
	}

	return commits[0].SHA, nil
}
