//revive:disable:file-length-limit // Agent lifecycle handlers share one event dispatch boundary.
package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/entityrefs"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/steptelemetry"
	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/plancomments"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	queueStatusMaxField  = "max"
	queueStatusScopeKey  = "queue_status_scope"
	queueStatusScopeTask = "task"
)

type reservedPromptCallbackContextKey struct{}

// agentReadyDetachedContext ignores transient event-delivery cancellation but
// preserves shutdown cancellation for service-owned deferred callbacks.
func agentReadyDetachedContext(ctx context.Context) context.Context {
	if owned, _ := ctx.Value(reservedPromptCallbackContextKey{}).(bool); owned {
		return ctx
	}
	return context.WithoutCancel(ctx)
}

func reservedPromptCallbackContext(
	ownerCtx context.Context,
	retryCtx context.Context,
) (context.Context, context.CancelFunc) {
	callbackCtx, cancel := context.WithCancel(retryCtx)
	stopOwnerCancellation := context.AfterFunc(ownerCtx, cancel)
	callbackCtx = context.WithValue(callbackCtx, reservedPromptCallbackContextKey{}, true)
	return callbackCtx, func() {
		stopOwnerCancellation()
		cancel()
	}
}

// handleAgentRunning handles agent running events (user sent input in passthrough mode)
// This is called when the user sends input to the agent, indicating a new turn started.
func (s *Service) handleAgentRunning(ctx context.Context, data watcher.AgentEventData) {
	if data.SessionID == "" {
		s.logger.Warn("missing session_id for agent running event",
			zap.String("task_id", data.TaskID))
		return
	}
	s.repairDeferredBackgroundWork(ctx, data.SessionID, data.AgentExecutionID)

	// agent.running fires whenever the agent process starts running — including
	// the boot of a silent resume after a backend restart (session/new fallback
	// for agents without native resume, or a session/load reconnect), where no
	// turn is actually in flight. ACP sessions drive RUNNING from the
	// prompt-dispatch path (PromptTask / dispatchPromptAsync) and stream
	// tool/message events, so reacting to the boot signal here would only flicker
	// a settled WAITING_FOR_INPUT task into the Running bucket during resume.
	// Direct terminal input relies on agent.running as its turn-start signal.
	// Orchestrator-owned PTY prompts also publish it synchronously, carrying
	// their session guard ownership through this handler.
	if !s.agentManager.IsPassthroughSession(ctx, data.SessionID) {
		return
	}
	if cancelInFlightGuardHeldForSession(ctx, data.SessionID) {
		// The borrowed ownership authorizes this entry only, not nested work.
		ctx = context.WithValue(ctx, cancelInFlightGuardHeldContextKey{}, false)
		ctx = context.WithValue(ctx, cancelInFlightGuardSessionContextKey{}, "")
		s.handleAgentRunningWithGuard(ctx, data)
		return
	}
	lock, release := s.acquireCancelInFlightGuard(data.SessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	if err := s.waitForCancellationWithGuard(ctx, data.SessionID, lock.Unlock, lock.Lock); err != nil {
		s.logger.Debug("ignoring agent running event after cancellation wait was interrupted",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
		return
	}
	s.handleAgentRunningWithGuard(ctx, data)
}

func (s *Service) handleAgentRunningWithGuard(ctx context.Context, data watcher.AgentEventData) {
	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil {
		s.logger.Warn("failed to load session for agent running",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
		return
	}
	if isTerminalSessionState(session.State) {
		s.logger.Debug("ignoring agent running event for terminal session",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("session_state", string(session.State)))
		return
	}
	switch s.consumeInitialCreatePromptPassthrough(ctx, session, data) {
	case initialCreatePromptPassthroughSuppressed:
		// The marked creation path already admitted this exact initial turn.
		// Passthrough emits agent.running for the same launch, so only settle
		// the runtime state here and leave workflow evaluation to the admission
		// boundary.
		s.setSessionRunning(ctx, data.TaskID, data.SessionID, session)
		return
	case initialCreatePromptPassthroughStale:
		// A delayed event from a predecessor execution must not evaluate the
		// successor's on_turn_start workflow or consume its admission evidence.
		return
	}
	s.processOnTurnStartViaEngine(ctx, data.TaskID, session)

	// Move session to running and task to in progress.
	s.setSessionRunning(ctx, data.TaskID, data.SessionID, session)
}

func queueStatusEventData(status *messagequeue.QueueStatus) map[string]interface{} {
	data := map[string]interface{}{
		metaKeyTaskID:            status.TaskID,
		metaKeySessionID:         status.SessionID,
		"session_incarnation_id": status.SessionIncarnationID,
		"status_epoch":           status.StatusEpoch,
		"status_generation":      status.StatusGeneration,
		"entries":                status.ProjectedEntries(),
		"count":                  status.Count,
		queueStatusMaxField:      status.Max,
		"auto_run":               status.AutoRun,
		"merge_enabled":          status.MergeEnabled,
		"auto_merge_available":   status.AutoMergeAvailable,
	}
	if status.AutoMergeEnabled != nil {
		data["auto_merge_enabled"] = *status.AutoMergeEnabled
	}
	if status.AutoMergeSource != "" {
		data["auto_merge_source"] = status.AutoMergeSource
	}
	if status.AutoMergeRevision != nil {
		data["auto_merge_revision"] = *status.AutoMergeRevision
	}
	return data
}

func (s *Service) queueStatusSnapshot(
	ctx context.Context,
	sessionID string,
) (*messagequeue.QueueStatus, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	identity, err := s.messageQueue.ResolveSessionIdentity(ctx, session.TaskID, session.ID)
	if err != nil {
		return nil, err
	}
	return s.messageQueue.Snapshot(ctx, identity)
}

func (s *Service) queueStatusSnapshotForIdentity(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
) (*messagequeue.QueueStatus, error) {
	if identity.SessionIncarnationID == "" {
		return s.queueStatusSnapshot(ctx, identity.SessionID)
	}
	current, err := s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
	if err != nil {
		return nil, err
	}
	if current != identity {
		return nil, messagequeue.ErrSessionIdentityMismatch
	}
	return s.messageQueue.Snapshot(ctx, identity)
}

// publishQueueStatusEvent publishes a queue status changed event for the given session.
func (s *Service) publishQueueStatusEvent(ctx context.Context, sessionID string) {
	if s.eventBus == nil || s.messageQueue == nil {
		return
	}
	queueStatus, err := s.queueStatusSnapshot(ctx, sessionID)
	if err != nil {
		s.logger.Warn("snapshot queue status event",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	s.logger.Debug("publishing queue status changed event",
		zap.String("session_id", sessionID),
		zap.Int("count", queueStatus.Count))
	_ = s.eventBus.Publish(ctx, events.MessageQueueStatusChanged, bus.NewEvent(
		events.MessageQueueStatusChanged,
		"orchestrator",
		queueStatusEventData(queueStatus),
	))
}

// PublishQueueStatusEvent publishes the authoritative queue snapshot after a
// queue mutation performed by an integration adapter.
func (s *Service) PublishQueueStatusEvent(ctx context.Context, sessionID string) {
	s.publishQueueStatusEvent(context.WithoutCancel(ctx), sessionID)
}

func (s *Service) publishQueueStatusEventForIdentity(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
) {
	if s.eventBus == nil || s.messageQueue == nil {
		return
	}
	queueStatus, err := s.queueStatusSnapshotForIdentity(ctx, identity)
	if errors.Is(err, messagequeue.ErrSessionIdentityMismatch) {
		return
	}
	if err != nil {
		s.logger.Warn("snapshot queue status event",
			zap.String("session_id", identity.SessionID),
			zap.Error(err))
		return
	}
	_ = s.eventBus.Publish(ctx, events.MessageQueueStatusChanged, bus.NewEvent(
		events.MessageQueueStatusChanged,
		"orchestrator",
		queueStatusEventData(queueStatus),
	))
}

// publishTaskQueueStatusEvent publishes a task-scoped queue status change so
// the status-summary projector can recompute queued_prompt_count. Used after
// lifecycle purges (archive/delete) and session delete when a single session
// snapshot is unavailable or insufficient. Payload requires task_id; session
// fields are optional.
func (s *Service) publishTaskQueueStatusEvent(ctx context.Context, taskID, sessionID string) {
	if s.eventBus == nil || taskID == "" {
		return
	}
	// Lifecycle purge notifies after Archive/Delete commit on the request ctx.
	// Detach so a client disconnect cannot cancel projector recount (which would
	// leave queued_prompt_count stale on every live sidebar).
	ctx = context.WithoutCancel(ctx)
	if sessionID != "" && s.messageQueue != nil {
		_ = s.messageQueue.WithSessionAdmission(ctx, sessionID, func(admittedCtx context.Context) error {
			s.publishTaskQueueStatusEventSnapshot(admittedCtx, taskID, sessionID)
			return nil
		})
		return
	}
	s.publishTaskQueueStatusEventSnapshot(ctx, taskID, sessionID)
}

func (s *Service) publishTaskQueueStatusEventSnapshot(ctx context.Context, taskID, sessionID string) {
	eventData := map[string]interface{}{
		metaKeyTaskID:       taskID,
		queueStatusScopeKey: queueStatusScopeTask,
	}
	if sessionID != "" && s.messageQueue != nil {
		if s.repo == nil {
			// Focused adapters can provide only the queue service. Use its
			// authoritative in-memory snapshot when no task repository is
			// available to resolve the session identity.
			queueStatus := s.messageQueue.GetStatus(ctx, sessionID)
			queueStatus.TaskID = taskID
			queueStatus.SessionID = sessionID
			eventData = queueStatusEventData(queueStatus)
		} else {
			queueStatus, err := s.queueStatusSnapshot(ctx, sessionID)
			if err != nil {
				s.logger.Warn("snapshot task queue status event",
					zap.String(metaKeyTaskID, taskID),
					zap.String(metaKeySessionID, sessionID),
					zap.Error(err))
			} else {
				eventData = queueStatusEventData(queueStatus)
			}
		}
	}
	s.logger.Debug("publishing task queue status changed event",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID))
	_ = s.eventBus.Publish(ctx, events.MessageQueueStatusChanged, bus.NewEvent(
		events.MessageQueueStatusChanged,
		"orchestrator",
		eventData,
	))
}

// requeueMessage re-enqueues a message that could not be delivered, publishing a queue status event on success.
// Preserves the original Metadata (e.g. sender_task_id from message_task_kandev)
// so attribution survives transient failures + retries.
//
// Same-session retries go through RequeueAtHead. Ordinary messages retain
// FIFO priority; reserved lifecycle messages release their exact durable row
// so a newer coalesced successor cannot overwrite the in-flight delivery.
func (s *Service) requeueMessage(ctx context.Context, queuedMsg *messagequeue.QueuedMessage, queuedBy string) {
	coalesceKey := messageCoalesceKey(queuedMsg)
	if queuedMsg.QueuedBy != "" && coalesceKey != "" {
		queuedBy = queuedMsg.QueuedBy
	}
	if isLifecycleAutomationMessage(queuedMsg) && queuedMsg.IsReservedLifecycleDelivery() {
		s.requeueLifecycleMessage(ctx, queuedMsg, queuedBy, coalesceKey)
		return
	}
	if err := s.retryQueuedRecoveryMutation(ctx, func(recoveryCtx context.Context) error {
		return s.messageQueue.RequeueAtHead(recoveryCtx, queuedMsg)
	}); err != nil {
		s.logger.Error("failed to requeue message at head",
			zap.String("session_id", queuedMsg.SessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID),
			zap.String("queued_by", queuedBy),
			zap.Error(err))
		return
	}
	s.logger.Info("message requeued at head (FIFO preserved)",
		zap.String("session_id", queuedMsg.SessionID),
		zap.String("task_id", queuedMsg.TaskID),
		zap.String("queue_id", queuedMsg.ID),
		zap.String("queued_by", queuedBy))
	s.publishQueueStatusEvent(ctx, queuedMsg.SessionID)
}

func (s *Service) requeueMessageForSession(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	queuedBy string,
) error {
	if queuedMsg.QueuedBy != "" {
		queuedBy = queuedMsg.QueuedBy
	}
	if err := s.retryQueuedRecoveryMutation(ctx, func(recoveryCtx context.Context) error {
		return s.messageQueue.RequeueAtHeadForSession(recoveryCtx, identity, queuedMsg)
	}); err != nil {
		s.logPostClaimQueueMutationFailure("requeue message at head", identity, queuedMsg, err)
		return err
	}
	s.logger.Info("message requeued at head for exact session (FIFO preserved)",
		zap.String("session_id", queuedMsg.SessionID),
		zap.String("task_id", queuedMsg.TaskID),
		zap.String("queue_id", queuedMsg.ID),
		zap.String("queued_by", queuedBy))
	s.publishQueueStatusEventForIdentity(ctx, identity)
	return nil
}

func (s *Service) requeueMessageForReservation(
	ctx context.Context,
	reservation *queuedDispatchReservation,
	queuedMsg *messagequeue.QueuedMessage,
	queuedBy string,
) {
	if reservation == nil || reservation.identity.SessionIncarnationID == "" {
		s.requeueMessage(ctx, queuedMsg, queuedBy)
		return
	}
	if err := s.requeueMessageForSession(ctx, reservation.identity, queuedMsg, queuedBy); err != nil &&
		errors.Is(err, messagequeue.ErrSessionIdentityMismatch) {
		s.discardLifecycleReservationForReplacedSession(ctx, queuedMsg, reservation.identity)
	}
}

func (s *Service) requeueLifecycleMessageForSession(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	queuedBy, coalesceKey string,
) (bool, error) {
	var requeuedMsg *messagequeue.QueuedMessage
	var replaced, accepted bool
	err := s.retryQueuedRecoveryMutation(ctx, func(recoveryCtx context.Context) error {
		var mutationErr error
		requeuedMsg, replaced, accepted, mutationErr = s.messageQueue.RequeueLifecycleMessageWithCoalesceKeyForSession(
			recoveryCtx, identity, queuedMsg.Content, queuedMsg.Model, queuedBy, queuedMsg.PlanMode,
			queuedMsg.Attachments, queuedMsg.Metadata, coalesceKey, true,
		)
		return mutationErr
	})
	if err != nil {
		s.logPostClaimQueueMutationFailure("requeue lifecycle message", identity, queuedMsg, err)
		return false, err
	}
	if !accepted {
		return false, nil
	}
	if !s.persistLowDiskResumeQueueIdentityAfterRequeue(ctx, queuedMsg, requeuedMsg) {
		return false, nil
	}
	s.logger.Info("lifecycle message requeued for exact session",
		zap.String("session_id", identity.SessionID),
		zap.String("task_id", identity.TaskID),
		zap.String("old_queue_id", queuedMsg.ID),
		zap.String("new_queue_id", requeuedMsg.ID),
		zap.String("queued_by", queuedBy),
		zap.String("coalesce_key", coalesceKey),
		zap.Bool("replaced", replaced))
	s.publishQueueStatusEventForIdentity(ctx, identity)
	return true, nil
}

func (s *Service) logPostClaimQueueMutationFailure(
	operation string,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	err error,
) {
	if errors.Is(err, messagequeue.ErrSessionIdentityMismatch) {
		s.logger.Info("skipping stale post-claim queue mutation",
			zap.String("operation", operation),
			zap.String("session_id", identity.SessionID),
			zap.String("task_id", identity.TaskID),
			zap.String("queue_id", queuedMsg.ID))
		return
	}
	s.logger.Error("failed post-claim queue mutation",
		zap.String("operation", operation),
		zap.String("session_id", identity.SessionID),
		zap.String("task_id", identity.TaskID),
		zap.String("queue_id", queuedMsg.ID),
		zap.Error(err))
}

func (s *Service) requeueLifecycleMessage(
	ctx context.Context,
	queuedMsg *messagequeue.QueuedMessage,
	queuedBy, coalesceKey string,
) bool {
	var requeuedMsg *messagequeue.QueuedMessage
	var replaced, accepted bool
	err := s.retryQueuedRecoveryMutation(ctx, func(recoveryCtx context.Context) error {
		var mutationErr error
		requeuedMsg, replaced, accepted, mutationErr = s.messageQueue.RequeueLifecycleMessageWithCoalesceKey(
			recoveryCtx, queuedMsg.SessionID, queuedMsg.TaskID, queuedMsg.Content, queuedMsg.Model,
			queuedBy, queuedMsg.PlanMode, queuedMsg.Attachments, queuedMsg.Metadata, coalesceKey, true,
		)
		return mutationErr
	})
	if err != nil {
		s.logger.Error("failed to requeue lifecycle message",
			zap.String("session_id", queuedMsg.SessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID),
			zap.String("queued_by", queuedBy),
			zap.Error(err))
		return false
	}
	if !accepted {
		s.acknowledgeLifecycleQueueEntry(ctx, queuedMsg.SessionID, queuedMsg)
		s.logger.Info("discarding lifecycle retry for inactive task",
			zap.String("session_id", queuedMsg.SessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID))
		return false
	}
	if !s.persistLowDiskResumeQueueIdentityAfterRequeue(ctx, queuedMsg, requeuedMsg) {
		return false
	}
	s.logger.Info("lifecycle message requeued",
		zap.String("session_id", queuedMsg.SessionID),
		zap.String("task_id", queuedMsg.TaskID),
		zap.String("old_queue_id", queuedMsg.ID),
		zap.String("new_queue_id", requeuedMsg.ID),
		zap.String("queued_by", queuedBy),
		zap.String("coalesce_key", coalesceKey),
		zap.Bool("replaced", replaced))
	s.publishQueueStatusEvent(ctx, queuedMsg.SessionID)
	return true
}

func messageCoalesceKey(queuedMsg *messagequeue.QueuedMessage) string {
	if queuedMsg == nil || len(queuedMsg.Metadata) == 0 {
		return ""
	}
	value, ok := queuedMsg.Metadata[messagequeue.MetadataCoalesceKey]
	if !ok {
		return ""
	}
	key, ok := value.(string)
	if !ok {
		return ""
	}
	return key
}

// handleAgentBootReady handles the boot signal: an agent's ACP session has
// finished initializing but no turn has run yet. This event is distinct from
// agent.ready (turn-end) so the orchestrator never has to disambiguate the
// two with race-prone flags.
//
// Two jobs here: (1) flip the session to WAITING_FOR_INPUT so callers
// that are gating on that state (e.g. PromptTask's waitForSessionReady after
// ensureSessionRunning kicked off ResumeSession) can proceed; (2) drain any
// orphaned queued message. Without the drain, a workflow auto-start prompt
// queued against a session that died mid-turn (or before its first prompt)
// would sit forever after the user resumed it — agent.ready (the usual drain
// trigger) never fires for a turn that never completed. Crucially we do
// NOT call processOnTurnCompleteViaEngine — there's no turn to complete, and
// stepping the workflow off a boot signal is what caused the production
// ping-pong bug.
func (s *Service) handleAgentBootReady(ctx context.Context, data watcher.AgentEventData) {
	if data.SessionID == "" {
		s.logger.Warn("missing session_id for agent boot ready event",
			zap.String("task_id", data.TaskID))
		return
	}
	s.repairDeferredBackgroundWork(ctx, data.SessionID, data.AgentExecutionID)

	if s.isSessionResetInProgress(data.SessionID) {
		s.logger.Debug("ignoring agent.boot_ready while session reset is in progress",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID))
		return
	}

	lock, release := s.acquireCancelInFlightGuard(data.SessionID)
	if !lock.TryLock() {
		if s.isCancelInFlight(data.SessionID) {
			// Cancellation owns reconciliation and intentionally holds the guard
			// until it has settled the session. Never make it wait for this stale
			// boot signal.
			release()
			s.logger.Debug("ignoring agent.boot_ready while cancel is in progress",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID))
			return
		}
		// Stream metadata also uses this guard, but boot-ready is a one-shot
		// lifecycle signal. Wait for ordinary stream persistence to finish
		// instead of dropping the only event that can settle a booted session.
		lock.Lock()
	}
	guardLocked := true
	defer func() {
		if guardLocked {
			lock.Unlock()
		}
		release()
	}()
	if s.isCancelInFlight(data.SessionID) {
		// A boot-ready event that arrives while cancellation is waiting must
		// not revive the session in the cancellation window. The cancellation
		// owner will reconcile the session after the lifecycle wait; dropping
		// this stale boot signal also avoids blocking a handler on a marker that
		// is intentionally held until that reconciliation is complete.
		s.logger.Debug("ignoring agent.boot_ready while cancel is in progress",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID))
		return
	}
	if (!data.RecoveredAvailabilityOnly || data.AttemptID != "") &&
		!s.resumeAttemptAllowsExecution(data.SessionID, data.AgentExecutionID, data.AttemptID) {
		s.logger.Debug("ignoring agent.boot_ready from a stale resume attempt",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID),
			zap.String("attempt_id", data.AttemptID))
		return
	}

	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil {
		s.logger.Warn("failed to load session for agent.boot_ready",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
		return
	}

	// Pre-refactor this branch dropped events from "non-active" executions by
	// comparing data.AgentExecutionID with session.AgentExecutionID. With the
	// in-memory ExecutionStore now the single source of truth (and persisted
	// in lockstep with executors_running), a live event arriving here means
	// the lifecycle manager already considers data.AgentExecutionID active
	// for this session — there's no "old execution" to drop. The check is gone.
	// If the in-memory store has been torn down, the event simply has nowhere
	// to land and the downstream session-state guard handles it.

	// Terminal sessions never need a boot signal — if a stale init event
	// arrives after the session was completed/cancelled, just drop it.
	if isTerminalSessionState(session.State) {
		s.logger.Debug("ignoring agent.boot_ready for terminal session",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("session_state", string(session.State)))
		return
	}
	if data.RecoveredAvailabilityOnly {
		if !s.recoveredAvailabilityEventIsCurrent(ctx, data, session) {
			s.logger.Debug("ignoring stale recovered availability event",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("agent_execution_id", data.AgentExecutionID),
				zap.Uint64("prompt_generation", data.PromptGeneration))
			return
		}
		if s.isQueuedDispatchInFlight(data.SessionID) {
			s.markQueuedDispatchDrainPending(data.SessionID)
		}
		lock.Unlock()
		guardLocked = false
		s.drainQueuedMessageForPromptableSession(ctx, data.SessionID)
		return
	}
	deliveryReady := s.prepareBootDeliveryReadiness(ctx, data.SessionID, data.AgentExecutionID)
	if !deliveryReady {
		s.logger.Debug("agent.boot_ready: delivery recovery remains required",
			zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID))
	}
	// Reconciliation can update recovery metadata in its own transaction.
	session, err = s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil {
		s.logger.Warn("failed to reload session after delivery reconciliation",
			zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID), zap.Error(err))
		// Retry through the state writer without a stale metadata snapshot.
		s.setSessionWaitingForInput(ctx, data.TaskID, data.SessionID)
		return
	}
	s.clearDynamicStartupStreakForBootReady(ctx, data, session)
	if err := s.persistProviderRestoredResumeNotice(ctx, session, data); err != nil {
		s.logger.Warn("failed to create provider-restored resume notice",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("attempt_id", data.AttemptID),
			zap.Error(err))
	}
	markerSnapshot, markerSnapshotKnown := s.interruptedMarkerSnapshotForResumeAttempt(data.SessionID, data.AttemptID)
	// The attempt snapshot still gates cleanup of recovery ownership below. Boot
	// readiness does not resolve the task warning.
	recoveryResolvedAt := s.markRecoveryResolvedForAttempt(
		ctx, data.SessionID, session,
		data.AttemptID,
		s.resumeAttemptStore().recoveryErrorStamp(data.SessionID, data.AttemptID),
		markerSnapshot, markerSnapshotKnown,
	)

	// Idempotent: if the session is already WAITING_FOR_INPUT (e.g. revived
	// from a previously launched session and the boot signal arrived faster
	// than persistResumeState wrote STARTING), skip the flip — but still
	// fall through to the drain below: an orphaned queued message would
	// otherwise sit forever.
	if session.State == models.TaskSessionStateWaitingForInput {
		if recoveryResolvedAt != nil {
			s.publishTaskSessionStateChanged(
				ctx,
				data.TaskID,
				data.SessionID,
				session.State,
				session.State,
				session.ErrorMessage,
				recoveryResolvedAt,
				session,
			)
		}
		s.logger.Debug("agent.boot_ready: session already WAITING_FOR_INPUT, skipping flip",
			zap.String("session_id", data.SessionID))
	} else {
		s.setSessionWaitingForInput(ctx, data.TaskID, data.SessionID, session)
	}
	// Native boot resolves its captured provider failure even when delivery
	// retirement is pending. The durable fence independently blocks new work.
	if !deliveryReady {
		return
	}
	// Drain any orphaned queued message. handleAgentReady drains on turn-end,
	// but a session that crashed mid-turn (or never started its first turn)
	// won't fire agent.ready — leaving e.g. workflow auto-start prompts stuck
	// on the queue until the user manually sends another message. After the
	// agent has booted and the session is back to WAITING_FOR_INPUT it's safe
	// to dispatch any pending message.
	// Claim the shared per-session lock first (see handleAgentReady's
	// analogous claim for the full race this closes): a concurrent
	// QueueAndInterruptForPeerMessage racing to deliver its own just-queued
	// message must never have this drain steal it before the interrupt's
	// own cancel+take runs. drainQueuedMessageForPromptableSession now owns
	// that acquisition itself (blocking, plus its own promptability
	// reload) — see its doc comment.
	// Release the guard before the public drain reacquires it. The state flip
	// above is the guarded admission decision; the drain performs its own
	// cancellation check and leaves the queue untouched if a new cancellation
	// claims the session in this handoff.
	if s.isQueuedDispatchInFlight(data.SessionID) {
		s.markQueuedDispatchDrainPending(data.SessionID)
	}
	if s.resumeAttemptStore().holdsInitialPrompt(data.SessionID, data.AttemptID) {
		// The owned fresh-start replay has not reached provider acceptance.
		// Leave orphaned queue entries behind it so they cannot become the first
		// turn in the replacement conversation.
		s.logger.Debug("deferring queued-message drain until initial recovery prompt is accepted",
			zap.String("session_id", data.SessionID),
			zap.String("attempt_id", data.AttemptID))
		lock.Unlock()
		guardLocked = false
		return
	}
	lock.Unlock()
	guardLocked = false
	s.drainQueuedMessageForPromptableSession(ctx, data.SessionID)
}

func (s *Service) recoveredAvailabilityEventIsCurrent(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
) bool {
	if session == nil || session.State != models.TaskSessionStateWaitingForInput ||
		(data.TaskID != "" && session.TaskID != data.TaskID) ||
		data.AgentExecutionID == "" || data.Status != string(v1.AgentStatusReady) || s.agentManager == nil {
		return false
	}
	executionID, err := s.agentManager.GetExecutionIDForSession(ctx, data.SessionID)
	if err != nil || executionID != data.AgentExecutionID {
		return false
	}
	generationReader, ok := s.agentManager.(interface {
		GetPromptGenerationForSession(context.Context, string) (uint64, error)
	})
	if !ok {
		return false
	}
	generation, err := generationReader.GetPromptGenerationForSession(ctx, data.SessionID)
	if err != nil || generation != data.PromptGeneration {
		return false
	}
	return s.agentManager.IsAgentReadyForPrompt(ctx, data.SessionID)
}

func (s *Service) persistProviderRestoredResumeNotice(
	ctx context.Context,
	session *models.TaskSession,
	data watcher.AgentEventData,
) error {
	if session == nil || session.ID != data.SessionID || session.TaskID != data.TaskID || data.AttemptID == "" ||
		data.SessionSettingsPolicy != streams.SessionSettingsPolicyProviderRestored ||
		!s.resumeAttemptOwnsNotice(data.SessionID, data.AgentExecutionID, data.AttemptID) {
		return nil
	}
	if s.messageCreator == nil {
		return fmt.Errorf("provider-restored resume message creator is unavailable")
	}

	metadata := map[string]interface{}{
		"variant":                   "resume_settings_provider_restored",
		"settings_policy":           string(streams.SessionSettingsPolicyProviderRestored),
		"attempt_id":                data.AttemptID,
		"skipped_settings":          []string{"mode", "model"},
		"skipped_selection_sources": []string{"agent_profile", "runtime_config", "workflow_overrides", "provider_config_options"},
		"effective_model_known":     false,
		"effective_mode_known":      false,
	}
	if snapshot, ok := lifecycle.LoadSessionModelsSnapshot(session.Metadata[models.SessionMetaKeyACPModelState]); ok && snapshot.SettingsAttemptID == data.AttemptID {
		if modelID := models.SafeAgentErrorSelector(snapshot.CurrentModelID); modelID != "" {
			metadata["effective_model_known"] = true
			metadata["effective_model_id"] = modelID
			for _, model := range snapshot.Models {
				if model.ModelID == modelID {
					if modelName := safeProviderModelLabel(model.Name); modelName != "" {
						metadata["effective_model_name"] = modelName
					}
					break
				}
			}
		}
		if modeID := boundedProviderSelectorID(snapshot.CurrentModeID); modeID != "" {
			metadata["effective_mode_known"] = true
			metadata["effective_mode_id"] = modeID
		}
	}
	if stamp := s.resumeAttemptStore().recoveryErrorStamp(data.SessionID, data.AttemptID); stamp != "" {
		metadata["resolved_error_stamp"] = stamp
	}

	messageID := uuid.NewSHA1(
		uuid.NameSpaceOID,
		[]byte("resume-settings-provider-restored:"+data.SessionID+":"+data.AttemptID),
	).String()
	return s.messageCreator.CreateSessionMessageIdempotent(
		ctx,
		messageID,
		data.TaskID,
		"Session resumed with the provider's current settings. Saved mode and model selections were kept for future launches.",
		data.SessionID,
		string(v1.MessageTypeStatus),
		s.getActiveTurnID(data.SessionID),
		metadata,
		false,
	)
}

func boundedProviderSelectorID(value string) string {
	if value == "" || len(value) > 256 || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n\t") {
		return ""
	}
	return value
}

func safeProviderModelLabel(value string) string {
	if value == "" || len(value) > 256 || !utf8.ValidString(value) ||
		strings.TrimSpace(value) != value || routingerr.SanitizeFullUnbounded(value) != value {
		return ""
	}
	for _, char := range value {
		if char < 0x20 || char == 0x7f {
			return ""
		}
	}
	return value
}

func (s *Service) drainQueuedBeforeWorkflowTransition(
	ctx context.Context,
	taskID string,
	sessionID string,
	session *models.TaskSession,
) bool {
	if s.messageQueue == nil {
		return false
	}
	if s.agentManager != nil && s.agentManager.IsPassthroughSession(ctx, sessionID) {
		return false
	}
	status := s.messageQueue.GetStatus(ctx, sessionID)
	if !status.AutoRun || len(status.Entries) == 0 {
		return false
	}
	s.setSessionWaitingForInput(ctx, taskID, sessionID, session)
	outcome := s.drainQueuedMessageForPromptableSessionLockedWithTaskAdmissionAndIdentity(
		ctx, taskID, sessionID, nil, workflowEffectFromContext(ctx),
	)
	return outcome == queueDrainDispatched
}

// nativeAsyncIdleWaitingSession identifies a native async idle terminal for a
// session that is already waiting for input with no foreground turn. A failed
// agent-started request can produce only that idle boundary; it must recover
// queued successors without inventing a turn or advancing workflow.
func nativeAsyncIdleWaitingSession(session *models.TaskSession, data watcher.AgentEventData) bool {
	return session != nil && session.State == models.TaskSessionStateWaitingForInput &&
		data.TurnID == "" && isNativeIdleBoundary(data)
}

// isNativeIdleBoundary identifies a successful native async idle terminal.
func isNativeIdleBoundary(data watcher.AgentEventData) bool {
	return data.NativeAsyncCompletion && data.PromptGeneration == 0 &&
		data.DeliverySubmissionID == "" && data.DeliveryStreamID != "" && data.DeliverySequence > 0 &&
		(data.DeliveryOutcome == "" || data.DeliveryOutcome == string(models.DeliverySubmissionCompleted))
}

// handleAgentReady handles turn-end ready events: the agent finished processing
// a prompt and is waiting for the next input. This is the *only* event that
// should evaluate workflow on_turn_complete actions — boot signals route
// through handleAgentBootReady instead.
//
// Acquires the per-session cancelInFlight guard *before* any
// turn-completion/pending-move/on_turn_complete bookkeeping runs, not just
// before the final queue-take decision (as it did before). Without this, a
// ready event could pass the early checks, then a concurrent parent
// interrupt (QueueAndInterruptForPeerMessage) could acquire the guard and
// cancel-and-redispatch on this same session — starting a *new* turn — all
// before this event reaches its own completeTurnForSession /
// processOnTurnCompleteViaEngine, which would then wrongly complete and
// evaluate on_turn_complete against that new turn instead of the one this
// event actually reports the completion of, or apply a pending move while
// the interrupt is still targeting the "old" session.
//
// The acquisition is a genuine blocking Lock (mirroring
// QueueAndInterruptForPeerMessage's own precedent), not the previous
// TryLock-and-skip: skipping here would leave this event's own
// turn-completion/workflow bookkeeping undone forever — nothing else
// performs it — and cancelAndTakeForPeerMessage's own "cancel failed but
// already promptable" recovery explicitly relies on a *future* agent.ready
// completing that bookkeeping once the guard frees up; this event may be
// exactly that future ready event. Blocking here adds no new deadlock
// risk: every existing guard holder already bounds its own hold time (see
// QueueAndInterruptForPeerMessage's doc comment), and acquiring an
// uncontended mutex via Lock costs the same as via TryLock, so the common
// (non-racing) case is unaffected.
//
// Once the guard is held, the session and its active turn are re-validated
// against the snapshot taken before waiting (session state, plus turn
// identity via peekActiveTurnID when a TurnService is wired): if either
// changed, a concurrent interrupt (or another turn entirely) has already
// superseded this event, so it backs off without touching anything —
// whatever superseded it owns that turn's own eventual completion.
func (s *Service) handleAgentReady(ctx context.Context, data watcher.AgentEventData) {
	if data.SessionID == "" {
		s.logger.Warn("missing session_id for agent ready event",
			zap.String("task_id", data.TaskID))
		return
	}
	s.repairDeferredBackgroundWork(ctx, data.SessionID, data.AgentExecutionID)
	// A passthrough queue entry requiring the executor path (a lifecycle
	// reservation or an attachment-bearing ordinary entry) cannot be executed
	// while this ready handler holds the per-session guard: executeQueuedMessage
	// performs its own final claim through that guard. Register the deferred
	// dispatch before acquiring it, so LIFO defer ordering releases the guard
	// first. Keeping execution in this handler preserves the legacy ready-event
	// completion boundary while still using the normal delivery pipeline.
	var deferredLifecycleDispatch *messagequeue.QueuedMessage
	var deferredLifecycleReservation *queuedDispatchReservation
	defer func() {
		if deferredLifecycleDispatch == nil {
			return
		}
		if hook := s.afterReadyLifecycleReservation; hook != nil {
			hook()
		}
		s.executeQueuedMessageWithReservation(data.SessionID, deferredLifecycleDispatch, deferredLifecycleReservation)
	}()
	var deferredPassthroughRunning func()
	defer func() {
		if deferredPassthroughRunning != nil {
			deferredPassthroughRunning()
		}
	}()

	if s.isSessionResetInProgress(data.SessionID) {
		s.logger.Debug("ignoring agent.ready while session reset is in progress",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID))
		return
	}
	// Before any early return: this may be the only ready event the provider
	// sends for a message that the in-flight dispatch is about to requeue.
	s.noteIdleDuringQueuedDispatch(ctx, data)

	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil {
		s.logger.Warn("failed to load session for agent.ready",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
		return
	}

	// See comment in handleAgentBootReady: the stale-execution drop is gone; the
	// in-memory ExecutionStore is the source of truth and a live event implies
	// the emitting execution is the active one for this session.

	recoverIdle := nativeAsyncIdleWaitingSession(session, data)
	if data.ScheduledTurnCompletion {
		if isTerminalSessionState(session.State) {
			s.logger.Debug("ignoring scheduled agent.ready for terminal session",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("session_state", string(session.State)))
			return
		}
	} else if session.State != models.TaskSessionStateRunning && session.State != models.TaskSessionStateStarting {
		if !recoverIdle {
			s.logger.Debug("ignoring agent.ready while session is not running or starting",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("session_state", string(session.State)))
			return
		}
	}
	// Snapshot which turn this event reports the completion of *before*
	// contending for the guard — re-checked below once it's held. See the
	// function doc comment for the race this closes.
	turnAtEventFire, turnSnapshotErr := s.peekActiveTurnID(ctx, data.SessionID)
	if recoverIdle {
		if turnSnapshotErr != nil {
			s.logger.Debug("ignoring native async idle recovery with an unreadable active turn",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.Error(turnSnapshotErr))
			return
		}
	} else if data.TurnID != "" {
		turnAtEventFire = data.TurnID
		turnSnapshotErr = nil
	}

	lock, release := s.acquireCancelInFlightGuard(data.SessionID)
	defer release()
	lock.Lock()
	ctx = withWorkflowProfileSwitchGuardHeld(ctx, data.SessionID, "")
	guardLocked := true
	defer func() {
		if guardLocked {
			lock.Unlock()
		}
	}()
	if !s.resumeAttemptAllowsExecution(data.SessionID, data.AgentExecutionID, data.AttemptID) {
		s.logger.Debug("ignoring agent.ready from a stale resume attempt",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID),
			zap.String("attempt_id", data.AttemptID))
		return
	}
	waitedForReservation := false
	for {
		for s.isCancelInFlight(data.SessionID) {
			// The cancellation owner temporarily releases this mutex while the
			// lifecycle manager waits for terminal stream frames. Do not complete
			// the still-running turn in that window, but also do not discard this
			// ready event: if cancellation fails, it is the event that must finish
			// the unchanged turn and drain its queue.
			lock.Unlock()
			guardLocked = false
			if err := s.waitForCancelInFlight(agentReadyDetachedContext(ctx), data.SessionID); err != nil {
				// A cancellation error does not make this ready event stale. The
				// owner may have failed before mutating session/turn state; once the
				// operation is gone, re-read both below and let this event settle its
				// captured turn. Returning here would strand the turn and any queued
				// peer message with no future ready event to drain it.
				s.logger.Warn("cancellation failed while agent.ready was waiting; re-evaluating the captured turn",
					zap.String("task_id", data.TaskID),
					zap.String("session_id", data.SessionID),
					zap.Error(err))
			}
			lock.Lock()
			guardLocked = true
		}

		reservation := s.reservedPromptTurn(data.SessionID)
		if reservation == nil || data.ScheduledTurnCompletion {
			break
		}
		waitedForReservation = true
		lock.Unlock()
		guardLocked = false
		waitTimeout := s.agentReadyReservationWaitTimeout
		if waitTimeout <= 0 {
			waitTimeout = detachedClarificationDispatchTimeout + promptFailureCleanupTimeout
		}
		waitCtx, cancel := context.WithTimeout(agentReadyDetachedContext(ctx), waitTimeout)
		accepted, waitErr := reservation.wait(waitCtx)
		cancel()
		lock.Lock()
		guardLocked = true
		if waitErr != nil {
			if data.PromptGeneration == 0 {
				s.logger.Warn("dropping generationless agent.ready after reserved prompt wait timed out",
					zap.String("task_id", data.TaskID),
					zap.String("session_id", data.SessionID),
					zap.String("turn_id", reservation.id),
					zap.Error(waitErr))
				return
			}
			// A later reservation may outlive this callback invocation. Preserve
			// request values, then attach the lifecycle owner again when it runs.
			retryCtx := context.WithoutCancel(ctx)
			deferred := s.deferReservedPromptCallback(reservation, func(ownerCtx context.Context) {
				callbackCtx, cancelCallback := reservedPromptCallbackContext(ownerCtx, retryCtx)
				defer cancelCallback()
				s.handleAgentReady(callbackCtx, data)
			})
			if !deferred {
				continue
			}
			s.logger.Warn("agent.ready timed out waiting for reserved prompt dispatch; deferred reconciliation until resolution",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("turn_id", reservation.id),
				zap.Error(waitErr))
			return
		}
		if !accepted {
			s.logger.Debug("revalidating agent.ready after overlapping prompt reservation rolled back",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("turn_id", reservation.id))
		}
	}
	if waitedForReservation {
		ctx = agentReadyDetachedContext(ctx)
		if data.PromptGeneration == 0 {
			s.logger.Debug("ignoring generationless agent.ready that overlapped a prompt reservation",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID))
			return
		}
		if data.TurnID == "" {
			turnAtEventFire, turnSnapshotErr = s.peekActiveTurnID(ctx, data.SessionID)
		}
	}

	// Re-validate now that the guard is held: a concurrent interrupt (or
	// clarification recovery, or another drain) may have already resolved
	// this exact session while this event waited. isSessionResetInProgress
	// and the session state are re-checked in case either changed in that
	// window; the turn-identity comparison additionally catches the
	// specific case a plain state re-check can't — a *different* turn
	// (e.g. one the interrupt cancelled-and-redispatched) that also
	// happens to be RUNNING/STARTING.
	if s.isSessionResetInProgress(data.SessionID) {
		s.logger.Debug("stale agent.ready: session reset started while waiting for the guard",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID))
		return
	}
	session, err = s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil {
		s.logger.Warn("failed to reload session for agent.ready once the guard was held",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
		return
	}
	recoverIdle = nativeAsyncIdleWaitingSession(session, data)
	if data.ScheduledTurnCompletion {
		if isTerminalSessionState(session.State) {
			s.logger.Debug("stale scheduled agent.ready: session became terminal while waiting for the guard",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("session_state", string(session.State)))
			return
		}
	} else if session.State != models.TaskSessionStateRunning && session.State != models.TaskSessionStateStarting {
		if !recoverIdle {
			s.logger.Debug("stale agent.ready: session no longer running/starting once the guard was held",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("session_state", string(session.State)))
			return
		}
	}
	if data.PromptGeneration != 0 {
		generationOwner, ok := s.agentManager.(interface {
			OwnsPromptGeneration(sessionID, executionID string, generation uint64) bool
		})
		// Generation-bearing events fail closed: without an ownership validator,
		// the handler cannot prove that the event still belongs to this turn.
		if !ok || !generationOwner.OwnsPromptGeneration(
			data.SessionID, data.AgentExecutionID, data.PromptGeneration,
		) {
			s.logger.Debug("stale agent.ready: prompt generation no longer owns the session",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("agent_execution_id", data.AgentExecutionID),
				zap.Uint64("event_prompt_generation", data.PromptGeneration))
			return
		}
	}
	if !data.ScheduledTurnCompletion && s.turnService != nil {
		if turnSnapshotErr != nil {
			s.logger.Warn("could not confirm this event's active turn before waiting for the guard; treating as stale rather than risk completing a possible successor turn",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.Error(turnSnapshotErr))
			return
		}
		turnNow, turnNowErr := s.peekActiveTurnID(ctx, data.SessionID)
		if turnNowErr != nil || turnNow != turnAtEventFire {
			s.logger.Debug("stale agent.ready: active turn changed (or could not be reconfirmed) while waiting for the guard",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.Error(turnNowErr))
			return
		}
	}
	if data.ScheduledTurnCompletion {
		ownTurnID, firstCompletion := s.claimScheduledTurnCompletion(
			data.SessionID, data.ScheduledTurnID,
		)
		if !firstCompletion {
			s.logger.Debug("ignoring duplicate scheduled completion",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("scheduled_turn_id", data.ScheduledTurnID))
			return
		}
		activeTurnID := s.activeForegroundTurnID(ctx, data.SessionID)
		ownsActiveTurn := activeTurnID != "" &&
			(ownTurnID == activeTurnID ||
				s.scheduledTurnMetadataMatches(ctx, data.SessionID, data.ScheduledTurnID, activeTurnID))
		if !ownsActiveTurn {
			s.finishScheduledTurnWithoutOwnedTurn(
				ctx, data, session, activeTurnID, guardLocked,
			)
			return
		}
		turnAtEventFire = activeTurnID
	}
	if recoverIdle && turnAtEventFire == "" {
		// A rejected agent-started form can end in a native idle boundary with
		// no turn at all. The session is already waiting for input, so there is
		// no turn to settle or workflow to advance; only an auto-run successor
		// queued behind the failed cycle needs delivery. A matching
		// request-created turn must instead settle through the normal terminal
		// path below.
		if s.sessionHasPendingClarification(ctx, data.SessionID) {
			return
		}
		s.setSessionWaitingForInput(ctx, data.TaskID, data.SessionID, session)
		s.drainQueuedBeforeWorkflowTransition(ctx, data.TaskID, data.SessionID, session)
		return
	}
	// A native idle terminal is only authoritative for the turn that produced
	// it. A canonical output turn may advance the workflow immediately; an
	// ordinary turn still owns normal readiness but has no proof for that
	// advancement; anything else is a delayed terminal and must not close or
	// complete a successor.
	nativeAsyncOwned := false
	if data.NativeAsyncCompletion {
		switch s.nativeAsyncTerminalDisposition(ctx, data, turnAtEventFire) {
		case nativeAsyncTerminalStale:
			if turnAtEventFire == "" {
				// No active turn exists to protect. Preserve ordinary readiness
				// (queue and clarification settlement) without claiming workflow
				// advancement.
				nativeAsyncOwned = true
				break
			}
			s.markReadyTurnForTerminal(
				data.SessionID, data.AgentExecutionID, data.PromptGeneration,
				"", data.DeliveryStreamID, data.DeliverySequence, true,
			)
			s.logger.Debug("dropping native asynchronous completion that does not own the active turn",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("turn_id", turnAtEventFire),
				zap.String("delivery_stream_id", data.DeliveryStreamID),
				zap.Uint64("delivery_sequence", data.DeliverySequence))
			return
		case nativeAsyncTerminalCanonical, nativeAsyncTerminalOrdinary:
			nativeAsyncOwned = true
		}
	}
	if session != nil {
		s.observeBackgroundActivity(ctx, data.TaskID, data.SessionID, data.DeliveryStreamID, data.DeliverySequence, data.BackgroundActivity, session.State)
	}
	handled, manualAction, lowDiskData := s.handleReadyLowDiskStop(ctx, data, session, turnAtEventFire)
	if handled {
		if manualAction {
			lock.Unlock()
			guardLocked = false
			s.notifyLowDiskResumeManualAction(context.WithoutCancel(ctx), lowDiskData)
		}
		return
	}

	s.clearLowDiskResumeAfterNormalCompletion(ctx, data.SessionID)
	// A turn completed successfully — clear any transient retry budget so a
	// later, unrelated provider overload starts its backoff fresh at attempt 1.
	s.resetTransientRetry(data.SessionID)
	// A completed turn also ends the chain of automatic mid-turn failovers, so
	// a later, unrelated provider limit is not mistaken for a repeat.
	s.resetMidTurnFailoverChain(data.SessionID)
	readyTurn := s.activeTurnForFailedRouteRetryReset(ctx, data.SessionID, turnAtEventFire)
	s.resetFailedRouteAutoRetryChain(ctx, session, readyTurn)

	// Snapshot the turn this event is about to close for the office cost
	// subscriber's benefit: publishPromptUsage's complete-stream frame for
	// this same completion is published (and processed) after this handler
	// returns, by which point completeTurnForSession below has already
	// removed it from activeTurns. See markReadyTurn's doc comment.
	s.markReadyTurnForTerminal(
		data.SessionID, data.AgentExecutionID, data.PromptGeneration, turnAtEventFire,
		data.DeliveryStreamID, data.DeliverySequence, false,
	)
	if err := s.settleManagedInputTurn(
		ctx, data.TaskID, data.SessionID, turnAtEventFire, data.AgentExecutionID,
		messagequeue.ManagedInputStateCompleted, "",
	); err != nil {
		s.logger.Warn("failed to settle completed managed input",
			zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID),
			zap.String("turn_id", turnAtEventFire), zap.Error(err))
	}

	// Complete the current turn
	s.reconcileCompletedCIAutoFixTurn(ctx, data.TaskID, data.SessionID, turnAtEventFire)
	s.recordTurnStatusNotice(ctx, data)
	completionCtx := withWorkflowEffect(ctx, workflowEffectForCompletion(data, turnAtEventFire))
	if turnAtEventFire != "" {
		completionCtx = withConfigurationCommandResult(completionCtx, data.ConfigurationCommandResult)
		completionCtx = withReplyDisposition(completionCtx, data.ReplyDisposition)
	}
	if turnAtEventFire != "" {
		fixedResourceKey := s.fixedResourceForCleanCompletion(completionCtx, data, turnAtEventFire)
		settleAttempt := s.settleCleanFixedProfileAttempt(data.SessionID, turnAtEventFire, fixedResourceKey)
		if err := s.completeTurnForTaskSessionCheckedOwned(
			withCompletionEventTime(completionCtx, data.EventTime), data.TaskID, data.SessionID, turnAtEventFire,
		); err != nil {
			settleAttempt(false)
			s.logger.Warn("failed to complete agent.ready turn",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("turn_id", turnAtEventFire),
				zap.Error(err))
			return
		}
		settleAttempt(true)
		s.profileExecutionResolver.ResetFixedProfileCircuitFailures(completionCtx, fixedResourceKey)
		s.clearAcceptedQueuedDispatch(data.SessionID)
	} else {
		s.completeTurnForSession(withCompletionEventTime(completionCtx, data.EventTime), data.SessionID)
	}
	if data.ScheduledTurnCompletion {
		s.finishScheduledTurnReady(ctx, data, session, turnAtEventFire, completionCtx, guardLocked)
		return
	}
	// A move_task_kandev call during this turn deferred the actual move to
	// avoid racing on_enter against the running turn. Apply it now: the move
	// is the explicit transition the agent requested, so skip the regular
	// on_turn_complete evaluation against the (still old) step.
	//
	// A move that has been armed longer than the TTL is not applied: the board
	// state it was authored against is long gone, and applying it would
	// relocate the card behind the user's back. discardStalePendingMove drops
	// it (and its hand-off prompt), so this turn falls through to the normal
	// on_turn_complete handling below, exactly as if no move had been armed.
	// Fresh moves are claimed with an exact-row comparison before application.
	// See pending_move_reaper.go.
	if s.handlePendingMoveAtAgentReady(ctx, data.TaskID, data.SessionID, session, workflowEffectFromContext(completionCtx)) {
		return
	}

	// Agent.ready is the authoritative turn boundary. Detach the request before
	// publishing WAITING_FOR_INPUT so a client that immediately reloads sees the
	// deferred-answer metadata in its first snapshot.
	if s.sessionHasPendingClarification(ctx, data.SessionID) {
		s.detachClarificationWaiters(ctx, data.SessionID)
		s.logger.Info("deferring on_turn_complete while clarification is pending",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID))
		s.setSessionWaitingForInput(ctx, data.TaskID, data.SessionID, session)
		return
	}

	drainCtx := completionCtx
	if nativeAsyncOwned {
		// A native idle terminal has no submission-bound delivery effect. Queued
		// input keeps its existing priority and must not wait on that missing
		// binding before workflow evaluation.
		drainCtx = withoutWorkflowEffect(completionCtx)
	}
	if s.drainQueuedBeforeWorkflowTransition(drainCtx, data.TaskID, data.SessionID, session) {
		return
	}
	settlementCtx := context.WithoutCancel(completionCtx)
	if guardLocked {
		settlementCtx = withSettledDeliverySessionStateGuardHeld(settlementCtx)
	}
	settlementCtx = withSettledDeliverySessionStateConvergenceSkipped(settlementCtx)
	if err := s.reconcileAgentDeliverySettlements(settlementCtx, data.SessionID); err != nil {
		s.logger.Warn("failed to prepare terminal delivery settlement before workflow evaluation",
			zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID), zap.Error(err))
	}

	completionFollowUp := models.IsCompletionFollowUpSession(session.Metadata) ||
		data.MaintenanceOnlyCompletion || data.CancelledPromptEnd
	if completionFollowUp {
		// A completed task's explicit follow-up turn, or a turn that contained
		// only provider maintenance, is conversational only. The cancellation of
		// a prompt that ends late already evaluated the workflow. It must become
		// promptable again without re-evaluating the current step's workflow
		// actions or changing the task's state. A native idle terminal has no
		// submission to record an outcome for.
		if !nativeAsyncOwned || data.DeliverySubmissionID != "" {
			if err := s.recordNotRequiredDeliveryWorkflowOutcome(completionCtx, data.TaskID, workflowEffectFromContext(completionCtx)); err != nil {
				s.logger.Warn("failed to record non-workflow completion outcome",
					zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID), zap.Error(err))
			}
		}
		s.setSessionWaitingForInput(ctx, data.TaskID, data.SessionID, session)
	} else {
		// Check for workflow transition based on session's current step.
		// Uses the engine when available; falls back to legacy evaluation.
		// The ViaEngine method handles setSessionWaitingForInput internally when no transition occurs.
		transitionCtx := agentCompletionTransitionAttribution(completionCtx, data)
		if turnAtEventFire != "" {
			transitionCtx = models.WithWorkflowCompletionTurnID(transitionCtx, data.TaskID, data.SessionID, turnAtEventFire)
		}
		transitionCtx, _ = s.nativeAsyncStepCompletionContext(transitionCtx, data, turnAtEventFire, session)
		cause := turnCompletionCauseAgentTurn
		if data.DeliveryOutcome == string(models.DeliverySubmissionCancelled) {
			cause = turnCompletionCauseUserCancellation
		}
		transitioned := s.processOnTurnCompleteViaEngineWithCause(transitionCtx, data.TaskID, session, cause)
		settlementCtx := context.WithoutCancel(completionCtx)
		if guardLocked {
			settlementCtx = withSettledDeliverySessionStateGuardHeld(settlementCtx)
		}
		if err := s.reconcileAgentDeliverySettlements(settlementCtx, data.SessionID); err != nil {
			s.logger.Warn("failed to reconcile terminal delivery after workflow evaluation",
				zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID), zap.Error(err))
		}

		// When a workflow transition occurred (e.g. Work → Review), the new step's
		// on_enter actions handle the next prompt (auto_start_agent launches a goroutine).
		// Skip the queued-message check to avoid racing with that auto-start goroutine —
		// both would try to call PromptTask and the loser's queued message would be lost.
		if transitioned {
			s.logger.Debug("workflow transition occurred, skipping queued message check",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID))
			return
		}
	}

	// Passthrough sessions: deliver queued messages via PTY stdin instead of ACP.
	if s.agentManager.IsPassthroughSession(ctx, data.SessionID) {
		dispatchCtx, finishDispatch := s.beginPassthroughDispatch(ctx, data.TaskID)
		defer finishDispatch()
		identity, err := s.messageQueue.ResolveSessionIdentity(dispatchCtx, data.TaskID, data.SessionID)
		if err != nil {
			return
		}
		queuedMsg, exists, autoRun, err := s.messageQueue.
			ReserveQueuedForDeliveryWithAutoRunForSession(dispatchCtx, identity)
		if err != nil || !autoRun || !exists {
			return
		}
		// ReserveQueued changes the visible queue immediately. Publish before
		// any passthrough delivery so ordinary, attachment, and lifecycle
		// reservations all reach clients, including the deferred async path.
		s.publishQueueStatusEvent(ctx, data.SessionID)
		// A durable lifecycle reservation must take the same guarded delivery
		// path as an ACP session. In particular, executeQueuedMessage performs
		// the final active-task/session claim, records the visible message, and
		// only acknowledges the reservation after Executor.Prompt accepts it.
		// Executor.Prompt itself is passthrough-aware and writes to PTY stdin.
		// Attachment-bearing ordinary entries use that same path so their
		// attachments are materialized and included in the prompt. Ordinary
		// text-only entries retain the historical direct PTY behavior below.
		if queuedMsg.IsDurableLifecycle() {
			deferredLifecycleReservation = s.markQueuedDispatchInFlightWithIdentityLocked(ctx, identity, queuedMsg.ID, queuedMsg)
			deferredLifecycleDispatch = queuedMsg
			return
		}
		if len(queuedMsg.Attachments) > 0 {
			deferredLifecycleReservation = s.markQueuedDispatchInFlightWithIdentityLocked(ctx, identity, queuedMsg.ID, queuedMsg)
			deferredLifecycleDispatch = queuedMsg
			return
		}
		deliveryAttempted := false
		releaseReservation := func() {
			if queuedMsg.IsDurablePlanComment() {
				if deliveryAttempted {
					if ackErr := s.messageQueue.AcknowledgeQueuedForSession(
						context.WithoutCancel(ctx), identity, queuedMsg,
					); ackErr != nil &&
						!errors.Is(ackErr, messagequeue.ErrSessionIdentityMismatch) &&
						!errors.Is(ackErr, messagequeue.ErrTaskInactive) {
						s.logger.Warn("failed to acknowledge attempted passthrough queue reservation",
							zap.String("session_id", data.SessionID), zap.Error(ackErr))
					}
					return
				}
				if retryErr := s.requeueMessageForSession(
					context.WithoutCancel(ctx), identity, queuedMsg, "passthrough-delivery-retry",
				); errors.Is(retryErr, messagequeue.ErrSessionIdentityMismatch) {
					s.discardLifecycleReservationForReplacedSession(
						context.WithoutCancel(ctx), queuedMsg, identity,
					)
				}
				return
			}
			if releaseErr := s.messageQueue.ReleaseQueuedDeliveryForSession(
				context.WithoutCancel(ctx), identity, queuedMsg,
			); releaseErr != nil &&
				!errors.Is(releaseErr, messagequeue.ErrSessionIdentityMismatch) &&
				!errors.Is(releaseErr, messagequeue.ErrTaskInactive) {
				s.logger.Warn("failed to release passthrough queue reservation",
					zap.String("session_id", data.SessionID), zap.Error(releaseErr))
			}
		}
		if hook := s.afterReadyLifecycleReservation; hook != nil {
			hook()
		}
		current, resolveErr := s.messageQueue.ResolveSessionIdentity(
			dispatchCtx, identity.TaskID, identity.SessionID,
		)
		if dispatchCtx.Err() != nil || resolveErr != nil || current != identity {
			releaseReservation()
			return
		}
		if queuedMsg.IsDurablePlanComment() {
			if err := s.recordQueuedUserMessage(
				dispatchCtx, queuedMsg, queuedMessageAttachmentsToV1(queuedMsg.Attachments),
			); err != nil {
				s.logger.Warn("failed to record passthrough plan-comment message",
					zap.String("session_id", data.SessionID), zap.Error(err))
				releaseReservation()
				return
			}
		}
		passthroughPrompt := queuedMessagePromptContent(queuedMsg)
		if passthroughPrompt != "" {
			if preparer, ok := s.agentManager.(passthroughRunningPreparer); ok {
				finishRunning, prepareErr := preparer.PreparePassthroughRunning(data.SessionID)
				err = prepareErr
				if finishRunning != nil {
					deferredPassthroughRunning = func() {
						current, resolveErr := s.messageQueue.ResolveSessionIdentity(
							context.WithoutCancel(ctx), identity.TaskID, identity.SessionID,
						)
						if resolveErr == nil && current == identity {
							finishRunning()
						}
					}
				}
				if err == nil && queuedMsg.IsDurablePlanComment() {
					err = s.messageQueue.MarkDeliveryAttemptedForSession(
						dispatchCtx, identity, []messagequeue.QueuedMessage{*queuedMsg},
					)
					if err == nil {
						deliveryAttempted = true
					}
				}
				if err == nil {
					err = s.writePassthroughPrompt(dispatchCtx, data.SessionID, passthroughPrompt)
				}
			} else {
				if queuedMsg.IsDurablePlanComment() {
					err = s.messageQueue.MarkDeliveryAttemptedForSession(
						dispatchCtx, identity, []messagequeue.QueuedMessage{*queuedMsg},
					)
					if err == nil {
						deliveryAttempted = true
					}
				}
				if err == nil {
					err = s.deliverPassthroughPrompt(dispatchCtx, data.SessionID, passthroughPrompt)
				}
			}
			if dispatchCtx.Err() != nil {
				deferredPassthroughRunning = nil
			}
			if err != nil {
				s.logger.Warn("failed to deliver queued message to passthrough",
					zap.String("session_id", data.SessionID), zap.Error(err))
				releaseReservation()
				return
			}
		}
		// A delivered (or empty) reservation is acknowledged; a reservation
		// left in place is re-reserved and re-delivered at every turn end.
		if err := s.messageQueue.AcknowledgeQueuedForSession(
			context.WithoutCancel(ctx), identity, queuedMsg,
		); err != nil &&
			!errors.Is(err, messagequeue.ErrSessionIdentityMismatch) &&
			!errors.Is(err, messagequeue.ErrTaskInactive) {
			s.logger.Warn("failed to acknowledge passthrough queue reservation",
				zap.String("session_id", data.SessionID), zap.Error(err))
		}
		return
	}

	s.releaseWorkflowEndpointHolds(ctx, data.SessionID)
	// Check for queued messages when no workflow transition occurred. Uses
	// the Locked variant directly: the guard above is held for this
	// entire function now, not just this final step.
	s.drainQueuedMessageForPromptableSessionLockedWithTaskAdmission(ctx, data.TaskID, data.SessionID)
}

const githubPRAutomationOrigin = "github_pr_automation"

// isLifecycleAutomationMessage reports whether a queued message is a durable
// lifecycle prompt. The durable marker is authoritative for legacy rows whose
// provider origin is absent, while IsDurableLifecycle also recognizes known
// provider origins written by older versions.
func isLifecycleAutomationMessage(msg *messagequeue.QueuedMessage) bool {
	return msg != nil && msg.IsDurableLifecycle()
}

type queuedTranscriptReplayIdentity struct {
	TaskID      string                 `json:"task_id"`
	SessionID   string                 `json:"session_id"`
	SourceIDs   []string               `json:"source_ids"`
	Content     string                 `json:"content"`
	PlanMode    bool                   `json:"plan_mode"`
	Attachments []v1.MessageAttachment `json:"attachments"`
}

func queuedMessagePromptContent(queuedMsg *messagequeue.QueuedMessage) string {
	if queuedMsg == nil {
		return ""
	}
	content := queuedMsg.Content
	// Handler-originated comment sends persist their fully composed transcript
	// and queue receipt together. Other queue producers store references as
	// metadata and compose them only when recording/delivering the prompt.
	if transcriptID, _ := queuedMsg.Metadata[messagequeue.MetadataDurableTranscriptMessageID].(string); transcriptID == "" {
		references := entityrefs.NormalizePersisted(queuedMsg.Metadata[messagequeue.MetadataEntityReferences])
		content = AppendEntityReferenceContext(content, references)
	}
	return appendStepHandoffToPrompt(content, stepHandoffFromQueuedMetadata(queuedMsg.Metadata))
}

func isQueuedWorkflowAutoStart(queuedMsg *messagequeue.QueuedMessage) bool {
	if queuedMsg == nil || queuedMsg.QueuedBy != messagequeue.QueuedByWorkflow {
		return false
	}
	autoStart, _ := queuedMsg.Metadata[metaKeyWorkflowAutoStart].(bool)
	return autoStart
}

func (s *Service) queuedMessageHasDispatchInput(ctx context.Context, queuedMsg *messagequeue.QueuedMessage) (bool, error) {
	if queuedMsg == nil {
		return false, nil
	}
	if present, ok := queuedMsg.Metadata[metaKeyWorkflowDispatchInputPresent].(bool); ok {
		return present, nil
	}
	if strings.TrimSpace(queuedMessagePromptContent(queuedMsg)) != "" ||
		len(queuedMsg.Attachments) > 0 || queuedMsg.PlanMode {
		return true, nil
	}
	session, err := s.repo.GetTaskSession(ctx, queuedMsg.SessionID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) || errors.Is(err, context.Canceled) {
			return false, nil
		}
		return false, err
	}
	if session == nil {
		return false, nil
	}
	configMode, _ := session.Metadata["config_mode"].(bool)
	return configMode, nil
}

func workflowQueuedConfigModeOverride(queuedMsg *messagequeue.QueuedMessage) *bool {
	if queuedMsg == nil {
		return nil
	}
	configMode, ok := queuedMsg.Metadata[metaKeyWorkflowConfigMode].(bool)
	if !ok {
		return nil
	}
	return &configMode
}

// prepareQueuedCIAutoFixOutcomeProtocol selects the protocol name from the
// current session execution. It rewrites only the server-owned protocol block;
// task prompt text and historical transcript content remain untouched.
func (s *Service) prepareQueuedCIAutoFixOutcomeProtocol(
	ctx context.Context, queuedMsg *messagequeue.QueuedMessage,
) error {
	if queuedMsg == nil || !isCIAutoFixMetadata(queuedMsg.Metadata) {
		return nil
	}
	session, err := s.repo.GetTaskSession(ctx, queuedMsg.SessionID)
	if err != nil {
		return err
	}
	currentTool, ok := ciAutomationOutcomeToolForSession(session)
	if !ok {
		return errCIAutoFixMCPToolCatalogUnavailable
	}
	storedTool, _ := queuedMsg.Metadata[ciAutomationOutcomeToolMetadata].(string)
	if storedTool == "" {
		switch {
		case strings.Contains(queuedMsg.Content, ciAutomationLegacyOutcomeTool):
			storedTool = ciAutomationLegacyOutcomeTool
		case strings.Contains(queuedMsg.Content, ciAutomationNeutralOutcomeTool):
			storedTool = ciAutomationNeutralOutcomeTool
		default:
			return nil
		}
	}
	if storedTool == currentTool {
		return nil
	}
	updated, changed := replaceCIAutoFixOutcomeProtocol(queuedMsg.Content, storedTool, currentTool)
	if !changed {
		return fmt.Errorf("CI auto-fix outcome protocol is not recognized for queued delivery")
	}
	queuedMsg.Content = updated
	queuedMsg.Metadata[ciAutomationOutcomeToolMetadata] = currentTool
	return nil
}

func replaceCIAutoFixOutcomeProtocol(content, fromTool, toTool string) (string, bool) {
	if strings.TrimSpace(fromTool) == "" || strings.TrimSpace(toTool) == "" || fromTool == toTool {
		return content, fromTool == toTool
	}
	toProtocol := fmt.Sprintf(ciAutomationOutcomeProtocolTemplate, toTool)
	fromProtocols := []string{fmt.Sprintf(ciAutomationOutcomeProtocolTemplate, fromTool)}
	if fromTool == ciAutomationLegacyOutcomeTool {
		fromProtocols = append(fromProtocols, ciAutomationLegacyOutcomeProtocol)
	}
	for _, fromProtocol := range fromProtocols {
		for _, wrapped := range []bool{true, false} {
			fromBlock := fromProtocol
			toBlock := toProtocol
			if wrapped {
				fromBlock = sysprompt.Wrap(fromProtocol)
				toBlock = sysprompt.Wrap(toProtocol)
			}
			if strings.Contains(content, fromBlock) {
				return strings.Replace(content, fromBlock, toBlock, 1), true
			}
		}
	}
	return content, false
}

func (s *Service) recordQueuedUserMessage(
	ctx context.Context,
	queuedMsg *messagequeue.QueuedMessage,
	attachments []v1.MessageAttachment,
	sourceIDs ...string,
) error {
	return s.recordQueuedUserMessageWithPromptContent(ctx, queuedMsg, attachments, nil, sourceIDs...)
}

func (s *Service) recordQueuedUserMessageWithPromptContent(
	ctx context.Context,
	queuedMsg *messagequeue.QueuedMessage,
	attachments []v1.MessageAttachment,
	preparedPromptContent *string,
	sourceIDs ...string,
) error {
	alreadyRecorded, _ := queuedMsg.Metadata[metaKeyUserMessageRecorded].(bool)
	if alreadyRecorded {
		return nil
	}
	// Handler-originated comment sends commit the transcript and queue receipt
	// in one transaction. The marker is only written by that boundary.
	if transcriptID, _ := queuedMsg.Metadata[messagequeue.MetadataDurableTranscriptMessageID].(string); transcriptID != "" {
		markQueuedUserMessageRecorded(queuedMsg)
		return nil
	}
	if s.messageCreator == nil {
		if queuedMsg.IsDurablePlanComment() || isServerWorkflowWaitWake(queuedMsg) {
			return errors.New("message creator is unavailable for durable queue delivery")
		}
		return nil
	}
	turnID := s.getActiveTurnID(queuedMsg.SessionID)
	if turnID == "" {
		s.startTurnForSession(ctx, queuedMsg.SessionID)
		turnID = s.getActiveTurnID(queuedMsg.SessionID)
	}
	record, err := queuedUserMessageRecordFor(queuedMsg, attachments, preparedPromptContent, sourceIDs)
	if err != nil {
		return err
	}
	if isServerWorkflowWaitWake(queuedMsg) {
		ctx = models.WithWorkflowWaitDelivery(ctx, queuedMsg.ID)
	}
	if err := s.messageCreator.CreateUserMessageIdempotent(
		ctx, record.messageID, queuedMsg.TaskID, record.content, queuedMsg.SessionID, turnID, record.metadata,
	); err != nil {
		s.logger.Error("failed to create user message for queued message", zap.String("session_id", queuedMsg.SessionID), zap.Error(err))
		return err
	}
	if queuedMsg.Metadata == nil {
		queuedMsg.Metadata = map[string]interface{}{}
	}
	queuedMsg.Metadata[metaKeyUserMessageRecorded] = true
	return nil
}

// queuedUserMessageRecordFor composes the identity, content, and metadata a
// queued prompt's user message must keep across replays.
func queuedUserMessageRecordFor(
	queuedMsg *messagequeue.QueuedMessage,
	attachments []v1.MessageAttachment,
	preparedPromptContent *string,
	sourceIDs []string,
) (queuedUserMessageRecord, error) {
	references := entityrefs.NormalizePersisted(queuedMsg.Metadata[messagequeue.MetadataEntityReferences])
	promptContent := queuedMessagePromptContent(queuedMsg)
	if preparedPromptContent != nil {
		promptContent = *preparedPromptContent
	}
	meta := NewUserMessageMeta().
		WithPlanMode(queuedMsg.PlanMode).
		WithAttachments(attachments).
		WithEntityReferences(references)
	metaMap := mergeMetadata(meta.ToMap(), metadataWithoutQueueOnlyKeys(queuedMsg.Metadata))
	if len(sourceIDs) == 0 {
		sourceIDs = []string{queuedMsg.ID}
	}
	fingerprint, err := plancomments.Fingerprint(queuedTranscriptReplayIdentity{
		TaskID: queuedMsg.TaskID, SessionID: queuedMsg.SessionID,
		SourceIDs: append([]string(nil), sourceIDs...), Content: promptContent,
		PlanMode: queuedMsg.PlanMode, Attachments: attachments,
	})
	if err != nil {
		return queuedUserMessageRecord{}, err
	}
	if metaMap == nil {
		metaMap = make(map[string]interface{})
	}
	metaMap[plancomments.MetadataClientMessageFingerprint] = fingerprint
	return queuedUserMessageRecord{
		messageID: queuedTranscriptMessageID(queuedMsg, sourceIDs),
		content:   promptContent,
		metadata:  metaMap,
	}, nil
}

type queuedUserMessageRecord struct {
	messageID string
	content   string
	metadata  map[string]interface{}
}

func queuedTranscriptMessageID(queuedMsg *messagequeue.QueuedMessage, sourceIDs []string) string {
	return models.QueuedTranscriptMessageID(queuedMsg.TaskID, queuedMsg.SessionID, sourceIDs)
}

func (s *Service) executeQueuedMessage(callerSessionID string, queuedMsg *messagequeue.QueuedMessage) {
	s.executeQueuedMessageWithReservation(callerSessionID, queuedMsg, nil)
}

func (s *Service) executeQueuedPassthroughMessageWithReservation(
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	reservation *queuedDispatchReservation,
) {
	ctx := s.queuedRecoveryContext(context.Background(), reservation)
	state := queuedPassthroughExecutionState{}
	state.userMessageRecorded, _ = queuedMsg.Metadata[metaKeyUserMessageRecorded].(bool)
	defer s.finishQueuedPassthroughExecution(ctx, identity, queuedMsg, reservation, &state)

	lock, release := s.acquireCancelInFlightGuard(identity.SessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	if state.dispatchErr = s.waitForCancellationWithGuard(
		ctx, identity.SessionID, lock.Unlock, lock.Lock,
	); state.dispatchErr != nil {
		return
	}
	if state.dispatchErr = s.validateQueuedPassthroughDelivery(ctx, identity); state.dispatchErr != nil {
		return
	}
	if reservation != nil && reservation.requiredExecutionID != "" {
		if state.dispatchErr = s.validateRequiredQueueDispatchExecution(
			ctx, identity.SessionID, reservation.requiredExecutionID,
		); state.dispatchErr != nil {
			return
		}
	}
	if isAgentSubscriptionQueueMessage(queuedMsg) &&
		!s.guardAgentSubscriptionDispatch(ctx, identity, queuedMsg) {
		return
	}
	turnReservation, refusal := s.admitQueuedPassthroughTurn(ctx, identity)
	if refusal != nil {
		state.dispatchErr = refusal
		return
	}
	if turnReservation != nil {
		defer func() {
			turnReservation.release()
			s.signalCeilingSweep()
		}()
	}
	fixedAttempt, fixedErr := s.admitPassthroughFixedProfile(ctx, identity.SessionID)
	if fixedErr != nil {
		state.dispatchErr = fixedErr
		return
	}
	defer func() {
		if state.dispatchErr != nil {
			fixedAttempt.finish()
		}
	}()
	ctx, state.dispatchErr = s.prepareQueuedBuiltinIntent(ctx, queuedMsg)
	if state.dispatchErr != nil {
		return
	}
	s.deliverQueuedPassthroughPrompt(ctx, identity, queuedMsg, &state)
	if state.dispatchErr == nil {
		reservation.markProviderAccepted()
	}
}

// admitQueuedPassthroughTurn gates passthrough input before the running claim
// and PTY write. The ticket is held until the caller returns, after the running
// state transition has made the session counted.
func (s *Service) admitQueuedPassthroughTurn(
	ctx context.Context, identity messagequeue.QueueSessionIdentity,
) (*messageTurnReservation, *messageTurnCapacityRefusal) {
	if s.sessionCeiling == nil {
		return nil, nil
	}
	return s.sessionCeiling.admitTurn(ctx, turnAdmissionRequest{
		taskID: identity.TaskID, sessionID: identity.SessionID,
		incarnationID: identity.SessionIncarnationID,
		intent:        turnCapacityBounded, seam: "queued_passthrough",
	})
}

type queuedPassthroughExecutionState struct {
	userMessageRecorded            bool
	deliveryAttempted              bool
	dispatchErr                    error
	finishRunning                  func()
	initialCreatePromptExecutionID string
	initialCreatePromptTurnID      string
	initialCreatePromptGeneration  uint64
}

func (s *Service) finishQueuedPassthroughExecution(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	reservation *queuedDispatchReservation,
	state *queuedPassthroughExecutionState,
) {
	if state.dispatchErr != nil {
		s.reconcileQueuedCIAutoFixDispatchFailure(ctx, queuedMsg)
		if initialCreatePromptPassthroughQueued(queuedMsg.Metadata) {
			s.retireInitialCreatePromptPassthroughForQueueEvent(
				ctx,
				queuedMsg.SessionID,
				identity.SessionIncarnationID,
				state.initialCreatePromptExecutionID,
				state.initialCreatePromptTurnID,
				state.initialCreatePromptGeneration,
			)
		}
	}
	s.finishQueuedMessageExecution(
		ctx, identity.SessionID, identity.SessionID, queuedMsg, reservation,
		isLifecycleAutomationMessage(queuedMsg),
		state.userMessageRecorded, state.deliveryAttempted, state.dispatchErr,
	)
	if _, refusedForCapacity := messageTurnCapacityRefusalOf(state.dispatchErr); refusedForCapacity {
		s.clearQueuedDispatchInFlightForCapacityRefusal(identity.SessionID, reservation)
	} else {
		s.clearQueuedDispatchInFlightIfCurrent(identity.SessionID, reservation)
		if (reservation == nil || reservation.requiredExecutionID == "") &&
			!isBuiltinIntentError(state.dispatchErr) {
			s.drainQueuedDispatchIfPending(ctx, identity.SessionID)
		}
	}
	s.finishPassthroughRunningIfCurrent(ctx, identity, state.finishRunning)
	if s.onQueuedMessageExecutionComplete != nil {
		s.onQueuedMessageExecutionComplete()
	}
}

func (s *Service) finishPassthroughRunningIfCurrent(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	finishRunning func(),
) {
	if finishRunning == nil {
		return
	}
	current, err := s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
	if err == nil && current == identity {
		finishRunning()
	}
}

func (s *Service) validateQueuedPassthroughDelivery(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
) error {
	current, err := s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
	if err != nil || current != identity {
		return errLifecyclePromptReservationSuperseded
	}
	session, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil {
		return err
	}
	if session == nil || session.TaskID != identity.TaskID ||
		session.QueueIncarnationID != identity.SessionIncarnationID {
		return errLifecyclePromptReservationSuperseded
	}
	if err := s.checkSessionPromptable(
		identity.TaskID, identity.SessionID, session.State,
	); err != nil {
		return err
	}
	if s.sessionHasPendingClarification(ctx, identity.SessionID) {
		return ErrSessionNotPromptable
	}
	return nil
}

func (s *Service) deliverQueuedPassthroughPrompt(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	state *queuedPassthroughExecutionState,
) {
	if state.dispatchErr = s.prepareQueuedCIAutoFixOutcomeProtocol(ctx, queuedMsg); state.dispatchErr != nil {
		return
	}
	attachments := queuedMessageAttachmentsToV1(queuedMsg.Attachments)
	promptContent := queuedMessagePromptContent(queuedMsg)
	if state.dispatchErr = s.recordQueuedUserMessage(ctx, queuedMsg, attachments); state.dispatchErr != nil {
		return
	}
	state.userMessageRecorded, _ = queuedMsg.Metadata[metaKeyUserMessageRecorded].(bool)
	if preparer, ok := s.agentManager.(passthroughRunningPreparer); ok {
		state.finishRunning, state.dispatchErr = preparer.PreparePassthroughRunning(identity.SessionID)
		if state.dispatchErr != nil {
			return
		}
	}
	// PreparePassthroughRunning has claimed the execution that will publish the
	// running event. Bind evidence only after that claim, so a replacement or a
	// delayed predecessor cannot consume the marker during queue replay.
	if initialCreatePromptPassthroughQueued(queuedMsg.Metadata) {
		s.armQueuedInitialCreatePromptPassthrough(ctx, queuedMsg, identity)
		state.initialCreatePromptTurnID = s.initialCreatePromptCurrentTurnID(ctx, queuedMsg.SessionID)
		state.initialCreatePromptGeneration = s.promptGenerationForSession(ctx, queuedMsg.SessionID)
		if s.agentManager != nil {
			state.initialCreatePromptExecutionID, _ = s.agentManager.GetExecutionIDForSession(
				ctx, queuedMsg.SessionID,
			)
		}
	}
	if state.dispatchErr = s.markQueuedPassthroughDeliveryAttempt(
		ctx, identity, queuedMsg, state,
	); state.dispatchErr != nil {
		return
	}
	if state.finishRunning != nil {
		state.dispatchErr = s.writePassthroughPrompt(ctx, identity.SessionID, promptContent)
		return
	}
	// Older manager implementations cannot split the state transition from
	// its event publication. Preserve their established delivery path.
	state.dispatchErr = s.deliverPassthroughPrompt(ctx, identity.SessionID, promptContent)
}

func (s *Service) markQueuedPassthroughDeliveryAttempt(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	state *queuedPassthroughExecutionState,
) error {
	if !queuedMsg.IsDurablePlanComment() {
		return nil
	}
	if err := s.messageQueue.MarkDeliveryAttemptedForSession(
		ctx, identity, []messagequeue.QueuedMessage{*queuedMsg},
	); err != nil {
		return err
	}
	state.deliveryAttempted = true
	queuedMsg.Metadata[messagequeue.MetadataDeliveryAttempted] = true
	return nil
}

// executeQueuedMessageWithReservation dispatches one queue entry under its current session ownership.
func (s *Service) executeQueuedMessageWithReservation(
	callerSessionID string,
	queuedMsg *messagequeue.QueuedMessage,
	reservation *queuedDispatchReservation,
) {
	promptCtx := context.Background() // Use a fresh context for async execution
	reservedSessionID := queuedMsg.SessionID
	if reservation == nil {
		reservation = s.queuedDispatchReservationForEntry(reservedSessionID, queuedMsg.ID)
	}
	allowFollowupDrain := reservation == nil || reservation.requiredExecutionID == ""
	promptCtx = s.queuedRecoveryContext(promptCtx, reservation)
	admittedCtx, releaseAdmission, admitErr := s.acquireSessionLaunchAdmission(promptCtx, reservedSessionID)
	if admitErr != nil {
		s.clearQueuedDispatchInFlightIfCurrent(reservedSessionID, reservation)
		if errors.Is(admitErr, ErrSessionOperationBusy) {
			allowFollowupDrain = false
			s.requeueMessageForReservation(promptCtx, reservation, queuedMsg, "session-shutdown-busy")
		} else {
			s.logger.Warn("queued dispatch admission failed",
				zap.String("session_id", reservedSessionID),
				zap.String("queue_id", queuedMsg.ID),
				zap.Error(admitErr))
		}
		return
	}
	defer releaseAdmission()
	promptCtx = admittedCtx
	defer func() {
		s.clearQueuedDispatchInFlightIfCurrent(reservedSessionID, reservation)
		s.consumeIdleDuringDispatch(reservedSessionID, reservation, allowFollowupDrain)
		if allowFollowupDrain {
			s.drainQueuedDispatchIfPending(promptCtx, reservedSessionID)
		}
		if s.onQueuedMessageExecutionComplete != nil {
			s.onQueuedMessageExecutionComplete()
		}
	}()
	lifecyclePrompt := isLifecycleAutomationMessage(queuedMsg)

	if reservation != nil && reservation.identity.SessionIncarnationID != "" {
		current, err := s.messageQueue.ResolveSessionIdentity(
			promptCtx,
			reservation.identity.TaskID,
			reservation.identity.SessionID,
		)
		if err != nil || current != reservation.identity {
			s.logger.Info("discarding queued dispatch for replaced session",
				zap.String("session_id", callerSessionID),
				zap.String("task_id", queuedMsg.TaskID),
				zap.String("queue_id", queuedMsg.ID))
			s.discardLifecycleReservationForReplacedSession(
				promptCtx,
				queuedMsg,
				reservation.identity,
			)
			return
		}
	}
	if reservation != nil && reservation.requiredExecutionID != "" {
		if err := s.validateRequiredQueueDispatchExecution(
			promptCtx, reservedSessionID, reservation.requiredExecutionID,
		); err != nil {
			s.finishQueuedMessageExecution(
				promptCtx, callerSessionID, reservedSessionID, queuedMsg, reservation,
				lifecyclePrompt, false, false, err,
			)
			return
		}
	}
	lowDiskContinuation, authorityErr := s.validateLowDiskResumeQueueEntry(promptCtx, queuedMsg)
	if authorityErr != nil {
		allowFollowupDrain = false
		if errors.Is(authorityErr, errLowDiskResumeSuperseded) {
			s.discardSupersededLowDiskResumeQueueEntry(promptCtx, reservation, queuedMsg)
		} else {
			s.logger.Warn("could not verify low-disk continuation authority before dispatch",
				zap.String("session_id", reservedSessionID), zap.String("queue_id", queuedMsg.ID), zap.Error(authorityErr))
			s.requeueMessageForReservation(promptCtx, reservation, queuedMsg, "low-disk-resume-authority-retry")
		}
		return
	}
	if _, managed := managedInputIDFromQueueMessage(queuedMsg); managed && queuedMsg.IsDeliveryAttempted() {
		var identity messagequeue.QueueSessionIdentity
		if reservation != nil {
			identity = reservation.identity
		}
		var identityErr error
		if identity.SessionIncarnationID == "" && s.messageQueue != nil {
			identity, identityErr = s.messageQueue.ResolveSessionIdentity(promptCtx, queuedMsg.TaskID, queuedMsg.SessionID)
		}
		if identityErr != nil || identity.SessionIncarnationID == "" {
			allowFollowupDrain = false
			s.logger.Warn("managed input has a prior dispatch attempt but its queue identity cannot be resolved",
				zap.String("task_id", queuedMsg.TaskID), zap.String("session_id", queuedMsg.SessionID),
				zap.String("queue_id", queuedMsg.ID), zap.Error(identityErr))
			return
		}
		reconciled, reconcileErr := s.reconcileAttemptedManagedInput(promptCtx, identity, queuedMsg)
		if reconcileErr != nil || !reconciled {
			allowFollowupDrain = false
			s.logger.Warn("managed input dispatch attempt could not be reconciled; retaining it without replay",
				zap.String("task_id", queuedMsg.TaskID), zap.String("session_id", queuedMsg.SessionID),
				zap.String("queue_id", queuedMsg.ID), zap.Error(reconcileErr))
		}
		return
	}

	if s.isSessionResetInProgress(queuedMsg.SessionID) {
		s.logger.Warn("queued message execution deferred due to context reset in progress",
			zap.String("session_id", callerSessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID))
		s.requeueMessageForReservation(promptCtx, reservation, queuedMsg, "workflow-auto-start-reset-retry")
		return
	}
	if lifecyclePrompt && !s.lifecycleQueuedDispatchIsCurrent(promptCtx, queuedMsg) {
		s.logger.Info("discarding stale lifecycle dispatch before workflow side effects",
			zap.String("session_id", callerSessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID))
		if reservation != nil {
			s.discardLifecycleReservationForReplacedSession(
				promptCtx,
				queuedMsg,
				reservation.identity,
			)
		}
		return
	}
	if isAgentSubscriptionQueueMessage(queuedMsg) {
		identity := messagequeue.QueueSessionIdentity{}
		if reservation != nil {
			identity = reservation.identity
		} else if s.messageQueue != nil {
			identity, _ = s.messageQueue.ResolveSessionIdentity(
				promptCtx, queuedMsg.TaskID, queuedMsg.SessionID,
			)
		}
		if !s.guardAgentSubscriptionDispatch(promptCtx, identity, queuedMsg) {
			return
		}
	}
	workflowEntry, entryErr := queuedWorkflowStartPromptEntry(queuedMsg)
	if entryErr == nil {
		entryErr = s.validateWorkflowStartPromptEntry(promptCtx, queuedMsg.TaskID, workflowEntry)
	}
	if entryErr != nil {
		if errors.Is(entryErr, errWorkflowStartPromptEntryUnavailable) {
			allowFollowupDrain = false
		}
		s.finishQueuedMessageExecution(
			promptCtx, callerSessionID, reservedSessionID, queuedMsg, reservation,
			lifecyclePrompt, false, false, entryErr,
		)
		return
	}
	if queuedMsg.IsWorkflowEndpointHeld() {
		allowFollowupDrain = false
		s.finishQueuedMessageExecution(
			promptCtx, callerSessionID, reservedSessionID, queuedMsg, reservation,
			lifecyclePrompt, false, false, errWorkflowEndpointPromptHeld,
		)
		return
	}
	claimEntryID, handoffDone := s.claimQueuedMessageHandoff(
		promptCtx, callerSessionID, queuedMsg, reservation,
	)
	if handoffDone {
		return
	}

	var intentErr error
	promptCtx, intentErr = s.prepareQueuedBuiltinIntent(promptCtx, queuedMsg)
	if intentErr != nil {
		allowFollowupDrain = false
		s.finishQueuedMessageExecution(promptCtx, callerSessionID, reservedSessionID, queuedMsg, reservation, lifecyclePrompt, false, false, intentErr)
		return
	}
	attachments := queuedMessageAttachmentsToV1(queuedMsg.Attachments)
	if err := s.prepareQueuedCIAutoFixOutcomeProtocol(promptCtx, queuedMsg); err != nil {
		s.reconcileQueuedCIAutoFixDispatchFailure(promptCtx, queuedMsg)
		s.finishQueuedMessageExecution(
			promptCtx, callerSessionID, reservedSessionID, queuedMsg, reservation,
			lifecyclePrompt, false, false, err,
		)
		return
	}
	promptContent := queuedMessagePromptContent(queuedMsg)
	var promptReferenceContext string
	var preparedPromptContent *string
	moveInstructions, _ := queuedMsg.Metadata[metaKeyWorkflowMoveInstructions].(bool)
	if isQueuedWorkflowAutoStart(queuedMsg) || moveInstructions {
		recipient, loadErr := s.repo.GetTaskSession(promptCtx, queuedMsg.SessionID)
		if loadErr != nil || recipient == nil || recipient.IsAdHoc() {
			allowFollowupDrain = false
			if loadErr == nil {
				loadErr = messagequeue.ErrSessionIdentityMismatch
			}
			s.finishQueuedMessageExecution(promptCtx, callerSessionID, reservedSessionID, queuedMsg, reservation, lifecyclePrompt, false, false, loadErr)
			return
		}
		passthrough := (s.agentManager != nil && s.agentManager.IsPassthroughSession(promptCtx, queuedMsg.SessionID)) ||
			s.resolveIsPassthroughForLaunch(promptCtx, queuedMsg.SessionID)
		// Resolve workflow aliases at the drain boundary, before persistence.
		// Recovery must carry this exact server-generated context because the
		// shared saved definition can change while PromptAgent is in flight.
		promptContent, promptReferenceContext = s.expandPromptReferencesWithContext(
			promptCtx, promptContent, passthrough,
		)
		preparedPromptContent = &promptContent
	}
	userMessageRecorded := false
	deliveryAttempted := false

	// Call promptTask with this entry's ID as a second ownership check. The
	// worker already claimed the handoff before visible side effects; promptTask
	// revalidates that ownership while it marks the session RUNNING.
	var dispatchIdentity messagequeue.QueueSessionIdentity
	if reservation != nil {
		dispatchIdentity = reservation.identity
	}
	afterClaim := s.queuedMessageAfterClaim(
		promptCtx, dispatchIdentity, queuedMsg, attachments, lifecyclePrompt, &userMessageRecorded,
		preparedPromptContent,
	)
	if workflowEntry != nil {
		previousAfterClaim := afterClaim
		afterClaim = func() error {
			if err := s.validateWorkflowStartPromptEntry(promptCtx, queuedMsg.TaskID, workflowEntry); err != nil {
				return err
			}
			if previousAfterClaim != nil {
				return previousAfterClaim()
			}
			return nil
		}
	}
	afterClaim = s.lowDiskResumeClaimAdmission(
		promptCtx, reservedSessionID, queuedMsg, lowDiskContinuation, afterClaim,
	)
	afterDispatch := s.queuedMessageAfterDispatch(promptCtx, queuedMsg, lifecyclePrompt)
	var beforeDispatch func() error
	var afterDispatchAdmission func() error
	managedInputID, managedInput := managedInputIDFromQueueMessage(queuedMsg)
	if managedInput {
		afterDispatch = nil
	}
	managedInputRecorded := false
	if managedInput {
		beforeDispatch = func() error {
			if s.messageQueue == nil || dispatchIdentity.SessionIncarnationID == "" {
				return errors.New("managed input dispatch requires an exact queue identity")
			}
			if err := s.messageQueue.MarkDeliveryAttemptedForSession(
				promptCtx, dispatchIdentity, []messagequeue.QueuedMessage{*queuedMsg},
			); err != nil {
				return err
			}
			deliveryAttempted = true
			queuedMsg.Metadata[messagequeue.MetadataDeliveryAttempted] = true
			markQueuedUserMessageRecorded(queuedMsg)
			return nil
		}
	} else if queuedMsg.IsDurablePlanComment() {
		afterDispatchAdmission = s.planCommentDeliveryBoundary(
			promptCtx, dispatchIdentity, queuedMsg, &deliveryAttempted,
		)
	}
	if workflowEntry != nil {
		previousBeforeDispatch := beforeDispatch
		beforeDispatch = func() error {
			if err := s.validateWorkflowStartPromptEntry(promptCtx, queuedMsg.TaskID, workflowEntry); err != nil {
				return err
			}
			if previousBeforeDispatch != nil {
				return previousBeforeDispatch()
			}
			return nil
		}
	}
	deliveryProtocol, deliverySubmissionID, deliveryPayloadHash := queuedMsg.DeliverySubmission()
	requiredLiveExecutionID := ""
	if reservation != nil {
		requiredLiveExecutionID = reservation.requiredExecutionID
	}
	options := promptTaskOptions{
		capacityIntent:          queuedMessageCapacityIntent(queuedMsg),
		claimEntryID:            claimEntryID,
		lifecyclePrompt:         lifecyclePrompt,
		requiredLiveExecutionID: requiredLiveExecutionID,
		afterClaim:              afterClaim,
		afterDispatch:           afterDispatch,
		beforeDispatch:          beforeDispatch,
		afterDispatchAdmission:  afterDispatchAdmission,
		disableDispatchRetry:    queuedMsg.IsDurablePlanComment() || managedInput,
		configModeOverride:      workflowQueuedConfigModeOverride(queuedMsg),
		workflowEndpointHold:    s.workflowEndpointHoldForQueuedPrompt(promptCtx, queuedMsg),
		onAccepted: func(turnID string) {
			reservation.markProviderAccepted()
			s.bindQueuedCIAutoFixAttempt(promptCtx, queuedMsg, turnID)
			if !managedInput {
				return
			}
			identity := dispatchIdentity
			if identity.SessionIncarnationID == "" && s.messageQueue != nil {
				identity, _ = s.messageQueue.ResolveSessionIdentity(promptCtx, queuedMsg.TaskID, queuedMsg.SessionID)
			}
			var recordErr error
			managedInputRecorded, recordErr = s.recordManagedInputAcceptance(promptCtx, identity, queuedMsg, turnID)
			if recordErr != nil {
				s.logger.Error("failed to record accepted managed input execution",
					zap.String("task_id", queuedMsg.TaskID), zap.String("session_id", queuedMsg.SessionID),
					zap.String("input_id", managedInputID), zap.String("turn_id", turnID), zap.Error(recordErr))
			} else if managedInputRecorded {
				s.publishQueueStatusEventForIdentity(promptCtx, identity)
			}
		},
		deliveryProtocol:     deliveryProtocol,
		deliverySubmissionID: deliverySubmissionID,
		deliveryPayloadHash:  deliveryPayloadHash,
	}
	if !lifecyclePrompt && !queuedMsg.IsDurablePlanComment() {
		options.deliveryClaimUpdater = s.queueDeliveryUpdater(queuedMsg)
	}
	if preparedPromptContent != nil {
		options.promptAlreadyComposed = true
		options.fallbackUsesEffectivePrompt = true
		options.promptReferenceContext = promptReferenceContext
	}
	_, err := s.promptTask(promptCtx, queuedMsg.TaskID, queuedMsg.SessionID,
		promptContent, queuedMsg.Model, queuedMsg.PlanMode, attachments, false,
		launchOriginAutomatic,
		options)
	var turnStartRestart *queuedTurnStartRestartError
	if errors.Is(err, errWorkflowEndpointPromptHeld) {
		// Head selection skips the held row, so entries behind it can run.
		s.markQueuedDispatchDrainPending(reservedSessionID)
		s.finishQueuedMessageExecution(
			promptCtx, callerSessionID, reservedSessionID, queuedMsg, reservation,
			lifecyclePrompt, userMessageRecorded, deliveryAttempted, err,
		)
		return
	}
	if errors.As(err, &turnStartRestart) {
		// The entry is back in a queue and nothing was recorded or prompted:
		// release this worker's reservation, then let the owning queue drain it.
		s.clearQueuedDispatchInFlightIfCurrent(reservedSessionID, reservation)
		s.finishQueuedTurnStartRestart(promptCtx, queuedMsg, turnStartRestart)
		return
	}
	if err != nil {
		if errors.Is(err, errLowDiskResumeSuperseded) {
			allowFollowupDrain = false
			s.discardSupersededLowDiskResumeQueueEntry(promptCtx, reservation, queuedMsg)
			return
		}
		if errors.Is(err, errWorkflowStartPromptEntryUnavailable) {
			allowFollowupDrain = false
		}
		if _, refusedForCapacity := messageTurnCapacityRefusalOf(err); refusedForCapacity {
			// The refusal restores the head and registers a capacity wait. An
			// immediate tail drain would take the same head back before the
			// release signal and spin.
			allowFollowupDrain = false
		}
		s.reconcileQueuedCIAutoFixDispatchFailure(promptCtx, queuedMsg)
		if initialCreatePromptPassthroughQueued(queuedMsg.Metadata) {
			s.retireInitialCreatePromptPassthroughForQueueEvent(
				promptCtx,
				queuedMsg.SessionID,
				dispatchIdentity.SessionIncarnationID,
				"",
				"",
				0,
			)
		}
	}
	if deliveryAttempted && err != nil && !reservation.userStoppedBeforeDispatch(err) &&
		s.requeueUndispatchedDelivery(promptCtx, dispatchIdentity, queuedMsg, err) {
		// A persistent failure waits for the next ready signal instead of spinning.
		allowFollowupDrain = false
		return
	}
	if managedInput && deliveryAttempted {
		identity := dispatchIdentity
		if identity.SessionIncarnationID == "" && s.messageQueue != nil {
			identity, _ = s.messageQueue.ResolveSessionIdentity(promptCtx, queuedMsg.TaskID, queuedMsg.SessionID)
		}
		if reservation.userStoppedBeforeDispatch(err) {
			// Stop proved the prompt unsent, so the input is cancelled rather
			// than reconciled as an attempt whose outcome is unknown.
			s.cancelStoppedManagedInput(promptCtx, identity, queuedMsg, managedInputID)
			s.clearQueuedDispatchInFlightIfCurrent(reservedSessionID, reservation)
			return
		}
		if !managedInputRecorded {
			reconciled, reconcileErr := s.reconcileAttemptedManagedInput(promptCtx, identity, queuedMsg)
			if reconcileErr != nil || !reconciled {
				allowFollowupDrain = false
				s.logger.Error("accepted managed input could not be reconciled; retaining its attempted queue entry",
					zap.String("task_id", queuedMsg.TaskID), zap.String("session_id", queuedMsg.SessionID),
					zap.String("input_id", managedInputID), zap.Error(reconcileErr))
			}
			return
		}
		// The receipt transition atomically removed this managed row from the
		// shared FIFO. Ordinary acknowledgement could race a successor input.
		return
	}
	if isBuiltinIntentError(err) {
		allowFollowupDrain = false
	}
	s.finishQueuedMessageExecution(
		promptCtx, callerSessionID, reservedSessionID, queuedMsg, reservation,
		lifecyclePrompt, userMessageRecorded, deliveryAttempted, err,
	)
	if _, refusedForCapacity := messageTurnCapacityRefusalOf(err); refusedForCapacity {
		s.clearQueuedDispatchInFlightForCapacityRefusal(reservedSessionID, reservation)
	} else {
		s.clearQueuedDispatchInFlightIfCurrent(reservedSessionID, reservation)
	}
	if err == nil {
		// A ready event can arrive while this worker still owns the reservation.
		// Retry through the public guarded drain after releasing that marker so a
		// later FIFO entry is not stranded when the ready handler backed off.
		s.drainQueuedMessageForPromptableSession(promptCtx, reservedSessionID)
	}

}

// cancelStoppedManagedInput settles an accepted managed input whose prompt the
// user stopped before dispatch. CancelManagedInput also removes its FIFO row.
func (s *Service) cancelStoppedManagedInput(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	inputID string,
) {
	if s.managedInputStorage == nil {
		return
	}
	if _, _, err := s.managedInputStorage.CancelManagedInput(ctx, identity, inputID); err != nil {
		s.logger.Error("failed to cancel managed input stopped before dispatch",
			zap.String("task_id", queuedMsg.TaskID), zap.String("session_id", queuedMsg.SessionID),
			zap.String("input_id", inputID), zap.Error(err))
		return
	}
	s.logger.Info("managed input stopped before dispatch",
		zap.String("task_id", queuedMsg.TaskID), zap.String("session_id", queuedMsg.SessionID),
		zap.String("input_id", inputID))
}

func (s *Service) queuedMessageAfterClaim(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	attachments []v1.MessageAttachment,
	lifecyclePrompt bool,
	userMessageRecorded *bool,
	preparedPromptContent *string,
) func() error {
	alreadyRecorded, _ := queuedMsg.Metadata[metaKeyUserMessageRecorded].(bool)
	if userMessageRecorded != nil {
		*userMessageRecorded = alreadyRecorded
	}
	return func() error {
		if !s.queuedDispatchIdentityIsCurrent(ctx, identity) {
			return errLifecyclePromptReservationSuperseded
		}
		if lifecyclePrompt && !s.lifecycleQueuedDispatchIsCurrent(ctx, queuedMsg) {
			return errLifecyclePromptReservationSuperseded
		}
		if err := s.applyQueuedTurnStartAfterClaim(ctx, identity, queuedMsg, lifecyclePrompt); err != nil {
			return err
		}
		if queuedMsg.IsDurablePlanComment() {
			// Record the transcript only after on_turn_start settled which
			// session owns this delivery, matching the direct send path.
			if err := s.recordQueuedUserMessage(ctx, queuedMsg, attachments); err != nil {
				return err
			}
			if userMessageRecorded != nil {
				*userMessageRecorded = true
			}
			return nil
		}
		if !alreadyRecorded {
			if err := s.recordQueuedUserMessageWithPromptContent(
				ctx, queuedMsg, attachments, preparedPromptContent,
			); err != nil {
				if lifecyclePrompt || isServerWorkflowWaitWake(queuedMsg) {
					return err
				}
			} else if userMessageRecorded != nil && s.messageCreator != nil {
				*userMessageRecorded = true
			}
		}
		s.armQueuedInitialCreatePromptPassthroughForLaunch(ctx, queuedMsg, identity)
		return nil
	}
}

// applyQueuedTurnStartAfterClaim runs on_turn_start for a claimed queued
// entry while the synchronous after-claim callback still owns the session's
// dispatch guard, so profile retirement must not acquire it again. When the
// step can transition, the entry first returns to its queue and the dispatch
// restarts from the session that owns the task afterwards.
func (s *Service) applyQueuedTurnStartAfterClaim(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	lifecyclePrompt bool,
) error {
	if turnStartAlreadyProcessed(queuedMsg.Metadata) {
		return nil
	}
	session, err := s.repo.GetTaskSession(ctx, queuedMsg.SessionID)
	if err != nil || !s.queuedSessionMatchesIdentity(session, identity) {
		return nil
	}
	workflowCtx := withWorkflowProfileSwitchGuardHeld(ctx, session.ID, "")
	capture := &workflowTurnStartCapture{}
	workflowCtx = withWorkflowTurnStartCapture(workflowCtx, capture)
	transitionRequeue, beforeTransition := s.newQueuedTurnStartTransitionRequeue(
		ctx, identity, queuedMsg, lifecyclePrompt,
	)
	_, turnStartErr := s.processOnTurnStartViaEngineResultWithBeforeTransition(
		workflowCtx, queuedMsg.TaskID, session, beforeTransition,
	)
	if transitionRequeue == nil {
		// Preserve the existing lifecycle and managed-input behavior. These
		// entries have their own delivery boundary and do not restart here.
		return nil
	}
	if transitionRequeue.requeued {
		restart := &queuedTurnStartRestartError{sourceSessionID: session.ID, turnStartErr: turnStartErr}
		if turnStartErr == nil && capture.applied {
			restart.redrainSessionID = capture.recipientSessionID
			if restart.redrainSessionID == "" {
				restart.redrainSessionID = session.ID
			}
		} else if turnStartErr == nil {
			restart.turnStartErr = errors.New("queued on_turn_start transition was not committed")
		}
		return restart
	}
	if turnStartErr == nil {
		return nil
	}
	if transitionRequeue.attempted {
		return turnStartErr
	}
	if err := s.requeueQueuedTurnStartEntry(ctx, identity, queuedMsg, false); err != nil {
		return errors.Join(turnStartErr, err)
	}
	return &queuedTurnStartRestartError{sourceSessionID: session.ID, turnStartErr: turnStartErr}
}

func (s *Service) planCommentDeliveryBoundary(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
	deliveryAttempted *bool,
) func() error {
	return func() error {
		if identity.SessionIncarnationID == "" {
			resolved, err := s.messageQueue.ResolveSessionIdentity(ctx, queuedMsg.TaskID, queuedMsg.SessionID)
			if err != nil {
				return err
			}
			identity = resolved
		}
		if err := s.messageQueue.MarkDeliveryAttemptedForSession(
			ctx, identity, []messagequeue.QueuedMessage{*queuedMsg},
		); err != nil {
			return err
		}
		if deliveryAttempted != nil {
			*deliveryAttempted = true
		}
		queuedMsg.Metadata[messagequeue.MetadataDeliveryAttempted] = true
		markQueuedUserMessageRecorded(queuedMsg)
		return nil
	}
}

func (s *Service) queuedDispatchIdentityIsCurrent(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
) bool {
	if identity.SessionIncarnationID == "" {
		return true
	}
	current, err := s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
	return err == nil && current == identity
}

func (s *Service) queuedSessionMatchesIdentity(
	session *models.TaskSession,
	identity messagequeue.QueueSessionIdentity,
) bool {
	if session == nil {
		return false
	}
	return identity.SessionIncarnationID == "" ||
		(session.TaskID == identity.TaskID &&
			session.ID == identity.SessionID &&
			session.QueueIncarnationID == identity.SessionIncarnationID)
}

func (s *Service) finishQueuedMessageExecution(
	ctx context.Context,
	callerSessionID, reservedSessionID string,
	queuedMsg *messagequeue.QueuedMessage,
	reservation *queuedDispatchReservation,
	lifecyclePrompt, userMessageRecorded, deliveryAttempted bool,
	err error,
) {
	if reservation.userStoppedBeforeDispatch(err) {
		s.acknowledgeStoppedQueueEntry(ctx, reservedSessionID, queuedMsg, reservation)
		return
	}
	exactReservation := reservation != nil && reservation.identity.SessionIncarnationID != ""
	if errors.Is(err, errWorkflowEndpointPromptHeld) {
		if userMessageRecorded {
			markQueuedUserMessageRecorded(queuedMsg)
		}
		if exactReservation {
			s.restoreQueuedMessageForSession(ctx, reservation.identity, queuedMsg)
		} else {
			s.restoreQueuedMessage(ctx, queuedMsg)
		}
		return
	}
	if errors.Is(err, errWorkflowStartPromptEntrySuperseded) {
		if !s.recoverSupersededWorkflowPromptHandoff(ctx, queuedMsg, reservation) {
			if exactReservation && queuedMsg.IsDurableDelivery() {
				s.acknowledgeLifecycleQueueEntryForSession(ctx, reservation.identity, queuedMsg)
			} else {
				s.acknowledgeOrdinaryQueueEntry(ctx, reservedSessionID, queuedMsg)
			}
		}
		return
	}
	if errors.Is(err, errWorkflowStartPromptEntryUnavailable) || errors.Is(err, ErrCeilingEntryDispatchCommitted) {
		if exactReservation {
			_ = s.requeueMessageForSession(ctx, reservation.identity, queuedMsg, "workflow-auto-start-retry")
		} else {
			s.requeueMessage(ctx, queuedMsg, "workflow-auto-start-retry")
		}
		return
	}
	if deliveryAttempted && err != nil {
		s.logPossiblyDeliveredAcknowledgement(queuedMsg, err)
		if exactReservation {
			s.acknowledgeLifecycleQueueEntryForSession(ctx, reservation.identity, queuedMsg)
		} else {
			s.acknowledgeLifecycleQueueEntry(ctx, reservedSessionID, queuedMsg)
		}
		return
	}
	if errors.Is(err, errLifecyclePromptReservationSuperseded) {
		s.logger.Info("discarding stale lifecycle dispatch after final claim",
			zap.String("session_id", callerSessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID))
		if exactReservation {
			s.discardLifecycleReservationForReplacedSession(ctx, queuedMsg, reservation.identity)
		}
		return
	}
	if errors.Is(err, errTaskPRNoPromptableSession) && isAgentSubscriptionQueueMessage(queuedMsg) {
		if exactReservation {
			s.discardLifecycleReservationForReplacedSession(ctx, queuedMsg, reservation.identity)
		}
		return
	}
	if errors.Is(err, errLifecyclePromptInactive) {
		if exactReservation {
			s.acknowledgeLifecycleQueueEntryForSession(ctx, reservation.identity, queuedMsg)
		} else {
			s.acknowledgeLifecycleQueueEntry(ctx, reservedSessionID, queuedMsg)
		}
		return
	}
	var reselected *lifecyclePromptReselectedError
	if errors.As(err, &reselected) {
		if !exactReservation {
			retry := *queuedMsg
			retry.SessionID = reselected.sessionID
			if s.requeueLifecycleMessage(
				ctx, &retry, retry.QueuedBy, messageCoalesceKey(&retry),
			) {
				s.acknowledgeLifecycleQueueEntry(ctx, reservedSessionID, queuedMsg)
			}
			return
		}
		destination, resolveErr := s.messageQueue.ResolveSessionIdentity(
			ctx, queuedMsg.TaskID, reselected.sessionID,
		)
		if resolveErr != nil {
			s.logPostClaimQueueMutationFailure("resolve reselected lifecycle session", reservation.identity, queuedMsg, resolveErr)
			return
		}
		retry := *queuedMsg
		retry.SessionID = destination.SessionID
		_, requeueErr := s.requeueLifecycleMessageForSession(
			ctx, destination, &retry, retry.QueuedBy, messageCoalesceKey(&retry),
		)
		if requeueErr == nil {
			s.acknowledgeLifecycleQueueEntryForSession(ctx, reservation.identity, queuedMsg)
		}
		return
	}
	if errors.Is(err, errQueuedDispatchSuperseded) {
		// A newer dispatch for this same session (e.g. a second parent
		// interrupt cancelling and re-taking while this one was still
		// settling) won the claim first. This entry's content still
		// matters — steering messages are not silently dropped — so
		// requeue it instead of losing it; it will be delivered once the
		// winning turn completes naturally.
		s.logger.Info("queued message superseded by a newer dispatch for the same session before it could be prompted; requeueing",
			zap.String("session_id", callerSessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID))
		if exactReservation {
			_ = s.requeueMessageForSession(ctx, reservation.identity, queuedMsg, "superseded-by-newer-dispatch")
		} else {
			s.requeueMessage(ctx, queuedMsg, "superseded-by-newer-dispatch")
		}
		return
	}
	var acceptedDispatch *acceptedPromptDispatchError
	if errors.As(err, &acceptedDispatch) {
		s.logger.Error("queued prompt was accepted but post-dispatch handling failed",
			zap.String("session_id", callerSessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(err))
		if lifecyclePrompt {
			s.acknowledgeLifecycleQueueEntry(ctx, reservedSessionID, queuedMsg)
		} else {
			s.acknowledgeOrdinaryQueueEntry(ctx, reservedSessionID, queuedMsg)
		}
		return
	}
	if s.retainQueuedMessageForDynamicRouteAction(
		ctx, callerSessionID, queuedMsg, reservation, userMessageRecorded, err,
	) {
		return
	}
	if refusal, ok := messageTurnCapacityRefusalOf(err); ok {
		s.deferQueuedMessageForCapacity(ctx, queuedMsg, reservation, refusal)
		return
	}
	if s.retainQueuedMessageForFixedProfile(ctx, callerSessionID, queuedMsg, reservation, userMessageRecorded, err) {
		return
	}
	if isSessionRecoveryRequiredError(err) {
		if userMessageRecorded {
			markQueuedUserMessageRecorded(queuedMsg)
		}
		s.logger.Info("queued message retained for explicit session recovery",
			zap.String("session_id", callerSessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID))
		if reservation != nil && reservation.identity.SessionIncarnationID != "" {
			s.restoreQueuedMessageForSession(ctx, reservation.identity, queuedMsg)
		} else {
			s.restoreQueuedMessage(ctx, queuedMsg)
		}
		return
	}
	if errors.Is(err, ErrResumeAttemptCancelled) {
		if userMessageRecorded {
			markQueuedUserMessageRecorded(queuedMsg)
		}
		s.logger.Info("resume attempt cancelled before delivery; restoring queued message",
			zap.String("session_id", callerSessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID))
		if exactReservation {
			s.restoreQueuedMessageForSession(ctx, reservation.identity, queuedMsg)
		} else {
			s.restoreQueuedMessage(ctx, queuedMsg)
		}
		return
	}
	if err != nil {
		s.handleQueuedMessageExecutionError(
			ctx, callerSessionID, queuedMsg, reservation, lifecyclePrompt, userMessageRecorded, err,
		)
		return
	}
	if err == nil || errors.As(err, &acceptedDispatch) {
		s.recordProjectQueueConsumed(ctx, queuedMsg)
		if queuedPeerCorrection(queuedMsg) {
			steptelemetry.RecordWorkflowCorrectionLatency(queuedMsg.QueuedAt, time.Now().UTC())
		}
	}
	if queuedMsg.IsDurableDelivery() {
		if exactReservation {
			s.acknowledgeLifecycleQueueEntryForSession(ctx, reservation.identity, queuedMsg)
		} else {
			s.acknowledgeLifecycleQueueEntry(ctx, reservedSessionID, queuedMsg)
		}
	} else {
		s.acknowledgeOrdinaryQueueEntry(ctx, reservedSessionID, queuedMsg)
	}
}

func (s *Service) discardSupersededLowDiskResumeQueueEntry(
	ctx context.Context,
	reservation *queuedDispatchReservation,
	message *messagequeue.QueuedMessage,
) {
	if s.messageQueue == nil || message == nil {
		return
	}
	var err error
	if reservation != nil && reservation.identity.SessionIncarnationID != "" {
		_, err = s.messageQueue.RemoveEntryForSession(ctx, reservation.identity, message.ID)
	} else {
		_, err = s.messageQueue.RemoveEntryWithEntry(ctx, message.SessionID, message.ID)
	}
	if err != nil && !errors.Is(err, messagequeue.ErrEntryNotFound) {
		s.logger.Warn("failed to remove a superseded low-disk continuation from the session queue",
			zap.String("session_id", message.SessionID), zap.String("queue_id", message.ID), zap.Error(err))
		s.requeueMessageForReservation(context.WithoutCancel(ctx), reservation, message, "low-disk-resume-revoked")
		return
	}
	if reservation != nil && reservation.identity.SessionIncarnationID != "" {
		s.publishQueueStatusEventForIdentity(ctx, reservation.identity)
	} else {
		s.publishQueueStatusEvent(ctx, message.SessionID)
	}
}

func (s *Service) recoverSupersededWorkflowPromptHandoff(
	ctx context.Context,
	queuedMsg *messagequeue.QueuedMessage,
	reservation *queuedDispatchReservation,
) bool {
	if s.messageQueue == nil || queuedMsg == nil {
		return false
	}
	handoff := stepHandoffFromQueuedMetadata(queuedMsg.Metadata)
	if handoff == "" {
		return false
	}
	identity := messagequeue.QueueSessionIdentity{}
	if reservation != nil {
		identity = reservation.identity
	}
	if identity.SessionIncarnationID == "" {
		var err error
		identity, err = s.messageQueue.ResolveSessionIdentity(ctx, queuedMsg.TaskID, queuedMsg.SessionID)
		if err != nil {
			s.logger.Warn("failed to resolve identity for superseded workflow handoff",
				zap.String("task_id", queuedMsg.TaskID), zap.String("session_id", queuedMsg.SessionID), zap.Error(err))
			return true
		}
	}
	metadata := map[string]interface{}{messagequeue.MetadataStepHandoff: handoff}
	if recorded, _ := queuedMsg.Metadata[metaKeyUserMessageRecorded].(bool); recorded {
		metadata[metaKeyUserMessageRecorded] = true
	}
	_, err := s.messageQueue.QueueMessageWithMetadataForSession(
		ctx, identity, "", "", messagequeue.QueuedByWorkflow, false, nil, metadata,
	)
	if err == nil {
		s.publishQueueStatusEventForIdentity(ctx, identity)
		return false
	}
	handoffOnly := *queuedMsg
	handoffOnly.Content = ""
	handoffOnly.Model = ""
	handoffOnly.PlanMode = false
	handoffOnly.Attachments = nil
	handoffOnly.Metadata = metadata
	handoffOnly.QueuedBy = messagequeue.QueuedByWorkflow
	if requeueErr := s.requeueMessageForSession(ctx, identity, &handoffOnly, messagequeue.QueuedByWorkflow); requeueErr != nil {
		s.logger.Error("failed to retain handoff after superseded workflow prompt",
			zap.String("task_id", queuedMsg.TaskID), zap.String("session_id", queuedMsg.SessionID),
			zap.String("queue_id", queuedMsg.ID), zap.Error(errors.Join(err, requeueErr)))
		return true
	}
	return true
}

func (s *Service) handleQueuedMessageExecutionError(
	ctx context.Context,
	callerSessionID string,
	queuedMsg *messagequeue.QueuedMessage,
	reservation *queuedDispatchReservation,
	lifecyclePrompt, userMessageRecorded bool,
	err error,
) {
	// A provider that refused admission is busy, not broken: the message is
	// requeued and delivered on the next ready event.
	logFailure := s.logger.Error
	if isPromptAdmissionDeferredError(err) {
		logFailure = s.logger.Info
	}
	logFailure("failed to execute queued message",
		zap.String("session_id", callerSessionID),
		zap.String("task_id", queuedMsg.TaskID),
		zap.String("queue_id", queuedMsg.ID),
		zap.Error(err))

	manualRecovery := isManualRecoveryPromptError(err) || isBuiltinIntentError(err)
	_, seam3Refusal := isSeam3Refusal(err)
	passthroughAttachmentRecovery := !lifecyclePrompt &&
		len(queuedMsg.Attachments) > 0 &&
		s.agentManager != nil &&
		s.agentManager.IsPassthroughSession(ctx, queuedMsg.SessionID)
	uncertainDelivery := errors.Is(err, lifecycle.ErrUncertainPromptDelivery)
	ensureSessionRunningTimeout := isEnsureSessionRunningTimeout(err)
	var notSentErr *agentruntime.RequestNotSentError
	provenNotSent := errors.As(err, &notSentErr) && !uncertainDelivery &&
		!errors.Is(err, executor.ErrExecutionNotFound)
	if passthroughAttachmentRecovery ||
		(!uncertainDelivery && (lifecyclePrompt || queuedMsg.IsDurablePlanComment())) ||
		provenNotSent ||
		errors.Is(err, errLifecyclePromptClaim) ||
		errors.Is(err, errLifecyclePromptMessagePersistence) ||
		isSessionBusyError(err) || isTransientPromptError(err) || isPromptAdmissionDeferredError(err) ||
		manualRecovery || seam3Refusal ||
		errors.Is(err, lifecycle.ErrCancelEscalated) || isSessionResetInProgressError(err) ||
		errors.Is(err, ErrSessionRuntimeUnavailable) ||
		errors.Is(err, lifecycle.ErrProviderMCPApplicationPending) ||
		errors.Is(err, messagequeue.ErrSessionAdmissionTimeout) || ensureSessionRunningTimeout {
		if userMessageRecorded {
			markQueuedUserMessageRecorded(queuedMsg)
		}
		s.logger.Warn("queued message execution failed; requeueing",
			zap.String("session_id", callerSessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Bool("manual_recovery", manualRecovery))
		switch {
		case passthroughAttachmentRecovery && reservation != nil && reservation.identity.SessionIncarnationID != "":
			s.restoreQueuedMessageForSession(ctx, reservation.identity, queuedMsg)
		case passthroughAttachmentRecovery:
			s.restoreQueuedMessage(ctx, queuedMsg)
		case reservation != nil && reservation.identity.SessionIncarnationID != "" && manualRecovery:
			s.restoreQueuedMessageForSession(ctx, reservation.identity, queuedMsg)
		case reservation != nil && reservation.identity.SessionIncarnationID != "":
			_ = s.requeueMessageForSession(ctx, reservation.identity, queuedMsg, "workflow-auto-start-retry")
		case manualRecovery && lifecyclePrompt:
			if s.requeueLifecycleMessage(ctx, queuedMsg, queuedMsg.QueuedBy, messageCoalesceKey(queuedMsg)) {
				// A reserved lifecycle row remains in the queue while its retry
				// successor is inserted. Settle the original reservation so
				// manual recovery leaves one visible entry, not two.
				s.acknowledgeLifecycleQueueEntry(ctx, queuedMsg.SessionID, queuedMsg)
			}
		case manualRecovery:
			s.restoreQueuedMessage(ctx, queuedMsg)
		default:
			s.requeueMessage(ctx, queuedMsg, "workflow-auto-start-retry")
		}
		return
	}

	// TODO: Implement dead letter queue for failed queued messages
	// Currently, failed messages are dropped. Consider:
	// 1. Retry mechanism with exponential backoff
	// 2. Persist failed messages to database for manual recovery
	// 3. Notification to user about failed queue execution
	s.logger.Warn("queued message execution failed - message dropped (no retry/dead letter queue)",
		zap.String("session_id", callerSessionID),
		zap.String("queue_id", queuedMsg.ID),
		zap.Int("content_length", len(queuedMsg.Content)))
}

// claimQueuedMessageHandoff resolves direct/test reservations and claims the
// worker's ownership before executeQueuedMessage performs visible side effects.
// The bool return is true when the caller must stop because another dispatch
// already won or the reservation could not be claimed.
func (s *Service) claimQueuedMessageHandoff(
	ctx context.Context,
	callerSessionID string,
	queuedMsg *messagequeue.QueuedMessage,
	reservation *queuedDispatchReservation,
) (string, bool) {
	reservedSessionID := queuedMsg.SessionID
	if reservation == nil {
		pending := s.pendingQueuedDispatch(reservedSessionID)
		accepted := s.acceptedQueuedDispatchForSession(reservedSessionID)
		switch {
		case pending != nil && pending.entryID == queuedMsg.ID:
			reservation = pending
		case accepted != nil && accepted.entryID == queuedMsg.ID:
			reservation = accepted
		case pending != nil || accepted != nil:
			s.requeueMessageForReservation(ctx, reservation, queuedMsg, "superseded-by-newer-dispatch")
			return "", true
		}
	}
	if reservation == nil {
		return "", false
	}

	tracked, claimErr := s.claimQueuedDispatchForExecution(reservedSessionID, queuedMsg.ID, reservation)
	switch {
	case errors.Is(claimErr, errQueuedDispatchSupersededBySendNow):
		// Send Now restored and claimed this exact source; the stale FIFO worker
		// must not requeue it or create any visible side effects.
		return "", true
	case errors.Is(claimErr, errQueuedDispatchSuperseded):
		s.requeueMessageForReservation(ctx, reservation, queuedMsg, "superseded-by-newer-dispatch")
		return "", true
	case claimErr != nil:
		s.logger.Warn("failed to claim queued dispatch ownership",
			zap.String("session_id", callerSessionID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(claimErr))
		s.requeueMessageForReservation(ctx, reservation, queuedMsg, "queued-dispatch-claim-retry")
		return "", true
	case tracked:
		return queuedMsg.ID, false
	default:
		return "", false
	}
}
func (s *Service) discardLifecycleReservationForReplacedSession(
	ctx context.Context,
	queuedMsg *messagequeue.QueuedMessage,
	identity messagequeue.QueueSessionIdentity,
) {
	if s.messageQueue == nil || queuedMsg == nil ||
		!queuedMsg.IsReservedDelivery() || identity.SessionIncarnationID == "" {
		return
	}
	var preserveErr error
	discardErr := s.messageQueue.WithSessionAdmission(ctx, identity.SessionID, func(admittedCtx context.Context) error {
		preserveErr = s.preserveAgentSubscriptionOccurrenceBeforeDiscard(
			admittedCtx, queuedMsg, identity,
		)
		if preserveErr != nil {
			return preserveErr
		}
		return s.messageQueue.DiscardLifecycleReservation(admittedCtx, identity, queuedMsg)
	})
	if preserveErr != nil {
		s.logger.Error("failed to preserve subscription occurrence before discarding stale reservation",
			zap.String("session_id", identity.SessionID),
			zap.String("task_id", identity.TaskID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(preserveErr))
		return
	}
	if discardErr != nil {
		s.logger.Error("failed to discard lifecycle reservation for replaced session",
			zap.String("session_id", identity.SessionID),
			zap.String("task_id", identity.TaskID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(discardErr))
		return
	}
	s.publishQueueStatusEventForIdentity(ctx, identity)
}

func (s *Service) lifecycleQueuedDispatchIsCurrent(
	ctx context.Context,
	queuedMsg *messagequeue.QueuedMessage,
) bool {
	task, err := s.repo.GetTask(ctx, queuedMsg.TaskID)
	if err != nil || task == nil || task.ArchivedAt != nil {
		return false
	}
	dispatchTracked := s.isQueuedDispatchInFlight(queuedMsg.SessionID)
	if dispatchTracked && !s.isCurrentQueuedDispatch(queuedMsg.SessionID, queuedMsg.ID) {
		return false
	}
	// Legacy/direct TakeQueued callers remove the row before execution, so
	// there is no durable reservation left to validate. ReserveQueued marks
	// its returned copy independently of persisted metadata so the check still
	// applies after the final claim clears the dispatch token.
	return !queuedMsg.IsReservedLifecycleDelivery() ||
		(s.messageQueue != nil && s.messageQueue.IsCurrentLifecycleReservation(ctx, queuedMsg))
}

func (s *Service) acknowledgeLifecycleQueueEntry(
	ctx context.Context,
	sessionID string,
	queuedMsg *messagequeue.QueuedMessage,
) {
	if s.messageQueue == nil || queuedMsg == nil || !queuedMsg.IsDurableDelivery() {
		return
	}
	ackCtx := context.WithoutCancel(ctx)
	if err := s.messageQueue.AcknowledgeQueued(ackCtx, queuedMsg); err != nil {
		s.logger.Error("failed to acknowledge accepted durable message",
			zap.String("session_id", sessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(err))
		return
	}
	s.publishQueueStatusEvent(ackCtx, sessionID)
}

func (s *Service) acknowledgeOrdinaryQueueEntry(
	ctx context.Context,
	sessionID string,
	queuedMsg *messagequeue.QueuedMessage,
) {
	if s.messageQueue == nil || queuedMsg == nil || queuedMsg.IsDurableLifecycle() {
		return
	}
	ackCtx := context.WithoutCancel(ctx)
	if err := s.retrySendNowClaimMutation(ackCtx, func(recoveryCtx context.Context) error {
		return s.messageQueue.AcknowledgeQueued(recoveryCtx, queuedMsg)
	}); err != nil {
		s.logger.Error("failed to acknowledge accepted queue message",
			zap.String("session_id", sessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(err))
	}
}

func (s *Service) queueDeliveryUpdater(msg *messagequeue.QueuedMessage) deliveryClaimUpdater {
	return func(ctx context.Context, protocol, submissionID, payloadHash string) error {
		return s.messageQueue.SetPendingQueueDispatchDelivery(ctx, msg, protocol, submissionID, payloadHash)
	}
}

func (s *Service) queuedMessageAfterDispatch(
	ctx context.Context,
	queuedMsg *messagequeue.QueuedMessage,
	lifecyclePrompt bool,
) func() error {
	if lifecyclePrompt || queuedMsg == nil || queuedMsg.IsDurablePlanComment() || s.messageQueue == nil ||
		!s.messageQueue.PendingQueueDispatchPersistenceAvailable() {
		return nil
	}
	return func() error {
		return s.retrySendNowClaimMutation(ctx, func(recoveryCtx context.Context) error {
			return s.messageQueue.MarkPendingQueueDispatchAccepted(recoveryCtx, queuedMsg)
		})
	}
}

func (s *Service) acknowledgeLifecycleQueueEntryForSession(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
) {
	if s.messageQueue == nil || queuedMsg == nil || !queuedMsg.IsDurableDelivery() {
		return
	}
	if err := s.messageQueue.AcknowledgeQueuedForSession(ctx, identity, queuedMsg); err != nil {
		s.logPostClaimQueueMutationFailure("acknowledge durable message", identity, queuedMsg, err)
		return
	}
	s.publishQueueStatusEventForIdentity(ctx, identity)
}

func (s *Service) restoreQueuedMessage(ctx context.Context, queuedMsg *messagequeue.QueuedMessage) {
	// Restoration follows a completed take and must survive cancellation of
	// the request that initiated the dispatch.
	restoreCtx := context.WithoutCancel(ctx)
	var restored *messagequeue.QueuedMessage
	err := s.retryQueuedRecoveryMutation(restoreCtx, func(recoveryCtx context.Context) error {
		var mutationErr error
		restored, mutationErr = s.messageQueue.RestoreMessage(recoveryCtx, queuedMsg)
		return mutationErr
	})
	if err != nil {
		s.logger.Error("failed to restore queued message",
			zap.String("session_id", queuedMsg.SessionID),
			zap.String("task_id", queuedMsg.TaskID),
			zap.String("queue_id", queuedMsg.ID),
			zap.Error(err))
		return
	}
	s.logger.Info("message restored for manual recovery",
		zap.String("session_id", restored.SessionID),
		zap.String("task_id", restored.TaskID),
		zap.String("queue_id", restored.ID),
		zap.Int64("position", restored.Position))
	s.publishQueueStatusEvent(restoreCtx, queuedMsg.SessionID)
}

func (s *Service) restoreQueuedMessageForSession(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queuedMsg *messagequeue.QueuedMessage,
) {
	var restored *messagequeue.QueuedMessage
	err := s.retryQueuedRecoveryMutation(ctx, func(recoveryCtx context.Context) error {
		var mutationErr error
		restored, mutationErr = s.messageQueue.RestoreMessageForSession(recoveryCtx, identity, queuedMsg)
		return mutationErr
	})
	if err != nil {
		s.logPostClaimQueueMutationFailure("restore message", identity, queuedMsg, err)
		return
	}
	s.logger.Info("message restored for manual recovery on exact session",
		zap.String("session_id", restored.SessionID),
		zap.String("task_id", restored.TaskID),
		zap.String("queue_id", restored.ID),
		zap.Int64("position", restored.Position))
	s.publishQueueStatusEventForIdentity(ctx, identity)
}

func markQueuedUserMessageRecorded(queuedMsg *messagequeue.QueuedMessage) {
	if queuedMsg.Metadata == nil {
		queuedMsg.Metadata = make(map[string]interface{})
	}
	queuedMsg.Metadata[metaKeyUserMessageRecorded] = true
}

func queuedMessageAttachmentsToV1(attachments []messagequeue.MessageAttachment) []v1.MessageAttachment {
	converted := make([]v1.MessageAttachment, len(attachments))
	for index, attachment := range attachments {
		converted[index] = v1.MessageAttachment{
			Type:      attachment.Type,
			CommentID: attachment.CommentID, AttachmentID: attachment.AttachmentID,
			Data:         attachment.Data,
			MimeType:     attachment.MimeType,
			Name:         attachment.Name,
			SizeBytes:    attachment.SizeBytes,
			DeliveryMode: attachment.DeliveryMode,
		}
	}
	return converted
}

// metadataWithoutQueueOnlyKeys strips queue-transport-only keys before a
// queued message's metadata is persisted onto a chat message row:
// entity references are re-added via WithEntityReferences, and a carried
// completion handoff (messagequeue.MetadataStepHandoff) is already folded
// into the recorded content by the caller, so neither belongs in the row's
// own stored metadata. Admission provenance remains so clients can reconcile
// an accepted message after its queue row has been dispatched.
func metadataWithoutQueueOnlyKeys(metadata map[string]interface{}) map[string]interface{} {
	if len(metadata) == 0 {
		return nil
	}
	copy := make(map[string]interface{}, len(metadata))
	for key, value := range metadata {
		if key != messagequeue.MetadataEntityReferences && key != messagequeue.MetadataStepHandoff &&
			key != metaKeyWorkflowStartPromptEntry {
			copy[key] = value
		}
	}
	return copy
}

// handleAgentCompleted handles agent completion events
func (s *Service) handleAgentCompleted(ctx context.Context, data watcher.AgentEventData) {
	if data.SessionID == "" {
		s.handleAgentCompletedLocked(ctx, data, nil)
		return
	}

	// Reconcile task_session_commits before acquiring the per-session
	// cancel-in-flight mutex below. This must still run before
	// handleAgentCompletedLocked's rotated-execution/terminal-state guards
	// (see captureSessionCommitsSweep's doc for why - GetGitLog is resolved
	// by session ID, not execution ID, and a session's worktree is shared
	// across executions), but it does not need this mutex's exclusivity: the
	// sweep is read-mostly, best-effort, and idempotent on the write side
	// (ON CONFLICT DO NOTHING). Running it here, before the lock, keeps
	// Stop/Cancel/Delete on this session from blocking behind up to 10s of
	// git I/O - the mutex below is needed by ~20 other call sites across
	// internal/orchestrator/ for exactly those operations.
	s.captureSessionCommitsSweep(context.WithoutCancel(ctx), data.SessionID)

	// Completion owns workflow advancement only while serialized with every
	// cancel/interrupt decision for this session. If coordinator stop won while
	// the event waited, the guarded state reload below observes CANCELLED and
	// suppresses all workflow/on_enter side effects.
	mutex, release := s.acquireCancelInFlightGuard(data.SessionID)
	if !mutex.TryLock() {
		go func() {
			mutex.Lock()
			guard := &lockedCancelInFlightGuard{mutex: mutex, releaseRef: release, locked: true}
			defer guard.release()
			s.handleAgentCompletedAfterGuard(context.WithoutCancel(ctx), data, guard)
		}()
		return
	}
	guard := &lockedCancelInFlightGuard{mutex: mutex, releaseRef: release, locked: true}
	defer guard.release()
	s.handleAgentCompletedAfterGuard(ctx, data, guard)
}

func (s *Service) handleAgentCompletedAfterGuard(ctx context.Context, data watcher.AgentEventData, guard *lockedCancelInFlightGuard) {
	ctx = withWorkflowProfileSwitchGuardHeld(ctx, data.SessionID, data.AgentExecutionID)
	if s.isCancelInFlight(data.SessionID) {
		s.logger.Debug("deferring agent.completed while cancellation is in progress",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID))
		return
	}

	s.handleAgentCompletedLocked(ctx, data, guard)
}

func (s *Service) turnlessDeliveryCompletionOwnsPrompt(data watcher.AgentEventData) bool {
	if data.SessionID == "" || data.AgentExecutionID == "" || data.PromptGeneration == 0 {
		return false
	}
	generationOwner, ok := s.agentManager.(interface {
		OwnsPromptGeneration(sessionID, executionID string, generation uint64) bool
	})
	return ok && generationOwner.OwnsPromptGeneration(
		data.SessionID, data.AgentExecutionID, data.PromptGeneration,
	)
}

// handleAgentCompletedLocked runs with the per-session cancel-in-flight guard
// held, except around calls that themselves acquire the session lifecycle
// lock (reclaimIdleSession, directly or via setSessionWaitingForInputIfRequested):
// those release the guard first and reacquire it after, mirroring
// quiesceActiveResetTurn's yield/reacquire protocol, to keep this lock pair's
// global acquisition order (lifecycle outer, cancel guard inner) intact. guard
// is nil when data.SessionID == "" (handleAgentCompletedLocked is called directly,
// with no cancel guard ever acquired); every unlock/relock is a safe no-op on
// a nil guard.
func (s *Service) handleAgentCompletedLocked(ctx context.Context, data watcher.AgentEventData, guard *lockedCancelInFlightGuard) {
	s.logger.Info("handling agent completed",
		zap.String("task_id", data.TaskID),
		zap.String("session_id", data.SessionID),
		zap.String("agent_execution_id", data.AgentExecutionID))
	if data.TurnID == "" && agentDeliveryEventIdentityPresent(data) && !s.turnlessDeliveryCompletionOwnsPrompt(data) {
		s.logger.Debug("ignoring turn-less delivery completion without current prompt ownership",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID),
			zap.Uint64("event_prompt_generation", data.PromptGeneration),
			zap.String("submission_id", data.DeliverySubmissionID))
		return
	}

	s.markExecutionCompleted(data.SessionID, data.AgentExecutionID)
	// agent.completed is terminal for this lifecycle execution. Retire its
	// activity ownership before evaluating successor workflow state.
	s.retireExecutionActivityAndPublish(
		context.WithoutCancel(ctx), data.TaskID, data.SessionID, data.AgentExecutionID,
	)

	// Check for workflow transition based on session's current step.
	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil {
		s.logger.Warn("failed to load session for agent completed",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
		go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
		return
	}
	parkedSwitchStop := s.consumeParkedProfileSwitchStopIntent(ctx, data, session)
	if !parkedSwitchStop && s.hasGracefulExecutionTeardownOwner(data.SessionID, data.AgentExecutionID) {
		// The park claim is the exact-execution ownership boundary. The durable
		// intent is normally present as well, but the owner still wins if a
		// metadata read or a delayed cleanup left that marker unavailable.
		parkedSwitchStop = true
		s.logger.Debug("ignoring agent.completed for explicitly owned teardown",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID))
	}
	if parkedSwitchStop {
		s.logger.Debug("ignoring agent.completed caused by parked workflow profile switch",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID))
		go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
		return
	}

	// task_session_commits reconciliation (captureSessionCommitsSweep) runs in
	// the caller, handleAgentCompleted, before this function's rotated-
	// execution/terminal-state guards below are even reached - and, for a
	// session-scoped event, before the per-session cancel-in-flight mutex is
	// acquired at all (see the comment at that call site for why the sweep
	// does not need that mutex's exclusivity).

	// Skip transition logic when this event is the side-effect of a deliberate
	// stop (e.g. a workflow profile-switch calling completeAndStopSession). Two
	// signals identify that case:
	//   - The session's current live execution differs from the event's: the
	//     lifecycle manager has rotated the session to a new execution, so this
	//     event refers to a stopped run, not the current one. (Pre-refactor this
	//     compared session.AgentExecutionID; now the lifecycle store is the
	//     source of truth.)
	//   - Terminal session state: completeAndStopSession set state to COMPLETED
	//     before StopAgent fired this event.
	// Without this guard, processOnTurnCompleteViaEngine evaluates the *current*
	// task step (which has already moved past where this agent ran) and triggers
	// spurious transitions — manifesting as task-step ping-pong on profile switches.
	liveExecID, _ := s.agentManager.GetExecutionIDForSession(ctx, data.SessionID)
	if data.AgentExecutionID != "" && liveExecID != "" && liveExecID != data.AgentExecutionID {
		s.logger.Debug("ignoring agent.completed for non-active (rotated) execution",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("event_execution_id", data.AgentExecutionID),
			zap.String("live_execution_id", liveExecID))
		go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
		return
	}
	if isTerminalSessionState(session.State) {
		s.logger.Debug("ignoring agent.completed; session already in terminal state (deliberate stop)",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("session_state", string(session.State)))
		go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
		return
	}
	lowDiskData := data
	if lowDiskData.TaskID == "" {
		lowDiskData.TaskID = session.TaskID
	}
	if lowDiskData.TurnID == "" {
		lowDiskData.TurnID, _ = s.peekActiveTurnID(ctx, data.SessionID)
	}
	handled, settleErr, manualAction := s.handleLowDiskStorageStop(ctx, lowDiskData, session)
	if handled {
		if settleErr == nil {
			s.drainQueuedAfterLowDiskStorageStop(ctx, lowDiskData.TaskID, data.SessionID)
		}
		if manualAction {
			guard.unlock()
			s.notifyLowDiskResumeManualAction(context.WithoutCancel(ctx), lowDiskData)
		}
		return
	}

	s.retireInitialCreatePromptPassthroughForEvent(ctx, data)
	s.finishAgentCompleted(ctx, data, session, guard)
}

func (s *Service) finishAgentCompleted(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	guard *lockedCancelInFlightGuard,
) {
	s.clearLowDiskResumeAfterNormalCompletion(ctx, data.SessionID)
	s.clearKeywordFailureHistory(data.SessionID)
	completionFollowUp := models.IsCompletionFollowUpSession(session.Metadata)
	s.clearDynamicUnclassifiedStreakForCompletion(ctx, data)
	s.resetDynamicCircuitFailuresForCompletion(ctx, data, session)
	// A successful, still-live completion clears retry state and scheduler
	// ownership only after the guarded terminal/rotation checks above.
	s.resetTransientRetry(data.SessionID)
	s.resetMidTurnFailoverChain(data.SessionID)
	if !completionFollowUp {
		s.scheduler.HandleTaskCompleted(data.TaskID, true)
		s.scheduler.RemoveTask(data.TaskID)
	}

	// The agent finished a turn, so any stored failure no longer describes the
	// session. `session` was read above, so the guard costs nothing.
	s.clearRecoveredAgentError(context.WithoutCancel(ctx), data.TaskID, session)

	if !completionFollowUp {
		s.reconcileCIAutoFixTurnBeforeCompletion(ctx, data.TaskID, data.SessionID, "")
	}
	s.recordTurnStatusNotice(ctx, data)
	closingTurnID := s.completedEventClosingTurn(ctx, data)
	completedTurn := s.activeTurnForFailedRouteRetryReset(ctx, data.SessionID, closingTurnID)
	completionCtx := withWorkflowEffect(context.WithoutCancel(ctx), workflowEffectForCompletion(data, closingTurnID))
	if data.TurnID != "" {
		fixedResourceKey := s.fixedResourceForCleanCompletion(completionCtx, data, data.TurnID)
		settleAttempt := s.settleCleanFixedProfileAttempt(data.SessionID, data.TurnID, fixedResourceKey)
		if err := s.completeTurnForTaskSessionCheckedOwned(
			withCompletionEventTime(completionCtx, data.EventTime), data.TaskID, data.SessionID, data.TurnID,
		); err != nil {
			settleAttempt(false)
			s.logger.Warn("ignoring agent.completed for superseded turn",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("turn_id", data.TurnID),
				zap.Error(err))
			go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
			return
		}
		settleAttempt(true)
		s.profileExecutionResolver.ResetFixedProfileCircuitFailures(completionCtx, fixedResourceKey)
	} else if agentDeliveryEventIdentityPresent(data) {
		if closingTurnID != "" {
			if err := s.completeTurnForTaskSessionCheckedOwned(
				withCompletionEventTime(completionCtx, data.EventTime), data.TaskID, data.SessionID, closingTurnID,
			); err != nil {
				s.logger.Warn("ignoring turn-less delivery completion for superseded turn",
					zap.String("task_id", data.TaskID),
					zap.String("session_id", data.SessionID),
					zap.String("turn_id", closingTurnID),
					zap.Error(err))
				go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
				return
			}
		}
	} else {
		s.completeTurnForSession(withCompletionEventTime(completionCtx, data.EventTime), data.SessionID)
	}
	s.resetFailedRouteAutoRetryChain(ctx, session, completedTurn)

	if s.sessionHasPendingClarification(ctx, data.SessionID) {
		s.logger.Info("deferring on_turn_complete on agent.completed while clarification is pending",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID))
		s.setSessionWaitingForInput(ctx, data.TaskID, data.SessionID, session)
		go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
		// captureGitStatusSnapshot and finalizeAutomationRun are deferred
		// until a later agent turn completes without pending clarifications, or the
		// user dismisses a stale overlay (clarification.stale_dismissed).
		return
	}

	transitionCtx := agentCompletionTransitionAttribution(completionCtx, data)
	if closingTurnID != "" {
		transitionCtx = models.WithWorkflowCompletionTurnID(transitionCtx, data.TaskID, data.SessionID, closingTurnID)
	}
	settlementCtx := completionCtx
	if guard != nil && guard.locked {
		settlementCtx = withSettledDeliverySessionStateGuardHeld(settlementCtx)
	}
	settlementCtx = withSettledDeliverySessionStateConvergenceSkipped(settlementCtx)
	if err := s.reconcileAgentDeliverySettlements(settlementCtx, data.SessionID); err != nil {
		s.logger.Warn("failed to prepare terminal delivery settlement before completed workflow evaluation",
			zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID), zap.Error(err))
	}
	var transitioned bool
	if completionFollowUp {
		if err := s.recordNotRequiredDeliveryWorkflowOutcome(completionCtx, data.TaskID, workflowEffectFromContext(completionCtx)); err != nil {
			s.logger.Warn("failed to record non-workflow completion outcome",
				zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID), zap.Error(err))
		}
	} else if !s.drainQueuedBeforeWorkflowTransition(completionCtx, data.TaskID, data.SessionID, session) {
		cause := turnCompletionCauseAgentTurn
		if data.DeliveryOutcome == string(models.DeliverySubmissionCancelled) {
			cause = turnCompletionCauseUserCancellation
		}
		transitioned = s.processOnTurnCompleteViaEngineWithCause(transitionCtx, data.TaskID, session, cause)
	}
	postSettlementCtx := completionCtx
	if guard != nil && guard.locked {
		postSettlementCtx = withSettledDeliverySessionStateGuardHeld(postSettlementCtx)
	}
	if err := s.reconcileAgentDeliverySettlements(postSettlementCtx, data.SessionID); err != nil {
		s.logger.Warn("failed to reconcile terminal delivery after completed workflow evaluation",
			zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID), zap.Error(err))
	}
	s.finishAgentCompletedTurn(ctx, data, session, transitioned, completionFollowUp, guard)
}

// agentCompletionTransitionAttribution carries the immutable run identity
// from the lifecycle event into the transition ledger. Task-owned Office
// launches carry CausingRunID; run-owned executions use their owner RunID.
// An explicit outer attribution still wins.
func agentCompletionTransitionAttribution(ctx context.Context, data watcher.AgentEventData) context.Context {
	if steptelemetry.HasTrigger(ctx) {
		return ctx
	}
	causingRunID := data.CausingRunID
	if causingRunID == "" && data.OwnerKind == string(lifecycle.ExecutionOwnerRun) {
		causingRunID = data.RunID
	}
	if causingRunID == "" {
		return ctx
	}
	return steptelemetry.WithAttribution(ctx, steptelemetry.Attribution{
		Trigger:      steptelemetry.TriggerEngineTransition,
		ActorKind:    steptelemetry.ActorAgent,
		ActorID:      data.SessionID,
		SessionID:    data.SessionID,
		CausingRunID: causingRunID,
	})
}

// finishAgentCompletedTurn runs the settle steps after
// processOnTurnCompleteViaEngine has decided whether the turn advanced the
// workflow: the WAITING_FOR_INPUT / subtask-terminal-collapse decision,
// execution cleanup, automation finalize, and the reclaimIdleSession settle
// point. guard's unlock/relock calls around the lifecycle-lock-acquiring
// steps follow handleAgentCompletedLocked's doc comment.
func (s *Service) finishAgentCompletedTurn(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	transitioned bool,
	completionFollowUp bool,
	guard *lockedCancelInFlightGuard,
) {
	// Agent-exit path: processOnTurnCompleteViaEngine handles normal
	// on_turn_complete transitions. If it did not transition, ensure the
	// completed session leaves RUNNING and let setSessionWaitingForInput perform
	// the guarded task REVIEW reconciliation when needed.
	s.logger.Debug("agent.completed turn-complete decision",
		zap.String("task_id", data.TaskID),
		zap.String("session_id", data.SessionID),
		zap.String("session_state", string(session.State)),
		zap.Bool("workflow_transitioned", transitioned))

	if !transitioned && session.State != models.TaskSessionStateWaitingForInput {
		// Terminal-receipt path. Only flip the session to WAITING_FOR_INPUT
		// when the most recent agent-authored message actually asked the
		// user for input. Sibling sessions (root task, ParentID empty)
		// keep the original affordance so a finishing session on a
		// multi-session task still flips to WAITING — only subtasks
		// (ParentID non-empty) get the guard. setSessionWaitingForInputIfRequested
		// itself inspects the task row to pick the path; for sibling
		// sessions the call is a no-op pass-through to the unconditional
		// helper, preserving the pre-fix behavior.
		guard.unlock()
		s.setSessionWaitingForInputIfRequested(ctx, data.TaskID, data.SessionID, session)
		guard.relock()
	}

	// Capture a git status snapshot before cleanup so it can be served
	// when clients subscribe to this session later (sidebar diff stats, etc.).
	s.captureGitStatusSnapshot(ctx, data.SessionID)

	// Clean up the agent execution (stop agentctl, release port)
	go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)

	// Finalize the automation run: mark status=succeeded so the automation's
	// concurrency slot is released. The worktree stays.
	if !completionFollowUp {
		s.finalizeAutomationRun(ctx, data.TaskID, true, "")
	}

	// Settle point: turn has been completed and the session state has been
	// reconciled. reclaimIdleSession is the synchronous equivalent of the
	// (intentionally-not-built) runtime auto-convergence tick. It only
	// proceeds when no live agent process and no active turn are observed,
	// so the typical WAITING_FOR_INPUT case (live agent waiting for the
	// user) is a no-op pass-through. Subtask terminals that already
	// collapsed to COMPLETED inside setSessionWaitingForInputIfRequested
	// reclaimed earlier; this call covers sibling/office flows whose
	// settled shape has no live runtime.
	guard.unlock()
	if err := s.reclaimIdleSession(context.WithoutCancel(ctx), data.SessionID); err != nil {
		s.logger.Warn("agent.completed settle: reclaim failed; row preserved",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
	}
	// Some runtimes report completion without a matching agent.ready event.
	// Once completion has settled the session, give an enabled queue its normal
	// promptable drain instead of leaving its head parked indefinitely.
	s.drainQueuedMessageForPromptableSession(context.WithoutCancel(ctx), data.SessionID)
}

// finishScheduledTurnReady settles an attributed native scheduled run without
// evaluating workflow placement. The terminal result is persisted before any
// queue dispatch so a queued successor cannot hide it. Uncertain runs preserve
// queued user input rather than draining it automatically.
func (s *Service) finishScheduledTurnReady(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	turnID string,
	completionCtx context.Context,
	guardLocked bool,
) {
	s.persistScheduledTurnTerminalResult(ctx, data, turnID)
	if data.ScheduledTurnUncertain {
		s.persistScheduledTurnUncertainNotice(ctx, data)
	} else {
		drainCtx := withoutWorkflowEffect(completionCtx)
		if s.drainQueuedBeforeWorkflowTransition(drainCtx, data.TaskID, data.SessionID, session) {
			return
		}
	}
	s.reconcileScheduledTurnDelivery(ctx, data, completionCtx, guardLocked)
	s.setSessionWaitingForInput(ctx, data.TaskID, data.SessionID, session)
}

func (s *Service) reconcileScheduledTurnDelivery(
	ctx context.Context, data watcher.AgentEventData, completionCtx context.Context, guardLocked bool,
) {
	settlementCtx := context.WithoutCancel(completionCtx)
	if guardLocked {
		settlementCtx = withSettledDeliverySessionStateGuardHeld(settlementCtx)
	}
	settlementCtx = withSettledDeliverySessionStateConvergenceSkipped(settlementCtx)
	if err := s.reconcileAgentDeliverySettlements(settlementCtx, data.SessionID); err != nil {
		s.logger.Warn("failed to settle scheduled turn delivery",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
	}
}

func scheduledTurnMessageID(prefix string, data watcher.AgentEventData, turnID, content string) string {
	owner := data.ScheduledTurnID
	if owner == "" {
		owner = data.AgentExecutionID + ":" + turnID
	}
	return uuid.NewSHA1(
		uuid.NameSpaceOID,
		[]byte(prefix+":"+data.SessionID+":"+owner+":"+content),
	).String()
}

func (s *Service) persistScheduledTurnTerminalResult(
	ctx context.Context, data watcher.AgentEventData, turnID string,
) {
	if s.messageCreator == nil {
		return
	}
	content := ""
	outcome := ""
	messageType := string(v1.MessageTypeError)
	switch {
	case data.ScheduledTurnError != "":
		content = data.ScheduledTurnError
		outcome = agentEventFailed
	case data.ScheduledTurnReason != "":
		content = "Scheduled turn interrupted: " + data.ScheduledTurnReason
		outcome = "interrupted"
	default:
		return
	}
	metadata := map[string]interface{}{
		"provider":                 "opencode",
		"scheduled_turn":           true,
		"scheduled_turn_outcome":   outcome,
		"scheduled_turn_id":        data.ScheduledTurnID,
		"scheduled_turn_uncertain": data.ScheduledTurnUncertain,
	}
	messageID := scheduledTurnMessageID("scheduled-turn-terminal", data, turnID, outcome+":"+content)
	if err := s.messageCreator.CreateSessionMessageIdempotent(
		ctx, messageID, data.TaskID, content, data.SessionID,
		messageType, turnID, metadata, false,
	); err != nil {
		s.logger.Warn("failed to record scheduled turn terminal result",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("outcome", outcome),
			zap.Error(err))
	}
}

const scheduledTurnUncertainNotice = "Scheduled turn activity is uncertain because ordered events were lost."

func (s *Service) persistScheduledTurnUncertainNotice(
	ctx context.Context, data watcher.AgentEventData,
) {
	if s.messageCreator == nil {
		return
	}
	metadata := map[string]interface{}{
		"provider":                 "opencode",
		"scheduled_turn":           true,
		"scheduled_turn_uncertain": true,
		"scheduled_turn_id":        data.ScheduledTurnID,
	}
	messageID := scheduledTurnMessageID("scheduled-turn-uncertain", data, "", scheduledTurnUncertainNotice)
	if err := s.messageCreator.CreateSessionMessageIdempotent(
		ctx, messageID, data.TaskID, scheduledTurnUncertainNotice, data.SessionID,
		string(v1.MessageTypeStatus), "", metadata, false,
	); err != nil {
		s.logger.Warn("failed to record scheduled turn uncertainty",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
	}
}

func (s *Service) handleScheduledTurnUncertainStreamEvent(
	ctx context.Context, payload *lifecycle.AgentStreamEventPayload,
) {
	if payload == nil || payload.Data == nil || !streams.IsOpencodeScheduledTurnData(payload.Data.Data) {
		return
	}
	data := watcher.AgentEventData{
		TaskID:                  payload.TaskID,
		SessionID:               payload.SessionID,
		AgentExecutionID:        payload.ExecutionID,
		ScheduledTurnCompletion: false,
		ScheduledTurnID:         payload.Data.OperationID,
		ScheduledTurnUncertain:  true,
	}
	s.persistScheduledTurnUncertainNotice(ctx, data)
}

// handleAgentFailed handles agent failure events. It reports whether the
// failure reached a durable settleable state for the current execution.
func (s *Service) handleAgentFailed(ctx context.Context, data watcher.AgentEventData) bool {
	if data.SessionID == "" {
		dispatch, settled, _ := s.handleAgentFailedLocked(ctx, data)
		settleErr := s.settleFailedDeliveryWorkflowOutcome(context.WithoutCancel(ctx), data)
		if dispatch != nil {
			s.startAgentFailureRecovery(dispatch)
		}
		return settled && settleErr == nil
	}

	// Linearize every session-backed failure decision with coordinator stop,
	// interrupt, and queued-dispatch ownership. The state is re-read inside
	// handleAgentFailedLocked after this lock is held: if stop won, failure
	// recovery must not create messages, arm retries, or force-clean the
	// execution that graceful teardown now owns.
	lock, release := s.acquireCancelInFlightGuard(data.SessionID)
	lock.Lock()
	if s.isCancelInFlight(data.SessionID) {
		s.logger.Debug("deferring agent.failed while cancellation is in progress",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID))
		lock.Unlock()
		release()
		return false
	}
	if !s.resumeAttemptAllowsExecution(data.SessionID, data.AgentExecutionID, data.AttemptID) {
		s.logger.Debug("ignoring agent.failed from a stale resume attempt",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID),
			zap.String("attempt_id", data.AttemptID))
		lock.Unlock()
		release()
		s.cleanupStaleResumeExecution(
			data.AgentExecutionID, data.TaskID, data.SessionID, data.AttemptID,
		)
		return false
	}

	session, sessionErr := s.repo.GetTaskSession(ctx, data.SessionID)
	lowDiskStop := sessionErr == nil && s.lowDiskStorageStopEligible(ctx, data, session)
	if lowDiskStop && session != nil {
		if data.TaskID == "" {
			data.TaskID = session.TaskID
		}
		if data.TurnID == "" && s.agentManager != nil &&
			!s.hasExecutionTeardownOwner(data.SessionID, data.AgentExecutionID) {
			liveExecutionID, executionErr := s.agentManager.GetExecutionIDForSession(ctx, data.SessionID)
			if executionErr == nil && liveExecutionID == data.AgentExecutionID {
				data.TurnID, _ = s.peekActiveTurnID(ctx, data.SessionID)
			}
		}
	}
	dispatch, settled, manualAction := s.handleAgentFailedLocked(ctx, data)
	lock.Unlock()
	release()
	settleErr := s.settleFailedDeliveryWorkflowOutcome(context.WithoutCancel(ctx), data)
	if dispatch != nil {
		s.startAgentFailureRecovery(dispatch)
	}
	if lowDiskStop && settled && settleErr == nil {
		s.drainQueuedMessageForPromptableSession(context.WithoutCancel(ctx), data.SessionID)
	}
	if manualAction {
		s.notifyLowDiskResumeManualAction(context.WithoutCancel(ctx), data)
	}
	return settled && settleErr == nil
}

// handleAgentFailedLocked reconciles a failure under the session guard and returns
// recovery work for later execution, its settlement state, and whether manual
// action needs an alert.
func (s *Service) handleAgentFailedLocked(ctx context.Context, data watcher.AgentEventData) (func(context.Context), bool, bool) {
	if s.consumeParkedProfileSwitchStopIntent(ctx, data, nil) ||
		s.hasExecutionTeardownOwner(data.SessionID, data.AgentExecutionID) {
		// A claimed teardown owns this execution; its stream closure cannot
		// create a session failure.
		s.markExecutionFailed(data.SessionID, data.AgentExecutionID)
		s.retireExecutionActivityAndPublish(
			context.WithoutCancel(ctx), data.TaskID, data.SessionID, data.AgentExecutionID,
		)
		s.logger.Debug("ignoring agent.failed for explicitly owned teardown",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID))
		return nil, false, false
	}
	data = s.withPromptAttemptEvidence(data)
	if data.OutputObserved || data.EffectObserved {
		s.clearKeywordFailureHistory(data.SessionID)
	}
	defer s.clearPromptAttemptEvidence(data.SessionID, data.AgentExecutionID, data.PromptGeneration)
	s.logger.Warn("handling agent failed",
		zap.String("task_id", data.TaskID),
		zap.String("session_id", data.SessionID),
		zap.String("agent_execution_id", data.AgentExecutionID),
		zap.Uint64("prompt_generation", data.PromptGeneration),
		zap.Bool("dynamic_route_attempt", data.DynamicRouteAttempt),
		zap.Bool("prompt_attempt_evidence_known", data.EvidenceKnown),
		zap.Bool("prompt_attempt_output_observed", data.OutputObserved),
		zap.Bool("prompt_attempt_effect_observed", data.EffectObserved),
		zap.String("error_message", data.ErrorMessage))

	s.markExecutionFailed(data.SessionID, data.AgentExecutionID)
	if drop, _ := s.shouldDropSessionFailure(ctx, data, "agent.failed", true); drop {
		// A dropped failure is still terminal for the execution named by the
		// lifecycle event (commonly a rotated predecessor). Retire only that
		// execution's activity; successor ownership remains untouched.
		s.retireExecutionActivityAndPublish(
			context.WithoutCancel(ctx), data.TaskID, data.SessionID, data.AgentExecutionID,
		)
		return nil, false, false
	}
	if session, err := s.repo.GetTaskSession(ctx, data.SessionID); err == nil && session != nil {
		if handled, settleErr, manualAction := s.handleLowDiskStorageStop(ctx, data, session); handled {
			s.retireExecutionActivityAndPublish(
				context.WithoutCancel(ctx), data.TaskID, data.SessionID, data.AgentExecutionID,
			)
			return nil, settleErr == nil, manualAction
		}
	}
	return s.handleOrdinaryAgentFailureLocked(ctx, data)
}

func (s *Service) handleOrdinaryAgentFailureLocked(ctx context.Context, data watcher.AgentEventData) (func(context.Context), bool, bool) {
	// Short transient provider errors get a paced, visible retry-with-backoff
	// before any red banner. This is the ONLY non-terminal
	// failure path, so it runs before automation finalization below — otherwise
	// a transient 529 on an automation run would mark the run failed and
	// reap its ephemeral worktree out from under the in-flight retry.
	// handleTransientFailure returns false (falling through) for non-transient
	// errors, office tasks, or an exhausted budget.
	continuation, _ := s.transientRetries.Load(data.SessionID)
	if data.SessionID != "" && s.handleTransientFailure(ctx, data) {
		return nil, true, false
	}
	if entry, ok := continuation.(*transientRetryEntry); ok && entry.mode == recoveryModeContinue {
		dispatch, settled := s.settleContinuationFailureLocked(ctx, data, entry)
		return dispatch, settled, false
	}
	s.retireInitialCreatePromptPassthroughForEvent(ctx, data)
	var routeResult dynamicFailureRouteResult
	if data.SessionID != "" {
		routeResult = s.routeDynamicAgentFailureWithEvidence(
			ctx, data, s.classifyKanbanFailure(data), nil, true,
		)
		if routeResult.handled && !routeResult.manualRecovery {
			return nil, true, false
		}
	}

	// All paths below are terminal for this execution (resume recovery included).
	// A transient retry returned above and retains activity until its execution
	// is actually stopped.
	s.retireExecutionActivityAndPublish(
		context.WithoutCancel(ctx), data.TaskID, data.SessionID, data.AgentExecutionID,
	)

	// Terminal from here. Finalize the automation run — every branch
	// below returns early (session-backed recoverable failure, no-session retry),
	// and automations need their AutomationRun flipped on *every* terminal
	// failure path.
	errMsg := data.ErrorMessage
	if errMsg == "" {
		errMsg = defaultAgentFailedMessage
	}
	s.finalizeAutomationRun(ctx, data.TaskID, false, errMsg)

	// Make all agent CLI failures recoverable — let the user choose to resume or start fresh.
	if data.SessionID != "" {
		dispatch, settled := s.recoverableFailureAfterRoute(
			ctx, data, lifecycle.StopReasonRecoverableAgentFailure, routeResult.midTurnHandoff,
		)
		return dispatch, settled, false
	}

	// No session — fall back to scheduler retry + task to REVIEW unless another
	// session is still working.
	s.scheduler.HandleTaskCompleted(data.TaskID, false)
	s.scheduler.RetryTask(data.TaskID)
	s.writeTaskReviewState(ctx, data.TaskID, data.SessionID)

	go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
	return nil, true, false
}

func (s *Service) shouldDropSessionFailure(
	ctx context.Context,
	data watcher.AgentEventData,
	source string,
	dropWhenUnavailable bool,
) (bool, models.TaskSessionState) {
	if data.SessionID == "" {
		return false, ""
	}
	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil || session == nil {
		s.logger.Warn("dropping session failure because current state is unavailable",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("failure_source", source),
			zap.Error(err))
		if dropWhenUnavailable {
			// The workflow state is unavailable, but the execution ID is still
			// authoritative enough for bounded runtime cleanup. Leaving it alive
			// here leaks agentctl/port state until restart reconciliation.
			go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
		}
		return dropWhenUnavailable, ""
	}
	if isTerminalSessionState(session.State) {
		s.resetTransientRetryWithContext(ctx, data.SessionID, true)
		s.logger.Debug("dropping session failure for terminal session",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("failure_source", source),
			zap.String("session_state", string(session.State)))
		go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
		return true, session.State
	}
	liveExecutionID, _ := s.agentManager.GetExecutionIDForSession(ctx, data.SessionID)
	if data.AgentExecutionID != "" && liveExecutionID != "" && liveExecutionID != data.AgentExecutionID {
		s.logger.Debug("dropping session failure for rotated execution",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("failure_source", source),
			zap.String("event_execution_id", data.AgentExecutionID),
			zap.String("live_execution_id", liveExecutionID))
		go s.cleanupAgentExecution(data.AgentExecutionID, data.TaskID, data.SessionID)
		return true, ""
	}
	return false, ""
}

type executionTeardownIntent uint8

const (
	executionTeardownIntentGraceful executionTeardownIntent = iota + 1
	executionTeardownIntentForce
)

type executionTeardownClaim struct {
	intent             executionTeardownIntent
	expiresAt          time.Time
	cleanupCompleted   bool
	preserveActiveTurn bool
	// failureCleanup marks the teardown of a recoverable failure. A launch that
	// replaces the failed execution may take it over; a requested stop may not.
	failureCleanup bool
}

// claimExecutionTeardown accepts the first teardown intent for one concrete
// execution. Callers with a session ID must invoke it while holding that
// session's cancelInFlight guard, making the decision atomic with the state
// read/write that justified the intent. The blocking teardown itself happens
// only after that guard is released.
func (s *Service) claimExecutionTeardown(
	sessionID, executionID string,
	intent executionTeardownIntent,
) bool {
	_, claimed := s.claimExecutionTeardownWithToken(sessionID, executionID, intent)
	return claimed
}

func (s *Service) claimExecutionTeardownWithToken(
	sessionID, executionID string,
	intent executionTeardownIntent,
) (executionTeardownClaim, bool) {
	return s.claimExecutionTeardownWithTokenAndTurnPolicy(sessionID, executionID, intent, false)
}

func (s *Service) claimExecutionTeardownWithTokenAndTurnPolicy(
	sessionID, executionID string,
	intent executionTeardownIntent,
	preserveActiveTurn bool,
) (executionTeardownClaim, bool) {
	if sessionID == "" || executionID == "" {
		return executionTeardownClaim{}, false
	}
	key := terminalExecutionKey(sessionID, executionID)
	for {
		now := time.Now()
		claim := executionTeardownClaim{
			intent:             intent,
			expiresAt:          now.Add(completedExecutionRetention),
			preserveActiveTurn: preserveActiveTurn,
		}
		value, loaded := s.executionTeardownClaims.LoadOrStore(key, claim)
		if !loaded {
			time.AfterFunc(completedExecutionRetention, func() {
				s.deleteExecutionTeardownClaimIfExpired(key, claim.expiresAt)
			})
			return claim, true
		}
		current, ok := value.(executionTeardownClaim)
		if !ok {
			s.executionTeardownClaims.Delete(key)
			continue
		}
		if now.Before(current.expiresAt) {
			return executionTeardownClaim{}, false
		}
		if s.executionTeardownClaims.CompareAndDelete(key, current) {
			continue
		}
	}
}

// releaseExecutionTeardownClaim rolls back an exact execution claim made by a
// lifecycle operation that failed before its durable state transition. The
// caller must still hold the session guard, so another session-scoped teardown
// cannot replace the claim between the load and compare-and-delete.
func (s *Service) releaseExecutionTeardownClaim(sessionID, executionID string) {
	if sessionID == "" || executionID == "" {
		return
	}
	key := terminalExecutionKey(sessionID, executionID)
	value, ok := s.executionTeardownClaims.Load(key)
	if !ok {
		return
	}
	claim, ok := value.(executionTeardownClaim)
	if !ok {
		s.executionTeardownClaims.Delete(key)
		return
	}
	s.executionTeardownClaims.CompareAndDelete(key, claim)
}

// claimForcedExecutionCleanup serializes exact-execution cleanup arbitration
// with coordinator cancellation. The caller performs blocking cleanup only
// after this method releases the per-session guard.
func (s *Service) claimForcedExecutionCleanup(sessionID, executionID string) bool {
	_, claimed := s.claimForcedExecutionCleanupWithToken(sessionID, executionID)
	return claimed
}

func (s *Service) claimForcedExecutionCleanupWithToken(
	sessionID, executionID string,
) (executionTeardownClaim, bool) {
	return s.claimForcedExecutionCleanupWithValidation(sessionID, executionID, nil)
}

func (s *Service) claimForcedExecutionCleanupWithValidation(
	sessionID, executionID string,
	validate func() bool,
) (executionTeardownClaim, bool) {
	return s.claimForcedExecutionCleanupWithValidationAndClaimed(sessionID, executionID, validate, nil)
}

func (s *Service) claimForcedExecutionCleanupWithValidationAndClaimed(
	sessionID, executionID string,
	validate func() bool,
	onClaimed func(),
) (executionTeardownClaim, bool) {
	if executionID == "" {
		return executionTeardownClaim{}, false
	}
	if sessionID == "" {
		return executionTeardownClaim{}, true
	}
	for {
		if s.isCancelInFlight(sessionID) {
			// Cleanup is a terminal claim, not an advisory event. Defer it until
			// the cancellation owner has completed its lifecycle and reconciliation
			// so a cancellation cannot strand the execution teardown.
			if err := s.waitForCancelInFlight(context.Background(), sessionID); err != nil {
				return executionTeardownClaim{}, false
			}
			continue
		}
		lock, release := s.acquireCancelInFlightGuard(sessionID)
		lock.Lock()
		if s.isCancelInFlight(sessionID) {
			lock.Unlock()
			release()
			continue
		}
		if validate != nil && !validate() {
			lock.Unlock()
			release()
			return executionTeardownClaim{}, false
		}
		claim, claimed := s.claimExecutionTeardownWithToken(
			sessionID,
			executionID,
			executionTeardownIntentForce,
		)
		if claimed && onClaimed != nil {
			onClaimed()
		}
		lock.Unlock()
		release()
		return claim, claimed
	}
}

// RegisterExecutionStopOwner records explicit teardown ownership before a
// cancellation write. Registration never suppresses the requested stop; it
// only keeps orphan cleanup from racing that owner for the same execution.
func (s *Service) RegisterExecutionStopOwner(sessionID, executionID string, force bool) {
	s.registerExecutionStopOwnerWithRollback(sessionID, executionID, force)
}

// registerExecutionStopOwnerWithRollback records explicit teardown ownership
// and returns a rollback that removes only the claim this call installed or
// upgraded, leaving any newer owner's claim untouched.
func (s *Service) registerExecutionStopOwnerWithRollback(
	sessionID, executionID string,
	force bool,
) func() {
	if sessionID == "" || executionID == "" {
		return nil
	}
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	if !lock.TryLock() {
		release()
		return nil
	}
	defer func() {
		lock.Unlock()
		release()
	}()
	if s.isCancelInFlight(sessionID) {
		s.logger.Debug("deferring execution stop ownership while cancellation is in progress",
			zap.String("session_id", sessionID),
			zap.String("execution_id", executionID))
		return nil
	}

	intent := executionTeardownIntentGraceful
	if force {
		intent = executionTeardownIntentForce
	}
	if claim, claimed := s.claimExecutionTeardownWithToken(sessionID, executionID, intent); claimed {
		key := terminalExecutionKey(sessionID, executionID)
		return func() {
			s.executionTeardownClaims.CompareAndDelete(key, claim)
		}
	}
	if !force {
		return s.blockReplacementTakeoverLocked(sessionID, executionID)
	}

	// An explicit force request escalates advisory metadata, but it always runs
	// regardless of whether another stop already registered this execution.
	key := terminalExecutionKey(sessionID, executionID)
	value, ok := s.executionTeardownClaims.Load(key)
	current, valid := value.(executionTeardownClaim)
	if !ok || !valid {
		return nil
	}
	if current.intent != executionTeardownIntentGraceful {
		return s.blockReplacementTakeoverLocked(sessionID, executionID)
	}
	upgraded := executionTeardownClaim{
		intent:    executionTeardownIntentForce,
		expiresAt: time.Now().Add(completedExecutionRetention),
	}
	s.executionTeardownClaims.Store(key, upgraded)
	time.AfterFunc(completedExecutionRetention, func() {
		s.deleteExecutionTeardownClaimIfExpired(key, upgraded.expiresAt)
	})
	return func() {
		s.executionTeardownClaims.CompareAndSwap(key, upgraded, current)
	}
}

// blockReplacementTakeoverLocked clears failureCleanup when a requested stop
// joins an active recoverable-failure claim so a later replacement cannot take
// over a stop the user requested.
func (s *Service) blockReplacementTakeoverLocked(sessionID, executionID string) func() {
	key := terminalExecutionKey(sessionID, executionID)
	for {
		value, ok := s.executionTeardownClaims.Load(key)
		current, valid := value.(executionTeardownClaim)
		if !ok || !valid || !current.failureCleanup || current.preserveActiveTurn {
			return nil
		}
		updated := current
		updated.failureCleanup = false
		if s.executionTeardownClaims.CompareAndSwap(key, current, updated) {
			return func() {
				s.executionTeardownClaims.CompareAndSwap(key, updated, current)
			}
		}
	}
}

// RegisterExecutionReplacementStopOwner claims a profile-replacement stop
// without allowing the old execution's event to complete the incoming turn.
func (s *Service) RegisterExecutionReplacementStopOwner(
	ctx context.Context,
	sessionID, executionID string,
) bool {
	if sessionID == "" || executionID == "" {
		return false
	}
	if cancelInFlightGuardHeldForSession(ctx, sessionID) ||
		executionReplacementStopOwnerGuardHeldForSession(ctx, sessionID) {
		return s.registerExecutionReplacementStopOwnerLocked(sessionID, executionID)
	}
	guard, release := s.acquireCancelInFlightGuard(sessionID)
	if !guard.TryLock() {
		release()
		return false
	}
	defer func() {
		guard.Unlock()
		release()
	}()
	return s.registerExecutionReplacementStopOwnerLocked(sessionID, executionID)
}

func (s *Service) registerExecutionReplacementStopOwnerLocked(sessionID, executionID string) bool {
	if s.isCancelInFlight(sessionID) {
		return false
	}

	_, claimed := s.claimExecutionTeardownWithTokenAndTurnPolicy(
		sessionID, executionID, executionTeardownIntentForce, true,
	)
	if claimed {
		return true
	}
	return s.takeOverFailureCleanup(sessionID, executionID)
}

// takeOverFailureCleanup lets a replacement own the teardown of a failed
// execution. The cleanup records its completion without the session guard, so
// the swap retries on that concurrent update.
func (s *Service) takeOverFailureCleanup(sessionID, executionID string) bool {
	key := terminalExecutionKey(sessionID, executionID)
	for {
		claim, exists := s.executionTeardownClaimFor(sessionID, executionID)
		if !exists || claim.preserveActiveTurn {
			return exists
		}
		if !claim.failureCleanup {
			return false
		}
		replacement := claim
		replacement.preserveActiveTurn = true
		if s.executionTeardownClaims.CompareAndSwap(key, claim, replacement) {
			return true
		}
	}
}

func (s *Service) deleteExecutionTeardownClaimIfExpired(key string, expiresAt time.Time) {
	value, ok := s.executionTeardownClaims.Load(key)
	if !ok {
		return
	}
	claim, ok := value.(executionTeardownClaim)
	if !ok || !claim.expiresAt.After(expiresAt) {
		s.executionTeardownClaims.Delete(key)
	}
}

func (s *Service) hasExecutionTeardownOwner(sessionID, executionID string) bool {
	_, ok := s.executionTeardownClaimFor(sessionID, executionID)
	return ok
}

func (s *Service) executionTeardownPreservesActiveTurn(sessionID, executionID string) bool {
	claim, ok := s.executionTeardownClaimFor(sessionID, executionID)
	return ok && claim.preserveActiveTurn
}

func (s *Service) hasGracefulExecutionTeardownOwner(sessionID, executionID string) bool {
	claim, ok := s.executionTeardownClaimFor(sessionID, executionID)
	return ok && claim.intent == executionTeardownIntentGraceful
}

func (s *Service) executionTeardownClaimFor(sessionID, executionID string) (executionTeardownClaim, bool) {
	if sessionID == "" || executionID == "" {
		return executionTeardownClaim{}, false
	}
	value, ok := s.executionTeardownClaims.Load(terminalExecutionKey(sessionID, executionID))
	if !ok {
		return executionTeardownClaim{}, false
	}
	claim, ok := value.(executionTeardownClaim)
	return claim, ok && time.Now().Before(claim.expiresAt)
}

// wasResumeAttempt checks whether the session's last execution used a resume token.
// If the token is still present in the DB, the agent was started with --resume.
func (s *Service) wasResumeAttempt(ctx context.Context, sessionID string) bool {
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil || running == nil {
		return false
	}
	return running.ResumeToken != ""
}

// clearResumeToken removes the resume token from the executor running record so
// the next agent start won't use --resume. Callers use this for explicit fresh
// starts and after a successful context reset; ordinary ACP startup failures
// retain the token so the session can be retried.
//
// Unconditional clear: passes expectedExecID="" so the narrow update is not
// CAS-guarded — clearing a token is always intentional regardless of which
// execution is currently registered.
func (s *Service) clearResumeToken(ctx context.Context, sessionID string) error {
	err := s.repo.UpdateResumeToken(ctx, sessionID, "", "", "")
	if errors.Is(err, models.ErrExecutorRunningNotFound) {
		return nil
	}
	if err != nil {
		s.logger.Error("failed to clear resume token",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
	return err
}

// handleRecoverableFailure handles agent failures by keeping the session recoverable.
// Instead of marking the session FAILED (terminal), it sets WAITING_FOR_INPUT and
// creates an error message with recovery action buttons so the user can choose to
// resume the agent session or start fresh.
func (s *Service) handleRecoverableFailure(ctx context.Context, data watcher.AgentEventData) {
	if data.SessionID == "" {
		if dispatch, _ := s.handleRecoverableFailureLockedState(ctx, data, lifecycle.StopReasonRecoverableAgentFailure); dispatch != nil {
			s.startAgentFailureRecovery(dispatch)
		}
		return
	}

	lock, release := s.acquireCancelInFlightGuard(data.SessionID)
	lock.Lock()

	if _, err := s.repo.GetTaskSession(ctx, data.SessionID); err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			s.logger.Debug("skipping recoverable failure for deleted session",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID))
			lock.Unlock()
			release()
			return
		}
		s.logger.Warn("failed to reload session before recoverable failure; continuing",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
	}
	dispatch, _ := s.handleRecoverableFailureLockedState(ctx, data, lifecycle.StopReasonRecoverableAgentFailure)
	lock.Unlock()
	release()
	if dispatch != nil {
		s.startAgentFailureRecovery(dispatch)
	}
}

// handleRecoverableFailureLockedState performs recovery side effects while the
// session's cancelInFlight guard is held and returns the workflow dispatch to
// run after the guard is released. Deletion uses the same guard, so an active
// error event cannot publish after the deleted-session inactive event.
func (s *Service) handleRecoverableFailureLockedState(
	ctx context.Context,
	data watcher.AgentEventData,
	stopReason string,
) (func(context.Context), bool) {
	return s.recoverableFailureAfterRoute(ctx, data, stopReason, nil)
}

func (s *Service) recoverableFailureAfterRoute(ctx context.Context, data watcher.AgentEventData, stopReason string, handoff <-chan bool) (func(context.Context), bool) {
	cleanup, notify, settled := s.settleRecoverableFailureLocked(ctx, data, stopReason)
	if notify == nil {
		return cleanup, settled
	}
	return func(workerCtx context.Context) {
		cleanup(workerCtx)
		// A mid-turn switch needs the session to settle before it can claim a successor.
		if handoff != nil {
			select {
			case accepted := <-handoff:
				if accepted {
					return
				}
			case <-workerCtx.Done():
				return
			}
		}
		if state, _, ok := s.failedRouteAutoRetryTarget(workerCtx, data.SessionID); ok {
			if _, pending := dynamicruntime.FailedRouteRetryPending(*state); pending {
				return
			}
		}
		if !s.turnFailureSessionNeedsInput(workerCtx, data.SessionID) {
			return
		}
		notify(workerCtx)
	}, settled
}

func (s *Service) settleRecoverableFailureLocked(ctx context.Context, data watcher.AgentEventData, stopReason string) (cleanup, notify func(context.Context), settled bool) {
	completionFollowUp := false
	if session, err := s.repo.GetTaskSession(ctx, data.SessionID); err == nil && session != nil {
		completionFollowUp = models.IsCompletionFollowUpSession(session.Metadata)
	}
	s.logger.Warn("handling recoverable agent failure",
		zap.String("task_id", data.TaskID),
		zap.String("session_id", data.SessionID),
		zap.String("error", data.ErrorMessage))

	if isAuthenticationRecoveryFailure(data) && data.AgentExecutionID != "" {
		if err := s.executor.RejectCopilotAppGrant(ctx, data.AgentExecutionID); err != nil {
			s.logger.Warn("failed to record Copilot App grant rejection",
				zap.String("execution_id", data.AgentExecutionID), zap.Error(err))
		}
	}
	failedTurnID, turnSettled := s.settleRecoverableFailedTurn(ctx, data)
	if !completionFollowUp {
		s.reconcileCIAutoFixTurnBeforeCompletion(ctx, data.TaskID, data.SessionID, "")
	}
	s.completeTurnForSession(withCompletionEventTime(ctx, data.EventTime), data.SessionID)
	settled = turnSettled && s.persistRecoverableFailureOutcome(ctx, data, failedTurnID)
	nextState := s.recoverableFailureNextState(ctx, data.SessionID)
	stateSettled, _ := s.settleRecoverableFailureSessionState(ctx, data, nextState, completionFollowUp)
	settled = settled && stateSettled
	cleanup = s.recoverableFailureCleanup(data, stopReason, completionFollowUp)
	if !settled || nextState != models.TaskSessionStateWaitingForInput || data.RecoveryDisposition == stopReasonCancelled {
		return cleanup, nil, settled
	}
	if failedTurnID == "" {
		failedTurnID = data.TurnID
	}
	return cleanup, s.turnFailureNotification(data.TaskID, data.SessionID, failedTurnID), settled
}

func (s *Service) settleRecoverableFailedTurn(
	ctx context.Context,
	data watcher.AgentEventData,
) (string, bool) {
	// Capture the turn this failure terminates before completing it, and mark it
	// so its completion reports had_output=true (its recovery/error entry is the
	// turn's outcome). The captured ID also lets the recovery message attach to
	// this same turn instead of lazily opening a second empty turn — otherwise
	// both turns would emit a spurious empty-turn notice.
	failedTurnID := s.markTurnErrorTerminated(ctx, data.SessionID)
	if failedTurnID == "" || data.AgentExecutionID == "" {
		return failedTurnID, true
	}
	state := messagequeue.ManagedInputStateUncertain
	outcome := "execution_failed_effects_unknown"
	if data.EvidenceKnown && !data.OutputObserved && !data.EffectObserved {
		state = messagequeue.ManagedInputStateFailed
		outcome = "execution_failed_without_observed_effects"
	}
	if err := s.settleManagedInputTurn(
		ctx, data.TaskID, data.SessionID, failedTurnID, data.AgentExecutionID, state, outcome,
	); err != nil {
		s.logger.Warn("failed to settle failed managed input",
			zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID),
			zap.String("turn_id", failedTurnID), zap.Error(err))
		return failedTurnID, false
	}
	return failedTurnID, true
}

func (s *Service) persistRecoverableFailureOutcome(
	ctx context.Context,
	data watcher.AgentEventData,
	failedTurnID string,
) bool {
	settled := true
	if err := s.persistLastAgentError(ctx, data); err != nil {
		settled = false
		s.logger.Warn("failed to persist last agent error",
			zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID), zap.Error(err))
	}
	// Create a status message with recovery action metadata. Session failures
	// are chronological transcript entries for every task surface, including
	// Office sessions. Only the current metadata record owns recovery controls;
	// the persisted message remains as history after it is retired.
	if s.messageCreator != nil {
		// The failure is logged inside persistRecoveryStatusMessage; recovery
		// continues so the session still transitions and surfaces its error.
		if err := s.createRecoveryStatusMessage(ctx, data, failedTurnID); err != nil {
			settled = false
		}
	}
	return settled
}

// recoverableFailureNextState keeps Office sessions terminal while Kanban /
// quick-chat sessions remain resumable through the existing recovery controls.
func (s *Service) recoverableFailureNextState(ctx context.Context, sessionID string) models.TaskSessionState {
	if s.isOfficeSession(ctx, sessionID) {
		return models.TaskSessionStateFailed
	}
	return models.TaskSessionStateWaitingForInput
}

func (s *Service) settleRecoverableFailureSessionState(
	ctx context.Context,
	data watcher.AgentEventData,
	nextState models.TaskSessionState,
	completionFollowUp bool,
) (settled, changed bool) {
	updated, changed := s.updateTaskSessionStateWithHook(
		ctx, data.TaskID, data.SessionID, nextState, data.ErrorMessage, false, nil,
	)
	if updated == nil || updated.State != nextState {
		return false, false
	}
	// Ensure task is in REVIEW state unless another session is still working.
	// Unlike the success path (processOnTurnCompleteViaEngine runs first and
	// skips this write entirely on a transition), REVIEW is written before the
	// reconciliation below runs. A pending signal that reconciles into a
	// transition here is a transient REVIEW flash a watching client could
	// observe; that's accepted as the price of keeping this failure path
	// simple, since the agent genuinely did fail.
	s.writeTaskReviewState(ctx, data.TaskID, data.SessionID)

	// Give the ADR 0015 reconciler a second chance: a step_complete_kandev
	// call that landed mid-turn (session still RUNNING) is never picked up
	// by processOnTurnCompleteViaEngine when the turn fails instead of
	// completing successfully, so the signal would otherwise sit inert in
	// the session's metadata bag until it's silently cleared on resume.
	// Office sessions go FAILED, not WAITING_FOR_INPUT, and must not
	// advance the step here.
	if !completionFollowUp && nextState == models.TaskSessionStateWaitingForInput && data.SessionID != "" {
		s.reconcileStepCompletionAfterFailure(ctx, data)
	}
	return true, changed
}

func (s *Service) reconcileStepCompletionAfterFailure(ctx context.Context, data watcher.AgentEventData) {
	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil {
		s.logger.Warn("failed to reload session for step-completion reconciliation; "+
			"a pending signal may be dropped",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
		return
	}
	if signal, ok := models.LoadPendingStepSignal(session.Metadata); ok {
		s.reconcileStepCompletionSignalLocked(ctx, data.TaskID, data.SessionID, signal.StepID)
	}
}

// recoverableFailureCleanup defers teardown and workflow dispatch until after
// cancelInFlight is released: lifecycle publishers may still hold their prompt
// lock, and a workflow restart must observe the failed execution's released
// slot.
func (s *Service) recoverableFailureCleanup(
	data watcher.AgentEventData,
	stopReason string,
	completionFollowUp bool,
) func(context.Context) {
	return func(workerCtx context.Context) {
		if !s.cleanupAgentExecutionWithReason(workerCtx, data.AgentExecutionID, data.TaskID, data.SessionID,
			stopReason) {
			return
		}
		if !completionFollowUp && workerCtx.Err() == nil {
			s.dispatchKanbanAgentErrorTriggerRecovered(workerCtx, data)
		}
	}
}

func (s *Service) persistLastAgentError(ctx context.Context, data watcher.AgentEventData) error {
	errMsg := agentFailureMessage(data)
	details := routingerr.Sanitize(data.FailureDetails)
	deliverySubmissionID := ""
	if data.FailureCode == "DURABLE_DELIVERY_UNCERTAIN" && data.DeliverySubmissionID != "" &&
		data.DeliverySubmissionID == data.FailureDetails {
		deliverySubmissionID = data.DeliverySubmissionID
	}
	lastErr := models.LastAgentError{
		Message:              errMsg,
		OccurredAt:           time.Now().UTC(),
		Scope:                models.ErrorScopeSession,
		AgentExecutionID:     data.AgentExecutionID,
		ExecutionID:          data.AgentExecutionID,
		Phase:                data.Phase,
		AttemptID:            data.AttemptID,
		Causes:               models.NormalizeAgentErrorCauses(data.Causes),
		RemediationURL:       providerRemediationURL(data),
		Code:                 data.FailureCode,
		Details:              details,
		DeliverySubmissionID: deliverySubmissionID,
		StartupReason:        data.StartupFailureReason,
		StartupAttempts:      data.StartupFailureAttempts,
		StartupNPMCode:       data.StartupFailureNPMCode,
		StampValue:           agentFailureStamp(data),
	}
	if err := s.repo.SetSessionMetadataKey(ctx, data.SessionID, models.SessionMetaKeyLastAgentError, lastErr); err != nil {
		s.logger.Warn("failed to persist last agent error",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.Error(err))
		return err
	}
	if s.eventBus != nil {
		eventData := map[string]interface{}{
			"task_id":            data.TaskID,
			"session_id":         data.SessionID,
			"active":             true,
			"scope":              models.ErrorScopeSession,
			"message":            lastErr.Message,
			"occurred_at":        lastErr.OccurredAt.Format(time.RFC3339Nano),
			"stamp":              lastErr.Stamp(),
			"agent_execution_id": lastErr.AgentExecutionID,
			"execution_id":       lastErr.ExecutionID,
		}
		if lastErr.Phase != "" {
			eventData["phase"] = lastErr.Phase
		}
		if lastErr.AttemptID != "" {
			eventData["attempt_id"] = lastErr.AttemptID
		}
		if len(lastErr.Causes) > 0 {
			eventData["causes"] = models.NormalizeAgentErrorCauses(lastErr.Causes)
		}
		if lastErr.RemediationURL != "" {
			eventData["remediation_url"] = lastErr.RemediationURL
		}
		if lastErr.Code != "" {
			eventData["code"] = lastErr.Code
		}
		if lastErr.Details != "" {
			eventData["details"] = lastErr.Details
		}
		if lastErr.DeliverySubmissionID != "" {
			eventData["delivery_submission_id"] = lastErr.DeliverySubmissionID
		}
		if err := s.eventBus.Publish(ctx, events.TaskSessionErrorChanged, bus.NewEvent(
			events.TaskSessionErrorChanged,
			"orchestrator",
			eventData,
		)); err != nil {
			s.logger.Warn("failed to publish task session error event",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.Error(err))
			return err
		}
	}
	return nil
}

func agentFailureMessage(data watcher.AgentEventData) string {
	if strings.TrimSpace(data.ErrorMessage) != "" {
		return data.ErrorMessage
	}
	return defaultAgentFailedMessage
}

func agentFailureStamp(data watcher.AgentEventData) string {
	if stamp := strings.TrimSpace(data.ErrorStamp); stamp != "" {
		return stamp
	}
	return models.StableLaunchErrorStamp(
		data.TaskID,
		data.SessionID,
		data.AgentExecutionID,
		data.AttemptID,
		data.FailureCode,
		agentFailureMessage(data),
	)
}

// launchFailureIsTaskOwned reports whether the launch producer proved that a
// failure affects the task's shared workspace or workflow. Generic launch
// errors remain session-owned so a profile-specific startup failure cannot
// surface recovery controls on another session.
func launchFailureIsTaskOwned(lastError models.LastAgentError, launchErr error) bool {
	if lastError.Scope == models.ErrorScopeTask {
		return true
	}
	switch lastError.Code {
	case models.LaunchErrorCategoryBaseBranchMissing,
		models.LaunchErrorCategoryDefaultBranchUnresolved,
		models.LaunchErrorCategoryWorkspaceCheckoutFailed,
		models.LaunchErrorCategoryPRAlreadyClosed:
		return true
	case models.LaunchErrorCategoryGenericLaunchFailure:
		var recoveryErr *worktree.WorktreeRecoveryError
		return errors.As(launchErr, &recoveryErr)
	default:
		return false
	}
}

// handleLaunchFailed projects shared workspace failures at task scope while
// retaining profile-specific startup failures on their originating session.
// The executor has already persisted the source session marker when this
// callback runs.
func (s *Service) handleLaunchFailed(
	ctx context.Context,
	taskID, sessionID, _ string,
	launchErr error,
) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		if err != nil {
			s.logger.Warn("failed to load launch failure session",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
		return
	}
	lastError, found := models.LoadLastAgentError(session.Metadata)
	if !found || lastError.IsDismissed() {
		return
	}
	if !launchFailureIsTaskOwned(lastError, launchErr) {
		if lastError.TurnID == "" {
			lastError.TurnID = bootstrapFailureTurnIDFromContext(ctx)
			if err := s.recordBootstrapFailureTurnID(ctx, sessionID, lastError); err != nil {
				s.logger.Warn("failed to record failed bootstrap turn", zap.String("session_id", sessionID), zap.Error(err))
				return
			}
		}
		if err := s.persistBootstrapFailureMessage(ctx, taskID, sessionID, session.AgentExecutionID, lastError); err != nil {
			s.logger.Warn("failed to persist session-owned launch failure history",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
		return
	}
	taskError := models.TaskLaunchError{
		Message:          lastError.Message,
		OccurredAt:       lastError.OccurredAt,
		Scope:            models.ErrorScopeTask,
		SessionID:        sessionID,
		Code:             lastError.Code,
		Details:          lastError.Details,
		RecoveryActions:  lastError.RecoveryActions,
		TaskRepositoryID: lastError.TaskRepositoryID,
		StampValue:       lastError.Stamp(),
	}
	if !s.persistTaskLaunchError(ctx, taskID, taskError) {
		s.logger.Warn("failed to persist task-owned launch error",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(launchErr))
		return
	}
	s.dismissRecoveredAgentError(ctx, taskID, session, time.Now().UTC())
}

// clearRecoveredAgentError retires the current session error while preserving
// its record for transcript hydration and investigation. The inactive event
// clears only the live projection; a later failure publishes a new active
// stamp and re-arms the controls.
func (s *Service) clearRecoveredAgentError(ctx context.Context, taskID string, session *models.TaskSession) {
	s.dismissRecoveredAgentError(ctx, taskID, session, time.Now().UTC())
}

// dismissRecoveredAgentError reports whether it retired the error held by the
// caller's session snapshot.
func (s *Service) dismissRecoveredAgentError(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	dismissedAt time.Time,
) bool {
	if session == nil || session.ID == "" {
		return false
	}
	lastErr, ok := models.LoadLastAgentError(session.Metadata)
	if !ok || lastErr.IsDismissed() {
		return false
	}
	lastErr.DismissedAt = &dismissedAt
	recoveryRepo := s.taskLaunchRecoveryRepo
	if recoveryRepo == nil {
		var ok bool
		recoveryRepo, ok = s.repo.(taskLaunchRecoveryRepository)
		if !ok {
			s.logger.Warn("cannot retire recovered agent error without stamp-CAS repository",
				zap.String("task_id", taskID),
				zap.String("session_id", session.ID))
			return false
		}
	}
	stored, err := recoveryRepo.SetSessionMetadataKeyIfStamp(
		ctx,
		session.ID,
		models.SessionMetaKeyLastAgentError,
		lastErr.Stamp(),
		lastErr,
	)
	if err != nil {
		s.logger.Warn("failed to retire recovered agent error",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
		return false
	}
	if !stored {
		// A successor failure won the metadata race. Do not overwrite the
		// caller's snapshot or publish an inactive event for the old stamp.
		return false
	}
	// Keep the in-memory copy in step: the session-state publish below reads
	// its `session_metadata` straight off this object.
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	session.Metadata[models.SessionMetaKeyLastAgentError] = lastErr
	if s.eventBus == nil {
		return true
	}
	if err := s.eventBus.Publish(ctx, events.TaskSessionErrorChanged, bus.NewEvent(
		events.TaskSessionErrorChanged,
		"orchestrator",
		map[string]interface{}{
			"task_id":    taskID,
			"session_id": session.ID,
			"scope":      models.ErrorScopeSession,
			"stamp":      lastErr.Stamp(),
			"active":     false,
		},
	)); err != nil {
		s.logger.Warn("failed to publish recovered task session error event",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
	}
	return true
}

// markRecoveryResolved persists the successful boot timestamp on the session.
// The boot transcript is useful observability, but its writes are best effort.
// Session metadata is the authoritative recovery result used by the frontend
// after a reload when the transcript row is missing or incomplete.
func (s *Service) markRecoveryResolved(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	markerSnapshot interruptedMarkerSnapshot,
	markerSnapshotKnown bool,
) *time.Time {
	errorStamp := ""
	if lastError, found := models.LoadLastAgentError(session.Metadata); found && !lastError.IsDismissed() {
		errorStamp = lastError.Stamp()
	}
	return s.markRecoveryResolvedForAttempt(
		ctx, sessionID, session, "", errorStamp, markerSnapshot, markerSnapshotKnown,
	)
}

func (s *Service) markRecoveryResolvedForAttempt(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	attemptID string,
	errorStamp string,
	markerSnapshot interruptedMarkerSnapshot,
	markerSnapshotKnown bool,
) *time.Time {
	resolvedAt := time.Now().UTC()
	resolvedAtValue := resolvedAt.Format(time.RFC3339Nano)
	if err := s.repo.SetSessionMetadataKey(
		ctx,
		sessionID,
		models.SessionMetaKeyRecoveryResolvedAt,
		resolvedAtValue,
	); err != nil {
		s.logger.Warn("failed to persist recovery resolution",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return nil
	}
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	session.Metadata[models.SessionMetaKeyRecoveryResolvedAt] = resolvedAtValue
	resolutionRecorded := errorStamp == ""
	if errorStamp != "" {
		resolutionRecorded = s.recordRecoveryResolutionForAttempt(
			ctx, sessionID, session, attemptID, errorStamp, resolvedAt,
		)
	}
	if session.TaskID != "" {
		s.dismissRecoveredAgentErrorForAttempt(ctx, session.TaskID, session, errorStamp, resolutionRecorded, resolvedAt)
	}
	// A known recovery attempt whose task read failed keeps its durable
	// settlement so a later sweep can retry it.
	if !markerSnapshotKnown || markerSnapshot.captured {
		s.clearRecoveryMetadataAfterBoot(ctx, sessionID, session)
	}
	return &resolvedAt
}

func (s *Service) recordRecoveryResolutionForAttempt(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	attemptID string,
	errorStamp string,
	resolvedAt time.Time,
) bool {
	if attemptID == "" {
		s.logger.Warn("cannot persist stamp-specific recovery resolution without an owned attempt",
			zap.String("session_id", sessionID))
		return false
	}
	recorder, supported := s.repo.(interface {
		RecordSessionRecoveryResolution(context.Context, string, models.SessionRecoveryResolution) (bool, error)
	})
	if !supported {
		s.logger.Warn("repository cannot persist stamp-specific recovery resolution",
			zap.String("session_id", sessionID))
		return false
	}
	stored, err := recorder.RecordSessionRecoveryResolution(ctx, sessionID, models.SessionRecoveryResolution{
		ErrorStamp: errorStamp,
		AttemptID:  attemptID,
		ResolvedAt: resolvedAt,
	})
	if err != nil {
		s.logger.Warn("failed to persist stamp-specific recovery resolution",
			zap.String("session_id", sessionID), zap.Error(err))
		return false
	}
	if stored {
		s.reloadRecoveryResolutionMetadata(ctx, sessionID, session)
	}
	return stored
}

func (s *Service) reloadRecoveryResolutionMetadata(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
) {
	latest, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to reload stamp-specific recovery resolution",
			zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	if latest == nil {
		return
	}
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	if resolutions, exists := latest.Metadata[models.SessionMetaKeyRecoveryResolutions]; exists {
		session.Metadata[models.SessionMetaKeyRecoveryResolutions] = resolutions
	} else {
		delete(session.Metadata, models.SessionMetaKeyRecoveryResolutions)
	}
}

func (s *Service) dismissRecoveredAgentErrorForAttempt(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	errorStamp string,
	resolutionRecorded bool,
	resolvedAt time.Time,
) {
	if !resolutionRecorded || errorStamp == "" {
		return
	}
	if lastError, found := models.LoadLastAgentError(session.Metadata); found && lastError.MatchesStamp(errorStamp) {
		s.dismissRecoveredAgentError(ctx, taskID, session, resolvedAt)
	}
}

func (s *Service) clearRecoveryMetadataAfterBoot(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
) {
	remover, supported := s.repo.(interface {
		RemoveSessionMetadataKeyIfJSONValue(context.Context, string, string, interface{}) (bool, error)
	})
	if !supported || session == nil {
		return
	}
	if pending, ok := session.Metadata[models.SessionMetaKeyInterruptedRecoveryPending].(string); ok && pending != "" {
		if _, err := remover.RemoveSessionMetadataKeyIfJSONValue(
			ctx, sessionID, models.SessionMetaKeyInterruptedRecoveryPending, pending,
		); err != nil {
			s.logger.Warn("failed to clear interrupted recovery marker",
				zap.String("session_id", sessionID), zap.Error(err))
		}
	}
	if settlement, ok := models.LoadInterruptedRecoverySettlement(session.Metadata); ok {
		if _, err := remover.RemoveSessionMetadataKeyIfJSONValue(
			ctx, sessionID, models.SessionMetaKeyRecoverySettlementPending, settlement,
		); err != nil {
			s.logger.Warn("failed to clear recovery settlement marker after boot",
				zap.String("session_id", sessionID), zap.Error(err))
		}
	}
}

// providerRemediationURL returns the adapter-validated remediation URL from the
// normalized provider diagnostic, or "" when the failure carried none. The URL
// is only ever set by the adapter's allowlist validator; the orchestrator does
// not validate or reconstruct URLs from prose.
func providerRemediationURL(data watcher.AgentEventData) string {
	if data.ProviderError == nil || !data.ProviderError.Valid() {
		return ""
	}
	return data.ProviderError.RemediationURL
}

// createRecoveryStatusMessage builds and persists the ActionMessage shown in
// the session transcript after a recoverable agent failure. Its stable message
// identity keeps retries and bootstrap failures idempotent.
// markTurnErrorTerminated flags the session's active turn as ending in a
// recoverable agent failure and returns its ID. The marker makes the turn's
// completion report had_output=true (its recovery/error entry is the turn's
// outcome), and the returned ID lets the recovery status message attach to that
// same turn rather than lazily opening a second empty turn. Returns "" when no
// turn is active — for example a bootstrap failure before any turn started — so
// callers fall back to the existing lazy turn resolution.
func (s *Service) markTurnErrorTerminated(ctx context.Context, sessionID string) string {
	if s.turnService == nil {
		return ""
	}
	turnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err != nil || turnID == "" {
		return ""
	}
	if err := s.turnService.PatchTurnMetadata(ctx, sessionID, turnID, map[string]interface{}{
		models.TurnMetaKeyErrorTerminated: true,
	}); err != nil {
		s.logger.Warn("failed to mark turn error-terminated",
			zap.String("session_id", sessionID),
			zap.String("turn_id", turnID),
			zap.Error(err))
	}
	return turnID
}

func (s *Service) createRecoveryStatusMessage(ctx context.Context, data watcher.AgentEventData, turnID string) error {
	if s.messageCreator == nil {
		return fmt.Errorf("recovery status message creator is unavailable")
	}
	statusMsg, meta := s.buildRecoveryStatusMessage(ctx, data)
	return s.persistRecoveryStatusMessage(ctx, data, statusMsg, meta, turnID)
}

//nolint:funlen,gocognit,cyclop // Recovery status classification stays in one pipeline shared by live turns and lifecycle history.
func (s *Service) buildRecoveryStatusMessage(ctx context.Context, data watcher.AgentEventData) (string, map[string]interface{}) {
	authErr := isAuthenticationRecoveryFailure(data)
	resumeCorrupted := routingerr.IsResumeCorrupted(data.ErrorMessage)
	displayMsg := agentFailureMessage(data)
	if authErr {
		if readable := extractReadableAuthError(data.ErrorMessage); readable != "" {
			displayMsg = readable
		}
	}

	// Resume-corrupted failures (poisoned extended-thinking state after a
	// session/load) can't be fixed by resuming — steer the user to a fresh
	// session instead of dumping the raw 400.
	classified := s.classifyKanbanFailure(data)
	statusMsg := fmt.Sprintf("Agent encountered an error: %s", displayMsg)
	if data.Phase == models.LaunchErrorPhaseBootstrap {
		statusMsg = fmt.Sprintf("Agent startup failed: %s", displayMsg)
	}
	if resumeCorrupted {
		statusMsg = "This agent session can't be resumed — its saved reasoning state is corrupted. Start a fresh session to continue."
	} else if routingerr.Decide(routingerr.ContextKanban, classified, time.Now().UTC()) == routingerr.DecisionShortRetry {
		// Classification alone does not establish that any retry was started.
		statusMsg = transientFailureManualMessage(classified)
	}
	hasResumeToken := s.wasResumeAttempt(ctx, data.SessionID)
	meta := map[string]interface{}{
		"variant":          "error",
		"recovery_actions": true,
		"scope":            models.ErrorScopeSession,
		"error_stamp":      agentFailureStamp(data),
		"session_id":       data.SessionID,
		"task_id":          data.TaskID,
		"has_resume_token": hasResumeToken,
		"is_auth_error":    authErr,
		"resume_corrupted": resumeCorrupted,
	}
	if classified.Code == routingerr.CodeAgentStorageUnavailable {
		meta["failure_code"] = string(classified.Code)
	}
	if restorable, available := recoveryWorkspaceRestorable(ctx, s.repo, data); available {
		meta["workspace_restorable"] = restorable
	}
	s.applyDynamicAttemptMetadata(ctx, meta, data, classified)
	if causes := models.NormalizeAgentErrorCauses(data.Causes); len(causes) > 0 {
		meta["causes"] = causes
	}
	if data.AttemptID != "" {
		meta["attempt_id"] = data.AttemptID
	}
	if data.AgentExecutionID != "" {
		meta["execution_id"] = data.AgentExecutionID
	}
	if data.Phase != "" {
		meta["phase"] = data.Phase
	}
	managedRuntimeStartupFailure := isManagedRuntimeStartupFailureCode(data.FailureCode)
	if data.RecoveryDisposition != "" {
		meta["failure_kind"] = failureKindProviderInterrupted
		meta["recovery_disposition"] = data.RecoveryDisposition
	}
	if data.RecoveryMode == recoveryModeContinue {
		meta["failure_kind"] = failureKindProviderInterrupted
		meta["recovery_mode"] = data.RecoveryMode
		meta["attempts_started"] = data.RecoveryAttemptsStarted
		meta["recovery_disposition"] = data.RecoveryDisposition
	}
	if !resumeCorrupted && routingerr.Decide(routingerr.ContextKanban, classified, time.Now().UTC()) == routingerr.DecisionShortRetry {
		meta["failure_kind"] = failureKindProviderInterrupted
	}
	if meta["failure_kind"] == failureKindProviderInterrupted &&
		(data.RecoveryDisposition == "" || data.RecoveryDisposition == recoveryDispositionManual) &&
		(data.RecoveryMode == recoveryModeContinue || (routingerr.Decide(routingerr.ContextKanban, classified, time.Now().UTC()) == routingerr.DecisionShortRetry &&
			(data.OutputObserved || data.EffectObserved || !data.EvidenceKnown))) {
		meta["recovery_reason"] = s.continuationRefusalReason(ctx, data)
	}
	if managedRuntimeStartupFailure {
		meta["failure_kind"] = data.FailureCode
		if data.StartupFailureNPMCode != "" {
			meta["startup_npm_code"] = data.StartupFailureNPMCode
		}
	}
	if data.StartupFailureReason != "" {
		meta["startup_reason"] = data.StartupFailureReason
	}
	if data.StartupFailureAttempts > 0 {
		meta["startup_attempts"] = data.StartupFailureAttempts
	}
	// The validated remediation URL is carried independently of quota
	// classification so the generic recoverable card can still show the link.
	if remediationURL := providerRemediationURL(data); remediationURL != "" {
		meta["remediation_url"] = remediationURL
	}
	applyProviderQuotaMetadata(meta, data, classified)
	// Quota classification sets error_output from its own provider diagnostic;
	// every other class (bootstrap, managed-runtime, and generic post-start
	// recoverable failures) surfaces its sanitized failure detail in the same
	// collapsed disclosure.
	applyRecoverableFailureDetail(meta, data)

	// Include cached auth methods so the frontend can show login options.
	if authErr {
		if methods := s.recoveryAuthMethods(ctx, data); len(methods) > 0 {
			meta["auth_methods"] = methods
		}
	}

	if managedRuntimeStartupFailure {
		meta["actions"] = []map[string]interface{}{
			wsRecoveryAction(
				data.TaskID,
				data.SessionID,
				"runtime_retry",
				"Retry runtime",
				"refresh",
				"",
				"managed-runtime-npm-retry-button",
			),
		}
	} else {
		meta["actions"] = buildRecoveryActions(data.TaskID, data.SessionID, hasResumeToken, authErr, resumeCorrupted)
	}

	return statusMsg, meta
}

func recoveryWorkspaceRestorable(
	ctx context.Context,
	repo interface {
		GetTaskSession(context.Context, string) (*models.TaskSession, error)
		GetTaskEnvironment(context.Context, string) (*models.TaskEnvironment, error)
	},
	data watcher.AgentEventData,
) (bool, bool) {
	session, err := repo.GetTaskSession(ctx, data.SessionID)
	if err != nil || session == nil || session.TaskID != data.TaskID || session.TaskEnvironmentID == "" {
		return false, false
	}
	environment, err := repo.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	if err != nil || environment == nil || environment.TaskID != data.TaskID {
		return false, false
	}
	return taskEnvironmentWorkspaceRestorable(environment), true
}

func taskEnvironmentWorkspaceRestorable(environment *models.TaskEnvironment) bool {
	if environment == nil || environment.WorkspacePath == "" {
		return false
	}
	switch environment.Status {
	case "", models.TaskEnvironmentStatusReady, models.TaskEnvironmentStatusStopped:
		return true
	default:
		return false
	}
}

func (s *Service) recoveryAuthMethods(ctx context.Context, data watcher.AgentEventData) []streams.AuthMethodInfo {
	if methods := normalizeRecoveryAuthMethods(data.SessionAuthMethods); len(methods) > 0 {
		return methods
	}
	if s.agentManager == nil || data.SessionID == "" || data.AgentExecutionID == "" {
		return nil
	}
	currentExecutionID, err := s.agentManager.GetExecutionIDForSession(ctx, data.SessionID)
	if err != nil || currentExecutionID != data.AgentExecutionID {
		return nil
	}
	return normalizeRecoveryAuthMethods(s.agentManager.GetSessionAuthMethods(data.SessionID))
}

func recoveryStatusMessageID(sessionID, stamp string) string {
	return uuid.NewSHA1(
		uuid.NameSpaceOID,
		[]byte("session-recovery:"+sessionID+":"+stamp),
	).String()
}

func (s *Service) persistRecoveryStatusMessage(
	ctx context.Context,
	data watcher.AgentEventData,
	statusMsg string,
	meta map[string]interface{},
	turnID string,
) error {
	// A captured failed-turn ID keeps the recovery entry on the turn that
	// failed; when none was captured (e.g. a bootstrap failure with no active
	// turn) fall back to the lazy active-turn resolution.
	if turnID == "" && !data.UnownedFailure && data.RecoveryMode != recoveryModeContinue {
		turnID = s.getActiveTurnID(data.SessionID)
	}
	messageID := recoveryStatusMessageID(data.SessionID, agentFailureStamp(data))
	if data.UnownedFailure {
		writer, ok := s.messageCreator.(lifecycleRecoveryNoticeMessageCreator)
		if !ok {
			return errors.New("recovery message writer cannot create a lifecycle message")
		}
		return writer.CreateSessionLifecycleMessageIdempotent(
			ctx, messageID, data.TaskID, statusMsg, data.SessionID, string(v1.MessageTypeStatus), meta,
		)
	}
	if err := s.messageCreator.CreateSessionMessageIdempotent(
		ctx,
		messageID,
		data.TaskID,
		statusMsg,
		data.SessionID,
		string(v1.MessageTypeStatus),
		turnID,
		meta,
		false,
	); err != nil {
		s.logger.Warn("failed to create recovery status message",
			zap.String("task_id", data.TaskID),
			zap.Error(err))
		return err
	}
	return nil
}

const failureKindProviderQuotaLimited = "provider_quota_limited"

// providerQuotaRecoverySource returns the approved localized provider name and
// the terminal diagnostic source that may promote quota failures onto the
// specialized recovery surface.
func providerQuotaRecoverySource(agentID string) (string, string, bool) {
	switch agentID {
	case claudeACPProviderID:
		return "Claude", streams.ProviderErrorSourceACPPrompt, true
	case "opencode-acp":
		return "OpenCode", streams.ProviderErrorSourceOpenCodeStderr, true
	default:
		return "", "", false
	}
}

// applyProviderQuotaMetadata promotes a validated, high-confidence terminal
// provider quota diagnostic to the specialized localized recovery surface.
// Generic prose and unapproved or invalid diagnostics retain the existing
// error card.
func applyProviderQuotaMetadata(
	meta map[string]interface{},
	data watcher.AgentEventData,
	classified *routingerr.Error,
) bool {
	providerName, diagnosticSource, supported := providerQuotaRecoverySource(data.AgentID)
	if !supported || data.ProviderError == nil || data.ProviderError.Source != diagnosticSource ||
		!data.ProviderError.Valid() || classified == nil ||
		classified.Code != routingerr.CodeQuotaLimited || classified.Confidence != routingerr.ConfHigh {
		return false
	}

	meta["failure_kind"] = failureKindProviderQuotaLimited
	meta["provider_name"] = providerName
	if modelID := routingerr.Sanitize(data.ProviderError.ModelID); modelID != "" {
		meta["model_id"] = modelID
	}
	resetAt := data.ProviderError.ResetAt
	if (resetAt == nil || resetAt.IsZero()) && classified.ResetHint != nil {
		resetAt = classified.ResetHint
	}
	if resetAt != nil && !resetAt.IsZero() {
		meta["reset_at"] = resetAt.UTC().Format(time.RFC3339)
	}
	if details := routingerr.Sanitize(data.ProviderError.Message); details != "" {
		meta["error_output"] = details
	}
	return true
}

// applyRecoverableFailureDetail populates the collapsed technical-details
// disclosure (error_output) from the sanitized failure detail. It never
// overrides a more specific classification (quota) that already set the field,
// and omits the disclosure when sanitization yields nothing.
func applyRecoverableFailureDetail(meta map[string]interface{}, data watcher.AgentEventData) {
	if _, ok := meta["error_output"]; ok {
		return
	}
	if details := routingerr.Sanitize(data.FailureDetails); details != "" {
		meta["error_output"] = details
	}
}

// isOfficeSession resolves Office ownership through the session's task.
// Best-effort: a missing session or task falls back to the Kanban path.
func (s *Service) isOfficeSession(ctx context.Context, sessionID string) bool {
	if sessionID == "" {
		return false
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return false
	}
	task, err := s.repo.GetTask(ctx, session.TaskID)
	return err == nil && task != nil && task.IsFromOffice
}

// handleAgentStartFailed is called by the executor when StartAgentProcess fails.
// It detects auth errors and routes them through the recoverable failure path so
// the frontend shows login guidance instead of a terminal failure.
// Returns true if the failure was handled (caller should skip default FAILED logic).
func (s *Service) handleAgentStartFailed(ctx context.Context, taskID, sessionID, agentExecutionID string, err error, fromResume bool) bool {
	failureData := watcher.AgentEventData{
		TaskID:           taskID,
		SessionID:        sessionID,
		AgentExecutionID: agentExecutionID,
		ErrorMessage:     err.Error(),
	}
	var bootstrapFailure *lifecycle.BootstrapFailure
	if errors.As(err, &bootstrapFailure) && bootstrapFailure != nil {
		failureData.ErrorMessage = bootstrapFailure.SafeDetail()
		if failureData.ErrorMessage == "" {
			failureData.ErrorMessage = "The agent could not start."
		}
		failureData.FailureCode = models.LaunchErrorCategoryGenericLaunchFailure
		failureData.Phase = models.LaunchErrorPhaseBootstrap
		failureData.AttemptID = agentExecutionID
		if attemptID := executor.ResumeAttemptIDFromContext(ctx); attemptID != "" {
			failureData.AttemptID = attemptID
		}
		failureData.ErrorStamp = models.StableLaunchErrorStamp(
			taskID, sessionID, agentExecutionID, failureData.AttemptID, models.LaunchErrorPhaseBootstrap,
		)
		operation := bootstrapFailure.Operation
		if operation == "" {
			operation = models.AgentErrorCauseOperationStart
			if fromResume {
				operation = models.AgentErrorCauseOperationResume
			}
		}
		if cause, ok := bootstrapFailure.SafeAgentErrorCause(operation); ok {
			failureData.Causes = models.NormalizeAgentErrorCauses([]models.AgentErrorCause{cause})
		}
		if bootstrapFailure.SessionFailure != nil {
			if safe := agentctltypes.NormalizeSessionOperationFailure(bootstrapFailure.SessionFailure); safe != nil {
				failureData.SessionAuthMethods = safe.AuthMethods
			}
		}
	}
	var structuredStartupFailure *routingerr.ManagedRuntimeStartupError
	if errors.As(err, &structuredStartupFailure) && structuredStartupFailure != nil {
		failureData.StartupFailureReason = structuredStartupFailure.Reason
		failureData.StartupFailureAttempts = structuredStartupFailure.Attempts
		failureData.StartupFailureNPMCode = structuredStartupFailure.NPMCode
		failureData.FailureDetails = structuredStartupFailure.Details
	}
	if classified := classifyManagedRuntimeStartupFailure(err); classified != nil {
		failureData.ErrorMessage = managedRuntimeStartupFailureMessage(classified)
		failureData.FailureCode = string(classified.Code)
		failureData.FailureDetails = classified.RawExcerpt
	}
	if structuredStartupFailure != nil && structuredStartupFailure.Cause != nil && isAuthError(structuredStartupFailure.Cause.Error()) {
		failureData.FailureCode = string(routingerr.CodeAuthRequired)
	}
	authFailure := isAuthenticationRecoveryFailure(failureData)
	if authFailure && structuredStartupFailure != nil {
		failureData.FailureCode = string(routingerr.CodeAuthRequired)
		if structuredStartupFailure.Cause != nil {
			failureData.ErrorMessage = routingerr.Sanitize(extractReadableAuthError(structuredStartupFailure.Cause.Error()))
		} else if structuredStartupFailure.Details != "" {
			failureData.ErrorMessage = routingerr.Sanitize(extractReadableAuthError(structuredStartupFailure.Details))
		}
	}
	var unlockGuard func()
	var releaseGuard func()
	var dispatch func(context.Context)
	defer func() {
		if unlockGuard != nil {
			unlockGuard()
			releaseGuard()
		}
		if dispatch != nil {
			s.startAgentFailureRecovery(dispatch)
		}
	}()
	if sessionID != "" {
		lock, release := s.acquireCancelInFlightGuard(sessionID)
		lock.Lock()
		unlockGuard = lock.Unlock
		releaseGuard = release
		if s.isCancelInFlight(sessionID) {
			s.logger.Debug("deferring agent start failure while cancellation is in progress",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
			return true
		}
		failureData.AttemptID = executor.ResumeAttemptIDFromContext(ctx)
		if failureData.AttemptID == "" {
			failureData.AttemptID = agentExecutionID
		}
		if failureData.ErrorStamp == "" {
			failureData.ErrorStamp = models.StableLaunchErrorStamp(
				taskID, sessionID, agentExecutionID, failureData.AttemptID, failureData.FailureCode,
			)
		}
		if !s.resumeAttemptAllowsExecution(sessionID, agentExecutionID, failureData.AttemptID) {
			s.logger.Debug("ignoring agent process start failure from a stale resume attempt",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("agent_execution_id", agentExecutionID),
				zap.String("attempt_id", failureData.AttemptID))
			return true
		}

		if drop, terminalState := s.shouldDropSessionFailure(ctx, failureData, "agent process start", false); drop {
			// A cancellation that landed after the executor's first terminal-state
			// read still needs its exact-execution cleanup path. Returning false lets
			// the executor observe the final CANCELLED state and arbitrate teardown.
			if terminalState == models.TaskSessionStateCancelled {
				return false
			}
			return true
		}
		s.preserveWorkflowStartPromptAfterFailure(ctx, taskID, sessionID, agentExecutionID)
		s.releaseCeilingEntryDispatchCommit(taskID, ceilingEntryDispatchCommitFromContext(ctx))
	}
	if isManagedRuntimeStartupFailureCode(failureData.FailureCode) && !authFailure {
		s.logger.Info("managed runtime startup failure is recoverable",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", agentExecutionID))
		dispatch, _ = s.handleRecoverableFailureLockedState(ctx, failureData, lifecycle.StopReasonAgentBootstrapFailed)
		return true
	}
	if s.handleDynamicAgentStartupFailure(ctx, err, &failureData, taskID, sessionID, agentExecutionID, &dispatch) {
		return true
	}

	if !authFailure {
		return false
	}
	s.logger.Info("agent start failure is auth error, treating as recoverable",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID))
	dispatch, _ = s.handleRecoverableFailureLockedState(ctx, failureData, lifecycle.StopReasonAgentBootstrapFailed)
	return true
}

func (s *Service) handleDynamicAgentStartupFailure(
	ctx context.Context,
	err error,
	failureData *watcher.AgentEventData,
	taskID, sessionID, agentExecutionID string,
	dispatch *func(context.Context),
) bool {
	classified := unavailableDynamicStartupModel(err, *failureData)
	strictModelFailure := classified != nil
	var startupFailure *routingerr.AgentStartupFailure
	if classified == nil && (!errors.As(err, &startupFailure) || startupFailure == nil) {
		return false
	}
	attempt, ok := dynamicStartupAttemptFromContext(ctx)
	if !ok {
		return false
	}
	failureData.OwnerKind = queueStatusScopeTask
	failureData.DynamicRouteAttempt = true
	failureData.EvidenceKnown = true
	if classified == nil {
		classified = classifyTrustedAgentStartupFailure(startupFailure)
	}
	var session *models.TaskSession
	var sessionErr error
	if s.repo == nil {
		sessionErr = errors.New("task session repository is not configured")
	} else {
		session, sessionErr = s.repo.GetTaskSession(ctx, sessionID)
	}
	if sessionErr != nil || !startupAttemptOwnsSession(session, agentExecutionID, attempt) ||
		(classified.Code != routingerr.CodeAgentRuntime && !strictModelFailure) {
		return false
	}
	evidence := s.unclassifiedStartupEvidence(ctx, *failureData, session, attempt, startupFailure)
	if strictModelFailure {
		*failureData = s.withStartupAttemptObservations(*failureData)
		evidence = s.unclassifiedFailureEvidence(
			ctx, *failureData, session, attempt.SessionID == sessionID,
			dynamicruntime.UnclassifiedOriginAgentStartup, routingerr.PhaseSessionInit,
			attempt.ID, "", "", false, failureData.EvidenceKnown, failureData.OutputObserved, failureData.EffectObserved,
		)
		evidence.StrictStartupModelRejection = true
	}
	if !evidence.TaskScope || !evidence.CurrentAttempt {
		return false
	}
	routeResult := s.routeDynamicAgentFailureWithEvidence(ctx, *failureData, classified, &evidence, true)
	if !routeResult.handled {
		return false
	}
	if routeResult.manualRecovery {
		s.retireExecutionActivityAndPublish(context.WithoutCancel(ctx), taskID, sessionID, agentExecutionID)
		errMsg := failureData.ErrorMessage
		if errMsg == "" {
			errMsg = defaultAgentFailedMessage
		}
		s.finalizeAutomationRun(ctx, taskID, false, errMsg)
		*dispatch, _ = s.handleRecoverableFailureLockedState(ctx, *failureData, lifecycle.StopReasonAgentBootstrapFailed)
	}
	return true
}

func startupAttemptOwnsSession(session *models.TaskSession, executionID string, attempt dynamicStartupAttempt) bool {
	return executionID != "" && session != nil && session.AgentExecutionID == executionID && session.RouteGeneration == attempt.Generation &&
		session.AgentProfileID == attempt.LogicalProfileID && session.ExecutionProfileID == attempt.ExecutionProfileID
}

func classifyTrustedAgentStartupFailure(startup *routingerr.AgentStartupFailure) *routingerr.Error {
	if startup == nil {
		return nil
	}
	classified := routingerr.Classify(routingerr.Input{
		Phase: startup.Phase, ProviderID: startup.ProviderID,
		StructuredErr: startup.Cause, Stderr: startup.Diagnostic,
	})
	if classified.Code == routingerr.CodeUnknownProvider && classified.Class == routingerr.ClassUnclassified &&
		classified.ClassifierRule == "phase.prestart.unknown" &&
		(startup.Phase == routingerr.PhaseProcessStart || startup.Phase == routingerr.PhaseSessionInit) {
		// Only the lifecycle's typed process/session startup wrapper supplies
		// this provenance; generic launch and preparation errors keep their
		// existing unknown-provider classification.
		startupError := cloneRoutingErrorWithCode(classified, routingerr.CodeAgentRuntime)
		startupError.FallbackAllowed = false
		startupError.AutoRetryable = false
		return startupError
	}
	return classified
}

func classifyManagedRuntimeStartupFailure(err error) *routingerr.Error {
	if err == nil {
		return nil
	}
	var structured *routingerr.ManagedRuntimeStartupError
	if errors.As(err, &structured) {
		if structured.Code != routingerr.CodeManagedRuntimeNpmResolution &&
			structured.Code != routingerr.CodeManagedRuntimeNpmPolicy &&
			structured.Code != routingerr.CodeManagedRuntimeStartup {
			return nil
		}
		return &routingerr.Error{
			Code:       structured.Code,
			Confidence: routingerr.ConfHigh,
			Phase:      routingerr.PhaseSessionInit,
			RawExcerpt: structured.Details,
		}
	}
	return nil
}

func isManagedRuntimeStartupFailureCode(code string) bool {
	return code == string(routingerr.CodeManagedRuntimeNpmResolution) ||
		code == string(routingerr.CodeManagedRuntimeNpmPolicy) ||
		code == string(routingerr.CodeManagedRuntimeStartup)
}

func managedRuntimeStartupFailureMessage(classified *routingerr.Error) string {
	if classified == nil || classified.Code != routingerr.CodeManagedRuntimeStartup {
		return "managed npm runtime failed to prepare"
	}
	if strings.Contains(classified.RawExcerpt, "reason=cleanup_failed") {
		return "managed runtime process could not be stopped"
	}
	return "managed runtime startup failed"
}

// actionMetaKey* are the shared keys of the frontend ActionMessage button
// descriptor (see apps/web .../messages/action-message.tsx). Defined as
// constants because the shape is built in more than one place in this package.
const (
	actionMetaKeyType    = "type"
	actionMetaKeyLabel   = "label"
	actionMetaKeyIcon    = "icon"
	actionMetaKeyTooltip = "tooltip"
	actionMetaKeyTestID  = "test_id"
)

const (
	recoveryFreshButtonTestID   = "recovery-fresh-button"
	recoveryRestartButtonTestID = "recovery-restart-button"
	recoveryResumeButtonTestID  = "recovery-resume-button"
)

// wsRecoveryAction builds a single session.recover button descriptor. Keeping
// the map keys in one place avoids drift between the buttons and keeps the
// metadata shape consistent.
func wsRecoveryAction(taskID, sessionID, recoverAction, label, icon, tooltip, testID string) map[string]interface{} {
	action := map[string]interface{}{
		actionMetaKeyType:   "ws_request",
		actionMetaKeyLabel:  label,
		actionMetaKeyIcon:   icon,
		actionMetaKeyTestID: testID,
		"params": map[string]interface{}{
			"method":  "session.recover",
			"payload": map[string]interface{}{"task_id": taskID, "session_id": sessionID, "action": recoverAction},
		},
	}
	if tooltip != "" {
		action[actionMetaKeyTooltip] = tooltip
	}
	return action
}

// buildRecoveryActions creates the generic actions array for agent error
// recovery. Ordinary failures list Resume first (cheapest recovery, keeps
// context) then Start fresh. For resume-corrupted failures the order flips:
// Start fresh becomes the primary action and Resume is kept but flagged as
// likely-to-fail, since the agent's persisted state is poisoned.
func buildRecoveryActions(taskID, sessionID string, hasResumeToken, isAuthError, resumeCorrupted bool) []map[string]interface{} {
	resumeTooltip := "Resuming keeps your previous messages and context."
	resumeTooltipKey := "sessionRecoveryResumeDescription"
	if resumeCorrupted {
		resumeTooltip = "Resuming will likely fail again because this session's saved state is corrupted. Start a fresh session instead."
		resumeTooltipKey = "sessionRecoveryCorruptedDescription"
	}
	resume := func() map[string]interface{} {
		action := wsRecoveryAction(taskID, sessionID, "resume",
			"Resume session", "refresh", resumeTooltip, recoveryResumeButtonTestID)
		action["tooltip_key"] = resumeTooltipKey
		return action
	}

	freshLabel, freshTestID := "Start fresh session", recoveryFreshButtonTestID
	if isAuthError {
		freshLabel, freshTestID = "Restart session", recoveryRestartButtonTestID
	}
	fresh := wsRecoveryAction(taskID, sessionID, "fresh_start", freshLabel, "player-play",
		"Starting fresh uses the same workspace without previous conversation context.", freshTestID)
	fresh["tooltip_key"] = "sessionRecoveryFreshDescription"

	actions := []map[string]interface{}{}
	if resumeCorrupted {
		// Fresh is primary; resume kept but de-emphasized below it.
		actions = append(actions, fresh)
		if hasResumeToken {
			actions = append(actions, resume())
		}
		return actions
	}
	if hasResumeToken {
		actions = append(actions, resume())
	}
	actions = append(actions, fresh)
	return actions
}

// handleAgentStopped handles agent stopped events (manual stop or cancellation)
func (s *Service) handleAgentStopped(ctx context.Context, data watcher.AgentEventData) {
	if data.SessionID == "" {
		s.handleAgentStoppedLocked(ctx, data)
		return
	}
	lock, release := s.acquireCancelInFlightGuard(data.SessionID)
	if !lock.TryLock() {
		go func() {
			defer release()
			lock.Lock()
			defer lock.Unlock()
			s.handleAgentStoppedLocked(context.WithoutCancel(ctx), data)
		}()
		return
	}
	defer release()
	defer lock.Unlock()
	s.handleAgentStoppedLocked(ctx, data)
}

// handleAgentStoppedLocked performs stopped-event reconciliation while the
// source session's cancel-in-flight guard is held. This ordering is shared
// with profile-switch parking so a natural stop cannot consume a park intent
// that was written for a later teardown.
func (s *Service) handleAgentStoppedLocked(ctx context.Context, data watcher.AgentEventData) {
	s.logger.Info("handling agent stopped",
		zap.String("task_id", data.TaskID),
		zap.String("session_id", data.SessionID),
		zap.String("agent_execution_id", data.AgentExecutionID))

	// Stopped executions never own a valid trailing stream completion. Mark the
	// exact lifecycle terminal before detaching activity so buffered frames
	// cannot recreate ownership after teardown.
	s.markExecutionFailed(data.SessionID, data.AgentExecutionID)
	// Reconcile before the rotated-execution guard: a late stop from an old
	// execution must retire only that execution's activity while preserving
	// ownership already claimed by its successor.
	s.retireExecutionActivityAndPublish(
		context.WithoutCancel(ctx), data.TaskID, data.SessionID, data.AgentExecutionID,
	)
	if data.AttemptID != "" && !s.resumeAttemptAllowsExecution(
		data.SessionID, data.AgentExecutionID, data.AttemptID,
	) {
		s.logger.Debug("ignoring agent.stopped from a stale resume attempt",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID),
			zap.String("attempt_id", data.AttemptID))
		return
	}
	if s.consumeParkedProfileSwitchStopIntent(ctx, data, nil) {
		s.logger.Debug("ignoring agent.stopped caused by parked workflow profile switch",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID))
		s.settleBackgroundWorkWithoutWaiting(ctx, data.SessionID, data.AgentExecutionID)
		return
	}

	// NOTE: we deliberately do NOT resetTransientRetry here — the transient
	// retry tears down the failed execution via StopExecution as part of its
	// own re-drive, which surfaces as an agent.stopped event; clearing the loop
	// on that self-inflicted stop would abort the retry. The loop is freed on
	// ready/completed (success), cancel, and exhaustion instead.

	// An explicit teardown owner already decided and persisted the session
	// state before stopping this exact execution. Treat the resulting stopped
	// event as an acknowledgement, not a new state decision. Recovery may have
	// advanced the row to STARTING before the predecessor's delayed stop event
	// arrives, while the replacement is not yet visible in the runtime store.
	if s.hasExecutionTeardownOwner(data.SessionID, data.AgentExecutionID) {
		s.logger.Info("ignoring agent.stopped for explicitly owned teardown",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID))
		// This is the end of the process that owned the session's workloads.
		// Settlement must never wait for the session lifecycle lock here: the
		// stop publisher can be the goroutine that already holds it.
		s.settleBackgroundWorkWithoutWaiting(context.WithoutCancel(ctx), data.SessionID, data.AgentExecutionID)
		if !s.executionTeardownPreservesActiveTurn(data.SessionID, data.AgentExecutionID) {
			s.completeTurnForSession(withCompletionEventTime(context.WithoutCancel(ctx), data.EventTime), data.SessionID)
		}
		return
	}

	// Drop stopped events that belong to a previous (rotated) execution. The
	// session might already be running a fresh resume cycle; flipping its state
	// to CANCELLED based on the corpse of the prior execution poisons the
	// recovery (the new cycle's session/load succeeds against a session that
	// looks terminal to the rest of the system). Mirrors the rotation guard in
	// handleAgentCompleted.
	if s.agentManager != nil && data.AgentExecutionID != "" && data.SessionID != "" {
		if liveExecID, _ := s.agentManager.GetExecutionIDForSession(ctx, data.SessionID); liveExecID != "" && liveExecID != data.AgentExecutionID {
			s.logger.Info("ignoring agent.stopped for non-active (rotated) execution",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("event_execution_id", data.AgentExecutionID),
				zap.String("live_execution_id", liveExecID))
			return
		}
	}
	s.retireInitialCreatePromptPassthroughForEvent(ctx, data)

	// Don't override WAITING_FOR_INPUT or IDLE — these are "stopped on
	// purpose" states the caller already set. WAITING_FOR_INPUT comes from
	// the recovery path so the user can choose to resume; IDLE comes from
	// the office fire-and-forget turn-complete handler which intentionally
	// stops the agent and parks the session for the next run. Either
	// way, the AgentStopped event here is a side-effect of that stop —
	// clobbering the state to CANCELLED would mark the row terminal and
	// break the next office run because EnsureSessionForAgent then creates a
	// fresh row instead of reusing the durable conversation.
	if session, err := s.repo.GetTaskSession(ctx, data.SessionID); err == nil {
		if session.State == models.TaskSessionStateFailed &&
			s.resumeAttemptOwnsUnacceptedStartupStop(data.SessionID, data.AgentExecutionID, data.AttemptID) {
			s.logger.Info("ignoring agent.stopped for failed unaccepted resume startup",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("agent_execution_id", data.AgentExecutionID),
				zap.String("attempt_id", data.AttemptID))
			return
		}
		if session.State == models.TaskSessionStateStarting &&
			s.activeResumeAttemptOwnsStartup(data.SessionID, data.AgentExecutionID, data.AttemptID) {
			s.logger.Info("deferring agent.stopped session projection to active resume startup",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("agent_execution_id", data.AgentExecutionID),
				zap.String("attempt_id", data.AttemptID))
			return
		}
		if session.State == models.TaskSessionStateCancelled {
			s.logger.Info("closing turn for explicitly cancelled session",
				zap.String("session_id", data.SessionID))
			s.completeTurnForSession(withCompletionEventTime(context.WithoutCancel(ctx), data.EventTime), data.SessionID)
			return
		}
		if session.State == models.TaskSessionStateWaitingForInput || session.State == models.TaskSessionStateIdle {
			s.logger.Info("skipping CANCELLED transition; session was stopped on purpose",
				zap.String("session_id", data.SessionID),
				zap.String("state", string(session.State)))
			return
		}
	}

	// Complete the current turn if there is one. Deliberate stops return above,
	// so an explicit user cancellation cannot re-arm the auto-fix watcher.
	s.reconcileCIAutoFixTurnBeforeCompletion(ctx, data.TaskID, data.SessionID, "")
	s.completeTurnForSession(withCompletionEventTime(ctx, data.EventTime), data.SessionID)

	// Update session state to cancelled (already done by executor, but ensure consistency)
	s.updateTaskSessionState(ctx, data.TaskID, data.SessionID, models.TaskSessionStateCancelled, "", false)

	// NOTE: We do NOT update task state here because:
	// 1. If this is from CompleteTask(), the task state will be set to COMPLETED by the caller
	// 2. If this is from StopTask(), the task state should be set to REVIEW by the caller
	// 3. Updating here would create a race condition with the caller's state update
	//
	// The task state management is the responsibility of the operation that triggered the stop,
	// not the event handler. This handler only manages session-level cleanup.
}

// cleanupAgentExecution tears down the task host after the agent reaches a
// terminal state unless an active LSP lease still owns that execution. This
// runs in a goroutine so it doesn't block the event handler.
func (s *Service) cleanupAgentExecution(executionID, taskID, sessionID string) {
	ctx := context.Background()
	if executionID != "" && s.cleanupAgentExecutionWithReason(ctx, executionID, taskID, sessionID, completedExecutionCleanupReason) {
		s.settleBackgroundWorkAfterTeardown(ctx, sessionID, executionID)
	}
}

func queuedPeerCorrection(message *messagequeue.QueuedMessage) bool {
	if message == nil || message.Metadata == nil {
		return false
	}
	senderTaskID, _ := message.Metadata["sender_task_id"].(string)
	return senderTaskID != ""
}
