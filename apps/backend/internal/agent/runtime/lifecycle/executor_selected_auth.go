package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/secrets"
)

const gitHubCLIEnvMethodID = "gh_cli_env"

// ErrSelectedAuthUnavailable marks a selected provider binding that cannot be
// resolved. Transports must abort provisioning instead of continuing without
// the admitted credential.
var ErrSelectedAuthUnavailable = errors.New("selected remote authentication is unavailable")

// selectedProviderDefinitions resolves the selected provider method secrets
// for the active agent from the current authorized profile. Values become
// managed-credential definitions so the normal conflict veto still applies.
func (m *Manager) selectedProviderDefinitions(
	ctx context.Context,
	req *LaunchRequest,
	agentConfig agents.Agent,
) ([]runtimeenv.Definition, error) {
	if req == nil || agentConfig == nil || req.AgentAuthMode == authmode.Executor {
		return nil, nil
	}
	selections, err := selectedAuthSecrets(req)
	if err != nil {
		return nil, err
	}
	if len(selections) == 0 {
		return nil, nil
	}
	catalog := remoteauth.BuildCatalogForHost([]agents.Agent{agentConfig}, runtime.GOOS, "")
	definitions := make([]runtimeenv.Definition, 0, len(selections))
	for methodID, secretID := range selections {
		definition, ok, err := m.selectedProviderDefinition(ctx, req, agentConfig, catalog, methodID, secretID)
		if err != nil {
			return nil, err
		}
		if ok {
			definitions = append(definitions, definition)
		}
	}
	return definitions, nil
}

func (m *Manager) selectedProviderDefinition(
	ctx context.Context,
	req *LaunchRequest,
	agentConfig agents.Agent,
	catalog remoteauth.Catalog,
	methodID, secretID string,
) (runtimeenv.Definition, bool, error) {
	if methodID == gitHubCLIEnvMethodID || strings.TrimSpace(secretID) == "" {
		return runtimeenv.Definition{}, false, nil
	}
	method, ok := catalog.FindMethod(methodID)
	if !ok || method.Type != authMethodTypeEnv || method.EnvVar == "" {
		if strings.HasPrefix(methodID, "agent:"+agentConfig.ID()+":") {
			return runtimeenv.Definition{}, false, fmt.Errorf("selected authentication method is unavailable for the active agent")
		}
		return runtimeenv.Definition{}, false, nil
	}
	value, revealErr := m.revealSelectedProviderSecret(ctx, req, method.EnvVar, secretID)
	if revealErr != nil {
		if ctx.Err() != nil {
			return runtimeenv.Definition{}, false, fmt.Errorf("selected authentication secret for %s: %w", method.EnvVar, ctx.Err())
		}
		return runtimeenv.Definition{}, false, fmt.Errorf("%w: secret for %s", ErrSelectedAuthUnavailable, method.EnvVar)
	}
	if strings.TrimSpace(value) == "" || strings.Contains(value, "\x00") {
		return runtimeenv.Definition{}, false, fmt.Errorf("%w: secret for %s is empty or unreadable", ErrSelectedAuthUnavailable, method.EnvVar)
	}
	definition := runtimeenv.Definition{
		Key:      method.EnvVar,
		SecretID: secretID,
		Origin:   runtimeenv.OriginManagedCredentials,
	}
	if scoped, ok := m.secretStore.(secrets.ScopedSecretStore); ok && req.WorkspaceID != "" {
		if secret, err := scoped.GetForWorkspace(ctx, secretID, req.WorkspaceID); err == nil && secret.Scope == secrets.ScopeWorkspace {
			definition.WorkspaceID = req.WorkspaceID
		}
	}
	return definition, true, nil
}

// selectedCredentialFiles returns the explicitly selected file methods from
// the authorized profile config, falling back to legacy metadata only when no
// profile was resolved.
func selectedCredentialFiles(req *ExecutorCreateRequest) ([]string, error) {
	raw := ""
	if req.ExecutorProfileResolved {
		raw = req.ExecutorProfileConfig["remote_credentials"]
	} else {
		raw = getMetadataString(req.Metadata, "remote_credentials")
	}
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var ids []string
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return nil, fmt.Errorf("failed to parse remote_credentials: %w", err)
	}
	return ids, nil
}

func (m *Manager) revealSelectedProviderSecret(
	ctx context.Context,
	req *LaunchRequest,
	envKey, secretID string,
) (string, error) {
	if req.WorkspaceID == "" {
		return revealGlobalSecret(ctx, m.secretStore, secretID)
	}
	scoped, ok := m.secretStore.(secrets.ScopedSecretStore)
	if !ok {
		return "", errors.New("workspace-scoped secret storage is unavailable")
	}
	secret, err := scoped.GetForWorkspace(ctx, secretID, req.WorkspaceID)
	if err != nil {
		return "", err
	}
	if secret.Scope == secrets.ScopeWorkspace && m.secretRuntimeResolver != nil {
		return m.secretRuntimeResolver.ResolveWorkspaceValue(ctx, secrets.WorkspaceSecretUse{
			TaskID:      req.TaskID,
			SessionID:   req.SessionID,
			EnvKey:      envKey,
			ActorUserID: launchActorUserID(ctx),
		}, secretID, req.WorkspaceID)
	}
	if secret.Scope == secrets.ScopeWorkspace {
		return scoped.RevealForWorkspace(ctx, secretID, req.WorkspaceID)
	}
	return scoped.RevealGlobal(ctx, secretID)
}

func selectedAuthSecrets(req *LaunchRequest) (map[string]string, error) {
	raw := ""
	if req.ExecutorProfileResolved {
		raw = req.ExecutorProfileConfig["remote_auth_secrets"]
	} else if req.Metadata != nil {
		raw, _ = req.Metadata["remote_auth_secrets"].(string)
	}
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var values map[string]*string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, fmt.Errorf("selected authentication bindings are invalid")
	}
	result := make(map[string]string, len(values))
	for methodID, value := range values {
		if value == nil {
			continue
		}
		result[methodID] = *value
	}
	return result, nil
}
