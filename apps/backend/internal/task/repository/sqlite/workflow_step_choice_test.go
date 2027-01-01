package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func choiceEditForRepoTest(task *models.Task, targetStepID, chosen string) *models.WorkflowStepChoiceEdit {
	return &models.WorkflowStepChoiceEdit{
		WorkflowID:                "wf-snap",
		TargetStepID:              targetStepID,
		ExpectedTaskWorkflowID:    task.WorkflowID,
		ExpectedTaskStepID:        task.WorkflowStepID,
		ExpectedStepProfileID:     "profile-luna",
		ExpectedSessionTargetJSON: "",
		ExpectedWorkflowDefaultID: "profile-default",
		SourceProfileID:           "profile-luna",
		ChosenProfileID:           chosen,
	}
}

func workflowStepChoiceRepoCases() []struct {
	name string
	open func(*testing.T) *Repository
} {
	return []struct {
		name string
		open func(*testing.T) *Repository
	}{
		{name: "sqlite", open: openWorkflowBrowserTestRepo},
		{name: "postgres", open: openPostgresRepo},
	}
}

func openWorkflowBrowserTestRepo(t *testing.T) *Repository {
	t.Helper()
	return openWorkflowSnapshotTestRepo(t)
}

func TestWorkflowStepChoiceCommitsWithMoveAndSurvivesScans(t *testing.T) {
	for _, tc := range workflowStepChoiceRepoCases() {
		t.Run(tc.name, func(t *testing.T) {
			repo := tc.open(t)
			seedWorkflowSnapshotFixture(t, repo)
			ctx := context.Background()
			if err := repo.CreateTask(ctx, &models.Task{
				ID: "task-choice-repo", WorkspaceID: "ws-snap", WorkflowID: "wf-snap", WorkflowStepID: "review",
				Title: "Choice", State: v1.TaskStateTODO,
			}); err != nil {
				t.Fatalf("create task: %v", err)
			}
			task, err := repo.GetTask(ctx, "task-choice-repo")
			if err != nil {
				t.Fatalf("get task: %v", err)
			}
			edit := choiceEditForRepoTest(task, "implement", "profile-b")
			admitted, err := repo.UpdateTaskWithWorkflowStepChoiceAdmissionAndState(
				ctx, task, "review", "implement", 0, nil, false, "wf-snap", nil, edit,
			)
			if err != nil || !admitted {
				t.Fatalf("choice move admitted=%v err=%v", admitted, err)
			}
			stored, err := repo.GetTask(ctx, task.ID)
			if err != nil {
				t.Fatalf("reload task: %v", err)
			}
			if stored.WorkflowStepID != "implement" {
				t.Fatalf("step = %q, want implement", stored.WorkflowStepID)
			}
			binding, ok := stored.WorkflowAgentOverrides.BindingFor("wf-snap", "implement")
			if !ok || binding.SourceProfileID != "profile-luna" || binding.ReplacementProfileID != "profile-b" {
				t.Fatalf("saved binding = %#v, %v", binding, ok)
			}
			// List scans and generic task updates both preserve the stored choice.
			listed, err := repo.ListTasks(ctx, "wf-snap")
			if err != nil || len(listed) != 1 {
				t.Fatalf("list tasks = %d, %v", len(listed), err)
			}
			if replacement, ok := listed[0].WorkflowAgentOverrides.ReplacementFor("wf-snap", "implement"); !ok || replacement != "profile-b" {
				t.Fatalf("listed replacement = %q, %v", replacement, ok)
			}
			stored.Title = "Renamed"
			if err := repo.UpdateTask(ctx, stored); err != nil {
				t.Fatalf("generic update: %v", err)
			}
			reloaded, err := repo.GetTask(ctx, task.ID)
			if err != nil {
				t.Fatalf("reload updated task: %v", err)
			}
			if replacement, ok := reloaded.WorkflowAgentOverrides.ReplacementFor("wf-snap", "implement"); !ok || replacement != "profile-b" {
				t.Fatalf("generic update erased choice: %q, %v", replacement, ok)
			}
		})
	}
}

func TestWorkflowStepChoiceConflictLeavesTaskAndMapUnchanged(t *testing.T) {
	for _, tc := range workflowStepChoiceRepoCases() {
		t.Run(tc.name, func(t *testing.T) {
			repo := tc.open(t)
			seedWorkflowSnapshotFixture(t, repo)
			ctx := context.Background()
			if err := repo.CreateTask(ctx, &models.Task{
				ID: "task-choice-conflict", WorkspaceID: "ws-snap", WorkflowID: "wf-snap", WorkflowStepID: "review",
				Title: "Conflict", State: v1.TaskStateTODO,
			}); err != nil {
				t.Fatalf("create task: %v", err)
			}
			task, err := repo.GetTask(ctx, "task-choice-conflict")
			if err != nil {
				t.Fatalf("get task: %v", err)
			}
			edit := choiceEditForRepoTest(task, "implement", "profile-b")
			edit.ExpectedWorkflowDefaultID = "profile-changed-elsewhere"
			_, err = repo.UpdateTaskWithWorkflowStepChoiceAdmissionAndState(
				ctx, task, "review", "implement", 0, nil, false, "wf-snap", nil, edit,
			)
			if !errors.Is(err, repoerrors.ErrWorkflowStepRoutingConflict) {
				t.Fatalf("conflict error = %v, want routing conflict", err)
			}
			stored, err := repo.GetTask(ctx, task.ID)
			if err != nil {
				t.Fatalf("reload task: %v", err)
			}
			if stored.WorkflowStepID != "review" || stored.WorkflowAgentOverrides != nil {
				t.Fatalf("conflicted move changed task: step=%q overrides=%#v", stored.WorkflowStepID, stored.WorkflowAgentOverrides)
			}
		})
	}
}
