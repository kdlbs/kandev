package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/remoteauth"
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

func (m *Manager) resolveWorkspaceSlotValue(ctx context.Context, slot, key string, validateOnly bool) (string, error) {
	if m.workspaceProfileSlotResolver == nil || m.secretRuntimeResolver == nil {
		return "", profileSecretError(key)
	}
	ctx, operation, err := m.workspaceSlotContext(ctx)
	if err != nil {
		return "", err
	}
	id, err := m.workspaceProfileSlotResolver(ctx, operation.workspaceID, slot)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "", err
		}
		return "", fmt.Errorf("%w: workspace credential unavailable", ErrProfileSecretUnavailable)
	}
	if id == "" {
		return "", profileSecretError(key)
	}
	use := operation.use
	use.EnvKey = key
	use.ValidateOnly = validateOnly
	value, err := m.secretRuntimeResolver.ResolveWorkspaceValue(ctx, use, id, operation.workspaceID)
	if err == nil && !validateOnly && (strings.TrimSpace(value) == "" || strings.Contains(value, "\x00")) {
		return "", profileSecretError(key)
	}
	return value, err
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

// ValidateWorkspaceSlotReference proves availability without releasing a value.
func (m *Manager) ValidateWorkspaceSlotReference(ctx context.Context, slot, workspaceID string) error {
	operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
	operation.use.ValidateOnly = true
	ctx = m.secretContext(ctx, workspaceID, operation.use)
	_, err := m.resolveWorkspaceSlotValue(ctx, slot, "workspace profile input", true)
	return err
}

func (m *Manager) filterAutomationWorkspaceSlots(ctx context.Context, definitions []runtimeenv.Definition, profile *models.ExecutorProfile, agent agents.Agent) ([]runtimeenv.Definition, error) {
	if !hasWorkspaceSlotDefinitions(definitions) || profile == nil || agent == nil {
		return definitions, nil
	}
	reader, ok := m.executorProfileReader.(automationCredentialExecutorReader)
	if !ok {
		return nil, ErrAutomationCredentialStorage
	}
	executor, err := reader.GetExecutor(ctx, profile.ExecutorID)
	if err != nil {
		return nil, err
	}
	if executor == nil || !models.IsRemoteExecutorType(executor.Type) {
		return definitions, nil
	}
	profileEnv := automationCredentialProfileEnvVars(definitions, runtimeenv.OriginAgentProfile)
	executorEnv := automationCredentialProfileEnvVars(definitions, runtimeenv.OriginExecutorProfile)
	mode, err := authmode.Resolve(authmode.Input{ExecutorType: string(executor.Type), Config: profile.Config, AgentDeclaresProviderEnv: remoteauth.DeclaresProviderEnv(agent, profileEnv) || remoteauth.DeclaresProviderEnv(agent, executorEnv)})
	if err != nil {
		return nil, err
	}
	if mode != authmode.Executor {
		return definitions, nil
	}
	result := make([]runtimeenv.Definition, 0, len(definitions))
	for _, definition := range definitions {
		if definition.WorkspaceSecretSlotID == "" || len(filterExecutorModeProviderDefinitions([]runtimeenv.Definition{definition}, agent)) != 0 {
			result = append(result, definition)
		}
	}
	return result, nil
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
