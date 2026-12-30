package automation

import (
	"context"

	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
)

// Components holds the automation subsystem components for lifecycle management.
type Components struct {
	webhookCancel      context.CancelFunc
	webhookDone        chan struct{}
	managedCancel      context.CancelFunc
	managedDone        chan struct{}
	Service            *Service
	Scheduler          *CronScheduler
	RetryScheduler     *RetryScheduler
	Evaluator          *GitHubEvaluator
	WebhookSubscriber  *GitHubWebhookSubscriber
	PRMergedSubscriber *GitHubPRMergedSubscriber
	TaskRunSubscriber  *TaskRunSubscriber
}

// Start begins background processing (scheduler + durable retry scheduler +
// GitHub polling + webhook subscriber + merged-PR subscriber).
func (c *Components) Start(ctx context.Context) {
	if err := c.Service.recoverWebhookClaims(ctx); err != nil {
		c.Service.logger.Warn("webhook claim recovery failed", zap.Error(err))
	}
	if err := c.Service.Store().RecoverRetryClaims(ctx, time.Now().UTC()); err != nil {
		c.Service.logger.Warn("automation retry claim recovery failed", zap.Error(err))
	}
	if err := c.Service.Store().RecoverRetryLedger(ctx, time.Now().UTC()); err != nil {
		c.Service.logger.Warn("automation retry ledger recovery failed", zap.Error(err))
	}
	if err := c.Service.ReplayPendingRetryEvents(ctx); err != nil {
		c.Service.logger.Warn("automation retry outbox recovery failed", zap.Error(err))
	}
	if err := c.Service.ReconcileOpenRuns(ctx); err != nil {
		c.Service.logger.Warn("automation open-run reconciliation failed", zap.Error(err))
	}
	if err := c.Service.ReconcileManagedConversationDeliveries(ctx); err != nil {
		c.Service.logger.Warn("managed automation delivery recovery failed", zap.Error(err))
	}
	if err := c.Service.ReconcileCleanupJobs(ctx); err != nil {
		c.Service.logger.Warn("automation cleanup-job reconciliation failed", zap.Error(err))
	}
	workerCtx, cancel := context.WithCancel(ctx)
	c.webhookCancel = cancel
	c.webhookDone = make(chan struct{})
	go func() { defer close(c.webhookDone); c.Service.runWebhookWorker(workerCtx) }()
	managedCtx, managedCancel := context.WithCancel(ctx)
	c.managedCancel = managedCancel
	c.managedDone = make(chan struct{})
	go func() { defer close(c.managedDone); c.Service.runManagedAutomationDeliveryWorker(managedCtx) }()
	c.Scheduler.Start(ctx)
	c.Evaluator.Start(ctx)
	c.WebhookSubscriber.Start(ctx)
	c.PRMergedSubscriber.Start(ctx)
	c.TaskRunSubscriber.Start(ctx)
	c.RetryScheduler.Start(ctx)
}

// Stop gracefully shuts down background processing.
func (c *Components) Stop() {
	if c.webhookCancel != nil {
		c.webhookCancel()
		<-c.webhookDone
	}
	if c.managedCancel != nil {
		c.managedCancel()
		<-c.managedDone
	}
	c.Scheduler.Stop()
	c.RetryScheduler.Stop()
	c.Evaluator.Stop()
	c.WebhookSubscriber.Stop()
	c.PRMergedSubscriber.Stop()
	c.TaskRunSubscriber.Stop()
}

func (s *Service) runManagedAutomationDeliveryWorker(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.ReconcileManagedConversationDeliveries(ctx); err != nil {
				s.logger.Warn("managed automation delivery reconciliation failed", zap.Error(err))
			}
		}
	}
}

// Provide creates the full automation stack: store, service, scheduler, evaluator,
// webhook subscriber, and durable retry scheduler.
func Provide(
	writer, reader *sqlx.DB,
	eventBus bus.EventBus,
	ghSvc *github.Service,
	log *logger.Logger,
) (*Components, error) {
	store, err := NewStore(writer, reader)
	if err != nil {
		return nil, err
	}

	svc := NewService(store, eventBus, log)
	scheduler := NewCronScheduler(svc, log)
	retryScheduler := NewRetryScheduler(svc, log)

	evaluator := NewGitHubEvaluator(svc, ghSvc, log)
	webhookSubscriber := NewGitHubWebhookSubscriber(svc, eventBus, log)
	prMergedSubscriber := NewGitHubPRMergedSubscriber(svc, eventBus, log)
	taskRunSubscriber := NewTaskRunSubscriber(svc, eventBus, log)

	return &Components{
		Service: svc, Scheduler: scheduler, RetryScheduler: retryScheduler,
		Evaluator: evaluator, WebhookSubscriber: webhookSubscriber,
		PRMergedSubscriber: prMergedSubscriber, TaskRunSubscriber: taskRunSubscriber,
	}, nil
}
