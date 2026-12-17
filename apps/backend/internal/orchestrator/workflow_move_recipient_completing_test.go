package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5: entering a final completing step
// with no agent work keeps the current session instead of following the
// workflow default profile, so the passthrough check and the preview use the
// current session as the recipient, in both directions.
func TestMoveRecipientPassthrough_CompletingEntryKeepsTheCurrentSession(t *testing.T) {
	for name, currentPassthrough := range map[string]bool{"cli current, acp default": true, "acp current, cli default": false} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedSession(t, repo, "t1", "s-current", "step1")
			current, err := repo.GetTaskSession(ctx, "s-current")
			require.NoError(t, err)
			current.IsPassthrough = currentPassthrough
			current.AgentProfileID = "profile-current"
			require.NoError(t, repo.UpdateTaskSession(ctx, current))

			getter := newMockStepGetter()
			getter.workflowAgentProfileID = "profile-default"
			done := &wfmodels.WorkflowStep{ID: "step-done", WorkflowID: "wf1", Position: 5, CompleteTaskOnEnter: true}
			getter.steps[done.ID] = done
			agentMgr := &mockAgentManager{isPassthrough: !currentPassthrough}
			svc := createTestServiceWithAgent(repo, getter, newMockTaskRepo(), agentMgr)
			task, err := repo.GetTask(ctx, "t1")
			require.NoError(t, err)

			passthrough, err := svc.MoveRecipientPassthrough(ctx, task, current, done)
			require.NoError(t, err)
			require.Equal(t, currentPassthrough, passthrough, "the check used the workflow default instead of the kept session")

			preview, err := svc.PreviewWorkflowMove(ctx, WorkflowMovePreviewRequest{
				TaskID: "t1", WorkflowID: "wf1", WorkflowStepID: done.ID,
			})
			require.NoError(t, err)
			require.NotNil(t, preview.Recipient)
			require.Equal(t, "s-current", preview.Recipient.SessionID, "the preview routed the completing entry to a new session")
		})
	}
}
