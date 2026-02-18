# CLAUDE.md — AI Collaboration Guide

## Project Overview

**ops-bot** is an autonomous operations bot written in Go. It manages the full lifecycle
of a deployment: deploy, monitor, heal, backup, update, maintain.

**Key design doc:** `docs/CONCEPT.md` — read this first for architecture understanding.

## Architecture

```
cmd/ops-bot/main.go     → CLI entry point (cobra)
internal/
├── config/             → Parse ops-bot.yaml, resolve env vars
├── runtime/            → Runtime interface + implementations
│   ├── docker/         → Docker Compose runtime
│   └── kubernetes/     → Kubernetes runtime (future)
├── deployer/           → Clone upstream, apply patches, deploy
├── monitor/            → Health checks, metrics, log scanning
├── healer/             → Restart logic, cooldowns, escalation
├── backup/             → Local tar + restic, verification
├── updater/            → GitHub Release + git SHA checking
├── scheduler/          → Cron-like task scheduling
├── notify/             → GitHub Issues, webhooks
├── ai/                 → Optional Claude API diagnostics
└── server/             → HTTP API, /metrics, status page
pkg/types/              → Shared interfaces and types
```

## Key Design Decisions

| Decision | Rationale |
|----------|-----------|
| Go | Single binary, great Docker/K8s libs, fast startup |
| SQLite for state | Zero dependencies, embedded, survives restarts |
| cobra for CLI | Standard Go CLI framework |
| slog for logging | Structured logging, stdlib since Go 1.21 |
| Interface-based runtime | Docker today, K8s tomorrow, same code |
| Config in deploy repo | ops-bot.yaml travels with the deployment |

## Code Conventions

- Use `slog` for all logging (structured, leveled)
- Errors: wrap with `fmt.Errorf("module: %w", err)`
- Context: pass `context.Context` through all long-running operations
- Tests: table-driven tests, `_test.go` next to source
- No global state — pass dependencies via structs

## Common Tasks

### Adding a new CLI command
1. Add to `cmd/ops-bot/main.go` using cobra
2. Wire up to the appropriate internal module

### Adding a new runtime
1. Implement `runtime.Runtime` interface in `internal/runtime/newruntime/`
2. Add detection logic in `internal/runtime/detect.go`

### Adding a new notification channel
1. Implement `notify.Notifier` interface in `internal/notify/`
2. Add config parsing in `internal/config/`

## What NOT to Do

- Don't add external database dependencies (PostgreSQL, Redis, etc.)
- Don't add web frameworks — stdlib `net/http` is sufficient
- Don't make ops-bot application-aware — it reads config, not app code
- Don't skip error handling — every error must be logged or returned
- Don't use `os.Exit()` outside of `main()` — return errors instead
