package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/completion"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	"github.com/kandev/kandev/internal/workflow/repository"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type workflowChangeExecutorValidator struct {
	executorID string
	profiles   []string
}

func (v *workflowChangeExecutorValidator) ValidateAgentProfileForExecutor(
	_ context.Context,
	profile *settingsmodels.AgentProfile,
	executor *models.Executor,
	_ *models.ExecutorProfile,
) error {
	v.profiles = append(v.profiles, profile.ID)
	if executor == nil || executor.ID != v.executorID {
		return errors.New("unexpected executor")
	}
	return nil
}

type workflowChangePreflightRecorder struct {
	candidate *models.Task
}

func (*workflowChangePreflightRecorder) PreflightWorkflowStepMove(
	context.Context,
	string,
	*models.TaskSession,
	*wfmodels.WorkflowStep,
) error {
	return nil
}

func (r *workflowChangePreflightRecorder) PreflightWorkflowStepChange(
	_ context.Context,
	candidate *models.Task,
	_ *models.TaskSession,
	_ *wfmodels.WorkflowStep,
) error {
	copy := *candidate
	r.candidate = &copy
	return nil
}

type workflowChangeFixture struct {
	svc       *Service
	bus       *MockEventBus
	repo      *sqliterepo.Repository
	task      *models.Task
	request   *models.WorkflowChangeRequest
	validator *workflowChangeExecutorValidator
}

type workflowChangeCleanupRaceRepository struct {
	*sqliterepo.Repository
	t      *testing.T
	update workflowChangeAdmissionWriter
}

type workflowChangeAdmissionWriter func(
	context.Context,
	*models.Task,
	string,
	string,
	int,
	*v1.TaskState,
	bool,
	*models.WorkflowChangeSource,
	*completion.Admission,
) (bool, error)

func (r *workflowChangeCleanupRaceRepository) UpdateTaskWithWorkflowChangeAdmissionAndState(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
	admittedState *v1.TaskState,
	queueExitPending bool,
	source *models.WorkflowChangeSource,
	admission *completion.Admission,
) (bool, error) {
	r.t.Helper()
	cleared, err := r.ClearManualMoveLifecycleMarkersIfCompleted(ctx, task.ID, source.UpdatedAt)
	if err != nil {
		r.t.Fatalf("clear old lifecycle markers before workflow-change write: %v", err)
	}
	if !cleared {
		r.t.Fatal("expected concurrent recovery cleanup to clear the old markers")
	}
	return r.update(ctx, task, sourceStepID, targetStepID, limit, admittedState, queueExitPending, source, admission)
}

func newWorkflowChangeFixture(t *testing.T) workflowChangeFixture {
	t.Helper()
	ctx := context.Background()
	svc, bus, repo := createTestService(t)
	workspaceDefaultExecutor := "executor-workspace-default"
	for _, executorID := range []string{workspaceDefaultExecutor, "executor-task"} {
		if err := repo.CreateExecutor(ctx, &models.Executor{
			ID: executorID, Name: executorID, Type: models.ExecutorTypeLocal,
			Status: models.ExecutorStatusActive, Resumable: true,
		}); err != nil {
			t.Fatalf("CreateExecutor(%s): %v", executorID, err)
		}
	}
	if err := repo.CreateWorkspace(ctx, &models.Workspace{
		ID: "workspace-change", Name: "Change workflow",
		DefaultExecutorID: &workspaceDefaultExecutor,
	}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	for _, workflow := range []*models.Workflow{
		{ID: "workflow-source", WorkspaceID: "workspace-change", Name: "Source"},
		{ID: "workflow-target", WorkspaceID: "workspace-change", Name: "Target"},
	} {
		if err := repo.CreateWorkflow(ctx, workflow); err != nil {
			t.Fatalf("CreateWorkflow(%s): %v", workflow.ID, err)
		}
	}
	wfDB := sqlx.NewDb(repo.DB(), "sqlite3")
	wfRepo, err := repository.NewWithDB(wfDB, wfDB, nil)
	if err != nil {
		t.Fatalf("New workflow repository: %v", err)
	}
	steps := []*wfmodels.WorkflowStep{
		{ID: "source-step", WorkflowID: "workflow-source", Name: "Review", Position: 0, AgentProfileID: "old-source-profile"},
		{ID: "target-analysis", WorkflowID: "workflow-target", Name: "Analysis", Position: 0, AgentProfileID: "source-profile"},
		{ID: "target-implement", WorkflowID: "workflow-target", Name: "Implement", Position: 1, AgentProfileID: "source-profile"},
		{ID: "target-review", WorkflowID: "workflow-target", Name: "Review", Position: 2, AgentProfileID: "source-profile", SessionTarget: &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial}},
	}
	for _, step := range steps {
		if err := wfRepo.CreateStep(ctx, step); err != nil {
			t.Fatalf("CreateStep(%s): %v", step.ID, err)
		}
	}
	stepMap := make(map[string]*wfmodels.WorkflowStep, len(steps))
	for _, step := range steps {
		stepMap[step.ID] = step
	}
	svc.SetWorkflowStepGetter(&fakeWorkflowStepGetter{steps: stepMap})
	oldOverrides, err := models.NewWorkflowAgentOverrides("workflow-source", []models.WorkflowAgentOverrideBinding{{
		StepID: "source-step", SourceProfileID: "old-source-profile", ReplacementProfileID: "old-replacement-profile",
	}})
	if err != nil {
		t.Fatalf("NewWorkflowAgentOverrides: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "task-workflow-change", WorkspaceID: "workspace-change",
		WorkflowID: "workflow-source", WorkflowStepID: "source-step",
		Title: "Preserved title", Description: "Preserved description",
		State: "TODO", Priority: "medium", Metadata: map[string]interface{}{"sentinel": "keep"},
		WorkflowAgentOverrides: oldOverrides,
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	now := time.Now().UTC()
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-workflow-change", TaskID: "task-workflow-change",
		ExecutorID: "executor-task", State: models.TaskSessionStateWaitingForInput,
		StartedAt: now, UpdatedAt: now, IsPrimary: true,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	task, err := repo.GetTask(ctx, "task-workflow-change")
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	validator := &workflowChangeExecutorValidator{executorID: "executor-task"}
	svc.agentProfiles = workflowAgentOverrideProfilesStub{profiles: map[string]*settingsmodels.AgentProfile{
		"source-profile":          {ID: "source-profile", Enabled: true, WorkspaceID: "workspace-change"},
		"replacement-profile":     {ID: "replacement-profile", Enabled: true, WorkspaceID: "workspace-change"},
		"old-source-profile":      {ID: "old-source-profile", Enabled: true, WorkspaceID: "workspace-change"},
		"old-replacement-profile": {ID: "old-replacement-profile", Enabled: true, WorkspaceID: "workspace-change"},
	}}
	svc.agentProfileExecutorValidator = validator
	return workflowChangeFixture{
		svc: svc, bus: bus, repo: repo, task: task, validator: validator,
		request: &models.WorkflowChangeRequest{
			ExpectedWorkflowID: task.WorkflowID,
			ExpectedStepID:     task.WorkflowStepID,
			ExpectedUpdatedAt:  task.UpdatedAt,
			AgentOverrides:     map[string]string{"source-profile": "replacement-profile"},
		},
	}
}

func TestMoveTaskWithWorkflowChangeReplacesOverridesAndPreservesTaskContext(t *testing.T) {
	fixture := newWorkflowChangeFixture(t)
	preflight := &workflowChangePreflightRecorder{}
	fixture.svc.SetWorkflowMovePreflight(preflight)

	result, err := fixture.svc.MoveTaskWithOptions(
		context.Background(), fixture.task.ID, "workflow-target", "target-analysis", 0,
		MoveTaskOptions{AllowActivePrimarySession: true, WorkflowChange: fixture.request},
	)
	if err != nil {
		t.Fatalf("MoveTaskWithOptions: %v", err)
	}
	if result.Task.ID != fixture.task.ID || result.Task.WorkflowID != "workflow-target" || result.Task.WorkflowStepID != "target-analysis" {
		t.Fatalf("moved task identity = %+v", result.Task)
	}
	if result.Task.Title != "Preserved title" || result.Task.Description != "Preserved description" || result.Task.Metadata["sentinel"] != "keep" {
		t.Fatalf("task context changed: %+v", result.Task)
	}
	pending, ok := result.Task.Metadata[models.MetaKeyManualMoveLifecyclePending].(map[string]interface{})
	if !ok || pending["from_step_id"] != "source-step" {
		t.Fatalf("new manual-move pending marker = %#v, want source-step", result.Task.Metadata[models.MetaKeyManualMoveLifecyclePending])
	}
	if _, completed := result.Task.Metadata[models.MetaKeyManualMoveLifecycleCompleted]; completed {
		t.Fatal("completed marker from the source move remained after the new workflow change")
	}
	if result.Task.WorkflowAgentOverrides == nil || result.Task.WorkflowAgentOverrides.WorkflowID != "workflow-target" {
		t.Fatalf("destination overrides = %+v", result.Task.WorkflowAgentOverrides)
	}
	for _, stepID := range []string{"target-analysis", "target-implement"} {
		if replacement, ok := result.Task.WorkflowAgentOverrides.ReplacementFor("workflow-target", stepID); !ok || replacement != "replacement-profile" {
			t.Fatalf("replacement for %s = %q, %v", stepID, replacement, ok)
		}
	}
	if _, ok := result.Task.WorkflowAgentOverrides.ReplacementFor("workflow-target", "target-review"); ok {
		t.Fatal("explicit initial-session target received a fixed-profile replacement")
	}
	if _, ok := result.Task.WorkflowAgentOverrides.ReplacementFor("workflow-source", "source-step"); ok {
		t.Fatal("source workflow override remained active after explicit change")
	}
	if preflight.candidate == nil || preflight.candidate.WorkflowID != "workflow-target" ||
		preflight.candidate.WorkflowAgentOverrides == nil ||
		preflight.candidate.WorkflowAgentOverrides.WorkflowID != "workflow-target" {
		t.Fatalf("preflight did not receive candidate destination state: %+v", preflight.candidate)
	}
	if len(fixture.validator.profiles) != 1 || fixture.validator.profiles[0] != "replacement-profile" {
		t.Fatalf("validated profiles = %v, want replacement on task executor", fixture.validator.profiles)
	}
}

func TestMoveTaskWithWorkflowChangeAllowsHumanAdmissionForNonOfficeTask(t *testing.T) {
	fixture := newWorkflowChangeFixture(t)

	result, err := fixture.svc.MoveTaskWithOptions(
		context.Background(), fixture.task.ID, "workflow-target", "target-analysis", 0,
		MoveTaskOptions{
			AllowActivePrimarySession: true,
			WorkflowChange:            fixture.request,
			StepHistoryActor:          wfmodels.StepTransitionActorHuman,
		},
	)
	if err != nil {
		t.Fatalf("human workflow change: %v", err)
	}
	if result.Task.WorkflowID != "workflow-target" || result.Task.WorkflowStepID != "target-analysis" {
		t.Fatalf("task placement = %s/%s, want workflow-target/target-analysis", result.Task.WorkflowID, result.Task.WorkflowStepID)
	}
}

// TestWorkflowChangeIdleEntry pins the one-shot idle transport used by
// Workflows settings: a workflow change can ask for no auto-start, keeps a
// valid destination placement, retains the option through a WIP queue, and
// still enforces the same source-revision guard as an ordinary change.
func TestWorkflowChangeIdleEntry(t *testing.T) {
	t.Run("places the task and retains the idle option", func(t *testing.T) {
		fixture := newWorkflowChangeFixture(t)
		idle := &workflowmove.EntryOptions{SkipStepPrompt: true}
		result, err := fixture.svc.MoveTaskWithOptions(
			context.Background(), fixture.task.ID, "workflow-target", "target-analysis", 0,
			MoveTaskOptions{
				AllowActivePrimarySession: true,
				WorkflowChange:            fixture.request,
				EntryOptions:              idle,
			},
		)
		if err != nil {
			t.Fatalf("MoveTaskWithOptions idle: %v", err)
		}
		if result.Task.WorkflowID != "workflow-target" || result.Task.WorkflowStepID != "target-analysis" {
			t.Fatalf("placement = %s/%s", result.Task.WorkflowID, result.Task.WorkflowStepID)
		}
		if result.MoveID == "" || result.EntryOptions == nil || !result.EntryOptions.SkipStepPrompt {
			t.Fatalf("entry transport = id %q options %+v", result.MoveID, result.EntryOptions)
		}
		stored, err := fixture.repo.GetTask(context.Background(), fixture.task.ID)
		if err != nil {
			t.Fatalf("reload task: %v", err)
		}
		if _, ok := stored.Metadata[models.MetaKeyWorkflowMovePending]; !ok {
			t.Fatal("idle option marker was not persisted for target entry")
		}
	})

	t.Run("rejects a stale source revision", func(t *testing.T) {
		fixture := newWorkflowChangeFixture(t)
		fixture.request.ExpectedUpdatedAt = fixture.request.ExpectedUpdatedAt.Add(-time.Second)
		_, err := fixture.svc.MoveTaskWithOptions(
			context.Background(), fixture.task.ID, "workflow-target", "target-analysis", 0,
			MoveTaskOptions{
				AllowActivePrimarySession: true,
				WorkflowChange:            fixture.request,
				EntryOptions:              &workflowmove.EntryOptions{SkipStepPrompt: true},
			},
		)
		if !errors.Is(err, ErrWorkflowChangeConflict) {
			t.Fatalf("MoveTaskWithOptions error = %v, want conflict", err)
		}
	})

	t.Run("accepts a lone idle option for a sessionless manual destination", func(t *testing.T) {
		fixture := newWorkflowChangeFixture(t)
		if err := fixture.repo.UpdateTaskSessionState(
			context.Background(), "session-workflow-change", models.TaskSessionStateCompleted, "",
		); err != nil {
			t.Fatalf("complete session: %v", err)
		}
		result, err := fixture.svc.MoveTaskWithOptions(
			context.Background(), fixture.task.ID, "workflow-target", "target-analysis", 0,
			MoveTaskOptions{
				AllowActivePrimarySession: true,
				WorkflowChange:            fixture.request,
				EntryOptions:              &workflowmove.EntryOptions{SkipStepPrompt: true},
			},
		)
		if err != nil {
			t.Fatalf("MoveTaskWithOptions manual destination: %v", err)
		}
		if result.Task.WorkflowStepID != "target-analysis" || result.MoveID == "" {
			t.Fatalf("manual destination placement = %s, move %q", result.Task.WorkflowStepID, result.MoveID)
		}
	})

	t.Run("retains the option while queued for WIP", func(t *testing.T) {
		fixture := newWorkflowChangeFixture(t)
		steps := fixture.svc.workflowStepGetter.(*fakeWorkflowStepGetter).steps
		steps["target-analysis"].WIPLimit = 1
		if err := fixture.repo.CreateTask(context.Background(), &models.Task{
			ID: "task-occupant", WorkspaceID: "workspace-change",
			WorkflowID: "workflow-target", WorkflowStepID: "target-analysis",
			Title: "Occupant", State: "TODO", WIPAdmitted: true,
		}); err != nil {
			t.Fatalf("CreateTask occupant: %v", err)
		}
		result, err := fixture.svc.MoveTaskWithOptions(
			context.Background(), fixture.task.ID, "workflow-target", "target-analysis", 0,
			MoveTaskOptions{
				AllowActivePrimarySession: true,
				WorkflowChange:            fixture.request,
				EntryOptions:              &workflowmove.EntryOptions{SkipStepPrompt: true},
			},
		)
		if err != nil {
			t.Fatalf("MoveTaskWithOptions queued: %v", err)
		}
		if result.Task.QueuedForStepID != "target-analysis" || result.Task.WIPAdmitted {
			t.Fatalf("queued state = %q admitted=%v", result.Task.QueuedForStepID, result.Task.WIPAdmitted)
		}
		if result.EntryOptions == nil || !result.EntryOptions.SkipStepPrompt {
			t.Fatalf("queued entry options = %+v", result.EntryOptions)
		}
		if _, ok := result.Task.Metadata[models.MetaKeyWorkflowMovePending]; !ok {
			t.Fatal("queued idle option marker was not retained for promotion")
		}
	})
}

func TestMoveTaskWithWorkflowChangeAcceptsEquivalentOffsetTimestamp(t *testing.T) {
	fixture := newWorkflowChangeFixture(t)
	fixture.request.ExpectedUpdatedAt = fixture.request.ExpectedUpdatedAt.In(time.FixedZone("EET", 2*60*60))

	result, err := fixture.svc.MoveTaskWithOptions(
		context.Background(), fixture.task.ID, "workflow-target", "target-analysis", 0,
		MoveTaskOptions{AllowActivePrimarySession: true, WorkflowChange: fixture.request},
	)
	if err != nil {
		t.Fatalf("MoveTaskWithOptions with equivalent offset timestamp: %v", err)
	}
	if result.Task.WorkflowID != "workflow-target" || result.Task.WorkflowStepID != "target-analysis" {
		t.Fatalf("moved assignment = %s/%s, want workflow-target/target-analysis", result.Task.WorkflowID, result.Task.WorkflowStepID)
	}
}

func TestMoveTaskWithWorkflowChangeDoesNotRestoreClearedManualMoveMarkers(t *testing.T) {
	fixture := newWorkflowChangeFixture(t)
	ctx := context.Background()
	if err := fixture.repo.SetTaskMetadataKey(ctx, fixture.task.ID, models.MetaKeyManualMoveLifecyclePending,
		map[string]interface{}{"from_step_id": "old-source-step"}); err != nil {
		t.Fatalf("seed stale manual-move pending marker: %v", err)
	}
	if err := fixture.repo.SetTaskMetadataKey(ctx, fixture.task.ID, models.MetaKeyManualMoveLifecycleCompleted, true); err != nil {
		t.Fatalf("seed completed manual-move marker: %v", err)
	}
	if err := fixture.repo.UpdateTaskSessionState(ctx, "session-workflow-change", models.TaskSessionStateCompleted, ""); err != nil {
		t.Fatalf("end task session: %v", err)
	}
	snapshot, err := fixture.repo.GetTask(ctx, fixture.task.ID)
	if err != nil {
		t.Fatalf("reload task with lifecycle markers: %v", err)
	}
	fixture.request.ExpectedUpdatedAt = snapshot.UpdatedAt

	fixture.svc.tasks = &workflowChangeCleanupRaceRepository{
		Repository: fixture.repo,
		t:          t,
		update:     fixture.repo.UpdateTaskWithWorkflowChangeAdmissionAndState,
	}
	if _, err := fixture.svc.MoveTaskWithOptions(
		ctx, fixture.task.ID, "workflow-target", "target-analysis", 0,
		MoveTaskOptions{AllowActivePrimarySession: true, WorkflowChange: fixture.request},
	); err != nil {
		t.Fatalf("MoveTaskWithOptions during marker cleanup: %v", err)
	}

	stored, err := fixture.repo.GetTask(ctx, fixture.task.ID)
	if err != nil {
		t.Fatalf("reload task after workflow change: %v", err)
	}
	if _, present := stored.Metadata[models.MetaKeyManualMoveLifecyclePending]; present {
		t.Fatal("workflow change restored the stale manual-move pending marker after recovery cleared it")
	}
	if _, present := stored.Metadata[models.MetaKeyManualMoveLifecycleCompleted]; present {
		t.Fatal("workflow change restored the completed manual-move marker after recovery cleared it")
	}
}

func TestValidateWorkflowChangeValidatesDefaultsAndRejectsUnavailableAgent(t *testing.T) {
	fixture := newWorkflowChangeFixture(t)
	fixture.request.AgentOverrides = map[string]string{}
	overrides, err := fixture.svc.ValidateWorkflowChange(context.Background(), fixture.task.ID, "workflow-target", "target-analysis", fixture.request)
	if err != nil {
		t.Fatalf("ValidateWorkflowChange with defaults: %v", err)
	}
	if overrides != nil {
		t.Fatalf("default selections produced overrides: %+v", overrides)
	}
	if len(fixture.validator.profiles) != 1 || fixture.validator.profiles[0] != "source-profile" {
		t.Fatalf("default profile validation = %v, want destination workflow default", fixture.validator.profiles)
	}

	fixture.request.AgentOverrides = map[string]string{"source-profile": "disabled-profile"}
	_, err = fixture.svc.ValidateWorkflowChange(context.Background(), fixture.task.ID, "workflow-target", "target-analysis", fixture.request)
	var validationErr *WorkflowChangeValidationError
	if !errors.As(err, &validationErr) || validationErr.Code != WorkflowChangeErrorAgentInvalid || validationErr.SourceProfileID != "source-profile" {
		t.Fatalf("unavailable replacement error = %#v, want row validation for source-profile", err)
	}
}

func TestValidateWorkflowChangeRejectsStaleTaskSource(t *testing.T) {
	tests := map[string]func(*models.WorkflowChangeRequest){
		"workflow": func(request *models.WorkflowChangeRequest) { request.ExpectedWorkflowID = "another-workflow" },
		"step":     func(request *models.WorkflowChangeRequest) { request.ExpectedStepID = "another-step" },
		"version": func(request *models.WorkflowChangeRequest) {
			request.ExpectedUpdatedAt = request.ExpectedUpdatedAt.Add(-time.Second)
		},
	}
	for name, alter := range tests {
		t.Run(name, func(t *testing.T) {
			fixture := newWorkflowChangeFixture(t)
			alter(fixture.request)
			_, err := fixture.svc.ValidateWorkflowChange(
				context.Background(), fixture.task.ID, "workflow-target", "target-analysis", fixture.request,
			)
			if !errors.Is(err, ErrWorkflowChangeConflict) {
				t.Fatalf("ValidateWorkflowChange error = %v, want source conflict", err)
			}
			stored, loadErr := fixture.repo.GetTask(context.Background(), fixture.task.ID)
			if loadErr != nil {
				t.Fatalf("GetTask after source conflict: %v", loadErr)
			}
			if stored.WorkflowID != fixture.task.WorkflowID || stored.WorkflowStepID != fixture.task.WorkflowStepID {
				t.Fatalf("stale form changed task assignment: %s/%s", stored.WorkflowID, stored.WorkflowStepID)
			}
		})
	}
}

func TestValidateWorkflowChangeRejectsProjectOwnedTask(t *testing.T) {
	fixture := newWorkflowChangeFixture(t)
	officeTask := *fixture.task
	officeTask.ProjectID = "office-project"

	_, err := fixture.svc.prepareWorkflowChange(
		context.Background(), &officeTask, "workflow-target", "target-analysis", fixture.request,
	)
	var validationErr *WorkflowChangeValidationError
	if !errors.As(err, &validationErr) || validationErr.Code != WorkflowChangeErrorInvalid {
		t.Fatalf("project-owned task change error = %#v, want invalid workflow change", err)
	}
}

func TestMoveTaskWithWorkflowChangePreservesSessionGuards(t *testing.T) {
	t.Run("running primary remains allowed", func(t *testing.T) {
		fixture := newWorkflowChangeFixture(t)
		repo := fixture.repo
		if err := repo.UpdateTaskSessionState(context.Background(), "session-workflow-change", models.TaskSessionStateRunning, ""); err != nil {
			t.Fatalf("UpdateTaskSessionState: %v", err)
		}
		if _, err := fixture.svc.MoveTaskWithOptions(
			context.Background(), fixture.task.ID, "workflow-target", "target-analysis", 0,
			MoveTaskOptions{AllowActivePrimarySession: true, WorkflowChange: fixture.request},
		); err != nil {
			t.Fatalf("MoveTaskWithOptions with running primary: %v", err)
		}
	})

	t.Run("running sibling remains blocked", func(t *testing.T) {
		fixture := newWorkflowChangeFixture(t)
		repo := fixture.repo
		now := time.Now().UTC()
		if err := repo.CreateTaskSession(context.Background(), &models.TaskSession{
			ID: "session-workflow-change-sibling", TaskID: fixture.task.ID,
			ExecutorID: "executor-task", State: models.TaskSessionStateRunning,
			StartedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("CreateTaskSession sibling: %v", err)
		}
		_, err := fixture.svc.MoveTaskWithOptions(
			context.Background(), fixture.task.ID, "workflow-target", "target-analysis", 0,
			MoveTaskOptions{AllowActivePrimarySession: true, WorkflowChange: fixture.request},
		)
		if err == nil || !strings.Contains(err.Error(), "active session") {
			t.Fatalf("MoveTaskWithOptions error = %v, want active sibling conflict", err)
		}
		stored, loadErr := repo.GetTask(context.Background(), fixture.task.ID)
		if loadErr != nil {
			t.Fatalf("GetTask after blocked move: %v", loadErr)
		}
		if stored.WorkflowID != fixture.task.WorkflowID || stored.WorkflowStepID != fixture.task.WorkflowStepID {
			t.Fatalf("blocked move changed assignment: %s/%s", stored.WorkflowID, stored.WorkflowStepID)
		}
	})
}
