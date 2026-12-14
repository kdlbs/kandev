package lifecycle

import (
	"context"
	"errors"

	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
)

// ResolveUtilityProfileEnvironment resolves the already authorized profile snapshot.
func (m *Manager) ResolveUtilityProfileEnvironment(ctx context.Context, agentName string, values []settingsmodels.ProfileEnvVar) (map[string]string, error) {
	agentConfig, ok := m.registry.Get(agentName)
	if !ok {
		return nil, errors.New("utility agent is unavailable")
	}
	var defaults map[string]string
	if rt := agentConfig.Runtime(); rt != nil {
		defaults = rt.Env
	}
	return runtimeenv.ResolveProfile(ctx, values, defaults, func(ctx context.Context, definition runtimeenv.Definition) (string, error) {
		if definition.WorkspaceSecretSlotID != "" {
			return m.resolveWorkspaceSlotValue(ctx, definition.WorkspaceSecretSlotID, definition.Key, false)
		}
		return m.revealProfileSecret(ctx, definition.SecretID, definition.Key)
	})
}
