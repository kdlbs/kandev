package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/task/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/completion"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
)

// captureUpdateTaskRepo backs the update-task tests: it serves a task with an
// attached repository and records committed replacements.
type captureUpdateTaskRepo struct {
	mockRepository
	deleteReposCalled bool
	replacementRows   []*models.TaskRepository
	metadata          map[string]interface{}
	executorProfile   *models.ExecutorProfile
}

func (m *captureUpdateTaskRepo) GetTask(_ context.Context, id string) (*models.Task, error) {
	return &models.Task{
		ID:          id,
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		Title:       "Old title",
		State:       v1.TaskStateTODO,
		Metadata:    m.metadata,
	}, nil
}

func (*captureUpdateTaskRepo) GetWorkspace(_ context.Context, id string) (*models.Workspace, error) {
	return &models.Workspace{ID: id, OwnerID: "alice"}, nil
}

func (m *captureUpdateTaskRepo) GetExecutorProfile(_ context.Context, id string) (*models.ExecutorProfile, error) {
	if m.executorProfile == nil || m.executorProfile.ID != id {
		return nil, repoerrors.ErrExecutorProfileNotFound
	}
	return m.executorProfile, nil
}

// These mapper tests exercise title-only updates or association-only replacement.
func (m *captureUpdateTaskRepo) UpdateTaskFieldsWithParentAdmission(ctx context.Context, id string, update models.TaskFieldUpdate, _ repository.TaskParentValidator) (*models.TaskFieldUpdateResult, error) {
	if update.Description != nil || update.Priority != nil || update.State != nil || update.WorkflowStepID != nil || update.Position != nil || update.ParentID != nil || update.AssigneeUserID != nil || update.Metadata != nil {
		return nil, errors.New("unsupported field in association mapper fixture")
	}
	task, err := m.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	result := &models.TaskFieldUpdateResult{Task: task, PriorState: task.State, PriorWorkflowStepID: task.WorkflowStepID}
	if update.Title != nil {
		task.Title = *update.Title
	}
	return result, nil
}

func (m *captureUpdateTaskRepo) UpdateTaskFieldsWithParentAdmissionAndCompletionAdmission(
	ctx context.Context,
	id string,
	update models.TaskFieldUpdate,
	validate repository.TaskParentValidator,
	_ *completion.Admission,
) (*models.TaskFieldUpdateResult, error) {
	return m.UpdateTaskFieldsWithParentAdmission(ctx, id, update, validate)
}

func (m *captureUpdateTaskRepo) DeleteTaskRepositoriesByTask(_ context.Context, _ string) error {
	m.deleteReposCalled = true
	return nil
}

func (m *captureUpdateTaskRepo) ReplaceTaskRepositories(ctx context.Context, taskID string, build func(models.TaskRepositoryReplacementSnapshot) ([]*models.TaskRepository, error)) ([]*models.TaskRepository, error) {
	prior, err := m.ListTaskRepositories(ctx, taskID)
	if err != nil {
		return nil, err
	}
	rows, err := build(models.TaskRepositoryReplacementSnapshot{Repositories: prior})
	if err != nil {
		return nil, err
	}
	m.replacementRows = rows
	m.deleteReposCalled = true
	return rows, nil
}

func (m *captureUpdateTaskRepo) ListTaskRepositories(_ context.Context, taskID string) ([]*models.TaskRepository, error) {
	if m.deleteReposCalled {
		return m.replacementRows, nil
	}
	return []*models.TaskRepository{
		{ID: "tr-1", TaskID: taskID, RepositoryID: "repo-1", BaseBranch: "main"},
	}, nil
}

func newUpdateTaskHandlers(t *testing.T) (*TaskHandlers, *captureUpdateTaskRepo) {
	t.Helper()
	log := newTestLogger(t)
	repo := &captureUpdateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	return &TaskHandlers{service: svc, logger: log}, repo
}

func decodeTaskRepositoryIDs(t *testing.T, data []byte) []string {
	t.Helper()
	var resp struct {
		Repositories []struct {
			RepositoryID string `json:"repository_id"`
		} `json:"repositories"`
	}
	require.NoError(t, json.Unmarshal(data, &resp))
	ids := make([]string, 0, len(resp.Repositories))
	for _, r := range resp.Repositories {
		ids = append(ids, r.RepositoryID)
	}
	return ids
}

func doUpdateTaskRequest(t *testing.T, h *TaskHandlers, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: "task-1"}}
	c.Request = httptest.NewRequest(http.MethodPatch, "/tasks/task-1", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	h.httpUpdateTask(c)
	return rec
}

// Regression: a title-only PATCH (rename) used to wipe every task_repositories
// row because the absent repositories field was converted to a non-nil empty
// slice, which Service.UpdateTask treats as an explicit replace-with-nothing.
func TestHTTPUpdateTaskTitleOnlyPreservesRepositories(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, repo := newUpdateTaskHandlers(t)

	rec := doUpdateTaskRequest(t, h, `{"title": "Renamed"}`)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.False(t, repo.deleteReposCalled, "title-only update must not touch task repositories")
	assert.Equal(t, []string{"repo-1"}, decodeTaskRepositoryIDs(t, rec.Body.Bytes()))
}

func TestHTTPUpdateTaskExplicitEmptyRepositoriesClears(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, repo := newUpdateTaskHandlers(t)

	rec := doUpdateTaskRequest(t, h, `{"repositories": []}`)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.True(t, repo.deleteReposCalled, "an explicitly empty repositories list must still clear")
	assert.Empty(t, decodeTaskRepositoryIDs(t, rec.Body.Bytes()), "response must reflect the cleared repositories")
}

func TestWSUpdateTaskTitleOnlyPreservesRepositories(t *testing.T) {
	h, repo := newUpdateTaskHandlers(t)

	msg, err := ws.NewRequest("msg-1", ws.ActionTaskUpdate, map[string]any{
		"id":    "task-1",
		"title": "Renamed",
	})
	require.NoError(t, err)

	resp, err := h.wsUpdateTask(context.Background(), msg)

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)
	assert.False(t, repo.deleteReposCalled, "title-only update must not touch task repositories")
	assert.Equal(t, []string{"repo-1"}, decodeTaskRepositoryIDs(t, resp.Payload))
}

func TestHTTPUpdateTaskExecutorMutationDenialIsForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, repo := newUpdateTaskHandlers(t)
	repo.metadata = map[string]interface{}{models.MetaKeyExecutorProfileID: "private-profile"}
	repo.executorProfile = &models.ExecutorProfile{
		ID: "private-profile", ExecutorID: "private-executor", OwnerUserID: "bob",
	}
	repo.executors = map[string]*models.Executor{
		"private-executor": {ID: "private-executor", OwnerUserID: "bob"},
	}
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/tasks/task-1", strings.NewReader(`{"title":"Renamed"}`))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice", Role: authn.RoleMember}))
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}
	ctx.Request = request

	h.httpUpdateTask(ctx)

	require.Equal(t, http.StatusForbidden, response.Code)
	require.JSONEq(t, `{"error":"executor mutation denied"}`, response.Body.String())
	assert.False(t, repo.deleteReposCalled)
}

func TestWSUpdateTaskExecutorMutationDenialIsForbidden(t *testing.T) {
	h, repo := newUpdateTaskHandlers(t)
	repo.metadata = map[string]interface{}{models.MetaKeyExecutorProfileID: "private-profile"}
	repo.executorProfile = &models.ExecutorProfile{
		ID: "private-profile", ExecutorID: "private-executor", OwnerUserID: "bob",
	}
	repo.executors = map[string]*models.Executor{
		"private-executor": {ID: "private-executor", OwnerUserID: "bob"},
	}
	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice", Role: authn.RoleMember})
	request, err := ws.NewRequest("update", ws.ActionTaskUpdate, map[string]string{"id": "task-1", "title": "Renamed"})
	require.NoError(t, err)

	response, err := h.wsUpdateTask(ctx, request)

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, response.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, ws.ErrorCodeForbidden, payload.Code)
	require.Equal(t, models.ErrExecutorMutationDenied.Error(), payload.Message)
	assert.False(t, repo.deleteReposCalled)
}

func TestHTTPUpdateTaskRejectsOverlongTitle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, repo := newUpdateTaskHandlers(t)

	rec := doUpdateTaskRequest(t, h, `{"title":"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"}`)

	assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
	assert.False(t, repo.deleteReposCalled, "rejected title must not touch task repositories")
}

func TestWSUpdateTaskReturnsValidationErrorForOverlongTitle(t *testing.T) {
	h, repo := newUpdateTaskHandlers(t)

	msg, err := ws.NewRequest("msg-title", ws.ActionTaskUpdate, map[string]any{
		"id":    "task-1",
		"title": "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
	})
	require.NoError(t, err)

	resp, err := h.wsUpdateTask(context.Background(), msg)

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	assert.Equal(t, ws.ErrorCodeValidation, payload.Code)
	assert.Contains(t, payload.Message, "60")
	assert.False(t, repo.deleteReposCalled, "rejected title must not touch task repositories")
}

func TestConvertTaskRepositories(t *testing.T) {
	assert.Nil(t, convertTaskRepositories(false, nil), "absent field must stay nil")

	empty := convertTaskRepositories(true, nil)
	require.NotNil(t, empty, "provided empty list must map to a non-nil slice so it clears")
	assert.Len(t, empty, 0)

	converted := convertTaskRepositories(true, []dto.TaskRepositoryInput{{RepositoryID: "repo-1"}})
	require.Len(t, converted, 1)
	assert.Equal(t, "repo-1", converted[0].RepositoryID)
}
