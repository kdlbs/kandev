package handlers

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestStepCompleteOnStepWithAgentRules(t *testing.T) {
	for _, test := range []struct {
		name        string
		initialStep string
		accepted    bool
	}{
		{name: "task started on the step", initialStep: "step-a", accepted: true},
		{name: "task entered the step without an owner", initialStep: "backlog"},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc, repo, workflowCtrl, workflowRepo := newTestTaskServiceWithWorkflow(t)
			seedStepCompleteTarget(t, repo, "task", "session", "step-a", models.TaskSessionStateRunning)
			createStepCompleteRecoveryTurn(t, repo, "turn-1", "task", "session")
			require.NoError(t, repo.CreateWorkflow(t.Context(), &models.Workflow{ID: "workflow", WorkspaceID: "ws-step-complete", Name: "Board"}))
			require.NoError(t, workflowRepo.CreateStep(t.Context(), &wfmodels.WorkflowStep{
				ID: "step-a", WorkflowID: "workflow", Name: "Build", Position: 1,
				Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{
					Type: wfmodels.OnEnterSelectAgentProfile,
					Config: map[string]any{"rules": []any{map[string]any{
						"initial_agent_name": "codex", "agent_profile_id": "claude-profile",
					}}},
				}}},
			}))
			_, err := repo.DB().Exec(`UPDATE tasks SET workflow_id='workflow' WHERE id='task'`)
			require.NoError(t, err)
			require.NoError(t, repo.SetTaskMetadataKey(t.Context(), "task", models.MetaKeyWorkflowInitialAgent,
				models.WorkflowInitialAgent{AgentName: "codex", WorkflowStepID: test.initialStep}))
			h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
			h.workflowCtrl = workflowCtrl

			payload := sendStepComplete(t, h, "task", "session", "done", "")
			if test.accepted {
				require.Equal(t, true, payload["accepted"], "response: %v", payload)
				return
			}
			require.Equal(t, stepCompletionOwnerUnavailableMessage, payload["message"])
		})
	}
}
