package executor

import (
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/launchclass"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// defaultAgentAuthMode applies the AC-002.3 default matrix when no profile
// supplied an explicit mode or managed intent.
func defaultAgentAuthMode(executorType string) authmode.Mode {
	if strings.TrimSpace(executorType) == "" {
		return ""
	}
	executor := models.ExecutorType(executorType)
	if !models.IsRemoteExecutorType(executor) {
		return ""
	}
	if executor == models.ExecutorTypeSSH {
		return authmode.Executor
	}
	return authmode.Managed
}

// defaultAgentAuthModeWithMetadata applies the default matrix while honoring
// legacy selected credential methods carried in task or session metadata.
func defaultAgentAuthModeWithMetadata(executorType string, metadata map[string]interface{}) authmode.Mode {
	config := make(map[string]string, 2)
	for _, key := range []string{"remote_credentials", "remote_auth_secrets"} {
		if raw, ok := metadata[key].(string); ok && strings.TrimSpace(raw) != "" {
			config[key] = raw
		}
	}
	if len(config) == 0 {
		return defaultAgentAuthMode(executorType)
	}
	mode, err := authmode.Resolve(authmode.Input{ExecutorType: executorType, Config: config})
	if err != nil {
		return defaultAgentAuthMode(executorType)
	}
	return mode
}

const executorProfileProxyUpstreamKey = "proxy_upstream_url"

// validateStoredExecutorProfileLaunchPolicy re-checks a profile loaded after
// the initial admission, such as the profile recorded by a Kubernetes resume.
// The profile is already authorized; a reserved field or malformed explicit
// mode is a stable provider misconfiguration.
func validateStoredExecutorProfileLaunchPolicy(config map[string]string) error {
	if err := authmode.ValidateConfig(config); err != nil {
		return fmt.Errorf("%w: %w", launchclass.ErrProviderMisconfigured, err)
	}
	if strings.TrimSpace(config[executorProfileProxyUpstreamKey]) != "" {
		return fmt.Errorf("%w: %s is reserved for server routes",
			launchclass.ErrProviderMisconfigured, executorProfileProxyUpstreamKey)
	}
	return nil
}
