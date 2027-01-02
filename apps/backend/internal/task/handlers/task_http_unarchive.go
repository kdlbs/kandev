package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/archivecascade"
	"github.com/kandev/kandev/internal/task/service"
	"go.uber.org/zap"
)

type unarchiveReadback struct {
	activeTaskIDs   []string
	requestedFound  bool
	requestedActive bool
}

const (
	unarchiveReadbackMaxAttempts = 3
	unarchiveReadbackRetryDelay  = 200 * time.Millisecond
)

func (h *TaskHandlers) httpUnarchiveTask(c *gin.Context) {
	if h.handoffSvc == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "unarchive requires office task-handoffs to be configured"})
		return
	}
	taskID := c.Param("id")
	unarchiveCtx, cancelUnarchive := archivecascade.ContinuationContext(c.Request.Context())
	defer cancelUnarchive()
	h.setUnarchiveResponseDeadline(c, unarchiveCtx)
	outcome, err := h.handoffSvc.UnarchiveTaskTree(unarchiveCtx, taskID)
	recoveryCtx, cancelRecovery := context.WithTimeout(
		context.WithoutCancel(c.Request.Context()), h.detachedRecoveryTimeout(),
	)
	defer cancelRecovery()
	readback, readErr := h.readUnarchiveStateWithRetry(recoveryCtx, taskID, outcome)
	var recovery []service.BranchRecovery
	var workspaceRecovery []storageworkspaces.WorkspaceRecovery
	recoveryIncomplete := false
	if readErr == nil && (err == nil || isCascadePostCommitError(err)) {
		recovery, workspaceRecovery, recoveryIncomplete = h.recoverUnarchivedTasks(
			recoveryCtx, readback.activeTaskIDs,
		)
	}

	if h.respondAlreadyActiveUnarchive(
		c, taskID, outcome, readback, readErr, err, recovery, workspaceRecovery, recoveryIncomplete,
	) {
		return
	}
	if h.respondCleanupRunningUnarchive(
		c, taskID, outcome, readback, readErr, err, recovery, workspaceRecovery, recoveryIncomplete,
	) {
		return
	}
	if err != nil && !isCascadePostCommitError(err) {
		handleNotFound(c, h.logger, err, "task not unarchived")
		return
	}
	postCommitError := err != nil
	if postCommitError {
		h.logger.Warn("task unarchive committed with post-commit errors",
			zap.String("task_id", taskID), zap.Error(err))
	}
	if readErr != nil || !readback.requestedFound || !readback.requestedActive {
		h.writeUnarchiveNotRestored(
			c, taskID, outcome, readback.activeTaskIDs, recovery, workspaceRecovery,
		)
		return
	}
	h.writeUnarchiveResult(
		c, outcome, readback.activeTaskIDs, false, postCommitError || recoveryIncomplete,
		recovery, workspaceRecovery,
	)
}

func (h *TaskHandlers) respondAlreadyActiveUnarchive(
	c *gin.Context,
	taskID string,
	outcome *service.CascadeOutcome,
	readback unarchiveReadback,
	readErr, unarchiveErr error,
	recovery []service.BranchRecovery,
	workspaceRecovery []storageworkspaces.WorkspaceRecovery,
	recoveryIncomplete bool,
) bool {
	if !errors.Is(unarchiveErr, service.ErrTaskNotArchived) {
		return false
	}
	if readErr == nil && readback.requestedFound && readback.requestedActive {
		h.writeUnarchiveResult(
			c, outcome, []string{}, true, recoveryIncomplete, recovery, workspaceRecovery,
		)
		return true
	}
	if readErr == nil && !readback.requestedFound {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not unarchived"})
		return true
	}
	h.writeUnarchiveNotRestored(c, taskID, outcome, readback.activeTaskIDs, recovery, workspaceRecovery)
	return true
}

func (h *TaskHandlers) respondCleanupRunningUnarchive(
	c *gin.Context,
	taskID string,
	outcome *service.CascadeOutcome,
	readback unarchiveReadback,
	readErr, unarchiveErr error,
	recovery []service.BranchRecovery,
	workspaceRecovery []storageworkspaces.WorkspaceRecovery,
	recoveryIncomplete bool,
) bool {
	if !errors.Is(unarchiveErr, service.ErrArchiveCleanupStillRunning) {
		return false
	}
	if readErr != nil {
		h.writeUnarchiveNotRestored(c, taskID, outcome, nil, nil, nil)
		return true
	}
	if readback.requestedActive {
		h.writeUnarchiveResult(
			c, outcome, readback.activeTaskIDs, true, recoveryIncomplete, recovery, workspaceRecovery,
		)
		return true
	}
	if !readback.requestedFound {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not unarchived"})
		return true
	}
	c.JSON(http.StatusConflict, gin.H{errorDetailKeyErrorCode: "archive_cleanup_in_progress"})
	return true
}

func (h *TaskHandlers) setUnarchiveResponseDeadline(c *gin.Context, ctx context.Context) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return
	}
	deadline = deadline.Add(h.detachedRecoveryTimeout() + archiveResponseWriteGrace)
	if err := http.NewResponseController(c.Writer).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.logger.Warn("failed to set unarchive response write deadline", zap.Error(err))
	}
}

func (h *TaskHandlers) readUnarchiveStateWithRetry(
	ctx context.Context,
	taskID string,
	outcome *service.CascadeOutcome,
) (unarchiveReadback, error) {
	var readback unarchiveReadback
	var err error
	for attempt := 0; attempt < unarchiveReadbackMaxAttempts; attempt++ {
		readback, err = h.readUnarchiveState(ctx, taskID, outcome)
		if err == nil || attempt == unarchiveReadbackMaxAttempts-1 {
			return readback, err
		}
		timer := time.NewTimer(unarchiveReadbackRetryDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return readback, err
		case <-timer.C:
		}
	}
	return readback, err
}

func (h *TaskHandlers) readUnarchiveState(
	ctx context.Context,
	taskID string,
	outcome *service.CascadeOutcome,
) (unarchiveReadback, error) {
	if h.service == nil {
		return unarchiveReadback{}, errors.New("task service is unavailable for unarchive readback")
	}
	ids := []string{taskID}
	seen := map[string]struct{}{taskID: {}}
	if outcome != nil {
		for _, id := range outcome.ArchivedTaskIDs {
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	tasks, err := h.service.GetTasksByIDs(ctx, ids)
	if err != nil {
		return unarchiveReadback{}, err
	}
	activeByID := make(map[string]bool, len(tasks))
	foundByID := make(map[string]struct{}, len(tasks))
	for _, task := range tasks {
		if task == nil {
			continue
		}
		foundByID[task.ID] = struct{}{}
		activeByID[task.ID] = task.ArchivedAt == nil
	}
	readback := unarchiveReadback{activeTaskIDs: make([]string, 0)}
	_, readback.requestedFound = foundByID[taskID]
	readback.requestedActive = readback.requestedFound && activeByID[taskID]
	if outcome == nil {
		if readback.requestedActive {
			readback.activeTaskIDs = append(readback.activeTaskIDs, taskID)
		}
		return readback, nil
	}
	readback.activeTaskIDs = activeUnarchiveTaskIDs(
		outcome.ArchivedTaskIDs, taskID, foundByID, activeByID, readback.requestedActive,
	)
	return readback, nil
}

func activeUnarchiveTaskIDs(
	ids []string,
	taskID string,
	foundByID map[string]struct{},
	activeByID map[string]bool,
	requestedActive bool,
) []string {
	activeTaskIDs := make([]string, 0, len(ids))
	requestedIncluded := false
	for _, id := range ids {
		if _, found := foundByID[id]; !found || !activeByID[id] {
			continue
		}
		activeTaskIDs = append(activeTaskIDs, id)
		if id == taskID {
			requestedIncluded = true
		}
	}
	if requestedActive && !requestedIncluded {
		activeTaskIDs = append(activeTaskIDs, taskID)
	}
	return activeTaskIDs
}

func (h *TaskHandlers) recoverUnarchivedTasks(
	ctx context.Context,
	taskIDs []string,
) ([]service.BranchRecovery, []storageworkspaces.WorkspaceRecovery, bool) {
	recovery := make([]service.BranchRecovery, 0)
	workspaceRecovery := make([]storageworkspaces.WorkspaceRecovery, 0, len(taskIDs))
	incomplete := false
	for _, id := range taskIDs {
		branches, err := h.service.RecoverTaskBranches(ctx, id)
		if err != nil {
			incomplete = true
			h.logger.Warn("task unarchive branch recovery was incomplete",
				zap.String("task_id", id), zap.Error(err))
		} else {
			recovery = append(recovery, branches...)
		}
		if h.workspaceRestorer != nil {
			workspaceRecovery = append(workspaceRecovery, h.workspaceRestorer.RestoreTask(ctx, id))
		}
	}
	return recovery, workspaceRecovery, incomplete
}

func (h *TaskHandlers) writeUnarchiveResult(
	c *gin.Context,
	outcome *service.CascadeOutcome,
	activeTaskIDs []string,
	alreadyActive, followUpIncomplete bool,
	recovery []service.BranchRecovery,
	workspaceRecovery []storageworkspaces.WorkspaceRecovery,
) {
	result := unarchiveOutcomeOrEmpty(outcome)
	if activeTaskIDs == nil {
		activeTaskIDs = []string{}
	}
	if result.SkippedTaskIDs == nil {
		result.SkippedTaskIDs = []string{}
	}
	if result.ReleasedGroupIDs == nil {
		result.ReleasedGroupIDs = []string{}
	}
	if recovery == nil {
		recovery = []service.BranchRecovery{}
	}
	if workspaceRecovery == nil {
		workspaceRecovery = []storageworkspaces.WorkspaceRecovery{}
	}
	body := gin.H{
		responseKeySuccess:   true,
		"cascade_id":         result.CascadeID,
		"unarchived_ids":     activeTaskIDs,
		"skipped_ids":        result.SkippedTaskIDs,
		"affected_group_ids": result.ReleasedGroupIDs,
		"workspace_recovery": workspaceRecovery,
		"recovery":           recovery,
	}
	if alreadyActive {
		body["already_active"] = true
	}
	if followUpIncomplete {
		body["follow_up_incomplete"] = true
	}
	c.JSON(http.StatusOK, body)
}

func (h *TaskHandlers) writeUnarchiveNotRestored(
	c *gin.Context,
	taskID string,
	outcome *service.CascadeOutcome,
	activeTaskIDs []string,
	recovery []service.BranchRecovery,
	workspaceRecovery []storageworkspaces.WorkspaceRecovery,
) {
	result := unarchiveOutcomeOrEmpty(outcome)
	if activeTaskIDs == nil {
		activeTaskIDs = []string{}
	}
	if result.SkippedTaskIDs == nil {
		result.SkippedTaskIDs = []string{}
	}
	if result.ReleasedGroupIDs == nil {
		result.ReleasedGroupIDs = []string{}
	}
	if recovery == nil {
		recovery = []service.BranchRecovery{}
	}
	if workspaceRecovery == nil {
		workspaceRecovery = []storageworkspaces.WorkspaceRecovery{}
	}
	c.JSON(http.StatusServiceUnavailable, gin.H{
		responseKeySuccess:      false,
		errorDetailKeyErrorCode: "unarchive_not_restored",
		"task_id":               taskID,
		"cascade_id":            result.CascadeID,
		"unarchived_ids":        activeTaskIDs,
		"skipped_ids":           result.SkippedTaskIDs,
		"affected_group_ids":    result.ReleasedGroupIDs,
		"workspace_recovery":    workspaceRecovery,
		"recovery":              recovery,
	})
}

func unarchiveOutcomeOrEmpty(outcome *service.CascadeOutcome) *service.CascadeOutcome {
	if outcome != nil {
		return outcome
	}
	return &service.CascadeOutcome{
		ArchivedTaskIDs:  []string{},
		SkippedTaskIDs:   []string{},
		ReleasedGroupIDs: []string{},
	}
}
