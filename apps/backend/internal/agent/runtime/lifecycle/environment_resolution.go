package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/agent/runtime/envmetrics"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

// TaskEnvironmentRepositoryReader supplies durable repository bindings when a
// backend restart reconstructs a workspace-only execution.
type TaskEnvironmentRepositoryReader interface {
	ListTaskRepositories(ctx context.Context, taskID string) ([]*models.TaskRepository, error)
	GetRepository(ctx context.Context, id string) (*models.Repository, error)
}

func (m *Manager) resolveStrictEnvironment(
	ctx context.Context,
	executionID string,
	req *LaunchRequest,
	agentConfig agents.Agent,
	profileInfo *AgentProfileInfo,
) (map[string]string, error) {
	ctx = m.launchSecretContext(ctx, req)
	definitions, err := m.strictEnvironmentDefinitions(ctx, executionID, req, agentConfig, profileInfo)
	if err != nil {
		return nil, err
	}

	use := secrets.WorkspaceSecretUse{
		TaskID:          req.TaskID,
		SessionID:       req.SessionID,
		AutomationRunID: automationRunIDForLaunch(req),
		ActorUserID:     launchActorUserID(ctx),
	}
	if err := m.preflightWorkspaceSlots(ctx, definitions); err != nil {
		return nil, err
	}
	// Direct secret revisions are read before any value is delivered: an update
	// that lands during resolution then reads as reset-needed instead of as
	// applied. Slot evidence is captured during delivery from the exact
	// authorized snapshot and finalized only after Resolve succeeds.
	capture := m.beginLaunchEnvironmentCapture(ctx, executionID, req, profileInfo, launchProviderPolicy(req, agentConfig))
	if capture != nil {
		defer capture.discard()
	}
	resolved, records, err := runtimeenv.Resolve(ctx, definitions, func(ctx context.Context, definition runtimeenv.Definition) (string, error) {
		if capture != nil && definition.WorkspaceSecretSlotID != "" {
			value, delivery, resolveErr := m.resolveWorkspaceSlotDefinitionForCapture(ctx, definition, use)
			if resolveErr == nil {
				capture.recordSlot(definition, delivery)
			}
			return value, resolveErr
		}
		return m.resolveEnvironmentDefinitionForUse(ctx, definition, use)
	})
	if err != nil {
		var secretErr *runtimeenv.SecretError
		if errors.As(err, &secretErr) && secretErr.Origin == runtimeenv.OriginAgentProfile && profileInfo != nil && profileInfo.ProfileName != "" {
			err = fmt.Errorf("agent profile %q: %w", profileInfo.ProfileName, err)
		}
		return nil, fmt.Errorf("resolve task environment: %w", err)
	}
	req.launchEnvironmentRecord = capture.finalize()
	recordWorkspaceSlotKeys(req, definitions)
	req.resolvedWorkspaceSlots = hasWorkspaceSlotDefinitions(definitions)
	m.logEnvironmentOverrides(req, records)
	stripCopilotAppGrantSelector(resolved)
	req.ManagedRuntimeInstallerEnvDigest = managedRuntimeInstallerEnvironmentDigest(definitions, resolved, req.Env)
	return resolved, nil
}

// strictEnvironmentDefinitions retains source identity through native selection
// so admission and delivery validate the same effective inputs.
func (m *Manager) strictEnvironmentDefinitions(ctx context.Context, executionID string, req *LaunchRequest, agentConfig agents.Agent, profileInfo *AgentProfileInfo) ([]runtimeenv.Definition, error) {
	definitions := append([]runtimeenv.Definition(nil), req.EnvironmentDefinitions...)
	requestEnv := envWithoutCopilotSelector(req.Env)
	if req.managedGoCachePath != "" {
		requestEnv = cloneStringMap(requestEnv)
		delete(requestEnv, "GOCACHE")
	}
	appendMapDefinitions(&definitions, requestEnv, runtimeenv.OriginManagedRuntime)
	appendAgentProfileDefinitions(&definitions, profileInfo)
	if req.LLMProxy == nil && models.IsRemoteExecutorType(models.ExecutorType(req.ExecutorType)) {
		selectedDefinitions, err := m.selectedProviderDefinitions(ctx, req, agentConfig)
		if err != nil {
			return nil, err
		}
		definitions = append(definitions, selectedDefinitions...)
	}

	appendStandardDefinitions(&definitions, executionID, req)
	appendAgentRuntimeDefaults(&definitions, agentConfig)
	if req.AgentAuthMode != authmode.Executor && req.LLMProxy == nil {
		appendRequiredCredentialDefinitions(ctx, &definitions, m.credsMgr, agentConfig)
	}
	providerPolicy := launchProviderPolicy(req, agentConfig)
	definitions = runtimeenv.SelectSources(definitions, providerPolicy).Definitions
	credentialDefinitions, credentialErr := m.applyAutomationRunCredentialBindings(ctx, req, definitions)
	if credentialErr != nil {
		return nil, fmt.Errorf("resolve automation credential choice: %w", credentialErr)
	}
	definitions = credentialDefinitions
	definitions = filterCopilotSelectorDefinitions(definitions)
	if req.LLMProxy != nil {
		// Automation overlays are added after the first filter and must not
		// reintroduce a provider credential into a proxy launch.
		definitions = runtimeenv.SelectSources(definitions, providerPolicy).Definitions
	}
	if req.managedGoCachePath != "" {
		definitions = append(definitions, runtimeenv.Definition{
			Key: "GOCACHE", Literal: req.managedGoCachePath, Origin: runtimeenv.OriginManagedRuntime,
		})
	}

	return definitions, nil
}

// managedRuntimeInstallerEnvironmentDigest fingerprints only the authorized
// installer environment. Generated Kandev runtime values (task, session,
// instance, transport) never enter the identity, so compatible launches share
// an installation without merging different profile or credential inputs.
func managedRuntimeInstallerEnvironmentDigest(
	definitions []runtimeenv.Definition,
	resolved map[string]string,
	requestEnv map[string]string,
) string {
	values := make(map[string]string)
	for _, definition := range definitions {
		if definition.Origin == runtimeenv.OriginManagedRuntime {
			continue
		}
		if value, ok := resolved[definition.Key]; ok {
			values[definition.Key] = value
		}
	}
	for key, value := range requestEnv {
		if managedruntime.InstallerEnvironmentKeyIsGenerated(key) {
			continue
		}
		if _, exists := values[key]; !exists {
			values[key] = value
		}
	}
	return managedruntime.InstallerEnvironmentDigest(values)
}

// logEnvironmentOverrides emits the AC-23 structured log and the AC-24
// envmetrics counter for every OverrideRecord a successful Resolve produced.
// It runs only on Resolve's success path: all-or-nothing governs Resolve's
// own error paths, not a later launch failure, so a failure downstream of a
// successful resolve must not roll these back (F32).
func (m *Manager) logEnvironmentOverrides(req *LaunchRequest, records []runtimeenv.OverrideRecord) {
	for _, record := range records {
		losingOrigins := make([]string, 0, len(record.LosingOrigins))
		losingTiers := make([]int, 0, len(record.LosingOrigins))
		for _, losing := range record.LosingOrigins {
			losingOrigins = append(losingOrigins, losing.Origin)
			losingTiers = append(losingTiers, int(losing.Tier))
			envmetrics.RecordOverrideApplied(
				runtimeenv.JoinOriginLabels(record.WinningOrigins),
				runtimeenv.NormalizeOriginLabel(losing.Origin),
			)
		}
		m.logger.Info("environment override applied",
			zap.String("env_key", record.Key),
			zap.Strings("winning_origins", record.WinningOrigins),
			zap.Int("winning_tier", int(record.WinningTier)),
			zap.Strings("losing_origins", losingOrigins),
			zap.Ints("losing_tiers", losingTiers),
			zap.String("task_id", req.TaskID),
			zap.String("session_id", req.SessionID),
		)
	}
}

func appendAgentProfileDefinitions(definitions *[]runtimeenv.Definition, profileInfo *AgentProfileInfo) {
	if profileInfo == nil {
		return
	}
	appendProfileDefinitions(definitions, profileInfo.EnvVars, runtimeenv.OriginAgentProfile)
	if profileInfo.Model != "" {
		*definitions = append(*definitions, runtimeenv.Definition{
			Key: "AGENT_MODEL", Literal: profileInfo.Model, Origin: runtimeenv.OriginManagedRuntime,
		})
	}
	if profileInfo.AutoApprove {
		*definitions = append(*definitions, runtimeenv.Definition{
			Key: "AGENTCTL_AUTO_APPROVE_PERMISSIONS", Literal: "true", Origin: runtimeenv.OriginManagedRuntime,
		})
	}
}

func appendAgentRuntimeDefaults(definitions *[]runtimeenv.Definition, agentConfig agents.Agent) {
	if agentConfig == nil {
		return
	}
	rt := agentConfig.Runtime()
	if rt == nil {
		return
	}
	for key, value := range rt.Env {
		if hasEnvironmentDefinition(*definitions, key) {
			continue
		}
		*definitions = append(*definitions, runtimeenv.Definition{
			Key: key, Literal: value, Origin: runtimeenv.OriginManagedAgentDefaults,
		})
	}
}

func appendRequiredCredentialDefinitions(
	ctx context.Context,
	definitions *[]runtimeenv.Definition,
	credsMgr CredentialsManager,
	agentConfig agents.Agent,
) {
	if credsMgr == nil || agentConfig == nil {
		return
	}
	rt := agentConfig.Runtime()
	if rt == nil {
		return
	}
	for _, key := range rt.RequiredEnv {
		value, err := credsMgr.GetCredentialValue(ctx, key)
		if err != nil || value == "" {
			continue
		}
		*definitions = append(*definitions, runtimeenv.Definition{
			Key: key, Literal: value, Origin: runtimeenv.OriginManagedCredentials,
		})
	}
}

func appendMapDefinitions(definitions *[]runtimeenv.Definition, values map[string]string, origin string) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		*definitions = append(*definitions, runtimeenv.Definition{Key: key, Literal: values[key], Origin: origin})
	}
}

func appendProfileDefinitions(definitions *[]runtimeenv.Definition, values []models.ProfileEnvVar, origin string) {
	for _, value := range values {
		if strings.TrimSpace(value.Key) == "" {
			continue
		}
		definition := runtimeenv.Definition{Key: value.Key, Literal: value.Value, SecretID: value.SecretID, WorkspaceSecretSlotID: value.WorkspaceSecretSlotID, Origin: origin}
		if !definition.IsSecret() && definition.Literal == "" {
			continue
		}
		*definitions = append(*definitions, definition)
	}
}

func appendStandardDefinitions(definitions *[]runtimeenv.Definition, executionID string, req *LaunchRequest) {
	values := map[string]string{
		"KANDEV_INSTANCE_ID":          executionID,
		"KANDEV_TASK_ID":              req.TaskID,
		"KANDEV_SESSION_ID":           req.SessionID,
		"KANDEV_AGENT_PROFILE_ID":     req.AgentProfileID,
		"KANDEV_EXECUTION_PROFILE_ID": executionProfileID(req),
		envKeyTaskArtifactsDir:        taskArtifactsDir(req.ExecutorType, req.WorkspacePath),
	}
	for key, value := range values {
		if value == "" {
			continue
		}
		*definitions = append(*definitions, runtimeenv.Definition{Key: key, Literal: value, Origin: runtimeenv.OriginManagedRuntime})
	}
}

func hasEnvironmentDefinition(definitions []runtimeenv.Definition, key string) bool {
	for _, definition := range definitions {
		if definition.Key == key {
			return true
		}
	}
	return false
}

func approvedSecretEnvironmentKeys(definitions []runtimeenv.Definition) []string {
	keys := make(map[string]struct{})
	for _, definition := range definitions {
		if definition.WorkspaceID != "" && strings.TrimSpace(definition.Key) != "" {
			keys[definition.Key] = struct{}{}
		}
	}
	approved := make([]string, 0, len(keys))
	for key := range keys {
		approved = append(approved, key)
	}
	sort.Strings(approved)
	return approved
}

func (m *Manager) resolveEnvironmentDefinition(ctx context.Context, definition runtimeenv.Definition) (string, error) {
	return m.resolveEnvironmentDefinitionForUse(ctx, definition, secrets.WorkspaceSecretUse{})
}

func (m *Manager) resolveEnvironmentDefinitionForUse(
	ctx context.Context,
	definition runtimeenv.Definition,
	use secrets.WorkspaceSecretUse,
) (string, error) {
	if definition.WorkspaceSecretSlotID != "" {
		return m.resolveWorkspaceSlotDefinition(ctx, definition, use)
	}
	if definition.SecretID == "" {
		return definition.Literal, nil
	}
	var (
		value string
		err   error
	)
	switch {
	case secrets.IsOrgSecretID(definition.SecretID):
		operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
		if definition.WorkspaceID != "" {
			operation.workspaceID = definition.WorkspaceID
		}
		if use.AutomationRunID == "" {
			use.AutomationRunID = operation.use.AutomationRunID
		}
		ctx = m.secretContext(ctx, operation.workspaceID, use)
		value, err = m.resolveOrgSecret(ctx, definition.SecretID, definition.Key, use.ValidateOnly)
	case definition.WorkspaceID != "" && m.secretRuntimeResolver != nil:
		use.EnvKey = definition.Key
		value, err = m.secretRuntimeResolver.ResolveWorkspaceValue(ctx, use, definition.SecretID, definition.WorkspaceID)
	case m.secretStore == nil:
		return "", errors.New("secret store unavailable")
	case definition.WorkspaceID != "":
		scoped, ok := m.secretStore.(secrets.ScopedSecretStore)
		if !ok {
			return "", errors.New("workspace-scoped secret storage is unavailable")
		}
		value, err = scoped.RevealForWorkspace(ctx, definition.SecretID, definition.WorkspaceID)
	default:
		value, err = revealGlobalSecret(ctx, m.secretStore, definition.SecretID)
	}
	if err != nil {
		if definition.Origin == runtimeenv.OriginManagedCredentials {
			return "", fmt.Errorf("%w: %w", ErrSelectedAuthUnavailable, err)
		}
		return "", err
	}
	if strings.TrimSpace(value) == "" || strings.Contains(value, "\x00") {
		if definition.Origin == runtimeenv.OriginManagedCredentials {
			return "", fmt.Errorf("%w: secret value is empty or invalid", ErrSelectedAuthUnavailable)
		}
		return "", errors.New("secret value is empty or invalid")
	}
	return value, nil
}

// launchActorUserID returns the authenticated account that initiated this
// launch. A synthetic identity (authentication disabled) or a background
// caller with no identity yields an empty value; Shared-secret eligibility is
// then resolved by the secrets service without inventing an account.
func launchActorUserID(ctx context.Context) string {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic {
		return ""
	}
	return identity.UserID
}

// launchActorIdentity captures the exact authenticated actor admitted for a
// launch. Synthetic identity is the auth-disabled single-user fallback; a
// background caller without identity stays empty and cannot consume a grant.
func launchActorIdentity(ctx context.Context) (string, bool) {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.UserID == "" {
		return "", false
	}
	return identity.UserID, identity.Synthetic
}

// automationRunIDForLaunch returns the automation run that caused this launch,
// when the launch metadata identifies one.
func automationRunIDForLaunch(req *LaunchRequest) string {
	if req == nil {
		return ""
	}
	if runID, ok := req.Metadata["automation_run_id"].(string); ok && runID != "" {
		return runID
	}
	if req.CausingRunID != "" {
		return req.CausingRunID
	}
	if req.Owner.Kind == ExecutionOwnerRun {
		return req.Owner.RunID
	}
	return ""
}

func (m *Manager) repositoryEnvironmentDefinitions(ctx context.Context, taskID, workspaceID string) ([]runtimeenv.Definition, error) {
	return m.repositoryEnvironmentDefinitionsWithDraft(ctx, taskID, workspaceID, nil)
}

// repositoryEnvironmentDefinitionsWithDraft collects repository binding
// definitions, replacing the drafted repository's stored bindings when draft
// is non-nil. A draft for a repository the task does not attach is an error.
func (m *Manager) repositoryEnvironmentDefinitionsWithDraft(ctx context.Context, taskID, workspaceID string, draft *RepositoryBindingDraft) ([]runtimeenv.Definition, error) {
	reader, ok := m.executorProfileReader.(TaskEnvironmentRepositoryReader)
	if !ok || taskID == "" {
		return nil, nil
	}
	if strings.TrimSpace(workspaceID) == "" {
		return nil, errors.New("workspace id is required to resolve repository environment")
	}
	taskRepositories, err := reader.ListTaskRepositories(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("list task repositories: %w", err)
	}
	definitions := make([]runtimeenv.Definition, 0)
	draftApplied := false
	for _, taskRepository := range taskRepositories {
		if taskRepository == nil || taskRepository.RepositoryID == "" {
			continue
		}
		repository, err := loadTaskEnvironmentRepository(ctx, reader, taskRepository.RepositoryID, workspaceID)
		if err != nil {
			return nil, err
		}
		bindings := repository.SecretBindings
		if draft != nil && draft.RepositoryID == repository.ID {
			bindings = draft.Bindings
			draftApplied = true
		}
		repositoryDefinitions, err := repositoryBindingDefinitions(repository, bindings, workspaceID)
		if err != nil {
			return nil, err
		}
		definitions = append(definitions, repositoryDefinitions...)
	}
	if draft != nil && !draftApplied {
		return nil, errors.New("draft repository is not attached to the task")
	}
	return definitions, nil
}

func loadTaskEnvironmentRepository(ctx context.Context, reader TaskEnvironmentRepositoryReader, repositoryID, workspaceID string) (*models.Repository, error) {
	repository, err := reader.GetRepository(ctx, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("load repository %s: %w", repositoryID, err)
	}
	if repository == nil {
		return nil, fmt.Errorf("repository %s is unavailable", repositoryID)
	}
	if repository.WorkspaceID != workspaceID {
		return nil, errors.New("repository environment belongs to a different workspace")
	}
	return repository, nil
}

func repositoryBindingDefinitions(repository *models.Repository, bindings []models.RepositorySecretBinding, workspaceID string) ([]runtimeenv.Definition, error) {
	origin := runtimeenv.RepositoryOrigin(repository.Name)
	definitions := make([]runtimeenv.Definition, 0, len(bindings))
	for _, binding := range bindings {
		if strings.TrimSpace(binding.Key) == "" || strings.TrimSpace(binding.SecretID) == "" {
			return nil, fmt.Errorf("repository %s has an invalid secret binding", repository.ID)
		}
		definitions = append(definitions, runtimeenv.Definition{
			Key: binding.Key, SecretID: binding.SecretID, Origin: origin, WorkspaceID: workspaceID,
			RepositoryID: repository.ID, BindingUpdatedAt: binding.UpdatedAt,
		})
	}
	return definitions, nil
}

func (m *Manager) executorProfileEnvironmentDefinitions(ctx context.Context, profileID string) ([]runtimeenv.Definition, error) {
	if m.executorProfileReader == nil || profileID == "" {
		return nil, nil
	}
	profile, err := m.executorProfileReader.GetExecutorProfile(ctx, profileID)
	if err != nil {
		return nil, fmt.Errorf("load executor profile: %w", err)
	}
	return executorProfileEnvironmentDefinitionsFromProfile(profile), nil
}

func executorProfileEnvironmentDefinitionsFromProfile(profile *models.ExecutorProfile) []runtimeenv.Definition {
	if profile == nil {
		return nil
	}
	definitions := make([]runtimeenv.Definition, 0, len(profile.EnvVars))
	appendProfileDefinitions(&definitions, profile.EnvVars, runtimeenv.OriginExecutorProfile)
	return definitions
}
