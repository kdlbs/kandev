package handlers

import (
	"context"
	"fmt"
	"sort"

	terminalservice "github.com/kdlbs/kandev/apps/backend/internal/terminal/service"
)

func (h *ShellHandlers) checkShellEnvironment(ctx context.Context, taskID, envID string) error {
	if taskID != "" {
		if err := h.lifecycleMgr.CheckTaskEnvironmentAccess(ctx, taskID, envID); err != nil {
			return errShellEnvironmentNotFound
		}
	}
	if err := h.lifecycleMgr.CheckEnvironmentAccess(ctx, envID); err != nil {
		return errShellEnvironmentNotFound
	}
	return nil
}

func (h *ShellHandlers) listScopedShells(ctx context.Context, taskID, envID string, includeParked bool) ([]userShellListItem, error) {
	items := []userShellListItem{}
	runner := h.lifecycleMgr.GetInteractiveRunner()
	if h.terminalSvc == nil {
		return appendUnmanagedShells(items, runner, envID, false), nil
	}
	ordinary, remote, err := h.terminalSvc.ListInEnvironment(ctx, taskID, envID, includeParked)
	if err != nil {
		return nil, fmt.Errorf("list ordinary terminals: %w", err)
	}
	for _, it := range ordinary {
		items = append(items, userShellListItem{
			ID:             it.ID,
			Kind:           it.Kind,
			Seq:            it.Seq,
			DisplayName:    it.DisplayName,
			CustomName:     it.CustomName,
			State:          it.State,
			PTYStatus:      it.PTYStatus,
			InitialCommand: terminalservice.TerminalListInitialCommand(it.ID, it.InitialCommand),
		})
	}
	items = appendUnmanagedShells(items, runner, envID, taskID != "")
	return mergeRemoteUnmanagedShells(items, remote), nil
}

func mergeRemoteUnmanagedShells(items []userShellListItem, remote map[string]bool) []userShellListItem {
	if remote == nil {
		return items
	}
	seen := make(map[string]bool)
	for i := range items {
		seen[items[i].ID] = true
		if !terminalservice.IsManaged(items[i].ID) {
			items[i].PTYStatus = ptyStatusFromRunning(remote[items[i].ID])
		}
	}
	var missing []string
	for id := range remote {
		if !seen[id] && !terminalservice.IsManaged(id) {
			missing = append(missing, id)
		}
	}
	sort.Strings(missing)
	for _, id := range missing {
		items = append(items, userShellListItem{ID: id, Kind: kindForUnmanaged(id), PTYStatus: ptyStatusFromRunning(remote[id])})
	}
	return items
}
