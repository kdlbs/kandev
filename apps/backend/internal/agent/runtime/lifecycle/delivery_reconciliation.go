package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/processidentity"
)

const (
	SSHDeliveryRecoveryWindow          = 5 * time.Minute
	deliveryReconciliationWindow       = 10 * time.Second
	deliveryReconciliationAttemptLimit = 3
	deliveryReconciliationAttemptCap   = 3 * time.Second
)

var (
	ErrDeliveryTransportUnavailable = errors.New("agent delivery transport is unavailable")
	ErrDeliveryOwnerMismatch        = errors.New("agent delivery owner no longer matches")
	ErrDeliveryRecoveryBlocked      = errors.New("agent delivery recovery is blocked")
)

type DeliveryReconciliationOutcome string

const (
	DeliveryReconciliationRunningAttached      DeliveryReconciliationOutcome = "running_attached"
	DeliveryReconciliationTerminalSettled      DeliveryReconciliationOutcome = "terminal_settled"
	DeliveryReconciliationUncertain            DeliveryReconciliationOutcome = "uncertain"
	DeliveryReconciliationBlocked              DeliveryReconciliationOutcome = "blocked"
	DeliveryReconciliationOwnerMismatch        DeliveryReconciliationOutcome = "owner_mismatch"
	DeliveryReconciliationTransportUnavailable DeliveryReconciliationOutcome = "transport_unavailable"
)

type DeliveryReconciliationPhase string

const (
	DeliveryReconciliationPhaseReconnecting DeliveryReconciliationPhase = "reconnecting"
	DeliveryReconciliationPhaseUncertain    DeliveryReconciliationPhase = "uncertain"
	DeliveryReconciliationPhaseRecovered    DeliveryReconciliationPhase = "recovered"
)

// DeliveryReconciliationIdentity binds every result to the owner that
// accepted the prompt. RuntimeEpoch is local-runtime fencing only; remote
// executor identity is independent of that local generation.
type DeliveryReconciliationIdentity struct {
	OriginalRuntime   processidentity.Identity
	SessionID         string
	ExecutionID       string
	Owner             ExecutionOwner
	IncarnationID     string
	HarnessGeneration uint64
	StreamID          string
	SubmissionID      string
	RuntimeEpoch      uint64
	StartupGeneration uint64
	PromptGeneration  uint64
}

type DeliveryReconciliationResult struct {
	Identity          DeliveryReconciliationIdentity
	Outcome           DeliveryReconciliationOutcome
	Reason            string
	ProcessTerminated bool
	Attempts          int
	Err               error
}

func (r DeliveryReconciliationResult) AsError() error {
	if errors.Is(r.Err, context.Canceled) {
		return r.Err
	}
	switch r.Outcome {
	case DeliveryReconciliationRunningAttached, DeliveryReconciliationTerminalSettled:
		return nil
	case DeliveryReconciliationOwnerMismatch:
		return errors.Join(ErrDeliveryOwnerMismatch, r.Err)
	case DeliveryReconciliationBlocked:
		return errors.Join(ErrDeliveryRecoveryBlocked, r.Err)
	case DeliveryReconciliationTransportUnavailable:
		return errors.Join(ErrDeliveryTransportUnavailable, r.Err)
	default:
		return errors.Join(ErrUncertainPromptDelivery, r.Err)
	}
}

type deliveryReconciliationPeer interface {
	IsCurrent() bool
	GetStatus(context.Context) (*agentctl.StatusResponse, error)
	GetDeliveryStatus(context.Context, string) (*agentctl.DeliveryStatus, error)
	GetDeliverySubmission(context.Context, string) (*journal.Submission, error)
	HasAgentStream() bool
	AttachAgentStream(context.Context) error
}

type agentctlDeliveryReconciliationPeer struct {
	execution *AgentExecution
	client    *agentctl.Client
	attach    func(context.Context) error
}

// Each request pins its client only for that operation. Stream attachment and
// phase callbacks can acquire their own leases without nesting a read lock.
func (p agentctlDeliveryReconciliationPeer) acquire() (func(), error) {
	current, release := p.execution.AcquireAgentCtlClient()
	if current == nil || current != p.client {
		release()
		return nil, ErrDeliveryOwnerMismatch
	}
	return release, nil
}

func (p agentctlDeliveryReconciliationPeer) IsCurrent() bool {
	release, err := p.acquire()
	if err != nil {
		return false
	}
	release()
	return true
}

func (p agentctlDeliveryReconciliationPeer) GetStatus(ctx context.Context) (*agentctl.StatusResponse, error) {
	release, err := p.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	return p.client.GetStatus(ctx)
}

func (p agentctlDeliveryReconciliationPeer) GetDeliveryStatus(
	ctx context.Context,
	streamID string,
) (*agentctl.DeliveryStatus, error) {
	release, err := p.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	return p.client.GetDeliveryStatus(ctx, streamID)
}

func (p agentctlDeliveryReconciliationPeer) GetDeliverySubmission(
	ctx context.Context,
	submissionID string,
) (*journal.Submission, error) {
	release, err := p.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	return p.client.GetDeliverySubmission(ctx, submissionID)
}

func (p agentctlDeliveryReconciliationPeer) HasAgentStream() bool {
	return p.client.HasAgentStream()
}

func (p agentctlDeliveryReconciliationPeer) AttachAgentStream(ctx context.Context) error {
	return p.attach(ctx)
}

type deliveryReconciliationCycle struct {
	identity DeliveryReconciliationIdentity
	ctx      context.Context
	done     chan struct{}
	cancel   context.CancelFunc
	waiters  int
	result   DeliveryReconciliationResult
}

func captureDeliveryReconciliationIdentity(execution *AgentExecution) (DeliveryReconciliationIdentity, error) {
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	return captureDeliveryReconciliationIdentityWithClient(execution, client)
}

func captureDeliveryReconciliationIdentityWithClient(execution *AgentExecution, client *agentctl.Client) (DeliveryReconciliationIdentity, error) {
	if execution == nil {
		return DeliveryReconciliationIdentity{}, ErrExecutionNotFound
	}
	submissionID := currentDeliverySubmissionID(execution)
	if execution.ID == "" || execution.SessionID == "" || execution.DeliveryMode != DurableDeliveryV1 ||
		execution.DeliveryIncarnationID == "" || execution.DeliveryHarnessGeneration == 0 ||
		execution.DeliveryStreamID == "" || submissionID == "" {
		return DeliveryReconciliationIdentity{}, fmt.Errorf("durable delivery reconciliation identity is incomplete")
	}
	originalRuntime := boundAgentProcessGroup(execution, client.RuntimeProcessIdentity(), submissionID)
	return DeliveryReconciliationIdentity{
		OriginalRuntime: originalRuntime,
		SessionID:       execution.SessionID, ExecutionID: execution.ID, Owner: execution.Owner,
		IncarnationID: execution.DeliveryIncarnationID, HarnessGeneration: execution.DeliveryHarnessGeneration,
		StreamID: execution.DeliveryStreamID, SubmissionID: submissionID, RuntimeEpoch: execution.runtimeEpoch,
		StartupGeneration: execution.startupAttemptSnapshot(), PromptGeneration: execution.promptGenerationSnapshot(),
	}, nil
}

// ReconcileAgentDelivery queries and reattaches the exact durable prompt
// accepted by this execution. It never initializes an ACP session or resends
// a prompt.
func (sm *StreamManager) ReconcileAgentDelivery(
	ctx context.Context,
	execution *AgentExecution,
) DeliveryReconciliationResult {
	return sm.reconcileAgentDelivery(ctx, execution, nil)
}

func (sm *StreamManager) reconcileAgentDelivery(
	ctx context.Context,
	execution *AgentExecution,
	requested *AgentDeliveryRecoveryIdentity,
) DeliveryReconciliationResult {
	client, release := execution.AcquireAgentCtlClient()
	identity, err := captureDeliveryReconciliationIdentityWithClient(execution, client)
	release()
	if err != nil {
		return DeliveryReconciliationResult{Outcome: DeliveryReconciliationUncertain, Err: err}
	}
	if requested != nil && (identity.SubmissionID != requested.SubmissionID || identity.PromptGeneration != requested.PromptGeneration) {
		return deliveryRecoveryResult(identity, DeliveryReconciliationOwnerMismatch, "execution_identity_changed", ErrDeliveryOwnerMismatch)
	}
	if client == nil {
		return DeliveryReconciliationResult{Identity: identity, Outcome: DeliveryReconciliationTransportUnavailable, Err: ErrDeliveryTransportUnavailable}
	}
	if identity.RuntimeEpoch != 0 && client.RuntimeEpoch() != 0 && client.RuntimeEpoch() != identity.RuntimeEpoch {
		return DeliveryReconciliationResult{
			Identity: identity, Outcome: DeliveryReconciliationOwnerMismatch,
			Err: ErrDeliveryOwnerMismatch,
		}
	}
	return sm.reconcileDeliveryWithIdentity(ctx, execution, identity, sm.deliveryPeer(execution, client))
}

func (sm *StreamManager) deliveryPeer(execution *AgentExecution, client *agentctl.Client) agentctlDeliveryReconciliationPeer {
	return agentctlDeliveryReconciliationPeer{
		execution: execution, client: client,
		attach: func(attachCtx context.Context) error {
			return sm.attachUpdatesStream(attachCtx, execution, client)
		},
	}
}

func (sm *StreamManager) reconcileDeliveryWithPeer(
	ctx context.Context,
	execution *AgentExecution,
	peer deliveryReconciliationPeer,
) DeliveryReconciliationResult {
	identity, err := captureDeliveryReconciliationIdentity(execution)
	if err != nil {
		return DeliveryReconciliationResult{Outcome: DeliveryReconciliationUncertain, Err: err}
	}
	return sm.reconcileDeliveryWithIdentity(ctx, execution, identity, peer)
}

func (sm *StreamManager) reconcileDeliveryWithIdentity(ctx context.Context, execution *AgentExecution, identity DeliveryReconciliationIdentity, peer deliveryReconciliationPeer) DeliveryReconciliationResult {
	if peer == nil {
		return DeliveryReconciliationResult{Identity: identity, Outcome: DeliveryReconciliationTransportUnavailable, Err: ErrDeliveryTransportUnavailable}
	}
	sm.reconciliationMu.Lock()
	_, stopped := sm.stoppedReconciliations[identity.ExecutionID]
	sm.reconciliationMu.Unlock()
	if stopped {
		return DeliveryReconciliationResult{Identity: identity, Outcome: DeliveryReconciliationTransportUnavailable, Err: context.Canceled}
	}
	cycle, joined := sm.beginDeliveryReconciliation(ctx, identity)
	if cycle == nil {
		return DeliveryReconciliationResult{Identity: identity, Outcome: DeliveryReconciliationTransportUnavailable, Err: context.Canceled}
	}
	if joined {
		return sm.waitDeliveryReconciliation(ctx, cycle)
	}
	result := sm.runDeliveryReconciliation(cycle.ctx, execution, identity, peer)
	sm.finishDeliveryReconciliation(cycle, result)
	return result
}

func (sm *StreamManager) beginDeliveryReconciliation(
	ctx context.Context,
	identity DeliveryReconciliationIdentity,
) (*deliveryReconciliationCycle, bool) {
	sm.reconciliationMu.Lock()
	defer sm.reconciliationMu.Unlock()
	if _, stopped := sm.stoppedReconciliations[identity.ExecutionID]; stopped {
		return nil, false
	}
	if existing := sm.deliveryReconciliations[identity.ExecutionID]; existing != nil {
		if existing.identity == identity {
			existing.waiters++
			return existing, true
		}
		existing.cancel()
	}
	cycleCtx, cancel := context.WithCancel(ctx)
	var stopCancel func() bool
	if sm.reconciliationContext != nil {
		stopCancel = context.AfterFunc(sm.reconciliationContext, cancel)
	}
	cycle := &deliveryReconciliationCycle{
		identity: identity,
		ctx:      cycleCtx,
		done:     make(chan struct{}),
		cancel: func() {
			if stopCancel != nil {
				stopCancel()
			}
			cancel()
		},
	}
	sm.deliveryReconciliations[identity.ExecutionID] = cycle
	return cycle, false
}

func (sm *StreamManager) waitDeliveryReconciliation(
	ctx context.Context,
	cycle *deliveryReconciliationCycle,
) DeliveryReconciliationResult {
	select {
	case <-cycle.done:
		return cycle.result
	case <-ctx.Done():
		return DeliveryReconciliationResult{
			Identity: cycle.identity, Outcome: DeliveryReconciliationTransportUnavailable, Err: ctx.Err(),
		}
	}
}

func (sm *StreamManager) cancelAllDeliveryReconciliations() {
	sm.reconciliationMu.Lock()
	for _, cycle := range sm.deliveryReconciliations {
		cycle.cancel()
	}
	sm.reconciliationMu.Unlock()
}

func (sm *StreamManager) finishDeliveryReconciliation(
	cycle *deliveryReconciliationCycle,
	result DeliveryReconciliationResult,
) {
	sm.reconciliationMu.Lock()
	cycle.result = result
	if sm.deliveryReconciliations[cycle.identity.ExecutionID] == cycle {
		delete(sm.deliveryReconciliations, cycle.identity.ExecutionID)
	}
	close(cycle.done)
	sm.reconciliationMu.Unlock()
	cycle.cancel()
}

func (sm *StreamManager) cancelDeliveryReconciliation(executionID string) {
	sm.reconciliationMu.Lock()
	if sm.stoppedReconciliations == nil {
		sm.stoppedReconciliations = make(map[string]struct{})
	}
	sm.stoppedReconciliations[executionID] = struct{}{}
	cycle := sm.deliveryReconciliations[executionID]
	if cycle != nil {
		cycle.cancel()
	}
	sm.reconciliationMu.Unlock()
}

// restoreDeliveryReconciliation re-enables recovery when stop admission fails
// and the execution remains attached to this stream manager.
func (sm *StreamManager) restoreDeliveryReconciliation(executionID string) {
	sm.reconciliationMu.Lock()
	delete(sm.stoppedReconciliations, executionID)
	sm.reconciliationMu.Unlock()
}

type deliveryRetryBudget struct {
	deadline      time.Time
	restoreSSH    bool
	probeFailures int
}

func (sm *StreamManager) deliveryBudget(execution *AgentExecution, peer deliveryReconciliationPeer, now time.Time) deliveryRetryBudget {
	overSSH := execution.RuntimeName == agentruntime.RuntimeSSH || execution.RuntimeName == agentruntime.RuntimeRemoteDocker
	if overSSH && sm.restoreSSHDelivery != nil && !peer.HasAgentStream() {
		return deliveryRetryBudget{deadline: now.Add(SSHDeliveryRecoveryWindow), restoreSSH: true}
	}
	return deliveryRetryBudget{deadline: now.Add(deliveryReconciliationWindow)}
}

// Waiting for SSH does not consume the attempts needed to project a
// terminal event after the tunnel returns.
func (b *deliveryRetryBudget) nextDelay(attempt int, err error) time.Duration {
	if b.restoreSSH && sshDeliveryTransportError(err) {
		return min(time.Duration(attempt)*time.Second, 10*time.Second)
	}
	b.probeFailures++
	if b.probeFailures >= deliveryReconciliationAttemptLimit {
		return 0
	}
	return time.Duration(b.probeFailures) * time.Second
}

func (sm *StreamManager) runDeliveryReconciliation(
	ctx context.Context,
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
	peer deliveryReconciliationPeer,
) DeliveryReconciliationResult {
	result := DeliveryReconciliationResult{Identity: identity, Outcome: DeliveryReconciliationUncertain}
	sm.notifyDeliveryReconciliationPhase(execution, identity, DeliveryReconciliationPhaseReconnecting)
	now := sm.reconciliationNow
	if now == nil {
		now = time.Now
	}
	wait := sm.reconciliationWait
	if wait == nil {
		wait = waitForReconciliation
	}
	budget := sm.deliveryBudget(execution, peer, now())
	for attempt := 1; ; attempt++ {
		result.Attempts = attempt
		outcome, retry, attempted, err := sm.runDeliveryReconciliationAttempt(ctx, execution, identity, peer, budget, now)
		if outcome != "" {
			result.Outcome, result.Err = outcome, err
			return sm.reportReconciliationResult(execution, result)
		}
		if attempted {
			result.Err = err
		}
		if !retry {
			break
		}
		delay := min(budget.nextDelay(attempt, err), budget.deadline.Sub(now()))
		if delay <= 0 {
			break
		}
		if err := wait(ctx, delay); err != nil {
			result.Outcome, result.Err = DeliveryReconciliationTransportUnavailable, err
			return result
		}
	}
	if result.Err == nil {
		result.Err = ErrUncertainPromptDelivery
	}
	if isDeliveryTransportError(result.Err) || budget.restoreSSH && errors.Is(result.Err, ErrDeliveryTransportUnavailable) {
		result.Outcome = DeliveryReconciliationTransportUnavailable
	}
	sm.notifyDeliveryReconciliationPhase(execution, identity, DeliveryReconciliationPhaseUncertain)
	return result
}

func (sm *StreamManager) reportReconciliationResult(execution *AgentExecution, result DeliveryReconciliationResult) DeliveryReconciliationResult {
	var pressure *deliveryPressureRecoveryError
	if errors.As(result.Err, &pressure) {
		result.Reason = pressure.reason
	}
	switch result.Outcome {
	case DeliveryReconciliationOwnerMismatch:
		result.Reason = "execution_identity_changed"
	case DeliveryReconciliationRunningAttached:
		sm.notifyDeliveryReconciliationPhase(execution, result.Identity, DeliveryReconciliationPhaseRecovered)
	case DeliveryReconciliationBlocked:
		sm.notifyDeliveryReconciliationPhase(execution, result.Identity, DeliveryReconciliationPhaseUncertain)
	}
	return result
}

func (sm *StreamManager) runDeliveryReconciliationAttempt(
	ctx context.Context,
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
	peer deliveryReconciliationPeer,
	budget deliveryRetryBudget,
	now func() time.Time,
) (DeliveryReconciliationOutcome, bool, bool, error) {
	if err := ctx.Err(); err != nil {
		return DeliveryReconciliationTransportUnavailable, false, false, err
	}
	if !sm.deliveryReconciliationCurrent(execution, identity) {
		return DeliveryReconciliationOwnerMismatch, false, false, ErrDeliveryOwnerMismatch
	}
	if !now().Before(budget.deadline) {
		return "", false, false, nil
	}
	if budget.restoreSSH {
		restored, err := sm.restoreSSHDeliveryPeer(ctx, execution, identity, budget.deadline.Sub(now()))
		if ctx.Err() != nil {
			return DeliveryReconciliationTransportUnavailable, false, false, ctx.Err()
		}
		if errors.Is(err, ErrDeliveryOwnerMismatch) {
			return DeliveryReconciliationOwnerMismatch, false, false, err
		}
		if err != nil {
			return "", true, true, err
		}
		peer = restored
	} else if !peer.IsCurrent() {
		return DeliveryReconciliationOwnerMismatch, false, false, ErrDeliveryOwnerMismatch
	}
	remaining := budget.deadline.Sub(now())
	if remaining <= 0 {
		return "", false, false, nil
	}
	attemptCtx, cancel := context.WithTimeout(ctx, minDuration(remaining, deliveryReconciliationAttemptCap))
	outcome, err := sm.probeDeliveryOwner(attemptCtx, execution, identity, peer)
	cancel()
	if !sm.deliveryReconciliationCurrent(execution, identity) {
		return DeliveryReconciliationOwnerMismatch, false, true, ErrDeliveryOwnerMismatch
	}
	if !peer.IsCurrent() {
		if budget.restoreSSH {
			return "", true, true, ErrDeliveryTransportUnavailable
		}
		return DeliveryReconciliationOwnerMismatch, false, true, ErrDeliveryOwnerMismatch
	}
	return outcome, outcome == "", true, err
}

func isDeliveryTransportError(err error) bool {
	var networkErr interface{ Timeout() bool }
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &networkErr)
}

func (sm *StreamManager) probeDeliveryOwner(
	ctx context.Context,
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
	peer deliveryReconciliationPeer,
) (DeliveryReconciliationOutcome, error) {
	status, err := peer.GetStatus(ctx)
	if err != nil {
		return "", err
	}
	if status == nil {
		return "", errors.New("agentctl status response is empty")
	}
	descriptor, err := peer.GetDeliveryStatus(ctx, identity.StreamID)
	if err != nil {
		return "", err
	}
	submission, err := peer.GetDeliverySubmission(ctx, identity.SubmissionID)
	if err != nil {
		return "", err
	}
	if !matchesDeliveryReconciliationOwner(identity, descriptor, submission) {
		return DeliveryReconciliationOwnerMismatch, ErrDeliveryOwnerMismatch
	}
	if submissionHasRetainedTerminal(submission) {
		return sm.reconcileTerminalDelivery(ctx, execution, identity, submission, peer)
	}
	if reason := deliveryPressureRecoveryReason(status); reason != "" {
		return DeliveryReconciliationBlocked, &deliveryPressureRecoveryError{reason: reason}
	}
	if !status.IsAgentRunning() {
		return "", fmt.Errorf("agent process is not running: %s", status.AgentStatus)
	}
	if !peer.HasAgentStream() {
		if err := peer.AttachAgentStream(ctx); err != nil {
			return "", err
		}
	}
	if !peer.HasAgentStream() {
		return "", ErrDeliveryTransportUnavailable
	}
	return DeliveryReconciliationRunningAttached, nil
}

func (sm *StreamManager) reconcileTerminalDelivery(
	ctx context.Context,
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
	submission *journal.Submission,
	peer deliveryReconciliationPeer,
) (DeliveryReconciliationOutcome, error) {
	settled, err := sm.settleDeliverySubmission(ctx, execution, identity, submission)
	if err != nil {
		return "", err
	}
	if settled {
		return DeliveryReconciliationTerminalSettled, nil
	}
	if peer.HasAgentStream() {
		return "", ErrUncertainPromptDelivery
	}
	if err := peer.AttachAgentStream(ctx); err != nil {
		return "", err
	}
	return "", ErrUncertainPromptDelivery
}

func matchesDeliveryReconciliationOwner(
	identity DeliveryReconciliationIdentity,
	descriptor *agentctl.DeliveryStatus,
	submission *journal.Submission,
) bool {
	return descriptor != nil && descriptor.Durable &&
		descriptor.SessionID == identity.SessionID && descriptor.IncarnationID == identity.IncarnationID &&
		descriptor.HarnessGeneration == identity.HarnessGeneration && descriptor.StreamID == identity.StreamID &&
		submission != nil && submission.ID == identity.SubmissionID && submission.StreamID == identity.StreamID &&
		submission.SessionID == identity.SessionID && submission.IncarnationID == identity.IncarnationID &&
		submission.HarnessGeneration == identity.HarnessGeneration
}

func submissionHasRetainedTerminal(submission *journal.Submission) bool {
	return submission != nil && submission.TerminalEventRetained && submission.TerminalSequence > 0 &&
		(submission.State == journal.SubmissionCompleted || submission.State == journal.SubmissionFailed ||
			submission.State == journal.SubmissionCancelled)
}

func (sm *StreamManager) deliveryReconciliationCurrent(
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
) bool {
	if execution == nil || execution.ID != identity.ExecutionID || execution.SessionID != identity.SessionID ||
		execution.Owner != identity.Owner || execution.DeliveryIncarnationID != identity.IncarnationID ||
		execution.DeliveryHarnessGeneration != identity.HarnessGeneration || execution.DeliveryStreamID != identity.StreamID ||
		execution.runtimeEpoch != identity.RuntimeEpoch || execution.startupAttemptSnapshot() != identity.StartupGeneration ||
		execution.promptGenerationSnapshot() != identity.PromptGeneration ||
		currentDeliverySubmissionID(execution) != identity.SubmissionID {
		return false
	}
	return sm.isExecutionCurrent == nil || sm.isExecutionCurrent(execution)
}

func (sm *StreamManager) notifyDeliveryReconciliationPhase(
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
	phase DeliveryReconciliationPhase,
) {
	if sm.onDeliveryReconciliationPhase != nil && sm.deliveryReconciliationCurrent(execution, identity) {
		sm.onDeliveryReconciliationPhase(execution, identity, phase)
	}
}

func (sm *StreamManager) settleDeliverySubmission(
	ctx context.Context,
	execution *AgentExecution,
	identity DeliveryReconciliationIdentity,
	submission *journal.Submission,
) (bool, error) {
	if sm.deliverySubmissionSettler == nil {
		return false, nil
	}
	return sm.deliverySubmissionSettler(ctx, execution, identity, submission)
}

func (sm *StreamManager) attachUpdatesStream(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
) error {
	if client.HasAgentStream() {
		return nil
	}
	current, release := execution.AcquireAgentCtlClient()
	if current == nil || current != client {
		release()
		return ErrDeliveryOwnerMismatch
	}
	release()
	ready := make(chan struct{})
	sm.connectUpdatesStreamAsync(execution, ready)
	select {
	case <-ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	if !client.HasAgentStream() {
		return ErrDeliveryTransportUnavailable
	}
	return nil
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
