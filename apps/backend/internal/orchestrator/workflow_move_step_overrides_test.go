package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func implementReplacementTask(t *testing.T) *models.Task {
	t.Helper()
	overrides, err := models.NewWorkflowAgentOverrides("workflow-1", []models.WorkflowAgentOverrideBinding{
		{StepID: "implement", SourceProfileID: "profile-luna", ReplacementProfileID: "profile-terra"},
	})
	if err != nil {
		t.Fatalf("create overrides: %v", err)
	}
	return &models.Task{WorkflowID: "workflow-1", WorkflowAgentOverrides: overrides}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1
func TestResolveStepAgentProfileForTask_MoveProfileOverrideBeatsTaskReplacement(t *testing.T) {
	svc := &Service{}
	task := implementReplacementTask(t)
	step := &wfmodels.WorkflowStep{ID: "implement", WorkflowID: "workflow-1", AgentProfileID: "profile-luna"}

	overlaid := workflowmove.OverlayStep(step, &workflowmove.EntryOptions{AgentProfileID: "profile-qa"})
	if got := svc.resolveStepAgentProfileForTask(context.Background(), task, overlaid); got != "profile-qa" {
		t.Fatalf("overridden profile = %q, want profile-qa", got)
	}
	replacement, replaced, own := svc.stepProfileInputs(task, overlaid)
	if replacement != "" || replaced || own != "profile-qa" {
		t.Fatalf("stepProfileInputs = (%q, %t, %q), want (\"\", false, profile-qa)", replacement, replaced, own)
	}

	// A durable fixed profile still yields to the task replacement.
	if got := svc.resolveStepAgentProfileForTask(context.Background(), task, step); got != "profile-terra" {
		t.Fatalf("durable step profile = %q, want task replacement profile-terra", got)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1
func TestResolveStepAgentProfileForTask_MoveProfileOverrideBeatsSessionTarget(t *testing.T) {
	svc := &Service{}
	step := &wfmodels.WorkflowStep{
		ID: "review", WorkflowID: "workflow-1",
		SessionTarget: &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial},
	}
	overlaid := workflowmove.OverlayStep(step, &workflowmove.EntryOptions{AgentProfileID: "profile-qa"})
	if got := svc.resolveStepAgentProfileForTask(context.Background(), &models.Task{WorkflowID: "workflow-1"}, overlaid); got != "profile-qa" {
		t.Fatalf("overridden profile = %q, want profile-qa", got)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1, 004.3
func TestHandleTaskMovedNoSession_ForcedAutoStartLaunchesOverrideProfile(t *testing.T) {
	svc, launched := sessionlessMoveFixture(t, "t-forced", &workflowmove.EntryOptions{
		AgentProfileID: "profile-override", AutoStart: boolPtrForTest(true),
	})

	svc.handleTaskMovedNoSession(context.Background(), watcher.TaskMovedEventData{TaskID: "t-forced", ToStepID: "step2"})

	got := awaitSessionlessLaunch(t, launched)
	if got.AgentProfileID != "profile-override" {
		t.Fatalf("launched profile = %q, want profile-override", got.AgentProfileID)
	}
}

// sessionlessMoveFixture seeds a task with no session that a move with the
// given entry options left in step2, a manual step with its own profile. The
// channel receives each launched session.
func sessionlessMoveFixture(
	t *testing.T, taskID string, options *workflowmove.EntryOptions,
) (*Service, <-chan *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	now := time.Now().UTC()
	requireNoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws1", Name: "Test", CreatedAt: now, UpdatedAt: now}))
	requireNoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf1", WorkspaceID: "ws1", Name: "WF", CreatedAt: now, UpdatedAt: now}))
	metadata := map[string]interface{}{
		models.MetaKeyAgentProfileID:      "profile-task",
		models.MetaKeyWorkflowMovePending: encodeMoveMarker(t, "step1", "move-"+taskID, options),
	}
	requireNoError(t, repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: "ws1", WorkflowID: "wf1", WorkflowStepID: "step2",
		Title: "Task", Description: "prompt", State: v1.TaskStateCreated, Metadata: metadata,
		CreatedAt: now, UpdatedAt: now,
	}))
	stepGetter := newMockStepGetter()
	stepGetter.steps["step2"] = &wfmodels.WorkflowStep{
		ID: "step2", WorkflowID: "wf1", Name: "Manual", Position: 1, AgentProfileID: "profile-step",
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks[taskID] = &v1.Task{ID: taskID, WorkspaceID: "ws1", WorkflowID: "wf1", Description: "prompt", State: v1.TaskStateCreated, Metadata: metadata}
	launched := make(chan *models.TaskSession, 1)
	agentMgr := &mockAgentManager{
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			session, err := repo.GetTaskSession(ctx, req.SessionID)
			if err != nil {
				t.Errorf("GetTaskSession(%q): %v", req.SessionID, err)
			}
			launched <- session
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-" + taskID}, nil
		},
	}
	return createTestServiceWithScheduler(repo, stepGetter, taskRepo, agentMgr), launched
}

func awaitSessionlessLaunch(t *testing.T, launched <-chan *models.TaskSession) *models.TaskSession {
	t.Helper()
	select {
	case session := <-launched:
		if session == nil {
			t.Fatal("launched session could not be loaded")
		}
		return session
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for forced auto-start launch")
	}
	return nil
}

func boolPtrForTest(v bool) *bool { return &v }

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2
func TestPrepareFreshTaskPrompt_PlanModeOverrideSuppressesStepPlanMode(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t-plan", "s-plan", "step-plan")
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-plan"] = &wfmodels.WorkflowStep{
		ID: "step-plan", WorkflowID: "wf1", Prompt: "plan it",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{
			{Type: wfmodels.OnEnterAutoStartAgent}, {Type: wfmodels.OnEnterEnablePlanMode},
		}},
	}
	svc := createTestService(repo, stepGetter, newMockTaskRepo())

	_, planMode, _ := svc.prepareFreshTaskPrompt(ctx, "", "t-plan", "s-plan", "step-plan", false, false, false,
		&workflowmove.EntryOptions{PlanMode: boolPtrForTest(false)})
	if planMode {
		t.Fatal("plan_mode false override should suppress the step's enable_plan_mode on a fresh launch")
	}
	_, planMode, _ = svc.prepareFreshTaskPrompt(ctx, "", "t-plan", "s-plan", "step-plan", false, false, false,
		&workflowmove.EntryOptions{Instructions: "x"})
	if !planMode {
		t.Fatal("without an override the step's plan mode should apply")
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2
func TestPrepareFreshTaskPrompt_PlanModeOverrideAddsPlanningPrefix(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t-build", "s-build", "step-build")
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-build"] = &wfmodels.WorkflowStep{
		ID: "step-build", WorkflowID: "wf1", Prompt: "implement it",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}
	stepGetter.steps["step-planned"] = &wfmodels.WorkflowStep{
		ID: "step-planned", WorkflowID: "wf1", Prompt: "plan it",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{
			{Type: wfmodels.OnEnterAutoStartAgent}, {Type: wfmodels.OnEnterEnablePlanMode},
		}},
	}
	svc := createTestService(repo, stepGetter, newMockTaskRepo())
	planOn := &workflowmove.EntryOptions{PlanMode: boolPtrForTest(true)}

	prompt, planMode, _ := svc.prepareFreshTaskPrompt(ctx, "", "t-build", "s-build", "step-build", false, false, false, planOn)
	if !planMode || strings.Count(prompt, sysprompt.DefaultPlanPrefix()) != 1 {
		t.Fatalf("plan_mode true on a step without its own plan prompt should add the planning prefix once; planMode=%v prompt=%q", planMode, prompt)
	}
	prompt, planMode, _ = svc.prepareFreshTaskPrompt(ctx, "", "t-build", "s-build", "step-planned", false, false, false, planOn)
	if !planMode || strings.Contains(prompt, sysprompt.DefaultPlanPrefix()) {
		t.Fatalf("a plan-mode step supplies its own planning prompt; planMode=%v prompt=%q", planMode, prompt)
	}
}
