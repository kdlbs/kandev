package orchestrator

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

var autoStartEntry = wfmodels.StepEvents{
	OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}},
}

// An auto-start entry that reuses an already-prompted session sends nothing
// when the step, the move, the workflow, and plan mode add no prompt text.
// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3
func TestBuildWorkflowMovePreview_EmptyEntryPromptOnReusedSession(t *testing.T) {
	prompted := &models.TaskSession{
		ID: "session-current", TaskID: "task-1", AgentProfileID: "profile-a",
		State: models.TaskSessionStateWaitingForInput, IsPrimary: true,
	}
	empty := &wfmodels.WorkflowStep{ID: "step-progress", Events: autoStartEntry}
	withPrompt := &wfmodels.WorkflowStep{ID: "step-progress", Prompt: "build it", Events: autoStartEntry}
	planMode := &wfmodels.WorkflowStep{ID: "step-progress", Events: wfmodels.StepEvents{
		OnEnter: []wfmodels.OnEnterAction{
			{Type: wfmodels.OnEnterAutoStartAgent}, {Type: wfmodels.OnEnterEnablePlanMode},
		},
	}}

	cases := []struct {
		name        string
		session     models.TaskSessionState
		destination *wfmodels.WorkflowStep
		options     *workflowmove.EntryOptions
		workflow    bool
		description bool
		history     bool
		want        WorkflowMovePreviewDispatch
	}{
		{name: "nothing to send", destination: empty, description: true, history: true, want: WorkflowMovePreviewDispatchNoPrompt},
		{name: "step prompt", destination: withPrompt, history: true, want: WorkflowMovePreviewDispatchPrompt},
		{
			name: "move instructions", destination: empty, history: true,
			options: &workflowmove.EntryOptions{Instructions: "check the logs"}, want: WorkflowMovePreviewDispatchPrompt,
		},
		{name: "workflow prompt", destination: empty, workflow: true, history: true, want: WorkflowMovePreviewDispatchPrompt},
		{name: "plan mode", destination: planMode, history: true, want: WorkflowMovePreviewDispatchPrompt},
		{name: "first prompt falls back to the description", destination: empty, description: true, want: WorkflowMovePreviewDispatchPrompt},
		{name: "first prompt without a description", destination: empty, want: WorkflowMovePreviewDispatchNoPrompt},
		{
			name: "session not started yet", session: models.TaskSessionStateCreated, destination: empty,
			history: true, want: WorkflowMovePreviewDispatchPrompt,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			session := *prompted
			if tc.session != "" {
				session.State = tc.session
			}
			input := workflowMovePreviewInput{
				TaskID: "task-1", SourceSession: &session, Sessions: []*models.TaskSession{&session},
				Destination: tc.destination, EntryOptions: tc.options,
				WorkflowHasPrompt: tc.workflow, TaskHasDescription: tc.description,
			}
			if tc.history {
				input.PromptedSessionIDs = map[string]bool{session.ID: true}
			}
			preview := buildWorkflowMovePreview(input)
			if preview.Outcome != WorkflowMovePreviewOutcomeReuseCurrent {
				t.Fatalf("outcome = %q, want reuse_current", preview.Outcome)
			}
			if preview.Dispatch != tc.want {
				t.Fatalf("dispatch = %q, want %q", preview.Dispatch, tc.want)
			}
		})
	}
}

// The service reads prompt history, the task description, and the workflow
// prompt so the preview and the Start agent default match the runtime.
// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3, 006.7
func TestPreviewWorkflowMove_EmptyEntryPromptOnPromptedSession(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-defaults", "session-defaults", "step-source", "incarnation-1")
	session, err := repo.GetTaskSession(ctx, "session-defaults")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session: %v", err)
	}
	if err := repo.SetSessionPrimary(ctx, session.ID); err != nil {
		t.Fatalf("set primary: %v", err)
	}
	steps := newMockStepGetter()
	steps.steps["step-source"] = &wfmodels.WorkflowStep{ID: "step-source", WorkflowID: "wf1", Position: 0}
	steps.steps["step-progress"] = &wfmodels.WorkflowStep{
		ID: "step-progress", WorkflowID: "wf1", Position: 1, Events: autoStartEntry,
	}
	svc := createTestServiceWithAgent(repo, steps, newMockTaskRepo(), &mockAgentManager{})

	firstPrompt := previewForTest(t, svc, "step-progress", nil)
	if firstPrompt.Dispatch != WorkflowMovePreviewDispatchPrompt {
		t.Fatalf("dispatch before any prompt = %q, want prompt from the description fallback", firstPrompt.Dispatch)
	}

	if _, err := repo.ClaimInitialPromptFallback(ctx, session.ID, "incarnation-1"); err != nil {
		t.Fatalf("record prompt history: %v", err)
	}
	prompted := previewForTest(t, svc, "step-progress", nil)
	if prompted.Dispatch != WorkflowMovePreviewDispatchNoPrompt {
		t.Fatalf("dispatch = %q, want no_prompt for an empty entry on a prompted session", prompted.Dispatch)
	}
	if prompted.Defaults == nil || !prompted.Defaults.AutoStart.Known || prompted.Defaults.AutoStart.Enabled {
		t.Fatalf("default auto-start = %+v, want off when the entry sends nothing", prompted.Defaults)
	}

	on, off := true, false
	for _, options := range []*workflowmove.EntryOptions{
		{PlanMode: &on},
		{PlanMode: &on, AutoStart: &off},
	} {
		planned := previewForTest(t, svc, "step-progress", options)
		if planned.Defaults == nil || !planned.Defaults.AutoStart.Known || !planned.Defaults.AutoStart.Enabled {
			t.Fatalf("default auto-start with plan mode on (auto_start %v) = %+v, want on: the plan-mode preamble is a turn",
				options.AutoStart, planned.Defaults)
		}
	}

	steps.workflowPrompts = map[string]string{"wf1": "follow the house rules"}
	withWorkflowPrompt := previewForTest(t, svc, "step-progress", nil)
	if withWorkflowPrompt.Dispatch != WorkflowMovePreviewDispatchPrompt {
		t.Fatalf("dispatch with a workflow prompt = %q, want prompt", withWorkflowPrompt.Dispatch)
	}
}
