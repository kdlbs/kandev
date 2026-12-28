package lifecycle

import (
	"context"
	"errors"
	"maps"

	"github.com/kandev/kandev/internal/agent/agents"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

const recoveryAutomationIDMetadataKey = "automation_id"

func (r *KubernetesExecutor) revealKubernetesRecoverySecret(ctx context.Context, req *ExecutorCreateRequest, envKey, id string) (string, error) {
	if secrets.IsOrgSecretID(id) {
		if r.resolveRecoverySecret == nil {
			return "", secrets.ErrOrgSecretNotPermitted
		}
		return r.resolveRecoverySecret(ctx, req, envKey, id)
	}
	if r.secretStore == nil {
		return "", secrets.ErrNotFound
	}
	return r.secretStore.Reveal(ctx, id)
}

func (m *Manager) resolveKubernetesRecoverySecret(ctx context.Context, req *ExecutorCreateRequest, envKey, id string) (string, error) {
	if req == nil || req.TaskID == "" || req.SessionID == "" || m.executorAdmission == nil || m.executorProfileReader == nil {
		return "", secrets.ErrOrgSecretNotPermitted
	}
	session, err := m.executorProfileReader.GetTaskSession(ctx, req.SessionID)
	if err != nil {
		return "", err
	}
	if session == nil || session.TaskID != req.TaskID {
		return "", secrets.ErrOrgSecretNotPermitted
	}
	// Executor admission restores the persisted session actor through current
	// account authority. Recovery never adopts the configuring workspace owner.
	ctx, err = m.executorAdmission(ctx, req.SessionID, getMetadataString(req.Metadata, "executor_id"), session.ExecutorProfileID)
	if err != nil {
		return "", err
	}
	task, err := m.executorProfileReader.GetTask(ctx, req.TaskID)
	if err != nil {
		return "", err
	}
	if task == nil {
		return "", secrets.ErrOrgSecretNotPermitted
	}
	automationID := getMetadataString(task.Metadata, recoveryAutomationIDMetadataKey)
	runID := getMetadataString(task.Metadata, models.MetaKeyAutomationRunID)
	if automationID != "" && runID != "" {
		current := *req
		current.Metadata = maps.Clone(req.Metadata)
		current.Metadata[recoveryAutomationIDMetadataKey] = automationID
		current.Metadata[models.MetaKeyAutomationRunID] = runID
		req = &current
	}
	ctx = m.secretContext(ctx, "", secrets.WorkspaceSecretUse{
		TaskID: req.TaskID, SessionID: req.SessionID, AutomationRunID: automationRunIDForLaunch(&LaunchRequest{Metadata: req.Metadata}), ActorUserID: launchActorUserID(ctx),
	})
	id, err = m.effectiveExecutorProfileSecretID(ctx, req, session.ExecutorProfileID, envKey, id)
	if err != nil {
		return "", err
	}
	return m.revealProfileSecret(ctx, id, envKey)
}

func kubernetesAutomationCredentialRecovery(req *ExecutorCreateRequest) bool {
	return req != nil && getMetadataString(req.Metadata, recoveryAutomationIDMetadataKey) != "" && getMetadataString(req.Metadata, models.MetaKeyAutomationRunID) != ""
}

type automationPersonalCredentialBindingReader interface {
	ResolveAutomationPersonalCredentialBindings(context.Context, string, string, string) ([]AutomationCredentialBinding, error)
}

func (m *Manager) effectiveExecutorProfileSecretID(ctx context.Context, req *ExecutorCreateRequest, profileID, envKey, id string) (string, error) {
	if !kubernetesAutomationCredentialRecovery(req) {
		return id, nil
	}
	if profileID == "" {
		return "", ErrAutomationCredentialUnavailable
	}
	if recorded := getMetadataString(req.Metadata, MetadataKeyExecutorProfileID); recorded != "" && recorded != profileID {
		return "", ErrAutomationCredentialUnavailable
	}
	reader, ok := m.automationCredentialBindingReader.(automationPersonalCredentialBindingReader)
	if !ok {
		return "", ErrAutomationCredentialStorage
	}
	bindings, err := reader.ResolveAutomationPersonalCredentialBindings(ctx, req.TaskID, getMetadataString(req.Metadata, recoveryAutomationIDMetadataKey), getMetadataString(req.Metadata, models.MetaKeyAutomationRunID))
	if err != nil {
		return "", err
	}
	for _, binding := range bindings {
		if binding.Kind == "personal" && binding.ProfileID == profileID && binding.Key == envKey {
			return m.effectivePersonalProfileSecretID(ctx, profileID, envKey, id, binding)
		}
	}
	return id, nil
}

func (m *Manager) effectivePersonalProfileSecretID(ctx context.Context, profileID, envKey, id string, binding AutomationCredentialBinding) (string, error) {
	if binding.SourceSecretID != id {
		return "", ErrAutomationCredentialUnavailable
	}
	profile, err := m.executorProfileReader.GetExecutorProfile(ctx, profileID)
	if err != nil {
		return "", err
	}
	if profile == nil {
		return "", ErrAutomationCredentialUnavailable
	}
	var definitions []runtimeenv.Definition
	appendProfileDefinitions(&definitions, profile.EnvVars, runtimeenv.OriginExecutorProfile)
	if err := applyPersonalCredentialBinding("", profileID, binding, definitions); err != nil {
		return "", err
	}
	for _, definition := range definitions {
		if definition.Key == envKey {
			return definition.SecretID, nil
		}
	}
	return "", ErrAutomationCredentialUnavailable
}

// resolveSessionProfile resolves a session's agent profile. Only a dynamic
// profile falls back to the profile it selected; a fixed profile ignores it.
func (m *Manager) resolveSessionProfile(
	ctx context.Context, agentProfileID, executionProfileID string,
) (*AgentProfileInfo, error) {
	profile, err := m.profileResolver.ResolveProfile(ctx, agentProfileID)
	if errors.Is(err, ErrVirtualProfile) && executionProfileID != "" {
		return m.profileResolver.ResolveProfile(ctx, executionProfileID)
	}
	return profile, err
}

func (m *Manager) kubernetesRecoveryAgent(ctx context.Context, sessionID string) (agents.Agent, error) {
	if m.executorProfileReader == nil || m.profileResolver == nil || m.registry == nil {
		return nil, secrets.ErrOrgSecretNotPermitted
	}
	session, err := m.executorProfileReader.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil || session.AgentProfileID == "" {
		return nil, secrets.ErrOrgSecretNotPermitted
	}
	profile, err := m.resolveSessionProfile(ctx, session.AgentProfileID, session.ExecutionProfileID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, secrets.ErrOrgSecretNotPermitted
	}
	name := firstNonEmpty(profile.AgentName, profile.AgentID)
	agent, ok := m.registry.Get(name)
	if !ok {
		return nil, secrets.ErrOrgSecretNotPermitted
	}
	return agent, nil
}
