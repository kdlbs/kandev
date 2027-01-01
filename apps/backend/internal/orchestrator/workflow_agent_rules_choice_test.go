package orchestrator

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func ruledTaskAndStep() (*models.Task, *wfmodels.WorkflowStep) {
	task := &models.Task{WorkflowID: "wf1", Metadata: map[string]any{
		models.MetaKeyWorkflowInitialAgent: map[string]any{"agent_name": "codex", "workflow_step_id": "start"},
	}}
	step := &wfmodels.WorkflowStep{
		ID: "review", WorkflowID: "wf1", AgentProfileID: "fallback", Events: agentRuleEvents("codex", "ruled"),
	}
	return task, step
}

func TestAgentChosenInMoveOutranksRule(t *testing.T) {
	ctx := t.Context()
	f := newProfileSwitchFixture(t, "reuse", "park")
	replaced, err := models.NewWorkflowAgentOverrides("wf1", []models.WorkflowAgentOverrideBinding{
		{StepID: "review", SourceProfileID: "fallback", ReplacementProfileID: "replacement"},
	})
	require.NoError(t, err)
	chosen, err := models.SetWorkflowStepChoice(replaced, "wf1", "review", "fallback", "picked")
	require.NoError(t, err)
	reset, err := models.SetWorkflowStepChoice(chosen, "wf1", "review", "fallback", "")
	require.NoError(t, err)

	for _, tc := range []struct {
		name      string
		overrides *models.WorkflowAgentOverrides
		want      string
		saved     bool
	}{
		{"creation replacement", replaced, "ruled", false},
		{"chosen", chosen, "picked", true},
		{"reset to workflow default", reset, "ruled", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task, step := ruledTaskAndStep()
			task.WorkflowAgentOverrides = tc.overrides
			got, err := f.svc.resolveWorkflowStepProfileForTask(ctx, task, step)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
			agent := f.svc.buildWorkflowMovePreviewStepAgent(ctx, task, task, step)
			require.Equal(t, tc.want, agent.EffectiveProfileID)
			require.Equal(t, "ruled", agent.BaselineProfileID)
			require.Equal(t, tc.saved, agent.HasSavedChoice)
		})
	}
}

func TestAgentRulesStayAsPinned(t *testing.T) {
	svc := &Service{}
	pin := func(rules ...models.WorkflowProfileSnapshotRule) *models.WorkflowProfileSnapshot {
		return &models.WorkflowProfileSnapshot{WorkflowID: "wf1", DefaultProfileID: "pinned-default",
			Steps: []models.WorkflowProfileSnapshotStep{{StepID: "review", ProfileID: "pinned", AgentRules: rules}}}
	}
	recorded := models.WorkflowProfileSnapshotRule{InitialAgentName: "codex", ProfileID: "pinned-rule"}
	for _, tc := range []struct {
		name     string
		snapshot *models.WorkflowProfileSnapshot
		stepID   string
		events   wfmodels.StepEvents
		want     string
	}{
		{"rule edited", pin(recorded), "review", agentRuleEvents("codex", "edited"), "pinned-rule"},
		{"rule removed", pin(recorded), "review", wfmodels.StepEvents{}, "pinned-rule"},
		{"rule added", pin(), "review", agentRuleEvents("codex", "edited"), "pinned"},
		{"step added", pin(recorded), "added", agentRuleEvents("codex", "edited"), "edited"},
		{"unpinned", nil, "review", agentRuleEvents("codex", "edited"), "edited"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task, step := ruledTaskAndStep()
			task.WorkflowProfileSnapshot = tc.snapshot
			step.ID, step.Events = tc.stepID, tc.events
			got, err := svc.resolveWorkflowStepProfileForTask(t.Context(), task, step)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
