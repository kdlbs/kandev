package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/agentctl/tracing"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/task/models"
)

// EnvironmentReloadEligibility reports whether a session can reload its
// environment in place, or why it cannot.
type EnvironmentReloadEligibility string

const (
	EnvironmentReloadAvailable           EnvironmentReloadEligibility = "available"
	EnvironmentReloadNotRunning          EnvironmentReloadEligibility = "not_running"
	EnvironmentReloadPassthrough         EnvironmentReloadEligibility = "passthrough"
	EnvironmentReloadUnsupportedExecutor EnvironmentReloadEligibility = "unsupported_executor"
	EnvironmentReloadCannotRestore       EnvironmentReloadEligibility = "cannot_restore"
	// EnvironmentReloadMCPApplied marks a session whose agent runs under MCP
	// packages applied in place. Its helper accepts only a binding replacement,
	// never a plain agent restart.
	EnvironmentReloadMCPApplied EnvironmentReloadEligibility = "mcp_applied"
)

var (
	// ErrEnvironmentReloadUnavailable reports a session that is not eligible.
	ErrEnvironmentReloadUnavailable = errors.New("environment reload is unavailable for this session")
	// ErrEnvironmentReloadNotRecorded reports a session without a launch
	// record for its current execution.
	ErrEnvironmentReloadNotRecorded = errors.New("the session has no verified launch environment")
	// ErrAgentctlUpgradeRequired reports a helper that cannot remove keys.
	ErrAgentctlUpgradeRequired = errors.New("the runtime helper must be upgraded to remove environment variables")
	// ErrEnvironmentReloadAuthChanged reports a change to how the agent signs
	// in to its provider, which only a fresh launch applies.
	ErrEnvironmentReloadAuthChanged = errors.New("the current environment changes how the agent signs in to its provider")
	// ErrEnvironmentReloadRestartFailed reports a restart that failed before
	// the agent stopped. The agent keeps running on its applied environment.
	ErrEnvironmentReloadRestartFailed = errors.New("the agent could not be restarted and keeps its previous environment")
	// ErrEnvironmentReloadRestoreFailed reports an agent that stopped and could
	// not restore its conversation. The saved conversation is kept.
	ErrEnvironmentReloadRestoreFailed = errors.New("the agent stopped and could not restore the conversation")
	// ErrEnvironmentReloadRecordFailed reports a reload that applied the
	// environment but could not store its launch record.
	ErrEnvironmentReloadRecordFailed = errors.New("the environment was reloaded but could not be recorded")
)

// EnvironmentReloadEligibility reports whether the session's live execution
// can reload its environment in place.
func (m *Manager) EnvironmentReloadEligibility(ctx context.Context, sessionID string) EnvironmentReloadEligibility {
	execution, ok := m.executionStore.GetBySessionID(sessionID)
	if !ok || execution == nil {
		return EnvironmentReloadNotRunning
	}
	var passthrough, running, mcpApplied bool
	if err := m.executionStore.WithRLock(execution.ID, func(current *AgentExecution) {
		passthrough = current.IsPassthrough || current.PassthroughProcessID != ""
		running = current.TaskID != "" && current.AgentCommand != "" && !isTerminalStatus(current.Status)
		mcpApplied = current.providerMCPApplied()
	}); err != nil {
		return EnvironmentReloadNotRunning
	}
	switch {
	case passthrough:
		return EnvironmentReloadPassthrough
	case !environmentReloadSupportsExecutor(execution.ExecutorType):
		return EnvironmentReloadUnsupportedExecutor
	case !running || !execution.isSessionInitialized():
		return EnvironmentReloadNotRunning
	case mcpApplied:
		return EnvironmentReloadMCPApplied
	case !m.agentCanRestoreConversation(ctx, execution):
		return EnvironmentReloadCannotRestore
	default:
		return EnvironmentReloadAvailable
	}
}

// EnvironmentReloadPending reports whether the session's live execution has
// a launch record and at least one key whose definition or secret value
// changed since it was written.
func (m *Manager) EnvironmentReloadPending(ctx context.Context, sessionID string) (bool, error) {
	execution, ok := m.executionStore.GetBySessionID(sessionID)
	if !ok || execution == nil {
		return false, nil
	}
	req := TaskEnvironmentConflictRequest{
		SessionID:         sessionID,
		TaskID:            execution.TaskID,
		TaskEnvironmentID: execution.TaskEnvironmentID,
		WorkspaceID:       execution.WorkspaceID,
		AgentProfileID:    firstNonEmpty(execution.OfficeAgentProfileID, execution.AgentProfileID),
		ExecutorType:      execution.ExecutorType,
	}
	if m.executorProfileReader != nil {
		req.ExecutorProfileID = m.terminalExecutorProfileID(ctx, sessionID, execution.TaskEnvironmentID)
	}
	trust, valid, err := m.loadPendingSlotTrust(ctx, sessionID, &req)
	if err != nil || !valid {
		return false, err
	}
	record, _, current, err := m.pendingLaunchExecution(ctx, sessionID, req)
	if err != nil || !current || record.ExecutionID != execution.ID {
		return false, err
	}
	changes, _, comparable, err := m.pendingTaskEnvironmentChanges(ctx, req, record, bindLaunchAuthority(trust, record))
	if err != nil || !comparable {
		return false, err
	}
	return len(changes) > 0, nil
}

// environmentReloadSupportsExecutor limits reload to executors whose agentctl
// runs on the backend host. An empty type is the default local executor.
func environmentReloadSupportsExecutor(executorType string) bool {
	switch executorType {
	case "", string(models.ExecutorTypeLocal), legacyExecutorTypeLocalPC, string(models.ExecutorTypeWorktree):
		return true
	default:
		return false
	}
}

// agentCanRestoreConversation reports whether a restarted agent can load the
// execution's saved conversation.
func (m *Manager) agentCanRestoreConversation(ctx context.Context, execution *AgentExecution) bool {
	if execution.ACPSessionID() == "" {
		return false
	}
	agentConfig, _, err := m.getAgentConfigAndProfileForExecution(ctx, execution)
	if err != nil || agentConfig == nil || agentConfig.Runtime() == nil {
		return false
	}
	session := agentConfig.Runtime().SessionConfig
	if !session.NativeSessionResume || !session.SupportsRecovery() {
		return false
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	return client != nil && (client.SupportsSessionLoad() || client.SupportsSessionResume())
}

// environmentReloadPlan is the preflighted replacement environment.
type environmentReloadPlan struct {
	env    map[string]string
	unset  []string
	record *runtimeenv.LaunchRecord
	// overlay replaces the retained per-run overlay, which a restart merges
	// over env. Nil when the execution has none.
	overlay map[string]string
}

// ReloadAgentEnvironment restarts only the agent process of the session's
// live execution with the current environment and restores its conversation.
// The agentctl instance, worktree, terminals, and workspace processes keep
// running. Nothing stops when resolving the environment fails.
func (m *Manager) ReloadAgentEnvironment(ctx context.Context, sessionID string) error {
	if m.EnvironmentReloadEligibility(ctx, sessionID) != EnvironmentReloadAvailable {
		return ErrEnvironmentReloadUnavailable
	}
	execution, ok := m.executionStore.GetBySessionID(sessionID)
	if !ok || execution == nil {
		return ErrEnvironmentReloadUnavailable
	}
	ctx, err := m.sessionManager.admitExecutorPrompt(ctx, execution)
	if err != nil {
		return err
	}
	if err := execution.remoteInstanceLifecycleMu.LockContext(ctx); err != nil {
		return err
	}
	defer execution.remoteInstanceLifecycleMu.Unlock()
	if current, exists := m.executionStore.Get(execution.ID); !exists || current != execution {
		return ErrEnvironmentReloadUnavailable
	}
	release, err := execution.acquireContextResetExclusive(ctx)
	if err != nil {
		return err
	}
	defer release()

	restoreSessionID := execution.ACPSessionID()
	if restoreSessionID == "" {
		return ErrEnvironmentReloadUnavailable
	}
	ctx, span := tracing.TraceEnvironmentReload(ctx, execution.TaskID, sessionID, execution.ID)
	plan, err := m.planEnvironmentReload(ctx, execution)
	if err == nil {
		span.SetAttributes(attribute.Int("unset_keys", len(plan.unset)))
		err = m.applyEnvironmentReload(ctx, execution, plan, restoreSessionID)
	}
	endEnvironmentReloadSpan(span, err)
	return err
}

// endEnvironmentReloadSpan records the outcome without the error text, which
// can name helper responses.
func endEnvironmentReloadSpan(span trace.Span, err error) {
	if err != nil {
		span.SetAttributes(attribute.Bool("succeeded", false))
		span.SetStatus(codes.Error, "environment reload failed")
	} else {
		span.SetAttributes(attribute.Bool("succeeded", true))
	}
	span.End()
}

func (m *Manager) applyEnvironmentReload(ctx context.Context, execution *AgentExecution, plan environmentReloadPlan, restoreSessionID string) error {
	previous := execution.RuntimeEnvironment()
	previousOverlay, _ := execution.metadataValue(runtimeEnvOverlayMetadataKey)
	execution.replaceRuntimeEnvironmentForReload(plan.env, plan.unset)
	if plan.overlay != nil {
		execution.setMetadataValue(runtimeEnvOverlayMetadataKey, plan.overlay)
	}
	stopped := false
	err := m.restartAgentProcess(ctx, execution.ID, nil, agentRestartOptions{
		restoreSessionID: restoreSessionID, stopped: &stopped,
	})
	if err != nil && !stopped {
		execution.replaceRuntimeEnvironmentForReload(previous, nil)
		if plan.overlay != nil {
			execution.setMetadataValue(runtimeEnvOverlayMetadataKey, previousOverlay)
		}
		return fmt.Errorf("%w: %v", ErrEnvironmentReloadRestartFailed, err)
	}
	if err != nil {
		execution.finishContextResetRecovery(false, ErrEnvironmentReloadRestoreFailed.Error())
		// Keep the saved conversation so Restart session can restore it.
		execution.setACPSessionIDIfEmpty(restoreSessionID)
		m.logger.Warn("agent environment reload could not restore the conversation",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID))
		return fmt.Errorf("%w: %v", ErrEnvironmentReloadRestoreFailed, err)
	}
	clearAgentStartedTurnRetirement(execution)
	execution.recordRemovedEnvironment(plan.unset, plan.env)
	execution.finishContextResetRecovery(true, "")
	recorded := m.persistLaunchEnvironmentRecord(ctx, execution, plan.record)
	trace.SpanFromContext(ctx).SetAttributes(attribute.Bool("recorded", recorded))
	m.logger.Info("agent environment reloaded",
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID),
		zap.Int("unset_keys", len(plan.unset)),
		zap.Bool("recorded", recorded))
	if !recorded {
		return ErrEnvironmentReloadRecordFailed
	}
	return nil
}

// planEnvironmentReload resolves the current environment without touching
// the running agent. Values the launch supplied outside user-manageable
// definitions are kept; keys the previous record held that selection no
// longer chooses are removed.
func (m *Manager) planEnvironmentReload(ctx context.Context, execution *AgentExecution) (environmentReloadPlan, error) {
	previous, err := m.readLaunchEnvironmentRecord(ctx, execution.SessionID)
	if err != nil {
		return environmentReloadPlan{}, err
	}
	if previous == nil || previous.ExecutionID != execution.ID || previous.EnvironmentID != execution.TaskEnvironmentID {
		return environmentReloadPlan{}, ErrEnvironmentReloadNotRecorded
	}
	preparation, err := m.prepareEnvironmentForReload(ctx, execution)
	if err != nil {
		return environmentReloadPlan{}, err
	}
	if preparation.launchRecord == nil {
		return environmentReloadPlan{}, ErrEnvironmentReloadNotRecorded
	}
	if !sameLaunchAuth(execution, previous, preparation) {
		return environmentReloadPlan{}, ErrEnvironmentReloadAuthChanged
	}
	plan := environmentReloadPlan{env: execution.RuntimeEnvironment(), record: preparation.launchRecord}
	if plan.env == nil {
		plan.env = make(map[string]string, len(preparation.env))
	}
	var removed []string
	for key := range previous.Keys {
		if _, selected := preparation.launchRecord.Keys[key]; selected {
			continue
		}
		removed = append(removed, key)
		delete(plan.env, key)
		if _, stillSet := preparation.env[key]; !stillSet {
			plan.unset = append(plan.unset, key)
		}
	}
	maps.Copy(plan.env, preparation.env)
	plan.overlay = reloadedRunOverlay(execution.MetadataSnapshot(), preparation.env, removed)
	if len(plan.unset) > 0 {
		if err := m.requireAgentctlCapability(ctx, execution, agentctltypes.AgentUnsetEnvCapability); err != nil {
			return environmentReloadPlan{}, ErrAgentctlUpgradeRequired
		}
	}
	return plan, nil
}

// sameLaunchAuth reports whether the prepared environment authenticates the
// agent the way its launch did, so a reload cannot switch provider access.
func sameLaunchAuth(execution *AgentExecution, previous *runtimeenv.LaunchRecord, preparation *executionEnvironmentPreparation) bool {
	return preparation.agentAuthMode == execution.AgentAuthMode &&
		(preparation.llmProxy == nil) == (execution.LLMProxy == nil) &&
		sameProviderPolicy(previous.ProviderPolicy, preparation.launchRecord.ProviderPolicy)
}

// prepareEnvironmentForReload resolves the execution's environment through
// the prepared workspace launch path, with the preferred shell its launch
// applied replacing executor profile shell variables.
func (m *Manager) prepareEnvironmentForReload(ctx context.Context, execution *AgentExecution) (*executionEnvironmentPreparation, error) {
	agentConfig, profileInfo, err := m.getAgentConfigAndProfileForExecution(ctx, execution)
	if err != nil {
		return nil, err
	}
	executorProfileID := ""
	if m.executorProfileReader != nil {
		executorProfileID = m.terminalExecutorProfileID(ctx, execution.SessionID, execution.TaskEnvironmentID)
	}
	info := &WorkspaceInfo{
		TaskID:            execution.TaskID,
		SessionID:         execution.SessionID,
		TaskEnvironmentID: execution.TaskEnvironmentID,
		WorkspaceID:       execution.WorkspaceID,
		WorkspacePath:     execution.WorkspacePath,
		ExecutorType:      execution.ExecutorType,
		AgentProfileID:    firstNonEmpty(execution.OfficeAgentProfileID, execution.AgentProfileID),
		ExecutorProfileID: executorProfileID,
		Metadata:          execution.MetadataSnapshot(),
		preferredShellEnv: launchPreferredShellEnvironment(execution.RuntimeEnvironment()),
	}
	executionProfileID := firstNonEmpty(execution.ExecutionProfileID, execution.AgentProfileID)
	preparation, err := m.prepareExecutionEnvironment(ctx, execution.TaskID, info, execution.ID, executionProfileID, agentConfig, profileInfo)
	if err != nil {
		return nil, err
	}
	if preparation.env == nil {
		preparation.env = make(map[string]string)
	}
	if err := applyToolTimeoutFloor(preparation.env, agentConfig, info.Metadata); err != nil {
		return nil, err
	}
	return preparation, nil
}

// reloadedRunOverlay returns the retained per-run overlay with removed keys
// dropped and resolved keys refreshed, so the restart's merge cannot put a
// previous value back. Nil when the execution has no overlay.
func reloadedRunOverlay(metadata map[string]interface{}, resolved map[string]string, removed []string) map[string]string {
	if !hasRuntimeEnvOverlay(metadata) {
		return nil
	}
	overlay := runtimeEnvFromMetadata(metadata)
	for _, key := range removed {
		if _, stillSet := resolved[key]; !stillSet {
			delete(overlay, key)
		}
	}
	for key := range overlay {
		if value, ok := resolved[key]; ok {
			overlay[key] = value
		}
	}
	return overlay
}

func (m *Manager) requireAgentctlCapability(ctx context.Context, execution *AgentExecution, capability string) error {
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		return fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	return client.RequireCapability(ctx, capability)
}
