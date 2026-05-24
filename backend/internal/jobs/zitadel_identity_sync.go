package jobs

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"example.com/haohao/backend/internal/service"
)

type ZitadelIdentitySyncJob struct {
	service *service.ZitadelIdentitySyncService
	trigger string
}

func NewZitadelIdentitySyncJob(syncService *service.ZitadelIdentitySyncService, trigger string) *ZitadelIdentitySyncJob {
	return &ZitadelIdentitySyncJob{service: syncService, trigger: trigger}
}

func (j *ZitadelIdentitySyncJob) RunOnce(ctx context.Context) error {
	if j == nil || j.service == nil {
		return nil
	}
	trigger := j.trigger
	if trigger == "" {
		trigger = service.ZitadelSyncTriggerScheduledSync
	}
	_, err := j.service.Sync(ctx, service.ZitadelSyncInput{
		Trigger: trigger,
		Repair:  true,
		AuditContext: service.AuditContext{
			ActorType: service.AuditActorSystem,
		},
	})
	return err
}

type ZitadelIdentitySyncSchedulerConfig struct {
	Enabled      bool
	Interval     time.Duration
	Timeout      time.Duration
	RunOnStartup bool
}

type ZitadelIdentitySyncScheduler struct {
	job     *ZitadelIdentitySyncJob
	config  ZitadelIdentitySyncSchedulerConfig
	logger  *slog.Logger
	running atomic.Bool
}

func NewZitadelIdentitySyncScheduler(job *ZitadelIdentitySyncJob, config ZitadelIdentitySyncSchedulerConfig, logger *slog.Logger) *ZitadelIdentitySyncScheduler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ZitadelIdentitySyncScheduler{job: job, config: config, logger: logger}
}

func (s *ZitadelIdentitySyncScheduler) Start(ctx context.Context) {
	if s == nil || s.job == nil || !s.config.Enabled {
		return
	}
	if s.config.Interval <= 0 || s.config.Timeout <= 0 {
		s.logger.ErrorContext(ctx, "zitadel identity sync scheduler disabled because interval or timeout is not positive")
		return
	}
	if s.config.RunOnStartup {
		s.runOnce(ctx, service.ZitadelSyncTriggerStartup)
	}
	ticker := time.NewTicker(s.config.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runOnce(ctx, service.ZitadelSyncTriggerScheduledSync)
		}
	}
}

func (s *ZitadelIdentitySyncScheduler) runOnce(parent context.Context, trigger string) {
	if !s.running.CompareAndSwap(false, true) {
		s.logger.DebugContext(parent, "zitadel identity sync skipped because previous run is still active", "trigger", trigger)
		return
	}
	defer s.running.Store(false)

	ctx, cancel := context.WithTimeout(parent, s.config.Timeout)
	defer cancel()
	startedAt := time.Now()
	s.job.trigger = trigger
	err := s.job.RunOnce(ctx)
	duration := time.Since(startedAt)
	attrs := []any{"trigger", trigger, "duration_ms", float64(duration.Microseconds()) / 1000}
	if err != nil {
		attrs = append(attrs, "error", err.Error())
		s.logger.ErrorContext(ctx, "zitadel identity sync failed", attrs...)
		return
	}
	s.logger.InfoContext(ctx, "zitadel identity sync completed", attrs...)
}
