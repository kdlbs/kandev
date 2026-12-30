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
	definition := runtimeenv.Definition{
		Key:      method.EnvVar,
		SecretID: secretID,
		Origin:   runtimeenv.OriginManagedCredentials,
	}
	if secrets.IsOrgSecretID(secretID) {
		if _, err := m.ValidateOrgSecretReference(ctx, secretID, req.WorkspaceID); err != nil {
			return runtimeenv.Definition{}, false, fmt.Errorf("%w: secret for %s", ErrSelectedAuthUnavailable, method.EnvVar)
		}
		return definition, true, nil
	}
	if m.secretStore == nil {
		return runtimeenv.Definition{}, false, fmt.Errorf("%w: secret store is unavailable", ErrSelectedAuthUnavailable)
	}
	if scoped, ok := m.secretStore.(secrets.ScopedSecretStore); ok && req.WorkspaceID != "" {
		secret, err := scoped.GetForWorkspace(ctx, secretID, req.WorkspaceID)
		if err != nil {
			return runtimeenv.Definition{}, false, fmt.Errorf("%w: secret for %s", ErrSelectedAuthUnavailable, method.EnvVar)
		}
		if secret.Scope == secrets.ScopeWorkspace {
			definition.WorkspaceID = req.WorkspaceID
		}
	} else if err := secrets.ValidateGlobalReference(ctx, m.secretStore, secretID); err != nil {
		return runtimeenv.Definition{}, false, fmt.Errorf("%w: secret for %s", ErrSelectedAuthUnavailable, method.EnvVar)
	}
	return definition, true, nil
}

// selectedCredentialFiles returns the explicitly selected file methods from
// the authorized profile config, falling back to legacy metadata only when no
// profile was resolved.
func selectedCredentialFiles(req *ExecutorCreateRequest) ([]string, error) {
	return selectedCredentialFilesFrom(req.ExecutorProfileResolved, req.ExecutorProfileConfig, req.Metadata)
}

func selectedCredentialFilesFrom(
	profileResolved bool,
	profileConfig map[string]string,
	metadata map[string]interface{},
) ([]string, error) {
	raw := ""
	if profileResolved {
		raw = profileConfig["remote_credentials"]
	} else {
		raw = getMetadataString(metadata, "remote_credentials")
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

// resolveExecutorSelectedAuthEnv resolves the selected environment-based
// authentication methods for one agent from the authorized executor profile.
// Methods selected for other agents are ignored. The identifiers come from the
// profile; the revealed values are placed only in the subprocess environment.
func (m *Manager) resolveExecutorSelectedAuthEnv(
	ctx context.Context,
	agentConfig agents.Agent,
	executorProfileConfig map[string]string,
	workspaceID string,
) (map[string]string, error) {
	if agentConfig == nil || len(executorProfileConfig) == 0 {
		return nil, nil
	}
	if strings.EqualFold(strings.TrimSpace(executorProfileConfig["auth_mode"]), string(authmode.Executor)) {
		return nil, nil
	}
	raw := executorProfileConfig["remote_auth_secrets"]
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var values map[string]*string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, fmt.Errorf("%w: selected authentication bindings are invalid", ErrSelectedAuthUnavailable)
	}
	catalog := remoteauth.BuildCatalogForHost([]agents.Agent{agentConfig}, runtime.GOOS, "")
	prefix := "agent:" + agentConfig.ID() + ":"
	result := make(map[string]string)
	for methodID, secretID := range values {
		if secretID == nil || strings.TrimSpace(*secretID) == "" || methodID == gitHubCLIEnvMethodID {
			continue
		}
		if !strings.HasPrefix(methodID, prefix) {
			continue
		}
		method, ok := catalog.FindMethod(methodID)
		if !ok || method.Type != authMethodTypeEnv || method.EnvVar == "" {
			return nil, fmt.Errorf("%w: selected authentication method is unavailable for the active agent", ErrSelectedAuthUnavailable)
		}
		value, err := m.requireSelectedAuthValue(ctx, *secretID, workspaceID, method.EnvVar)
		if err != nil {
			return nil, err
		}
		result[method.EnvVar] = value
	}
	return result, nil
}

func (m *Manager) requireSelectedAuthValue(ctx context.Context, secretID, workspaceID, envVar string) (string, error) {
	value, err := revealSelectedAuthSecret(ctx, m.secretStore, secretID, workspaceID, envVar)
	if err != nil {
		return "", fmt.Errorf("%w: secret for %s", ErrSelectedAuthUnavailable, envVar)
	}
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%w: secret for %s is empty or invalid", ErrSelectedAuthUnavailable, envVar)
	}
	return value, nil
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
