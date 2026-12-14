package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

const (
	treeHoldReleasePolicyManual = `{"strategy":"manual"}`
	treeHoldActorSystem         = "system:office"
	treeHoldSkipAlreadyCanceled = "already_cancelled"
)

func (s *Service) PreviewTaskTree(ctx context.Context, rootTaskID string) (*models.TreePreview, error) {
	tasks, err := s.repo.PreviewSubtree(ctx, rootTaskID)
	if err != nil {
		return nil, fmt.Errorf("preview subtree: %w", err)
	}
	taskIDs := make([]string, len(tasks))
	for i, task := range tasks {
		taskIDs[i] = task.ID
	}
	count, err := s.repo.CountActiveRunsForTasks(ctx, taskIDs)
	if err != nil {
		return nil, fmt.Errorf("count active runs: %w", err)
	}
	hold, err := s.getActiveRootHold(ctx, rootTaskID)
	if err != nil {
		return nil, err
	}
	return &models.TreePreview{
		TaskCount:      len(tasks),
		Tasks:          tasks,
		ActiveRunCount: count,
		ActiveHold:     hold,
	}, nil
}

func (s *Service) PauseTaskTree(ctx context.Context, rootTaskID string) (*models.TreeHold, error) {
	hold, members, err := s.buildTreeHold(ctx, rootTaskID, models.TreeHoldModePause)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateTreeHold(ctx, hold); err != nil {
		return nil, fmt.Errorf("create pause hold: %w", err)
	}
	if err := s.repo.CreateTreeHoldMembers(ctx, hold.ID, members); err != nil {
		return nil, fmt.Errorf("create pause members: %w", err)
	}
	s.cancelTaskExecutions(ctx, members, "tree_paused")
	cancelled, err := s.repo.CancelRunsForTasks(ctx, memberTaskIDs(members), "tree_paused")
	if err != nil {
		s.logger.Warn("cancel runs for paused tree failed", zap.Error(err))
	}
	s.recordTerminalShapesForCancelledRuns(ctx, cancelled)
	s.publishTreeHoldEvent(ctx, events.OfficeTaskTreeHoldCreated, hold)
	return hold, nil
}

func (s *Service) ResumeTaskTree(ctx context.Context, rootTaskID, releasedBy string) (*models.TreeHold, error) {
	hold, err := s.repo.GetActiveHold(ctx, rootTaskID, models.TreeHoldModePause)
	if err != nil {
		return nil, fmt.Errorf("find pause hold: %w", err)
	}
	if hold == nil {
		return nil, fmt.Errorf("active pause hold not found")
	}
	if releasedBy == "" {
		releasedBy = treeHoldActorSystem
	}
	if err := s.repo.ReleaseHold(ctx, hold.ID, releasedBy, "resumed"); err != nil {
		return nil, fmt.Errorf("release pause hold: %w", err)
	}
	s.publishTreeHoldEvent(ctx, events.OfficeTaskTreeHoldReleased, hold)
	return hold, nil
}

func (s *Service) CancelTaskTree(ctx context.Context, rootTaskID, cancelledBy string) (*models.TreeHold, error) {
	hold, members, err := s.buildTreeHold(ctx, rootTaskID, models.TreeHoldModeCancel)
	if err != nil {
		return nil, err
	}
	if s.taskStateBatchWriter == nil {
		return nil, fmt.Errorf("task state batch writer is not configured")
	}
	if s.taskStateChangeEvents == nil {
		return nil, fmt.Errorf("task state change publisher is not configured")
	}
	s.markAlreadyCancelled(members)
	s.cancelTaskExecutions(ctx, members, "tree_cancelled")
	if err := s.repo.CreateTreeHold(ctx, hold); err != nil {
		return nil, fmt.Errorf("create cancel hold: %w", err)
	}
	if err := s.repo.CreateTreeHoldMembers(ctx, hold.ID, members); err != nil {
		return nil, fmt.Errorf("create cancel members: %w", err)
	}
	changes, err := s.taskStateBatchWriter.CommitTaskStateBatch(ctx, taskmodels.TaskStateBatchWrite{
		TaskIDs:                restorableTaskIDs(members),
		State:                  v1.TaskStateCancelled,
		ReleaseCheckoutTaskIDs: memberTaskIDs(members),
	})
	if err != nil {
		return nil, fmt.Errorf("cancel tasks: %w", err)
	}
	cancelled, err := s.repo.CancelRunsForTasks(ctx, memberTaskIDs(members), "tree_cancelled")
	if err != nil {
		s.logger.Warn("cancel runs for cancelled tree failed", zap.Error(err))
	}
	s.recordTerminalShapesForCancelledRuns(ctx, cancelled)
	_ = cancelledBy
	for _, change := range changes {
		s.taskStateChangeEvents.PublishCommittedTaskStateChange(ctx, change, false)
	}
	s.publishTreeHoldEvent(ctx, events.OfficeTaskTreeHoldCreated, hold)
	return hold, nil
}

func (s *Service) RestoreTaskTree(ctx context.Context, rootTaskID, restoredBy string) (*models.TreeHold, error) {
	hold, err := s.repo.GetActiveHold(ctx, rootTaskID, models.TreeHoldModeCancel)
	if err != nil {
		return nil, fmt.Errorf("find cancel hold: %w", err)
	}
	if hold == nil {
		return nil, fmt.Errorf("active cancel hold not found")
	}
	if s.taskStateWriter == nil {
		return nil, fmt.Errorf("task state writer is not configured")
	}
	if s.taskStateChangeEvents == nil {
		return nil, fmt.Errorf("task state change publisher is not configured")
	}
	members, err := s.repo.ListHoldMembers(ctx, hold.ID)
	if err != nil {
		return nil, fmt.Errorf("list cancel members: %w", err)
	}
	for _, member := range members {
		if member.SkipReason == treeHoldSkipAlreadyCanceled {
			continue
		}
		expectedState := v1.TaskStateCancelled
		change, err := s.taskStateWriter.CommitTaskState(ctx, member.TaskID, taskmodels.TaskStateWrite{
			State:                   v1.TaskState(member.TaskStatus),
			ExpectedState:           &expectedState,
			AcceptIfAlreadyAtTarget: true,
		})
		if err != nil {
			return nil, fmt.Errorf("restore task %s: %w", member.TaskID, err)
		}
		if !change.Matched {
			s.logger.Warn("tree restore skipped a task changed since cancellation",
				zap.String("hold_id", hold.ID),
				zap.String("task_id", member.TaskID),
				zap.String("saved_state", member.TaskStatus))
			continue
		}
		if change.Changed {
			s.taskStateChangeEvents.PublishCommittedTaskStateChange(ctx, change, false)
		}
	}
	if restoredBy == "" {
		restoredBy = treeHoldActorSystem
	}
	if err := s.repo.ReleaseHold(ctx, hold.ID, restoredBy, "restored"); err != nil {
		return nil, fmt.Errorf("release cancel hold: %w", err)
	}
	s.publishTreeHoldEvent(ctx, events.OfficeTaskTreeHoldReleased, hold)
	return hold, nil
}

func (s *Service) GetSubtreeCostSummary(
	ctx context.Context,
	rootTaskID string,
) (*models.SubtreeCostSummary, error) {
	return s.repo.GetSubtreeCostSummary(ctx, rootTaskID)
}

func (s *Service) buildTreeHold(
	ctx context.Context,
	rootTaskID, mode string,
) (*models.TreeHold, []models.TreeHoldMember, error) {
	subtree, err := s.repo.FindSubtree(ctx, rootTaskID)
	if err != nil {
		return nil, nil, fmt.Errorf("find subtree: %w", err)
	}
	if len(subtree) == 0 {
		return nil, nil, fmt.Errorf("task not found: %s", rootTaskID)
	}
	rootFields, err := s.repo.GetTaskExecutionFields(ctx, rootTaskID)
	if err != nil {
		return nil, nil, err
	}
	hold := &models.TreeHold{
		ID:            uuid.New().String(),
		WorkspaceID:   rootFields.WorkspaceID,
		RootTaskID:    rootTaskID,
		Mode:          mode,
		ReleasePolicy: treeHoldReleasePolicyManual,
	}
	members := make([]models.TreeHoldMember, len(subtree))
	for i, item := range subtree {
		fields, err := s.repo.GetTaskExecutionFields(ctx, item.TaskID)
		if err != nil {
			return nil, nil, err
		}
		members[i] = models.TreeHoldMember{
			HoldID:     hold.ID,
			TaskID:     item.TaskID,
			Depth:      item.Depth,
			TaskStatus: fields.State,
		}
	}
	return hold, members, nil
}

func (s *Service) getActiveRootHold(ctx context.Context, rootTaskID string) (*models.TreeHold, error) {
	if hold, err := s.repo.GetActiveHold(ctx, rootTaskID, models.TreeHoldModeCancel); err != nil || hold != nil {
		return hold, err
	}
	return s.repo.GetActiveHold(ctx, rootTaskID, models.TreeHoldModePause)
}

func (s *Service) markAlreadyCancelled(members []models.TreeHoldMember) {
	for i := range members {
		if members[i].TaskStatus == "CANCELLED" {
			members[i].SkipReason = treeHoldSkipAlreadyCanceled
		}
	}
}

func (s *Service) cancelTaskExecutions(ctx context.Context, members []models.TreeHoldMember, reason string) {
	if s.taskCanceller == nil {
		return
	}
	for _, member := range members {
		if err := s.taskCanceller.CancelTaskExecution(ctx, member.TaskID, reason, true); err != nil {
			s.logger.Warn("tree control task cancellation failed",
				zap.String("task_id", member.TaskID),
				zap.String("reason", reason),
				zap.Error(err))
		}
	}
}

func (s *Service) publishTreeHoldEvent(ctx context.Context, subject string, hold *models.TreeHold) {
	if s.eb == nil || hold == nil {
		return
	}
	event := bus.NewEvent(subject, "office", hold)
	if err := s.eb.Publish(ctx, subject, event); err != nil {
		s.logger.Warn("publish tree hold event failed",
			zap.String("subject", subject),
			zap.Error(err))
	}
}

func memberTaskIDs(members []models.TreeHoldMember) []string {
	ids := make([]string, len(members))
	for i, member := range members {
		ids[i] = member.TaskID
	}
	return ids
}

func restorableTaskIDs(members []models.TreeHoldMember) []string {
	ids := make([]string, 0, len(members))
	for _, member := range members {
		if member.SkipReason != treeHoldSkipAlreadyCanceled {
			ids = append(ids, member.TaskID)
		}
	}
	return ids
}
