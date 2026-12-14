package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestCoordinatorPromptRetainsSharedSecretAdmission(t *testing.T) {
	svc, _, repo := createTestService(t)
	require.NoError(t, repo.CreateWorkspace(context.Background(), &models.Workspace{ID: "mcp-ws", Name: "MCP", OwnerID: "owner"}))
	require.NoError(t, repo.CreateTask(context.Background(), &models.Task{ID: "mcp-coordinator", WorkspaceID: "mcp-ws", Origin: models.TaskOriginCoordinator, Title: "Coordinator", State: v1.TaskStateCreated, Priority: "medium"}))
	denied := true
	svc.SetSharedSecretUseChecker(func(context.Context, string, string) error {
		if denied {
			return errors.New("revoked Shared credential")
		}
		return nil
	})
	require.ErrorIs(t, svc.AuthorizeTaskPromptScope(ctxAs("owner"), "mcp-coordinator"), ErrSharedSecretNotPermitted)
	require.NoError(t, svc.AuthorizeTaskAccess(ctxAs("owner"), "mcp-coordinator"), "read access stays independent")
	denied = false
	require.NoError(t, svc.AuthorizeTaskPromptScope(ctxAs("owner"), "mcp-coordinator"))
}
