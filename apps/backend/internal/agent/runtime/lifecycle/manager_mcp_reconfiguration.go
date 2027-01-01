package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

const (
	sessionMCPFailureResume             = "session_resume_failed"
	sessionMCPFailureLoad               = "session_load_failed"
	sessionMCPReconfigurationTimeout    = 2 * time.Minute
	sessionMCPFailurePersistenceTimeout = 5 * time.Second
)

var errWorkflowReattachmentUnsupported = errors.New("runtime cannot reattach a turn-scoped workflow endpoint")

// WorkflowEndpointUnattachedError reports why a routed prompt cannot use a
// turn-scoped workflow endpoint. The executor may still deliver the prompt;
// task policy decides whether to hold it.
type WorkflowEndpointUnattachedError struct {
	Reason string
}

func (e *WorkflowEndpointUnattachedError) Error() string {
	return fmt.Sprintf("workflow completion endpoint is unattached: %s", e.Reason)
}

// RequestSessionMCPReconfiguration schedules an MCP update for an existing
// task session. The request is detached from the HTTP lifetime because the
// provider call must finish even after the selection response is returned.
func (m *Manager) RequestSessionMCPReconfiguration(ctx context.Context, sessionID string) {
	if m == nil || m.mcpStateRepo == nil || sessionID == "" {
		return
	}
	go func() {
		if err := m.applyPendingSessionMCP(context.WithoutCancel(ctx), sessionID); err != nil {
			m.logger.Warn("failed to apply session MCP selection",
				zap.String("session_id", sessionID), zap.Error(err))
		}
	}()
}

// applyPendingSessionMCP applies the newest desired selection only when the
// ACP session is idle. promptLifecycleMu is held across the provider call so
// no turn can start while the agent changes its session configuration.
func (m *Manager) applyPendingSessionMCP(ctx context.Context, sessionID string) error {
	ctx, cancel := context.WithTimeout(ctx, sessionMCPReconfigurationTimeout)
	defer cancel()
	state, err := m.mcpStateRepo.GetMCPSelectionState(ctx, sessionID)
	if errors.Is(err, mcpconfig.ErrMCPSelectionStateNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if state.DesiredRevision <= state.AppliedRevision {
		return nil
	}
	execution, ok := m.executionStore.GetBySessionID(sessionID)
	if !ok || execution == nil {
		return m.saveDeferredSessionMCP(ctx, sessionID)
	}

	// Background reconfiguration takes the shared operation lease before the
	// startup callback lease so an in-place reset cannot publish a replacement
	// while provider work still targets the old native session. Prompt paths
	// already hold this admission lease and call applyPendingSessionMCPAdmitted
	// directly.
	operationRelease, err := execution.acquireContextResetOperation(ctx)
	if err != nil {
		return err
	}
	defer operationRelease()
	return m.applyPendingSessionMCPAdmitted(ctx, execution)
}

func (m *Manager) applyPendingSessionMCPAdmitted(ctx context.Context, execution *AgentExecution) error {
	sessionID := execution.SessionID
	generation := execution.startupAttemptSnapshot()
	var applyErr error
	accepted := execution.withStartupAttempt(generation, func(string) { applyErr = m.applyPendingSessionMCPLeased(ctx, execution) })
	if !accepted {
		return m.savePendingSessionMCP(ctx, sessionID)
	}
	return applyErr
}

// Startup callbacks take their lease before the prompt lock. Keep that order
// across the bounded reconnect and acceptance, without acquiring it again.
func (m *Manager) applyPendingSessionMCPLeased(ctx context.Context, execution *AgentExecution) error {
	sessionID := execution.SessionID

	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()
	// The selection can change while the execution lock is being acquired.
	// Re-read it here so this operation cannot apply an older revision and
	// overwrite the newer request's state when it completes.
	state, err := m.mcpStateRepo.GetMCPSelectionState(ctx, sessionID)
	if errors.Is(err, mcpconfig.ErrMCPSelectionStateNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if state.DesiredRevision <= state.AppliedRevision {
		return nil
	}
	if execution.Status != v1.AgentStatusReady {
		return m.savePendingSessionMCP(ctx, sessionID)
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	acpSessionID := execution.ACPSessionID()
	if execution.IsPassthrough || client == nil || acpSessionID == "" {
		return m.saveDeferredSessionMCP(ctx, sessionID)
	}
	if !client.SupportsSessionResume() && !client.SupportsSessionLoad() {
		return m.saveDeferredSessionMCP(ctx, sessionID)
	}

	return m.reconfigureIdleSessionMCP(ctx, execution, state, client, acpSessionID)
}

func (m *Manager) reconfigureIdleSessionMCP(ctx context.Context, execution *AgentExecution, state mcpconfig.SessionMCPSelectionState, client *agentctl.Client, acpSessionID string) error {
	sessionID := execution.SessionID

	// session/load and session/resume can reset provider-owned runtime settings.
	// Capture the effective Kandev runtime configuration before reconnecting so
	// MCP selection changes do not silently replace a user's model, mode, or
	// config options with provider defaults.
	runtimeConfig := m.captureSessionRuntimeConfigForReset(ctx, execution, client)
	agentConfig, err := m.getAgentConfigForExecution(execution)
	if err != nil {
		return m.saveFailedSessionMCP(ctx, sessionID, state.DesiredRevision, err)
	}
	if runtime := agentConfig.Runtime(); runtime != nil && runtime.ProjectMCPStrategy != nil {
		return m.saveDeferredSessionMCP(ctx, sessionID)
	}

	operation, err := m.prepareExecutionMCP(ctx, execution, agentConfig)
	if err != nil {
		if errors.Is(err, secrets.ErrSecretActorRequired) {
			return m.saveDeferredSessionMCP(ctx, sessionID)
		}
		saved := m.saveFailedSessionMCP(ctx, sessionID, state.DesiredRevision, err)
		if errors.Is(err, mcpconfig.ErrMCPSecretResolution) {
			return errors.Join(err, saved)
		}
		return saved
	}
	setup, revision, captured := operation.setup, operation.revision, operation.captured
	if !captured {
		revision = state.DesiredRevision
	}
	attemptID, mcpErr := m.applySessionMCPWithAgent(operation.context(ctx), client, execution, acpSessionID, operation.servers, client.SupportsSessionLoad())
	if mcpErr != nil {
		return m.saveFailedSessionMCP(ctx, sessionID, revision, mcpErr)
	}
	cacheSessionModelStateFromClient(execution, client)
	if err := m.restoreSessionRuntimeConfigWithClient(ctx, execution, client, acpSessionID, runtimeConfig); err != nil {
		return m.saveFailedSessionMCP(ctx, sessionID, state.DesiredRevision, err)
	}
	return m.saveAppliedSessionMCP(ctx, sessionID, revision, attemptID, setup)
}

func (m *Manager) applySessionMCPWithAgent(ctx context.Context, client *agentctl.Client, execution *AgentExecution, acpSessionID string, servers []agentctltypes.McpServer, allowLoad bool) (string, error) {
	var err error
	var attemptID string
	if client.SupportsSessionResume() {
		attemptID, err = client.ResumeSessionWithResult(ctx, acpSessionID, execution.WorkspacePath, servers)
		if err == nil {
			return attemptID, nil
		}
		if !allowLoad {
			return "", fmt.Errorf("%s: %w", sessionMCPFailureResume, err)
		}
	}
	if allowLoad {
		attemptID, err = client.LoadSessionWithResult(ctx, acpSessionID, servers, streams.SessionSettingsPolicyStrict)
		if err != nil {
			return "", fmt.Errorf("%s: %w", sessionMCPFailureLoad, err)
		}
		return attemptID, nil
	}
	return "", errors.New("agent does not support session resume or load")
}

func (m *Manager) rebindWorkflowInvocation(ctx context.Context, execution *AgentExecution, turnID string) error {
	operationRelease, err := execution.acquireContextResetOperation(ctx)
	if err != nil {
		return err
	}
	defer operationRelease()
	if err := execution.promptLifecycleMu.LockContext(ctx); err != nil {
		return err
	}
	defer execution.promptLifecycleMu.Unlock()
	if current, ok := m.executionStore.Get(execution.ID); !ok || current != execution {
		return errors.New("agent execution changed before workflow invocation binding")
	}
	if execution.Status != v1.AgentStatusReady {
		return errors.New("agent session is not ready for workflow invocation binding")
	}
	if execution.IsPassthrough {
		return errWorkflowReattachmentUnsupported
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	acpSessionID := execution.ACPSessionID()
	if client == nil || acpSessionID == "" {
		return errors.New("agent session is unavailable for workflow invocation binding")
	}
	agentConfig, err := m.getAgentConfigForExecution(execution)
	if err != nil {
		return err
	}
	if capabilityErr := ensureWorkflowSessionCapabilities(ctx, execution, client); capabilityErr != nil {
		m.logger.Debug("could not verify negotiated session capabilities", zap.String("session_id", execution.SessionID), zap.Error(capabilityErr))
		return &WorkflowEndpointUnattachedError{Reason: models.WorkflowEndpointReasonUnverified}
	}
	freshTransport, liveLoad, err := workflowInvocationBindingMode(client, agentConfig)
	if err != nil {
		return err
	}
	replace, err := unpromptedReplacementForBind(ctx, execution, freshTransport)
	if err != nil {
		return err
	}
	// Reattaching applies saved settings strictly. A conversation recovered
	// without those settings must keep its provider's choices until relaunch.
	if execution.sessionSettingsProjectionPolicy() == SessionSettingsPolicyProviderRestored {
		return &WorkflowEndpointUnattachedError{Reason: models.WorkflowEndpointReasonUnsupported}
	}
	if err := probeBackgroundWorkForBind(ctx, client, execution, freshTransport, liveLoad); err != nil {
		return err
	}
	runtimeConfig := m.captureSessionRuntimeConfigForReset(ctx, execution, client)
	operation, err := m.prepareExecutionMCP(ctx, execution, agentConfig)
	if err != nil {
		return err
	}
	if freshTransport {
		return m.rebindWorkflowInvocationOnFreshTransport(
			ctx, client, execution, acpSessionID, agentConfig, operation, runtimeConfig, turnID, replace,
		)
	}
	attachCtx := streams.WithWorkflowInvocationID(operation.context(ctx), turnID)
	attemptID, err := m.applySessionMCPWithAgent(attachCtx, client, execution, acpSessionID, operation.servers, liveLoad)
	if err != nil {
		return fmt.Errorf("reattach workflow completion endpoint: %w", err)
	}
	cacheSessionModelStateFromClient(execution, client)
	if err := m.restoreSessionRuntimeConfigWithClient(ctx, execution, client, acpSessionID, runtimeConfig); err != nil {
		return err
	}
	m.recordAcceptedMCPSetupOperation(operation.context(ctx), execution, operation.setup, operation.revision, attemptID)
	execution.markWorkflowInvocationAttached(turnID)
	return nil
}

func (m *Manager) workflowEndpointUnattached(execution *AgentExecution, reason string) error {
	m.logger.Warn("workflow completion endpoint is unattached",
		zap.String("session_id", execution.SessionID), zap.String("reason", reason))
	return &WorkflowEndpointUnattachedError{Reason: reason}
}

func ensureWorkflowSessionCapabilities(ctx context.Context, execution *AgentExecution, client *agentctl.Client) error {
	if client.SessionCapabilitiesKnown() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	association, err := client.GetAgentSessionAssociation(ctx)
	if err != nil {
		return err
	}
	if association.AgentStatus != agentProcessStatusRunning {
		return errors.New("agent session association does not report a running agent")
	}
	if err := validateExistingAgentIdentity(execution, association); err != nil {
		return err
	}
	if execution.DeliveryIncarnationID != "" || execution.DeliveryHarnessGeneration != 0 {
		if err := validateExistingAgentGeneration(execution, association); err != nil {
			return err
		}
	}
	if association.SupportsSessionResume == nil || association.SupportsSessionLoad == nil {
		return errors.New("agent session association did not report negotiated capabilities")
	}
	client.RememberSessionCapabilities(*association.SupportsSessionResume, *association.SupportsSessionLoad)
	return nil
}

func workflowInvocationBindingMode(client *agentctl.Client, agentConfig agents.Agent) (freshTransport, liveLoad bool, err error) {
	runtime := agentConfig.Runtime()
	liveLoad = runtime != nil && runtime.SessionConfig.LiveSessionLoad && client.SupportsSessionLoad()
	if runtime != nil && runtime.SessionConfig.FreshTransportResume {
		if !client.SupportsSessionResume() {
			return false, false, errWorkflowReattachmentUnsupported
		}
		return true, false, nil
	}
	if runtime != nil && runtime.SessionConfig.NativeSessionResume && !liveLoad &&
		!client.SupportsSessionResume() && client.SupportsSessionLoad() {
		return true, false, nil
	}
	if !client.SupportsSessionResume() && !liveLoad {
		return false, false, errWorkflowReattachmentUnsupported
	}
	return false, liveLoad, nil
}

// rebindWorkflowInvocationOnFreshTransport stops the idle agent subprocess,
// starts a fresh isolated transport process, and resumes the same native
// conversation with the new scoped invocation endpoint. Clients such as Codex
// ACP cache their first MCP connection for the life of the process, so an
// in-place session/resume cannot attach the next turn's route.
func (m *Manager) rebindWorkflowInvocationOnFreshTransport(
	ctx context.Context,
	client *agentctl.Client,
	execution *AgentExecution,
	acpSessionID string,
	agentConfig agents.Agent,
	operation *preparedMCPOperation,
	runtimeConfig models.SessionRuntimeConfig,
	turnID string,
	replace bool,
) error {
	if m.sessionManager == nil {
		return errors.New("workflow invocation reattachment requires session management")
	}
	preparation, err := m.prepareFreshTransportRestart(ctx, client, execution, &runtimeConfig)
	if err != nil {
		return err
	}
	if err := m.startFreshBindTransport(ctx, client, execution, operation, preparation); err != nil {
		return err
	}
	loadID := acpSessionID
	if replace {
		loadID = ""
		_ = m.executionStore.WithLock(execution.ID, func(exec *AgentExecution) { exec.SetModelState(nil) })
	}
	attachCtx := streams.WithWorkflowInvocationID(operation.context(ctx), turnID)
	if !client.SupportsSessionResume() {
		attachCtx = streams.WithWorkflowEndpointHandshakeRequired(attachCtx)
	}
	result, err := m.sessionManager.InitializeSessionWithSettingsPolicyAndDirectories(
		attachCtx, execution, client, preparation.agentConfig, loadID,
		execution.WorkspacePath, operation.servers, SessionSettingsPolicyStrict,
		execution.ProjectWritableRoots,
	)
	if err != nil {
		m.updateExecutionError(execution.ID, "failed to resume native conversation on fresh transport: "+err.Error())
		m.setFreshTransportFailureStatus(ctx, execution.ID)
		return fmt.Errorf("reattach workflow completion endpoint on fresh transport: %w", err)
	}
	if replace {
		if err := m.adoptReplacementConversation(ctx, execution, client, result.SessionID, runtimeConfig); err != nil {
			m.setFreshTransportFailureStatus(ctx, execution.ID)
			return err
		}
		acpSessionID = result.SessionID
	} else if result.SessionID != acpSessionID {
		m.updateExecutionError(execution.ID, "fresh transport resume changed the native conversation identity")
		m.setFreshTransportFailureStatus(ctx, execution.ID)
		return fmt.Errorf("fresh transport resume replaced native conversation %q with %q", acpSessionID, result.SessionID)
	}
	cacheSessionModelStateFromClient(execution, client)
	if err := m.restoreSessionRuntimeConfigWithClient(ctx, execution, client, acpSessionID, runtimeConfig); err != nil {
		m.setFreshTransportFailureStatus(ctx, execution.ID)
		return err
	}
	m.recordAcceptedMCPSetupOperation(operation.context(ctx), execution, operation.setup, operation.revision, result.AttachmentAttemptID)
	if result.WorkflowEndpointUnverified {
		return &WorkflowEndpointUnattachedError{Reason: models.WorkflowEndpointReasonUnverified}
	}
	execution.markWorkflowInvocationAttached(turnID)
	return nil
}

// unpromptedReplacementForBind reports whether the bind replaces a conversation
// that never received a prompt. A new process may be unable to load such a
// conversation. The replacement changes the native identity, so the caller must
// have granted permission to commit it.
func unpromptedReplacementForBind(ctx context.Context, execution *AgentExecution, freshTransport bool) (bool, error) {
	replace := freshTransport && execution.isACPSessionUnprompted() && requiredNativeConversationID(ctx) == ""
	if replace && !UnpromptedConversationReplacementAllowed(ctx) {
		return false, errors.New("unprompted conversation replacement requires a committable native identity")
	}
	return replace, nil
}

// probeBackgroundWorkForBind refuses a bind that could reset the adapter's
// tracking of child jobs while they still run. Even an in-place load does this.
func probeBackgroundWorkForBind(
	ctx context.Context,
	client *agentctl.Client,
	execution *AgentExecution,
	freshTransport, liveLoad bool,
) error {
	if !liveLoad && (!freshTransport || client.SupportsSessionResume()) {
		return nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	result, probeErr := client.ProbeReplacementBackgroundWorkloads(probeCtx, execution.SessionID)
	cancel()
	if probeErr != nil || result != agentctl.ProbeResultSettled {
		reason := models.WorkflowEndpointReasonUnverified
		if probeErr == nil && result == agentctl.ProbeResultLive {
			reason = models.WorkflowEndpointReasonBackgroundWork
		}
		return &WorkflowEndpointUnattachedError{Reason: reason}
	}
	return nil
}

// prepareFreshTransportRestart validates the launch and records the restart
// state before the idle agent process is stopped.
func (m *Manager) prepareFreshTransportRestart(
	ctx context.Context,
	client *agentctl.Client,
	execution *AgentExecution,
	runtimeConfig *models.SessionRuntimeConfig,
) (agentRestartPreparation, error) {
	preparation, err := m.prepareAgentRestart(ctx, execution, runtimeConfig)
	if err != nil {
		return preparation, err
	}
	if err := client.ValidateLaunchWrapper(ctx, preparation.commands.wrapper); err != nil {
		return preparation, err
	}
	if runtime := preparation.agentConfig.Runtime(); runtime != nil {
		if err := m.prepareCursorMCPAuth(execution, preparation.profileInfo, execution.ExecutorType, runtime.ProjectMCPStrategy); err != nil {
			return preparation, err
		}
	}
	if preparation.profileInfo != nil {
		_ = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
			if preparation.profileInfo.ProfileID != "" {
				current.ExecutionProfileID = preparation.profileInfo.ProfileID
			}
			current.CopilotSelectedPlugins = append([]string{}, preparation.profileInfo.CopilotSelectedPlugins...)
		})
	}
	if err := m.applyFreshTransportRestartState(execution, preparation); err != nil {
		return preparation, err
	}
	return preparation, nil
}

// startFreshBindTransport replaces the idle agent process with one started from
// the prepared launch, and waits until it accepts requests.
func (m *Manager) startFreshBindTransport(
	ctx context.Context,
	client *agentctl.Client,
	execution *AgentExecution,
	operation *preparedMCPOperation,
	preparation agentRestartPreparation,
) error {
	if err := client.StopAgentProcess(ctx); err != nil {
		m.updateExecutionError(execution.ID, "failed to stop idle agent transport before workflow binding: "+err.Error())
		return fmt.Errorf("stop idle agent transport: %w", err)
	}
	if _, err := m.configureAndStartAgentWithMCP(ctx, execution, preparation.agentConfig, operation); err != nil {
		m.updateExecutionError(execution.ID, "failed to start fresh agent transport for workflow binding: "+err.Error())
		m.setFreshTransportFailureStatus(ctx, execution.ID)
		return fmt.Errorf("start fresh agent transport: %w", err)
	}
	if err := client.WaitForReady(ctx, 10*time.Second); err != nil {
		m.updateExecutionError(execution.ID, "fresh agent transport was not ready for workflow binding: "+err.Error())
		m.setFreshTransportFailureStatus(ctx, execution.ID)
		return fmt.Errorf("fresh agent transport not ready: %w", err)
	}
	return nil
}

// adoptReplacementConversation publishes the conversation that replaced an
// unprompted one and waits for its model catalog, which the runtime
// configuration restore consults.
func (m *Manager) adoptReplacementConversation(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	sessionID string,
	runtimeConfig models.SessionRuntimeConfig,
) error {
	if sessionID == "" {
		m.updateExecutionError(execution.ID, "replacement conversation returned an empty session ID")
		return errors.New("replacement conversation returned an empty session ID")
	}
	execution.setCreatedACPSessionID(sessionID)
	// The caller already holds the client lease, so this must not take it again.
	if !cacheSessionModelStateFromClient(execution, client) &&
		(runtimeConfig.Model != "" || len(runtimeConfig.ConfigOptions) > 0) {
		waitForFreshSessionModelState(ctx, m.logger, execution)
	}
	return nil
}

func (m *Manager) applyFreshTransportRestartState(
	execution *AgentExecution,
	preparation agentRestartPreparation,
) error {
	commands := preparation.commands
	return m.executionStore.WithLock(execution.ID, func(exec *AgentExecution) {
		exec.AgentCommand = commands.initial
		exec.ContinueCommand = commands.continue_
		exec.AgentArgs = commands.args
		exec.ContinueArgs = commands.continueArgs
		exec.LaunchWrapper = commands.wrapper
		exec.OpenCodeRuntime = commands.openCodeRuntime
		if preparation.copilotPluginArgsPrepared {
			exec.setRuntimeEnvironment(preparation.runtimeEnvironment)
		}
		m.resetStreamingStateWithHistory(exec)
		select {
		case <-exec.promptDoneCh:
		default:
		}
		exec.dispatchedPromptPending.Store(false)
	})
}

func (m *Manager) setFreshTransportFailureStatus(ctx context.Context, executionID string) {
	if err := m.updateStatusAndPersist(context.WithoutCancel(ctx), executionID, v1.AgentStatusFailed); err != nil && m.logger != nil {
		m.logger.Warn("failed to record fresh transport failure status",
			zap.String("execution_id", executionID), zap.Error(err))
	}
}

func (m *Manager) savePendingSessionMCP(ctx context.Context, sessionID string) error {
	return m.updateSessionMCPState(ctx, sessionID, func(state *mcpconfig.SessionMCPSelectionState) {
		if state.AppliedRevision >= state.DesiredRevision {
			return
		}
		state.ApplyState = mcpconfig.SessionMCPApplyStatePendingIdle
	})
}

func (m *Manager) saveDeferredSessionMCP(ctx context.Context, sessionID string) error {
	return m.updateSessionMCPState(ctx, sessionID, func(state *mcpconfig.SessionMCPSelectionState) {
		if state.AppliedRevision >= state.DesiredRevision {
			return
		}
		state.ApplyState = mcpconfig.SessionMCPApplyStateDeferredRestart
		state.FailureCode = ""
		state.FailureSummary = ""
	})
}

func (m *Manager) saveFailedSessionMCP(ctx context.Context, sessionID string, operationRevision int64, cause error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sessionMCPFailurePersistenceTimeout)
	defer cancel()
	code := sessionMCPFailureResume
	if strings.Contains(cause.Error(), sessionMCPFailureLoad) {
		code = sessionMCPFailureLoad
	}
	return m.updateSessionMCPState(ctx, sessionID, func(state *mcpconfig.SessionMCPSelectionState) {
		if state.AppliedRevision >= operationRevision {
			return
		}
		if state.DesiredRevision != operationRevision {
			state.ApplyState = mcpconfig.SessionMCPApplyStatePendingIdle
			state.FailureCode = ""
			state.FailureSummary = ""
			return
		}
		state.ApplyState = mcpconfig.SessionMCPApplyStateFailed
		state.FailureCode = code
		state.FailureSummary = "The agent did not accept the MCP update."
		var secretErr *mcpconfig.MCPSecretResolutionError
		if errors.As(cause, &secretErr) {
			state.FailureCode = "secret_resolution_failed"
			contextJSON, _ := json.Marshal(struct {
				RuntimeName string `json:"runtime_name"`
				InputName   string `json:"input_name"`
			}{RuntimeName: secretErr.RuntimeName, InputName: secretErr.InputName})
			state.FailureSummary = string(contextJSON)
		}
	})
}

func (m *Manager) saveAppliedSessionMCP(
	ctx context.Context,
	sessionID string,
	operationRevision int64,
	attachmentAttemptID string,
	setup *mcpconfig.MCPSetupSnapshot,
) error {
	if m.mcpStateRepo == nil || sessionID == "" {
		return nil
	}
	if writer, ok := m.mcpStateRepo.(mcpconfig.AcceptedMCPSetupRepository); ok {
		return writer.SaveAcceptedMCPSetup(ctx, sessionID, operationRevision, attachmentAttemptID, setup)
	}
	if _, err := m.mcpStateRepo.GetMCPSelectionState(ctx, sessionID); errors.Is(err, mcpconfig.ErrMCPSelectionStateNotFound) {
		return m.mcpStateRepo.SaveMCPSelectionState(ctx, sessionID, mcpconfig.SessionMCPSelectionState{DesiredRevision: operationRevision, AppliedRevision: operationRevision, ApplyState: mcpconfig.SessionMCPApplyStateApplied, AttachmentAttemptID: attachmentAttemptID, AcceptedSetup: setup})
	}
	return m.updateSessionMCPState(ctx, sessionID, func(state *mcpconfig.SessionMCPSelectionState) {
		if state.AppliedRevision > operationRevision {
			return
		}
		state.AppliedRevision = operationRevision
		state.AcceptedSetup = setup
		state.AttachmentAttemptID = attachmentAttemptID
		state.FailureCode = ""
		state.FailureSummary = ""
		if state.DesiredRevision == operationRevision {
			state.ApplyState = mcpconfig.SessionMCPApplyStateApplied
			return
		}
		state.ApplyState = mcpconfig.SessionMCPApplyStatePendingIdle
	})
}

func (m *Manager) updateSessionMCPState(
	ctx context.Context,
	sessionID string,
	mutate func(*mcpconfig.SessionMCPSelectionState),
) error {
	state, err := m.mcpStateRepo.GetMCPSelectionState(ctx, sessionID)
	if errors.Is(err, mcpconfig.ErrMCPSelectionStateNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	expectedDesiredRevision := state.DesiredRevision
	mutate(&state)
	if compareAndSwap, ok := m.mcpStateRepo.(mcpconfig.CompareAndSwapMCPSelectionStateRepository); ok {
		_, err := compareAndSwap.CompareAndSwapMCPSelectionState(
			ctx, sessionID, expectedDesiredRevision, state,
		)
		return err
	}
	return m.mcpStateRepo.SaveMCPSelectionState(ctx, sessionID, state)
}
