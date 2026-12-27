package backendapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	userstore "github.com/kandev/kandev/internal/user/store"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// @covers AC-OFFICE-CONTROL-WAIT-001.2
// @covers AC-OFFICE-CONTROL-WAIT-001.4
// @covers AC-OFFICE-CONTROL-WAIT-001.5
func TestWorkspaceOverviewTasksReadWithOfficeDisabled(t *testing.T) {
	router, taskSvc, harness := workspaceOverviewRouteFixture(t, true, nil)
	_, err := messagequeue.NewSQLiteRepository(harness.db, harness.db)
	require.NoError(t, err)
	workspaceID := seedOwnedWorkspace(t, taskSvc, userstore.DefaultUserID)
	require.NoError(t, harness.taskRepo.CreateTask(t.Context(), &models.Task{
		ID: "blocked-task", WorkspaceID: workspaceID, Title: "Blocked task", State: v1.TaskStateBlocked,
	}))
	path := "/api/v1/workspaces/" + workspaceID + "/overview/tasks"

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?filter=waiting&limit=1", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	var page struct {
		Tasks []struct {
			ID         string `json:"task_id"`
			WaitReason string `json:"wait_reason"`
		} `json:"tasks"`
		Total     int  `json:"total"`
		Truncated bool `json:"truncated"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	require.Equal(t, 1, page.Total)
	require.False(t, page.Truncated)
	require.Len(t, page.Tasks, 1)
	require.Equal(t, "blocked-task", page.Tasks[0].ID)
	require.Equal(t, "blocked", page.Tasks[0].WaitReason)

	_, err = harness.db.Exec("DROP TABLE queued_messages")
	require.NoError(t, err)
	for query, status := range map[string]int{
		"?limit=0": http.StatusBadRequest, "?filter=wrong": http.StatusBadRequest,
		"?filter=waiting": http.StatusServiceUnavailable,
	} {
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+query, nil))
		require.Equal(t, status, rec.Code, rec.Body.String())
		if status == http.StatusServiceUnavailable {
			require.JSONEq(t, `{"error":"workspace overview tasks unavailable"}`, rec.Body.String())
		}
	}
}

// @covers AC-OFFICE-CONTROL-WAIT-001.5
func TestWorkspaceOverviewTasksRequireReadableWorkspaceAndBrowser(t *testing.T) {
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	authSvc := newEnabledAuthService(t, cfg)
	user, token, err := authSvc.Login(t.Context(), "admin@x.dev", "adminpass123", "", "")
	require.NoError(t, err)
	router, taskSvc, harness := workspaceOverviewRouteFixture(t, true, authSvc)
	_, err = messagequeue.NewSQLiteRepository(harness.db, harness.db)
	require.NoError(t, err)
	ownID := seedOwnedWorkspace(t, taskSvc, user.ID)
	otherID := seedOwnedWorkspace(t, taskSvc, "foreign-user")

	for _, read := range []struct {
		name       string
		workspace  string
		browser    bool
		withBearer bool
		status     int
	}{
		{"own workspace", ownID, true, false, http.StatusOK},
		{"foreign workspace", otherID, true, false, http.StatusNotFound},
		{"anonymous", ownID, false, false, http.StatusUnauthorized},
		{"bearer", ownID, true, true, http.StatusNotFound},
	} {
		t.Run(read.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+read.workspace+"/overview/tasks", nil)
			if read.browser {
				req.AddCookie(&http.Cookie{Name: authSvc.CookieNameForRequest(req), Value: token})
			}
			if read.withBearer {
				req.Header.Set("authorization", "Bearer kandev_pat_example")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, read.status, rec.Code, rec.Body.String())
		})
	}
}

// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.8
func TestWorkspaceOverviewTasksReadsRunningFilter(t *testing.T) {
	router, taskSvc, harness := workspaceOverviewRouteFixture(t, false, nil)
	_, err := messagequeue.NewSQLiteRepository(harness.db, harness.db)
	require.NoError(t, err)
	workspaceID := seedOwnedWorkspace(t, taskSvc, userstore.DefaultUserID)
	seedRunningTask(t, harness, workspaceID, "running-task")
	path := "/api/v1/workspaces/" + workspaceID + "/overview/tasks?filter=running&limit=20"

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var page struct {
		Filter string `json:"filter"`
		Total  int    `json:"total"`
		Tasks  []struct {
			ID string `json:"task_id"`
		} `json:"tasks"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	require.Equal(t, "running", page.Filter)
	require.Equal(t, 1, page.Total)
	require.Len(t, page.Tasks, 1)
	require.Equal(t, "running-task", page.Tasks[0].ID)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+workspaceID+"/overview/tasks?filter=unknown", nil))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}
