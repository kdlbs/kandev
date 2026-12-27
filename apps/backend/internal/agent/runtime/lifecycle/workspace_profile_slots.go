package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/agent/agents"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

// SetWorkspaceProfileSlotResolver installs the native binding metadata owner.
// The resolver supplies references only; secret policy still owns value release.
func (m *Manager) SetWorkspaceProfileSlotResolver(resolve func(context.Context, string, string) (string, error)) {
	m.workspaceProfileSlotResolver = resolve
}

func (m *Manager) workspaceSlotContext(ctx context.Context) (context.Context, secretRuntimeOperation, error) {
	operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
	if operation.use.TaskID != "" && m.executorProfileReader != nil {
		task, err := m.executorProfileReader.GetTask(ctx, operation.use.TaskID)
		if err != nil {
			return ctx, operation, err
		}
		if task == nil {
			return ctx, operation, errors.New("task unavailable")
		}
		operation.workspaceID = task.WorkspaceID
	}
	if operation.workspaceID == "" {
		return ctx, operation, errors.New("workspace-provided credential requires a workspace")
	}
	return m.secretContext(ctx, operation.workspaceID, operation.use), operation, nil
}

type workspaceSlotRevisionResolver interface {
	ResolveWorkspaceValueWithRevision(ctx context.Context, use secrets.WorkspaceSecretUse, secretID, workspaceID string) (string, string, error)
}

type workspaceSlotDelivery struct {
	value       string
	workspaceID string
	targetID    string
	revision    string
}

func (m *Manager) resolveWorkspaceSlotValue(ctx context.Context, slot, key string, validateOnly bool) (string, error) {
	delivery, err := m.resolveWorkspaceSlotDelivery(ctx, slot, key, validateOnly)
	return delivery.value, err
}

func (m *Manager) resolveWorkspaceSlotDelivery(ctx context.Context, slot, key string, validateOnly bool) (workspaceSlotDelivery, error) {
	if m.workspaceProfileSlotResolver == nil || m.secretRuntimeResolver == nil {
		return workspaceSlotDelivery{}, profileSecretError(key)
	}
	ctx, operation, err := m.workspaceSlotContext(ctx)
	if err != nil {
		return workspaceSlotDelivery{}, err
	}
	id, err := m.workspaceProfileSlotResolver(ctx, operation.workspaceID, slot)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return workspaceSlotDelivery{}, err
		}
		return workspaceSlotDelivery{}, fmt.Errorf("%w: workspace credential unavailable", ErrProfileSecretUnavailable)
	}
	if id == "" {
		return workspaceSlotDelivery{}, profileSecretError(key)
	}
	use := operation.use
	use.EnvKey = key
	use.ValidateOnly = validateOnly
	var value, revision string
	if !validateOnly {
		if resolver, ok := m.secretRuntimeResolver.(workspaceSlotRevisionResolver); ok {
			value, revision, err = resolver.ResolveWorkspaceValueWithRevision(ctx, use, id, operation.workspaceID)
		} else {
			value, err = m.secretRuntimeResolver.ResolveWorkspaceValue(ctx, use, id, operation.workspaceID)
		}
	} else {
		value, err = m.secretRuntimeResolver.ResolveWorkspaceValue(ctx, use, id, operation.workspaceID)
	}
	if err == nil && !validateOnly && (strings.TrimSpace(value) == "" || strings.Contains(value, "\x00")) {
		return workspaceSlotDelivery{}, profileSecretError(key)
	}
	return workspaceSlotDelivery{
		value: value, workspaceID: operation.workspaceID, targetID: id, revision: revision,
	}, err
}

func (m *Manager) preflightWorkspaceSlots(ctx context.Context, definitions []runtimeenv.Definition) error {
	if !hasWorkspaceSlotDefinitions(definitions) {
		return nil
	}
	_, err := runtimeenv.Preflight(ctx, definitions, func(ctx context.Context, definition runtimeenv.Definition) (string, bool, error) {
		return m.preflightEnvironmentDefinition(ctx, definition, secrets.NewUserVisibleStore(m.secretStore))
	})
	return err
}

func (m *Manager) resolveWorkspaceSlotDefinition(ctx context.Context, definition runtimeenv.Definition, use secrets.WorkspaceSecretUse) (string, error) {
	operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
	if use.TaskID != "" {
		operation.use = use
	}
	ctx = m.secretContext(ctx, operation.workspaceID, operation.use)
	return m.resolveWorkspaceSlotValue(ctx, definition.WorkspaceSecretSlotID, definition.Key, use.ValidateOnly)
}

func (m *Manager) resolveWorkspaceSlotDefinitionForCapture(ctx context.Context, definition runtimeenv.Definition, use secrets.WorkspaceSecretUse) (string, workspaceSlotDelivery, error) {
	operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
	if use.TaskID != "" {
		operation.use = use
	}
	ctx = m.secretContext(ctx, operation.workspaceID, operation.use)
	delivery, err := m.resolveWorkspaceSlotDelivery(ctx, definition.WorkspaceSecretSlotID, definition.Key, use.ValidateOnly)
	return delivery.value, delivery, err
}

// ValidateWorkspaceSlotReference proves availability without releasing a value.
func (m *Manager) ValidateWorkspaceSlotReference(ctx context.Context, slot, workspaceID string) error {
	operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
	operation.use.ValidateOnly = true
	ctx = m.secretContext(ctx, workspaceID, operation.use)
	_, err := m.resolveWorkspaceSlotValue(ctx, slot, "workspace profile input", true)
	return err
}

func filterAutomationWorkspaceSlots(definitions []runtimeenv.Definition, selection *LaunchRequest, agent agents.Agent) []runtimeenv.Definition {
	if !hasWorkspaceSlotDefinitions(definitions) || agent == nil {
		return definitions
	}
	if selection.AgentAuthMode != authmode.Executor && selection.LLMProxy == nil {
		return definitions
	}
	result := make([]runtimeenv.Definition, 0, len(definitions))
	for _, definition := range definitions {
		selected := []runtimeenv.Definition{definition}
		if selection.LLMProxy != nil {
			selected = filterProxyProviderDefinitions(selected, proxyLaunchStripKeys(selection, agent))
		} else {
			selected = filterExecutorModeProviderDefinitions(selected, agent)
		}
		if definition.WorkspaceSecretSlotID == "" || len(selected) != 0 {
			result = append(result, definition)
		}
	}
	return result
}

func hasWorkspaceSlotDefinitions(definitions []runtimeenv.Definition) bool {
	for _, definition := range definitions {
		if definition.WorkspaceSecretSlotID != "" {
			return true
		}
	}
	return false
}

// preflightEnvironmentDefinition checks every selected reference without releasing
// an executable environment or adding task exposure records.
func (m *Manager) preflightEnvironmentDefinition(ctx context.Context, definition runtimeenv.Definition, store secrets.SecretStore) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	if definition.WorkspaceSecretSlotID != "" {
		_, err := m.resolveWorkspaceSlotValue(ctx, definition.WorkspaceSecretSlotID, definition.Key, true)
		return "", false, err
	}
	if secrets.IsOrgSecretID(definition.SecretID) {
		_, err := m.resolveOrgSecret(ctx, definition.SecretID, definition.Key, true)
		return "", false, err
	}
	if definition.WorkspaceID != "" && m.secretRuntimeResolver != nil {
		_, err := m.secretRuntimeResolver.ResolveWorkspaceValue(ctx, secrets.WorkspaceSecretUse{EnvKey: definition.Key, ValidateOnly: true}, definition.SecretID, definition.WorkspaceID)
		return "", false, err
	}
	if store == nil {
		return "", false, ErrAutomationCredentialStorage
	}
	if scoped, ok := store.(secrets.ScopedSecretStore); ok {
		if definition.WorkspaceID != "" {
			value, err := scoped.RevealForWorkspace(ctx, definition.SecretID, definition.WorkspaceID)
			return value, true, err
		}
		value, err := scoped.RevealGlobal(ctx, definition.SecretID)
		return value, true, err
	}
	if definition.WorkspaceID != "" {
		return "", false, ErrAutomationCredentialStorage
	}
	value, err := store.Reveal(ctx, definition.SecretID)
	return value, true, err
}

// effectiveExecutorProfileCredentialSelection uses the same authorized profile and agent
// declarations as native launch before selecting credential inputs.
func (m *Manager) effectiveExecutorProfileCredentialSelection(ctx context.Context, profile *models.ExecutorProfile, agent agents.Agent, agentEnv []models.ProfileEnvVar) (*LaunchRequest, error) {
	if profile == nil || profile.ExecutorID == "" || agent == nil {
		return &LaunchRequest{AgentAuthMode: authmode.Managed}, nil
	}
	reader, ok := m.executorProfileReader.(automationCredentialExecutorReader)
	if !ok {
		return nil, ErrAutomationCredentialStorage
	}
	executor, err := reader.GetExecutor(ctx, profile.ExecutorID)
	if err != nil {
		return nil, err
	}
	if executor == nil {
		return nil, ErrAutomationCredentialStorage
	}
	if !models.IsRemoteExecutorType(executor.Type) {
		return &LaunchRequest{AgentAuthMode: authmode.Managed}, nil
	}
	req := &LaunchRequest{ExecutorType: string(executor.Type), ExecutorProfileConfig: profile.Config, ExecutorProfileResolved: true, ExecutorProfileEnvVars: profile.EnvVars}
	if err := m.resolveAgentAuthMode(req, agent, &AgentProfileInfo{EnvVars: agentEnv}); err != nil {
		return nil, err
	}
	operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
	req.WorkspaceID = operation.workspaceID
	if err := m.resolveConfiguredLLMProxyIntent(req, agent); err != nil {
		return nil, err
	}
	return req, nil
}

func (m *Manager) filterSessionWorkspaceProfileInputs(ctx context.Context, sessionID string, profile *models.ExecutorProfile) (*models.ExecutorProfile, error) {
	definitions := executorProfileEnvironmentDefinitionsFromProfile(profile)
	if !hasWorkspaceSlotDefinitions(definitions) || profile.ExecutorID == "" {
		return profile, nil
	}
	session, err := m.executorProfileReader.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, ErrProfileSecretUnavailable
	}
	profileID := firstNonEmpty(session.ExecutionProfileID, session.AgentProfileID)
	info, agent, _, err := m.automationAgentCredentialDefinitions(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if info == nil || agent == nil {
		return nil, ErrProfileSecretUnavailable
	}
	selection, err := m.effectiveExecutorProfileCredentialSelection(ctx, profile, agent, info.EnvVars)
	if err != nil {
		return nil, err
	}
	filtered := *profile
	if selection.LLMProxy != nil {
		filtered.EnvVars = proxyProfileInfo(&AgentProfileInfo{EnvVars: profile.EnvVars}, agent).EnvVars
	} else if selection.AgentAuthMode == authmode.Executor {
		filtered.EnvVars = executorModeProfileInfo(&AgentProfileInfo{EnvVars: profile.EnvVars}, agent).EnvVars
	}
	if execution, ok := m.executionStore.GetBySessionID(sessionID); ok && execution.LLMProxy != nil {
		filtered.EnvVars = proxyProfileInfo(&AgentProfileInfo{EnvVars: filtered.EnvVars}, agent).EnvVars
	}
	return &filtered, nil
}
