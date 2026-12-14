package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

// restoreKubernetesWorkspaceSlots reloads declarations instead of persisting
// credential choices in worker metadata. The returned keys supersede legacy refs.
func (m *Manager) restoreKubernetesWorkspaceSlots(ctx context.Context, req *ExecutorCreateRequest) (map[string]bool, error) {
	keys, err := recordedWorkspaceSlotKeys(req.Metadata)
	if err != nil {
		return nil, err
	}
	session, profile, err := m.kubernetesWorkspaceSlotSource(ctx, req)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		if len(keys) != 0 {
			return nil, ErrProfileSecretUnavailable
		}
		return keys, nil
	}
	for _, entry := range profile.EnvVars {
		if entry.WorkspaceSecretSlotID != "" {
			keys[entry.Key] = true
		}
	}
	if len(keys) == 0 {
		return keys, nil
	}
	ctx, err = m.admitWorkspaceSlotRecovery(ctx, req, session)
	if err != nil {
		return nil, err
	}
	resolved, err := m.resolveKubernetesWorkspaceSlotValues(ctx, req, profile, keys)
	if err != nil {
		return nil, err
	}
	if req.Env == nil {
		req.Env = make(map[string]string)
	}
	for key := range keys {
		delete(req.Env, key)
	}
	for key, value := range resolved {
		req.Env[key] = value
	}
	return keys, nil
}

func (m *Manager) resolveKubernetesWorkspaceSlotValues(ctx context.Context, req *ExecutorCreateRequest, profile *models.ExecutorProfile, keys map[string]bool) (map[string]string, error) {
	selected := make([]models.ProfileEnvVar, 0, len(profile.EnvVars))
	for _, entry := range profile.EnvVars {
		if keys[entry.Key] {
			selected = append(selected, entry)
		}
	}
	definitions, err := m.kubernetesWorkspaceSlotDefinitions(ctx, req, selected)
	if err != nil {
		return nil, err
	}
	current := *profile
	current.EnvVars = automationCredentialProfileEnvVars(definitions, runtimeenv.OriginExecutorProfile)
	values, err := m.terminalEffectiveProfileEnv(ctx, &current)
	if err != nil {
		return nil, err
	}
	definitions = nil
	appendProfileDefinitions(&definitions, values, runtimeenv.OriginExecutorProfile)
	if err := m.preflightWorkspaceSlots(ctx, definitions); err != nil {
		return nil, err
	}
	if err := m.persistWorkspaceSlotRecoveryProvenance(ctx, req, definitions); err != nil {
		return nil, err
	}
	operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
	resolved, _, err := runtimeenv.Resolve(ctx, definitions, func(ctx context.Context, definition runtimeenv.Definition) (string, error) {
		return m.resolveEnvironmentDefinitionForUse(ctx, definition, operation.use)
	})
	if err != nil {
		return nil, err
	}
	return resolved, nil
}

func (m *Manager) kubernetesWorkspaceSlotSource(ctx context.Context, req *ExecutorCreateRequest) (*models.TaskSession, *models.ExecutorProfile, error) {
	if m.executorProfileReader == nil || req == nil || req.SessionID == "" {
		return nil, nil, nil
	}
	session, err := m.executorProfileReader.GetTaskSession(ctx, req.SessionID)
	if err != nil {
		return nil, nil, err
	}
	if session == nil || session.ExecutorProfileID == "" {
		return nil, nil, nil
	}
	if session.TaskID != req.TaskID {
		return nil, nil, ErrProfileSecretUnavailable
	}
	profile, err := m.executorProfileReader.GetExecutorProfile(ctx, session.ExecutorProfileID)
	if errors.Is(err, repoerrors.ErrExecutorProfileNotFound) {
		return session, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if profile == nil {
		return session, nil, nil
	}
	return session, profile, nil
}

func (m *Manager) admitWorkspaceSlotRecovery(ctx context.Context, req *ExecutorCreateRequest, session *models.TaskSession) (context.Context, error) {
	if m.executorAdmission == nil {
		return ctx, ErrProfileSecretUnavailable
	}
	ctx, err := m.executorAdmission(ctx, session.ID, "", session.ExecutorProfileID)
	if err != nil {
		return ctx, err
	}
	return m.terminalSecretContext(ctx, session.ID, req.TaskEnvironmentID)
}

func (m *Manager) kubernetesWorkspaceSlotDefinitions(ctx context.Context, req *ExecutorCreateRequest, values []models.ProfileEnvVar) ([]runtimeenv.Definition, error) {
	definitions := make([]runtimeenv.Definition, 0, len(values))
	appendProfileDefinitions(&definitions, values, runtimeenv.OriginExecutorProfile)
	if !suppressDirectProviderCredentials(req) {
		return definitions, nil
	}
	agent, err := m.kubernetesRecoveryAgent(ctx, req.SessionID)
	if err != nil {
		return nil, err
	}
	if req.LLMProxy != nil {
		return filterProxyProviderDefinitions(definitions, proxyLaunchStripKeys(&LaunchRequest{LLMProxy: req.LLMProxy}, agent)), nil
	}
	return filterExecutorModeProviderDefinitions(definitions, agent), nil
}

// This inventory records required key provenance, never a binding or secret choice.
const metadataWorkspaceSlotKeys = models.RequiredWorkspaceProfileEnvKeys

func recordedWorkspaceSlotKeys(metadata map[string]interface{}) (map[string]bool, error) {
	keys := make(map[string]bool)
	value, exists := metadata[metadataWorkspaceSlotKeys]
	if !exists {
		return keys, nil
	}
	raw, ok := value.(string)
	if !ok || raw == "" {
		return nil, ErrProfileSecretUnavailable
	}
	var names []string
	if err := json.Unmarshal([]byte(raw), &names); err != nil {
		return nil, ErrProfileSecretUnavailable
	}
	for _, key := range names {
		if !kubernetesEnvironmentKey.MatchString(key) {
			return nil, ErrProfileSecretUnavailable
		}
		keys[key] = true
	}
	return keys, nil
}

func recordWorkspaceSlotKeys(req *LaunchRequest, definitions []runtimeenv.Definition) {
	if req.ExecutorType != string(models.ExecutorTypeKubernetes) {
		return
	}
	keys := make(map[string]bool)
	for _, definition := range definitions {
		if definition.Origin == runtimeenv.OriginExecutorProfile && definition.WorkspaceSecretSlotID != "" {
			keys[definition.Key] = true
		}
	}
	names := make([]string, 0, len(keys))
	for key := range keys {
		names = append(names, key)
	}
	sort.Strings(names)
	encoded, _ := json.Marshal(names)
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	req.Metadata[metadataWorkspaceSlotKeys] = string(encoded)
}

func copyWorkspaceSlotInventory(req *ExecutorCreateRequest, metadata map[string]interface{}) {
	if raw := getMetadataString(req.Metadata, metadataWorkspaceSlotKeys); raw != "" {
		metadata[metadataWorkspaceSlotKeys] = raw
	}
}
