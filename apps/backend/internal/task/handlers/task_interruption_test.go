package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

type taskInterruptionHandlerRepo struct {
	*authzDeleteRepo
	result models.TaskInterruptionDismissResult
	calls  int
}

func (r *taskInterruptionHandlerRepo) DismissTaskInterruptionIfStamp(
	context.Context,
	string,
	string,
) (models.TaskInterruptionDismissResult, error) {
	r.calls++
	return r.result, nil
}

func newTaskInterruptionHandlerRouter(t *testing.T, repo *taskInterruptionHandlerRepo) *gin.Engine {
	t.Helper()
	log := newTestLogger(t)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		WorkspaceFolders: repo,
		Workflows:        repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	router := gin.New()
	NewTaskHandlers(svc, nil, repo, nil, log).registerHTTP(router)
	return router
}

func TestHTTPDismissTaskInterruptionMapsResultsAndAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name       string
		userID     string
		stamp      string
		result     models.TaskInterruptionDismissResult
		wantStatus int
		wantCalls  int
	}{
		{name: "dismissed", userID: "user-b", stamp: "stamp", result: models.TaskInterruptionDismissed, wantStatus: http.StatusOK, wantCalls: 1},
		{name: "stale", userID: "user-b", stamp: "stamp", result: models.TaskInterruptionDismissStale, wantStatus: http.StatusConflict, wantCalls: 1},
		{name: "no warning", userID: "user-b", stamp: "stamp", result: models.TaskInterruptionDismissNotFound, wantStatus: http.StatusNotFound, wantCalls: 1},
		{name: "missing stamp", userID: "user-b", stamp: " ", result: models.TaskInterruptionDismissed, wantStatus: http.StatusBadRequest},
		{name: "foreign task", userID: "user-a", stamp: "stamp", result: models.TaskInterruptionDismissed, wantStatus: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &taskInterruptionHandlerRepo{
				authzDeleteRepo: &authzDeleteRepo{},
				result:          tc.result,
			}
			router := newTaskInterruptionHandlerRouter(t, repo)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/task-b/interruption/dismiss", strings.NewReader(`{"stamp":"`+tc.stamp+`"}`))
			req.Header.Set("Content-Type", "application/json")
			req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: tc.userID, Role: authn.RoleMember}))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			require.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
			require.Equal(t, tc.wantCalls, repo.calls)
			if tc.wantStatus == http.StatusOK {
				require.JSONEq(t, `{"dismissed":true}`, rec.Body.String())
			}
		})
	}
}
