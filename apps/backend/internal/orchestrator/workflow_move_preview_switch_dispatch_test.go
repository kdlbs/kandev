package orchestrator

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// A profile switch launches the new agent on the step prompt even when the
// step does not auto-start, so the preview predicts that prompt.
// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3, 006.7
func TestBuildWorkflowMovePreview_ProfileSwitchPredictsStepPrompt(t *testing.T) {
	current := &models.TaskSession{
		ID: "session-current", TaskID: "task-1", AgentProfileID: "profile-a",
		State: models.TaskSessionStateWaitingForInput, IsPrimary: true,
	}
	review := &wfmodels.WorkflowStep{ID: "step-review", Prompt: "review it"}
	input := func(destination *wfmodels.WorkflowStep, options *workflowmove.EntryOptions) workflowMovePreviewInput {
		return workflowMovePreviewInput{
			TaskID: "task-1", SourceSession: current, Sessions: []*models.TaskSession{current},
			Destination: destination, TargetProfileID: "profile-b",
			StartPolicy: models.WorkflowProfileSessionStartPolicyReuse, EntryOptions: options,
		}
	}

	cases := []struct {
		name        string
		destination *wfmodels.WorkflowStep
		options     *workflowmove.EntryOptions
		want        WorkflowMovePreviewDispatch
	}{
		{name: "switch launches", destination: review, want: WorkflowMovePreviewDispatchPrompt},
		{
			name:        "auto-start turned off",
			destination: workflowmove.OverlayStep(review, &workflowmove.EntryOptions{AutoStart: boolPtrForTest(false)}),
			want:        WorkflowMovePreviewDispatchNoPrompt,
		},
		{
			name:        "step prompt skipped",
			destination: review,
			options:     &workflowmove.EntryOptions{SkipStepPrompt: true},
			want:        WorkflowMovePreviewDispatchNoPrompt,
		},
		{name: "no step prompt", destination: &wfmodels.WorkflowStep{ID: "step-done"}, want: WorkflowMovePreviewDispatchNoPrompt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			preview := buildWorkflowMovePreview(input(tc.destination, tc.options))
			if preview.Outcome != WorkflowMovePreviewOutcomeCreateNew {
				t.Fatalf("outcome = %q, want create_new", preview.Outcome)
			}
			if preview.Dispatch != tc.want {
				t.Fatalf("dispatch = %q, want %q", preview.Dispatch, tc.want)
			}
		})
	}
}

// Without a profile switch, a step that does not auto-start sends no prompt.
func TestBuildWorkflowMovePreview_SameSessionWithoutAutoStartSendsNoPrompt(t *testing.T) {
	current := &models.TaskSession{
		ID: "session-current", TaskID: "task-1", AgentProfileID: "profile-a",
		State: models.TaskSessionStateWaitingForInput, IsPrimary: true,
	}
	preview := buildWorkflowMovePreview(workflowMovePreviewInput{
		TaskID: "task-1", SourceSession: current, Sessions: []*models.TaskSession{current},
		Destination: &wfmodels.WorkflowStep{ID: "step-review", Prompt: "review it"},
	})
	if preview.Outcome != WorkflowMovePreviewOutcomeReuseCurrent || preview.Dispatch != WorkflowMovePreviewDispatchNoPrompt {
		t.Fatalf("outcome/dispatch = %q/%q, want reuse_current/no_prompt", preview.Outcome, preview.Dispatch)
	}
}

// Start agent's default names a session switch as its only cause.
// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.10
func TestPreviewDefaults_AutoStartNamesSessionSwitch(t *testing.T) {
	current := &models.TaskSession{
		ID: "session-current", TaskID: "task-1", AgentProfileID: "profile-a",
		State: models.TaskSessionStateWaitingForInput, IsPrimary: true,
	}
	review := &wfmodels.WorkflowStep{ID: "step-review", Prompt: "review it"}
	autoStart := &wfmodels.WorkflowStep{ID: "step-implement", Prompt: "implement it",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}}}
	for _, tc := range []struct {
		name        string
		destination *wfmodels.WorkflowStep
		want        string
	}{
		{name: "switch only", destination: review, want: WorkflowMovePreviewToggleReasonSessionSwitch},
		{name: "step auto-starts", destination: autoStart},
	} {
		t.Run(tc.name, func(t *testing.T) {
			preview := buildWorkflowMovePreview(workflowMovePreviewInput{
				TaskID: "task-1", SourceSession: current, Sessions: []*models.TaskSession{current},
				Destination: tc.destination, TargetProfileID: "profile-b",
				StartPolicy: models.WorkflowProfileSessionStartPolicyReuse,
			})
			defaults := previewDefaultsFrom(preview, preview, tc.destination)
			if !defaults.AutoStart.Enabled || defaults.AutoStart.Reason != tc.want {
				t.Fatalf("auto_start = %+v, want on with reason %q", defaults.AutoStart, tc.want)
			}
		})
	}
}
