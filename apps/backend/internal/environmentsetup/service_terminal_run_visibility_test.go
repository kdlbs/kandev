package environmentsetup

import (
	"context"
	"errors"
	"testing"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type terminalVisibilityTasks struct {
	*snapshotTestTasks
	task    *taskmodels.Task
	taskErr error
}

func (t *terminalVisibilityTasks) GetTask(context.Context, string) (*taskmodels.Task, error) {
	return t.task, t.taskErr
}

func TestEnvironmentSetupSnapshotTerminalRunRequiresWorkspaceRead(t *testing.T) {
	for _, run := range []*taskmodels.EnvironmentSetupRun{
		{ID: "failed-run", WorkspaceID: "ws-1", TaskID: "task-1", Status: taskmodels.EnvironmentSetupRunFailed},
		{ID: "cleanup-run", WorkspaceID: "ws-1", TaskID: "task-1", Status: taskmodels.EnvironmentSetupRunFinished, CleanupError: "release failed"},
	} {
		t.Run(run.ID, func(t *testing.T) {
			store := &snapshotTestStore{stubStore: &stubStore{latestRun: run}}
			tasks := &terminalVisibilityTasks{
				snapshotTestTasks: &snapshotTestTasks{
					stubTasks: &stubTasks{
						profile:      &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
						executor:     &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
						authorizeErr: errors.New("workspace forbidden"),
					},
				},
				task: &taskmodels.Task{ID: run.TaskID, WorkspaceID: run.WorkspaceID},
			}
			svc := newSetupTestService(store, tasks, Dependencies{})
			snapshot, err := svc.GetSnapshot(context.Background(), "profile-1")
			if err != nil {
				t.Fatalf("GetSnapshot: %v", err)
			}
			if snapshot.LatestRun != nil {
				t.Fatalf("latest run = %+v, want hidden without workspace read", snapshot.LatestRun)
			}
		})
	}
}

func TestEnvironmentSetupSnapshotTerminalRunAfterTaskDeletion(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "deleted-task-run", WorkspaceID: "ws-1", TaskID: "task-deleted",
		Status: taskmodels.EnvironmentSetupRunFailed, LaunchError: "launcher failed",
	}
	store := &snapshotTestStore{stubStore: &stubStore{latestRun: run}}
	tasks := &terminalVisibilityTasks{
		snapshotTestTasks: &snapshotTestTasks{stubTasks: &stubTasks{
			profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
			executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
		}},
		taskErr: repoerrors.ErrTaskNotFound,
	}
	svc := newSetupTestService(store, tasks, Dependencies{})

	snapshot, err := svc.GetSnapshot(context.Background(), "profile-1")
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}
	if snapshot.LatestRun == nil || snapshot.LatestRun.ID != run.ID {
		t.Fatalf("latest run = %+v, want task-independent run details", snapshot.LatestRun)
	}
	if snapshot.LatestRun.TaskID != "" {
		t.Fatalf("latest run task = %q, want no reference to a deleted task", snapshot.LatestRun.TaskID)
	}
}

func TestEnvironmentSetupSnapshotTerminalRunKeepsRepositoryFiltering(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "hidden-repository-run", WorkspaceID: "ws-1", TaskID: "task-1",
		Status: taskmodels.EnvironmentSetupRunFinished, CleanupError: "release failed",
	}
	store := &snapshotTestStore{stubStore: &stubStore{latestRun: run}}
	tasks := &terminalVisibilityTasks{
		snapshotTestTasks: &snapshotTestTasks{
			stubTasks: &stubTasks{
				profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
				executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
			},
			denied: map[string]bool{"repo-hidden": true},
		},
		task: &taskmodels.Task{ID: "task-1", WorkspaceID: "ws-1", Repositories: []*taskmodels.TaskRepository{{RepositoryID: "repo-hidden"}}},
	}
	svc := newSetupTestService(store, tasks, Dependencies{})

	snapshot, err := svc.GetSnapshot(context.Background(), "profile-1")
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}
	if snapshot.LatestRun != nil {
		t.Fatalf("latest run = %+v, want hidden when repository is inaccessible", snapshot.LatestRun)
	}
}
