package dataretention

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const archivedRetentionPath = "/api/v1/system/database/archived-data-retention"

type dataRetentionHandlerFake struct {
	calls   []string
	err     error
	logged  []error
	adopted bool
}

func (s *dataRetentionHandlerFake) Get(context.Context) (Status, error) {
	s.calls = append(s.calls, "get")
	return defaultRecord().Status, s.err
}

func (s *dataRetentionHandlerFake) Save(context.Context, Update) (Status, error) {
	s.calls = append(s.calls, "save")
	return defaultRecord().Status, s.err
}

func (s *dataRetentionHandlerFake) Analyze(context.Context, Policy) (string, error) {
	s.calls = append(s.calls, "analyze")
	return "operation", s.err
}

func (s *dataRetentionHandlerFake) Run(context.Context, int64) (string, error) {
	s.calls = append(s.calls, "run")
	return "operation", s.err
}

func (s *dataRetentionHandlerFake) Cancel(context.Context, string) (Status, error) {
	s.calls = append(s.calls, "cancel")
	return defaultRecord().Status, s.err
}

func (s *dataRetentionHandlerFake) CancelPreparation(context.Context, int64) (Status, error) {
	s.calls = append(s.calls, "cancel_preparation")
	return defaultRecord().Status, s.err
}
func (s *dataRetentionHandlerFake) Adopted(context.Context) bool { return s.adopted }

func dataRetentionRouter(service HTTPService, role authn.Role) *gin.Engine {
	return dataRetentionRouterWithLogger(service, role, nil)
}

func dataRetentionRouterWithLogger(service HTTPService, role authn.Role, log *logger.Logger) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{UserID: "caller", Role: role})
		c.Next()
	})
	read := router.Group("/api/v1/system")
	admin := read.Group("", authz.RequireOrgScope(authz.ScopeOrgSettingsManage))
	RegisterRoutes(read, admin, service, func(ctx context.Context, message string, err error) {
		if log != nil {
			log.WithContext(ctx).WithError(err).Error(message)
		}
		if fake, ok := service.(*dataRetentionHandlerFake); ok {
			fake.logged = append(fake.logged, err)
		}
	})
	return router
}

func TestHandlerLogsUnexpectedErrorsWithRequestContext(t *testing.T) {
	core, observed := observer.New(zap.ErrorLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	router := dataRetentionRouterWithLogger(
		&dataRetentionHandlerFake{err: errors.New("database secret /private/path")}, authn.RoleAdmin, log)
	request := httptest.NewRequest(http.MethodPost, archivedRetentionPath+"/run", strings.NewReader(`{"revision":0}`))
	request = request.WithContext(context.WithValue(request.Context(), logger.RequestIDKey, "request-1"))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.JSONEq(t, `{"code":"internal_error"}`, response.Body.String())
	require.NotContains(t, response.Body.String(), "database secret")
	entries := observed.FilterMessage("archived data retention request failed").All()
	require.Len(t, entries, 1)
	require.Equal(t, "request-1", entries[0].ContextMap()["request_id"])
	require.Contains(t, entries[0].ContextMap()["error"], "database secret")
}

func dataRetentionRequest(router *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(method, archivedRetentionPath+path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	return response
}

func TestHandlerMembersCanOnlyReadStatus(t *testing.T) {
	service := &dataRetentionHandlerFake{}
	router := dataRetentionRouter(service, authn.RoleMember)

	require.Equal(t, http.StatusOK, dataRetentionRequest(router, http.MethodGet, "", "").Code)
	for _, request := range []struct{ method, path string }{
		{http.MethodPut, ""},
		{http.MethodPost, "/analyze"},
		{http.MethodPost, "/run"},
		{http.MethodPost, "/cancel"},
		{http.MethodPost, "/cancel-preparation"},
	} {
		require.Equal(t, http.StatusForbidden,
			dataRetentionRequest(router, request.method, request.path, `{}`).Code)
	}
	require.Equal(t, []string{"get"}, service.calls)
}

func TestHandlerCancelsPreparationByPolicyRevision(t *testing.T) {
	service := &dataRetentionHandlerFake{}
	router := dataRetentionRouter(service, authn.RoleAdmin)
	response := dataRetentionRequest(router, http.MethodPost, "/cancel-preparation", `{"revision":3}`)

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, []string{"cancel_preparation"}, service.calls)
}

func TestHandlerMapsOperationErrors(t *testing.T) {
	for _, tc := range []struct {
		code   string
		status int
	}{
		{code: "invalid_age", status: http.StatusBadRequest},
		{code: "invalid_backup_choice", status: http.StatusBadRequest},
		{code: "backup_choice_required", status: http.StatusBadRequest},
		{code: "conflict", status: http.StatusConflict},
		{code: "busy", status: http.StatusConflict},
		{code: "preparation_required", status: http.StatusConflict},
		{code: "not_found", status: http.StatusNotFound},
		{code: "unsupported", status: http.StatusNotImplemented},
		{code: "database secret /private/path", status: http.StatusInternalServerError},
	} {
		t.Run(tc.code, func(t *testing.T) {
			service := &dataRetentionHandlerFake{err: errors.New(tc.code)}
			router := dataRetentionRouter(service, authn.RoleAdmin)
			response := dataRetentionRequest(router, http.MethodPost, "/run", `{"revision":0}`)

			require.Equal(t, tc.status, response.Code)
			code := tc.code
			if tc.status == http.StatusInternalServerError {
				code = "internal_error"
			}
			require.JSONEq(t, `{"code":"`+code+`"}`, response.Body.String())
			if tc.status == http.StatusInternalServerError {
				require.Len(t, service.logged, 1)
				require.EqualError(t, service.logged[0], tc.code)
			} else {
				require.Empty(t, service.logged)
			}
		})
	}
}

func TestHandlerRejectsInvalidBodies(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{name: "unknown field", body: `{"revision":0,"extra":1}`},
		{name: "multiple values", body: `{"revision":0} {}`},
		{name: "null body", body: `null`},
		{name: "missing revision", body: `{}`},
		{name: "oversize body", body: `{"revision":0}` + strings.Repeat(" ", 1<<20)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &dataRetentionHandlerFake{}
			router := dataRetentionRouter(service, authn.RoleAdmin)
			response := dataRetentionRequest(router, http.MethodPost, "/run", tc.body)

			require.Equal(t, http.StatusBadRequest, response.Code)
			require.Empty(t, service.calls)
		})
	}
}

func TestHandlerRejectsIncompletePolicyTargets(t *testing.T) {
	for _, target := range []string{"cleanup_snapshots", "message_metadata"} {
		for _, field := range []string{"enabled", "age"} {
			t.Run(target+" missing "+field, func(t *testing.T) {
				var missingTarget string
				if field == "enabled" {
					missingTarget = `{"age":{"days":14}}`
				} else {
					missingTarget = `{"enabled":false}`
				}
				cleanupSnapshots := `{"enabled":false,"age":{"days":7}}`
				messages := `{"enabled":false,"age":{"days":14}}`
				if target == "cleanup_snapshots" {
					cleanupSnapshots = missingTarget
				} else {
					messages = missingTarget
				}
				body := `{"cleanup_snapshots":` + cleanupSnapshots + `,"message_metadata":` + messages + `,"revision":0}`
				for _, endpoint := range []struct{ method, path string }{
					{http.MethodPut, ""},
					{http.MethodPost, "/analyze"},
				} {
					service := &dataRetentionHandlerFake{}
					router := dataRetentionRouter(service, authn.RoleAdmin)
					response := dataRetentionRequest(router, endpoint.method, endpoint.path, body)

					require.Equal(t, http.StatusBadRequest, response.Code)
					require.JSONEq(t, `{"code":"invalid_request"}`, response.Body.String())
					require.Empty(t, service.calls)
				}
			})
		}
	}
}

func TestHandlerAdoptedCompatibility(t *testing.T) {
	mutations := []struct{ method, path, body string }{
		{http.MethodPut, "", `{"cleanup_snapshots":{"enabled":true,"age":{"days":7}},"message_metadata":{"enabled":true,"age":{"days":14}},"revision":0,"backup_choice":"skip"}`},
		{http.MethodPost, "/analyze", `{"cleanup_snapshots":{"enabled":false,"age":{"days":7}},"message_metadata":{"enabled":false,"age":{"days":14}}}`},
		{http.MethodPost, "/run", `{"revision":0}`},
		{http.MethodPost, "/cancel", `{"operation_id":"operation"}`},
		{http.MethodPost, "/cancel-preparation", `{"revision":0}`},
	}
	for _, tc := range mutations {
		service := &dataRetentionHandlerFake{adopted: true}
		router := dataRetentionRouter(service, authn.RoleAdmin)
		response := dataRetentionRequest(router, tc.method, tc.path, tc.body)
		require.Equal(t, http.StatusConflict, response.Code, response.Body.String())
		require.JSONEq(t, `{"code":"cleanup_policy_adopted","settings_path":"/settings/system/data-storage?tab=database#system-database-cleanup"}`, response.Body.String())
		require.Empty(t, service.calls)
	}
	member := &dataRetentionHandlerFake{adopted: true}
	memberRouter := dataRetentionRouter(member, authn.RoleMember)
	require.Equal(t, http.StatusOK, dataRetentionRequest(memberRouter, http.MethodGet, "", "").Code)
	for _, tc := range mutations {
		require.Equal(t, http.StatusForbidden, dataRetentionRequest(memberRouter, tc.method, tc.path, tc.body).Code)
	}
	require.Equal(t, []string{"get"}, member.calls)
}

func TestHandlerDispatchesOperationRoutes(t *testing.T) {
	for _, tc := range []struct {
		method, path, body, call string
		status                   int
	}{
		{http.MethodPut, "", `{"cleanup_snapshots":{"enabled":false,"age":{"days":7}},"message_metadata":{"enabled":false,"age":{"days":14}},"revision":0}`, "save", http.StatusOK},
		{http.MethodPost, "/analyze", `{"cleanup_snapshots":{"enabled":false,"age":{"days":7}},"message_metadata":{"enabled":false,"age":{"days":14}}}`, "analyze", http.StatusAccepted},
		{http.MethodPost, "/run", `{"revision":0}`, "run", http.StatusAccepted},
		{http.MethodPost, "/cancel", `{"operation_id":"operation"}`, "cancel", http.StatusOK},
	} {
		t.Run(tc.call, func(t *testing.T) {
			service := &dataRetentionHandlerFake{}
			router := dataRetentionRouter(service, authn.RoleAdmin)
			response := dataRetentionRequest(router, tc.method, tc.path, tc.body)

			require.Equal(t, tc.status, response.Code, response.Body.String())
			require.Equal(t, []string{tc.call}, service.calls)
			if tc.status == http.StatusAccepted {
				require.JSONEq(t, `{"operation_id":"operation"}`, response.Body.String())
			}
		})
	}
}
