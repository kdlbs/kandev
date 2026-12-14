package handlers

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	workflowcontroller "github.com/kdlbs/kandev/apps/backend/internal/workflow/controller"
	"github.com/stretchr/testify/require"
)

func TestExternalMaintainerAuthorshipKeepsGrantAndOwnerBoundaries(t *testing.T) {
	f := newExternalManagementWorkflowFixture(t)
	ctx := externalManagementContext()
	require.NoError(t, f.taskRepo.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{WorkspaceID: "ws-viewer", UserID: "user-a", Role: "maintainer"}))
	binding := externalWorkspaceManagementBinding("ws-viewer", "workspaces")
	name := "Maintained workspace"
	_, err := f.resources.UpdateWorkspace(ctx, binding, "ws-viewer", &service.UpdateWorkspaceRequest{Name: &name})
	require.NoError(t, err)
	_, err = f.resources.CreateWorkflowStep(ctx, binding, "ws-viewer", "wf-viewer", workflowcontroller.CreateStepRequest{Name: "New step", Color: "gray"})
	require.NoError(t, err)
	executor := "new-executor"
	_, err = f.resources.UpdateWorkspace(ctx, binding, "ws-viewer", &service.UpdateWorkspaceRequest{DefaultExecutorID: &executor})
	require.ErrorIs(t, err, ErrExternalManagementForbidden)
	binding.ManagementGrants = append(binding.ManagementGrants, "configure_execution", "delete")
	_, err = f.resources.UpdateWorkspace(ctx, binding, "ws-viewer", &service.UpdateWorkspaceRequest{DefaultExecutorID: &executor})
	require.NoError(t, err)
	unit := "new-unit"
	_, err = f.resources.UpdateWorkspace(ctx, binding, "ws-viewer", &service.UpdateWorkspaceRequest{Name: &unit, UnitID: &unit})
	require.ErrorIs(t, err, service.ErrForbidden)
	require.ErrorIs(t, f.resources.DeleteWorkspace(ctx, binding, "ws-viewer", name), service.ErrForbidden)
	stored, err := f.taskRepo.GetWorkspace(t.Context(), "ws-viewer")
	require.NoError(t, err)
	require.Equal(t, name, stored.Name)
	binding.ManagementGrants = nil
	_, err = f.resources.CreateWorkflowStep(ctx, binding, "ws-viewer", "wf-viewer", workflowcontroller.CreateStepRequest{Name: "Denied", Color: "gray"})
	require.ErrorIs(t, err, ErrExternalManagementForbidden)
}
