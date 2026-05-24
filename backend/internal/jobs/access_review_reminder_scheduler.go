package jobs

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"example.com/haohao/backend/internal/service"
)

type AccessReviewReminderRunner interface {
	RunDueAccessReviewReminders(ctx context.Context, input service.AccessReviewReminderRunInput) (service.AccessReviewReminderRunSummary, error)
}

type AccessReviewReminderConfig struct {
	Enabled             bool
	Interval            time.Duration
	Timeout             time.Duration
	RunOnStartup        bool
	StaleDays           int32
	ItemLimit           int32
	AttestationInterval time.Duration
}

type AccessReviewReminderJob struct {
	runner  AccessReviewReminderRunner
	config  AccessReviewReminderConfig
	logger  *slog.Logger
	running atomic.Bool
}

func NewAccessReviewReminderJob(runner AccessReviewReminderRunner, config AccessReviewReminderConfig, logger *slog.Logger) *AccessReviewReminderJob {
	if logger == nil {
		logger = slog.Default()
	}
	return &AccessReviewReminderJob{runner: runner, config: config, logger: logger}
}

func (j *AccessReviewReminderJob) Start(ctx context.Context) {
	if j == nil || j.runner == nil || !j.config.Enabled {
		return
	}
	if j.config.Interval <= 0 || j.config.Timeout <= 0 {
		j.logger.ErrorContext(ctx, "access review reminder job disabled because interval or timeout is not positive")
		return
	}
	if j.config.RunOnStartup {
		j.runOnce(ctx, "startup")
	}

	ticker := time.NewTicker(j.config.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			j.runOnce(ctx, "interval")
		}
	}
}

func (j *AccessReviewReminderJob) runOnce(parent context.Context, trigger string) {
	if !j.running.CompareAndSwap(false, true) {
		j.logger.DebugContext(parent, "access review reminder job skipped because previous run is still active", "trigger", trigger)
		return
	}
	defer j.running.Store(false)

	ctx, cancel := context.WithTimeout(parent, j.config.Timeout)
	defer cancel()

	startedAt := time.Now()
	summary, err := j.runner.RunDueAccessReviewReminders(ctx, service.AccessReviewReminderRunInput{
		StaleDays:           j.config.StaleDays,
		ItemLimit:           j.config.ItemLimit,
		AttestationInterval: j.config.AttestationInterval,
	})
	duration := time.Since(startedAt)
	if err != nil {
		j.logger.ErrorContext(ctx, "access review reminder job failed", "trigger", trigger, "duration_ms", float64(duration.Microseconds())/1000, "error", err.Error())
		return
	}
	attrs := accessReviewReminderSummaryAttrs(summary)
	if trigger == "startup" || summary.Created > 0 || summary.Sent > 0 || summary.Skipped > 0 || summary.Failed > 0 {
		j.logger.InfoContext(ctx, "access review reminder job completed", append([]any{
			"trigger", trigger,
			"duration_ms", float64(duration.Microseconds()) / 1000,
		}, attrs...)...)
		return
	}
	j.logger.DebugContext(ctx, "access review reminder job completed", append([]any{
		"trigger", trigger,
		"duration_ms", float64(duration.Microseconds()) / 1000,
	}, attrs...)...)
}

func accessReviewReminderSummaryAttrs(summary service.AccessReviewReminderRunSummary) []any {
	return []any{
		"tenants", summary.Tenants,
		"candidates", summary.Candidates,
		"created", summary.Created,
		"sent", summary.Sent,
		"skipped", summary.Skipped,
		"failed", summary.Failed,
		"no_recipients", summary.NoRecipients,
	}
}
