package lifecycle

import (
	"context"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/task/models"
)

// restoreKubernetesWorkspaceSlots reloads declarations instead of persisting
// credential choices in worker metadata. The returned keys supersede legacy refs.
func (m *Manager) restoreKubernetesWorkspaceSlots(ctx context.Context, req *ExecutorCreateRequest) (map[string]bool, error) {
	session, profile, err := m.kubernetesWorkspaceSlotSource(ctx, req)
	if err != nil {
		return nil, err
	}
	keys := make(map[string]bool)
	if profile == nil {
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
	values, err := m.terminalEffectiveProfileEnv(ctx, profile)
	if err != nil {
		return nil, err
	}
	definitions, err := m.kubernetesWorkspaceSlotDefinitions(ctx, req, values)
	if err != nil {
		return nil, err
	}
	if err := m.preflightWorkspaceSlots(ctx, definitions); err != nil {
		return nil, err
	}
	resolved, _, err := runtimeenv.Resolve(ctx, definitions, func(ctx context.Context, definition runtimeenv.Definition) (string, error) {
		return m.resolveWorkspaceSlotValue(ctx, definition.WorkspaceSecretSlotID, definition.Key, false)
	})
	if err != nil {
		return nil, err
	}
	if req.Env == nil {
		req.Env = make(map[string]string)
	}
	for key, value := range resolved {
		req.Env[key] = value
	}
	return keys, nil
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
	if err != nil {
		return nil, nil, err
	}
	if profile == nil {
		return nil, nil, ErrProfileSecretUnavailable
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
	for _, entry := range values {
		if entry.WorkspaceSecretSlotID != "" {
			definitions = append(definitions, runtimeenv.Definition{Key: entry.Key, WorkspaceSecretSlotID: entry.WorkspaceSecretSlotID, Origin: runtimeenv.OriginExecutorProfile})
		}
	}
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
