package service

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/office/shared"
	runsservice "github.com/kandev/kandev/internal/runs/service"
)

// maxRecoveryPerTick caps the number of unstarted tasks recovered in one tick.
const maxRecoveryPerTick = 5

// OfficeRecoveryHandler drives Office-only unstarted-task maintenance from
// the shared cron loop. Generic queued-run dispatch remains owned by the
// runs scheduler.
type OfficeRecoveryHandler struct {
	scheduler *SchedulerIntegration
	logger    *logger.Logger
}

// NewOfficeRecoveryHandler constructs the Office maintenance handler for a
// scheduler integration.
func NewOfficeRecoveryHandler(si *SchedulerIntegration) *OfficeRecoveryHandler {
	return &OfficeRecoveryHandler{
		scheduler: si,
		logger:    si.svc.logger.WithFields(zap.String("component", "office-recovery")),
	}
}

// Name implements scheduler/cron.Handler.
func (h *OfficeRecoveryHandler) Name() string { return "office_recovery" }

// Tick implements scheduler/cron.Handler. The adoption check prevents an
// Office-enabled but Kanban-only installation from scanning task rows.
func (h *OfficeRecoveryHandler) Tick(ctx context.Context) error {
	adopted, err := h.scheduler.svc.repo.HasOfficeAdoption(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("check Office adoption: %w", err)
	}
	if !adopted {
		return nil
	}
	h.scheduler.recoverUnstartedTasks(ctx, h.logger)
	if err := h.scheduler.svc.replayChatHandoffs(ctx); err != nil && ctx.Err() == nil {
		h.logger.Error("replay private chat handoffs", zap.Error(err))
	}
	if err := h.scheduler.svc.ReplayPendingDeferredAssignments(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		h.logger.Error("recovery sweep: replay deferred assignments failed", zap.Error(err))
	}
	if err := h.scheduler.svc.ReplayPendingHandoffCompletionOutbox(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		h.logger.Error("recovery sweep: replay handoff completion outbox failed", zap.Error(err))
	}
	return nil
}

// recoverUnstartedTasks queues a task_assigned run for authoritative Office
// TODO tasks that were never picked up, guarded by the lookback window.
func (si *SchedulerIntegration) recoverUnstartedTasks(ctx context.Context, log *logger.Logger) {
	lookbackHours := si.svc.GetRecoveryLookbackHours()
	off, err := si.svc.officeOffWorkspaces(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Warn("recovery sweep: Office switch read failed", zap.Error(err))
		}
		return
	}

	tasks, err := si.svc.repo.ListUnstartedTasksOutside(ctx, off, lookbackHours, maxRecoveryPerTick)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		log.Error("recovery sweep: list unstarted tasks failed", zap.Error(err))
		return
	}

	seen := make(map[string]struct{}, maxRecoveryPerTick)
	excluded := make([]string, 0, maxRecoveryPerTick)
	recovered := 0
	for recovered < maxRecoveryPerTick {
		if len(tasks) == 0 {
			tasks, err = si.svc.repo.ListUnstartedTasksOutside(ctx, off, lookbackHours, maxRecoveryPerTick-recovered, excluded...)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				log.Error("recovery sweep: list unstarted tasks failed", zap.Error(err))
				return
			}
			if len(tasks) == 0 {
				return
			}
		}

		for _, t := range tasks {
			if _, alreadySeen := seen[t.ID]; alreadySeen {
				continue
			}
			seen[t.ID] = struct{}{}
			excluded = append(excluded, t.ID)
			// The current step and blockers must permit assignment before this
			// recovery wake is queued. See shared.IsAssignmentWakeEligible
			// for the fail-open rationale.
			if !shared.IsAssignmentWakeEligible(ctx, log, si.svc.repo, si.svc.workflowStepGetter, t.ID, "scheduler_recovery.recover_unstarted_tasks") {
				continue
			}

			log.Info("recovery sweep: re-queueing unstarted task",
				zap.String("task_id", t.ID),
				zap.String("agent_profile_id", t.AssigneeAgentProfileID))

			payload := mustJSON(map[string]string{"task_id": t.ID})
			runsservice.ReportKeylessEnqueue(RunReasonTaskAssigned, runsservice.KeylessCauseByDesign, "")
			if _, err := si.svc.QueueRun(ctx, t.AssigneeAgentProfileID,
				RunReasonTaskAssigned, payload, ""); err != nil {
				if ctx.Err() != nil {
					return
				}
				log.Error("recovery sweep: queue run failed",
					zap.String("task_id", t.ID), zap.Error(err))
			}
			recovered++
			if recovered == maxRecoveryPerTick {
				return
			}
		}
		tasks = nil
	}
}
