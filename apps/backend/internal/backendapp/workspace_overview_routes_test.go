package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/httpmw"
	"github.com/kandev/kandev/internal/common/config"
	gateways "github.com/kandev/kandev/internal/gateway/websocket"
	officeagents "github.com/kandev/kandev/internal/office/agents"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	userstore "github.com/kandev/kandev/internal/user/store"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const workspaceOverviewCountsRoute = "/api/v1/workspaces/overview/counts"
const workspaceOverviewTasksRoutePattern = "/api/v1/workspaces/:id/overview/tasks"

func workspaceOverviewRouteFixture(
	t *testing.T,
	integratedControl bool,
	authSvc *auth.Service,
) (*gin.Engine, *service.Service, *bootStateTestHarness) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	harness := newBootStateTestHarness(t)
	log := testLogger(t)
	if authSvc == nil {
		authSvc = newDisabledAuthService(t)
	}
	services := &Services{Task: harness.taskSvc, Workflow: harness.workflowSvc}
	router := gin.New()
	router.Use(httpmw.Middleware(authSvc))
	registerTaskRoutes(routeParams{
		router:   router,
		gateway:  gateways.NewGateway(log),
		taskSvc:  harness.taskSvc,
		taskRepo: harness.taskRepo,
		services: services,
		authSvc:  authSvc,
		features: config.FeaturesConfig{IntegratedControl: integratedControl},
		log:      log,
	}, nil, nil)
	return router, harness.taskSvc, &harness
}

// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1
// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6
func TestWorkspaceOverviewRoutesIgnoreIntegratedControl(t *testing.T) {
	for _, integratedControl := range []bool{false, true} {
		router, taskSvc, _ := workspaceOverviewRouteFixture(t, integratedControl, nil)
		require.True(t, hasRoute(router.Routes(), http.MethodGet, workspaceOverviewCountsRoute))
		require.True(t, hasRoute(router.Routes(), http.MethodGet, workspaceOverviewTasksRoutePattern))
		seedOwnedWorkspace(t, taskSvc, userstore.DefaultUserID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, workspaceOverviewCountsRoute, nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}
}

// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6
func TestWorkspaceOverviewRoutesExcludeOfficeWorkspaces(t *testing.T) {
	router, taskSvc, harness := workspaceOverviewRouteFixture(t, false, nil)
	kanbanID := seedOwnedWorkspace(t, taskSvc, userstore.DefaultUserID)
	officeID := seedOwnedWorkspace(t, taskSvc, userstore.DefaultUserID)
	_, err := harness.db.Exec("UPDATE workspaces SET office_workflow_id = ? WHERE id = ?", "wf-office", officeID)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, workspaceOverviewCountsRoute, nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var response struct {
		Workspaces []struct {
			WorkspaceID string `json:"workspace_id"`
		} `json:"workspaces"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	var sawKanban bool
	for _, row := range response.Workspaces {
		require.NotEqual(t, officeID, row.WorkspaceID, "Office workspace leaked into overview rows")
		sawKanban = sawKanban || row.WorkspaceID == kanbanID
	}
	require.True(t, sawKanban, "Kanban workspace missing from overview rows: %s", rec.Body.String())

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+officeID+"/overview/tasks", nil))
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
}

// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1
// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.3
func TestWorkspaceOverviewRoutesReadLocalWorkspaceCounts(t *testing.T) {
	router, taskSvc, harness := workspaceOverviewRouteFixture(t, true, nil)
	workspaceID := seedOwnedWorkspace(t, taskSvc, userstore.DefaultUserID)
	for id, state := range map[string]v1.TaskState{
		"waiting-for-wip":            v1.TaskStateInProgress,
		"failed-with-old-wip-record": v1.TaskStateFailed,
	} {
		require.NoError(t, harness.taskRepo.CreateTask(t.Context(), &models.Task{
			ID: id, WorkspaceID: workspaceID, Title: id, State: state,
			WorkflowStepID: "queued-step", QueuedForStepID: "queued-step",
		}))
	}
	req := httptest.NewRequest(http.MethodGet, workspaceOverviewCountsRoute, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	var response struct {
		Workspaces []struct {
			WorkspaceID       string `json:"workspace_id"`
			Status            string `json:"status"`
			WaitingInputTasks *int   `json:"waiting_input_tasks"`
			WIPWaitingTasks   *int   `json:"wip_waiting_tasks"`
		} `json:"workspaces"`
		Partial bool `json:"partial"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.False(t, response.Partial)
	require.Contains(t, response.Workspaces, struct {
		WorkspaceID       string `json:"workspace_id"`
		Status            string `json:"status"`
		WaitingInputTasks *int   `json:"waiting_input_tasks"`
		WIPWaitingTasks   *int   `json:"wip_waiting_tasks"`
	}{WorkspaceID: workspaceID, Status: "ready", WaitingInputTasks: intPointer(0), WIPWaitingTasks: intPointer(1)})
}

// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.2
func TestWorkspaceOverviewRoutesRejectLocalBearerCaller(t *testing.T) {
	router, _, _ := workspaceOverviewRouteFixture(t, true, nil)
	token, err := officeagents.NewAgentAuth("workspace-overview-test-key").MintRuntimeJWT(
		"agent", "task", "workspace", "run", "session", "",
	)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodGet, workspaceOverviewCountsRoute, nil)
	req.Header.Set("authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNotFound, rec.Code)
}

// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.2
func TestWorkspaceOverviewRoutesRequireCookieBrowserWithoutBearer(t *testing.T) {
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	authSvc := newEnabledAuthService(t, cfg)
	user, sessionToken, err := authSvc.Login(context.Background(), "admin@x.dev", "adminpass123", "", "")
	require.NoError(t, err)
	router, taskSvc, _ := workspaceOverviewRouteFixture(t, true, authSvc)
	workspaceID := seedOwnedWorkspace(t, taskSvc, user.ID)
	foreignWorkspaceID := seedOwnedWorkspace(t, taskSvc, "foreign-user")

	request := func(authorization string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, workspaceOverviewCountsRoute, nil)
		req.AddCookie(&http.Cookie{Name: authSvc.CookieNameForRequest(req), Value: sessionToken})
		if authorization != "" {
			req.Header.Set("authorization", authorization)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	t.Run("browser session reads its workspace", func(t *testing.T) {
		rec := request("")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		var response struct {
			Workspaces []struct {
				WorkspaceID string `json:"workspace_id"`
				Status      string `json:"status"`
			} `json:"workspaces"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		var foundWorkspace, foundForeign bool
		for _, workspace := range response.Workspaces {
			foundWorkspace = foundWorkspace || workspace.WorkspaceID == workspaceID
			foundForeign = foundForeign || workspace.WorkspaceID == foreignWorkspaceID
		}
		require.True(t, foundWorkspace, "authorized workspace missing: %s", rec.Body.String())
		require.False(t, foundForeign, "foreign workspace leaked: %s", rec.Body.String())
	})

	t.Run("anonymous request follows enforced auth", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, workspaceOverviewCountsRoute, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("cookie plus agent bearer is rejected", func(t *testing.T) {
		token, mintErr := officeagents.NewAgentAuth("workspace-overview-test-key").MintRuntimeJWT(
			"agent", "task", workspaceID, "run", "session", "",
		)
		require.NoError(t, mintErr)
		rec := request("Bearer " + token)
		require.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("cookie plus PAT bearer is rejected", func(t *testing.T) {
		rec := request("Bearer kandev_pat_example")
		require.Equal(t, http.StatusNotFound, rec.Code)
	})
}

// @covers AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.2
func TestWorkspaceOverviewRoutesSanitizeAccessLookupFailure(t *testing.T) {
	router, _, harness := workspaceOverviewRouteFixture(t, true, nil)
	_, err := harness.db.Exec("DROP TABLE workspaces")
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodGet, workspaceOverviewCountsRoute, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	require.JSONEq(t, `{"error":"workspace overview counts unavailable"}`, rec.Body.String())
}

func intPointer(value int) *int { return &value }
