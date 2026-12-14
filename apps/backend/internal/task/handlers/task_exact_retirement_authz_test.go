package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

func TestHTTPPreviewExactRetirementAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, repo := newPlanTestHandlersWithRepo(t)
	ctx := context.Background()
	const workspaceID = "exact-retirement-private"
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: workspaceID, Name: "Private", OwnerID: "owner"}))
	for _, id := range []string{"retirement-old", "retirement-replacement"} {
		require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: id, WorkspaceID: workspaceID, Title: "private task"}))
	}
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "foreign-workspace", Name: "Foreign", OwnerID: "foreign-owner"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "foreign-replacement", WorkspaceID: "foreign-workspace", Title: "foreign private task"}))
	require.NoError(t, repo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: workspaceID, UserID: "viewer", Role: "viewer",
	}))
	require.NoError(t, repo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: workspaceID, UserID: "collaborator", Role: "collaborator",
	}))
	log := h.logger
	h.service = service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, Workflows: repo, Messages: repo,
		Turns: repo, Sessions: repo, GitSnapshots: repo, RepoEntities: repo, Executors: repo,
		Environments: repo, TaskEnvironments: repo, Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	oldTask, err := h.service.GetTask(ctx, "retirement-old")
	require.NoError(t, err)
	replacementTask, err := h.service.GetTask(ctx, "retirement-replacement")
	require.NoError(t, err)
	body := fmt.Sprintf(`{"replacement_task_id":"retirement-replacement","workspace_id":%q,"expected_old_generation":%q,"expected_replacement_generation":%q}`,
		workspaceID, oldTask.UpdatedAt.UTC().Format(time.RFC3339Nano), replacementTask.UpdatedAt.UTC().Format(time.RFC3339Nano))
	router := gin.New()
	router.POST("/api/v1/tasks/:id/exact-retirement/preview", h.httpPreviewExactRetirement)

	t.Run("viewer is denied without receipt", func(t *testing.T) {
		viewerBody := strings.Replace(body, oldTask.UpdatedAt.UTC().Format(time.RFC3339Nano), "stale-generation", 1)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/retirement-old/exact-retirement/preview", strings.NewReader(viewerBody))
		req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: "viewer", Role: authn.RoleMember}))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		require.NotContains(t, rec.Body.String(), `"receipts"`)
	})

	for _, tc := range []struct {
		name              string
		replacementTaskID string
	}{
		{name: "existing replacement", replacementTaskID: "retirement-replacement"},
		{name: "missing replacement", replacementTaskID: "missing-replacement"},
	} {
		t.Run("visible non-writer is denied before "+tc.name+" lookup", func(t *testing.T) {
			requestBody := strings.Replace(body, "retirement-replacement", tc.replacementTaskID, 1)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/retirement-old/exact-retirement/preview", strings.NewReader(requestBody))
			req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: "viewer", Role: authn.RoleMember}))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
			require.NotContains(t, rec.Body.String(), `"receipts"`)
		})
	}

	for _, tc := range []struct {
		name              string
		replacementTaskID string
	}{
		{name: "foreign replacement", replacementTaskID: "foreign-replacement"},
		{name: "missing replacement", replacementTaskID: "missing-replacement"},
	} {
		t.Run("old writer cannot distinguish "+tc.name, func(t *testing.T) {
			requestBody := strings.Replace(body, "retirement-replacement", tc.replacementTaskID, 1)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/retirement-old/exact-retirement/preview", strings.NewReader(requestBody))
			req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: "owner", Role: authn.RoleMember}))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
			require.NotContains(t, rec.Body.String(), "foreign private task")
			require.NotContains(t, rec.Body.String(), `"receipts"`)
		})
	}

	t.Run("foreign workspace is indistinguishable from missing task", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/retirement-old/exact-retirement/preview", strings.NewReader(body))
		req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: "outsider", Role: authn.RoleMember}))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
		require.NotContains(t, rec.Body.String(), "private task")
		require.NotContains(t, rec.Body.String(), `"receipts"`)
	})

	t.Run("foreign caller with equal task IDs is indistinguishable from missing task", func(t *testing.T) {
		equalIDsBody := fmt.Sprintf(`{"replacement_task_id":"retirement-old","workspace_id":%q,"expected_old_generation":%q,"expected_replacement_generation":%q}`,
			workspaceID, oldTask.UpdatedAt.UTC().Format(time.RFC3339Nano), oldTask.UpdatedAt.UTC().Format(time.RFC3339Nano))
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/retirement-old/exact-retirement/preview", strings.NewReader(equalIDsBody))
		req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: "outsider", Role: authn.RoleMember}))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
		require.NotContains(t, rec.Body.String(), "private task")
		require.NotContains(t, rec.Body.String(), `"receipts"`)
	})

	t.Run("deleted workspace is denied without receipt", func(t *testing.T) {
		const deletedWorkspaceID = "deleted-workspace"
		require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: deletedWorkspaceID, Name: "Deleted", OwnerID: "owner"}))
		for _, id := range []string{"deleted-old", "deleted-replacement"} {
			require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: id, WorkspaceID: deletedWorkspaceID, Title: id}))
		}
		deletedOld, err := h.service.GetTask(ctx, "deleted-old")
		require.NoError(t, err)
		deletedReplacement, err := h.service.GetTask(ctx, "deleted-replacement")
		require.NoError(t, err)
		require.NoError(t, repo.DeleteWorkspace(ctx, deletedWorkspaceID))
		deletedBody := fmt.Sprintf(`{"replacement_task_id":"deleted-replacement","workspace_id":%q,"expected_old_generation":%q,"expected_replacement_generation":%q}`,
			deletedWorkspaceID, deletedOld.UpdatedAt.UTC().Format(time.RFC3339Nano), deletedReplacement.UpdatedAt.UTC().Format(time.RFC3339Nano))
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/deleted-old/exact-retirement/preview", strings.NewReader(deletedBody))
		req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: "test-admin", Role: authn.RoleAdmin, Synthetic: true}))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
		require.NotContains(t, rec.Body.String(), `"receipts"`)
	})

	t.Run("task writer without admin role is denied", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/retirement-old/exact-retirement/preview", strings.NewReader(body))
		req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: "collaborator", Role: authn.RoleMember}))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		require.NotContains(t, rec.Body.String(), `"receipts"`)
	})

	t.Run("admin task writer receives blocked preview", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/retirement-old/exact-retirement/preview", strings.NewReader(body))
		req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: "collaborator", Role: authn.RoleAdmin}))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), `"eligible":false`)
		require.Contains(t, rec.Body.String(), `"status":"UNKNOWN"`)
	})
}

func TestHTTPPreviewExactRetirementRejectsAuthorizedEqualAndStaleGenerations(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, repo := newPlanTestHandlersWithRepo(t)
	ctx := context.Background()
	const workspaceID = "authorized-retirement"
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID: workspaceID, Name: "Workspace", OwnerID: "operator",
	}))
	for _, id := range []string{"old", "replacement"} {
		require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: id, WorkspaceID: workspaceID, Title: id}))
	}
	log := h.logger
	h.service = service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, Workflows: repo, Messages: repo,
		Turns: repo, Sessions: repo, GitSnapshots: repo, RepoEntities: repo, Executors: repo,
		Environments: repo, TaskEnvironments: repo, Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	oldTask, err := h.service.GetTask(ctx, "old")
	require.NoError(t, err)
	replacementTask, err := h.service.GetTask(ctx, "replacement")
	require.NoError(t, err)
	oldGeneration := oldTask.UpdatedAt.UTC().Format(time.RFC3339Nano)
	replacementGeneration := replacementTask.UpdatedAt.UTC().Format(time.RFC3339Nano)
	adminCtx := authn.WithIdentity(ctx, authn.Identity{UserID: "operator", Role: authn.RoleAdmin})
	router := gin.New()
	router.POST("/api/v1/tasks/:id/exact-retirement/preview", h.httpPreviewExactRetirement)

	cases := []struct {
		name           string
		replacementID  string
		oldGeneration  string
		replacementGen string
	}{
		{name: "equal task IDs", replacementID: "old", oldGeneration: oldGeneration, replacementGen: oldGeneration},
		{name: "stale old generation", replacementID: "replacement", oldGeneration: "stale", replacementGen: replacementGeneration},
		{name: "stale replacement generation", replacementID: "replacement", oldGeneration: oldGeneration, replacementGen: "stale"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"replacement_task_id":%q,"workspace_id":%q,"expected_old_generation":%q,"expected_replacement_generation":%q}`,
				tc.replacementID, workspaceID, tc.oldGeneration, tc.replacementGen)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/old/exact-retirement/preview", strings.NewReader(body))
			req = req.WithContext(adminCtx)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
			require.NotContains(t, rec.Body.String(), `"receipts"`)
			require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		})
	}

	validBody := fmt.Sprintf(`{"replacement_task_id":"replacement","workspace_id":%q,"expected_old_generation":%q,"expected_replacement_generation":%q}`,
		workspaceID, oldGeneration, replacementGeneration)
	validReq := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/old/exact-retirement/preview", strings.NewReader(validBody))
	validReq = validReq.WithContext(adminCtx)
	validReq.Header.Set("Content-Type", "application/json")
	validRec := httptest.NewRecorder()
	router.ServeHTTP(validRec, validReq)
	require.Equal(t, http.StatusOK, validRec.Code, validRec.Body.String())
	require.Equal(t, "no-store", validRec.Header().Get("Cache-Control"))
}
