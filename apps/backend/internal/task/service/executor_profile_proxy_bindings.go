package service

import (
	"context"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
)

// LLMProxyRouteValidator validates one server-owned route and its selected
// auth kind before a profile can save it. It is wired by the backend app so the
// task service never imports the broker registry.
type LLMProxyRouteValidator func(ctx context.Context, routeID, authKind string) error

// LLMProxyHandleValidator validates one protected handle selection against
// current metadata and the saving actor's workspace entitlement.
type LLMProxyHandleValidator func(
	ctx context.Context,
	workspaceID, handleID, routeID, authKind string,
) error

// SetLLMProxyRouteValidator wires the server route registry.
func (s *Service) SetLLMProxyRouteValidator(validator LLMProxyRouteValidator) {
	s.llmProxyRouteValidator = validator
}

// SetLLMProxyHandleValidator wires protected handle metadata validation.
func (s *Service) SetLLMProxyHandleValidator(validator LLMProxyHandleValidator) {
	s.llmProxyHandleValidator = validator
}

func (s *Service) validateLLMProxyBindingRoutes(ctx context.Context, config map[string]string) error {
	bindings, err := remoteauth.ProxyBindingsFromConfig(config)
	if err != nil {
		return err
	}
	for agentID, binding := range bindings {
		adapter := agents.ProxyAdapterSpecForID(agentID)
		if adapter == nil {
			return fmt.Errorf(
				"%w: %s: agent %q has no supported llm proxy adapter",
				remoteauth.ErrLLMProxyBindingConfig, remoteauth.LLMProxyBindingsConfigKey, agentID)
		}
		for _, credential := range binding.Credentials {
			if !agents.ProxyAdapterSupportsRoute(adapter, credential.RouteID) {
				return fmt.Errorf(
					"%w: %s: route %q is not supported by agent %q",
					remoteauth.ErrLLMProxyBindingConfig, remoteauth.LLMProxyBindingsConfigKey,
					credential.RouteID, agentID)
			}
			if s.llmProxyRouteValidator != nil {
				if err := s.llmProxyRouteValidator(ctx, credential.RouteID, string(credential.AuthKind)); err != nil {
					return fmt.Errorf(
						"%w: agent %q selects route %q that is not registered or does not allow that auth kind",
						remoteauth.ErrLLMProxyBindingConfig, agentID, credential.RouteID)
				}
			}
			if credential.HandleID != "" {
				if s.llmProxyHandleValidator == nil {
					return fmt.Errorf("%w: protected handle validation is unavailable",
						remoteauth.ErrLLMProxyBindingConfig)
				}
				if err := s.llmProxyHandleValidator(
					ctx, credential.WorkspaceID, credential.HandleID,
					credential.RouteID, string(credential.AuthKind)); err != nil {
					return fmt.Errorf(
						"%w: %s: agent %q selects a protected handle that is unavailable, revoked, or not authorized: %v",
						remoteauth.ErrLLMProxyBindingConfig, remoteauth.LLMProxyBindingsConfigKey, agentID, err)
				}
			}
		}
	}
	return nil
}
