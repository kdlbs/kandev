package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/repository/sqlite"
)

type workspaceOverviewKanbanTestRepo struct {
	repository.TaskRepository
	waiting   func(context.Context, []string) (map[string]models.WorkspaceWaitingCounts, error)
	running   func(context.Context, []string) (map[string]int, error)
	overview  func(context.Context, string, string, int, time.Time) (*models.WorkspaceOverviewTasks, error)
	taskReads []string
}

func (r *workspaceOverviewKanbanTestRepo) CountWorkspaceWaitingTasks(ctx context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error) {
	return r.waiting(ctx, workspaceIDs)
}

func (r *workspaceOverviewKanbanTestRepo) CountWorkspaceRunningTasks(ctx context.Context, workspaceIDs []string) (map[string]int, error) {
	return r.running(ctx, workspaceIDs)
}

func (r *workspaceOverviewKanbanTestRepo) ListWorkspaceOverviewTasks(ctx context.Context, workspaceID, filter string, limit int, now time.Time) (*models.WorkspaceOverviewTasks, error) {
	r.taskReads = append(r.taskReads, workspaceID)
	return r.overview(ctx, workspaceID, filter, limit, now)
}

func newWorkspaceOverviewKanbanTestService(t *testing.T) (*Service, *sqlite.Repository, *workspaceOverviewKanbanTestRepo) {
	t.Helper()
	svc, _, repo := createTestService(t)
	svc.StopTaskResourceCleanupWorker()
	taskRepo := &workspaceOverviewKanbanTestRepo{
		TaskRepository: repo,
		waiting: func(context.Context, []string) (map[string]models.WorkspaceWaitingCounts, error) {
			return map[string]models.WorkspaceWaitingCounts{}, nil
		},
		running: func(context.Context, []string) (map[string]int, error) {
			return map[string]int{}, nil
		},
		overview: func(context.Context, string, string, int, time.Time) (*models.WorkspaceOverviewTasks, error) {
			return &models.WorkspaceOverviewTasks{Kind: "tasks", Tasks: []models.WorkspaceOverviewTask{}}, nil
		},
	}
	svc.tasks = taskRepo
	return svc, repo, taskRepo
}

// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1
// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6
func TestWorkspaceOverviewCountsExcludeOfficeButRunningCountsKeepIt(t *testing.T) {
	svc, repo, taskRepo := newWorkspaceOverviewKanbanTestService(t)
	setWorkspaceOverviewTestRows(svc, repo, []*models.Workspace{
		{ID: "ws-kanban", Name: "Kanban"},
		{ID: "ws-office", Name: "Office", OfficeWorkflowID: "wf-office"},
	})
	var waitingIDs []string
	taskRepo.waiting = func(_ context.Context, workspaceIDs []string) (map[string]models.WorkspaceWaitingCounts, error) {
		waitingIDs = append(waitingIDs, workspaceIDs...)
		return map[string]models.WorkspaceWaitingCounts{"ws-kanban": {Input: 2}}, nil
	}
	var runningIDs []string
	taskRepo.running = func(_ context.Context, workspaceIDs []string) (map[string]int, error) {
		runningIDs = append(runningIDs, workspaceIDs...)
		return map[string]int{"ws-kanban": 1, "ws-office": 3}, nil
	}

	overview, err := svc.GetWorkspaceOverviewCounts(context.Background())
	if err != nil {
		t.Fatalf("GetWorkspaceOverviewCounts: %v", err)
	}
	if len(overview.Workspaces) != 1 || overview.Workspaces[0].WorkspaceID != "ws-kanban" {
		t.Fatalf("overview rows = %#v, want only ws-kanban", overview.Workspaces)
	}
	if !reflect.DeepEqual(waitingIDs, []string{"ws-kanban"}) {
		t.Errorf("waiting count workspace IDs = %v, want only ws-kanban", waitingIDs)
	}

	running, err := svc.GetWorkspaceRunningTaskCounts(context.Background())
	if err != nil {
		t.Fatalf("GetWorkspaceRunningTaskCounts: %v", err)
	}
	if len(running.Workspaces) != 2 {
		t.Fatalf("running rows = %#v, want both workspace types", running.Workspaces)
	}
	if !reflect.DeepEqual(runningIDs, []string{"ws-kanban", "ws-office"}) {
		t.Errorf("running count workspace IDs = %v, want both workspace types", runningIDs)
	}
}

// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6
func TestWorkspaceOverviewTasksOnlyReadKanbanWorkspace(t *testing.T) {
	svc, repo, taskRepo := newWorkspaceOverviewKanbanTestService(t)
	for _, workspace := range []*models.Workspace{
		{ID: "ws-kanban", Name: "Kanban", OwnerID: "owner"},
		{ID: "ws-office", Name: "Office", OwnerID: "owner", OfficeWorkflowID: "wf-office"},
	} {
		if err := repo.CreateWorkspace(context.Background(), workspace); err != nil {
			t.Fatalf("create workspace %s: %v", workspace.ID, err)
		}
	}

	if _, err := svc.GetWorkspaceOverviewTasks(context.Background(), "ws-kanban", "waiting", 5); err != nil {
		t.Fatalf("Kanban workspace task read: %v", err)
	}
	if _, err := svc.GetWorkspaceOverviewTasks(context.Background(), "ws-office", "waiting", 5); !errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
		t.Fatalf("Office workspace task read error = %v, want ErrWorkspaceNotFound", err)
	}
	if !reflect.DeepEqual(taskRepo.taskReads, []string{"ws-kanban"}) {
		t.Errorf("task reads = %v, want only ws-kanban", taskRepo.taskReads)
	}
}
