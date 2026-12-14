package controller

import (
	"context"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
)

const (
	copilotAppGrantEnvKey = "KANDEV_COPILOT_APP_GRANT"
	copilotTokenEnvKey    = "COPILOT_GITHUB_TOKEN"
)

// CopilotGrantProbeResolver resolves one workspace-proven grant for a host
// probe. It performs its own live workspace and grant authorization.
type CopilotGrantProbeResolver interface {
	ResolveCopilotGrantForProbe(ctx context.Context, workspaceID, grantID string) (string, string, error)
}

// SetCopilotGrantProbeResolver installs the backend grant resolver used by
// saved Copilot profiles.
func (c *Controller) SetCopilotGrantProbeResolver(resolver CopilotGrantProbeResolver) {
	if c != nil {
		c.copilotGrantProbe = resolver
	}
}

// SetWorkspaceAuthorizer installs the workspace access check used before a
// workspace-scoped saved profile can drive a host probe.
func (c *Controller) SetWorkspaceAuthorizer(authorizer func(context.Context, string) error) {
	if c != nil {
		c.workspaceAuthorizer = authorizer
	}
}

// applyCopilotProbeGrant replaces an opted-in grant selector with the current
// access token. The token is carried separately to the one-shot child boundary;
// the cache identity uses the safe revision.
func (c *Controller) applyCopilotProbeGrant(
	ctx context.Context,
	agentID string,
	profile *models.AgentProfile,
	envVars []dto.ProfileEnvVarDTO,
	resolvedEnv map[string]string,
) (string, string, error) {
	grantID, err := copilotGrantSelector(envVars)
	if err != nil {
		return "", "", err
	}
	removeEnvKey(resolvedEnv, copilotAppGrantEnvKey)
	if grantID == "" {
		return "", "", nil
	}
	if agentID != agents.CopilotACPAgentID || profile == nil ||
		strings.TrimSpace(profile.WorkspaceID) == "" || c.copilotGrantProbe == nil {
		return "", "", ErrInvalidProfileDiscovery
	}
	if existing := envValueFor(resolvedEnv, copilotTokenEnvKey); existing != "" {
		return "", "", ErrInvalidProfileDiscovery
	}
	token, revision, err := c.copilotGrantProbe.ResolveCopilotGrantForProbe(ctx, profile.WorkspaceID, grantID)
	if err != nil || strings.TrimSpace(token) == "" {
		return "", "", ErrInvalidProfileDiscovery
	}
	resolvedEnv[copilotTokenEnvKey] = token
	return grantID, revision, nil
}

func copilotGrantSelector(envVars []dto.ProfileEnvVarDTO) (string, error) {
	for _, envVar := range envVars {
		if !strings.EqualFold(strings.TrimSpace(envVar.Key), copilotAppGrantEnvKey) {
			continue
		}
		if strings.TrimSpace(envVar.SecretID) != "" {
			return "", ErrInvalidProfileDiscovery
		}
		return strings.TrimSpace(envVar.Value), nil
	}
	return "", nil
}

func envValueFor(env map[string]string, key string) string {
	for name, value := range env {
		if strings.EqualFold(strings.TrimSpace(name), key) {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func removeEnvKey(env map[string]string, key string) {
	for name := range env {
		if strings.EqualFold(strings.TrimSpace(name), key) {
			delete(env, name)
		}
	}
}
