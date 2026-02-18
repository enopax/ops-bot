// Package config handles parsing and validation of ops-bot.yaml.
package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the top-level ops-bot configuration.
type Config struct {
	Version       string              `yaml:"version"`
	Runtime       RuntimeConfig       `yaml:"runtime"`
	Upstream      *UpstreamConfig     `yaml:"upstream,omitempty"`
	Services      []ServiceConfig     `yaml:"services"`
	Backup        *BackupConfig       `yaml:"backup,omitempty"`
	Disk          *DiskConfig         `yaml:"disk,omitempty"`
	Updates       *UpdateConfig       `yaml:"updates,omitempty"`
	Maintenance   map[string]TaskConfig `yaml:"maintenance,omitempty"`
	Notifications NotifyConfig        `yaml:"notifications"`
	AI            *AIConfig           `yaml:"ai,omitempty"`
}

// RuntimeConfig defines the container runtime.
type RuntimeConfig struct {
	Type        string `yaml:"type"`         // "docker-compose" or "kubernetes"
	ComposeFile string `yaml:"compose_file"` // for docker-compose
	Namespace   string `yaml:"namespace"`    // for kubernetes
	Context     string `yaml:"context"`      // for kubernetes
}

// UpstreamConfig defines an upstream repo to clone and patch.
type UpstreamConfig struct {
	Repo     string        `yaml:"repo"`
	Path     string        `yaml:"path"`
	Strategy string        `yaml:"strategy"` // "reset" or "pull"
	Patches  []PatchConfig `yaml:"patches,omitempty"`
}

// PatchConfig defines a sed-like patch to apply.
type PatchConfig struct {
	File        string `yaml:"file"`
	Find        string `yaml:"find"`
	Replace     string `yaml:"replace"`
	Description string `yaml:"description"`
}

// ServiceConfig defines monitoring and restart behavior for a service.
type ServiceConfig struct {
	Name    string          `yaml:"name"`
	Health  HealthConfig    `yaml:"health"`
	Restart *RestartConfig  `yaml:"restart,omitempty"`
	Logs    *LogConfig      `yaml:"logs,omitempty"`
}

// HealthConfig defines health check probes.
type HealthConfig struct {
	HTTP     string        `yaml:"http,omitempty"`
	TCP      string        `yaml:"tcp,omitempty"`
	Interval time.Duration `yaml:"interval"`
	Timeout  time.Duration `yaml:"timeout,omitempty"`
}

// RestartConfig defines auto-restart behavior.
type RestartConfig struct {
	Enabled    bool          `yaml:"enabled"`
	MaxRetries int           `yaml:"max_retries"`
	Cooldown   time.Duration `yaml:"cooldown"`
}

// LogConfig defines log patterns to watch for.
type LogConfig struct {
	ErrorPatterns []string `yaml:"error_patterns,omitempty"`
}

// BackupConfig defines backup scheduling and targets.
type BackupConfig struct {
	Schedule string         `yaml:"schedule"`
	PreHook  string         `yaml:"pre_hook,omitempty"`
	PostHook string         `yaml:"post_hook,omitempty"`
	Targets  []BackupTarget `yaml:"targets"`
	Verify   *VerifyConfig  `yaml:"verify,omitempty"`
}

// BackupTarget defines a single backup destination.
type BackupTarget struct {
	Type        string            `yaml:"type"` // "local" or "restic"
	Path        string            `yaml:"path,omitempty"`
	Retention   string            `yaml:"retention,omitempty"`
	Repository  string            `yaml:"repository,omitempty"`
	PasswordEnv string            `yaml:"password_env,omitempty"`
	Keep        map[string]int    `yaml:"keep,omitempty"`
}

// VerifyConfig defines backup verification.
type VerifyConfig struct {
	Enabled bool          `yaml:"enabled"`
	Delay   time.Duration `yaml:"delay"`
}

// DiskConfig defines disk monitoring.
type DiskConfig struct {
	Paths   []DiskPath    `yaml:"paths"`
	Cleanup []CleanupRule `yaml:"cleanup,omitempty"`
}

// DiskPath defines a path to monitor for disk usage.
type DiskPath struct {
	Path      string `yaml:"path"`
	Warn      string `yaml:"warn"`
	Critical  string `yaml:"critical"`
	Emergency string `yaml:"emergency,omitempty"`
}

// CleanupRule defines an automatic cleanup action.
type CleanupRule struct {
	Command string `yaml:"command"`
	When    string `yaml:"when"` // "warning", "critical", "emergency"
}

// UpdateConfig defines update checking.
type UpdateConfig struct {
	Schedule   string         `yaml:"schedule"`
	Sources    []UpdateSource `yaml:"sources"`
	AutoUpdate bool           `yaml:"auto_update"`
}

// UpdateSource defines where to check for updates.
type UpdateSource struct {
	Type           string `yaml:"type"` // "github-release" or "git-sha"
	Repo           string `yaml:"repo"`
	CurrentCommand string `yaml:"current_command"`
}

// TaskConfig defines a maintenance task.
type TaskConfig struct {
	Schedule string `yaml:"schedule"`
	Command  string `yaml:"command"`
}

// NotifyConfig defines notification channels.
type NotifyConfig struct {
	GitHub *GitHubNotifyConfig `yaml:"github,omitempty"`
}

// GitHubNotifyConfig defines GitHub Issue notifications.
type GitHubNotifyConfig struct {
	Repo   string   `yaml:"repo"`
	Labels []string `yaml:"labels,omitempty"`
}

// AIConfig defines optional AI diagnostics.
type AIConfig struct {
	Enabled          bool     `yaml:"enabled"`
	Provider         string   `yaml:"provider"`
	Model            string   `yaml:"model"`
	APIKeyEnv        string   `yaml:"api_key_env"`
	MaxTurns         int      `yaml:"max_turns"`
	AllowedActions   []string `yaml:"allowed_actions,omitempty"`
	ForbiddenActions []string `yaml:"forbidden_actions,omitempty"`
}

// Load reads and parses an ops-bot.yaml file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}

	// Expand environment variables in the YAML
	expanded := os.ExpandEnv(string(data))

	var cfg Config
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, fmt.Errorf("config: parse %s: %w", path, err)
	}

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("config: validate: %w", err)
	}

	return &cfg, nil
}

func (c *Config) validate() error {
	if c.Version == "" {
		return fmt.Errorf("version is required")
	}
	if c.Runtime.Type == "" {
		return fmt.Errorf("runtime.type is required")
	}
	if c.Runtime.Type != "docker-compose" && c.Runtime.Type != "kubernetes" {
		return fmt.Errorf("runtime.type must be 'docker-compose' or 'kubernetes', got %q", c.Runtime.Type)
	}
	if len(c.Services) == 0 {
		return fmt.Errorf("at least one service must be defined")
	}
	for i, svc := range c.Services {
		if svc.Name == "" {
			return fmt.Errorf("services[%d].name is required", i)
		}
		if svc.Health.HTTP == "" && svc.Health.TCP == "" {
			return fmt.Errorf("services[%d] (%s): at least one health check (http or tcp) is required", i, svc.Name)
		}
	}
	return nil
}
