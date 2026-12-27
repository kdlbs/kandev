package service

import (
	"context"
	"sort"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

const (
	workspaceOverviewCountBatchSize    = 400
	workspaceOverviewReadTimeout       = 10 * time.Second
	workspaceOverviewStatusReady       = "ready"
	workspaceOverviewStatusUnavailable = "unavailable"
)

type workspaceOverviewWaitingCounter interface {
	CountWorkspaceWaitingTasks(ctx context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error)
}

type workspaceRunningTaskCounter interface {
	CountWorkspaceRunningTasks(ctx context.Context, workspaceIDs []string) (map[string]int, error)
}

// WorkspaceOverviewCounts contains task-owned workspace counts for one refresh.
type WorkspaceOverviewCounts struct {
	Workspaces []WorkspaceOverviewCount `json:"workspaces"`
	Partial    bool                     `json:"partial"`
}

// WorkspaceOverviewCount is one workspace's recorded waiting counts.
type WorkspaceOverviewCount struct {
	WorkspaceID       string `json:"workspace_id"`
	Name              string `json:"name"`
	Status            string `json:"status"`
	WaitingInputTasks *int   `json:"waiting_input_tasks,omitempty"`
	WIPWaitingTasks   *int   `json:"wip_waiting_tasks,omitempty"`
}

// WorkspaceRunningTaskCounts contains task-owned running counts for one refresh.
type WorkspaceRunningTaskCounts struct {
	Workspaces []WorkspaceRunningTaskCount `json:"workspaces"`
	Partial    bool                        `json:"partial"`
}

// WorkspaceRunningTaskCount is one workspace's recorded running-task count.
type WorkspaceRunningTaskCount struct {
	WorkspaceID  string `json:"workspace_id"`
	Status       string `json:"status"`
	RunningTasks *int   `json:"running_tasks,omitempty"`
}

// GetWorkspaceOverviewCounts returns task waiting counts for every workspace
// visible to the caller. The query is bounded across the complete read and
// failed groups remain unavailable while other groups keep their results.
func (s *Service) GetWorkspaceOverviewCounts(ctx context.Context) (WorkspaceOverviewCounts, error) {
	readCtx, cancel := context.WithTimeout(ctx, workspaceOverviewReadTimeout)
	defer cancel()

	workspaces, err := s.workspaceOverviewWorkspaces(readCtx)
	if err != nil {
		return WorkspaceOverviewCounts{}, err
	}
	workspaces = workspaceOverviewKanbanWorkspaces(workspaces)
	overview, workspaceIDs := workspaceOverviewRows(workspaces)
	if len(workspaceIDs) == 0 {
		return overview, nil
	}

	counter, ok := s.tasks.(workspaceOverviewWaitingCounter)
	if !ok {
		s.logger.Warn("workspace overview task counter is unavailable")
		overview.Partial = true
		return overview, nil
	}

	err = readWorkspaceCountBatches(ctx, readCtx, workspaceIDs, &overview.Partial,
		counter.CountWorkspaceWaitingTasks,
		func(start, end int, counts map[string]models.WorkspaceWaitingCounts) {
			fillWorkspaceOverviewBatch(&overview, workspaceIDs, start, end, counts)
		})
	return overview, err
}

// GetWorkspaceRunningTaskCounts returns the number of visible tasks with a
// running session in every workspace visible to the caller. Failed groups stay
// unavailable while successful groups keep their counts.
func (s *Service) GetWorkspaceRunningTaskCounts(ctx context.Context) (WorkspaceRunningTaskCounts, error) {
	readCtx, cancel := context.WithTimeout(ctx, workspaceOverviewReadTimeout)
	defer cancel()

	workspaces, err := s.workspaceOverviewWorkspaces(readCtx)
	if err != nil {
		return WorkspaceRunningTaskCounts{}, err
	}
	overview, workspaceIDs := workspaceRunningTaskRows(workspaces)
	if len(workspaceIDs) == 0 {
		return overview, nil
	}

	counter, ok := s.tasks.(workspaceRunningTaskCounter)
	if !ok {
		s.logger.Warn("workspace running task counter is unavailable")
		overview.Partial = true
		return overview, nil
	}

	err = readWorkspaceCountBatches(ctx, readCtx, workspaceIDs, &overview.Partial,
		counter.CountWorkspaceRunningTasks,
		func(start, end int, counts map[string]int) {
			fillWorkspaceRunningTaskBatch(&overview, workspaceIDs, start, end, counts)
		})
	return overview, err
}

func (s *Service) workspaceOverviewWorkspaces(ctx context.Context) ([]*models.Workspace, error) {
	workspaces, err := s.ListWorkspacesWithAccessErrors(ctx)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	visible := make([]*models.Workspace, 0, len(workspaces))
	for _, workspace := range workspaces {
		if workspace != nil {
			visible = append(visible, workspace)
		}
	}
	sort.Slice(visible, func(i, j int) bool {
		if visible[i].Name != visible[j].Name {
			return visible[i].Name < visible[j].Name
		}
		return visible[i].ID < visible[j].ID
	})
	return visible, nil
}

// workspaceOverviewKanbanWorkspaces keeps the canonical workspace type local to
// the Kanban overview: an empty office_workflow_id is the legacy Kanban default,
// while a bound Office workflow identifies an Office workspace.
func workspaceOverviewKanbanWorkspaces(workspaces []*models.Workspace) []*models.Workspace {
	kanban := make([]*models.Workspace, 0, len(workspaces))
	for _, workspace := range workspaces {
		if workspace != nil && workspace.OfficeWorkflowID == "" {
			kanban = append(kanban, workspace)
		}
	}
	return kanban
}

func workspaceOverviewRows(workspaces []*models.Workspace) (WorkspaceOverviewCounts, []string) {
	rows := make([]WorkspaceOverviewCount, 0, len(workspaces))
	workspaceIDs := make([]string, 0, len(workspaces))
	for _, workspace := range workspaces {
		rows = append(rows, WorkspaceOverviewCount{
			WorkspaceID: workspace.ID,
			Name:        workspace.Name,
			Status:      workspaceOverviewStatusUnavailable,
		})
		workspaceIDs = append(workspaceIDs, workspace.ID)
	}
	return WorkspaceOverviewCounts{Workspaces: rows}, workspaceIDs
}

func workspaceRunningTaskRows(workspaces []*models.Workspace) (WorkspaceRunningTaskCounts, []string) {
	rows := make([]WorkspaceRunningTaskCount, 0, len(workspaces))
	workspaceIDs := make([]string, 0, len(workspaces))
	for _, workspace := range workspaces {
		rows = append(rows, WorkspaceRunningTaskCount{
			WorkspaceID: workspace.ID,
			Status:      workspaceOverviewStatusUnavailable,
		})
		workspaceIDs = append(workspaceIDs, workspace.ID)
	}
	return WorkspaceRunningTaskCounts{Workspaces: rows}, workspaceIDs
}

// readWorkspaceCountBatches reads workspace counts in bounded sequential
// batches under one whole-read deadline. A failed batch marks the snapshot
// partial and keeps its rows unavailable without discarding successful groups.
func readWorkspaceCountBatches[T any](
	ctx, readCtx context.Context,
	workspaceIDs []string,
	partial *bool,
	read func(context.Context, []string) (map[string]T, error),
	onBatch func(start, end int, counts map[string]T),
) error {
	for start := 0; start < len(workspaceIDs); start += workspaceOverviewCountBatchSize {
		if stop, err := workspaceCountsReadStopped(ctx, readCtx, partial); stop {
			return err
		}

		end := start + workspaceOverviewCountBatchSize
		if end > len(workspaceIDs) {
			end = len(workspaceIDs)
		}
		counts, countErr := read(readCtx, workspaceIDs[start:end])
		if stop, err := workspaceCountsReadStopped(ctx, readCtx, partial); stop {
			return err
		}
		if countErr != nil {
			*partial = true
			continue
		}
		onBatch(start, end, counts)
	}
	return nil
}

func workspaceCountsReadStopped(ctx, readCtx context.Context, partial *bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return true, err
	}
	if readCtx.Err() != nil {
		*partial = true
		return true, nil
	}
	return false, nil
}

func fillWorkspaceOverviewBatch(
	overview *WorkspaceOverviewCounts,
	workspaceIDs []string,
	start, end int,
	counts map[string]models.WorkspaceWaitingCounts,
) {
	for i := start; i < end; i++ {
		count := counts[workspaceIDs[i]]
		overview.Workspaces[i].Status = workspaceOverviewStatusReady
		overview.Workspaces[i].WaitingInputTasks = &count.Input
		overview.Workspaces[i].WIPWaitingTasks = &count.WIP
	}
}

func fillWorkspaceRunningTaskBatch(
	overview *WorkspaceRunningTaskCounts,
	workspaceIDs []string,
	start, end int,
	counts map[string]int,
) {
	for i := start; i < end; i++ {
		count := counts[workspaceIDs[i]]
		overview.Workspaces[i].Status = workspaceOverviewStatusReady
		overview.Workspaces[i].RunningTasks = &count
	}
}
