package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/runtime/activity"
	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agent/settings/cliflags"
	"github.com/kandev/kandev/internal/agent/settings/profileconfig"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	freshSessionModelStateWait      = 2 * time.Second
	freshSessionModelStatePoll      = 10 * time.Millisecond
	resetAgentContextRequestTimeout = 10 * time.Second
	// sessionRemovedAgentStopTimeout leaves room for forced runtime teardown
	// inside the interactive deletion budget.
	sessionRemovedAgentStopTimeout = 5 * time.Second
)

var ErrSessionConfigurationModelChanged = errors.New("session model changed before configuration retry")

// WasSessionInitialized reports whether the execution completed ACP session setup.
// Returns false if the execution is not found or init hasn't completed.
func (m *Manager) WasSessionInitialized(executionID string) bool {
	exec, exists := m.executionStore.Get(executionID)
	if !exists {
		return false
	}
	return exec.isSessionInitialized()
}

// GetSessionAuthMethods returns auth methods for a session's execution.
// It first checks cached methods from agent_capabilities events. When the agent
// failed before reporting capabilities (e.g., immediate auth error), it falls
// back to static auth methods derived from the agent type.
func (m *Manager) GetSessionAuthMethods(sessionID string) []streams.AuthMethodInfo {
	exec, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil
	}
	if methods := exec.GetAuthMethods(); len(methods) > 0 {
		return methods
	}
	return fallbackAuthMethods(exec.AgentID)
}

// fallbackAuthMethods returns static auth methods for known agent types.
// Used when the agent failed before sending agent_capabilities (e.g., auth error
// on first prompt before the agent could report its own auth methods).
func fallbackAuthMethods(agentID string) []streams.AuthMethodInfo {
	switch agentID {
	case claudeACPAgentID:
		return []streams.AuthMethodInfo{
			{
				ID:          "claude-auth-login",
				Name:        "Anthropic Authentication",
				Description: "Log in to your Anthropic account",
				TerminalAuth: &streams.TerminalAuth{
					Command: "claude",
					Args:    []string{"auth", "login"},
					Label:   "Log in with Claude CLI",
				},
			},
		}
	case "auggie":
		return []streams.AuthMethodInfo{
			{
				ID:          "auggie-login",
				Name:        "Auggie Authentication",
				Description: "Log in to your Auggie account",
				TerminalAuth: &streams.TerminalAuth{
					Command: "auggie",
					Args:    []string{"login"},
					Label:   "Log in with Auggie CLI",
				},
			},
		}
	default:
		return nil
	}
}

// PromptAgent sends a follow-up prompt to a running agent.
// Attachments (images) are passed to the agent if provided.
// When dispatchOnly is true, returns once the prompt is accepted instead of
// waiting for the agent's turn to complete.
func (m *Manager) PromptAgent(ctx context.Context, executionID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool) (*PromptResult, error) {
	return m.PromptAgentWithDispatchCallback(ctx, executionID, prompt, attachments, dispatchOnly, nil)
}

// RegisterInitialPromptDispatchCallbacks installs one-shot callbacks for the
// initial prompt sent during StartAgentProcess. Model-switch startup launches
// that prompt asynchronously, so callers that own startup cancellation must
// wait for either provider acceptance or a pre-acceptance delivery failure.
func (m *Manager) RegisterInitialPromptDispatchCallbacks(executionID string, onDispatched, onFailure func()) error {
	return m.RegisterInitialPromptAdmissionCallbacks(executionID, nil, onDispatched, onFailure)
}

// RegisterInitialPromptAdmissionCallbacks installs a final admission check and
// one-shot acceptance/failure callbacks for the initial prompt sent during
// StartAgentProcess.
func (m *Manager) RegisterInitialPromptAdmissionCallbacks(
	executionID string,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched, onFailure func(),
) error {
	return m.registerInitialPromptAdmissionCallbacks(executionID, "", beforeAdmission, onDispatched, onFailure)
}

// RegisterInitialPromptAdmissionCallbacksForAttempt binds startup callbacks to the owning launch attempt.
func (m *Manager) RegisterInitialPromptAdmissionCallbacksForAttempt(
	executionID, attemptID string,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched, onFailure func(),
) error {
	if attemptID == "" {
		return errors.New("initial prompt callback registration requires an attempt identity")
	}
	return m.registerInitialPromptAdmissionCallbacks(executionID, attemptID, beforeAdmission, onDispatched, onFailure)
}

func (m *Manager) registerInitialPromptAdmissionCallbacks(
	executionID, attemptID string,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched, onFailure func(),
) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	execution.initialPromptInputMu.Lock()
	defer execution.initialPromptInputMu.Unlock()
	input := execution.initialPromptInput.Load()
	if attemptID != "" && (input == nil || input.attemptID != attemptID) {
		return ErrInitialPromptInputSuperseded
	}
	if input != nil {
		beforeAdmission = guardInitialPromptAdmission(execution, input, beforeAdmission)
		onDispatched = retireInitialPromptInputOnDispatch(execution, input, onDispatched)
		onFailure = notifyInitialPromptFailure(execution, input, onFailure)
	}
	execution.setInitialPromptDispatchCallbacksForInput(input, beforeAdmission, onDispatched, onFailure)
	return nil
}

func guardInitialPromptAdmission(
	execution *AgentExecution,
	input *initialPromptInput,
	admission func(context.Context, string, []v1.MessageAttachment) error,
) func(context.Context, string, []v1.MessageAttachment) error {
	return func(ctx context.Context, prompt string, attachments []v1.MessageAttachment) error {
		if execution.initialPromptInput.Load() != input {
			return ErrInitialPromptInputSuperseded
		}
		if admission == nil {
			return nil
		}
		return admission(ctx, prompt, attachments)
	}
}

func retireInitialPromptInputOnDispatch(execution *AgentExecution, input *initialPromptInput, dispatched func()) func() {
	return func() {
		if !execution.initialPromptInput.CompareAndSwap(input, nil) || dispatched == nil {
			return
		}
		dispatched()
	}
}

func notifyInitialPromptFailure(execution *AgentExecution, input *initialPromptInput, failed func()) func() {
	return func() {
		if execution.initialPromptInput.Load() != input || failed == nil {
			return
		}
		failed()
	}
}

// BindInitialPromptInput carries explicitly supplied attachments through a
// retained runtime's startup without making them available to passive resume.
func (m *Manager) BindInitialPromptInput(
	ctx context.Context,
	executionID, prompt string,
	attachments []MessageAttachment,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	return execution.bindInitialPromptInput(uuid.NewString(), prompt, attachments)
}

// RegisterInitialPromptCompletionCallback installs a one-shot delivery
// acceptance callback for the initial prompt sent during StartAgentProcess.
// It fires on the first attributable work event, or after successful terminal
// completion when the prompt produced no output or effects.
func (m *Manager) RegisterInitialPromptCompletionCallback(executionID string, onCompleted func()) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	execution.setInitialPromptCompletionCallback(onCompleted)
	return nil
}

// PromptAgentWithDispatchCallback exposes agentctl acceptance to callers that
// must keep admission serialized until the queued prompt is actually dispatched.
func (m *Manager) PromptAgentWithDispatchCallback(ctx context.Context, executionID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool, onDispatched func()) (*PromptResult, error) {
	return m.PromptAgentWithDispatchCallbackAndSubmissionID(
		ctx, executionID, prompt, attachments, dispatchOnly, onDispatched, "",
	)
}

// PromptAgentWithSubmissionID preserves an admitted prompt identity when the
// caller does not need a dispatch callback.
func (m *Manager) PromptAgentWithSubmissionID(
	ctx context.Context,
	executionID, prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	submissionID string,
) (*PromptResult, error) {
	return m.PromptAgentWithDispatchCallbackAndSubmissionID(
		ctx, executionID, prompt, attachments, dispatchOnly, nil, submissionID,
	)
}

// PromptAgentWithDispatchCallbackAndSubmissionID preserves a backend-owned
// durable submission identity through lifecycle reconnects.
func (m *Manager) PromptAgentWithDispatchCallbackAndSubmissionID(
	ctx context.Context,
	executionID string,
	prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	onDispatched func(),
	submissionID string,
) (*PromptResult, error) {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return nil, fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	if err := m.ensureAgentStartedTurnResumed(ctx, execution); err != nil {
		return nil, err
	}
	// A new prompt is an authenticated effect on the retained worker. Refuse it
	// when the recorded runtime cannot satisfy the selection.
	if err := m.requireExecutionSelectionCompatibility(ctx, execution); err != nil {
		return nil, err
	}
	if m.isIdleSettledRetiredLocalExecution(execution) {
		m.retireStaleLocalExecution(execution)
		return nil, fmt.Errorf("retired idle execution %q requires native restore: %w", executionID, ErrExecutionNotFound)
	}
	if err := m.runtimeReplacementRecoveryError(execution); err != nil {
		return nil, err
	}
	lease, err := m.acquireActivity(ctx, activity.KindExecutionRunning)
	if err != nil {
		return nil, err
	}
	key := executionActivityKey(executionID)
	m.trackActivity(key, lease)
	m.setRuntimeInterest(execution.SessionID, true)
	operationRelease, err := execution.acquireContextResetOperation(ctx)
	if err != nil {
		m.releaseActivity(key)
		m.setRuntimeInterest(execution.SessionID, false)
		return nil, err
	}
	defer operationRelease()
	result, err := m.sessionManager.SendPromptWithDispatchCallbackAndSubmissionID(
		ctx, execution, prompt, true, attachments, dispatchOnly, onDispatched, submissionID,
	)
	if err != nil || !dispatchOnly {
		m.releaseActivity(key)
		if err != nil {
			m.setRuntimeInterest(execution.SessionID, false)
		}
	}
	return result, err
}

// PromptAgentWithAdmissionCallback lets the orchestrator revalidate its
// dispatch reservation after lifecycle stream preparation and before a new
// prompt generation is allocated.
func (m *Manager) PromptAgentWithAdmissionCallback(
	ctx context.Context,
	executionID string,
	prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
) (*PromptResult, error) {
	return m.PromptAgentWithAdmissionCallbackAndSubmissionID(
		ctx, executionID, prompt, attachments, dispatchOnly, beforeAdmission, onDispatched, "",
	)
}

// PromptAgentWithAdmissionCallbackAndSubmissionID combines the final
// orchestrator admission fence with a durable prompt delivery identity.
func (m *Manager) PromptAgentWithAdmissionCallbackAndSubmissionID(
	ctx context.Context,
	executionID string,
	prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
	submissionID string,
) (*PromptResult, error) {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return nil, fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	if err := m.ensureAgentStartedTurnResumed(ctx, execution); err != nil {
		return nil, err
	}
	if err := m.requireExecutionSelectionCompatibility(ctx, execution); err != nil {
		return nil, err
	}
	lease, err := m.acquireActivity(ctx, activity.KindExecutionRunning)
	if err != nil {
		return nil, err
	}
	key := executionActivityKey(executionID)
	m.trackActivity(key, lease)
	m.setRuntimeInterest(execution.SessionID, true)
	operationRelease, err := execution.acquireContextResetOperation(ctx)
	if err != nil {
		m.releaseActivity(key)
		m.setRuntimeInterest(execution.SessionID, false)
		return nil, err
	}
	defer operationRelease()
	result, err := m.sessionManager.SendPromptWithAdmissionCallbackAndSubmissionID(
		ctx, execution, prompt, true, attachments, dispatchOnly, beforeAdmission, onDispatched, submissionID,
	)
	if err != nil || !dispatchOnly {
		m.releaseActivity(key)
		if err != nil {
			m.setRuntimeInterest(execution.SessionID, false)
		}
	}
	return result, err
}

// SteerAgentWithDispatchCallback delivers a steer: it hands the prompt into a
// turn that is still generating rather than serializing behind it. It mirrors
// PromptAgentWithDispatchCallback's activity accounting; only the underlying
// session-manager call differs.
func (m *Manager) SteerAgentWithDispatchCallback(ctx context.Context, executionID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool, onDispatched func()) (*PromptResult, error) {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return nil, fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	if err := m.ensureAgentStartedTurnResumed(ctx, execution); err != nil {
		return nil, err
	}
	if err := m.requireExecutionSelectionCompatibility(ctx, execution); err != nil {
		return nil, err
	}
	if err := m.runtimeReplacementRecoveryError(execution); err != nil {
		return nil, err
	}
	lease, err := m.acquireActivity(ctx, activity.KindExecutionRunning)
	if err != nil {
		return nil, err
	}
	key := executionActivityKey(executionID)
	m.trackActivity(key, lease)
	m.setRuntimeInterest(execution.SessionID, true)
	operationRelease, err := execution.acquireContextResetOperation(ctx)
	if err != nil {
		m.releaseActivity(key)
		m.setRuntimeInterest(execution.SessionID, false)
		return nil, err
	}
	defer operationRelease()
	result, err := m.sessionManager.SendPromptSteerWithDispatchCallback(ctx, execution, prompt, true, attachments, dispatchOnly, onDispatched)
	if err != nil || !dispatchOnly {
		m.releaseActivity(key)
		if err != nil {
			m.setRuntimeInterest(execution.SessionID, false)
		}
	}
	return result, err
}

// cancelWaitTimeout bounds how long CancelAgent waits for the in-flight SendPrompt
// to exit after the in-flight session/prompt RPC has ended (cancel acknowledged).
// Exposed as a var (not const) so tests can shorten it without fake clocks.
var cancelWaitTimeout = 10 * time.Second

// cancelEscalationTimeout bounds the post-escalation wait after we inject a synthetic
// error onto promptDoneCh to unblock a stuck SendPrompt.
var cancelEscalationTimeout = 2 * time.Second

// CancelAgent interrupts the current agent turn without terminating the process,
// allowing the user to send a new prompt.
//
// When the agent subprocess accepts the ACP cancel but never publishes a `complete`
// event (and the update stream stays open), the in-flight SendPrompt would otherwise
// block forever. After cancelWaitTimeout we escalate by signalling promptDoneCh with
// a synthetic error so SendPrompt returns and its deferred cleanup closes
// promptFinished normally. Callers receive ErrCancelEscalated to signal that local
// lifecycle state was reconciled but the agent never confirmed the cancel, and
// higher layers (Service.CancelAgent) must still reconcile DB state.
func (m *Manager) CancelAgent(ctx context.Context, executionID string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	return m.cancelAgentExecution(ctx, execution, 0)
}

// CancelAgentForPrompt cancels the execution that owns a previously captured
// prompt activity snapshot. It validates the complete identity while holding
// the execution-store lock, then operates on that exact execution pointer so
// a later session lookup cannot redirect cancellation to a successor.
func (m *Manager) CancelAgentForPrompt(
	ctx context.Context,
	sessionID, executionID string,
	generation, activityEpoch uint64,
) error {
	execution, err := m.executionStore.ClaimPromptActivity(sessionID, executionID, generation, activityEpoch)
	if err != nil {
		if errors.Is(err, ErrExecutionNotFound) {
			return fmt.Errorf("session %q: %w", sessionID, ErrNoExecutionForSession)
		}
		return fmt.Errorf("session %q: %w", sessionID, err)
	}
	return m.cancelAgentExecution(ctx, execution, generation)
}

// cancelAgentExecution interrupts the execution's current turn. A nonzero
// promptGeneration limits a Stop before dispatch to that prompt.
func (m *Manager) cancelAgentExecution(ctx context.Context, execution *AgentExecution, promptGeneration uint64) error {
	executionID := execution.ID

	if stopped, err := m.stopPromptHandover(ctx, execution, promptGeneration); stopped || err != nil {
		return err
	}

	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		return fmt.Errorf("execution %q has no agentctl client", executionID)
	}
	snapshot := m.captureCancelPromptSnapshot(execution)
	if snapshot.agentStarted {
		releaseClient()
		return m.cancelAgentStartedExecution(ctx, execution, client, snapshot)
	}
	defer releaseClient()

	// Hold this lease through escalation and durable submission settlement so a
	// queued Stop cannot close the transport while cancellation still owns it.
	m.logger.Info("cancelling agent turn",
		zap.String("execution_id", executionID),
		zap.String("task_id", execution.TaskID),
		zap.String("session_id", execution.SessionID))

	cancelErr := client.Cancel(ctx)
	streamDisconnected := errors.Is(cancelErr, agentctlclient.ErrAgentStreamNotConnected)
	if cancelErr != nil &&
		!errors.Is(cancelErr, agentctlclient.ErrTurnCancelNotAcknowledged) &&
		!streamDisconnected {
		m.logger.Error("failed to cancel agent turn",
			zap.String("execution_id", executionID),
			zap.Error(cancelErr))
		return fmt.Errorf("failed to cancel agent: %w", cancelErr)
	}

	return m.settleCancelledPrompt(ctx, execution, client, snapshot, cancelErr)
}

// settleCancelledPrompt finishes a cancel that agentctl received, according to
// the prompt that was in flight.
func (m *Manager) settleCancelledPrompt(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctlclient.Client,
	snapshot cancelPromptSnapshot,
	cancelErr error,
) error {
	// Don't clear buffers or mark ready here.
	// The agent will respond to the original prompt with StopReason=cancelled,
	// which triggers handleCompleteEvent() to properly flush buffers and mark state.
	// Clearing here would race with in-flight notifications and lose content.

	streamDisconnected := errors.Is(cancelErr, agentctlclient.ErrAgentStreamNotConnected)
	executionID := execution.ID
	if snapshot.ownershipConflict {
		return ErrPromptActivityNotOwned
	}
	if snapshot.finished == nil && !snapshot.dispatchOnly {
		// OpenCode can be generating without a Kandev prompt RPC. A lost
		// stream cannot acknowledge interruption of that native execution.
		if execution.AgentID == agents.OpenCodeACPAgentID && cancelErr != nil {
			return fmt.Errorf("OpenCode interruption unconfirmed: %w", cancelErr)
		}
		if streamDisconnected {
			m.logger.Info("agent stream already disconnected; cancel is complete",
				zap.String("execution_id", executionID))
		}
		return nil
	}
	if snapshot.dispatchOnly {
		return m.settleCancelledDispatch(ctx, execution, client, snapshot, cancelErr)
	}

	// Teardown may close the stream immediately before an explicit cancel (for
	// example, archive followed by cancel). Treat it like an unacknowledged
	// cancel: locally release any in-flight prompt and let orchestration perform
	// its idempotent DB reconciliation.
	if streamDisconnected {
		m.logger.Warn("agent stream disconnected before cancel; escalating locally",
			zap.String("execution_id", executionID),
			zap.Error(cancelErr))
		return m.escalateStuckCancel(ctx, execution, snapshot.finished, client)
	}

	// The agent did not end the in-flight session/prompt RPC after cancel (e.g. it
	// does not implement session/cancel). Escalate immediately so SendPrompt and the
	// prompt gate are reconciled instead of waiting the full cancelWaitTimeout.
	if errors.Is(cancelErr, agentctlclient.ErrTurnCancelNotAcknowledged) {
		m.logger.Warn("agent cancel not acknowledged; escalating immediately",
			zap.String("execution_id", executionID),
			zap.Error(cancelErr))
		return m.escalateStuckCancel(ctx, execution, snapshot.finished, client)
	}

	m.logger.Info("agent cancel sent, waiting for turn completion",
		zap.String("execution_id", executionID))

	return m.waitForPromptFinishedAfterCancel(ctx, execution, snapshot, client)
}

func (m *Manager) settleCancelledDispatch(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctlclient.Client,
	snapshot cancelPromptSnapshot,
	cancelErr error,
) error {
	streamDisconnected := errors.Is(cancelErr, agentctlclient.ErrAgentStreamNotConnected)
	executionID := execution.ID
	immediate := streamDisconnected || errors.Is(cancelErr, agentctlclient.ErrTurnCancelNotAcknowledged)
	if streamDisconnected {
		m.logger.Warn("agent stream disconnected before cancel; escalating locally",
			zap.String("execution_id", executionID),
			zap.Error(cancelErr))
	}
	if errors.Is(cancelErr, agentctlclient.ErrTurnCancelNotAcknowledged) {
		m.logger.Warn("agent cancel not acknowledged; escalating immediately",
			zap.String("execution_id", executionID),
			zap.Error(cancelErr))
	}
	return m.cancelDispatchOnlyPrompt(ctx, execution, snapshot, immediate, client)
}

func (m *Manager) cancelAgentStartedExecution(
	ctx context.Context,
	execution *AgentExecution,
	originalClient *agentctlclient.Client,
	snapshot cancelPromptSnapshot,
) error {
	if err := execution.remoteInstanceLifecycleMu.LockContext(ctx); err != nil {
		return err
	}
	defer execution.remoteInstanceLifecycleMu.Unlock()
	current := m.captureCancelPromptSnapshot(execution)
	if snapshot.ownershipConflict || current.ownershipConflict ||
		current.startupGeneration != snapshot.startupGeneration ||
		current.startupAttemptID != snapshot.startupAttemptID ||
		current.prompt.generation != snapshot.prompt.generation {
		return ErrPromptActivityNotOwned
	}
	if m.agentStartedTurnEndConfirmed(execution, snapshot) {
		return nil
	}
	currentClient, releaseCurrentClient := execution.AcquireAgentCtlClient()
	if currentClient == nil {
		return fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	defer releaseCurrentClient()
	if currentClient != originalClient {
		return ErrPromptActivityNotOwned
	}
	return m.cancelAgentStartedTurn(ctx, execution, snapshot, currentClient)
}

// escalateStuckCancel unblocks a SendPrompt that is stuck waiting for a completion
// event the agent will never emit. It injects a synthetic error onto promptDoneCh
// (non-blocking; the channel is buffered size 1), waits briefly for SendPrompt to
// exit and close promptFinished, and marks the execution ready so the workflow
// leaves the running state. Returns ErrCancelEscalated so callers know the ACP
// cancel did not get a clean acknowledgement.
//
// The client is the lease already held by cancelAgentExecution. Callers must
// pass it through rather than acquiring the lease again: a queued stop writer
// blocks new readers, so a nested read would deadlock the cancellation that
// still owns the outer lease. A nil client is valid only for transport-free
// fixtures; durable settlement is skipped in that case.
//
// The ready-event publish below is dispatched asynchronously (asyncPublish=true
// on markReadyEventWithContext), not inline: every caller that can reach this
// escalation path (Service.CancelAgent, and cancelAgentSilent's callers —
// QueueAndInterruptForPeerMessage, retryClarificationAfterCancel,
// PauseForClarificationInput) does so while still holding sessionID's
// per-session cancelInFlightGuard, and the in-memory event bus delivers to
// the orchestrator's handleAgentReady (a queue subscriber for this event
// type) *synchronously*, on this same goroutine. An inline publish would
// have handleAgentReady try to re-acquire that same guard reentrantly and
// deadlock forever on the non-reentrant sync.Mutex. See
// markReadyEventWithContext's doc comment for the full explanation.
func (m *Manager) escalateStuckCancel(
	ctx context.Context,
	execution *AgentExecution,
	ch <-chan struct{},
	client *agentctlclient.Client,
) error {
	promptGeneration := execution.promptGenerationSnapshot()
	if promptGeneration != 0 {
		// The agentctl stream can close after the local cancellation release.
		// Record the generation before signaling the waiter so the disconnect
		// callback preserves this reusable execution instead of marking it failed.
		execution.cancelEscalatedPromptGeneration.Store(promptGeneration)
	}
	m.logger.Warn("timed out waiting for in-flight prompt to finish after cancel; escalating",
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID))

	// Clear the cancelled dispatch-only prompt before releasing its waiter. If
	// the waiter immediately admits a successor, a later cleanup must not clear
	// the successor's gate.
	execution.dispatchedPromptPending.Store(false)
	execution.signalPromptCompletionForStartupGeneration(
		execution.startupAttemptSnapshot(),
		PromptCompletionSignal{
			IsError:          true,
			Error:            "cancel escalated: agent did not complete turn within timeout",
			PromptGeneration: execution.promptGenerationSnapshot(),
		},
	)

	if ch != nil {
		select {
		case <-ch:
			m.logger.Info("in-flight prompt released after cancel escalation",
				zap.String("execution_id", execution.ID))
		case <-time.After(cancelEscalationTimeout):
			m.logger.Warn("in-flight prompt did not release after cancel escalation",
				zap.String("execution_id", execution.ID))
		case <-ctx.Done():
			// Fall through to MarkReady/drain below — once the synthetic signal is
			// queued, the cleanup must survive the caller's context cancellation
			// or the execution leaks in the Running state and the stale signal
			// breaks the next PromptAgent call.
		}
	}

	if err := m.markReadyEventWithContext(context.Background(), execution.ID, events.AgentReady, true); err != nil {
		m.logger.Warn("failed to mark execution ready after cancel escalation",
			zap.String("execution_id", execution.ID),
			zap.Error(err))
	}

	// Drain any stale signal that may have been left if the agent completed
	// concurrently with the escalation timeout (Go's select is non-deterministic
	// when both promptFinished and time.After are ready, so our send above may
	// have landed on a channel that SendPrompt had just drained).
	select {
	case <-execution.promptDoneCh:
	default:
	}

	if submissionID := execution.deliverySubmissionIDSnapshot(); submissionID != "" && client != nil {
		settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), durableSubmissionSettlementTimeout)
		settleErr := client.CancelDeliverySubmission(settleCtx, submissionID)
		cancel()
		if settleErr != nil {
			m.logger.Warn("failed to settle durable prompt after cancel escalation",
				zap.String("execution_id", execution.ID),
				zap.String("submission_id", submissionID),
				zap.Error(settleErr))
			return errors.Join(ErrCancelEscalated, settleErr)
		}
		execution.clearDeliverySubmissionID(submissionID)
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrCancelEscalated
}

// SetSessionMode changes the session mode for a running agent.
// Always uses the execution's current ACPSessionID rather than the caller's copy,
// which may be stale during startup/restart when the session is being re-initialized.
func (m *Manager) SetSessionMode(ctx context.Context, executionID, _ string, modeID string) error {
	_, err := m.SetSessionModeWithResult(ctx, executionID, modeID)
	return err
}

// SessionConfigurationResult is scoped to the execution that handled the live
// mutation. Confirmed is true only when the setter's correlated result carried
// an effective value.
type SessionConfigurationResult struct {
	ConfigID    string `json:"config_id,omitempty"`
	Requested   string `json:"requested"`
	Effective   string `json:"effective,omitempty"`
	Confirmed   bool   `json:"confirmed"`
	ExecutionID string `json:"execution_id,omitempty"`
}

func configurationResultForExecution(
	executionID string,
	result agentctlclient.ConfigurationResult,
) SessionConfigurationResult {
	return SessionConfigurationResult{
		ConfigID: result.ConfigID, Requested: result.Requested, Effective: result.Effective,
		Confirmed: result.Confirmed, ExecutionID: executionID,
	}
}

func (m *Manager) SetSessionModeWithResult(
	ctx context.Context,
	executionID string,
	modeID string,
) (SessionConfigurationResult, error) {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return SessionConfigurationResult{ConfigID: "mode", Requested: modeID}, fmt.Errorf("execution %q not found", executionID)
	}
	unknown := SessionConfigurationResult{ConfigID: "mode", Requested: modeID, ExecutionID: execution.ID}
	operationRelease, err := execution.acquireContextResetOperation(ctx)
	if err != nil {
		return unknown, err
	}
	defer operationRelease()
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return unknown, fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	acpSessionID := execution.ACPSessionID()
	if !execution.isSessionInitialized() || acpSessionID == "" {
		return unknown, fmt.Errorf("execution %q ACP session is not ready", execution.ID)
	}
	result, err := client.SetMode(ctx, acpSessionID, modeID)
	if err != nil {
		return unknown, err
	}
	m.reportModeOutcome(execution, result)
	return SessionConfigurationResult{
		ConfigID: "mode", Requested: result.Requested, Effective: result.Effective,
		Confirmed: result.Confirmed, ExecutionID: execution.ID,
	}, nil
}

// SetSessionModeBySessionID changes the session mode for a running agent by session ID.
func (m *Manager) SetSessionModeBySessionID(ctx context.Context, sessionID, modeID string) error {
	_, err := m.SetSessionModeBySessionIDWithResult(ctx, sessionID, modeID)
	return err
}

func (m *Manager) SetSessionModeBySessionIDWithResult(
	ctx context.Context,
	sessionID, modeID string,
) (SessionConfigurationResult, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return SessionConfigurationResult{ConfigID: "mode", Requested: modeID}, fmt.Errorf("no agent running for session %q", sessionID)
	}
	return m.SetSessionModeWithResult(ctx, execution.ID, modeID)
}

// SetSessionTitleBySessionID forwards a local label to an existing capable
// process. It never launches an agent.
func (m *Manager) SetSessionTitleBySessionID(ctx context.Context, sessionID, title string) (string, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return "", fmt.Errorf("no agent running for session %q", sessionID)
	}
	if !execution.isSessionInitialized() {
		return "", fmt.Errorf("execution %q session is not ready", execution.ID)
	}
	client, release, err := execution.acquireAgentCtlClientContext(ctx)
	if err != nil {
		return "", fmt.Errorf("execution %q is busy: %w", execution.ID, err)
	}
	defer release()
	if client == nil {
		return "", fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	acpSessionID := execution.ACPSessionID()
	if acpSessionID == "" {
		return "", fmt.Errorf("execution %q session is not ready", execution.ID)
	}
	return client.SetSessionTitle(ctx, acpSessionID, title)
}

// ForkSessionBySessionID forks a completed provider turn in the live native
// session. The native thread is bound to the execution, so the caller cannot
// select a different provider identity.
func (m *Manager) ForkSessionBySessionID(ctx context.Context, sessionID, providerTurnID string) (string, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return "", fmt.Errorf("no agent running for session %q", sessionID)
	}
	if !execution.isSessionInitialized() {
		return "", fmt.Errorf("execution %q session is not ready", execution.ID)
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	acpSessionID := execution.ACPSessionID()
	if acpSessionID == "" {
		return "", fmt.Errorf("execution %q session is not ready", execution.ID)
	}
	if client == nil {
		return "", fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	return client.ForkSession(ctx, acpSessionID, providerTurnID)
}

// SetSessionModel changes the session model for a running agent. ACP agents
// swap the model in-place via their advertised model-selection mechanism.
// Passthrough (TUI) agents have no protocol channel — the model is a CLI flag
// baked into the launch — so the override is persisted on the execution and
// the PTY is relaunched so the next process picks up the new --model.
func (m *Manager) SetSessionModel(ctx context.Context, executionID, modelID string) error {
	_, err := m.SetSessionModelWithResult(ctx, executionID, modelID)
	return err
}

func (m *Manager) SetSessionModelWithResult(
	ctx context.Context,
	executionID, modelID string,
) (SessionConfigurationResult, error) {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return SessionConfigurationResult{ConfigID: "model", Requested: modelID}, fmt.Errorf("execution %q not found", executionID)
	}
	execution.sessionConfigurationMu.Lock()
	defer execution.sessionConfigurationMu.Unlock()
	unknown := SessionConfigurationResult{ConfigID: "model", Requested: modelID, ExecutionID: execution.ID}
	operationRelease, err := execution.acquireContextResetOperation(ctx)
	if err != nil {
		return unknown, err
	}

	if execution.PassthroughProcessID != "" {
		if err := m.executionStore.WithLock(executionID, func(exec *AgentExecution) {
			exec.setMetadataValue(MetadataKeyModelOverride, modelID)
		}); err != nil {
			operationRelease()
			return unknown, fmt.Errorf("failed to persist model override for execution %q: %w", executionID, err)
		}
		operationRelease()
		return unknown, m.RestartAgentProcess(ctx, executionID)
	}
	defer operationRelease()

	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return unknown, fmt.Errorf("execution %q has no agentctl client", executionID)
	}
	result, err := client.SetModelWithResult(ctx, modelID)
	if err != nil {
		return unknown, err
	}
	return configurationResultForExecution(execution.ID, result), nil
}

// SetSessionModelBySessionID changes the session model for a running agent by session ID.
func (m *Manager) SetSessionModelBySessionID(ctx context.Context, sessionID, modelID string) error {
	_, err := m.SetSessionModelBySessionIDWithResult(ctx, sessionID, modelID)
	return err
}

func (m *Manager) SetSessionModelBySessionIDWithResult(
	ctx context.Context,
	sessionID, modelID string,
) (SessionConfigurationResult, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return SessionConfigurationResult{ConfigID: "model", Requested: modelID}, fmt.Errorf("no agent running for session %q", sessionID)
	}
	return m.SetSessionModelWithResult(ctx, execution.ID, modelID)
}

// SetSessionConfigOption changes an ACP session config option for a running agent.
func (m *Manager) SetSessionConfigOption(ctx context.Context, executionID, configID, value string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	_, err := m.applySessionConfigOption(ctx, execution, configID, value, false, "")
	return err
}

func (m *Manager) SetSessionConfigOptionWithResult(
	ctx context.Context,
	executionID, configID, value string,
) (SessionConfigurationResult, error) {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return SessionConfigurationResult{ConfigID: configID, Requested: value}, fmt.Errorf("execution %q not found", executionID)
	}
	return m.applySessionConfigOption(ctx, execution, configID, value, true, "")
}

func (m *Manager) applySessionConfigOption(
	ctx context.Context,
	execution *AgentExecution,
	configID, value string,
	includeResult bool,
	expectedModelID string,
) (SessionConfigurationResult, error) {
	execution.sessionConfigurationMu.Lock()
	defer execution.sessionConfigurationMu.Unlock()
	unknown := SessionConfigurationResult{ConfigID: configID, Requested: value, ExecutionID: execution.ID}
	operationRelease, err := execution.acquireContextResetOperation(ctx)
	if err != nil {
		return unknown, err
	}
	defer operationRelease()
	if expectedModelID != "" {
		modelState := execution.GetModelState()
		if modelState == nil || modelState.CurrentModelID != expectedModelID {
			actual := ""
			if modelState != nil {
				actual = modelState.CurrentModelID
			}
			return unknown, fmt.Errorf("%w: expected %q, found %q", ErrSessionConfigurationModelChanged, expectedModelID, actual)
		}
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return unknown, fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	if !execution.isSessionInitialized() || execution.ACPSessionID() == "" {
		return unknown, fmt.Errorf("execution %q ACP session is not ready", execution.ID)
	}
	if includeResult {
		result, err := client.SetConfigOptionWithResult(ctx, configID, value)
		if err != nil {
			return unknown, err
		}
		return configurationResultForExecution(execution.ID, result), nil
	}
	if err := client.SetConfigOption(ctx, configID, value); err != nil {
		return unknown, err
	}
	return unknown, nil
}

// SetSessionConfigOptionBySessionID changes an ACP session config option by task session ID.
func (m *Manager) SetSessionConfigOptionBySessionID(ctx context.Context, sessionID, configID, value string) error {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return fmt.Errorf("no agent running for session %q", sessionID)
	}
	_, err := m.applySessionConfigOption(ctx, execution, configID, value, false, "")
	return err
}

func (m *Manager) SetSessionConfigOptionBySessionIDWithResult(
	ctx context.Context,
	sessionID, configID, value string,
) (SessionConfigurationResult, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return SessionConfigurationResult{ConfigID: configID, Requested: value}, fmt.Errorf("no agent running for session %q", sessionID)
	}
	return m.applySessionConfigOption(ctx, execution, configID, value, true, "")
}

func (m *Manager) SetSessionConfigOptionBySessionIDWithExpectedModelWithResult(
	ctx context.Context,
	sessionID, configID, value, expectedModelID string,
) (SessionConfigurationResult, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return SessionConfigurationResult{ConfigID: configID, Requested: value}, fmt.Errorf("no agent running for session %q", sessionID)
	}
	return m.applySessionConfigOption(ctx, execution, configID, value, true, expectedModelID)
}

// AuthenticateBySessionID triggers authentication for a given auth method on the agent.
func (m *Manager) AuthenticateBySessionID(ctx context.Context, sessionID, methodID string) error {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return fmt.Errorf("no agent running for session %q", sessionID)
	}
	if acpcompat.IsAntigravity(execution.AgentID) && execution.AuthPolicy != nil &&
		execution.AuthPolicy.RuntimeVariant == acpcompat.AntigravityRuntimeCLI {
		return acpcompat.ErrTaskAuthenticationDenied
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	return client.Authenticate(ctx, methodID)
}

// reapplySessionModeAfterReset re-applies the active session permission mode
// (e.g. auto / accept-edits) to a freshly (re)initialized ACP session so the
// user's choice survives a context reset instead of silently reverting to the
// agent's default.
//
// The mode to restore is resolved from the persisted session_mode in the DB
// (the authoritative, synchronously-written source — see persistSessionMode and
// the set_session_mode action), falling back to prev (the in-memory mode state
// captured before the reset) only when no provider is wired or nothing is
// persisted. Preferring the DB avoids re-applying a stale in-memory mode when a
// set_session_mode action persisted a newer mode in the same on_enter batch
// before its agent mode event updated modeState. A nil/empty resolved mode is a
// no-op. Addresses issue #1183.
func (m *Manager) reapplySessionModeAfterReset(ctx context.Context, execution *AgentExecution, newSessionID string, prev *CachedModeState) error {
	fallback := ""
	if prev != nil {
		fallback = prev.CurrentModeID
	}
	mode, source := m.effectiveSessionModeWithSource(ctx, execution, fallback)
	if mode != "" {
		m.logger.Info("restoring session mode after context reset",
			zap.String("execution_id", execution.ID),
			zap.String("mode", mode),
			zap.String("mode_source", string(source)))
	}
	if err := m.applySessionModeAfterReset(ctx, execution, newSessionID, mode); err != nil {
		m.logger.Warn("failed to re-apply session mode after context reset",
			zap.String("execution_id", execution.ID),
			zap.String("mode", mode),
			zap.Error(err))
		return err
	}
	return nil
}

func (m *Manager) applySessionModeAfterReset(
	ctx context.Context,
	execution *AgentExecution,
	newSessionID, mode string,
) error {
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	return m.applySessionModeAfterResetWithClient(ctx, execution, client, newSessionID, mode)
}

func (m *Manager) applySessionModeAfterResetWithClient(ctx context.Context, execution *AgentExecution, client *agentctlclient.Client, newSessionID, mode string) error {
	if mode == "" {
		return nil
	}
	if client == nil {
		return fmt.Errorf("cannot restore permission mode %q: agentctl client is unavailable", mode)
	}
	result, err := client.SetMode(ctx, newSessionID, mode)
	if err != nil {
		return fmt.Errorf("failed to restore session mode %q: %w", mode, err)
	}
	m.reportModeOutcome(execution, result)
	if !result.Confirmed || result.Effective == "" {
		return fmt.Errorf("requested permission mode %q was not confirmed after context reset", mode)
	}
	availableModes := []streams.SessionModeInfo(nil)
	if current := execution.GetModeState(); current != nil {
		availableModes = current.AvailableModes
	}
	execution.SetModeState(&CachedModeState{
		CurrentModeID:  result.Effective,
		AvailableModes: availableModes,
	})
	if result.Effective != mode {
		return fmt.Errorf("requested permission mode %q was not applied after context reset; agent reported %q", mode, result.Effective)
	}
	m.logger.Info("re-applied session mode after context reset",
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID),
		zap.String("mode", result.Effective))
	return nil
}

// reapplySessionModelAfterReset applies the executor-authoritative model
// decision to a freshly initialized ACP session.
func (m *Manager) reapplySessionModelAfterReset(
	ctx context.Context,
	execution *AgentExecution,
	newSessionID, modelID string,
) error {
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	return m.reapplySessionModelAfterResetWithClient(ctx, execution, client, newSessionID, modelID)
}

func (m *Manager) reapplySessionModelAfterResetWithClient(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctlclient.Client,
	newSessionID, modelID string,
) error {
	return m.reapplySessionModelAfterResetWithClientAndState(
		ctx, execution, client, execution.GetModelState(), newSessionID, modelID,
	)
}

func (m *Manager) reapplySessionModelAfterResetWithClientAndState(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctlclient.Client,
	modelState *CachedModelState,
	newSessionID, modelID string,
) error {
	_, err := m.reapplySessionModelAfterResetWithClientAndStateResult(
		ctx, execution, client, modelState, newSessionID, modelID,
	)
	return err
}

func (m *Manager) reapplySessionModelAfterResetWithClientAndStateResult(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctlclient.Client,
	modelState *CachedModelState,
	newSessionID, modelID string,
) (string, error) {
	effectiveModel, _, err := m.reapplySessionModelAfterResetWithClientAndStateSelectionResult(
		ctx, execution, client, modelState, newSessionID, modelID,
	)
	return effectiveModel, err
}

func (m *Manager) reapplySessionModelAfterResetWithClientAndStateSelectionResult(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctlclient.Client,
	modelState *CachedModelState,
	newSessionID, modelID string,
) (string, startupModelSelection, error) {
	selection := startupModelSelection{}
	if client == nil || modelID == "" {
		return "", selection, nil
	}
	policy := m.resolveStartModelPolicy(ctx, execution.AgentProfileID)
	policy.Model = modelID
	applier := &startupModelApplier{client: client}
	selection.captureModelBeforeSelection(client, newSessionID)
	decision, err := applyStartModelPolicy(
		ctx, m.logger, applier, modelState, policy,
	)
	selection.decision = decision
	selection.configuration = applier.result
	if err != nil {
		m.logger.Warn("failed to re-apply session model after context reset",
			zap.String("execution_id", execution.ID),
			zap.String("model", modelID),
			zap.Error(err))
		return "", selection, err
	}
	if decision.Warning && m.sessionManager != nil {
		m.sessionManager.publishModelSelectionWarningEvent(execution, newSessionID, decision)
	}
	if decision.EffectiveModel != "" &&
		(decision.Outcome == ModelSelectionOutcomeApplied ||
			decision.Outcome == ModelSelectionOutcomeExplicitFallback) {
		m.logger.Info("re-applied session model after context reset",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID),
			zap.String("new_acp_session_id", newSessionID),
			zap.String("model", decision.EffectiveModel),
			zap.Bool("using_fallback", decision.Outcome == ModelSelectionOutcomeExplicitFallback))
	}
	return decision.EffectiveModel, selection, nil
}

func cacheFreshSessionModelState(execution *AgentExecution) bool {
	if execution == nil {
		return false
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	return cacheSessionModelStateFromClient(execution, client)
}

func cacheSessionModelStateFromClient(execution *AgentExecution, client *agentctlclient.Client) bool {
	if execution == nil || client == nil {
		return false
	}
	state, ready := sessionModelStateFromClient(client)
	if !ready {
		return false
	}
	execution.SetModelState(state)
	return true
}

func sessionModelStateFromClient(client *agentctlclient.Client) (*CachedModelState, bool) {
	if client == nil {
		return nil, false
	}
	state := client.GetLastSessionModelState()
	if state == nil {
		return nil, false
	}
	cached := cachedModelStateFromStream(state)
	if !freshSessionModelCatalogReady(cached) {
		return nil, false
	}
	return cached, true
}

func waitForFreshSessionModelStateFromClient(
	ctx context.Context,
	log *logger.Logger,
	execution *AgentExecution,
	client *agentctlclient.Client,
) bool {
	if execution == nil || client == nil {
		return false
	}
	if cacheSessionModelStateFromClient(execution, client) {
		return true
	}

	waitCtx, cancel := context.WithTimeout(ctx, freshSessionModelStateWait)
	defer cancel()
	ticker := time.NewTicker(freshSessionModelStatePoll)
	defer ticker.Stop()
	for {
		select {
		case <-waitCtx.Done():
			if log != nil {
				log.Debug("fresh session model catalog was not reported before policy evaluation",
					zap.String("execution_id", execution.ID),
					zap.Error(waitCtx.Err()))
			}
			return false
		case <-ticker.C:
			if cacheSessionModelStateFromClient(execution, client) {
				return true
			}
		}
	}
}

// waitForFreshSessionModelState gives the agent stream a chance to deliver the
// new session's model catalog before the reset/restart policy runs. ACP
// session/new returns before its session_models notification is dispatched to
// the lifecycle manager. This is the fallback for transports that do not
// include a synchronous snapshot in their session response. Reading the old
// nil/empty cache at that boundary would incorrectly treat an advertised model
// as unavailable and leave the agent on its provider default. A missing
// notification still follows the executor-authoritative default path after the
// bounded wait.
func waitForFreshSessionModelState(ctx context.Context, log *logger.Logger, execution *AgentExecution) bool {
	if execution == nil {
		return false
	}
	if freshSessionModelCatalogReady(execution.GetModelState()) {
		return true
	}

	waitCtx, cancel := context.WithTimeout(ctx, freshSessionModelStateWait)
	defer cancel()
	ticker := time.NewTicker(freshSessionModelStatePoll)
	defer ticker.Stop()
	for {
		select {
		case <-waitCtx.Done():
			if log != nil {
				log.Debug("fresh session model catalog was not reported before policy evaluation",
					zap.String("execution_id", execution.ID),
					zap.Error(waitCtx.Err()))
			}
			return false
		case <-ticker.C:
			if freshSessionModelCatalogReady(execution.GetModelState()) {
				return true
			}
		}
	}
}

func freshSessionModelCatalogReady(state *CachedModelState) bool {
	return state != nil && (len(state.Models) > 0 || len(state.ConfigOptions) > 0 || state.ConfigOptionsSettled)
}

func (m *Manager) captureSessionRuntimeConfigForReset(
	ctx context.Context,
	execution *AgentExecution,
) models.SessionRuntimeConfig {
	profileModel, profileMode, profileOptions := m.resolveProfileSessionConfig(ctx, execution.AgentProfileID)
	modelState := execution.GetModelState()
	liveModel := profileModel
	if modelState != nil && strings.TrimSpace(modelState.CurrentModelID) != "" {
		liveModel = modelState.CurrentModelID
	}
	liveMode := profileMode
	if modeState := execution.GetModeState(); modeState != nil && strings.TrimSpace(modeState.CurrentModeID) != "" {
		liveMode = modeState.CurrentModeID
	}
	liveOptions := maps.Clone(profileOptions)
	if liveStateOptions, liveOptionsKnown := liveSessionRuntimeConfigOptions(modelState); liveOptionsKnown {
		// A settled provider snapshot is the live layer, including an empty
		// snapshot. Keep an allocated empty map so the effective-config helper
		// preserves that presence while persisted state can still overlay it.
		liveOptions = make(map[string]string, len(liveStateOptions))
		for id, value := range liveStateOptions {
			liveOptions[id] = value
		}
	}
	model, mode, options, optionsSet := m.effectiveSessionRuntimeConfigWithPresence(
		ctx, execution, liveModel, liveMode, liveOptions,
	)
	if !optionsSet {
		options = selectedRuntimeConfigOptions(modelState)
	}
	return models.SessionRuntimeConfig{
		Model:         model,
		Mode:          mode,
		ConfigOptions: sanitizeRuntimeConfigOptionsForReset(options, modelState),
	}
}

func liveSessionRuntimeConfigOptions(state *CachedModelState) (map[string]string, bool) {
	if state == nil || (!state.ConfigOptionsSettled && len(state.ConfigOptions) == 0) {
		return nil, false
	}
	return selectedRuntimeConfigOptions(state), true
}

func selectedRuntimeConfigOptions(state *CachedModelState) map[string]string {
	if state == nil {
		return nil
	}
	options := make(map[string]string, len(state.ConfigOptions))
	for _, option := range state.ConfigOptions {
		id := strings.TrimSpace(option.ID)
		value := strings.TrimSpace(option.CurrentValue)
		if isRestorableRuntimeConfigOption(id, option.Category, value) {
			options[id] = value
		}
	}
	if len(options) == 0 {
		return nil
	}
	return options
}

func sanitizeRuntimeConfigOptions(options map[string]string) map[string]string {
	return sanitizeRuntimeConfigOptionsWithCatalog(options, nil)
}

func sanitizeRuntimeConfigOptionsWithCatalog(options map[string]string, state *CachedModelState) map[string]string {
	return sanitizeRuntimeConfigOptionsWithCatalogPolicy(options, state, false)
}

func sanitizeRuntimeConfigOptionsForReset(options map[string]string, state *CachedModelState) map[string]string {
	return sanitizeRuntimeConfigOptionsWithCatalogPolicy(options, state, true)
}

func sanitizeRuntimeConfigOptionsWithCatalogPolicy(
	options map[string]string,
	state *CachedModelState,
	preserveIncompleteOmissions bool,
) map[string]string {
	if options == nil {
		return nil
	}
	catalog, catalogKnown := capturedRuntimeConfigOptionCatalog(state)
	catalogComplete := state != nil && !state.ConfigOptionsDisplayOnly &&
		(state.ConfigOptionsComplete || state.ConfigOptionsSettled &&
			len(state.ConfigOptions) == 0 && len(state.VerifiedConfigOptionIDs) == 0)
	cleaned := make(map[string]string, len(options))
	for id, value := range options {
		trimmedID := strings.TrimSpace(id)
		category := ""
		if catalogKnown {
			var ok bool
			category, ok = catalog[trimmedID]
			if !ok && (!preserveIncompleteOmissions || catalogComplete) {
				continue
			}
		}
		if isRestorableRuntimeConfigOption(trimmedID, category, value) {
			cleaned[trimmedID] = strings.TrimSpace(value)
		}
	}
	return cleaned
}

func capturedRuntimeConfigOptionCatalog(state *CachedModelState) (map[string]string, bool) {
	if state == nil || (!state.ConfigOptionsSettled && len(state.ConfigOptions) == 0) {
		return nil, false
	}
	catalog := make(map[string]string, len(state.ConfigOptions))
	for _, option := range state.ConfigOptions {
		id := strings.TrimSpace(option.ID)
		if id == "" {
			continue
		}
		category := strings.TrimSpace(option.Category)
		if previous, exists := catalog[id]; exists && previous != "" {
			continue
		}
		catalog[id] = category
	}
	return catalog, true
}

func isRestorableRuntimeConfigOption(id, category, value string) bool {
	id = strings.TrimSpace(id)
	value = strings.TrimSpace(value)
	if id == "" || value == "" {
		return false
	}
	if strings.EqualFold(id, "model") || strings.EqualFold(id, "mode") {
		return false
	}
	return !strings.EqualFold(category, "model") && !strings.EqualFold(category, "mode")
}

func (m *Manager) restoreSessionRuntimeConfig(
	ctx context.Context,
	execution *AgentExecution,
	sessionID string,
	config models.SessionRuntimeConfig,
) error {
	if execution == nil {
		return fmt.Errorf("cannot restore session runtime configuration without an agentctl client")
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	return m.restoreSessionRuntimeConfigWithClient(ctx, execution, client, sessionID, config)
}

func (m *Manager) restoreSessionRuntimeConfigWithClient(ctx context.Context, execution *AgentExecution, client *agentctlclient.Client, sessionID string, config models.SessionRuntimeConfig) error {
	if client == nil {
		return fmt.Errorf("cannot restore session runtime configuration without an agentctl client")
	}
	effectiveModel, selection, err := m.reapplySessionModelAfterResetWithClientAndStateSelectionResult(
		ctx, execution, client, execution.GetModelState(), sessionID, config.Model,
	)
	if err != nil {
		return fmt.Errorf("restore session runtime model: %w", err)
	}
	if execution.AgentID == acpcompat.PiAgentID {
		config.Mode, config.ConfigOptions = profileconfig.PiThinkingIntent(config.Mode, config.ConfigOptions, piThinkingConfigID(execution.GetModelState()))
	}
	if err := m.applySessionModeAfterResetWithClient(ctx, execution, client, sessionID, config.Mode); err != nil {
		return fmt.Errorf("restore session runtime mode: %w", err)
	}
	catalog := restoreSessionRuntimeConfigCatalogAfterModelSelection(
		ctx, execution, client, sessionID, effectiveModel, selection,
	)
	options := sanitizeRuntimeConfigOptionsForReset(config.ConfigOptions, catalog.filter)
	reportableConfigOptions := unavailableLaunchSettingsCandidates(m.sessionWorkspaceInfo(ctx, execution))
	var unavailableSettings []unavailableLaunchSetting
	optionIDs := make([]string, 0, len(options))
	for id := range options {
		optionIDs = append(optionIDs, id)
	}
	sort.Strings(optionIDs)
	for _, id := range optionIDs {
		value, _, unavailable, option := launchSettingAvailability(
			execution.AgentID, catalog.typeEvidence, id, options[id],
		)
		if unavailable {
			if savedValue, reportable := savedLaunchSettingValueForReport(reportableConfigOptions[id], options[id]); reportable {
				unavailableSettings = append(unavailableSettings,
					unavailableLaunchSettingFromOption(id, savedValue, option))
			}
			continue
		}
		err := client.SetConfigOption(ctx, id, value)
		if err != nil {
			return fmt.Errorf("restore session runtime option %q: %w", id, err)
		}
	}
	if execution.sessionSettingsStartupPolicy() != SessionSettingsPolicyProviderRestored &&
		unavailableLaunchSettingsAllowedForModel(selection.decision) {
		m.sessionManager.publishUnavailableLaunchSettingsEvent(
			execution, sessionID, mergeUnavailableLaunchSettings(unavailableSettings), catalog.typeEvidence,
		)
	}
	return nil
}

// ResetAgentContext resets the agent's conversation context. For ACP agents that support
// session reset, this creates a new session on the existing connection (fast, no process restart).
// For all other agents, this falls back to RestartAgentProcess (full subprocess restart).
func (m *Manager) ResetAgentContext(ctx context.Context, executionID string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}

	// Passthrough agents always need full restart
	if execution.PassthroughProcessID != "" {
		return m.RestartAgentProcess(ctx, executionID)
	}
	if err := execution.contextResetAdmissionError(); err != nil {
		return err
	}
	ctx, err := m.sessionManager.admitExecutorPrompt(ctx, execution)
	if err != nil {
		return err
	}
	execution.remoteInstanceLifecycleMu.Lock()
	defer execution.remoteInstanceLifecycleMu.Unlock()
	if current, currentExists := m.executionStore.Get(executionID); !currentExists || current != execution {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	if err := execution.beginContextReset(); err != nil {
		return err
	}
	operationRelease, err := execution.acquireContextResetExclusive(ctx)
	if err != nil {
		execution.failContextReset(false, err.Error())
		return err
	}
	defer operationRelease()

	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		execution.failContextReset(false, "agentctl client is unavailable")
		return fmt.Errorf("execution %q has no agentctl client", executionID)
	}

	// Capture the complete effective session configuration before the reset. The
	// fresh ACP session starts at provider defaults, so asynchronous events from
	// it must not replace the task's pre-reset restoration intent.
	runtimeConfig := m.captureSessionRuntimeConfigForReset(ctx, execution)

	// Resolve agent config and MCP servers for session reset
	agentConfig, err := m.getAgentConfigForExecution(execution)
	if err != nil {
		releaseClient()
		execution.failContextReset(false, err.Error())
		m.logger.Info("cannot resolve agent config for session reset, falling back to process restart",
			zap.String("execution_id", executionID), zap.Error(err))
		if restartErr := m.restartAgentProcess(ctx, executionID, &runtimeConfig); restartErr != nil {
			execution.failContextReset(true, restartErr.Error())
			return restartErr
		}
		return nil
	}

	operation, err := m.prepareExecutionMCP(ctx, execution, agentConfig)
	if err != nil {
		releaseClient()
		execution.failContextReset(false, err.Error())
		return err
	}

	// Clear the old catalog before creating the fresh session. The new
	// session_models event is delivered asynchronously and must be the only
	// catalog consulted by the reset decision.
	_ = m.executionStore.WithLock(executionID, func(exec *AgentExecution) {
		exec.SetModelState(nil)
	})

	ctx = operation.context(ctx)
	mcpServers := operation.servers

	setup, revision, captured := capturedMCPSetup(ctx)

	// Try session-level reset (only ACP adapters support this). The provider
	// request has its own bound so an unanswered response cannot hold the
	// execution lifecycle lock indefinitely.
	mcpStartupGeneration := execution.startupAttemptSnapshot()
	resetCtx, cancelReset := context.WithTimeout(ctx, resetAgentContextRequestTimeout)
	resetResult, err := client.ResetSessionWithResultAndAdditionalDirectories(resetCtx, execution.WorkspacePath, mcpServers, execution.ProjectWritableRoots)
	newSessionID := resetResult.SessionID
	resetErr := resetCtx.Err()
	cancelReset()
	releaseClient()
	// A successful session/new response is authoritative even if the request
	// context becomes done while the adapter is returning. In particular, the
	// adapter may still be doing detached superseded-session cleanup after it
	// has committed the replacement. Only an unsuccessful RPC can turn the
	// request deadline into an uncertain reset that needs fencing.
	if err != nil {
		if resetErr != nil {
			resetFailure := fmt.Errorf("agent session reset request ended with %w", resetErr)
			if err != nil {
				resetFailure = fmt.Errorf("%w: %v", resetFailure, err)
			}
			execution.failContextReset(true, resetFailure.Error())
			return resetFailure
		}
		execution.failContextReset(false, err.Error())
		m.logger.Info("session reset not supported, falling back to process restart",
			zap.String("execution_id", executionID), zap.Error(err))
		if restartErr := m.restartAgentProcess(ctx, executionID, &runtimeConfig); restartErr != nil {
			execution.failContextReset(true, restartErr.Error())
			return restartErr
		}
		return nil
	}
	if newSessionID == "" {
		err := errors.New("agent session reset returned an empty session ID")
		execution.failContextReset(true, err.Error())
		return err
	}
	if captured {
		execution.withStartupAttempt(mcpStartupGeneration, func(string) {
			m.recordAcceptedMCPSetupOperation(ctx, execution, setup, revision, resetResult.AttachmentAttemptID)
		})
	}

	// Success — update execution state without restarting process
	if err := m.executionStore.WithLock(executionID, func(exec *AgentExecution) {
		exec.setACPSessionID(newSessionID)
		exec.needsResumeContext = false
		exec.resumeContextInjected = false

		m.resetStreamingStateWithHistory(exec)

		// Drain any stale prompt completion signal
		select {
		case <-exec.promptDoneCh:
		default:
		}
		exec.dispatchedPromptPending.Store(false)
	}); err != nil {
		execution.failContextReset(true, err.Error())
		return fmt.Errorf("commit reset session state: %w", err)
	}
	m.sessionManager.publishSessionCatalogDiscovery(execution, newSessionID, mcpStartupGeneration,
		execution.currentStartupAttemptID(), EventTypeSessionCatalogReplacement, resetResult.CatalogDiscovery)
	for _, event := range execution.drainContextResetEvents(newSessionID) {
		m.handleAgentEventAfterContextReset(execution, event)
	}
	reconcileCtx, cancelReconcile := context.WithTimeout(
		context.WithoutCancel(ctx), resetAgentContextRequestTimeout,
	)
	defer cancelReconcile()

	// Restore the complete captured configuration. A strict-mode model that is
	// rejected by the fresh session fails the reset explicitly instead of
	// silently dropping to the provider default.
	if !cacheFreshSessionModelState(execution) &&
		(runtimeConfig.Model != "" || len(runtimeConfig.ConfigOptions) > 0) {
		waitForFreshSessionModelState(reconcileCtx, m.logger, execution)
	}
	if err := m.restoreSessionRuntimeConfig(reconcileCtx, execution, newSessionID, runtimeConfig); err != nil {
		restoreErr := fmt.Errorf("failed to restore session runtime configuration after reset: %w", err)
		execution.failContextReset(true, restoreErr.Error())
		m.updateExecutionError(executionID, restoreErr.Error())
		m.persistExecutorRunning(context.WithoutCancel(reconcileCtx), execution)
		return restoreErr
	}
	for _, event := range execution.drainContextResetEvents(newSessionID) {
		m.handleAgentEventAfterContextReset(execution, event)
	}
	if err := m.updateStatusAndPersist(reconcileCtx, executionID, v1.AgentStatusReady); err != nil {
		resetErr := fmt.Errorf("failed to mark reset agent ready: %w", err)
		execution.failContextReset(true, resetErr.Error())
		m.updateExecutionError(executionID, "failed to mark reset agent ready: "+err.Error())
		m.persistExecutorRunning(context.WithoutCancel(reconcileCtx), execution)
		return resetErr
	}

	m.logger.Info("agent context reset via session (no process restart)",
		zap.String("execution_id", executionID),
		zap.String("session_id", execution.SessionID),
		zap.String("new_acp_session_id", newSessionID))

	m.eventPublisher.PublishAgentEvent(reconcileCtx, events.AgentContextReset, execution)
	// Boot-equivalent signal: a fresh ACP session is alive but no turn has run yet.
	// Use AgentBootReady so the orchestrator routes this to handleAgentBootReady
	// (idle/WAITING transition) rather than handleAgentReady (turn-end transition,
	// which would fire on_turn_complete against the current step — the original
	// boot-vs-turn ambiguity bug).
	m.eventPublisher.PublishAgentEvent(reconcileCtx, events.AgentBootReady, execution)
	for _, event := range execution.finishContextReset(newSessionID) {
		m.handleAgentEventAfterContextReset(execution, event)
	}
	m.requestBackgroundSessionMCPReconfiguration(context.WithoutCancel(reconcileCtx), execution.SessionID)
	return nil
}

// ErrNoExecutionForSession is returned when no live execution is tracked for a session,
// typically because the agent process has crashed, exited, or the session state is stuck
// (for example after a backend restart that did not re-register the execution).
//
// Callers should treat this as a "there is nothing to cancel/stop" signal and still reconcile
// the session's state in the database, otherwise the session will appear stuck as RUNNING
// with no agent to drive it.
var ErrNoExecutionForSession = errors.New("no execution for session")

// ErrCancelEscalated is returned by CancelAgent when the agent subprocess accepted
// the ACP cancel but did not publish a completion event before the timeout. The
// lifecycle manager has locally unblocked the in-flight SendPrompt and marked the
// execution ready, but the agent never acknowledged the cancel. Callers should
// still reconcile session-level state (e.g. transition the task session to
// WAITING_FOR_INPUT) — the user's intent was unambiguous.
var ErrCancelEscalated = errors.New("cancel escalated: agent did not acknowledge within timeout")

// CancelAgentBySessionID cancels the current agent turn for a specific session.
// Returns ErrNoExecutionForSession (wrapped) when no execution is tracked for the session.
//
// Passthrough sessions don't speak ACP — Ctrl-C (0x03) written to PTY stdin is
// the only stop signal a TUI CLI understands. A write failure is non-fatal:
// the caller still reconciles DB state so the UI unsticks even if the PTY is
// already gone.
func (m *Manager) CancelAgentBySessionID(ctx context.Context, sessionID string) error {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return fmt.Errorf("session %q: %w", sessionID, ErrNoExecutionForSession)
	}

	if execution.PassthroughProcessID != "" {
		if err := m.WritePassthroughStdin(ctx, sessionID, "\x03"); err != nil {
			m.logger.Warn("failed to write Ctrl-C to passthrough stdin",
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
		return nil
	}

	return m.CancelAgent(ctx, execution.ID)
}

// BlockBackgroundRequestsBySessionID applies a stop to the background subagents
// of a session that has no foreground turn. It does not cancel the agent.
func (m *Manager) BlockBackgroundRequestsBySessionID(ctx context.Context, sessionID string) error {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists || execution.PassthroughProcessID != "" {
		return nil
	}
	client, release := execution.AcquireAgentCtlClient()
	if client == nil {
		return nil
	}
	defer release()
	return client.BlockBackgroundRequests(ctx)
}

// StopAgent stops an agent execution
func (m *Manager) StopAgent(ctx context.Context, executionID string, force bool) error {
	return m.StopAgentWithReason(ctx, executionID, "", force)
}

// StopAgentWithReason stops an agent execution and passes a semantic reason to runtime teardown.
func (m *Manager) StopAgentWithReason(ctx context.Context, executionID string, reason string, force bool) error {
	stopWatch := newStopWaitWatch(30*time.Second, func(phase stopWaitPhase) {
		reportStopWaitDiagnostic(m.logger, executionID, phase)
	})
	defer stopWatch.finish()
	var pendingRecovery *remoteRecoveryRetry
	var attemptDone <-chan struct{}
	if reason == StopReasonBackendShutdown || reason == StopReasonRecoverableAgentFailure {
		pendingRecovery = m.remoteRecoveryForExecution(executionID)
	} else {
		pendingRecovery, attemptDone = m.requestPendingRemoteRecoveryStop(executionID, reason, force)
	}
	if attemptDone != nil {
		select {
		case <-attemptDone:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		if pendingRecovery != nil {
			if reason == StopReasonBackendShutdown {
				return nil
			}
			if !m.beginRemoteRecovery(pendingRecovery) {
				return errors.New("pending remote recovery is already being reconciled")
			}
			defer m.finishRemoteRecoveryAttempt(pendingRecovery)
			stopped, err := m.stopPendingRemoteRecovery(ctx, pendingRecovery, reason, force, stopWatch)
			if err != nil {
				return err
			}
			if stopped {
				m.completeRemoteRecovery(pendingRecovery)
			}
			return nil
		}
		stopWatch.advance(stopWaitPersistence)
		if handled, err := m.stopPersistedKubernetesExecution(ctx, executionID, reason, force, stopWatch); handled {
			return err
		}
		if handled, err := m.stopPersistedSSHExecution(ctx, executionID, reason, force, stopWatch); handled {
			return err
		}
		if handled, err := m.stopPersistedStandaloneExecution(ctx, executionID, reason, force, stopWatch); handled {
			return err
		}
		if handled, err := m.stopPersistedDockerExecution(ctx, executionID, reason, force, stopWatch); handled {
			return err
		}
		return m.missingExecutionStopError(ctx, executionID)
	}
	execution.cancelStartupRecovery()
	stopCtx := ctx
	preserveRuntime := shouldPreserveRecoverableRuntime(execution, reason)
	preserveAdoptedPeer := adoptionPreservesPeer(nil, execution) && !execution.isSessionInitialized() &&
		(reason == StopReasonRecoverableAgentFailure || reason == StopReasonAgentBootstrapFailed)
	if force || preserveRuntime {
		var cancelStop context.CancelFunc
		stopCtx, cancelStop = kubernetesDurableContext(ctx)
		defer cancelStop()
	}
	detach := reason == StopReasonBackendShutdown && (isRemoteRecoveryBackendShutdown(execution.RuntimeName) ||
		m.agentSurvivalEnabled && execution.RuntimeName == executor.NameStandalone && !isPassthroughExecution(execution))
	if detach {
		stopWatch.advance(stopWaitPromptHandover)
		done, cancelDispatch, release := execution.promptHandover.startDetach()
		defer release()
		if err := waitForPromptHandover(ctx, done); err != nil {
			m.logger.Warn("prompt handover incomplete at backend shutdown", zap.String("execution_id", executionID), zap.Error(err))
			if ctx.Err() != nil {
				return ctx.Err()
			}
			cancelDispatch()
		}
	}
	stopWatch.advance(stopWaitRemoteLock)
	if err := execution.remoteInstanceLifecycleMu.LockContext(stopCtx); err != nil {
		return err
	}
	defer execution.remoteInstanceLifecycleMu.Unlock()
	if current, currentExists := m.executionStore.Get(executionID); !currentExists || current != execution {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	if pendingRecovery != nil && pendingRecovery.record.SessionID != execution.SessionID {
		return fmt.Errorf("execution %q no longer owns the pending remote recovery", executionID)
	}
	if m.streamManager != nil {
		m.streamManager.cancelDeliveryReconciliation(executionID)
	}
	if preserveAdoptedPeer {
		// A failed adoption owns only its attempt-local transport. Keep the
		// selected peer process, journal handle, durable inventory, and MCP
		// claims for the next authenticated attempt. This is a nonterminal
		// detach: no status/finished mark, row repair, removal, or agent.stopped
		// event. An explicit user Stop still runs the normal termination path.
		stopWatch.advance(stopWaitDetachClient)
		releaseAdoptedPeerTransport(execution)
		return m.detachAgentExecution(executionID, execution, stopWatch)
	}
	backendForce := force
	if preserveRuntime {
		backendForce = false
	}
	stopWatch.advance(stopWaitActivity)
	activityLease, err := m.acquireActivity(stopCtx, activity.KindExecutionStopping)
	if err != nil {
		return err
	}
	defer activityLease.Release()
	if shouldRevokeLLMProxyOnStop(reason, preserveRuntime) {
		m.revokeLLMProxyBinding(stopCtx, execution)
	}
	// Keep the execution's running activity lease until backend teardown
	// succeeds. A failed stop remains retryable, so maintenance must not treat
	// a potentially live runtime as idle. RemoveExecution releases the lease on
	// the successful path.

	if detach {
		execution.promptHandover.seal()
		return m.detachAgentExecution(executionID, execution, stopWatch)
	}

	m.logger.Info("stopping agent",
		zap.String("execution_id", executionID),
		zap.String("reason", reason),
		zap.Bool("force", force),
		zap.Bool("runtime_force", backendForce),
		zap.Stringer("runtime", execution.RuntimeName))

	// Try to gracefully stop via agentctl first, then always close connections.
	// A retained runtime gets a bounded non-cancelled opportunity to
	// stop the failed process before its environment is preserved for another retry.
	if reason != StopReasonBackendShutdown {
		stopWatch.advance(stopWaitCheckpoint)
		if err := m.preserveTurnChangesBeforeStop(stopCtx, execution, reason); err != nil {
			if m.streamManager != nil {
				m.streamManager.restoreDeliveryReconciliation(executionID)
			}
			return fmt.Errorf("preserve turn changes for execution %q: %w", executionID, err)
		}
	}
	stopWatch.advance(stopWaitAgentctl)
	agentctlStopCtx := stopCtx
	stopAgentctlForce := backendForce
	if reason == StopReasonAgentBootstrapFailed && execution.replacesPredecessorGeneration() &&
		execution.DeliveryHarnessGeneration >= 2 && m.streamManager != nil {
		// The bootstrap stream can be abandoned only after its process has
		// stopped. Bound the stop request so a forced runtime teardown remains
		// available if the agentctl endpoint does not respond.
		var cancelAgentctlStop context.CancelFunc
		agentctlStopCtx, cancelAgentctlStop = context.WithTimeout(stopCtx, 5*time.Second)
		defer cancelAgentctlStop()
		stopAgentctlForce = false
	}
	if reason == StopReasonSessionRemoved {
		// The agent gets a bounded chance to exit cleanly. The forced runtime
		// teardown below still runs when agentctl does not respond.
		var cancelAgentctlStop context.CancelFunc
		agentctlStopCtx, cancelAgentctlStop = context.WithTimeout(stopCtx, sessionRemovedAgentStopTimeout)
		defer cancelAgentctlStop()
		stopAgentctlForce = false
	}
	if reason == stopReasonExecutorPolicy && !stopAgentctlForce {
		client, release := execution.AcquireAgentCtlClient()
		release()
		if client == nil {
			return fmt.Errorf("confirm policy stop for execution %q: agentctl is unavailable", executionID)
		}
	}
	agentStopFailed := m.stopExecutionAgentctl(agentctlStopCtx, executionID, execution, stopAgentctlForce)
	// A preserved runtime must not fall through to the executor's
	// AgentStopFailed cleanup, which stops the container and can turn a
	// recoverable failure into loss of the workspace. Keep the execution and
	// its cleanup ownership tracked so a later attempt can finish the stop.
	if agentStopFailed && (preserveRuntime || reason == stopReasonExecutorPolicy) {
		return fmt.Errorf("stop agent process for execution %q: %w", executionID, errRecoverableStopUnconfirmed)
	}
	if reason == StopReasonAgentBootstrapFailed && !agentStopFailed {
		cleanupCtx, cancelCleanup := context.WithTimeout(stopCtx, 5*time.Second)
		if err := m.abandonFailedSuccessorBootstrapStream(cleanupCtx, execution); err != nil {
			m.logger.Warn("failed to abandon uncommitted successor delivery stream after bootstrap failure",
				zap.String("execution_id", execution.ID),
				zap.String("session_id", execution.SessionID),
				zap.Error(err))
		}
		cancelCleanup()
	}
	// Backend shutdown retains interrupted delivery outcomes. Its terminal
	// checkpoint follows confirmed process termination, before runtime cleanup.
	if reason == StopReasonBackendShutdown && !backendForce && !agentStopFailed {
		stopWatch.advance(stopWaitCheckpoint)
		if err := m.preserveTurnChangesBeforeStop(stopCtx, execution, reason); err != nil {
			return fmt.Errorf("preserve shutdown turn changes for execution %q: %w", executionID, err)
		}
	}

	// Release remote project-file claims while the helper is still reachable.
	// A failed release keeps the execution and client retryable rather than
	// orphaning the files behind a torn-down runtime.
	stopWatch.advance(stopWaitFileCleanup)
	client, releaseClient := execution.AcquireAgentCtlClient()
	cleanupErr := m.cleanupProjectMCPFiles(ctx, execution, client)
	releaseClient()
	if cleanupErr != nil {
		return fmt.Errorf("release project MCP files for execution %q: %w", executionID, cleanupErr)
	}

	// Stop the agent execution via the runtime that created it. A failed stop
	// must remain tracked: removing it here would turn a retryable cleanup into
	// an unobservable orphan process.
	stopWatch.advance(stopWaitRuntime)
	if err := m.stopAgentViaBackend(stopCtx, executionID, execution, reason, backendForce, agentStopFailed); err != nil {
		return fmt.Errorf("stop runtime for execution %q: %w", executionID, err)
	}
	stopWatch.advance(stopWaitRuntimeCleanup)
	if execution.RuntimeName == executor.NameKubernetes && (backendForce || shouldRunExecutorCleanup(reason)) {
		cleanupCtx, cancelCleanup := kubernetesDurableContext(ctx)
		err := m.deleteKubernetesRuntimeSecrets(cleanupCtx, buildRunningFromExecution(execution, nil))
		cancelCleanup()
		if err != nil {
			return fmt.Errorf("delete runtime secrets for execution %s: %w", executionID, err)
		}
	}

	// The runtime is now terminal. Detach agentctl under its own short critical
	// section before any cleanup or event snapshot can acquire prompt state.
	// Failed runtime stops intentionally retain the closed-but-reusable client so
	// a later retry can issue the agentctl stop request again.
	stopWatch.advance(stopWaitDetachClient)
	execution.agentctlLifecycleMu.Lock()
	execution.detachAgentctlClient()
	execution.agentctlLifecycleMu.Unlock()

	// Update execution status and remove from tracking
	_ = m.executionStore.WithLock(executionID, func(exec *AgentExecution) {
		exec.Status = v1.AgentStatusStopped
		now := time.Now()
		exec.FinishedAt = &now
	})
	m.releaseExecutionScheduledTurn(execution, fmt.Errorf("execution %q stopped: %w", executionID, ErrExecutionNotFound))
	preservePassthroughConversation := reason == StopReasonBackendShutdown && execution.IsPassthrough

	// Persist terminal runtime state before publishing the stop event so
	// environment recovery cannot mistake a stopped resumable session for a
	// live consumer. A passthrough TUI also needs its stopped execution ID to
	// resume the same conversation after a graceful backend restart.
	stopWatch.advance(stopWaitPersistence)
	if execution.Owner.Kind == ExecutionOwnerRun || preservePassthroughConversation {
		if err := m.persistExecutorRunningResult(ctx, execution); err != nil {
			return err
		}
	}
	// End session trace span
	execution.EndSessionSpan()

	stopWatch.advance(stopWaitRemove)
	m.RemoveExecution(executionID)
	if execution.Owner.Kind != ExecutionOwnerRun && !preservePassthroughConversation {
		m.deleteExecutorRunning(ctx, executionInventorySessionID(execution), execution.ID)
	}
	if pendingRecovery != nil {
		m.completeRemoteRecovery(pendingRecovery)
	}
	m.clearRemoteStatus(execution.SessionID)

	m.logger.Info("agent stopped and removed from tracking",
		zap.String("execution_id", executionID),
		zap.String("task_id", execution.TaskID))

	// Publish stopped event. A shutdown-interrupted bootstrap cleanup is the
	// retired launch of a session a replacement service will resume. The
	// replacement shares this bus but has no execution to reconcile the event
	// against, so the notification would terminalize the successor. Suppress
	// only that exact combination at the source; every ordinary stop keeps its
	// event.
	stopWatch.advance(stopWaitPublish)
	if reason != StopReasonAgentBootstrapFailed ||
		!isInterruptedStartupCleanup(ctx) ||
		!m.managerStopped() {
		m.eventPublisher.PublishAgentEvent(ctx, events.AgentStopped, execution)
	}

	return nil
}

// detachAgentExecution implements the AC-EXECUTORS-SURVIVAL survivable-detach
// branch of StopAgentWithReason (design 01/02 kill-path #4): when the
// agent-survival capability is enabled and the stop reason is graceful
// backend shutdown, this backend releases its own hold on the execution --
// its agentctl stream subscription and in-memory tracking -- without
// stopping the agentctl-side instance or calling the runtime backend's
// StopInstance. The instance is left running, unowned by this backend, so
// the adoption path (Layer 6.1) or a fresh recovery pass on the next startup
// can find and re-track it.
//
// Deliberately does NOT: call client.Stop, call stopAgentViaBackend, set
// execution.Status to stopped, or publish events.AgentStopped. The execution
// is not stopped -- publishing that event would run the orchestrator's
// handleAgentStopped, which persists a terminal task-session state for a
// session whose agent is still running, corrupting the very state recovery
// depends on. The executors_running row is intentionally left untouched so
// AC-EXECUTORS-SURVIVAL-002's recovery-inventory read still finds it live.
//
// Also deliberately does NOT call client.Close(): closing the client tears
// down the agentctl updates stream, which makes any in-flight SendPrompt's
// stream-reader goroutine observe a disconnect and report it through the
// same error path a genuine agent crash uses (handleInitialPromptFailure /
// handleErrorEvent) -- persisting the executors_running row as failed out
// from under the very read this function's contract promises to leave
// untouched, and racing RemoveExecution below to do it. Simply dropping the
// local reference lets this backend's process exit (moments later, in the
// same shutdown) reclaim the socket without disturbing the still-running
// agentctl instance or its live stream.
func (m *Manager) detachAgentExecution(executionID string, execution *AgentExecution, stopWatch *stopWaitWatch) error {
	stopWatch.advance(stopWaitDetachClient)
	execution.agentctlLifecycleMu.Lock()
	execution.detachAgentctlClient()
	execution.agentctlLifecycleMu.Unlock()

	stopWatch.advance(stopWaitRemove)
	execution.EndSessionSpan()
	m.RemoveExecution(executionID)
	m.clearRemoteStatus(execution.SessionID)

	m.logger.Info("detached agent execution for survivable backend shutdown; instance left running",
		zap.String("execution_id", executionID),
		zap.String("session_id", execution.SessionID),
		zap.String("task_id", execution.TaskID),
		zap.Stringer("runtime", execution.RuntimeName))

	return nil
}

// releaseAdoptedPeerTransport closes only the client this attempt opened. It
// never sends Stop, so the selected peer keeps its process, journal, and MCP
// claims for the next authenticated attempt or an explicit Stop.
func releaseAdoptedPeerTransport(execution *AgentExecution) {
	if execution == nil {
		return
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	if client != nil {
		client.Close()
	}
	releaseClient()
}

func (m *Manager) stopExecutionAgentctl(
	ctx context.Context,
	executionID string,
	execution *AgentExecution,
	force bool,
) bool {
	execution.agentctlLifecycleMu.Lock()
	defer execution.agentctlLifecycleMu.Unlock()
	client := execution.currentAgentCtlClient() // protected by agentctlLifecycleMu
	if client == nil {
		return false
	}
	defer client.Close()
	if force {
		return false
	}
	if err := client.Stop(ctx); err != nil {
		// During shutdown the instance may already be stopping through another
		// lifecycle path, so a failed HTTP call is expected.
		if m.IsShuttingDown() {
			m.logger.Debug("failed to stop agent via agentctl",
				zap.String("execution_id", executionID), zap.Error(err))
		} else {
			m.logger.Warn("failed to stop agent via agentctl",
				zap.String("execution_id", executionID), zap.Error(err))
		}
		return true
	}
	return false
}

// StopBySessionID stops the agent for a specific session
func (m *Manager) StopBySessionID(ctx context.Context, sessionID string, force bool) error {
	if pending := m.pendingRemoteRecoveryForSession(sessionID); pending != nil && pending.record != nil {
		return m.StopAgent(ctx, pending.record.AgentExecutionID, force)
	}
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		if row := m.liveStandaloneExecutionRow(ctx, sessionID); row != nil {
			return m.StopAgent(ctx, row.AgentExecutionID, force)
		}
		return fmt.Errorf("no agent running for session %q", sessionID)
	}

	return m.StopAgent(ctx, execution.ID, force)
}

// RestartAgentProcess stops the agent subprocess and starts a fresh one, clearing the agent's
// conversation context. For ACP agents this restarts via agentctl with a new ACP session.
// For passthrough (TUI) agents this kills the PTY process and relaunches without --resume.
func (m *Manager) RestartAgentProcess(ctx context.Context, executionID string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	ctx, err := m.sessionManager.admitExecutorPrompt(ctx, execution)
	if err != nil {
		return err
	}
	execution.remoteInstanceLifecycleMu.Lock()
	defer execution.remoteInstanceLifecycleMu.Unlock()
	if current, currentExists := m.executionStore.Get(executionID); !currentExists || current != execution {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	operationRelease, err := execution.acquireContextResetExclusive(ctx)
	if err != nil {
		return err
	}
	defer operationRelease()
	err = m.restartAgentProcess(ctx, executionID, nil)
	if err != nil {
		execution.finishContextResetRecovery(false, err.Error())
		return err
	}
	execution.finishContextResetRecovery(true, "")
	return nil
}

// restartAgentProcess restarts an ACP process. When runtimeConfigOverride is
// supplied, it is the immutable pre-reset snapshot and must be used instead of
// reading state again after ResetAgentContext has cleared the old catalog.
func (m *Manager) restartAgentProcess(
	ctx context.Context,
	executionID string,
	runtimeConfigOverride *models.SessionRuntimeConfig,
	preserveNativeConversation ...bool,
) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	preserveNative := len(preserveNativeConversation) > 0 && preserveNativeConversation[0]
	nativeSessionID := execution.ACPSessionID()

	releaseAdmission, err := m.executionPolicy.Admit(executionPolicyType(execution))
	if err != nil {
		return err
	}
	defer releaseAdmission()

	// Passthrough agents: kill PTY and relaunch fresh (no --resume).
	if execution.PassthroughProcessID != "" {
		return m.restartPassthroughProcess(ctx, execution)
	}

	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		return fmt.Errorf("execution %q has no agentctl client", executionID)
	}
	releaseClient()

	preparation, err := m.prepareAgentRestart(ctx, execution, runtimeConfigOverride)
	if err != nil {
		return err
	}
	preserveNative = preserveNative && preparation.profileInfo != nil &&
		preparation.profileInfo.NativeSessionResume
	if preserveNative && (nativeSessionID == "" || !execution.isSessionInitialized()) {
		return fmt.Errorf("cannot resume interrupted conversation without native session identity")
	}
	if err := client.ValidateLaunchWrapper(ctx, preparation.commands.wrapper); err != nil {
		return err
	}

	if runtime := preparation.agentConfig.Runtime(); runtime != nil {
		if err := m.prepareCursorMCPAuth(execution, preparation.profileInfo, execution.ExecutorType, runtime.ProjectMCPStrategy); err != nil {
			return err
		}
	}
	if preparation.profileInfo != nil {
		_ = m.executionStore.WithLock(executionID, func(current *AgentExecution) {
			if preparation.profileInfo.ProfileID != "" {
				current.ExecutionProfileID = preparation.profileInfo.ProfileID
			}
			current.CopilotSelectedPlugins = append([]string{}, preparation.profileInfo.CopilotSelectedPlugins...)
		})
	}
	operation, err := m.prepareExecutionMCP(ctx, execution, preparation.agentConfig)
	if err != nil {
		return fmt.Errorf("resolve MCP config for restart: %w", err)
	}

	execution.beginStartupAttemptPreservingIdentity()

	// 1. Close WebSocket streams (updates + workspace). Use per-stream Close
	// methods rather than client.Close — the latter is a terminal drain
	// barrier that flips the client into a closed state and would block
	// every StreamUpdates/StreamWorkspace call that this same restart path
	// makes a few lines below.
	client, releaseClient = execution.AcquireAgentCtlClient()
	if client == nil {
		return fmt.Errorf("execution %q has no agentctl client", executionID)
	}
	client.CloseUpdatesStream()
	client.CloseWorkspaceStream()
	releaseClient()

	// 2. Stop the agent subprocess for a fresh restart. Native-interrupt
	// recovery already stopped it and only reopens the same provider process.
	if !preserveNative {
		m.stopAgentProcessForRestart(ctx, execution)
	}

	// 3. Reset execution state after the replacement command has been validated.
	if preserveNative {
		m.resetAgentRestartStatePreservingNative(executionID, preparation)
	} else {
		m.resetAgentRestartState(executionID, preparation)
	}

	// 4. Wait for agentctl to be ready (it should still be running)
	client, releaseClient = execution.AcquireAgentCtlClient()
	if client == nil {
		return fmt.Errorf("execution %q has no agentctl client", executionID)
	}
	err = client.WaitForReady(ctx, 30*time.Second)
	releaseClient()
	if err != nil {
		m.updateExecutionError(executionID, "agentctl not ready after restart: "+err.Error())
		return fmt.Errorf("agentctl not ready after restart: %w", err)
	}

	// 5. Reconfigure and start new agent subprocess
	var configureErr error
	if preparation.copilotPluginArgsPrepared {
		_, configureErr = m.configureAndStartAgentWithPreparedArgs(ctx, execution, preparation.copilotPluginArgs)
	} else {
		_, configureErr = m.configureAndStartAgentWithMCP(ctx, execution, preparation.agentConfig, operation)
	}
	if configureErr != nil {
		m.updateExecutionError(executionID, "failed to restart agent: "+configureErr.Error())
		return fmt.Errorf("failed to restart agent: %w", configureErr)
	}

	// 6. Wait for agent process to initialize
	client, releaseClient = execution.AcquireAgentCtlClient()
	if client == nil {
		return fmt.Errorf("execution %q has no agentctl client", executionID)
	}
	err = client.WaitForReady(ctx, 10*time.Second)
	releaseClient()
	if err != nil {
		m.logger.Warn("agent process slow to initialize after restart, continuing",
			zap.String("execution_id", executionID),
			zap.Error(err))
	}

	if preserveNative {
		if err := m.resumeACPSessionAfterAgentStartedInterrupt(
			operation.context(ctx), execution, preparation.agentConfig, operation.servers, nativeSessionID,
		); err != nil {
			m.updateExecutionError(executionID, "failed to resume interrupted agent conversation: "+err.Error())
			return fmt.Errorf("failed to resume interrupted agent conversation: %w", err)
		}
	} else if err := m.initializeACPSessionForRestart(
		operation.context(ctx), execution, preparation.agentConfig, operation.servers,
	); err != nil {
		m.updateExecutionError(executionID, "failed to initialize ACP session after restart: "+err.Error())
		return fmt.Errorf("failed to initialize ACP session after restart: %w", err)
	}

	if !cacheFreshSessionModelState(execution) &&
		(preparation.runtimeConfig.Model != "" || len(preparation.runtimeConfig.ConfigOptions) > 0) {
		waitForFreshSessionModelState(ctx, m.logger, execution)
	}
	if err := m.restoreSessionRuntimeConfig(ctx, execution, execution.ACPSessionID(), preparation.runtimeConfig); err != nil {
		m.updateExecutionError(executionID, "failed to restore session runtime configuration after restart: "+err.Error())
		return fmt.Errorf("failed to restore session runtime configuration after restart: %w", err)
	}
	// The replacement's launch phase ends once its fresh session is configured,
	// as it does for a launch, so it is live for prompts, settings and catalogs.
	execution.setSessionInitialized(true)
	if err := m.updateStatusAndPersist(ctx, execution.ID, v1.AgentStatusReady); err != nil {
		m.updateExecutionError(executionID, "failed to mark restarted agent ready: "+err.Error())
		return fmt.Errorf("failed to mark restarted agent ready: %w", err)
	}
	if !preserveNative {
		m.eventPublisher.PublishAgentEvent(ctx, events.AgentBootReady, execution)
	} else {
		// Preserve-native replacement dispatches the prompt before the
		// orchestrator can treat the new session as idle. Publish boot-ready
		// asynchronously so an in-memory handler cannot re-acquire the
		// session's cancellation guard while replacement dispatch owns it.
		payload := newAgentEventPayload(execution)
		if attemptID := ResumeAttemptIDFromContext(ctx); attemptID != "" {
			payload.AttemptID = attemptID
		}
		go func() {
			_ = m.eventPublisher.publishAgentEventPayload(context.Background(), events.AgentBootReady, payload)
		}()
	}
	m.requestBackgroundSessionMCPReconfiguration(context.WithoutCancel(ctx), execution.SessionID)

	if preserveNative {
		m.logger.Info("agent process resumed interrupted native conversation",
			zap.String("execution_id", executionID),
			zap.String("session_id", execution.SessionID),
			zap.String("native_session_id", execution.ACPSessionID()))
	} else {
		m.logger.Info("agent process restarted with fresh context",
			zap.String("execution_id", executionID),
			zap.String("session_id", execution.SessionID),
			zap.String("new_acp_session_id", execution.ACPSessionID()))
		m.eventPublisher.PublishAgentEvent(ctx, events.AgentContextReset, execution)
	}
	return nil
}

func (m *Manager) stopAgentProcessForRestart(ctx context.Context, execution *AgentExecution) {
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return
	}
	if err := client.Stop(ctx); err != nil {
		m.logger.Warn("failed to stop agent subprocess during restart",
			zap.String("execution_id", execution.ID),
			zap.Error(err))
		// Continue — the process may already be stopped
	}
}

type agentRestartPreparation struct {
	agentConfig               agents.Agent
	profileInfo               *AgentProfileInfo
	commands                  agentCommands
	runtimeConfig             models.SessionRuntimeConfig
	copilotPluginArgs         []string
	copilotPluginArgsPrepared bool
	runtimeEnvironment        map[string]string
}

// prepareAgentRestart builds and validates the replacement before touching the current process.
func (m *Manager) prepareAgentRestart(
	ctx context.Context,
	execution *AgentExecution,
	runtimeConfigOverride *models.SessionRuntimeConfig,
) (agentRestartPreparation, error) {
	m.logger.Info("restarting agent process for context reset",
		zap.String("execution_id", execution.ID),
		zap.String("task_id", execution.TaskID),
		zap.String("session_id", execution.SessionID))

	agentConfig, profileInfo, err := m.getAgentConfigAndProfileForExecution(ctx, execution)
	if err != nil {
		return agentRestartPreparation{}, fmt.Errorf("failed to get agent config for restart: %w", err)
	}
	commands, err := m.buildFreshAgentCommandWithProfile(ctx, execution, agentConfig, profileInfo)
	if err != nil {
		return agentRestartPreparation{}, fmt.Errorf("failed to rebuild agent command for restart: %w", err)
	}
	var copilotPluginArgs []string
	var runtimeEnvironment map[string]string
	copilotPluginArgsPrepared := agentConfig.ID() == agents.CopilotACPAgentID
	if copilotPluginArgsPrepared {
		runtimeEnvironment, err = m.copilotPluginPreflightEnvironment(ctx, execution, profileInfo)
		if err != nil {
			return agentRestartPreparation{}, fmt.Errorf("failed to prepare agent environment for reset: %w", err)
		}
		var selected []string
		if profileInfo != nil {
			selected = profileInfo.CopilotSelectedPlugins
		}
		copilotPluginArgs, err = m.prepareCopilotPluginArgsForSelection(
			ctx, execution, runtimeEnvironment, commands.args, commands.wrapper, selected,
		)
		if err != nil {
			return agentRestartPreparation{}, err
		}
		copilotPluginArgs = append([]string{}, copilotPluginArgs...)
	}
	var runtimeConfig models.SessionRuntimeConfig
	if runtimeConfigOverride == nil {
		runtimeConfig = m.captureSessionRuntimeConfigForReset(ctx, execution)
	} else {
		runtimeConfig = cloneSessionRuntimeConfig(*runtimeConfigOverride)
	}
	return agentRestartPreparation{
		agentConfig:               agentConfig,
		profileInfo:               profileInfo,
		commands:                  commands,
		runtimeConfig:             runtimeConfig,
		copilotPluginArgs:         copilotPluginArgs,
		copilotPluginArgsPrepared: copilotPluginArgsPrepared,
		runtimeEnvironment:        runtimeEnvironment,
	}, nil
}

func cloneSessionRuntimeConfig(config models.SessionRuntimeConfig) models.SessionRuntimeConfig {
	return models.SessionRuntimeConfig{
		Model:         config.Model,
		Mode:          config.Mode,
		ConfigOptions: maps.Clone(config.ConfigOptions),
	}
}

func (m *Manager) resetAgentRestartState(executionID string, preparation agentRestartPreparation) {
	commands := preparation.commands
	if execution, exists := m.executionStore.Get(executionID); exists && execution.contextResetFencedState() {
		// The old reset outcome is fenced until this explicit restart owns the
		// replacement. Streams are closed before this state reset, so setup
		// events from the new process may be admitted while the fence remains in
		// place; finishContextResetRecovery clears it only after restart success.
		execution.beginContextResetRecovery()
	}
	_ = m.executionStore.WithLock(executionID, func(exec *AgentExecution) {
		exec.setACPSessionID("")
		exec.Status = v1.AgentStatusStarting
		exec.ErrorMessage = ""
		exec.needsResumeContext = false
		exec.resumeContextInjected = false
		exec.setSessionInitialized(false)
		exec.SetModelState(nil)
		exec.AgentCommand = commands.initial
		exec.ContinueCommand = commands.continue_
		exec.AgentArgs = commands.args
		exec.ContinueArgs = commands.continueArgs
		exec.LaunchWrapper = commands.wrapper
		exec.OpenCodeRuntime = commands.openCodeRuntime
		exec.catalogSavedSource.Store(&commands.catalogSavedSource)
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

func (m *Manager) resetAgentRestartStatePreservingNative(
	executionID string,
	preparation agentRestartPreparation,
) {
	commands := preparation.commands
	_ = m.executionStore.WithLock(executionID, func(exec *AgentExecution) {
		exec.Status = v1.AgentStatusStarting
		exec.ErrorMessage = ""
		exec.needsResumeContext = false
		exec.resumeContextInjected = false
		exec.SetModelState(nil)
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

// initializeACPSessionForRestart connects streams and creates a new ACP session without
// sending an initial prompt. The caller (workflow processOnEnter) handles prompting separately.
func (m *Manager) initializeACPSessionForRestart(
	ctx context.Context,
	execution *AgentExecution,
	agentConfig agents.Agent,
	mcpServers []agentctltypes.McpServer,
) error {
	setup, revision, captured := capturedMCPSetup(ctx)
	mcpStartupGeneration := execution.startupAttemptSnapshot()
	// Connect WebSocket streams
	if m.streamManager != nil {
		if err := m.streamManager.ConnectAllAndWait(ctx, execution); err != nil {
			return err
		}
	}

	// Initialize ACP session (always session/new since ACPSessionID was cleared)
	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		releaseClient()
		return fmt.Errorf("agentctl client is unavailable")
	}
	result, err := m.sessionManager.InitializeSessionWithDirectories(
		ctx,
		execution,
		client,
		agentConfig,
		"", // empty — force session/new
		execution.WorkspacePath,
		mcpServers,
		execution.ProjectWritableRoots,
	)
	releaseClient()
	if err != nil {
		return fmt.Errorf("ACP session initialization failed: %w", err)
	}

	execution.setACPSessionID(result.SessionID)
	if captured {
		execution.withStartupAttempt(mcpStartupGeneration, func(string) {
			m.recordAcceptedMCPSetupOperation(ctx, execution, setup, revision, result.AttachmentAttemptID)
		})
	}

	if m.sessionManager.eventPublisher != nil {
		m.sessionManager.eventPublisher.PublishACPSessionCreatedWithAttempt(
			execution, result.SessionID, ResumeAttemptIDFromContext(ctx),
		)
	}

	return nil
}

// GetExecution returns an agent execution by ID.
//
// Returns (execution, true) if found, or (nil, false) if not found.
// The returned execution pointer should not be modified directly - use the Manager's
// methods to update execution state (MarkReady, MarkCompleted, UpdateStatus).
//
// Thread-safe: Can be called concurrently from multiple goroutines.
func (m *Manager) GetExecution(executionID string) (*AgentExecution, bool) {
	return m.executionStore.Get(executionID)
}

// DurableDeliveryCapabilityForExecution returns the capability advertised by
// the active agentctl peer. The boolean preserves the distinction between a
// legacy peer and a peer that explicitly reported a storage problem.
func (m *Manager) DurableDeliveryCapabilityForExecution(
	ctx context.Context,
	executionID string,
) (DurableDeliveryCapability, bool) {
	execution, exists := m.executionStore.Get(executionID)
	if !exists || execution == nil {
		return DurableDeliveryCapability{}, false
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return DurableDeliveryCapability{}, false
	}
	if status, err := client.GetDeliveryStatus(ctx, execution.DeliveryStreamID); err == nil && status != nil {
		capability := status.StorageCapability
		return DurableDeliveryCapability{
			Version: capability.Version, Durable: capability.Durable,
			Unresolved: capability.Unresolved, Reason: capability.Reason,
		}, true
	}
	capability, advertised := client.DurableDeliveryCapability()
	if !advertised {
		return DurableDeliveryCapability{}, false
	}
	if capability.Durable {
		capability.Unresolved = true
		if capability.Reason == "" {
			capability.Reason = "delivery_status_unavailable"
		}
	}
	return DurableDeliveryCapability{
		Version: capability.Version, Durable: capability.Durable,
		Unresolved: capability.Unresolved, Reason: capability.Reason,
	}, true
}

// GetExecutionBySessionID returns the agent execution for a session from the in-memory store only.
//
// Returns (execution, true) if found, or (nil, false) if not found.
// A session can have at most one active execution at a time. If a session exists
// but has no active execution, this returns (nil, false).
//
// For workspace-oriented operations that need restart recovery,
// use GetOrEnsureExecution instead.
//
// Thread-safe: Can be called concurrently from multiple goroutines.
func (m *Manager) GetExecutionBySessionID(sessionID string) (*AgentExecution, bool) {
	return m.executionStore.GetBySessionID(sessionID)
}

// ErrNoActiveAnswerExecution means no live execution currently owns the
// answering session. Callers treat it as a retryable materialization failure;
// detached answers materialize through their resume prompt instead.
var ErrNoActiveAnswerExecution = errors.New("no active execution for answer attachments")

// MaterializeAnswerAttachments streams already-claimed answer files into the
// session's current execution without starting or steering a prompt. It is
// only valid for a live waiter whose execution still owns the session.
func (m *Manager) MaterializeAnswerAttachments(
	ctx context.Context,
	sessionID string,
	attachments []v1.MessageAttachment,
) ([]v1.MessageAttachment, error) {
	if len(attachments) == 0 {
		return attachments, nil
	}
	execution, err := m.activeAnswerAttachmentExecution(sessionID)
	if err != nil {
		return nil, err
	}
	if m.sessionManager == nil {
		return nil, errors.New("answer attachment runtime is unavailable")
	}
	executionID := execution.ID
	taskID := execution.TaskID
	materialized, err := m.sessionManager.materializeAttachments(ctx, execution, attachments)
	if err != nil {
		return nil, err
	}
	if err := m.verifyAnswerAttachmentExecutionCurrent(executionID, taskID, sessionID); err != nil {
		return nil, err
	}
	for _, attachment := range materialized {
		if attachment.AttachmentID != "" && strings.TrimSpace(attachment.Path) == "" {
			return nil, fmt.Errorf("attachment %q has no readable executor path", attachment.AttachmentID)
		}
	}
	return materialized, nil
}

func (m *Manager) activeAnswerAttachmentExecution(sessionID string) (*AgentExecution, error) {
	execution, ok := m.GetExecutionBySessionID(sessionID)
	if !ok || execution == nil || execution.ID == "" ||
		execution.SessionID != sessionID || execution.ACPSessionID() == "" {
		return nil, ErrNoActiveAnswerExecution
	}
	return execution, nil
}

func (m *Manager) verifyAnswerAttachmentExecutionCurrent(
	executionID, taskID, sessionID string,
) error {
	current, stillCurrent := m.executionStore.GetBySessionID(sessionID)
	if !stillCurrent || current == nil || current.ID != executionID ||
		current.TaskID != taskID || current.SessionID != sessionID {
		return fmt.Errorf("answer attachment execution changed during transfer")
	}
	return nil
}

// ResolveTaskEnvironmentID returns the task environment ID for a session.
// User shell resources must be environment-scoped; missing mappings are
// lifecycle errors and must not be converted into session-scoped shell state.
func (m *Manager) ResolveTaskEnvironmentID(ctx context.Context, sessionID string) (string, error) {
	if sessionID == "" {
		return "", fmt.Errorf("session_id is required")
	}
	if exec, ok := m.executionStore.GetBySessionID(sessionID); ok {
		if exec.TaskEnvironmentID != "" {
			return exec.TaskEnvironmentID, nil
		}
		return "", fmt.Errorf("session %s has no task environment ID", sessionID)
	}
	if m.workspaceInfoProvider == nil {
		return "", fmt.Errorf("workspace info provider not configured")
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, "", sessionID)
	if err != nil {
		return "", fmt.Errorf("failed to resolve task environment for session %s: %w", sessionID, err)
	}
	if info == nil || info.TaskEnvironmentID == "" {
		return "", fmt.Errorf("session %s has no task environment ID", sessionID)
	}
	return info.TaskEnvironmentID, nil
}

// IsRemoteSession checks whether a session is associated with a remote executor
// (e.g., sprites). It first checks the in-memory execution store, then falls back
// to the database via WorkspaceInfoProvider. This is useful when the execution
// hasn't been recreated yet after a backend restart.
func (m *Manager) IsRemoteSession(ctx context.Context, sessionID string) bool {
	// Check in-memory execution first (fast path).
	if execution, exists := m.executionStore.GetBySessionID(sessionID); exists {
		if execution.RuntimeName == executor.NameSprites || execution.RuntimeName == executor.NamePluginRemote {
			return true
		}
		return execution.metadataBool(MetadataKeyIsRemote)
	}

	// Fall back to database records (post-restart, execution not yet recreated).
	if m.workspaceInfoProvider == nil {
		return false
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, "", sessionID)
	if err != nil || info == nil {
		return false
	}
	if models.IsRemoteExecutorType(models.ExecutorType(info.ExecutorType)) {
		return true
	}
	// Backwards compatibility: old records may only have RuntimeName set.
	return info.RuntimeName == executor.NameSprites || info.RuntimeName == executor.NameRemoteDocker ||
		info.RuntimeName == executor.NamePluginRemote
}

// ShouldUseContainerShell checks whether a session's shell should run inside a container/sandbox
// (via agentctl) rather than on the host. This is true for Docker, Sprites, and remote executors.
// It first checks the in-memory execution store, then falls back to the database.
func (m *Manager) ShouldUseContainerShell(ctx context.Context, sessionID string) bool {
	// Check in-memory execution first (fast path).
	if execution, exists := m.executionStore.GetBySessionID(sessionID); exists {
		// Docker and Sprites executors run shells inside the container/sandbox
		if execution.RuntimeName == executor.NameDocker ||
			execution.RuntimeName == executor.NameSprites ||
			execution.RuntimeName == executor.NamePluginRemote {
			return true
		}
		return execution.metadataBool(MetadataKeyIsRemote)
	}

	// Fall back to database records (post-restart, execution not yet recreated).
	if m.workspaceInfoProvider == nil {
		return false
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, "", sessionID)
	if err != nil || info == nil {
		return false
	}
	if models.IsContainerizedExecutorType(models.ExecutorType(info.ExecutorType)) {
		return true
	}
	// Backwards compatibility: old records may only have RuntimeName set.
	return info.RuntimeName == executor.NameDocker ||
		info.RuntimeName == executor.NameSprites ||
		info.RuntimeName == executor.NameRemoteDocker ||
		info.RuntimeName == executor.NamePluginRemote
}

// GetAvailableCommandsForSession returns the available slash commands for a session.
// Returns nil if the session doesn't exist or has no commands stored.
//
// Thread-safe: Can be called concurrently from multiple goroutines.
func (m *Manager) GetAvailableCommandsForSession(sessionID string) []streams.AvailableCommand {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil
	}
	return execution.GetAvailableCommands()
}

// GetModeStateForSession returns the cached session mode state.
// Returns nil if the session has no execution or no mode state cached.
func (m *Manager) GetModeStateForSession(sessionID string) *CachedModeState {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil
	}
	return execution.GetModeState()
}

// GetModelStateForSession returns the cached session model state.
// Returns nil if the session has no execution or no model state cached.
func (m *Manager) GetModelStateForSession(sessionID string) *CachedModelState {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil
	}
	return execution.GetModelState()
}

// ListExecutions returns all currently tracked agent executions.
//
// Returns a snapshot of all executions in memory at the time of call. The returned slice
// contains pointers to execution objects that may be modified by other goroutines after
// this method returns. Do not modify execution state directly - use Manager methods instead.
//
// The list includes executions in all states:
//   - Starting (process launching, agentctl initializing)
//   - Running (actively processing prompts)
//   - Ready (waiting for user input)
//   - Completed/Failed (finished but not yet removed)
//
// Thread-safe: Can be called concurrently. Returns a new slice on each call.
//
// Typical usage: Status endpoints, debugging, cleanup loops.
func (m *Manager) ListExecutions() []*AgentExecution {
	return m.executionStore.List()
}

const agentStartupLivenessGrace = 75 * time.Second

// ProbeAgentRunningForSession checks if an agent process is running or
// starting for a session and reports probe failures to the caller.
//
// For passthrough sessions (direct PTY mode), it checks whether the PTY process is alive
// in the InteractiveRunner. For ACP sessions, it probes agentctl's status endpoint.
//
// A successful probe returns true if:
//   - Passthrough process is alive in the InteractiveRunner
//   - Agent status is "running" (actively processing prompts)
//   - Agent status is "starting" (process launched but not yet ready)
//
// A successful probe returns false if:
//   - No execution exists for this session
//   - Passthrough process ID is set but process is not alive
//   - Agent is in any other state (stopped, failed, etc.)
//
// An unavailable agentctl client or interactive runner is returned as an error.
// Status failures remain errors unless the owning runtime confirms that its
// agentctl process is absent.
func (m *Manager) ProbeAgentRunningForSession(ctx context.Context, sessionID string) (bool, error) {
	// First check if we have an execution tracked for this session
	execution, exists := m.GetExecutionBySessionID(sessionID)
	if !exists {
		return false, nil
	}

	// Launch registers the execution before agentctl is guaranteed to answer
	// status requests. During that bounded boot window, a failed status probe
	// means "not ready yet", not "stale". Treat the execution-store STARTING
	// state as live long enough to cover StartAgentProcess's 60-second agentctl
	// readiness deadline; after the grace expires, normal probing allows stale
	// starting entries to be reaped.
	if execution.Status == v1.AgentStatusStarting &&
		!execution.StartedAt.IsZero() &&
		time.Since(execution.StartedAt) <= agentStartupLivenessGrace {
		return true, nil
	}

	// Passthrough sessions run as direct PTY processes via InteractiveRunner,
	// bypassing agentctl's ACP protocol. Check the process directly.
	if execution.PassthroughProcessID != "" {
		if runner := m.passthroughRunnerForExecution(execution); runner != nil {
			return runner.IsProcessReadyOrPending(execution.PassthroughProcessID), nil
		}
		return false, fmt.Errorf("interactive runner is unavailable")
	}

	// Probe agentctl status to verify the agent process is running
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return false, fmt.Errorf("agentctl client is unavailable")
	}

	status, err := client.GetStatus(ctx)
	if err != nil {
		if m.confirmAgentctlAbsent(ctx, execution) {
			return false, nil
		}
		m.logger.Debug("failed to get agentctl status",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return false, err
	}

	return status.IsAgentRunning(), nil
}

// IsAgentRunningForSession preserves the legacy boolean probe for callers
// that do not need to distinguish a dead process from an unavailable probe.
func (m *Manager) IsAgentRunningForSession(ctx context.Context, sessionID string) bool {
	running, _ := m.ProbeAgentRunningForSession(ctx, sessionID)
	return running
}

// IsAgentReadyForPrompt reports whether the session can accept an ACP prompt
// immediately. A process can be "running" while its update stream is still
// reconnecting after resume; PromptAgent needs the stream-backed request path.
func (m *Manager) IsAgentReadyForPrompt(ctx context.Context, sessionID string) bool {
	execution, exists := m.GetExecutionBySessionID(sessionID)
	if !exists {
		return false
	}

	if execution.PassthroughProcessID != "" || execution.IsPassthrough {
		return m.IsAgentRunningForSession(ctx, sessionID)
	}

	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if execution.Status != v1.AgentStatusReady || client == nil {
		return false
	}
	if !execution.isSessionInitialized() || execution.ACPSessionID() == "" {
		return false
	}

	return client.HasAgentStream()
}

func (m *Manager) RecoverAgentPromptStream(ctx context.Context, sessionID string) error {
	execution, exists := m.GetExecutionBySessionID(sessionID)
	if !exists {
		return fmt.Errorf("session %q has no execution: %w", sessionID, ErrExecutionNotFound)
	}
	return m.recoverAgentPromptStream(ctx, execution)
}

func (m *Manager) recoverAgentPromptStream(ctx context.Context, execution *AgentExecution) error {
	client, releaseClient := execution.AcquireAgentCtlClient()
	if execution.PassthroughProcessID != "" || execution.IsPassthrough {
		releaseClient()
		return nil
	}
	if client == nil {
		releaseClient()
		if execution.DeliveryMode == DurableDeliveryV1 && execution.deliverySubmissionIDSnapshot() != "" {
			return ErrDeliveryTransportUnavailable
		}
		return nil
	}
	// InitializeAndPrompt owns the first updates stream. Starting a recovery
	// stream before ACP initialization finishes creates competing consumers and
	// can split one prompt's events across them.
	if !execution.isSessionInitialized() || execution.ACPSessionID() == "" {
		releaseClient()
		return nil
	}
	if execution.DeliveryMode == DurableDeliveryV1 && execution.deliverySubmissionIDSnapshot() != "" {
		releaseClient()
		if m.streamManager == nil {
			return fmt.Errorf("stream manager is not configured")
		}
		return m.streamManager.ReconcileAgentDelivery(ctx, execution).AsError()
	}
	if client.HasAgentStream() {
		releaseClient()
		return m.restoreExecutionAfterStreamRecovery(ctx, execution)
	}
	releaseClient()
	return m.reconnectAgentPromptStream(ctx, execution)
}

func (m *Manager) reconnectAgentPromptStream(ctx context.Context, execution *AgentExecution) error {
	if m.streamManager == nil {
		return fmt.Errorf("stream manager is not configured")
	}

	ready := make(chan struct{})
	// Prompt recovery is reached through the per-session prompt path. Avoid a
	// broader reconnect registry here; HasAgentStream above covers steady state.
	m.streamManager.connectUpdatesStreamAsync(execution, ready)
	select {
	case <-ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		return fmt.Errorf("agentctl client is unavailable")
	}
	hasAgentStream := client.HasAgentStream()
	releaseClient()
	if !hasAgentStream {
		return fmt.Errorf("agent stream not connected")
	}
	return m.restoreExecutionAfterStreamRecovery(ctx, execution)
}

func (m *Manager) restoreExecutionAfterStreamRecovery(ctx context.Context, execution *AgentExecution) error {
	if execution.Status == v1.AgentStatusFailed && execution.FailureCode != durableDeliveryUncertainFailureCode &&
		execution.FailureCode != durableDeliveryReconnectingFailureCode &&
		execution.isSessionInitialized() && execution.ACPSessionID() != "" {
		return m.restoreRecoveredFailedExecution(ctx, execution)
	}
	return nil
}

func (m *Manager) restoreRecoveredFailedExecution(ctx context.Context, execution *AgentExecution) error {
	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		releaseClient()
		return fmt.Errorf("agentctl client is unavailable")
	}
	status, err := client.GetStatus(ctx)
	// The lease covers only the status read. Marking the execution ready takes
	// the execution store lock and persists the row, which must not run while
	// this execution's client lease is held.
	releaseClient()
	if err != nil {
		return fmt.Errorf("failed to verify agent status after stream recovery: %w", err)
	}
	if !status.IsAgentRunning() {
		return fmt.Errorf("agent process is not running after stream recovery: %s", status.AgentStatus)
	}
	if err := m.markBootReadyFromFailed(ctx, execution.ID); err != nil {
		return err
	}
	return nil
}

// UpdateStatus updates the status of an execution
func (m *Manager) UpdateStatus(executionID string, status v1.AgentStatus) error {
	return m.updateStatusAndPersist(context.Background(), executionID, status)
}

func (m *Manager) updateStatusAndPersist(ctx context.Context, executionID string, status v1.AgentStatus) error {
	var updated *AgentExecution
	if err := m.executionStore.WithLock(executionID, func(execution *AgentExecution) {
		execution.Status = status
		updated = execution
	}); err != nil {
		if errors.Is(err, ErrExecutionNotFound) {
			return fmt.Errorf("execution %q not found", executionID)
		}
		return err
	}

	m.logger.Debug("updated execution status",
		zap.String("execution_id", executionID),
		zap.String("status", string(status)))

	if updated != nil {
		m.persistExecutorRunning(context.WithoutCancel(ctx), updated)
	}
	return nil
}

// BeginPrompt advances prompt ownership and marks the execution running before dispatch.
func (m *Manager) BeginPrompt(executionID string) (uint64, error) {
	generation, err := m.executionStore.BeginPrompt(executionID)
	if err != nil {
		if errors.Is(err, ErrExecutionNotFound) {
			return 0, fmt.Errorf("execution %q not found", executionID)
		}
		return 0, err
	}

	if updated, exists := m.executionStore.Get(executionID); exists {
		m.persistExecutorRunning(context.Background(), updated)
	}
	return generation, nil
}

// OwnsPromptGeneration reports whether a ready event's immutable execution and
// prompt generation still identify the lifecycle prompt active for sessionID.
func (m *Manager) OwnsPromptGeneration(sessionID, executionID string, generation uint64) bool {
	return m.executionStore.OwnsPromptGeneration(sessionID, executionID, generation)
}

// OwnsPromptActivity reports whether a stall snapshot still belongs to the
// active prompt and no genuine event arrived after the snapshot was captured.
func (m *Manager) OwnsPromptActivity(
	sessionID, executionID string,
	generation, activityEpoch uint64,
) bool {
	return m.executionStore.OwnsPromptActivity(sessionID, executionID, generation, activityEpoch)
}

// GetPromptGenerationForSession returns the generation currently owned by the
// active prompt for sessionID. Orchestrator cancellation uses this together
// with the execution and turn IDs to reject stale terminal events while the
// lifecycle manager waits for an acknowledged cancel to settle.
func (m *Manager) GetPromptGenerationForSession(ctx context.Context, sessionID string) (uint64, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return 0, fmt.Errorf("%w: %s", ErrNoExecutionForSession, sessionID)
	}
	if err := execution.promptLifecycleMu.LockContext(ctx); err != nil {
		return 0, err
	}
	defer execution.promptLifecycleMu.Unlock()
	return execution.promptGeneration, nil
}

// AcknowledgeRetainedPromptFailure releases successor admission only after the
// durable owner has settled this exact failed turn and its completion waiter
// has observed the error outcome.
func (m *Manager) AcknowledgeRetainedPromptFailure(executionID string, generation uint64) bool {
	if m == nil || executionID == "" || generation == 0 || m.executionStore == nil {
		return false
	}
	execution, exists := m.executionStore.Get(executionID)
	if !exists || execution == nil {
		return false
	}
	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()
	current, exists := m.executionStore.Get(executionID)
	if !exists || current != execution || execution.promptGeneration != generation ||
		execution.promptSettlementGeneration != generation {
		return false
	}
	execution.promptSettlementAcknowledgedGeneration = generation
	if execution.promptSettlementWaiterReleasedGeneration == generation {
		execution.promptSettlementGeneration = 0
		execution.promptSettlementAcknowledgedGeneration = 0
		execution.promptSettlementWaiterReleasedGeneration = 0
	}
	return true
}

// GetPromptActivityForSession returns the execution ID, prompt generation,
// activity epoch, and last-activity timestamp currently owned by sessionID's
// active prompt. Unlike OwnsPromptGeneration/OwnsPromptActivity (which check
// a value someone else already captured), this is the capture step itself —
// for watchdogs that scan for stuck sessions and must snapshot "is anything
// happening right now" on their own, rather than waiting for a stall event to
// carry the values in its payload. lastActivityAt in particular is what lets
// a caller gate on real elapsed inactivity (time.Since(lastActivityAt))
// instead of an epoch comparison across its own scan window, which only
// catches activity that lands during that window and sails through a live
// agent that is simply between events. Returns ErrNoExecutionForSession
// (wrapped) when no execution is tracked for the session.
func (m *Manager) GetPromptActivityForSession(_ context.Context, sessionID string) (executionID string, generation, activityEpoch uint64, lastActivityAt time.Time, err error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return "", 0, 0, time.Time{}, fmt.Errorf("%w: %s", ErrNoExecutionForSession, sessionID)
	}
	lastActivityAt, _, activityEpoch = execution.promptActivitySnapshot()
	return execution.ID, execution.promptGenerationSnapshot(), activityEpoch, lastActivityAt, nil
}

// MarkReady marks an execution as ready for follow-up prompts AFTER A TURN.
// Use MarkBootReady instead when the agent has just initialized and hasn't yet
// processed a turn — orchestrator subscribers rely on the distinction.
//
// This transitions the execution to the "ready" state, indicating the agent has finished
// processing the current prompt and is waiting for user input. Called when:
//   - Agent finishes processing a prompt (via stream completion event)
//   - User cancels an agent turn (to allow new prompts)
//
// State Machine Transitions:
//
//	Running -> Ready (after prompt completion)
//	Any     -> Ready (after cancel)
//
// Publishes events.AgentReady. Returns error if execution not found.
func (m *Manager) MarkReady(executionID string) error {
	return m.markReadyEvent(executionID, events.AgentReady)
}

// MarkBootReady marks a freshly-initialized execution as ready for its first
// prompt. Distinct from MarkReady so the orchestrator can disambiguate boot
// signals from turn-end signals without race-prone flag tracking. Use this
// from session/init paths and post-context-reset; use MarkReady from the
// turn-completion path.
//
// State Machine Transitions:
//
//	Starting -> Ready (after initialization)
//
// Publishes events.AgentBootReady. Returns error if execution not found.
func (m *Manager) MarkBootReady(executionID string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	err := m.markBootReadyForStartup(
		context.Background(), executionID, execution.startupAttemptSnapshot(),
	)
	return err
}

func (m *Manager) markBootReadyForStartup(
	ctx context.Context,
	executionID string,
	startupGeneration uint64,
) error {
	err := m.markReadyEventWithStartupGeneration(
		ctx, executionID, events.AgentBootReady, false, startupGeneration,
		func(execution *AgentExecution) {
			m.finalWorkspaceRefresh(execution, "startup_grace")
			execution.markLifecycleActivity()
		},
		func(execution *AgentExecution) {
			m.setRuntimeInterest(execution.SessionID, false)
			m.releaseActivity(executionActivityKey(execution.ID))
			if err := m.clearIdleSuspensionAfterReady(ctx, execution); err != nil {
				m.logger.Warn("failed to clear idle suspension provenance after agent readiness",
					zap.String("execution_id", execution.ID), zap.String("session_id", execution.SessionID), zap.Error(err))
			}
		},
	)
	return err
}

func (m *Manager) clearIdleSuspensionAfterReady(ctx context.Context, execution *AgentExecution) error {
	store, ok := m.runningWriter.(idleSuspensionInventory)
	if !ok || execution == nil {
		return nil
	}
	running, err := store.GetExecutorRunningBySessionID(ctx, execution.SessionID)
	if err != nil {
		return err
	}
	if running.AgentExecutionID != execution.ID || running.IdleSuspensionState == models.ExecutorIdleSuspensionNone {
		return nil
	}
	if err := store.CompareAndSetExecutorRunningIdleSuspension(
		ctx, execution.SessionID, execution.ID, time.Time{},
		running.IdleSuspensionState, models.ExecutorIdleSuspensionNone,
	); err != nil {
		return err
	}
	execution.idleSuspensionAgentStopped.Store(false)
	return nil
}

// markReadyEvent is the shared body of MarkReady / MarkBootReady — both flip
// the execution to the Ready status and publish their respective event type.
func (m *Manager) markReadyEvent(executionID, eventType string) error {
	return m.markReadyEventWithContext(context.Background(), executionID, eventType, false)
}

func (m *Manager) markBootReadyFromFailed(ctx context.Context, executionID string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	if execution.Status != v1.AgentStatusFailed {
		return nil
	}
	startupGeneration := execution.startupAttemptSnapshot()
	if attemptID := ResumeAttemptIDFromContext(ctx); attemptID != "" {
		var found bool
		startupGeneration, found = execution.startupGenerationForAttemptID(attemptID)
		if !found {
			return fmt.Errorf("execution %q has no startup generation for resume attempt %q", executionID, attemptID)
		}
	}
	err := m.markReadyEventWithStartupGeneration(
		ctx, executionID, events.AgentBootReady, false, startupGeneration,
		func(current *AgentExecution) { current.markLifecycleActivity() }, nil,
	)
	if err != nil {
		return err
	}
	return m.clearIdleSuspensionAfterReady(ctx, execution)
}

// markReadyEventWithContext flips executionID to Ready and publishes
// eventType. When asyncPublish is false (MarkReady, MarkBootReady, and
// markBootReadyFromFailed all pass false — unchanged behavior), the publish
// happens inline before this returns, matching the event bus's synchronous,
// order-preserving delivery to registered subscribers.
//
// When asyncPublish is true (escalateStuckCancel only — see its own doc
// comment), the publish is dispatched on its own goroutine instead. That
// caller is reached from Service.CancelAgent (and cancelAgentSilent's other
// guard-holding callers) while still holding sessionID's per-session
// cancelInFlightGuard: the in-memory event bus delivers to a queue
// subscription's handler *synchronously*, on the publishing goroutine, and
// the orchestrator's handleAgentReady is registered on exactly such a queue
// subscription for this event type. An inline publish here would have
// handleAgentReady try to re-acquire that same guard from the very same
// goroutine that is already holding it — sync.Mutex is not reentrant, so
// that blocks forever. Deferring the publish lets the guard-holding caller
// finish (and release the guard) first. The detached publish receives the
// immutable payload captured while Ready was set, so handleAgentReady can
// reject it if another prompt generation starts before delivery.
func (m *Manager) markReadyEventWithContext(ctx context.Context, executionID, eventType string, asyncPublish bool) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	return m.markReadyEventWithStartupGeneration(
		ctx, executionID, eventType, asyncPublish, execution.startupAttemptSnapshot(), nil, nil,
	)
}

func (m *Manager) markReadyEventWithStartupGeneration(
	ctx context.Context,
	executionID, eventType string,
	asyncPublish bool,
	startupGeneration uint64,
	before func(*AgentExecution),
	after func(*AgentExecution),
) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	var readyErr error
	accepted := execution.withStartupAttempt(startupGeneration, func(attemptID string) {
		if before != nil {
			before(execution)
		}
		readyErr = m.markReadyEventForExecution(
			ctx, execution, eventType, asyncPublish, attemptID, nil,
		)
		if readyErr == nil && after != nil {
			after(execution)
		}
	})
	if !accepted {
		return fmt.Errorf("execution %q startup generation %d is stale", executionID, startupGeneration)
	}
	return readyErr
}

func (m *Manager) markReadyEventForExecution(
	ctx context.Context,
	execution *AgentExecution,
	eventType string,
	asyncPublish bool,
	attemptID string,
	completion *agentctlclient.AgentEvent,
) error {
	updated, payload, err := m.prepareReadyEventForExecution(execution, attemptID, completion)
	if err != nil || updated == nil {
		return err
	}
	executionID := execution.ID
	m.persistExecutorRunning(context.WithoutCancel(ctx), updated)

	m.logger.Info("execution ready",
		zap.String("execution_id", executionID),
		zap.String("event_type", eventType))

	if asyncPublish {
		go m.eventPublisher.publishAgentEventPayload(context.Background(), eventType, payload)
	} else {
		m.eventPublisher.publishAgentEventPayload(ctx, eventType, payload)
	}
	if eventType == events.AgentReady || eventType == events.AgentBootReady {
		m.requestBackgroundSessionMCPReconfiguration(context.WithoutCancel(ctx), updated.SessionID)
	}
	return nil
}

// MarkCompleted marks an execution as completed or failed.
//
// This is called when the agent process terminates, either successfully or with an error.
// The final status is determined by exit code and error message:
//
//   - exitCode == 0 && errorMessage == "" → AgentStatusCompleted (success)
//   - Otherwise                            → AgentStatusFailed (failure)
//
// Parameters:
//   - executionID: The execution to mark as completed
//   - exitCode: Process exit code (0 = success, non-zero = failure)
//   - errorMessage: Human-readable error description (empty string if no error)
//
// State Machine:
//
//	This is a terminal state transition - no further state changes are expected after this.
//	Typical flow: Starting -> Running -> Ready -> ... -> Completed/Failed
//
// Publishes either AgentCompleted or AgentFailed event depending on final status.
//
// Returns error if execution not found.
func (m *Manager) MarkCompleted(executionID string, exitCode int, errorMessage string) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("execution %q not found", executionID)
	}
	return m.markCompletedWithTurnID(
		executionID,
		exitCode,
		errorMessage,
		execution.promptTurnIDSnapshot(),
		nil,
	)
}

func (m *Manager) markCompletedWithTurnID(
	executionID string,
	exitCode int,
	errorMessage, turnID string,
	failureEvidence *PromptAttemptEvidence,
) error {
	return m.markCompletedWithTurnIDAndAttempt(
		executionID, exitCode, errorMessage, turnID, failureEvidence, "",
	)
}

func (m *Manager) markCompletedWithTurnIDAndAttempt(
	executionID string,
	exitCode int,
	errorMessage, turnID string,
	failureEvidence *PromptAttemptEvidence,
	attemptID string,
	terminalEvents ...*agentctlclient.AgentEvent,
) error {
	// StopAgent can update the status as a stream disconnects.
	var execution *AgentExecution
	var status v1.AgentStatus
	if err := m.executionStore.WithRLock(executionID, func(exec *AgentExecution) {
		execution, status = exec, exec.Status
	}); err != nil {
		return fmt.Errorf("execution %q not found", executionID)
	}

	// Guard against duplicate completion (e.g. ACP prompt error + process exit error).
	// MarkCompleted is a terminal transition — once in Completed/Failed/Stopped, skip
	// re-publishing. Stopped is a terminal state too (shutdown-race abort, StopAgent),
	// so a second completion must not overwrite it or re-emit an event.
	if isTerminalStatus(status) {
		m.logger.Warn("ignoring duplicate MarkCompleted for already-terminal execution",
			zap.String("execution_id", executionID),
			zap.String("current_status", string(status)),
			zap.Int("exit_code", exitCode))
		return nil
	}

	// A turn aborted because backend graceful shutdown killed the agent
	// subprocess is not an agent failure. Treat the terminal error as a benign
	// stop so the session stays resumable and the UI shows no red error banner.
	if (exitCode != 0 || errorMessage != "") && m.IsShuttingDown() {
		if len(terminalEvents) > 0 && terminalEvents[0] != nil {
			return m.markStoppedDuringShutdownForEvent(execution, exitCode, errorMessage, terminalEvents[0])
		}
		return m.markStoppedDuringShutdown(execution, exitCode, errorMessage, turnID)
	}
	if (exitCode != 0 || errorMessage != "") && isUninitializedStartupExecution(execution) {
		m.logger.Debug("deferring uninitialized startup process exit to startup owner",
			zap.String("execution_id", execution.ID),
			zap.Int("exit_code", exitCode))
		return nil
	}
	failureEvidence = ensureCompletionFailureEvidence(execution, exitCode, errorMessage, failureEvidence)

	status, applied := m.applyCompletionStatus(execution, exitCode, errorMessage)
	if !applied {
		return nil
	}

	// End session trace span
	execution.EndSessionSpan()

	// Persist the terminal status to executors_running. Unlike the Ready/Running
	// transitions (which flow through updateStatusAndPersist), MarkCompleted is
	// the process-exit/crash boundary and historically skipped persistence — so a
	// row kept claiming a `running`/`starting` process after it had exited
	// (#1597). Re-stamping here leaves the row truthful (terminal
	// status + fresh last_seen_at) the moment the process is gone.
	m.persistExecutorRunning(context.Background(), execution)
	m.releaseActivity(executionActivityKey(executionID))

	m.logger.Info("execution completed",
		zap.String("execution_id", executionID),
		zap.Int("exit_code", exitCode),
		zap.String("status", string(status)))

	// Publish completion event
	eventType := events.AgentCompleted
	if status == v1.AgentStatusFailed {
		eventType = events.AgentFailed
		m.classifyAndMaybeRemediate(execution, exitCode, errorMessage)
	}
	if eventType == events.AgentFailed {
		if len(terminalEvents) > 0 && terminalEvents[0] != nil {
			m.eventPublisher.publishAgentEventWithTerminalEvent(
				WithResumeAttemptID(context.Background(), attemptID), eventType, execution, terminalEvents[0], failureEvidence,
			)
		} else {
			m.eventPublisher.publishAgentEventWithTurnIDAndEvidence(
				WithResumeAttemptID(context.Background(), attemptID), eventType, execution, turnID, failureEvidence,
			)
		}
		return nil
	}
	m.eventPublisher.publishAgentEventWithTurnID(
		WithResumeAttemptID(context.Background(), attemptID), eventType, execution, turnID,
	)

	return nil
}

// A concurrent stop or replacement owns the terminal outcome once it wins the store lock.
func (m *Manager) applyCompletionStatus(execution *AgentExecution, exitCode int, errorMessage string) (v1.AgentStatus, bool) {
	var status v1.AgentStatus
	applied := false
	_ = m.executionStore.WithLock(execution.ID, func(exec *AgentExecution) {
		if exec != execution || isTerminalStatus(exec.Status) {
			return
		}
		now := time.Now()
		exec.FinishedAt = &now
		exec.ExitCode = &exitCode
		exec.ErrorMessage = errorMessage

		if exitCode == 0 && errorMessage == "" {
			exec.Status = v1.AgentStatusCompleted
		} else {
			exec.Status = v1.AgentStatusFailed
		}
		status = exec.Status
		applied = true
	})
	return status, applied
}

type promptErrorCompletionPublication struct {
	execution   *AgentExecution
	eventType   string
	payload     AgentEventPayload
	exitCode    int
	errorMsg    string
	wasShutdown bool
}

// preparePromptErrorCompletion applies a numbered prompt's terminal state
// without publishing synchronously. The caller holds promptLifecycleMu, so
// admission cannot pass the completion fence before this state is visible.
func (m *Manager) preparePromptErrorCompletion(
	execution *AgentExecution,
	event *agentctlclient.AgentEvent,
	failureEvidence *PromptAttemptEvidence,
) (*promptErrorCompletionPublication, error) {
	errorMsg := extractErrorMessage(event)
	wasShutdown := m.IsShuttingDown()
	eventType := events.AgentFailed
	terminalStatus := v1.AgentStatusFailed
	if wasShutdown {
		eventType = events.AgentStopped
		terminalStatus = v1.AgentStatusStopped
	}
	if failureEvidence == nil {
		failureEvidence = ensureCompletionFailureEvidence(execution, 1, errorMsg, nil)
	}
	if wasShutdown {
		failureEvidence = nil
	}

	publication := &promptErrorCompletionPublication{
		execution:   execution,
		eventType:   eventType,
		exitCode:    1,
		errorMsg:    errorMsg,
		wasShutdown: wasShutdown,
	}
	applied := false
	var currentStatus v1.AgentStatus
	err := m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		currentStatus = current.Status
		if current != execution || isTerminalStatus(currentStatus) {
			return
		}
		now := time.Now()
		exitCode := publication.exitCode
		current.FinishedAt = &now
		current.ExitCode = &exitCode
		current.ErrorMessage = publication.errorMsg
		current.Status = terminalStatus

		payload := cloneTerminalAgentEventPayload(
			newAgentEventPayloadWithTurnIDAndEvidence(current, event.TurnID, failureEvidence),
		)
		copyDeliveryTerminalIdentity(&payload, event, current)
		if event.AttemptID != "" {
			payload.AttemptID = event.AttemptID
		}
		publication.payload = payload
		applied = true
	})
	if err != nil {
		return nil, err
	}
	if !applied {
		m.logger.Debug("ignoring stale/duplicate prompt error completion",
			zap.String("execution_id", execution.ID),
			zap.String("current_status", string(currentStatus)))
		return nil, nil
	}
	return publication, nil
}

func cloneTerminalAgentEventPayload(payload AgentEventPayload) AgentEventPayload {
	if payload.FinishedAt != nil {
		finishedAt := *payload.FinishedAt
		payload.FinishedAt = &finishedAt
	}
	if payload.ExitCode != nil {
		exitCode := *payload.ExitCode
		payload.ExitCode = &exitCode
	}
	if payload.ProviderError != nil {
		providerError := *payload.ProviderError
		if payload.ProviderError.ResetAt != nil {
			resetAt := *payload.ProviderError.ResetAt
			providerError.ResetAt = &resetAt
		}
		payload.ProviderError = &providerError
	}
	return payload
}

// finishPromptErrorCompletion performs terminal side effects and publishes the
// identity/evidence snapshot captured while promptLifecycleMu was held.
func (m *Manager) finishPromptErrorCompletion(publication *promptErrorCompletionPublication) {
	execution := publication.execution
	if publication.wasShutdown {
		m.logger.Warn("error completion during shutdown, treating as cancellation",
			zap.String("execution_id", execution.ID),
			zap.String("task_id", execution.TaskID),
			zap.Int("exit_code", publication.exitCode),
			zap.String("error", publication.errorMsg))
	} else {
		m.logger.Warn("error completion received, marking execution as failed",
			zap.String("execution_id", execution.ID),
			zap.String("task_id", execution.TaskID),
			zap.String("error", publication.errorMsg),
			zap.String("status", publication.payload.Status),
			zap.String("agent_command", execution.AgentCommand),
			zap.String("acp_session_id", execution.ACPSessionID()))
	}

	execution.EndSessionSpan()
	m.persistExecutorRunning(context.Background(), execution)
	m.releaseActivity(executionActivityKey(execution.ID))
	if !publication.wasShutdown {
		m.logger.Info("execution completed",
			zap.String("execution_id", execution.ID),
			zap.Int("exit_code", publication.exitCode),
			zap.String("status", publication.payload.Status))
		m.classifyAndMaybeRemediate(execution, publication.exitCode, publication.errorMsg)
	}
	m.eventPublisher.publishAgentEventPayload(context.Background(), publication.eventType, publication.payload)
}

func ensureCompletionFailureEvidence(
	execution *AgentExecution,
	exitCode int,
	errorMessage string,
	failureEvidence *PromptAttemptEvidence,
) *PromptAttemptEvidence {
	if (exitCode == 0 && errorMessage == "") || failureEvidence != nil {
		return failureEvidence
	}
	evidence := execution.promptAttemptEvidenceSnapshot()
	return &evidence
}

// isTerminalStatus reports whether a status is a final execution state that
// MarkCompleted / markStoppedDuringShutdown must not overwrite or re-publish.
func isTerminalStatus(status v1.AgentStatus) bool {
	return status == v1.AgentStatusCompleted ||
		status == v1.AgentStatusFailed ||
		status == v1.AgentStatusStopped
}

// markStoppedDuringShutdown records a terminal error completion that arrived
// while backend graceful shutdown was in progress as a benign STOPPED outcome
// instead of a FAILED one. It stamps the terminal fields, runs the same teardown
// as the failed branch, and publishes events.AgentStopped — mirroring the
// StopReasonBackendShutdown teardown so the orchestrator treats it as resumable.
// It deliberately does not remove the execution or run classifyAndMaybeRemediate.
//
// Both terminal chokepoints (handleCompleteEventMarkState and MarkCompleted) can
// reach this during shutdown for the same execution (ACP error event + process
// exit). The transition is therefore guarded under the store lock: if the
// execution is already terminal, or was removed by StopAgentWithReason, this is a
// stale/duplicate callback — skip teardown and the AgentStopped publish so the
// orchestrator does not process the same stop twice.
func (m *Manager) markStoppedDuringShutdown(
	execution *AgentExecution, exitCode int, errorMessage string, turnIDs ...string,
) error {
	turnID := ""
	if len(turnIDs) > 0 {
		turnID = turnIDs[0]
	}
	return m.markStoppedDuringShutdownWithTerminalEvent(execution, exitCode, errorMessage, turnID, nil)
}

func (m *Manager) markStoppedDuringShutdownForEvent(
	execution *AgentExecution,
	exitCode int,
	errorMessage string,
	terminal *agentctlclient.AgentEvent,
) error {
	if terminal == nil {
		return m.markStoppedDuringShutdown(execution, exitCode, errorMessage)
	}
	return m.markStoppedDuringShutdownWithTerminalEvent(execution, exitCode, errorMessage, terminal.TurnID, terminal)
}

func (m *Manager) markStoppedDuringShutdownWithTerminalEvent(
	execution *AgentExecution,
	exitCode int,
	errorMessage, turnID string,
	terminal *agentctlclient.AgentEvent,
) error {
	var payload AgentEventPayload
	execution.promptLifecycleMu.Lock()
	applied := false
	err := m.executionStore.WithLock(execution.ID, func(exec *AgentExecution) {
		if exec != execution || isTerminalStatus(exec.Status) {
			return
		}
		now := time.Now()
		exec.FinishedAt = &now
		exec.ExitCode = &exitCode
		exec.ErrorMessage = errorMessage
		exec.Status = v1.AgentStatusStopped
		payload = cloneTerminalAgentEventPayload(newAgentEventPayloadWithTurnID(exec, turnID))
		copyDeliveryTerminalIdentity(&payload, terminal, exec)
		applied = true
	})
	execution.promptLifecycleMu.Unlock()
	if err != nil || !applied {
		m.logger.Debug("ignoring stale/duplicate shutdown completion",
			zap.String("execution_id", execution.ID),
			zap.Error(err))
		return nil
	}

	m.logger.Warn("error completion during shutdown, treating as cancellation",
		zap.String("execution_id", execution.ID),
		zap.String("task_id", execution.TaskID),
		zap.Int("exit_code", exitCode),
		zap.String("error", errorMessage))

	m.releaseExecutionScheduledTurn(execution, fmt.Errorf("execution %q stopped during shutdown: %w", execution.ID, ErrExecutionNotFound))
	execution.EndSessionSpan()
	m.persistExecutorRunning(context.Background(), execution)
	m.releaseActivity(executionActivityKey(execution.ID))

	_ = m.eventPublisher.publishAgentEventPayload(context.Background(), events.AgentStopped, payload)

	return nil
}

// classifyAndMaybeRemediate runs routingerr.Classify at the failure
// boundary, logs the structured result, and - for codes that carry a
// safe remediation (currently CodeNpxCacheCorrupted) - fires a
// best-effort cleanup goroutine so the next launch attempt (Office
// scheduler retry or Kanban "Resume") finds a clean environment.
//
// The remediation hook is injectable via Manager.remediateNpxCache;
// production wiring points it at routingerr.RemediateNpxCache. Tests
// stub it to avoid touching the real filesystem.
func (m *Manager) classifyAndMaybeRemediate(execution *AgentExecution, exitCode int, errorMessage string) {
	phase := routingerr.PhaseSessionInit
	if execution.isSessionInitialized() {
		phase = routingerr.PhasePromptSend
	}
	var exitPtr *int
	if exitCode != 0 {
		ec := exitCode
		exitPtr = &ec
	}
	e := routingerr.Classify(routingerr.Input{
		Phase:      phase,
		ProviderID: execution.AgentID,
		ExitCode:   exitPtr,
		Stderr:     errorMessage,
	})
	if e == nil {
		return
	}
	m.logger.Info("agent failure classified for provider routing",
		zap.String("execution_id", execution.ID),
		zap.String("task_id", execution.TaskID),
		zap.String("session_id", execution.SessionID),
		zap.String("provider_id", execution.AgentID),
		zap.String("phase", string(e.Phase)),
		zap.String("routing_code", string(e.Code)),
		zap.String("confidence", string(e.Confidence)),
		zap.String("classifier_rule", e.ClassifierRule),
		zap.Bool("fallback_allowed", e.FallbackAllowed),
		zap.Bool("auto_retryable", e.AutoRetryable),
		zap.Bool("user_action", e.UserAction),
		zap.String("remediation_path", e.RemediationPath))

	if e.Code != routingerr.CodeNpxCacheCorrupted || e.RemediationPath == "" {
		return
	}
	remediate := m.remediateNpxCache
	path := e.RemediationPath
	execID := execution.ID
	zapLog := m.logger.Zap().With(
		zap.String("execution_id", execID),
		zap.String("path", path),
	)
	go func() {
		if err := remediate(path, zapLog); err != nil {
			m.logger.Warn("npx cache remediation failed",
				zap.String("execution_id", execID),
				zap.String("path", path),
				zap.Error(err))
		}
	}()
}

// RespondToPermission sends a response to an agent's permission request.
//
// When an agent requests permission (e.g., to run a bash command, modify files, etc.),
// it pauses execution and waits for user approval. This method sends the user's response.
//
// Parameters:
//   - executionID: The agent execution waiting for permission
//   - pendingID: Unique ID of the permission request (from permission request event)
//   - optionID: The user-selected option ID (from the permission request's options array)
//   - cancelled: If true, indicates user cancelled/rejected the permission request.
//     When cancelled=true, optionID is ignored.
//
// Response Semantics:
//   - cancelled=false, optionID="approve" → User approved the action
//   - cancelled=false, optionID="deny"    → User explicitly denied the action
//   - cancelled=true, optionID=""         → User cancelled/closed the dialog
//
// After receiving the response, the agent will either:
//   - Continue executing (if approved)
//   - Skip the action and report failure (if denied/cancelled)
//
// Timeout: 30 seconds for agentctl to acknowledge the response.
//
// Returns error if execution not found, agentctl unavailable, or communication fails.
func (m *Manager) RespondToPermission(executionID, pendingID, optionID string, cancelled bool) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return fmt.Errorf("agent execution not found: %s", executionID)
	}

	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return fmt.Errorf("agent execution has no agentctl client: %s", executionID)
	}

	m.logger.Info("responding to permission request",
		zap.String("execution_id", executionID),
		zap.String("pending_id", pendingID),
		zap.String("option_id", optionID),
		zap.Bool("cancelled", cancelled))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	return client.RespondToPermission(ctx, pendingID, optionID, cancelled)
}

// RespondToPermissionBySessionID sends a response to a permission request using session ID.
//
// Convenience method that looks up the execution by session ID and delegates to RespondToPermission.
// See RespondToPermission for parameter semantics and behavior.
func (m *Manager) RespondToPermissionBySessionID(sessionID, pendingID, optionID string, cancelled bool) error {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return fmt.Errorf("no agent execution found for session: %s", sessionID)
	}

	return m.RespondToPermission(execution.ID, pendingID, optionID, cancelled)
}

// ListPendingPermissionsBySessionID reads safe live snapshots from the current
// execution for a task session. It never starts or resumes an execution.
func (m *Manager) ListPendingPermissionsBySessionID(ctx context.Context, sessionID string) ([]streams.PendingAgentPermission, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil, fmt.Errorf("%w: %s", ErrNoExecutionForSession, sessionID)
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return nil, fmt.Errorf("agent execution has no agentctl client: %s", execution.ID)
	}
	requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return client.ListPendingPermissions(requestCtx)
}

// ResolvePermissionBySessionID selects one exact option on one exact request
// generation in the current execution.
func (m *Manager) ResolvePermissionBySessionID(ctx context.Context, sessionID, requestID, pendingID, optionID string) (*streams.PermissionResolveResponse, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil, fmt.Errorf("%w: %s", ErrNoExecutionForSession, sessionID)
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return nil, fmt.Errorf("agent execution has no agentctl client: %s", execution.ID)
	}
	requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return client.ResolvePermission(requestCtx, requestID, pendingID, optionID)
}

func (m *Manager) CancelPermissionBySessionID(ctx context.Context, sessionID, requestID, pendingID string) (*streams.PermissionCancelResponse, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil, fmt.Errorf("%w: %s", ErrNoExecutionForSession, sessionID)
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return nil, fmt.Errorf("agent execution has no agentctl client: %s", execution.ID)
	}
	requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return client.CancelPermission(requestCtx, requestID, pendingID)
}

// ProbeBackgroundWorkloadsBySessionID samples the agent execution owning
// sessionID for background-workload liveness (spec
// docs/specs/disambiguate-waiting/spec.md, §"Probe transport"). Unlike
// RespondToPermission, no timeout is applied here — the caller wraps ctx
// with the KANDEV_PARKED_PROBE_BUDGET timeout (D2) before calling this.
func (m *Manager) ProbeBackgroundWorkloadsBySessionID(ctx context.Context, sessionID string) (agentctlclient.ProbeResult, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return agentctlclient.ProbeResultUnknown, fmt.Errorf("no agent execution found for session: %s", sessionID)
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return agentctlclient.ProbeResultUnknown, fmt.Errorf("agent execution has no agentctl client: %s", execution.ID)
	}

	return client.ProbeBackgroundWorkloads(ctx, sessionID)
}

// stopAgentViaBackend stops the agent execution via the runtime that created it.
func (m *Manager) stopAgentViaBackend(ctx context.Context, executionID string, execution *AgentExecution, reason string, force bool, agentStopFailed bool) error {
	if execution.RuntimeName == "" || m.executorRegistry == nil {
		return nil
	}
	rt, err := m.executorRegistry.GetBackend(execution.RuntimeName)
	if err != nil {
		m.logger.Warn("failed to get runtime for stopping execution",
			zap.String("execution_id", executionID),
			zap.Stringer("runtime", execution.RuntimeName),
			zap.Error(err))
		return fmt.Errorf("get runtime %s: %w", execution.RuntimeName, err)
	}
	m.stopPassthroughProcess(ctx, executionID, execution, rt)
	runtimeInstance := &ExecutorInstance{
		InstanceID:           execution.ID,
		TaskID:               execution.TaskID,
		SessionID:            executionInventorySessionID(execution),
		ContainerID:          execution.ContainerID,
		StandaloneInstanceID: execution.standaloneInstanceID,
		StandalonePort:       execution.standalonePort,
		Metadata:             execution.MetadataSnapshot(),
		StopReason:           reason,
		AgentStopFailed:      agentStopFailed,
	}
	if reason == stopReasonWorkspacePromotion {
		ref, err := m.dockerInventorySecret(ctx, buildRunningFromExecution(execution, nil), MetadataKeyAuthTokenSecret)
		if err != nil {
			return err
		}
		runtimeInstance.AuthToken, err = ref.reveal(ctx, m.secretStore)
		if err != nil {
			return err
		}
	}
	if execution.RuntimeName == executor.NameStandalone {
		client, release := execution.AcquireAgentCtlClient()
		runtimeInstance.Client = client
		if reason == stopReasonStaleExecutionCleanup && execution.AgentCommand == "" &&
			ctx.Value(terminalResumeCleanupKey{}) == true {
			runtimeInstance.resumeWorkspaceStop = &execution.resumeWorkspaceStop
		}
		release()
	}
	if execution.RuntimeName == executor.NameKubernetes {
		metadata, resolveErr := m.currentKubernetesConnectionMetadata(ctx, runtimeInstance.Metadata)
		if resolveErr != nil {
			return fmt.Errorf("resolve current Kubernetes cleanup connection: %w", resolveErr)
		}
		runtimeInstance.Metadata = metadata
	}
	if err := m.stopWorkspaceRuntime(ctx, rt, runtimeInstance, force); err != nil {
		// During shutdown the runtime instance may already be stopping or
		// absent. Only surface this at WARN outside shutdown.
		if m.IsShuttingDown() {
			m.logger.Debug("failed to stop runtime instance",
				zap.String("execution_id", executionID),
				zap.Error(err))
		} else {
			m.logger.Warn("failed to stop runtime instance",
				zap.String("execution_id", executionID),
				zap.Error(err))
		}
		return err
	}
	return nil
}

// stopPassthroughProcess stops the passthrough interactive process if one is running.
func (m *Manager) stopPassthroughProcess(ctx context.Context, executionID string, execution *AgentExecution, rt ExecutorBackend) {
	if execution.PassthroughProcessID == "" {
		return
	}
	interactiveRunner := m.passthroughRunnerForExecution(execution)
	if interactiveRunner == nil {
		return
	}
	if err := interactiveRunner.Stop(ctx, execution.PassthroughProcessID); err != nil {
		m.logger.Warn("failed to stop passthrough process",
			zap.String("execution_id", executionID),
			zap.String("process_id", execution.PassthroughProcessID),
			zap.Error(err))
		return
	}
	m.logger.Info("passthrough process stopped",
		zap.String("execution_id", executionID),
		zap.String("process_id", execution.PassthroughProcessID))
}

// buildFreshAgentCommand rebuilds the agent command without resume flags by going through
// the standard command-building pipeline with an empty SessionID. This works for all
// agent types because each agent's BuildCommand respects SessionID="" to skip resume flags.
//
// It fails closed: if the profile cannot be resolved, or a configured
// command_prefix cannot be tokenised, it returns an error so a context reset
// never relaunches a configured agent without its wrapper.
func (m *Manager) buildFreshAgentCommand(ctx context.Context, execution *AgentExecution, agentConfig agents.Agent) (agentCommands, error) {
	var profileInfo *AgentProfileInfo
	if execution.AgentProfileID != "" && m.profileResolver != nil {
		pi, resolveErr := m.profileResolver.ResolveProfile(ctx, execution.AgentProfileID)
		if resolveErr != nil {
			// A profile was expected but could not be resolved. We cannot tell
			// whether it carried a sandbox prefix, so refuse to relaunch rather
			// than risk running unwrapped.
			return agentCommands{}, fmt.Errorf("resolve profile %s for restart: %w", execution.AgentProfileID, resolveErr)
		}
		profileInfo = pi
	}
	if profileInfo != nil {
		execution.ExecutionProfileID = profileInfo.ProfileID
		execution.CopilotSelectedPlugins = append([]string{}, profileInfo.CopilotSelectedPlugins...)
	}
	return m.deriveAgentCommand(ctx, execution, agentConfig, profileInfo, replacementModel(execution, profileInfo))
}

func (m *Manager) buildFreshAgentCommandWithProfile(
	ctx context.Context,
	execution *AgentExecution,
	agentConfig agents.Agent,
	profileInfo *AgentProfileInfo,
) (agentCommands, error) {
	model := replacementModel(execution, profileInfo)
	if agentConfig.ID() == agents.CopilotACPAgentID && profileInfo != nil {
		if err := cliflags.ValidateFusion(profileInfo.CLIFlags, model, profileInfo.ConfigOptions, profileInfo.CLIPassthrough); err != nil {
			return agentCommands{}, err
		}
	}
	return m.deriveAgentCommand(ctx, execution, agentConfig, profileInfo, model)
}

func replacementModel(execution *AgentExecution, profile *AgentProfileInfo) string {
	if override := execution.metadataString(MetadataKeyModelOverride); override != "" {
		return override
	}
	if profile != nil {
		return profile.Model
	}
	return ""
}

func (m *Manager) deriveAgentCommand(ctx context.Context, execution *AgentExecution, agentConfig agents.Agent, profileInfo *AgentProfileInfo, model string) (agentCommands, error) {
	autoApprove := false
	permissionValues := make(map[string]bool)
	if profileInfo != nil {
		autoApprove = profileInfo.AutoApprove
		permissionValues[agents.PermissionKeyAutoApprove] = profileInfo.AutoApprove
		permissionValues["allow_indexing"] = profileInfo.AllowIndexing
		permissionValues["dangerously_skip_permissions"] = profileInfo.DangerouslySkipPermissions
	}

	// Preserve the profile's cli_flags and command_prefix across restarts. A
	// context reset that dropped the launcher prefix would relaunch a
	// configured agent unwrapped.
	cliFlagTokens, commandPrefixTokens, err := m.profileCommandTokens(profileInfo, agentConfig.ID())
	if err != nil {
		return agentCommands{}, err
	}
	managedRuntimeOptions, err := m.resolveManagedRuntimeCommandOptions(ctx, execution.RuntimeName, agentConfig)
	if err != nil {
		return agentCommands{}, err
	}
	if err := validateLLMProxyAdapterRuntime(
		execution.LLMProxy,
		agentConfig,
		proxyRuntimeEvidence(agentConfig, managedRuntimeOptions, execution.RuntimeName),
	); err != nil {
		return agentCommands{}, err
	}
	if execution.LLMProxy != nil {
		if err := validateLLMProxyBinaryOverride(
			agentConfig, execution.LocalRuntimeEnv,
			m.profileLaunchWrapper(profileInfo, agentConfig.ID()), execution.MetadataSnapshot(),
		); err != nil {
			return agentCommands{}, err
		}
	}

	opts := agents.CommandOptions{
		Model:            model,
		SessionID:        "", // Fresh start — no resume flags
		AutoApprove:      autoApprove,
		PermissionValues: permissionValues,
		CLIFlagTokens:    cliFlagTokens,
		// Runtime is "standalone" / "docker" / "sprites" — MockAgent
		// reads this to pick a bare name (container PATH lookup) vs.
		// an absolute host path.
		Runtime:                      execution.RuntimeName,
		ManagedRuntimeVersion:        managedRuntimeOptions.ManagedRuntimeVersion,
		ManagedRuntimeFamily:         managedRuntimeOptions.ManagedRuntimeFamily,
		ManagedRuntimeSource:         managedRuntimeOptions.ManagedRuntimeSource,
		NativeRuntimeVersion:         managedRuntimeOptions.NativeRuntimeVersion,
		NativeRuntimeVersionEvidence: managedRuntimeOptions.NativeRuntimeVersionEvidence,
	}
	args := m.commandBuilder.BuildCommandArgs(agentConfig, opts)
	continueArgs := m.commandBuilder.BuildContinueCommandArgs(agentConfig, opts)
	if acpcompat.IsAntigravity(agentConfig.ID()) {
		launchRequest := &LaunchRequest{
			LocalRuntimeSelection: execution.LocalRuntimeSelection,
			McpProfile:            execution.McpProfile,
		}
		savedAdapterVersion := ""
		if execution.AuthPolicy != nil {
			savedAdapterVersion = execution.AuthPolicy.AdapterVersion
		}
		authPolicy, localEnv, resolvedArgs, resolvedContinueArgs, err := m.applyLocalRuntimeCommand(
			ctx, launchRequest, agentConfig, execution.RuntimeName, args, continueArgs,
			savedAdapterVersion, execution.AuthPolicy != nil,
		)
		if err != nil {
			return agentCommands{}, err
		}
		args, continueArgs = resolvedArgs, resolvedContinueArgs
		execution.AuthPolicy = authPolicy
		execution.LocalRuntimeSelection = launchRequest.LocalRuntimeSelection
		execution.LocalRuntimeEnv = localEnv
	}
	if err := validateBuiltAgentCommands(args, continueArgs); err != nil {
		return agentCommands{}, err
	}
	commands := newAgentCommands(args, continueArgs)
	commands.openCodeRuntime = managedruntime.OpenCodeRuntime{
		Family: opts.ManagedRuntimeFamily, Source: opts.ManagedRuntimeSource, Version: opts.ManagedRuntimeVersion,
	}
	commands.wrapper = launchwrapper.Profile(commandPrefixTokens)
	commands.catalogSavedSource = restartCatalogSavedSource(execution, profileInfo, agentConfig, cliFlagTokens, commandPrefixTokens, managedRuntimeOptions)
	return commands, nil
}
