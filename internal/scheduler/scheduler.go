// Package scheduler provides a cron-like task scheduler.
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// TaskFunc is a function that performs a scheduled task.
type TaskFunc func(ctx context.Context) error

// Task represents a scheduled task.
type Task struct {
	Name     string
	Schedule string // cron expression (simplified: supports "interval:30s" or standard cron)
	Fn       TaskFunc

	interval time.Duration // parsed from Schedule
	nextRun  time.Time
	lastRun  time.Time
	running  bool
}

// Scheduler manages periodic task execution.
type Scheduler struct {
	tasks  []*Task
	logger *slog.Logger
	mu     sync.Mutex
	done   chan struct{}
}

// New creates a new Scheduler.
func New(logger *slog.Logger) *Scheduler {
	return &Scheduler{
		logger: logger.With("module", "scheduler"),
		done:   make(chan struct{}),
	}
}

// Add registers a new task. Schedule format:
//   - "interval:30s" — run every 30 seconds
//   - "interval:5m"  — run every 5 minutes
//   - "interval:1h"  — run every hour
func (s *Scheduler) Add(name, schedule string, fn TaskFunc) error {
	interval, err := parseSchedule(schedule)
	if err != nil {
		return fmt.Errorf("scheduler: invalid schedule %q for %s: %w", schedule, name, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.tasks = append(s.tasks, &Task{
		Name:     name,
		Schedule: schedule,
		Fn:       fn,
		interval: interval,
		nextRun:  time.Now().Add(interval),
	})

	s.logger.Info("registered task", "task", name, "interval", interval)
	return nil
}

// Run starts the scheduler loop. Blocks until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	s.logger.Info("scheduler started", "tasks", len(s.tasks))

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("scheduler stopping")
			return
		case <-s.done:
			return
		case now := <-ticker.C:
			s.tick(ctx, now)
		}
	}
}

// Stop signals the scheduler to stop.
func (s *Scheduler) Stop() {
	close(s.done)
}

func (s *Scheduler) tick(ctx context.Context, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, task := range s.tasks {
		if task.running || now.Before(task.nextRun) {
			continue
		}

		task.running = true
		go s.runTask(ctx, task)
	}
}

func (s *Scheduler) runTask(ctx context.Context, task *Task) {
	start := time.Now()
	s.logger.Info("running task", "task", task.Name)

	err := task.Fn(ctx)

	s.mu.Lock()
	task.running = false
	task.lastRun = start
	task.nextRun = time.Now().Add(task.interval)
	s.mu.Unlock()

	if err != nil {
		s.logger.Error("task failed", "task", task.Name, "duration", time.Since(start), "error", err)
	} else {
		s.logger.Info("task completed", "task", task.Name, "duration", time.Since(start))
	}
}

func parseSchedule(schedule string) (time.Duration, error) {
	// Support "interval:DURATION" format
	if len(schedule) > 9 && schedule[:9] == "interval:" {
		return time.ParseDuration(schedule[9:])
	}
	return 0, fmt.Errorf("unsupported schedule format (use 'interval:30s', 'interval:5m', etc.)")
}
