package handlers

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/mcp/scope"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateTaskChangeLinkRequiresProviderRepositoryAndNumber(t *testing.T) {
	valid, err := validateTaskChangeLink("GitLab", "repo-1", 42)
	if err != nil || valid.Provider != "gitlab" {
		t.Fatalf("validateTaskChangeLink() = %#v, %v", valid, err)
	}
	for _, input := range []TaskChangeLink{
		{Provider: "", RepositoryID: "repo-1", Number: 1},
		{Provider: "github", RepositoryID: "", Number: 1},
		{Provider: "github", RepositoryID: "repo-1", Number: 0},
		{Provider: "other", RepositoryID: "repo-1", Number: 1},
	} {
		if _, err := validateTaskChangeLink(input.Provider, input.RepositoryID, input.Number); err == nil {
			t.Fatalf("validateTaskChangeLink(%#v) succeeded", input)
		}
	}
}

func TestTaskChangeLinkRequestRejectsCrossWorkspaceCaller(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-target", Name: "Target", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-caller", Name: "Caller", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-target", WorkspaceID: "ws-target", Title: "Target", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-caller", WorkspaceID: "ws-caller", Title: "Caller", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now}))

	h := &Handlers{taskSvc: svc}
	ctx = scope.WithPrincipal(ctx, scope.Principal{
		WorkspaceID: "ws-caller", CallerTaskID: "task-caller", CallerSessionID: "session-caller",
	})
	msg := makeWSMessage(t, ws.ActionMCPLinkTaskPR, map[string]any{
		"task_id": "task-target", "caller_task_id": "task-caller",
		"provider": "github", "repository_id": "repo-1", "number": 1,
	})

	_, resp, err := h.taskChangeLinkRequest(ctx, msg, false)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeForbidden)
}

func TestTaskChangeLinkRequestRejectsMissingCallerTask(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-target", Name: "Target", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-target", WorkspaceID: "ws-target", Title: "Target", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now}))

	h := &Handlers{taskSvc: svc}
	msg := makeWSMessage(t, ws.ActionMCPLinkTaskPR, map[string]any{
		"task_id":  "task-target",
		"provider": "github", "repository_id": "repo-1", "number": 1,
	})

	_, resp, err := h.taskChangeLinkRequest(ctx, msg, false)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
}

func TestManageTaskChangeRequestObservationURLBindsCallingTask(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-current", Name: "Current", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-current", WorkspaceID: "ws-current", Title: "Current", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-other", WorkspaceID: "ws-current", Title: "Other", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now}))

	h := &Handlers{taskSvc: svc}
	ctx = scope.WithPrincipal(ctx, scope.Principal{
		WorkspaceID: "ws-current", CallerTaskID: "task-current", CallerSessionID: "session-current",
	})
	msg := makeWSMessage(t, ws.ActionMCPManageTaskChangeRequest, map[string]any{
		"operation": "link", "caller_task_id": "task-current",
		"url": "https://github.com/acme/site/pull/42", "association_mode": "observation",
	})
	payload, response, err := h.parseTaskChangeRequestPayload(ctx, msg)
	require.NoError(t, err)
	require.Nil(t, response)
	assert.Equal(t, "task-current", payload.TaskID)
	assert.Equal(t, "https://github.com/acme/site/pull/42", payload.URL)
	assert.Equal(t, "observation", payload.AssociationMode)
	assert.Equal(t, taskChangeOperationLink, payload.Operation)

	for name, overrides := range map[string]map[string]any{
		"mixed provider": {"provider": "github"},
		"mixed number":   {"number": 42},
		"old identity":   {"old_provider": "github"},
		"other task":     {"task_id": "task-other"},
	} {
		t.Run(name, func(t *testing.T) {
			body := map[string]any{
				"operation": "link", "caller_task_id": "task-current",
				"url": "https://github.com/acme/site/pull/42", "association_mode": "observation",
			}
			for key, value := range overrides {
				body[key] = value
			}
			msg := makeWSMessage(t, ws.ActionMCPManageTaskChangeRequest, body)
			_, response, err := h.parseTaskChangeRequestPayload(ctx, msg)
			require.NoError(t, err)
			if response == nil {
				t.Fatal("mixed observation input produced no error response")
			}
			assertWSError(t, response, ws.ErrorCodeValidation)
		})
	}
}

func TestTaskChangeLinkRequestParsesReplacementIdentity(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Workspace", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-target", WorkspaceID: "ws-1", Title: "Target", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-caller", WorkspaceID: "ws-1", Title: "Caller", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now}))

	h := &Handlers{taskSvc: svc}
	ctx = scope.WithPrincipal(ctx, scope.Principal{
		WorkspaceID: "ws-1", CallerTaskID: "task-caller", CallerSessionID: "session-caller",
	})
	msg := makeWSMessage(t, ws.ActionMCPReplaceTaskPR, map[string]any{
		"task_id": "task-target", "caller_task_id": "task-caller",
		"provider": "gitlab", "repository_id": "repo-new", "number": 42,
		"old_provider": "github", "old_repository_id": "repo-old", "old_number": 7,
	})

	req, resp, err := h.taskChangeLinkRequest(ctx, msg, true)
	require.NoError(t, err)
	require.Nil(t, resp)
	assert.Equal(t, TaskChangeLink{Provider: "gitlab", RepositoryID: "repo-new", Number: 42}, req.Link)
	require.NotNil(t, req.Old)
	assert.Equal(t, TaskChangeLink{Provider: "github", RepositoryID: "repo-old", Number: 7}, *req.Old)
}

func TestTaskChangeLinkRequestRejectsInvalidReplacementIdentity(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Workspace", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-target", WorkspaceID: "ws-1", Title: "Target", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-caller", WorkspaceID: "ws-1", Title: "Caller", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now}))

	h := &Handlers{taskSvc: svc}
	ctx = scope.WithPrincipal(ctx, scope.Principal{
		WorkspaceID: "ws-1", CallerTaskID: "task-caller", CallerSessionID: "session-caller",
	})
	msg := makeWSMessage(t, ws.ActionMCPReplaceTaskPR, map[string]any{
		"task_id": "task-target", "caller_task_id": "task-caller",
		"provider": "gitlab", "repository_id": "repo-new", "number": 42,
	})

	_, resp, err := h.taskChangeLinkRequest(ctx, msg, true)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
}

func TestTaskChangeLinkRequestRejectsPayloadCallerMismatch(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Workspace", CreatedAt: now, UpdatedAt: now}))
	for _, task := range []*models.Task{
		{ID: "task-target", WorkspaceID: "ws-1", Title: "Target", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now},
		{ID: "task-caller", WorkspaceID: "ws-1", Title: "Caller", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now},
		{ID: "task-other", WorkspaceID: "ws-1", Title: "Other", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now},
	} {
		require.NoError(t, repo.CreateTask(ctx, task))
	}
	ctx = scope.WithPrincipal(ctx, scope.Principal{
		WorkspaceID: "ws-1", CallerTaskID: "task-caller", CallerSessionID: "session-caller",
	})
	h := &Handlers{taskSvc: svc}
	msg := makeWSMessage(t, ws.ActionMCPLinkTaskPR, map[string]any{
		"task_id": "task-target", "caller_task_id": "task-other",
		"provider": "github", "repository_id": "repo-1", "number": 1,
	})

	_, resp, err := h.taskChangeLinkRequest(ctx, msg, false)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeForbidden)
}

func TestTaskChangeLinkRequestRequiresTrustedPrincipal(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Workspace", CreatedAt: now, UpdatedAt: now}))
	for _, task := range []*models.Task{
		{ID: "task-target", WorkspaceID: "ws-1", Title: "Target", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now},
		{ID: "task-caller", WorkspaceID: "ws-1", Title: "Caller", State: v1.TaskStateTODO, CreatedAt: now, UpdatedAt: now},
	} {
		require.NoError(t, repo.CreateTask(ctx, task))
	}
	h := &Handlers{taskSvc: svc}
	msg := makeWSMessage(t, ws.ActionMCPLinkTaskPR, map[string]any{
		"task_id": "task-target", "caller_task_id": "task-caller",
		"provider": "github", "repository_id": "repo-1", "number": 1,
	})

	_, resp, err := h.taskChangeLinkRequest(ctx, msg, false)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeForbidden)
}
