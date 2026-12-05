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

	for start := 0; start < len(workspaceIDs); start += workspaceOverviewCountBatchSize {
		if stop, err := workspaceOverviewReadStopped(ctx, readCtx, &overview); stop {
			return overview, err
		}

		end := start + workspaceOverviewCountBatchSize
		if end > len(workspaceIDs) {
			end = len(workspaceIDs)
		}
		counts, countErr := counter.CountWorkspaceWaitingTasks(readCtx, workspaceIDs[start:end])
		if stop, err := workspaceOverviewReadStopped(ctx, readCtx, &overview); stop {
			return overview, err
		}
		if countErr != nil {
			overview.Partial = true
			continue
		}

		fillWorkspaceOverviewBatch(&overview, workspaceIDs, start, end, counts)
	}
	return overview, nil
}

func (s *Service) workspaceOverviewWorkspaces(ctx context.Context) ([]*models.Workspace, error) {
	workspaces, err := s.workspaces.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	workspaces, err = s.filterWorkspacesForCaller(ctx, workspaces)
	if err != nil {
		return nil, err
	}
	workspaces, err = s.filterCollaborationWorkspaces(ctx, workspaces)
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

func workspaceOverviewReadStopped(ctx, readCtx context.Context, overview *WorkspaceOverviewCounts) (bool, error) {
	if err := ctx.Err(); err != nil {
		return true, err
	}
	if readCtx.Err() != nil {
		overview.Partial = true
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
