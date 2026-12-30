package service

import (
	"context"
	"errors"
	"testing"

	"github.com/jmoiron/sqlx"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/kandev/kandev/internal/workflow/repository"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type workflowStepChoiceFixture struct {
	svc       *Service
	repo      *sqliterepo.Repository
	validator *workflowChangeExecutorValidator
}

func newWorkflowStepChoiceFixture(t *testing.T) *workflowStepChoiceFixture {
	t.Helper()
	ctx := context.Background()
	svc, _, repo := createTestService(t)
	for _, executorID := range []string{"executor-choice"} {
		if err := repo.CreateExecutor(ctx, &models.Executor{
			ID: executorID, Name: executorID, Type: models.ExecutorTypeLocal,
			Status: models.ExecutorStatusActive, Resumable: true,
		}); err != nil {
			t.Fatalf("CreateExecutor(%s): %v", executorID, err)
		}
	}
	defaultExecutor := "executor-choice"
	if err := repo.CreateWorkspace(ctx, &models.Workspace{
		ID: "workspace-choice", Name: "Choice", DefaultExecutorID: &defaultExecutor,
	}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "workflow-choice", WorkspaceID: "workspace-choice", Name: "Choice workflow",
	}); err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	wfDB := sqlx.NewDb(repo.DB(), "sqlite3")
	wfRepo, err := repository.NewWithDB(wfDB, wfDB, nil)
	if err != nil {
		t.Fatalf("workflow repository: %v", err)
	}
	steps := []*wfmodels.WorkflowStep{
		{ID: "analysis", WorkflowID: "workflow-choice", Name: "Analysis", Position: 0, AgentProfileID: "profile-a"},
		{ID: "implement", WorkflowID: "workflow-choice", Name: "Implement", Position: 1, AgentProfileID: "profile-a"},
		{
			ID: "target-initial", WorkflowID: "workflow-choice", Name: "Wrap up", Position: 2,
			SessionTarget: &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial},
		},
		{ID: "done", WorkflowID: "workflow-choice", Name: "Done", Position: 3, CompleteTaskOnEnter: true},
	}
	stepMap := make(map[string]*wfmodels.WorkflowStep, len(steps))
	for _, step := range steps {
		if err := wfRepo.CreateStep(ctx, step); err != nil {
			t.Fatalf("CreateStep(%s): %v", step.ID, err)
		}
		stepMap[step.ID] = step
	}
	svc.SetWorkflowStepGetter(&fakeWorkflowStepGetter{steps: stepMap})
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "task-choice", WorkspaceID: "workspace-choice",
		WorkflowID: "workflow-choice", WorkflowStepID: "analysis",
		Title: "Choice task", State: v1.TaskStateTODO,
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	validator := &workflowChangeExecutorValidator{executorID: "executor-choice"}
	svc.agentProfiles = workflowAgentOverrideProfilesStub{profiles: map[string]*settingsmodels.AgentProfile{
		"profile-a": {ID: "profile-a", Enabled: true, WorkspaceID: "workspace-choice"},
		"profile-b": {ID: "profile-b", Enabled: true, WorkspaceID: "workspace-choice"},
		"disabled":  {ID: "disabled", Enabled: false, WorkspaceID: "workspace-choice"},
	}}
	svc.agentProfileExecutorValidator = validator
	return &workflowStepChoiceFixture{svc: svc, repo: repo, validator: validator}
}

func stepChoicePtr(value string) *string { return &value }

func TestMoveTaskWithStepChoiceSavesPersistsAndClearsChoice(t *testing.T) {
	fixture := newWorkflowStepChoiceFixture(t)
	ctx := context.Background()

	result, err := fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", "implement", 0, MoveTaskOptions{
		AllowActivePrimarySession: true,
		StepAgentProfileID:        stepChoicePtr("profile-b"),
	})
	if err != nil {
		t.Fatalf("move with choice: %v", err)
	}
	if result.Task.WorkflowStepID != "implement" {
		t.Fatalf("placed at %q", result.Task.WorkflowStepID)
	}
	binding, ok := result.Task.WorkflowAgentOverrides.BindingFor("workflow-choice", "implement")
	if !ok || binding.SourceProfileID != "profile-a" || binding.ReplacementProfileID != "profile-b" {
		t.Fatalf("saved choice = %#v, %v", binding, ok)
	}

	// Moving away with the field omitted keeps the saved choice.
	if _, err := fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", "analysis", 0, MoveTaskOptions{
		AllowActivePrimarySession: true,
	}); err != nil {
		t.Fatalf("move without field: %v", err)
	}
	stored, err := fixture.repo.GetTask(ctx, "task-choice")
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if replacement, ok := stored.WorkflowAgentOverrides.ReplacementFor("workflow-choice", "implement"); !ok || replacement != "profile-b" {
		t.Fatalf("omitted field lost choice: %q, %v", replacement, ok)
	}

	// Re-enter with an equal-to-baseline explicit choice: equal IDs still save.
	savedBaseline, err := fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", "implement", 0, MoveTaskOptions{
		AllowActivePrimarySession: true,
		StepAgentProfileID:        stepChoicePtr("profile-a"),
	})
	if err != nil {
		t.Fatalf("move with baseline choice: %v", err)
	}
	binding, ok = savedBaseline.Task.WorkflowAgentOverrides.BindingFor("workflow-choice", "implement")
	if !ok || binding.SourceProfileID != "profile-a" || binding.ReplacementProfileID != "profile-a" {
		t.Fatalf("equal baseline choice = %#v, %v", binding, ok)
	}

	// Leaving and re-entering with omitted keeps it.
	if _, err := fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", "analysis", 0, MoveTaskOptions{
		AllowActivePrimarySession: true,
	}); err != nil {
		t.Fatalf("leave again: %v", err)
	}
	if _, err := fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", "implement", 0, MoveTaskOptions{
		AllowActivePrimarySession: true,
	}); err != nil {
		t.Fatalf("re-enter omitted: %v", err)
	}
	stored, err = fixture.repo.GetTask(ctx, "task-choice")
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if replacement, ok := stored.WorkflowAgentOverrides.ReplacementFor("workflow-choice", "implement"); !ok || replacement != "profile-a" {
		t.Fatalf("equal saved choice lost on omitted: %q, %v", replacement, ok)
	}

	// Empty value removes only the destination step's choice.
	if _, err := fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", "analysis", 0, MoveTaskOptions{
		AllowActivePrimarySession: true,
		StepAgentProfileID:        stepChoicePtr("profile-b"),
	}); err != nil {
		t.Fatalf("save analysis choice: %v", err)
	}
	if _, err := fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", "implement", 0, MoveTaskOptions{
		AllowActivePrimarySession: true,
		StepAgentProfileID:        stepChoicePtr(""),
	}); err != nil {
		t.Fatalf("clear implement choice: %v", err)
	}
	cleared, err := fixture.repo.GetTask(ctx, "task-choice")
	if err != nil {
		t.Fatalf("reload cleared task: %v", err)
	}
	if _, ok := cleared.WorkflowAgentOverrides.ReplacementFor("workflow-choice", "implement"); ok {
		t.Fatalf("implement choice survived clear: %#v", cleared.WorkflowAgentOverrides)
	}
	if replacement, ok := cleared.WorkflowAgentOverrides.ReplacementFor("workflow-choice", "analysis"); !ok || replacement != "profile-b" {
		t.Fatalf("other step choice lost on clear: %q, %v", replacement, ok)
	}
}

func TestMoveTaskWithStepChoiceRejectsInvalidCasesAtomically(t *testing.T) {
	fixture := newWorkflowStepChoiceFixture(t)
	ctx := context.Background()

	before, err := fixture.repo.GetTask(ctx, "task-choice")
	if err != nil {
		t.Fatalf("load task: %v", err)
	}
	cases := []struct {
		name     string
		target   string
		opts     MoveTaskOptions
		wantCode string
	}{
		{"disabled profile", "implement", MoveTaskOptions{AllowActivePrimarySession: true, StepAgentProfileID: stepChoicePtr("disabled")}, WorkflowChangeErrorAgentInvalid},
		{"missing profile", "implement", MoveTaskOptions{AllowActivePrimarySession: true, StepAgentProfileID: stepChoicePtr("missing")}, WorkflowChangeErrorAgentInvalid},
		{"session target step", "target-initial", MoveTaskOptions{AllowActivePrimarySession: true, StepAgentProfileID: stepChoicePtr("profile-b")}, WorkflowChangeErrorInvalid},
		{"completing step without agent work", "done", MoveTaskOptions{AllowActivePrimarySession: true, StepAgentProfileID: stepChoicePtr("profile-b")}, WorkflowChangeErrorInvalid},
		{"non-move to current step", "analysis", MoveTaskOptions{AllowActivePrimarySession: true, StepAgentProfileID: stepChoicePtr("profile-b")}, WorkflowChangeErrorInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, moveErr := fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", tc.target, 0, tc.opts)
			var validationErr *WorkflowChangeValidationError
			if !errors.As(moveErr, &validationErr) || validationErr.Code != tc.wantCode {
				t.Fatalf("error = %#v, want code %s", moveErr, tc.wantCode)
			}
			after, err := fixture.repo.GetTask(ctx, "task-choice")
			if err != nil {
				t.Fatalf("reload task: %v", err)
			}
			if after.WorkflowStepID != before.WorkflowStepID || after.WorkflowAgentOverrides != nil {
				t.Fatalf("rejected move changed task: step=%q overrides=%#v", after.WorkflowStepID, after.WorkflowAgentOverrides)
			}
		})
	}
}

type stepChoiceRoutingChangePreflight struct {
	mutate func()
}

func (*stepChoiceRoutingChangePreflight) PreflightWorkflowStepMove(context.Context, string, *models.TaskSession, *wfmodels.WorkflowStep) error {
	return nil
}

func (p *stepChoiceRoutingChangePreflight) PreflightWorkflowStepChange(context.Context, *models.Task, *models.TaskSession, *wfmodels.WorkflowStep) error {
	p.mutate()
	return nil
}

func TestMoveTaskWithStepChoiceConflictLeavesTaskAndMapUnchanged(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(t *testing.T, repo *sqliterepo.Repository)
	}{
		{
			name: "workflow default changed",
			mutate: func(t *testing.T, repo *sqliterepo.Repository) {
				if _, err := repo.DB().Exec(`UPDATE workflows SET agent_profile_id = 'profile-b' WHERE id = 'workflow-choice'`); err != nil {
					t.Fatalf("update workflow: %v", err)
				}
			},
		},
		{
			name: "destination profile changed",
			mutate: func(t *testing.T, repo *sqliterepo.Repository) {
				if _, err := repo.DB().Exec(`UPDATE workflow_steps SET agent_profile_id = 'profile-b' WHERE id = 'implement'`); err != nil {
					t.Fatalf("update step: %v", err)
				}
			},
		},
		{
			name: "pinned record changed",
			mutate: func(t *testing.T, repo *sqliterepo.Repository) {
				if _, err := repo.DB().Exec(`UPDATE tasks SET workflow_profile_snapshot = '{"workflow_id":"workflow-choice","default_profile_id":"profile-x","steps":[]}' WHERE id = 'task-choice'`); err != nil {
					t.Fatalf("update snapshot: %v", err)
				}
			},
		},
		{
			name: "saved choice changed",
			mutate: func(t *testing.T, repo *sqliterepo.Repository) {
				if _, err := repo.DB().Exec(`UPDATE tasks SET workflow_agent_overrides = '{"workflow_id":"workflow-choice","steps":[{"step_id":"implement","source_profile_id":"profile-a","replacement_profile_id":"profile-a"}]}' WHERE id = 'task-choice'`); err != nil {
					t.Fatalf("update overrides: %v", err)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newWorkflowStepChoiceFixture(t)
			ctx := context.Background()
			fixture.svc.SetWorkflowMovePreflight(&stepChoiceRoutingChangePreflight{
				mutate: func() { tc.mutate(t, fixture.repo) },
			})
			_, err := fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", "implement", 0, MoveTaskOptions{
				AllowActivePrimarySession: true,
				StepAgentProfileID:        stepChoicePtr("profile-b"),
			})
			if !errors.Is(err, ErrWorkflowStepChoiceConflict) {
				t.Fatalf("move error = %v, want routing conflict", err)
			}
			stored, err := fixture.repo.GetTask(ctx, "task-choice")
			if err != nil {
				t.Fatalf("reload task: %v", err)
			}
			if stored.WorkflowStepID != "analysis" {
				t.Fatalf("conflicted move changed step to %q", stored.WorkflowStepID)
			}
		})
	}
}

func TestMoveTaskWithStepChoiceConflictPreservesUnrelatedChoice(t *testing.T) {
	fixture := newWorkflowStepChoiceFixture(t)
	ctx := context.Background()
	both, err := models.SetWorkflowStepChoice(nil, "workflow-choice", "analysis", "profile-a", "profile-b")
	if err != nil {
		t.Fatalf("SetWorkflowStepChoice: %v", err)
	}
	both, err = models.SetWorkflowStepChoice(both, "workflow-choice", "implement", "profile-a", "profile-a")
	if err != nil {
		t.Fatalf("SetWorkflowStepChoice implement: %v", err)
	}
	encoded, err := models.EncodeWorkflowAgentOverrides(both)
	if err != nil {
		t.Fatalf("encode overrides: %v", err)
	}
	if _, err := fixture.repo.DB().Exec(`UPDATE tasks SET workflow_agent_overrides = ? WHERE id = 'task-choice'`, encoded); err != nil {
		t.Fatalf("seed overrides: %v", err)
	}
	// The preflight changes only the other step's choice. The destination's
	// validated inputs stay unchanged, so the move commits and preserves it.
	fixture.svc.SetWorkflowMovePreflight(&stepChoiceRoutingChangePreflight{
		mutate: func() {
			if _, err := fixture.repo.DB().Exec(`UPDATE tasks SET workflow_agent_overrides = '{"workflow_id":"workflow-choice","steps":[{"step_id":"analysis","source_profile_id":"profile-a","replacement_profile_id":"profile-a"},{"step_id":"implement","source_profile_id":"profile-a","replacement_profile_id":"profile-a"}]}' WHERE id = 'task-choice'`); err != nil {
				t.Fatalf("update other choice: %v", err)
			}
		},
	})
	_, err = fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", "implement", 0, MoveTaskOptions{
		AllowActivePrimarySession: true,
		StepAgentProfileID:        stepChoicePtr("profile-b"),
	})
	if err != nil {
		t.Fatalf("move with unrelated choice change: %v", err)
	}
	stored, err := fixture.repo.GetTask(ctx, "task-choice")
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if replacement, ok := stored.WorkflowAgentOverrides.ReplacementFor("workflow-choice", "analysis"); !ok || replacement != "profile-a" {
		t.Fatalf("unrelated concurrent choice not preserved: %q, %v", replacement, ok)
	}
	if replacement, ok := stored.WorkflowAgentOverrides.ReplacementFor("workflow-choice", "implement"); !ok || replacement != "profile-b" {
		t.Fatalf("destination choice not applied: %q, %v", replacement, ok)
	}
}

func TestMoveTaskWithStepChoiceQueuedMoveKeepsChoice(t *testing.T) {
	fixture := newWorkflowStepChoiceFixture(t)
	ctx := context.Background()
	steps := fixture.svc.workflowStepGetter.(*fakeWorkflowStepGetter).steps
	steps["implement"].WIPLimit = 1
	if err := fixture.repo.CreateTask(ctx, &models.Task{
		ID: "occupant", WorkspaceID: "workspace-choice", WorkflowID: "workflow-choice",
		WorkflowStepID: "implement", Title: "Occupant", State: v1.TaskStateTODO, WIPAdmitted: true,
	}); err != nil {
		t.Fatalf("create occupant: %v", err)
	}
	result, err := fixture.svc.MoveTaskWithOptions(ctx, "task-choice", "workflow-choice", "implement", 0, MoveTaskOptions{
		AllowActivePrimarySession: true,
		StepAgentProfileID:        stepChoicePtr("profile-b"),
	})
	if err != nil {
		t.Fatalf("queued move with choice: %v", err)
	}
	if result.Task.WIPAdmitted || result.Task.QueuedForStepID != "implement" {
		t.Fatalf("move not queued: admitted=%v queued=%q", result.Task.WIPAdmitted, result.Task.QueuedForStepID)
	}
	stored, err := fixture.repo.GetTask(ctx, "task-choice")
	if err != nil {
		t.Fatalf("reload queued task: %v", err)
	}
	if replacement, ok := stored.WorkflowAgentOverrides.ReplacementFor("workflow-choice", "implement"); !ok || replacement != "profile-b" {
		t.Fatalf("queued move lost choice: %q, %v", replacement, ok)
	}
}

func TestPrepareWorkflowStepChoicePreviewValidatesAndReturnsCandidateMap(t *testing.T) {
	fixture := newWorkflowStepChoiceFixture(t)
	ctx := context.Background()
	candidate, err := fixture.svc.PrepareWorkflowStepChoice(ctx, "task-choice", "workflow-choice", "implement", nil, stepChoicePtr("profile-b"))
	if err != nil {
		t.Fatalf("prepare preview choice: %v", err)
	}
	if replacement, ok := candidate.ReplacementFor("workflow-choice", "implement"); !ok || replacement != "profile-b" {
		t.Fatalf("candidate = %#v", candidate)
	}
	cleared, err := fixture.svc.PrepareWorkflowStepChoice(ctx, "task-choice", "workflow-choice", "implement", nil, stepChoicePtr(""))
	if err != nil || cleared != nil {
		t.Fatalf("clear candidate = %#v, %v", cleared, err)
	}
	before, err := fixture.repo.GetTask(ctx, "task-choice")
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if before.WorkflowAgentOverrides != nil {
		t.Fatalf("preview choice persisted: %#v", before.WorkflowAgentOverrides)
	}
	if _, err := fixture.svc.PrepareWorkflowStepChoice(ctx, "task-choice", "workflow-choice", "implement", &models.WorkflowChangeRequest{}, stepChoicePtr("profile-b")); err == nil {
		t.Fatal("preview accepted choice combined with workflow change")
	}
}

// The completing step has live settings without an agent. The task's pinned
// record or saved choice decides whether it does agent work.
func TestMoveTaskWithStepChoiceUsesTaskProfileOfCompletingStep(t *testing.T) {
	pinned := &models.WorkflowProfileSnapshot{
		WorkflowID: "workflow-choice",
		Steps:      []models.WorkflowProfileSnapshotStep{{StepID: "done", ProfileID: "profile-a"}},
	}
	saved, err := models.SetWorkflowStepChoice(nil, "workflow-choice", "done", "profile-a", "profile-a")
	if err != nil {
		t.Fatalf("saved choice: %v", err)
	}
	for _, tc := range []struct {
		name      string
		snapshot  *models.WorkflowProfileSnapshot
		overrides *models.WorkflowAgentOverrides
		wantValid bool
	}{
		{name: "no agent work"},
		{name: "pinned step profile", snapshot: pinned, wantValid: true},
		{name: "saved choice", overrides: saved, wantValid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newWorkflowStepChoiceFixture(t)
			ctx := context.Background()
			task, err := fixture.repo.GetTask(ctx, "task-choice")
			if err != nil {
				t.Fatalf("GetTask: %v", err)
			}
			task.WorkflowProfileSnapshot, task.WorkflowAgentOverrides = tc.snapshot, tc.overrides
			step, err := fixture.svc.workflowStepGetter.GetStep(ctx, "done")
			if err != nil {
				t.Fatalf("GetStep: %v", err)
			}
			plan, err := fixture.svc.prepareWorkflowStepChoice(ctx, task, "workflow-choice", step, nil, "profile-b")
			if tc.wantValid != (err == nil) {
				t.Fatalf("choice error = %v, want valid %v", err, tc.wantValid)
			}
			if !tc.wantValid {
				return
			}
			if got, _ := plan.CandidateOverrides.ReplacementFor("workflow-choice", "done"); got != "profile-b" {
				t.Fatalf("candidate choice = %q", got)
			}
		})
	}
}
