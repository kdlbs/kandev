package environmentsetup

import (
	"context"
	"errors"
	"testing"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func newSetupTasksService(store *stubStore, tasks *snapshotTestTasks) *Service {
	return newSetupTestService(&snapshotTestStore{stubStore: store}, &terminalVisibilityTasks{
		snapshotTestTasks: tasks,
		task: &taskmodels.Task{
			ID: "task-1", WorkspaceID: "ws-1", Title: "Environment setup: sprites", Repositories: tasks.repos,
		},
	}, Dependencies{})
}

func TestListSetupTasksReportsStage(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-1", ExecutorProfileID: "profile-1", WorkspaceID: "ws-1", TaskID: "task-1",
		Status: taskmodels.EnvironmentSetupRunActive,
	}
	for name, test := range map[string]struct {
		open        *taskmodels.EnvironmentSetupRevision
		stage       SetupTaskStage
		checkFailed bool
	}{
		"no proposal":       {stage: SetupTaskStageAgent},
		"unrelated":         {open: &taskmodels.EnvironmentSetupRevision{RunID: "other", Status: taskmodels.EnvironmentSetupRevisionProposed}, stage: SetupTaskStageAgent},
		"waiting on review": {open: &taskmodels.EnvironmentSetupRevision{RunID: "run-1", Status: taskmodels.EnvironmentSetupRevisionProposed}, stage: SetupTaskStageReview},
		"checking":          {open: &taskmodels.EnvironmentSetupRevision{RunID: "run-1", Status: taskmodels.EnvironmentSetupRevisionChecking}, stage: SetupTaskStageCheck},
		"check failed":      {open: &taskmodels.EnvironmentSetupRevision{RunID: "run-1", Status: taskmodels.EnvironmentSetupRevisionFailed}, stage: SetupTaskStageCheck, checkFailed: true},
	} {
		t.Run(name, func(t *testing.T) {
			svc := newSetupTasksService(
				&stubStore{activeRuns: []*taskmodels.EnvironmentSetupRun{run}, openRevision: test.open},
				&snapshotTestTasks{stubTasks: &stubTasks{}},
			)
			tasks, err := svc.ListSetupTasks(context.Background(), "ws-1")
			if err != nil {
				t.Fatalf("ListSetupTasks: %v", err)
			}
			want := SetupTaskView{
				TaskID: "task-1", ExecutorProfileID: "profile-1", Title: "Environment setup: sprites",
				Stage: test.stage, CheckFailed: test.checkFailed,
			}
			if len(tasks) != 1 || tasks[0] != want {
				t.Fatalf("setup tasks = %+v, want [%+v]", tasks, want)
			}
		})
	}
}

func TestListSetupTasksHidesUnreadableWork(t *testing.T) {
	store := &stubStore{activeRuns: []*taskmodels.EnvironmentSetupRun{{
		ID: "run-1", ExecutorProfileID: "profile-1", WorkspaceID: "ws-1", TaskID: "task-1",
		Status: taskmodels.EnvironmentSetupRunActive,
	}}}

	svc := newSetupTasksService(store, &snapshotTestTasks{
		stubTasks: &stubTasks{},
		denied:    map[string]bool{"repo-hidden": true},
		repos:     []*taskmodels.TaskRepository{{RepositoryID: "repo-hidden"}},
	})
	tasks, err := svc.ListSetupTasks(context.Background(), "ws-1")
	if err != nil || len(tasks) != 0 {
		t.Fatalf("setup tasks = %+v, %v; want none for an inaccessible repository", tasks, err)
	}

	svc = newSetupTasksService(store, &snapshotTestTasks{stubTasks: &stubTasks{authorizeErr: errors.New("forbidden")}})
	if _, err := svc.ListSetupTasks(context.Background(), "ws-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound without workspace read", err)
	}
}

func TestTranslatePreparationStepsKeepsOnlyReportedSteps(t *testing.T) {
	steps := translatePreparationSteps([]agentruntime.PrepareStep{
		{Name: "Creating sandbox", Status: agentruntime.PrepareStepCompleted},
		{},
		{Kind: agentruntime.PrepareStepKindRemoteHelperDownload, Status: agentruntime.PrepareStepFailed, Error: "timeout"},
	})
	if len(steps) != 2 {
		t.Fatalf("steps = %+v, want the two reported steps", steps)
	}
	if steps[0].Status != taskmodels.EnvironmentSetupStepPassed {
		t.Fatalf("completed step status = %q, want passed", steps[0].Status)
	}
	if steps[1].Name != "Downloading agent controller" || steps[1].Status != taskmodels.EnvironmentSetupStepFailed || steps[1].Error != "timeout" {
		t.Fatalf("download step = %+v, want a named failure", steps[1])
	}
}
