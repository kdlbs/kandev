package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

func TestAuthorizeTaskWorkspaceScopeChecksCanonicalWorkspaceAndNativeScope(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := ctxAs("user-a")
	seedExternalTaskWorkspace(t, repo, "ws-owned", "user-a", "wf-owned", "task-owned")
	seedExternalTaskWorkspace(t, repo, "ws-viewer", "user-b", "wf-viewer", "task-viewer")
	if err := repo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: "ws-viewer", UserID: "user-a", Role: "viewer", AddedBy: "user-b",
	}); err != nil {
		t.Fatalf("add viewer membership: %v", err)
	}
	seedExternalTaskWorkspace(t, repo, "ws-foreign", "user-b", "wf-foreign", "task-foreign")

	if err := svc.AuthorizeTaskWorkspaceScope(ctx, "task-owned", "ws-owned", authz.ScopeTaskWrite); err != nil {
		t.Fatalf("authorize canonical workspace: %v", err)
	}
	if err := svc.AuthorizeTaskWorkspaceScope(ctx, "task-owned", "ws-viewer", authz.ScopeTaskWrite); !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("authorize mismatched route workspace = %v, want not found", err)
	}
	if err := svc.AuthorizeTaskWorkspaceScope(ctx, "task-viewer", "ws-viewer", authz.ScopeTaskWrite); !errors.Is(err, ErrForbidden) {
		t.Fatalf("authorize visible viewer workspace = %v, want forbidden", err)
	}
	if err := svc.AuthorizeTaskWorkspaceScope(ctx, "task-foreign", "ws-foreign", authz.ScopeTaskWrite); !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("authorize inaccessible task = %v, want not found", err)
	}
}

func seedExternalTaskWorkspace(
	t *testing.T,
	repo interface {
		CreateWorkspace(context.Context, *models.Workspace) error
		CreateWorkflow(context.Context, *models.Workflow) error
		CreateTask(context.Context, *models.Task) error
	},
	workspaceID, ownerID, workflowID, taskID string,
) {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: workspaceID, Name: workspaceID, OwnerID: ownerID}); err != nil {
		t.Fatalf("create workspace %s: %v", workspaceID, err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: workflowID, WorkspaceID: workspaceID, Name: workflowID}); err != nil {
		t.Fatalf("create workflow %s: %v", workflowID, err)
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: workspaceID, WorkflowID: workflowID,
		Title: taskID, State: v1.TaskStateCreated, Priority: "medium",
	}); err != nil {
		t.Fatalf("create task %s: %v", taskID, err)
	}
}
