package controller

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/workflow/models"
)

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14
func TestCreateStepRefusesPullSourceDeletedAfterValidation(t *testing.T) {
	controller, svc, repo := newSessionTargetRaceController(t)
	ctx := context.Background()
	interleaveOnce(svc, func() { require.NoError(t, controller.DeleteStep(ctx, "source")) })

	pull := "source"
	_, err := controller.CreateStep(ctx, CreateStepRequest{
		WorkflowID: "wf", Name: "Dependent", Position: intPtr(2), PullFromStepID: &pull,
	})
	require.ErrorIs(t, err, models.ErrWorkflowStepNotFound)

	steps, err := repo.ListStepsByWorkflow(ctx, "wf")
	require.NoError(t, err)
	require.Len(t, steps, 1)
	require.Equal(t, "other", steps[0].ID)
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14
func TestUpdateStepRefusesPullSourceDeletedAfterValidation(t *testing.T) {
	controller, svc, repo := newSessionTargetRaceController(t)
	ctx := context.Background()
	interleaveOnce(svc, func() { require.NoError(t, controller.DeleteStep(ctx, "source")) })

	pull := "source"
	_, err := controller.UpdateStep(ctx, UpdateStepRequest{ID: "other", PullFromStepID: &pull})
	require.ErrorIs(t, err, models.ErrWorkflowStepNotFound)

	stored, err := repo.GetStep(ctx, "other")
	require.NoError(t, err)
	require.Empty(t, stored.PullFromStepID, "the refused update must not restore the deleted pull source")
}
