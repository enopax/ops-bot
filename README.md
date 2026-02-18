# ops-bot

**One binary. One deploy repo. Zero ops team.**

ops-bot is an autonomous operations agent. You give it a server and a GitHub deploy repo —
it handles everything else: deploy, monitor, heal, backup, update, maintain.

```
You click "Create Server" → run ops-bot → hand it a repo → walk away.
```

## What It Does

| Concern | How |
|---------|-----|
| **Deploy** | Clones upstream, applies config, runs `docker compose up` |
| **Monitor** | Health checks every 30s, disk/CPU/RAM metrics, log scanning |
| **Heal** | Restarts failed services, respects cooldowns, escalates if stuck |
| **Backup** | Daily backups (local tar + restic to S3), automatic verification |
| **Update** | Checks GitHub Releases + upstream changes weekly |
| **Maintain** | Disk cleanup, trash purge, Docker image prune |
| **Escalate** | Opens GitHub Issues when it needs human input |

## Quick Start

```bash
# 1. Download
curl -L https://github.com/enopax/ops-bot/releases/latest/download/ops-bot-linux-amd64 \
  -o /usr/local/bin/ops-bot && chmod +x /usr/local/bin/ops-bot

# 2. Initialize (clones your deploy repo, detects runtime)
export GITHUB_TOKEN=ghp_your_token
ops-bot init --repo github.com/your-org/your-deploy-repo

# 3. Run (or install as systemd service with --install-systemd)
ops-bot run
```

## Deploy Repo Convention

Your deploy repo needs one file: `ops-bot.yaml`

```yaml
version: "1"

runtime:
  type: docker-compose
  compose_file: docker-compose.yml

services:
  - name: myapp
    health:
      http: https://myapp.example.com/health
      interval: 30s
    restart:
      enabled: true
      max_retries: 3
      cooldown: 5m

backup:
  schedule: "0 2 * * *"
  targets:
    - type: local
      path: /mnt/data/backups
      retention: 7d

notifications:
  github:
    repo: your-org/your-deploy-repo
```

See [docs/CONCEPT.md](docs/CONCEPT.md) for the full configuration reference.

## Application-Agnostic

ops-bot doesn't know what's running inside your containers. It works the same whether
you're deploying OpenCloud, Gitea, Ghost, or a custom app. The `ops-bot.yaml` in your
deploy repo tells it everything: what to check, when to backup, how to restart.

## Supported Runtimes

| Runtime | Status |
|---------|--------|
| Docker Compose | Phase 1 (MVP) |
| Kubernetes | Phase 4 (planned) |

## Architecture

```
ops-bot binary
├── deployer     — Clone, patch, deploy from repo
├── monitor      — Health checks, metrics, log scanning
├── healer       — Restart, diagnose, escalate
├── backup       — Local + restic, verify, prune
├── updater      — GitHub Releases, git SHA comparison
├── scheduler    — Cron-like periodic tasks
├── notify       — GitHub Issues, webhooks
├── ai           — Optional Claude API diagnostics
├── runtime/     — Docker Compose │ Kubernetes
└── server       — HTTP API + /metrics + status dashboard
```

## Building

```bash
go build -o ops-bot ./cmd/ops-bot
```

## Status

Early development. See [docs/CONCEPT.md](docs/CONCEPT.md) for the full architecture.

## License

MIT
