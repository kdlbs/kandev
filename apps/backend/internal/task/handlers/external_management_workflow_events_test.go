package handlers

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	workflowcontroller "github.com/kdlbs/kandev/apps/backend/internal/workflow/controller"
)

type externalManagementStepEventRecorder struct {
	subjects []string
}

func (r *externalManagementStepEventRecorder) Publish(_ context.Context, subject string, _ *bus.Event) error {
	r.subjects = append(r.subjects, subject)
	return nil
}

func TestExternalManagementWorkflowMutationsPublishNativeStepEvents(t *testing.T) {
	fixture := newExternalManagementWorkflowFixture(t)
	recorder := &externalManagementStepEventRecorder{}
	fixture.resources = NewExternalManagementResources(
		fixture.resources.tasks, fixture.resources.workflows, recorder,
	)
	ctx := externalManagementContext()
	binding := externalWorkspaceManagementBinding("ws-owned", "workspaces", "configure_execution", "delete")

	first, err := fixture.resources.CreateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", workflowcontroller.CreateStepRequest{
		Name: "Ready", Color: "blue",
	})
	require.NoError(t, err)
	second, err := fixture.resources.CreateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", workflowcontroller.CreateStepRequest{
		Name: "Doing", Color: "green",
	})
	require.NoError(t, err)

	name := "Ready to start"
	_, err = fixture.resources.UpdateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", first.Step.ID,
		workflowcontroller.UpdateStepRequest{Name: &name})
	require.NoError(t, err)
	require.NoError(t, fixture.resources.ReorderWorkflowSteps(ctx, binding, "ws-owned", "wf-owned", []string{
		second.Step.ID, first.Step.ID,
	}))
	require.NoError(t, fixture.resources.DeleteWorkflowStep(ctx, binding, "ws-owned", "wf-owned", second.Step.ID))

	require.Equal(t, []string{
		"workflow_step.created", "workflow_step.created", "workflow_step.updated",
		"workflow_step.updated", "workflow_step.updated", "workflow_step.deleted",
	}, recorder.subjects)
}
