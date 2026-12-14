package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
)

func TestExecutorProfileProxyHandleValidation(t *testing.T) {
	t.Parallel()

	service := &Service{}
	service.SetLLMProxyRouteValidator(func(context.Context, string, string) error { return nil })
	service.SetLLMProxyHandleValidator(func(
		_ context.Context, workspaceID, handleID, routeID, authKind string,
	) error {
		require.Equal(t, "ws-1", workspaceID)
		require.Equal(t, "handle-1", handleID)
		require.Equal(t, "/openai", routeID)
		require.Equal(t, "authorization_bearer", authKind)
		return errors.New("auth disabled")
	})
	config := map[string]string{
		"auth_mode":                          "managed",
		remoteauth.LLMProxyBindingsConfigKey: `{"codex-acp":{"mode":"a2","credentials":[{"route_id":"/openai","auth_kind":"authorization_bearer","handle_id":"handle-1","workspace_id":"ws-1"}]}}`,
	}
	err := service.validateLLMProxyBindingRoutes(context.Background(), config)
	require.Error(t, err)
	require.Contains(t, err.Error(), remoteauth.LLMProxyBindingsConfigKey)

	service.SetLLMProxyHandleValidator(nil)
	err = service.validateLLMProxyBindingRoutes(context.Background(), config)
	require.Error(t, err)
}

func TestExecutorProfileOrdinarySecretDoesNotRequireHandleValidator(t *testing.T) {
	t.Parallel()

	service := &Service{}
	service.SetLLMProxyRouteValidator(func(context.Context, string, string) error { return nil })
	config := map[string]string{
		"auth_mode":                          "managed",
		remoteauth.LLMProxyBindingsConfigKey: `{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"secret-1"}]}}`,
	}
	require.NoError(t, service.validateLLMProxyBindingRoutes(context.Background(), config))
}

func TestExecutorProfileRejectsUnsupportedProxyAdapterRoute(t *testing.T) {
	t.Parallel()

	service := &Service{}
	service.SetLLMProxyRouteValidator(func(context.Context, string, string) error { return nil })
	for name, raw := range map[string]string{
		"unknown agent":     `{"unknown-agent":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"s"}]}}`,
		"unsupported route": `{"claude-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"s"}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			err := service.validateLLMProxyBindingRoutes(context.Background(), map[string]string{
				"auth_mode":                          "managed",
				remoteauth.LLMProxyBindingsConfigKey: raw,
			})
			require.Error(t, err)
			require.Contains(t, err.Error(), remoteauth.LLMProxyBindingsConfigKey)
		})
	}
}
