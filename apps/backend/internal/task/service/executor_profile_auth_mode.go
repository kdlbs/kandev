package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/launchclass"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// executorProfileProxyUpstreamKey is reserved for server route registration.
// A profile can never select an upstream, even for an administrator.
const executorProfileProxyUpstreamKey = "proxy_upstream_url"

// validateExecutorProfileAuthConfig validates the agent authentication
// configuration after the caller has been authorized. An owned profile alone
// grants no administrator authority over the reserved upstream key.
func (s *Service) validateExecutorProfileAuthConfig(ctx context.Context, config map[string]string) error {
	if err := authmode.ValidateConfig(config); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidExecutorConfig, err)
	}
	if err := remoteauth.ValidateProxyBindingsConfig(config); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidExecutorConfig, err)
	}
	if err := s.validateLLMProxyBindingRoutes(ctx, config); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidExecutorConfig, err)
	}
	forbidden, rerr := s.executorProfileProxyUpstreamConflict(ctx, config)
	switch {
	case errors.Is(rerr, ErrInvalidExecutorConfig):
		return rerr
	case forbidden:
		return ErrExecutorProfileProxyUpstreamForbidden
	default:
		return nil
	}
}

// executorProfileProxyUpstreamConflict reports whether the configuration
// supplies a proxy upstream. A non-admin override is forbidden at save; an
// administrator still cannot store one because only the server route
// registry may select an upstream.
func (s *Service) executorProfileProxyUpstreamConflict(
	ctx context.Context,
	config map[string]string,
) (forbidden bool, err error) {
	if strings.TrimSpace(config[executorProfileProxyUpstreamKey]) == "" {
		return false, nil
	}
	if !s.executorConfigurationManager(ctx) {
		return true, nil
	}
	return false, fmt.Errorf("%w: %s is reserved for server routes",
		ErrInvalidExecutorConfig, executorProfileProxyUpstreamKey)
}

// validateExecutorProfileLaunchPolicy re-checks the stored profile at the
// launch boundary. It never needs caller authority because the profile has
// already been authorized; a reserved field is a launch failure regardless of
// who saved it earlier.
func validateExecutorProfileLaunchPolicy(config map[string]string) error {
	if err := authmode.ValidateConfig(config); err != nil {
		return fmt.Errorf("%w: %w", launchclass.ErrProviderMisconfigured, err)
	}
	if err := remoteauth.ValidateProxyBindingsConfig(config); err != nil {
		return fmt.Errorf("%w: %w", launchclass.ErrProviderMisconfigured, err)
	}
	if strings.TrimSpace(config[executorProfileProxyUpstreamKey]) != "" {
		return fmt.Errorf("%w: %s is reserved for server routes",
			launchclass.ErrProviderMisconfigured, executorProfileProxyUpstreamKey)
	}
	return nil
}

// ResolveExecutorProfileAuthMode resolves the effective agent authentication
// mode for an authorized executor profile.
func ResolveExecutorProfileAuthMode(
	executorType models.ExecutorType,
	profile *models.ExecutorProfile,
	agentDeclaresProviderEnv bool,
) (authmode.Mode, error) {
	if profile == nil {
		return authmode.Resolve(authmode.Input{
			ExecutorType:             string(executorType),
			AgentDeclaresProviderEnv: agentDeclaresProviderEnv,
		})
	}
	return authmode.Resolve(authmode.Input{
		ExecutorType:             string(executorType),
		Config:                   profile.Config,
		AgentDeclaresProviderEnv: agentDeclaresProviderEnv,
	})
}
