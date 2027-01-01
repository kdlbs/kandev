package orchestrator

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func TestMissingSignalLeavesChangedWorkflowSourceUnsettled(t *testing.T) {
	t.Run("changed step", func(t *testing.T) {
		f := newMissingSignalFixture(t, "changed-step")
		f.installStep(t, &wfmodels.WorkflowStep{
			ID: "signal-step-b", WorkflowID: "wf1", Position: 2,
			UpdatedAt:                 time.Date(2026, 10, 9, 12, 5, 0, 0, time.UTC),
			AutoAdvanceRequiresSignal: true,
			Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{
				Type: wfmodels.OnTurnCompleteMoveToStep, Config: map[string]interface{}{"step_id": missingSignalNext},
			}}},
		})
		_, err := f.repo.DB().ExecContext(f.ctx,
			`UPDATE tasks SET workflow_step_id = ? WHERE id = ?`, "signal-step-b", f.taskID)
		require.NoError(t, err)

		require.False(t, f.endTurn(t))
		f.requireReceipt(t, "")
		session, err := f.repo.GetTaskSession(f.ctx, f.session.ID)
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	})

	t.Run("changed entry on the same step", func(t *testing.T) {
		f := newMissingSignalFixture(t, "changed-entry")
		_, err := f.repo.DB().ExecContext(f.ctx, `
			UPDATE task_session_turns
			SET metadata = json_set(COALESCE(metadata, '{}'), '$.workflow_step_transition_id_at_start', 999)
			WHERE id = ?`, f.effect.TurnID)
		require.NoError(t, err)

		require.False(t, f.endTurn(t))
		f.requireReceipt(t, "")
		session, err := f.repo.GetTaskSession(f.ctx, f.session.ID)
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	})
}
