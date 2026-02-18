# ops-bot Architecture Concept

## Vision

**One binary. One deploy repo. Zero ops team.**

```
You: Click "Create Server" in Hetzner → run ops-bot → hand it a GitHub repo → walk away.
Bot: Deploys, monitors, heals, backs up, updates. Opens GitHub Issues when it needs you.
```

ops-bot is an autonomous operations agent that owns the full lifecycle of a deployment:
deploy, monitor, heal, backup, update, maintain. It is application-agnostic — it works
with any Docker Compose or Kubernetes deployment, driven entirely by the deploy repo.

## Core Principles

| Principle | Meaning |
|-----------|---------|
| **Repo is truth** | The deploy repo defines everything: what to deploy, how to monitor, when to backup |
| **Application-agnostic** | ops-bot doesn't know or care if it's running OpenCloud, Gitea, or a custom app |
| **Autonomous by default** | Handles routine ops without human intervention |
| **Escalate, don't guess** | Opens GitHub Issues for decisions it can't make safely |
| **Observable** | Every action is logged, every decision is explained |
| **Idempotent** | Restart ops-bot at any time — it picks up where it left off |
| **Single binary** | No runtime dependencies except Docker/kubectl on the host |

## How It Works

### Bootstrap Flow

```
┌──────────────────────────────────────────────────────────────┐
│  1. User creates server (Hetzner, AWS, bare metal, ...)      │
│  2. User runs: ops-bot init --repo github.com/org/deploy     │
│  3. ops-bot clones repo, reads ops-bot.yaml                  │
│  4. ops-bot detects runtime (Docker Compose / Kubernetes)     │
│  5. ops-bot deploys the stack                                 │
│  6. ops-bot enters main loop: monitor → react → report       │
└──────────────────────────────────────────────────────────────┘
```

### Main Loop

```
┌─────────────────────────────────────────────────────────────┐
│                    ops-bot Main Loop                         │
│                                                             │
│  ┌─────────┐   ┌──────────┐   ┌──────────┐   ┌─────────┐  │
│  │ Monitor │──▶│ Evaluate │──▶│  Decide  │──▶│  Act    │  │
│  └─────────┘   └──────────┘   └──────────┘   └─────────┘  │
│       │                            │               │        │
│       │         ┌──────────┐       │               │        │
│       └────────▶│  Report  │◀──────┘───────────────┘        │
│                 └──────────┘                                │
│                      │                                      │
│                ┌─────┴─────┐                                │
│                │  GitHub   │                                │
│                │  Issues   │                                │
│                └───────────┘                                │
└─────────────────────────────────────────────────────────────┘
```

Each iteration:
1. **Monitor** — Collect health checks, metrics, logs, disk usage
2. **Evaluate** — Compare against thresholds and expected state
3. **Decide** — Can I fix this autonomously? Or do I need human input?
4. **Act** — Restart service, run backup, apply update, clean disk, ...
5. **Report** — Log action, update status, create/update GitHub Issue if needed

### Scheduler

Alongside the reactive main loop, a cron-like scheduler runs periodic tasks:

| Schedule | Task | Description |
|----------|------|-------------|
| Every 30s | Health check | HTTP/TCP probes on all services |
| Every 5m | Metrics collection | CPU, RAM, disk, network, container stats |
| Every 1h | Log analysis | Scan for error patterns, anomalies |
| Daily 1:00 | Disk check | Space analysis with thresholds |
| Daily 2:00 | Backup | Stop app → backup → restart → verify |
| Weekly Sun | Maintenance | Trash purge, log rotation, image prune |
| Weekly Mon | Update check | Compare running vs latest versions |

All schedules are configurable via `ops-bot.yaml`.

## Configuration: ops-bot.yaml

The deploy repo contains an `ops-bot.yaml` that tells the bot everything it needs:

```yaml
# ops-bot.yaml — placed in the root of the deploy repo
version: "1"

# What runtime are we managing?
runtime:
  type: docker-compose          # or: kubernetes
  compose_file: docker-compose.yml
  # For kubernetes:
  # type: kubernetes
  # namespace: default
  # context: my-cluster

# Which repo to clone/track for the actual application code
# (if the deploy repo itself IS the compose project, omit this)
upstream:
  repo: https://github.com/opencloud-eu/opencloud-compose.git
  path: /opt/opencloud
  strategy: reset               # clone fresh + reset --hard on update
  patches:                      # sed patches to apply after clone
    - file: config/traefik/docker-entrypoint-override.sh
      find: "acme.httpChallenge.entryPoint=http"
      replace: "acme.tlsChallenge=true"
      description: "Switch from HTTP-01 to TLS-ALPN-01"

# Services to monitor (auto-discovered from compose/k8s, but can override)
services:
  - name: opencloud
    health:
      http: https://${OC_DOMAIN}/status.php
      interval: 30s
      timeout: 10s
    restart:
      enabled: true
      max_retries: 3
      cooldown: 5m
    logs:
      error_patterns:
        - "could not read node"     # ghost space detection
        - "panic:"
        - "fatal error"

  - name: collabora
    health:
      http: https://${COLLABORA_DOMAIN}
      interval: 30s
    restart:
      enabled: true
      max_retries: 2
      cooldown: 5m

  - name: traefik
    health:
      tcp: localhost:443
      interval: 15s
    restart:
      enabled: true
      max_retries: 1              # traefik restart = brief downtime for all
      cooldown: 10m

# Backup configuration
backup:
  schedule: "0 2 * * *"           # daily at 2:00 UTC
  pre_hook: "docker compose stop opencloud"
  post_hook: "docker compose start opencloud"
  targets:
    - type: local
      path: /mnt/data/backups
      retention: 7d
    - type: restic
      repository: ${RESTIC_REPOSITORY}
      password_env: RESTIC_PASSWORD
      keep:
        daily: 7
        weekly: 4
        monthly: 6
  verify:
    enabled: true
    delay: 15m                    # verify 15 min after backup starts

# Disk monitoring
disk:
  paths:
    - path: /mnt/data
      warn: 70%
      critical: 85%
      emergency: 95%
    - path: /
      warn: 80%
      critical: 90%
  cleanup:
    - command: "docker system prune -f"
      when: warning
    - command: "journalctl --vacuum-time=3d"
      when: critical

# Update checking
updates:
  schedule: "0 3 * * 1"           # weekly Monday 3:00 UTC
  sources:
    - type: github-release
      repo: opencloud-eu/opencloud
      current_command: "docker compose exec opencloud opencloud version"
    - type: git-sha
      repo: opencloud-eu/opencloud-compose
      current_command: "git -C /opt/opencloud rev-parse HEAD"
  auto_update: false              # create issue, don't auto-deploy
  # auto_update: true             # for brave souls

# Maintenance tasks
maintenance:
  trash_purge:
    schedule: "30 3 * * 0"        # weekly Sunday 3:30 UTC
    command: >
      docker compose exec opencloud
      opencloud storage-users trash-bin purge-expired
  docker_prune:
    schedule: "0 4 * * 0"         # weekly Sunday 4:00 UTC
    command: "docker system prune -af --volumes"

# How to reach humans
notifications:
  github:
    repo: enopax/ops-bot          # where to create issues
    labels: ["ops-bot", "automated"]
  # Future: webhook, email, slack, ...

# AI diagnostics (optional, for complex troubleshooting)
ai:
  enabled: false
  provider: anthropic
  model: claude-sonnet-4-5-20250929
  api_key_env: ANTHROPIC_API_KEY
  max_turns: 10
  # What the AI is allowed to do:
  allowed_actions:
    - "docker compose restart {service}"
    - "docker compose logs {service}"
    - "df -h"
    - "free -m"
  forbidden_actions:
    - "docker compose down"
    - "rm -rf"
    - "git push"
```

## Module Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                         ops-bot binary                          │
├─────────────────────────────────────────────────────────────────┤
│                                                                 │
│  cmd/ops-bot/main.go          → CLI entry point                 │
│                                                                 │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │                    internal/server                       │    │
│  │              HTTP API + Status Dashboard                 │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              │                                  │
│  ┌──────────┬────────┬───────┴──┬──────────┬──────────┐        │
│  │ deployer │monitor │ healer   │ backup   │ updater  │        │
│  │          │        │          │          │          │        │
│  │ Clone    │ Health │ Restart  │ Local    │ GitHub   │        │
│  │ Patch    │ Checks │ Diagnose │ Restic   │ Releases │        │
│  │ Deploy   │ Metrics│ Escalate │ Verify   │ Git SHA  │        │
│  │ Config   │ Logs   │ Cooldown │ Prune    │ Auto/Ask │        │
│  └────┬─────┴───┬────┴────┬─────┴────┬─────┴────┬─────┘        │
│       │         │         │          │          │               │
│  ┌────┴─────────┴─────────┴──────────┴──────────┴──────┐       │
│  │                   internal/runtime                    │       │
│  │         Docker Compose  │  Kubernetes                 │       │
│  └──────────────────────────────────────────────────────┘       │
│       │         │         │          │          │               │
│  ┌────┴─────────┴─────────┴──────────┴──────────┴──────┐       │
│  │                  internal/notify                      │       │
│  │         GitHub Issues  │  Webhook  │  Log             │       │
│  └──────────────────────────────────────────────────────┘       │
│       │                                                         │
│  ┌────┴────────────────────────────────────────────────┐        │
│  │                  internal/ai (optional)              │        │
│  │         Claude API  │  Diagnosis  │  Fix Suggestions │        │
│  └─────────────────────────────────────────────────────┘        │
│                                                                 │
│  ┌─────────────────────────────────────────────────────┐        │
│  │                  internal/scheduler                  │        │
│  │         Cron-like scheduler for periodic tasks       │        │
│  └─────────────────────────────────────────────────────┘        │
│                                                                 │
│  ┌─────────────────────────────────────────────────────┐        │
│  │                  internal/config                     │        │
│  │         Parse ops-bot.yaml + env vars                │        │
│  └─────────────────────────────────────────────────────┘        │
│                                                                 │
│  ┌─────────────────────────────────────────────────────┐        │
│  │                    pkg/types                         │        │
│  │         Shared types, interfaces, constants          │        │
│  └─────────────────────────────────────────────────────┘        │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

### Module Responsibilities

#### `internal/config`
- Parse `ops-bot.yaml` from the deploy repo
- Resolve environment variables (`${VAR}` syntax)
- Validate configuration
- Watch for config changes (re-read on repo update)

#### `internal/runtime`
- **Interface:** `Runtime` with methods like `Deploy()`, `Restart(service)`, `Logs(service)`, `Status()`
- **Implementations:**
  - `runtime/docker` — Docker Compose via CLI (`docker compose up -d`, etc.)
  - `runtime/kubernetes` — kubectl / client-go for K8s clusters
- Auto-detected from deploy repo contents (presence of `docker-compose.yml` vs `kustomization.yaml`)

#### `internal/deployer`
- Clone upstream repo (if configured)
- Apply patches (sed replacements from config)
- Copy config files
- Run `deploy` via runtime
- Diff detection: only restart when config actually changed

#### `internal/monitor`
- HTTP health checks (status code, response time, body match)
- TCP health checks (port reachable)
- Container/pod status (running, restart count, OOM)
- Disk usage per configured path
- Log scanning for error patterns (via runtime log access)
- Metrics collection (CPU, RAM per container/pod)

#### `internal/healer`
- Decision engine: can I fix this? Or escalate?
- Actions: restart service, clear cache, run custom command
- Cooldown tracking: don't restart the same service repeatedly
- Max retry limits per service
- Escalation: create GitHub Issue with diagnostics attached

#### `internal/backup`
- Pre-hook execution (stop services)
- Post-hook execution (start services) — guaranteed via defer
- Local backup (tar.gz with retention)
- Remote backup (restic with S3-compatible storage)
- Verification (tar integrity, restic check)
- Status tracking (success/failure counters, timestamps)

#### `internal/updater`
- Check GitHub Releases for newer versions
- Compare git SHAs for upstream changes
- Filter relevant changes (only files in COMPOSE_FILE)
- Create GitHub Issue with update details
- Optional: auto-deploy updates (brave mode)

#### `internal/scheduler`
- Cron-like scheduling with human-readable expressions
- Task queue with concurrency control (one task at a time by default)
- Persistent state: survives restart, doesn't re-run missed tasks

#### `internal/notify`
- **GitHub Issues:** Create, update, close issues. Add comments. Manage labels.
- **Webhook:** POST to configurable URL (Slack, Discord, etc.)
- **Log:** Always log locally, structured JSON
- Deduplication: don't create duplicate issues for the same problem

#### `internal/ai` (optional)
- Integrate Claude API for complex diagnostics
- Constrained: only allowed to run read-only + restart commands
- Produces structured reports
- Disabled by default — opt-in via config

#### `internal/server`
- Lightweight HTTP API on localhost (e.g., port 9100)
- Status endpoint: `/status` — JSON with all service states
- Health endpoint: `/health` — for external monitoring of ops-bot itself
- Dashboard: simple HTML page showing current state
- Metrics: Prometheus `/metrics` endpoint for ops-bot's own metrics

## CLI Interface

```bash
# Initial setup — clone repo, detect runtime, deploy
ops-bot init --repo github.com/org/deploy-repo

# Start the main loop (typically run as systemd service)
ops-bot run

# One-shot commands
ops-bot status                    # Show all service states
ops-bot deploy                    # Force re-deploy from repo
ops-bot backup                    # Trigger immediate backup
ops-bot backup verify             # Verify last backup
ops-bot update check              # Check for updates now
ops-bot heal <service>            # Diagnose and attempt fix
ops-bot logs <service> [--tail]   # View service logs

# Configuration
ops-bot config show               # Show resolved config
ops-bot config validate           # Validate ops-bot.yaml

# GitHub integration
ops-bot issues                    # List open ops-bot issues
ops-bot issues close <id>         # Close resolved issue
```

## State Management

ops-bot maintains state in a local SQLite database (`/var/lib/ops-bot/state.db`):

| Table | Content |
|-------|---------|
| `services` | Last known state, last health check, restart count |
| `backups` | History of all backups (time, type, success, size) |
| `events` | All actions taken (restart, deploy, escalation) |
| `issues` | GitHub Issue tracking (ID, state, linked event) |
| `scheduler` | Next run time for each scheduled task |
| `metrics` | Time-series metrics (disk, cpu, ram) — rolling 7 days |

State survives restarts. On first run, tables are created automatically.

## Security Model

| Aspect | Approach |
|--------|----------|
| **GitHub auth** | Personal access token or GitHub App, stored in env var |
| **Secrets** | Never in config file. Always env vars or mounted files |
| **SSH** | ops-bot runs ON the server, no SSH needed |
| **Permissions** | Runs as non-root user with Docker socket access |
| **Blast radius** | Can restart services, can NOT delete data or modify infra |
| **AI constraints** | Allowlist of commands, forbidden actions list |
| **Audit trail** | Every action logged to SQLite + structured log file |

## Deployment of ops-bot Itself

```bash
# Option 1: Download binary
curl -L https://github.com/enopax/ops-bot/releases/latest/download/ops-bot-linux-amd64 \
  -o /usr/local/bin/ops-bot && chmod +x /usr/local/bin/ops-bot

# Option 2: Docker (meta, but works)
docker run -v /var/run/docker.sock:/var/run/docker.sock \
  -v /var/lib/ops-bot:/var/lib/ops-bot \
  ghcr.io/enopax/ops-bot:latest run

# Option 3: systemd service (recommended)
ops-bot init --repo github.com/org/deploy --install-systemd
```

### systemd Unit

```ini
[Unit]
Description=ops-bot autonomous operations agent
After=docker.service
Requires=docker.service

[Service]
Type=simple
User=deploy
ExecStart=/usr/local/bin/ops-bot run
Restart=always
RestartSec=10
Environment=GITHUB_TOKEN=ghp_xxx
Environment=OPS_BOT_REPO=github.com/org/deploy

[Install]
WantedBy=multi-user.target
```

## What Makes This Different

| Existing Tools | ops-bot |
|---------------|---------|
| **Prometheus + Grafana** — monitors, alerts humans | Monitors AND acts |
| **Watchtower** — auto-updates containers | Updates with verification and rollback |
| **Ansible/Terraform** — IaC, needs humans to run | Runs continuously, reacts in real-time |
| **PagerDuty** — escalates to humans | Fixes first, escalates only if it can't |
| **GitHub Actions** — runs on trigger | Runs always, combines all ops concerns |

ops-bot is the operations team condensed into a single binary.

## Implementation Phases

### Phase 1: Foundation (MVP)
- [ ] CLI with `init`, `run`, `status` commands
- [ ] Config parser (`ops-bot.yaml`)
- [ ] Docker Compose runtime
- [ ] Health checks (HTTP, TCP)
- [ ] Service restart with cooldown
- [ ] GitHub Issue creation for escalation
- [ ] Structured logging

### Phase 2: Full Ops
- [ ] Backup system (local + restic)
- [ ] Update checker (GitHub Releases + git SHA)
- [ ] Disk monitoring with auto-cleanup
- [ ] Scheduler for periodic tasks
- [ ] SQLite state persistence
- [ ] HTTP status API

### Phase 3: Intelligence
- [ ] Log pattern analysis
- [ ] AI-powered diagnostics (Claude API)
- [ ] Smart restart decisions (check dependencies)
- [ ] Upstream fix suggestions
- [ ] Anomaly detection in metrics

### Phase 4: Multi-Runtime
- [ ] Kubernetes runtime
- [ ] Multi-server support
- [ ] Dashboard UI
- [ ] Webhook notifications (Slack, Discord)
- [ ] Plugin system for custom actions

## Technology Choices

| Choice | Reason |
|--------|--------|
| **Go** | Single binary, great CLI tooling, Docker/K8s libraries |
| **SQLite** | Zero-dependency embedded database for state |
| **cobra** | CLI framework (standard in Go ecosystem) |
| **slog** | Structured logging (stdlib since Go 1.21) |
| **cron/v3** | Proven cron expression parser |
| **go-github** | GitHub API client |
