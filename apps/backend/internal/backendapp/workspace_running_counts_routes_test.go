package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	userstore "github.com/kdlbs/kandev/apps/backend/internal/user/store"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

const workspaceRunningTaskCountsRoute = "/api/v1/workspaces/running-task-counts"

type runningTaskCountsResponse struct {
	Workspaces []struct {
		WorkspaceID  string `json:"workspace_id"`
		Status       string `json:"status"`
		RunningTasks *int   `json:"running_tasks"`
	} `json:"workspaces"`
	Partial bool `json:"partial"`
}

// @covers AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.1
// @covers AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.3
func TestWorkspaceRunningTaskCountsRouteIsAvailableInBothControlModes(t *testing.T) {
	for _, integratedControl := range []bool{false, true} {
		router, taskSvc, harness := workspaceOverviewRouteFixture(t, integratedControl, nil)
		require.True(t, hasRoute(router.Routes(), http.MethodGet, workspaceRunningTaskCountsRoute))

		workspaceID := seedOwnedWorkspace(t, taskSvc, userstore.DefaultUserID)
		emptyWorkspaceID := seedOwnedWorkspace(t, taskSvc, userstore.DefaultUserID)
		seedRunningTask(t, harness, workspaceID, "running-task")

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, workspaceRunningTaskCountsRoute, nil))

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		var response runningTaskCountsResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.False(t, response.Partial)
		require.Contains(t, response.Workspaces, struct {
			WorkspaceID  string `json:"workspace_id"`
			Status       string `json:"status"`
			RunningTasks *int   `json:"running_tasks"`
		}{WorkspaceID: workspaceID, Status: "ready", RunningTasks: intPointer(1)})
		require.Contains(t, response.Workspaces, struct {
			WorkspaceID  string `json:"workspace_id"`
			Status       string `json:"status"`
			RunningTasks *int   `json:"running_tasks"`
		}{WorkspaceID: emptyWorkspaceID, Status: "ready", RunningTasks: intPointer(0)})
	}
}

// @covers AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.2
func TestWorkspaceRunningTaskCountsRouteRejectsNonBrowserCallers(t *testing.T) {
	router, _, _ := workspaceOverviewRouteFixture(t, false, nil)
	req := httptest.NewRequest(http.MethodGet, workspaceRunningTaskCountsRoute, nil)
	req.Header.Set("authorization", "Bearer kandev_pat_example")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

// @covers AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.2
func TestWorkspaceRunningTaskCountsRouteScopesCookieCallers(t *testing.T) {
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	authSvc := newEnabledAuthService(t, cfg)
	user, sessionToken, err := authSvc.Login(context.Background(), "admin@x.dev", "adminpass123", "", "")
	require.NoError(t, err)
	router, taskSvc, harness := workspaceOverviewRouteFixture(t, false, authSvc)
	workspaceID := seedOwnedWorkspace(t, taskSvc, user.ID)
	foreignWorkspaceID := seedOwnedWorkspace(t, taskSvc, "foreign-user")
	seedRunningTask(t, harness, workspaceID, "own-running-task")
	seedRunningTask(t, harness, foreignWorkspaceID, "foreign-running-task")

	req := httptest.NewRequest(http.MethodGet, workspaceRunningTaskCountsRoute, nil)
	req.AddCookie(&http.Cookie{Name: authSvc.CookieNameForRequest(req), Value: sessionToken})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var response runningTaskCountsResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Contains(t, response.Workspaces, struct {
		WorkspaceID  string `json:"workspace_id"`
		Status       string `json:"status"`
		RunningTasks *int   `json:"running_tasks"`
	}{WorkspaceID: workspaceID, Status: "ready", RunningTasks: intPointer(1)})
	for _, workspace := range response.Workspaces {
		require.NotEqual(t, foreignWorkspaceID, workspace.WorkspaceID, "foreign workspace leaked")
	}

	anonymous := httptest.NewRecorder()
	router.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, workspaceRunningTaskCountsRoute, nil))
	require.Equal(t, http.StatusUnauthorized, anonymous.Code)
}

// @covers AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.4
func TestWorkspaceRunningTaskCountsRouteReportsUnavailableCounts(t *testing.T) {
	router, taskSvc, harness := workspaceOverviewRouteFixture(t, false, nil)
	workspaceID := seedOwnedWorkspace(t, taskSvc, userstore.DefaultUserID)
	_, err := harness.db.Exec("DROP TABLE tasks")
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, workspaceRunningTaskCountsRoute, nil))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var response runningTaskCountsResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.True(t, response.Partial)
	require.Contains(t, response.Workspaces, struct {
		WorkspaceID  string `json:"workspace_id"`
		Status       string `json:"status"`
		RunningTasks *int   `json:"running_tasks"`
	}{WorkspaceID: workspaceID, Status: "unavailable"})
}

func TestWorkspaceRunningTaskCountsRouteSanitizesSnapshotFailure(t *testing.T) {
	router, _, harness := workspaceOverviewRouteFixture(t, false, nil)
	_, err := harness.db.Exec("DROP TABLE workspaces")
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, workspaceRunningTaskCountsRoute, nil))

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	require.JSONEq(t, `{"error":"workspace running task counts unavailable"}`, rec.Body.String())
}

func seedRunningTask(t *testing.T, harness *bootStateTestHarness, workspaceID string, taskID string) {
	t.Helper()
	require.NoError(t, harness.taskRepo.CreateTask(t.Context(), &models.Task{
		ID: taskID, WorkspaceID: workspaceID, Title: taskID, State: v1.TaskStateInProgress,
	}))
	require.NoError(t, harness.taskRepo.CreateTaskSession(t.Context(), &models.TaskSession{
		ID: taskID + "-session", TaskID: taskID, State: models.TaskSessionStateRunning,
		StartedAt: time.Now().UTC(), IsPrimary: true,
	}))
}
