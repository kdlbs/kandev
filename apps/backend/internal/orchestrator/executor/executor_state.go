package executor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

// AgentStartupGracePeriod keeps a newly claimed launch from being mistaken
// for a stale runtime while its process is starting.
const AgentStartupGracePeriod = 30 * time.Second

// GetExecutionBySession returns the execution state for a specific session.
// "Has been launched" is determined by whether an executors_running row exists
// (the lifecycle manager creates it in lockstep with executionStore.Add); the
// removed task_sessions.agent_execution_id column was a denormalized copy that
// drifted from the in-memory store and produced the divergence bug.
func (e *Executor) GetExecutionBySession(sessionID string) (*TaskExecution, bool) {
	ctx := context.Background()

	// Load from database
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, false
	}
	hasRunning, hasErr := e.repo.HasExecutorRunningRow(ctx, sessionID)
	if hasErr != nil || !hasRunning {
		return nil, false
	}

	// Verify the agent is actually running
	if !e.agentManager.IsAgentRunningForSession(ctx, sessionID) {
		if (session.State == models.TaskSessionStateStarting || session.State == models.TaskSessionStateRunning) &&
			time.Since(session.UpdatedAt) < AgentStartupGracePeriod {
			running, runningErr := e.repo.GetExecutorRunningBySessionID(ctx, sessionID)
			if runningErr != nil && !errors.Is(runningErr, models.ErrExecutorRunningNotFound) {
				return FromTaskSession(session), true
			}
			if runningErr == nil && running != nil &&
				running.Status != models.ExecutorRunningStatusStopped &&
				running.Status != models.ExecutorRunningStatusFailed &&
				running.Status != models.ExecutorRunningStatusComplete &&
				running.Status != models.ExecutorRunningStatusPrepared {
				return FromTaskSession(session), true
			}
		}
		return nil, false
	}

	return FromTaskSession(session), true
}

// ListExecutions returns all active executions
func (e *Executor) ListExecutions() []*TaskExecution {
	ctx := context.Background()
	sessions, err := e.repo.ListActiveTaskSessions(ctx)
	if err != nil {
		return nil
	}

	result := make([]*TaskExecution, 0, len(sessions))
	for _, session := range sessions {
		result = append(result, FromTaskSession(session))
	}
	return result
}

// ActiveCount returns the number of active executions
func (e *Executor) ActiveCount() int {
	ctx := context.Background()
	sessions, err := e.repo.ListActiveTaskSessions(ctx)
	if err != nil {
		return 0
	}
	return len(sessions)
}

// MarkCompletedBySession marks an execution as completed by session ID
func (e *Executor) MarkCompletedBySession(ctx context.Context, sessionID string, state v1.TaskSessionState) {
	e.logger.Info("execution completed",
		zap.String("session_id", sessionID),
		zap.String("state", string(state)))

	// Update database
	dbState := models.TaskSessionState(state)
	if err := e.repo.UpdateTaskSessionState(ctx, sessionID, dbState, ""); err != nil {
		e.logger.Error("failed to update agent session status in database",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	// This write reaches the repository directly rather than through
	// onSessionStateChange, so it releases the session-ceiling reservation
	// itself (AC-51a).
	if e.onCeilingReservationRelease != nil {
		e.onCeilingReservationRelease(sessionID)
	}
}

func (e *Executor) defaultExecutorID(ctx context.Context, workspaceID string) (string, error) {
	if workspaceID == "" {
		return "", nil
	}
	workspace, err := e.repo.GetWorkspace(ctx, workspaceID)
	if err != nil {
		return "", err
	}
	if workspace == nil || workspace.DefaultExecutorID == nil {
		return "", nil
	}
	return strings.TrimSpace(*workspace.DefaultExecutorID), nil
}

// executorConfig holds resolved executor configuration.
type executorConfig struct {
	ExecutorID string
	// ProfileID is the concrete executor profile selected for this launch.
	ProfileID         string
	ExecutorType      string
	ImplicitSelection bool
	ExecutorCfg       map[string]string // The executor record's Config map (docker_host, etc.)
	Metadata          map[string]interface{}
	SetupScript       string                 // Setup script from profile
	CleanupScript     string                 // Cleanup script from profile (terminal teardown)
	ProfileEnvVars    []models.ProfileEnvVar // Source definitions resolved at launch checkpoint.
	// ProfileConfig is the authorized executor profile config. Agent auth mode
	// is resolved from it at the final launch boundary.
	ProfileConfig map[string]string
	// ProfileResolved reports that an authorized executor profile supplied the
	// auth inputs. An empty config from a resolved profile is authoritative and
	// must not fall back to recovery evidence.
	ProfileResolved bool
	// AgentAuthMode is the provisional auth mode resolved from executor type
	// and stored profile config before agent-specific declarations are known.
	AgentAuthMode authmode.Mode
	// AgentAuthModeExplicit reports an explicit config.auth_mode selection.
	AgentAuthModeExplicit bool
	Resumable             bool   // Whether the executor supports session resume
	RuntimeName           string // Runtime name from the executor type (e.g. "local_pc")
	// ResolutionErr records a failed concrete executor/profile lookup. The
	// resulting config must never be treated as an unspecified selection.
	ResolutionErr error
}

// resolveExecutorConfig resolves executor configuration from an executor ID.
// If executorID is empty, it falls back to the workspace default.
// Returns the resolved config with executor ID, type, and metadata.
func (e *Executor) resolveExecutorConfig(ctx context.Context, executorID, workspaceID string, existingMetadata map[string]interface{}) executorConfig {
	metadata := existingMetadata
	if metadata == nil {
		metadata = make(map[string]interface{})
	}

	// Authoritative keys belong to the profile, so clear any task-supplied
	// value up front; applyProfile re-applies the profile's own value below.
	// Doing it here rather than only inside applyProfile is what makes the
	// guarantee hold for launches that attach no profile, carry a stale
	// profile ID, or hit a profile lookup error — task metadata is
	// caller-writable through POST/PATCH /api/v1/tasks and task.create /
	// task.update, none of which filter keys.
	clearAuthoritativeMetadataKeys(metadata)
	// Agent auth mode is server-owned. A task or session cannot select it.
	delete(metadata, lifecycle.MetadataKeyAgentAuthMode)
	delete(metadata, lifecycle.MetadataKeyAgentAuthModeExplicit)

	resolved := executorID
	profileFound := false
	var defaultExecutorErr error
	if resolved == "" {
		// The selected profile's parent executor is the strongest available
		// selection. Resolve it before the workspace default so a missing or
		// deleted default cannot turn a profile-only launch into an unresolved
		// selection.
		cfg, handled, found, err := e.profileParentExecutorConfig(ctx, metadata)
		profileFound = found
		if handled {
			cfg.ResolutionErr = err
			if cfg.AgentAuthMode == "" {
				cfg.AgentAuthMode = defaultAgentAuthModeWithMetadata(cfg.ExecutorType, metadata)
			}
			return cfg
		}
		resolved, defaultExecutorErr = e.defaultExecutorID(ctx, workspaceID)
	}

	// When no executor ID is resolved, check if the metadata carries an
	// executor profile. The profile references a specific executor, so we
	// can derive the full config from it (critical for review-watch tasks
	// where the executor comes solely from the profile).
	if resolved == "" {
		profileID, _ := metadata["executor_profile_id"].(string)
		if profileID == "" {
			cfg := executorConfig{Metadata: metadata}
			if defaultExecutorErr == nil && !metadataHasExecutorSelection(metadata) {
				cfg.ImplicitSelection = true
			}
			cfg.AgentAuthMode = defaultAgentAuthModeWithMetadata(cfg.ExecutorType, metadata)
			return cfg
		}
		if !profileFound {
			// A concrete profile that no longer exists cannot become the
			// unspecified standalone selection. An existing default executor is
			// handled above; reaching this branch means nothing else selected one.
			return executorConfig{
				Metadata:      metadata,
				ResolutionErr: fmt.Errorf("executor profile %q was not found", profileID),
			}
		}
		cfg := executorConfig{Metadata: metadata}
		if err := e.applyProfile(ctx, profileID, &cfg, metadata); err != nil {
			cfg.ResolutionErr = err
		}
		if cfg.AgentAuthMode == "" {
			cfg.AgentAuthMode = defaultAgentAuthModeWithMetadata(cfg.ExecutorType, metadata)
		}
		return cfg
	}

	metadata["executor_id"] = resolved

	executor, err := e.repo.GetExecutor(ctx, resolved)
	if err != nil || executor == nil {
		if legacyType, ok := legacyStandaloneExecutorType(resolved); ok {
			// Legacy task and Office preferences may carry a standalone type
			// alias in the executor-ID field. The mapped runtime is known and
			// needs no saved executor row.
			return executorConfig{
				ExecutorType:  string(legacyType),
				Metadata:      metadata,
				RuntimeName:   string(legacyType),
				AgentAuthMode: defaultAgentAuthMode(string(legacyType)),
			}
		}
		return executorConfig{
			ExecutorID:    resolved,
			Metadata:      metadata,
			ResolutionErr: fmt.Errorf("executor %q was not found", resolved),
		}
	}

	cfg := executorConfig{
		ExecutorID:   resolved,
		ExecutorType: string(executor.Type),
		ExecutorCfg:  executor.Config,
		Metadata:     metadata,
		Resumable:    executor.Resumable,
		RuntimeName:  string(executor.Type),
	}

	// Load profile by ID if specified in metadata, otherwise skip
	profileID, _ := metadata["executor_profile_id"].(string)
	if profileID != "" {
		if err := e.applyProfile(ctx, profileID, &cfg, metadata); err != nil {
			cfg.ResolutionErr = err
		}
	}
	if cfg.AgentAuthMode == "" {
		cfg.AgentAuthMode = defaultAgentAuthModeWithMetadata(cfg.ExecutorType, metadata)
	}

	return cfg
}

// legacyStandaloneExecutorType recognizes standalone type aliases used as
// executor IDs by legacy task and Office preferences. Only the unmapped
// standalone aliases are accepted; arbitrary or container runtime IDs still
// require a concrete executor row.
func legacyStandaloneExecutorType(id string) (models.ExecutorType, bool) {
	switch models.ExecutorType(strings.TrimSpace(id)) {
	case models.ExecutorTypeLocal, models.ExecutorType("local_pc"),
		models.ExecutorTypeWorktree, models.ExecutorTypeMockRemote:
		return models.ExecutorType(strings.TrimSpace(id)), true
	default:
		return "", false
	}
}

// profileParentExecutorConfig resolves the executor a selected profile belongs
// to. handled=false means the metadata has no resolvable profile parent and
// the caller must continue with the workspace default; found reports whether
// the profile row exists at all so a deleted profile cannot silently become an
// unspecified selection.
func (e *Executor) profileParentExecutorConfig(
	ctx context.Context,
	metadata map[string]interface{},
) (executorConfig, bool, bool, error) {
	profileID, _ := metadata["executor_profile_id"].(string)
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return executorConfig{}, false, false, nil
	}
	profile, err := e.repo.GetExecutorProfile(ctx, profileID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrExecutorProfileNotFound) {
			return executorConfig{}, false, false, nil
		}
		return executorConfig{Metadata: metadata}, true, true,
			fmt.Errorf("executor profile %q could not be loaded", profileID)
	}
	if profile == nil {
		return executorConfig{}, false, false, nil
	}
	if strings.TrimSpace(profile.ExecutorID) == "" {
		return executorConfig{}, false, true, nil
	}
	executor, err := e.repo.GetExecutor(ctx, profile.ExecutorID)
	if err != nil || executor == nil {
		return executorConfig{Metadata: metadata}, true, true,
			fmt.Errorf("executor profile %q parent executor %q could not be loaded", profileID, profile.ExecutorID)
	}
	cfg := executorConfig{
		ExecutorID:   profile.ExecutorID,
		ExecutorType: string(executor.Type),
		ExecutorCfg:  executor.Config,
		Metadata:     metadata,
		Resumable:    executor.Resumable,
		RuntimeName:  string(executor.Type),
	}
	if err := e.applyProfile(ctx, profileID, &cfg, metadata); err != nil {
		return cfg, true, true, err
	}
	return cfg, true, true, nil
}

func metadataHasExecutorSelection(metadata map[string]interface{}) bool {
	for _, key := range []string{"executor_id", "executor_profile_id"} {
		value, ok := metadata[key]
		if !ok || value == nil {
			continue
		}
		if text, ok := value.(string); ok {
			if strings.TrimSpace(text) != "" {
				return true
			}
			continue
		}
		return true
	}
	return false
}

// applyProfile loads an executor profile and applies its settings to the config.
func (e *Executor) applyProfile(ctx context.Context, profileID string, cfg *executorConfig, metadata map[string]interface{}) error {
	profile, err := e.repo.GetExecutorProfile(ctx, profileID)
	if err != nil {
		e.logger.Warn("failed to load executor profile",
			zap.String("profile_id", profileID),
			zap.Error(err))
		if errors.Is(err, repoerrors.ErrExecutorProfileNotFound) {
			// A deleted profile is legacy selection metadata. When an executor
			// row is still resolved, its required runtime remains authoritative;
			// an unresolved executor is refused separately.
			return nil
		}
		return fmt.Errorf("executor profile %q could not be loaded", profileID)
	}
	if profile == nil {
		return nil
	}

	// The profile is tied to a specific executor. If it differs from the
	// currently resolved executor (e.g. the workspace default), override the
	// config so the correct executor type is used. This is critical for
	// worktree executors selected via review watches or executor profiles.
	if profile.ExecutorID != "" && profile.ExecutorID != cfg.ExecutorID {
		exec, execErr := e.repo.GetExecutor(ctx, profile.ExecutorID)
		if execErr != nil {
			return fmt.Errorf("executor profile %q parent executor %q could not be loaded", profileID, profile.ExecutorID)
		}
		if exec == nil {
			return fmt.Errorf("executor profile %q parent executor %q was not found", profileID, profile.ExecutorID)
		}
		cfg.ExecutorID = profile.ExecutorID
		cfg.ExecutorType = string(exec.Type)
		cfg.ExecutorCfg = exec.Config
		cfg.Resumable = exec.Resumable
		cfg.RuntimeName = string(exec.Type)
		metadata["executor_id"] = profile.ExecutorID
	}

	cfg.ProfileID = profile.ID
	cfg.SetupScript = profile.PrepareScript
	cfg.CleanupScript = profile.CleanupScript
	cfg.ProfileEnvVars = append([]models.ProfileEnvVar(nil), profile.EnvVars...)
	// Persist secret store IDs in metadata so runtimes can resolve tokens after restart
	// (e.g., SpritesExecutor needs SPRITES_API_TOKEN to poll remote status).
	for _, ev := range profile.EnvVars {
		key := "env_secret_id_" + ev.Key
		if ev.SecretID != "" && !lifecycle.IsRuntimeSecretMetadataKey(key) {
			metadata[key] = ev.SecretID
		}
	}
	if profile.CleanupScript != "" {
		metadata[lifecycle.MetadataKeyCleanupScript] = profile.CleanupScript
	}
	if policyJSON := strings.TrimSpace(profile.McpPolicy); policyJSON != "" {
		metadata["executor_mcp_policy"] = policyJSON
	}
	applyProfileConfigToMetadata(cfg.ExecutorType, profile.Config, metadata)
	cfg.ProfileConfig = cloneStringMap(profile.Config)
	cfg.ProfileResolved = true
	if !models.IsRemoteExecutorType(models.ExecutorType(cfg.ExecutorType)) {
		return nil
	}
	mode, explicit, err := authmode.ResolveDetails(authmode.Input{
		ExecutorType: cfg.ExecutorType,
		Config:       profile.Config,
	})
	if err != nil {
		return fmt.Errorf("executor profile %q has an invalid agent authentication mode: %w", profileID, err)
	}
	cfg.AgentAuthMode = mode
	cfg.AgentAuthModeExplicit = explicit
	return nil
}

// Profile.Config / metadata keys shared with executor_credentials.go.
// Hoisted to constants so the table below doesn't duplicate string
// literals that exist elsewhere in the package.
const (
	profileKeyRemoteCredentials  = "remote_credentials"
	profileKeyRemoteAuthSecrets  = "remote_auth_secrets"
	profileKeyAgentConfigBundles = "agent_config_bundles"
)

// profileConfigPassthroughKeys are profile.Config keys copied verbatim
// into launch metadata under the same key when non-empty. An empty
// profile value leaves any task-supplied value in place.
var profileConfigPassthroughKeys = []string{
	"sprites_network_policy_rules",
	profileKeyRemoteCredentials,
	profileKeyRemoteAuthSecrets,
	profileKeyAgentConfigBundles,
	"remote_auth_target_home",
	"git_user_name",
	"git_user_email",
}

// profileConfigRenameKeys maps a profile.Config key to a different
// metadata key when the names diverge. Same non-empty semantics as
// profileConfigPassthroughKeys.
var profileConfigRenameKeys = map[string]string{
	"image_tag": "image_tag_override",
}

// profileConfigAuthoritativeKeys are profile.Config keys whose value is
// the source of truth for launch metadata — they overwrite any
// task-supplied value, including with an empty string. The reader-side
// helpers (e.g. SSHExecutor.workdirRoot, sshShellFromMetadata) handle
// the empty fall-through to a default. Without this, a task that
// supplies ssh_workdir_root or ssh_shell in its Metadata wins when the
// profile has no value set — that's a redirect vector (workdir target,
// login shell that runs every remote command).
var profileConfigAuthoritativeKeys = []string{
	lifecycle.MetadataKeySSHWorkdirRoot,
	lifecycle.MetadataKeySSHShell,
	// Reclaiming the remote task directory is destructive and irreversible.
	// A task that could supply ssh_reclaim_task_dir in its own metadata
	// would be arming a deletion on a host its profile never opted in, so
	// the profile value wins unconditionally — including when it is empty,
	// which the reader treats as disabled.
	lifecycle.MetadataKeySSHReclaimTaskDir,
	lifecycle.MetadataKeyAllowUserNamespaces,
	// The offline budget bounds how long an agent runs unattended; a task
	// must not lengthen what its profile set.
	lifecycle.MetadataKeyOfflineBudgetMinutes,
	// Network placement is a containment boundary. A task that could supply
	// its own value would leave an internal network its profile confined it
	// to, or join a LAN segment the profile never granted.
	lifecycle.MetadataKeyDockerNetwork,
	lifecycle.MetadataKeyDockerNetworkGwPriority,
	lifecycle.MetadataKeyDockerAdditionalNetworks,
	lifecycle.MetadataKeyDockerMemoryLimit,
	lifecycle.MetadataKeyDockerTmpSize,
	lifecycle.MetadataKeyDockerLogMaxSize,
	lifecycle.MetadataKeyDockerLogMaxFiles,
	// Sprite size and idle behavior set the provider bill, so a task must not
	// exceed what its profile chose.
	lifecycle.MetadataKeySpritesVersion,
	lifecycle.MetadataKeySpritesMaxCPUs,
	lifecycle.MetadataKeySpritesMaxRAMGb,
	lifecycle.MetadataKeySpritesMaxDiskGb,
	lifecycle.MetadataKeySpritesAutoIdle,
	lifecycle.MetadataKeySpritesIdleTimeoutMs,
}

// clearAuthoritativeMetadataKeys blanks every profile-owned key in the
// launch metadata. The reader-side helpers treat an empty value exactly
// as an absent one, so this is the "no profile said otherwise" state.
func clearAuthoritativeMetadataKeys(metadata map[string]interface{}) {
	for _, k := range profileConfigAuthoritativeKeys {
		metadata[k] = ""
	}
}

var kubernetesProfileConfigAuthoritativeKeys = []string{
	lifecycle.MetadataKeyKubernetesProfilePlatform,
	lifecycle.MetadataKeyKubernetesProfileMainContainer,
	lifecycle.MetadataKeyKubernetesPodTemplateYAML,
	lifecycle.MetadataKeyKubernetesWorkspaceMode,
	lifecycle.MetadataKeyKubernetesWorkspaceSize,
	lifecycle.MetadataKeyKubernetesWorkspaceStorageClass,
	lifecycle.MetadataKeyKubernetesWorkspaceAccessModes,
	lifecycle.MetadataKeyKubernetesWorkspaceClaimName,
}

// applyProfileConfigToMetadata projects profile.Config keys into the
// launch metadata. Pulled out so the policy (passthrough vs rename vs
// authoritative) is declarative and testable in isolation.
func applyProfileConfigToMetadata(executorType string, profileConfig map[string]string, metadata map[string]interface{}) {
	for _, k := range profileConfigPassthroughKeys {
		if v := profileConfig[k]; v != "" {
			metadata[k] = v
		}
	}
	for src, dst := range profileConfigRenameKeys {
		if v := profileConfig[src]; v != "" {
			metadata[dst] = v
		}
	}
	for _, k := range profileConfigAuthoritativeKeys {
		// Unconditional set: an empty profile value overwrites any
		// task-supplied value in metadata. The reader-side fall-through
		// to a default handles the empty case.
		metadata[k] = profileConfig[k]
	}
	if models.ExecutorType(executorType) == models.ExecutorTypeKubernetes {
		for _, k := range kubernetesProfileConfigAuthoritativeKeys {
			// Kubernetes profile config is admin-owned launch policy. Empty
			// mode-inapplicable values must also clear task metadata.
			metadata[k] = profileConfig[k]
		}
	}
}

func cloneMetadata(src map[string]interface{}) map[string]interface{} {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(src))
	maps.Copy(out, src)
	return out
}

// isExecutorRuntimeUnavailable reports a concrete selection whose mapped
// runtime backend is not registered.
func isExecutorRuntimeUnavailable(err error) bool {
	return errors.Is(err, lifecycle.ErrExecutorRuntimeUnavailable)
}

// isExecutorRuntimeMismatch reports a retained execution whose recorded
// runtime cannot satisfy the selected runtime.
func isExecutorRuntimeMismatch(err error) bool {
	return errors.Is(err, lifecycle.ErrExecutorRuntimeMismatch)
}

// isExecutorIdentityUnverified reports a Docker selection without verifiable
// container identity.
func isExecutorIdentityUnverified(err error) bool {
	return errors.Is(err, lifecycle.ErrExecutorIdentityUnverified)
}

type executorEnvironmentMismatch interface {
	IsEnvironmentMismatch() bool
}

// isExecutorEnvironmentMismatch reports a retained execution bound to a
// different task environment. It stays a runtime-mismatch refusal but gets its
// own actionable message.
func isExecutorEnvironmentMismatch(err error) bool {
	var mismatch executorEnvironmentMismatch
	return errors.As(err, &mismatch) && mismatch.IsEnvironmentMismatch()
}
