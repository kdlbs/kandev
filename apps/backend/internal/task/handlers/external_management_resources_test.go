package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/service"
)

func externalManagementContext() context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{
		UserID: "user-a",
		Role:   authn.RoleMember,
	})
}

func TestExternalUnarchiveKeepsContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/workspaces/ws-1/tasks/task-1/unarchive", nil)

	(&TaskHandlers{}).writeExternalTaskMutationError(ctx, service.ErrArchiveCleanupStillRunning)

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
	require.JSONEq(t, `{"error":"task restore is unavailable"}`, recorder.Body.String())
}

func TestExternalManagementWorkspaceAdmissionUsesReachGrantsAndExecutionOptIn(t *testing.T) {
	fixture := newExternalTaskAdmissionFixture(t)
	resources := NewExternalManagementResources(fixture.handler.service, nil)
	ctx := externalManagementContext()

	t.Run("workspace family is required", func(t *testing.T) {
		binding := authn.ExternalAgentBinding{
			WorkspaceMode: authn.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs:  []string{"ws-owned"},
			Access:        "manage",
		}
		_, err := resources.GetWorkspace(ctx, binding, "ws-owned")
		require.ErrorIs(t, err, ErrExternalManagementForbidden)
	})

	t.Run("selected reach hides an unselected workspace", func(t *testing.T) {
		binding := authn.ExternalAgentBinding{
			WorkspaceMode:    authn.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs:     []string{"ws-viewer"},
			Access:           "manage",
			ManagementGrants: []string{"workspaces"},
		}
		_, err := resources.GetWorkspace(ctx, binding, "ws-owned")
		require.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)
	})

	t.Run("execution defaults require configure_execution", func(t *testing.T) {
		binding := authn.ExternalAgentBinding{
			WorkspaceMode:    authn.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs:     []string{"ws-owned"},
			Access:           "manage",
			ManagementGrants: []string{"workspaces"},
		}
		defaultExecutor := "executor-new"
		_, err := resources.UpdateWorkspace(ctx, binding, "ws-owned", &service.UpdateWorkspaceRequest{
			DefaultExecutorID: &defaultExecutor,
		})
		require.ErrorIs(t, err, ErrExternalManagementForbidden)
		workspace, getErr := fixture.handler.service.GetWorkspace(ctx, "ws-owned")
		require.NoError(t, getErr)
		require.Nil(t, workspace.DefaultExecutorID)
	})

	t.Run("execution defaults update when opted in", func(t *testing.T) {
		binding := authn.ExternalAgentBinding{
			WorkspaceMode:    authn.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs:     []string{"ws-owned"},
			Access:           "manage",
			ManagementGrants: []string{"workspaces", "configure_execution"},
		}
		defaultExecutor := "executor-new"
		workspace, err := resources.UpdateWorkspace(ctx, binding, "ws-owned", &service.UpdateWorkspaceRequest{
			DefaultExecutorID: &defaultExecutor,
		})
		require.NoError(t, err)
		require.Equal(t, &defaultExecutor, workspace.DefaultExecutorID)
	})

	t.Run("workspace creation requires all accessible reach", func(t *testing.T) {
		binding := authn.ExternalAgentBinding{
			WorkspaceMode:    authn.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs:     []string{"ws-owned"},
			Access:           "manage",
			ManagementGrants: []string{"workspaces"},
		}
		_, err := resources.CreateWorkspace(ctx, binding, &service.CreateWorkspaceRequest{Name: "Denied"})
		require.ErrorIs(t, err, ErrExternalManagementForbidden)
	})

	t.Run("all accessible creation uses the authenticated owner", func(t *testing.T) {
		fixture.handler.service.SetWorkspaceBootstrapper(fixture.repo)
		binding := authn.ExternalAgentBinding{
			WorkspaceMode:    authn.ExternalAgentWorkspaceModeAllAccessible,
			Access:           "manage",
			ManagementGrants: []string{"workspaces"},
		}
		workspace, err := resources.CreateWorkspace(ctx, binding, &service.CreateWorkspaceRequest{
			Name:    "Created by external manager",
			OwnerID: "forged-owner",
		})
		require.NoError(t, err)
		require.Equal(t, "user-a", workspace.OwnerID)
		require.NotEmpty(t, workspace.ID)
	})

	t.Run("workspace deletion requires delete and the exact current name", func(t *testing.T) {
		binding := authn.ExternalAgentBinding{
			WorkspaceMode:    authn.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs:     []string{"ws-owned"},
			Access:           "manage",
			ManagementGrants: []string{"workspaces"},
		}
		err := resources.DeleteWorkspace(ctx, binding, "ws-owned", "Owned")
		require.ErrorIs(t, err, ErrExternalManagementForbidden)
		binding.ManagementGrants = []string{"workspaces", "delete"}
		err = resources.DeleteWorkspace(ctx, binding, "ws-owned", "stale name")
		require.ErrorIs(t, err, service.ErrWorkspaceConfirmNameMismatch)
		workspace, getErr := fixture.handler.service.GetWorkspace(ctx, "ws-owned")
		require.NoError(t, getErr)
		require.Equal(t, "Owned", workspace.Name)
		binding.WorkspaceIDs = append(binding.WorkspaceIDs, "ws-other-owned")
		err = resources.DeleteWorkspace(ctx, binding, "ws-other-owned", "Other owned")
		require.NoError(t, err)
		_, getErr = fixture.handler.service.GetWorkspace(ctx, "ws-other-owned")
		require.ErrorIs(t, getErr, repoerrors.ErrWorkspaceNotFound)
	})

	t.Run("workspace patch version is passed to the native fence", func(t *testing.T) {
		binding := authn.ExternalAgentBinding{
			WorkspaceMode:    authn.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs:     []string{"ws-owned"},
			Access:           "manage",
			ManagementGrants: []string{"workspaces"},
		}
		workspace, err := fixture.repo.GetWorkspace(context.Background(), "ws-owned")
		require.NoError(t, err)
		stale := workspace.UpdatedAt.Add(-time.Second)
		name := "Stale rename"
		_, err = resources.UpdateWorkspace(ctx, binding, "ws-owned", &service.UpdateWorkspaceRequest{
			ExpectedUpdatedAt: &stale,
			Name:              &name,
		})
		require.ErrorIs(t, err, repoerrors.ErrTaskVersionConflict)
		unchanged, getErr := fixture.handler.service.GetWorkspace(ctx, "ws-owned")
		require.NoError(t, getErr)
		require.Equal(t, "Owned", unchanged.Name)
	})
}

func TestExternalManagementWorkflowPathAndCreationUseNativeWorkspaceRules(t *testing.T) {
	fixture := newExternalTaskAdmissionFixture(t)
	resources := NewExternalManagementResources(fixture.handler.service, nil)
	ctx := externalManagementContext()
	binding := authn.ExternalAgentBinding{
		WorkspaceMode:    authn.ExternalAgentWorkspaceModeSelected,
		WorkspaceIDs:     []string{"ws-owned"},
		Access:           "manage",
		ManagementGrants: []string{"workspaces"},
	}

	if _, err := resources.GetWorkflow(ctx, binding, "ws-owned", "wf-viewer"); !errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
		t.Fatalf("workflow under wrong workspace path = %v, want not found", err)
	}
	workflow, err := resources.CreateWorkflow(ctx, binding, "ws-owned", &service.CreateWorkflowRequest{
		WorkspaceID: "ws-viewer",
		Name:        "Plain workflow",
		Hidden:      true,
	})
	require.NoError(t, err)
	require.Equal(t, "ws-owned", workflow.WorkspaceID)
	require.False(t, workflow.Hidden)
	require.Equal(t, "Plain workflow", workflow.Name)
	prompt := "Configure the workflow execution."
	_, err = resources.UpdateWorkflow(ctx, binding, "ws-owned", workflow.ID, &service.UpdateWorkflowRequest{
		Prompt: &prompt,
	})
	require.ErrorIs(t, err, ErrExternalManagementForbidden)
	unchanged, err := resources.GetWorkflow(ctx, binding, "ws-owned", workflow.ID)
	require.NoError(t, err)
	require.Empty(t, unchanged.Prompt)

	binding.ManagementGrants = []string{"workspaces", "configure_execution"}
	updated, err := resources.UpdateWorkflow(ctx, binding, "ws-owned", workflow.ID, &service.UpdateWorkflowRequest{
		Prompt: &prompt,
	})
	require.NoError(t, err)
	require.Equal(t, prompt, updated.Prompt)
	stale := workflow.UpdatedAt
	name := "Stale workflow rename"
	_, err = resources.UpdateWorkflow(ctx, binding, "ws-owned", workflow.ID, &service.UpdateWorkflowRequest{
		ExpectedUpdatedAt: &stale,
		Name:              &name,
	})
	require.ErrorIs(t, err, repoerrors.ErrTaskVersionConflict)
	unchanged, err = resources.GetWorkflow(ctx, binding, "ws-owned", workflow.ID)
	require.NoError(t, err)
	require.Equal(t, "Plain workflow", unchanged.Name)
	err = resources.DeleteWorkflow(ctx, binding, "ws-owned", workflow.ID)
	require.ErrorIs(t, err, ErrExternalManagementForbidden)
	binding.ManagementGrants = []string{"workspaces", "configure_execution", "delete"}
	err = resources.DeleteWorkflow(ctx, binding, "ws-owned", workflow.ID)
	require.NoError(t, err)
	_, err = resources.GetWorkflow(ctx, binding, "ws-owned", workflow.ID)
	require.Error(t, err)
}
