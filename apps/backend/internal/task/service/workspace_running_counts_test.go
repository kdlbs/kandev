package service

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

type workspaceRunningCountTestRepo struct {
	repository.TaskRepository
	count func(context.Context, []string) (map[string]int, error)
}

func (r *workspaceRunningCountTestRepo) CountWorkspaceRunningTasks(ctx context.Context, workspaceIDs []string) (map[string]int, error) {
	return r.count(ctx, workspaceIDs)
}

func newWorkspaceRunningCountsTestService(t *testing.T) (*Service, *sqlite.Repository, *workspaceRunningCountTestRepo) {
	t.Helper()
	svc, _, repo := createTestService(t)
	svc.StopTaskResourceCleanupWorker()
	counter := &workspaceRunningCountTestRepo{TaskRepository: repo}
	svc.tasks = counter
	return svc, repo, counter
}

func TestWorkspaceRunningCountsSortRowsAndPreserveZero(t *testing.T) {
	svc, repo, counter := newWorkspaceRunningCountsTestService(t)
	setWorkspaceOverviewTestRows(svc, repo, []*models.Workspace{
		{ID: "ws-z", Name: "Zulu"},
		{ID: "ws-b", Name: "Alpha"},
		{ID: "ws-a", Name: "Alpha"},
	})

	var gotBatches [][]string
	counter.count = func(ctx context.Context, workspaceIDs []string) (map[string]int, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("running count query has no whole-read deadline")
		}
		gotBatches = append(gotBatches, append([]string(nil), workspaceIDs...))
		return map[string]int{"ws-a": 0, "ws-z": 3}, nil
	}

	got, err := svc.GetWorkspaceRunningTaskCounts(context.Background())
	if err != nil {
		t.Fatalf("GetWorkspaceRunningTaskCounts: %v", err)
	}
	if got.Partial {
		t.Fatal("Partial = true, want false")
	}
	wantIDs := []string{"ws-a", "ws-b", "ws-z"}
	if len(got.Workspaces) != len(wantIDs) {
		t.Fatalf("got %d workspace rows, want %d", len(got.Workspaces), len(wantIDs))
	}
	for i, row := range got.Workspaces {
		if row.WorkspaceID != wantIDs[i] {
			t.Errorf("row %d workspace_id = %q, want %q", i, row.WorkspaceID, wantIDs[i])
		}
		if row.Status != workspaceOverviewStatusReady {
			t.Errorf("row %q status = %q, want ready", row.WorkspaceID, row.Status)
		}
		if row.RunningTasks == nil {
			t.Fatalf("row %q omitted a successful count", row.WorkspaceID)
		}
	}
	if count := *got.Workspaces[0].RunningTasks; count != 0 {
		t.Errorf("ws-a count = %d, want explicit zero", count)
	}
	if count := *got.Workspaces[1].RunningTasks; count != 0 {
		t.Errorf("ws-b missing map entry count = %d, want zero", count)
	}
	if count := *got.Workspaces[2].RunningTasks; count != 3 {
		t.Errorf("ws-z count = %d, want 3", count)
	}
	wantBatches := [][]string{{"ws-a", "ws-b", "ws-z"}}
	if !reflect.DeepEqual(gotBatches, wantBatches) {
		t.Errorf("count batches = %v, want %v", gotBatches, wantBatches)
	}
}

func TestWorkspaceRunningCountsKeepFailedBatchUnavailable(t *testing.T) {
	svc, repo, counter := newWorkspaceRunningCountsTestService(t)
	rows := make([]*models.Workspace, 0, workspaceOverviewCountBatchSize+1)
	for i := 0; i < workspaceOverviewCountBatchSize+1; i++ {
		id := fmt.Sprintf("ws-%03d", i)
		rows = append(rows, &models.Workspace{ID: id, Name: id})
	}
	setWorkspaceOverviewTestRows(svc, repo, rows)

	var calls int
	counter.count = func(_ context.Context, workspaceIDs []string) (map[string]int, error) {
		calls++
		if calls == 1 {
			return nil, fmt.Errorf("first batch failed")
		}
		return map[string]int{workspaceIDs[0]: 4}, nil
	}

	got, err := svc.GetWorkspaceRunningTaskCounts(context.Background())
	if err != nil {
		t.Fatalf("GetWorkspaceRunningTaskCounts: %v", err)
	}
	if !got.Partial {
		t.Fatal("Partial = false, want true after a failed batch")
	}
	if calls != 2 {
		t.Fatalf("counter calls = %d, want 2", calls)
	}
	for i := 0; i < workspaceOverviewCountBatchSize; i++ {
		if got.Workspaces[i].Status != workspaceOverviewStatusUnavailable {
			t.Fatalf("failed batch row %d status = %q, want unavailable", i, got.Workspaces[i].Status)
		}
		if got.Workspaces[i].RunningTasks != nil {
			t.Fatalf("failed batch row %d exposed a count", i)
		}
	}
	last := got.Workspaces[len(got.Workspaces)-1]
	if last.Status != workspaceOverviewStatusReady || last.RunningTasks == nil || *last.RunningTasks != 4 {
		t.Fatalf("successful batch row = %#v, want ready count 4", last)
	}
}

func TestWorkspaceRunningCountsUnavailableWithoutCounter(t *testing.T) {
	svc, repo, _ := newWorkspaceRunningCountsTestService(t)
	setWorkspaceOverviewTestRows(svc, repo, []*models.Workspace{{ID: "ws-a", Name: "Alpha"}})
	svc.tasks = &workspaceOverviewTaskRepoWithoutCounter{TaskRepository: repo}

	got, err := svc.GetWorkspaceRunningTaskCounts(context.Background())
	if err != nil {
		t.Fatalf("GetWorkspaceRunningTaskCounts: %v", err)
	}
	if !got.Partial {
		t.Fatal("Partial = false, want true without a running counter")
	}
	if len(got.Workspaces) != 1 || got.Workspaces[0].Status != workspaceOverviewStatusUnavailable {
		t.Fatalf("workspace rows = %#v, want one unavailable row", got.Workspaces)
	}
	if got.Workspaces[0].RunningTasks != nil {
		t.Fatal("unavailable row exposed a count")
	}
}
