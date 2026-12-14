package handlers

import (
	"context"
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/terminal/repository"
	terminalservice "github.com/kdlbs/kandev/apps/backend/internal/terminal/service"
	"go.uber.org/zap"
)

func (h *ShellHandlers) stopShellWithoutPersistedDestroy(ctx context.Context, envID, id string) error {
	var remoteStopped bool
	if h.terminalSvc != nil {
		unlock := h.terminalSvc.LockShell(envID, id)
		defer unlock()
		var err error
		remoteStopped, err = h.stopShellWithoutTaskID(ctx, envID, id)
		if err != nil {
			return fmt.Errorf("stop remote terminal: %w", err)
		}
	}
	runner := h.lifecycleMgr.GetInteractiveRunner()
	if runner == nil {
		if remoteStopped {
			return nil
		}
		return errors.New("interactive runner not available")
	}
	if err := runner.StopUserShell(ctx, envID, id); err != nil {
		h.logger.Warn("failed to stop user shell",
			zap.String("task_environment_id", envID), zap.String("terminal_id", id), zap.Error(err))
	}
	return nil
}

func (h *ShellHandlers) stopShellWithoutTaskID(ctx context.Context, envID, id string) (bool, error) {
	if !terminalservice.IsManaged(id) {
		return h.terminalSvc.StopRemoteShell(ctx, "", envID, id)
	}
	taskID, err := h.terminalSvc.OwnerForTerminal(ctx, envID, id)
	if errors.Is(err, repository.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := h.lifecycleMgr.CheckTaskEnvironmentAccess(ctx, taskID, envID); err != nil {
		return false, errShellEnvironmentNotFound
	}
	return h.terminalSvc.StopRemoteShell(ctx, taskID, envID, id)
}
