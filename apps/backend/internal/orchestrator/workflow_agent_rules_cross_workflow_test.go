package orchestrator

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// Preview and preflight see the task while it still names its old workflow.
func TestAgentRuleCrossWorkflowMove(t *testing.T) {
	ctx := t.Context()
	f := newProfileSwitchFixture(t, "reuse", "park")
	now := time.Now()
	require.NoError(t, f.repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf2", WorkspaceID: "ws1", Name: "Other", CreatedAt: now, UpdatedAt: now}))
	source, target := registerCompletingStepLifecycle(t, f)
	target.CompleteTaskOnEnter = false
	target.WorkflowID = "wf2"
	target.AgentProfileID = "fallback"
	target.Events = agentRuleEvents("codex", "winner")
	require.NoError(t, f.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowInitialAgent,
		models.WorkflowInitialAgent{AgentName: "codex", WorkflowStepID: source.ID}))
	f.svc.SetWorkflowRuleProfiles(ruleProfiles{"winner": {DeletedAt: &now}, "fallback": {Enabled: true}})
	task, err := f.repo.GetTask(ctx, "t1")
	require.NoError(t, err)

	preview, err := f.svc.previewStepAgentProfile(ctx, target, task, false)
	require.NoError(t, err)
	require.Equal(t, "winner", preview)
	require.ErrorContains(t, f.svc.PreflightWorkflowStepMove(ctx, "t1", f.current, target), "unavailable")

	task.WorkflowID, task.WorkflowStepID = "wf2", target.ID
	entered, err := f.svc.resolveStepAgentProfileForTask(ctx, task, target)
	require.NoError(t, err)
	require.Equal(t, preview, entered)
}
