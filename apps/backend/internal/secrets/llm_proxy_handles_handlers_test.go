package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
)

func newHandleHandlerRouter(t *testing.T, service *Service, identity authn.Identity) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(authn.WithIdentity(c.Request.Context(), identity))
		c.Next()
	})
	NewHandler(service, testLogger(t)).registerHTTP(router)
	return router
}

func TestLLMProxyHandleHTTPRoutes(t *testing.T) {
	store := newTestSQLiteStore(t)
	ensureHandleTestWorkspace(t, store, "ws-1")
	service := NewService(store, testLogger(t))
	service.SetAuthEnabled(func() bool { return true })
	service.SetLLMProxyHandleRouteValidator(func(context.Context, string, string) (string, error) {
		return string(llmproxy.AuthBearer), nil
	})
	service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return authz.Decision{
			Role:   authz.WorkspaceRoleOwner,
			Scopes: authz.NewSet(authz.ScopeWorkspaceRead, authz.ScopeSessionPrompt, authz.ScopeSecretManage),
		}, nil
	})
	admin := authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin}
	handle, err := service.CreateLLMProxyHandle(
		authn.WithIdentity(context.Background(), admin), "ws-1",
		&CreateLLMProxySecretHandleRequest{Name: "key", Value: "upstream", RouteID: "/openai"})
	require.NoError(t, err)

	member := authn.Identity{UserID: "member-1", Role: authn.RoleMember}
	router := newHandleHandlerRouter(t, service, member)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-1/llm-proxy-secret-handles", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code)
	var listed []map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &listed))
	require.Len(t, listed, 1)
	require.NotContains(t, listed[0], "value")
	require.NotContains(t, listed[0], "encrypted_value")

	router = newHandleHandlerRouter(t, service, admin)
	request = httptest.NewRequest(http.MethodDelete,
		"/api/v1/workspaces/ws-1/llm-proxy-secret-handles/"+handle.ID, nil)
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusNoContent, recorder.Code)
	_, err = store.GetLLMProxyHandle(context.Background(), handle.ID)
	require.ErrorIs(t, err, ErrNotFound)

	service.SetAuthEnabled(func() bool { return false })
	router = newHandleHandlerRouter(t, service, member)
	request = httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-1/llm-proxy-secret-handles", nil)
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusForbidden, recorder.Code)
	require.Contains(t, recorder.Body.String(), "multi-user authentication")
}

func TestRevokeLLMProxyHandleCrossWorkspace(t *testing.T) {
	store := newTestSQLiteStore(t)
	ensureHandleTestWorkspace(t, store, "ws-1")
	ensureHandleTestWorkspace(t, store, "ws-2")
	service := NewService(store, testLogger(t))
	service.SetAuthEnabled(func() bool { return true })
	service.SetLLMProxyHandleRouteValidator(func(context.Context, string, string) (string, error) {
		return string(llmproxy.AuthBearer), nil
	})
	service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return authz.Decision{
			Role:   authz.WorkspaceRoleOwner,
			Scopes: authz.NewSet(authz.ScopeWorkspaceRead, authz.ScopeSessionPrompt, authz.ScopeSecretManage),
		}, nil
	})
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin})
	handle, err := service.CreateLLMProxyHandle(ctx, "ws-1",
		&CreateLLMProxySecretHandleRequest{Name: "key", Value: "upstream", RouteID: "/openai"})
	require.NoError(t, err)
	require.ErrorIs(t, service.RevokeLLMProxyHandle(ctx, "ws-2", handle.ID), ErrNotFound)
	require.NoError(t, service.RevokeLLMProxyHandle(ctx, "ws-1", handle.ID))
	require.ErrorIs(t, service.RevokeLLMProxyHandle(ctx, "ws-1", handle.ID), ErrNotFound)
}

func TestLLMProxyHandleUnavailableReturns503(t *testing.T) {
	store := newTestSQLiteStore(t)
	ensureHandleTestWorkspace(t, store, "ws-1")
	service := NewService(store, testLogger(t))
	service.SetAuthEnabled(func() bool { return true })
	service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return authz.Denied(), errors.New("authority database is down")
	})
	router := newHandleHandlerRouter(t, service, authn.Identity{UserID: "member-1", Role: authn.RoleMember})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-1/llm-proxy-secret-handles", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
	require.JSONEq(t, `{"error":"llm proxy credential service unavailable"}`, recorder.Body.String())
	require.NotContains(t, recorder.Body.String(), "authority database is down")
}

func TestLLMProxyHandleInternalErrorIsRedacted(t *testing.T) {
	store := newTestSQLiteStore(t)
	ensureHandleTestWorkspace(t, store, "ws-1")
	service := NewService(store, testLogger(t))
	service.SetAuthEnabled(func() bool { return true })
	service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return authz.Decision{
			Role:   authz.WorkspaceRoleOwner,
			Scopes: authz.NewSet(authz.ScopeWorkspaceRead, authz.ScopeSessionPrompt),
		}, nil
	})
	require.NoError(t, store.db.Close())

	router := newHandleHandlerRouter(t, service, authn.Identity{UserID: "member-1", Role: authn.RoleMember})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-1/llm-proxy-secret-handles", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	require.JSONEq(t, `{"error":"internal error"}`, recorder.Body.String())
	require.NotContains(t, recorder.Body.String(), "database is closed")
}
