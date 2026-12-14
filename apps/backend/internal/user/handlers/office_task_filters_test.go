package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/user/controller"
	"github.com/kdlbs/kandev/apps/backend/internal/user/service"
	userstore "github.com/kdlbs/kandev/apps/backend/internal/user/store"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestHTTPOfficeTaskFiltersRoundTrip(t *testing.T) {
	conn, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	repo, cleanup, err := userstore.Provide(conn, conn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	log, err := logger.NewFromZap(zap.NewNop())
	require.NoError(t, err)
	svc := service.NewService(repo, nil, log)
	svc.SetSidebarWorkspaceAccess(func(context.Context) ([]string, error) { return []string{"a", "b"}, nil })
	gin.SetMode(gin.TestMode)
	router := gin.New()
	NewHandlers(controller.NewController(svc), log).registerHTTP(router)

	send := func(method, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "/api/v1/user/settings", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		require.Equal(t, status, response.Code, response.Body.String())
		return response
	}
	send(http.MethodPatch, `{"office_task_filters":{"workspace_id":"denied","project_ids":["x"]}}`, http.StatusBadRequest)
	send(http.MethodPatch, `{"office_task_filters":{"workspace_id":"a","project_ids":["a1","a2"]}}`, http.StatusBadRequest)
	for _, body := range []string{
		`{"office_task_filters":{"workspace_id":"a","statuses":["todo"],"project_ids":["a1"],"import_if_absent":true}}`,
		`{"office_task_filters":{"workspace_id":"b","priorities":["high"],"project_ids":["b1"]}}`,
		`{"office_task_filters":{"workspace_id":"a","project_ids":[]}}`,
		`{"office_task_filters":{"workspace_id":"a","project_ids":["a1"],"import_if_absent":true}}`,
	} {
		send(http.MethodPatch, body, http.StatusOK)
	}
	response := send(http.MethodGet, "", http.StatusOK)
	var payload struct {
		Settings struct {
			Filters map[string]struct {
				Statuses   []string `json:"statuses"`
				Priorities []string `json:"priorities"`
				ProjectIDs []string `json:"project_ids"`
			} `json:"office_task_filters_by_workspace"`
		} `json:"settings"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
	require.Equal(t, []string{"todo"}, payload.Settings.Filters["a"].Statuses)
	require.Empty(t, payload.Settings.Filters["a"].ProjectIDs)
	require.Equal(t, []string{"b1"}, payload.Settings.Filters["b"].ProjectIDs)
	require.Equal(t, []string{"high"}, payload.Settings.Filters["b"].Priorities)
}
