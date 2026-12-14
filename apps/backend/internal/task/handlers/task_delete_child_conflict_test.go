package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestHandleNotFound_TaskDeleteChildConflictHidesCompensationError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	conflict := &service.TaskDeleteChildWorkspaceConflictError{
		ChildID: "child-a",
		Reason:  service.TaskDeleteChildWorkspaceChanged,
	}
	err := errors.Join(
		fmt.Errorf("normalize child: %w", conflict),
		sqlite.ErrTaskNotFound,
		errors.New("compensation failed: private database details"),
	)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)

	handleNotFound(ctx, newTestLogger(t), err, "task not deleted")

	require.Equal(t, http.StatusConflict, rec.Code)
	require.JSONEq(t, `{"error":"`+conflict.Error()+`","error_code":"task_delete_child_workspace_changed","child_task_id":"child-a","reason":"child_workspace_changed"}`, rec.Body.String())
	require.NotContains(t, rec.Body.String(), "private database details")
}

type childConflictDeleteWSRepo struct {
	*wsTaskRepo
	deleteErr error
}

func (r *childConflictDeleteWSRepo) DeleteTaskWithVacatedStep(context.Context, string) (string, error) {
	return "", r.deleteErr
}

func (r *childConflictDeleteWSRepo) DeleteTask(context.Context, string) error {
	return r.deleteErr
}

func TestWSDeleteTaskJoinedChildConflictKeepsDetails(t *testing.T) {
	conflict := &service.TaskDeleteChildWorkspaceConflictError{
		ChildID: "child-a",
		Reason:  service.TaskDeleteChildDeleted,
	}
	repo := &childConflictDeleteWSRepo{
		wsTaskRepo: &wsTaskRepo{},
		deleteErr: errors.Join(
			fmt.Errorf("normalize child: %w", conflict),
			sqlite.ErrTaskNotFound,
			errors.New("compensation failed: private database details"),
		),
	}
	log := newTestLogger(t)
	h := &TaskHandlers{service: newChildConflictDeleteService(t, log, repo), logger: log}
	ctx := asUser("user-b")
	preview, err := h.service.TaskDeletePreflight(ctx, []string{"task-b"}, false, false)
	require.NoError(t, err)

	resp, err := h.wsDeleteTask(ctx, wsWorkflowRequest(t, ws.ActionTaskDelete, map[string]any{
		"id": "task-b", "confirmation_id": preview.ConfirmationID,
	}))

	require.NoError(t, err)
	payload := wsWorkflowError(t, resp)
	require.Equal(t, string(ws.ErrorCodeConflict), payload.Code)
	require.Equal(t, conflict.Error(), payload.Message)
	require.Equal(t, service.TaskDeleteChildWorkspaceConflictErrorCode, payload.Details["error_code"])
	require.Equal(t, "child-a", payload.Details["child_task_id"])
	require.Equal(t, string(service.TaskDeleteChildDeleted), payload.Details["reason"])
	require.NotContains(t, payload.Message, "private database details")
}

func newChildConflictDeleteService(
	t *testing.T,
	log *logger.Logger,
	repo *childConflictDeleteWSRepo,
) *service.Service {
	t.Helper()
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorktreeCleanup(authzDeleteCleanup{})
	return svc
}
