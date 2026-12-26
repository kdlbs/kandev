package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const (
	// ExternalFollowUpDeliveryQueued admits a follow-up for the session's
	// normal FIFO delivery. An idle session may dispatch it immediately.
	ExternalFollowUpDeliveryQueued = "queued"
	// ExternalFollowUpDeliveryInterrupt admits a follow-up for the session's
	// normal FIFO delivery, then offers that exact entry to the replacement
	// dispatch path for the caller's observed turn.
	ExternalFollowUpDeliveryInterrupt = "interrupt"

	// ExternalFollowUpMetadataDeliveryMode and ExternalFollowUpMetadataClientMessageID
	// participate in the queue admission fingerprint, so changing either on a
	// retry conflicts instead of creating a second entry.
	ExternalFollowUpMetadataDeliveryMode    = "external_delivery_mode"
	ExternalFollowUpMetadataExpectedTurnID  = "external_expected_turn_id"
	ExternalFollowUpMetadataClientMessageID = "external_client_message_id"
)

// sendNowCapacityIntent keeps Send Now's explicit override for browser
// selections while an external dispatch claim stays inside the bounded
// message-turn capacity policy the rest of the user queue uses.
func sendNowCapacityIntent(claim *messagequeue.SendNowClaim) turnCapacityIntent {
	if claim != nil && claim.CapacityBounded {
		return turnCapacityBounded
	}
	return turnCapacityOverride
}

// ErrExternalFollowUpSessionState means a fresh follow-up named a session that
// cannot accept new user prompts. Replays are resolved before this check.
var ErrExternalFollowUpSessionState = errors.New("session cannot accept a new external follow-up")

// ExternalUserFollowUpRequest describes one already-authorized external user
// write. Identity is the exact task/session/incarnation tuple the caller
// observed; QueueID is the server-derived durable admission identity.
type ExternalUserFollowUpRequest struct {
	Identity        messagequeue.QueueSessionIdentity
	QueueID         string
	ClientMessageID string
	UserID          string
	Content         string
	DeliveryMode    string
	ExpectedTurnID  string
}

// ExternalUserFollowUpResult is the admission receipt returned to the MCP
// caller. DispatchRequested reports that the replacement or idle dispatch was
// handed to the Send Now worker; Deferred reports that the durable entry
// remains queued under the normal queue policy.
type ExternalUserFollowUpResult struct {
	QueueEntryID      string `json:"queue_entry_id"`
	Replayed          bool   `json:"replayed"`
	DispatchRequested bool   `json:"dispatch_requested"`
	Deferred          bool   `json:"deferred"`
}

// ExternalFollowUpStatus is the read-only receipt projection for status
// lookups. It never carries the accepted message content.
type ExternalFollowUpStatus struct {
	Found        bool   `json:"found"`
	QueueEntryID string `json:"queue_entry_id,omitempty"`
}

func (r ExternalUserFollowUpRequest) validate() error {
	if r.Identity.TaskID == "" || r.Identity.SessionID == "" || r.Identity.SessionIncarnationID == "" {
		return messagequeue.ErrSessionIdentityMismatch
	}
	if r.QueueID == "" || len(r.QueueID) > messagequeue.MaxQueueAdmissionIDLength {
		return errors.New("external queue admission id is invalid")
	}
	if r.ClientMessageID == "" {
		return errors.New("client_message_id is required")
	}
	if r.Content == "" {
		return errors.New("content is required")
	}
	switch r.DeliveryMode {
	case ExternalFollowUpDeliveryQueued:
		if r.ExpectedTurnID != "" {
			return errors.New("expected_turn_id applies only to interrupt delivery")
		}
	case ExternalFollowUpDeliveryInterrupt:
		if r.ExpectedTurnID == "" {
			return errors.New("expected_turn_id is required for interrupt delivery")
		}
	default:
		return fmt.Errorf("delivery_mode must be %q or %q", ExternalFollowUpDeliveryQueued, ExternalFollowUpDeliveryInterrupt)
	}
	return nil
}

// SendExternalUserFollowUp admits one external user message through the
// ordinary identified queue path. A first send to an idle promptable session
// with an empty queue is offered to the single-entry dispatch path; every
// other outcome leaves the durable entry to normal queue delivery.
func (s *Service) SendExternalUserFollowUp(
	ctx context.Context,
	req ExternalUserFollowUpRequest,
) (*ExternalUserFollowUpResult, error) {
	if err := req.validate(); err != nil {
		return nil, err
	}
	if err := s.authorizeSessionPrompt(ctx, req.Identity.SessionID); err != nil {
		return nil, err
	}
	session, err := s.loadExternalFollowUpSession(ctx, req.Identity)
	if err != nil {
		return nil, err
	}
	metadata := externalFollowUpMetadata(req)
	var stopID string
	if s.messageQueue != nil {
		var stopErr error
		stopID, stopErr = s.messageQueue.GetAutoRunStopID(ctx, req.Identity.SessionID)
		if stopErr != nil {
			s.logger.Warn("failed to read queue stop pause id for external follow-up",
				zap.String("session_id", req.Identity.SessionID),
				zap.Error(stopErr))
			stopID = ""
		}
	}
	if replay, done, err := s.replayExternalFollowUp(ctx, req, metadata); err != nil || done {
		return replay, err
	}
	if !externalFollowUpAcceptsFreshSend(session.State) {
		return nil, fmt.Errorf("%w: session is in %s state", ErrExternalFollowUpSessionState, session.State)
	}
	var admitted *messagequeue.QueuedMessage
	var replayed bool
	err = s.WithUserQueueAdmission(ctx, req.Identity.SessionID, func() (bool, error) {
		var admissionErr error
		admitted, replayed, admissionErr = s.messageQueue.QueueMessageWithMetadataForSessionWithClientQueueIDInStates(
			messagequeue.WithResumeStopID(ctx, stopID), req.Identity, req.QueueID, req.Content, "", req.UserID, false, nil, metadata, nil,
			externalFollowUpAllowedStates(),
		)
		return admitted != nil && !replayed, admissionErr
	})
	if err != nil {
		if errors.Is(err, messagequeue.ErrSessionStateNotAdmissible) {
			return nil, fmt.Errorf("%w: session ended during admission", ErrExternalFollowUpSessionState)
		}
		return nil, err
	}
	result := &ExternalUserFollowUpResult{QueueEntryID: admitted.ID, Replayed: replayed}
	if replayed {
		return result, nil
	}
	s.publishQueueStatusEventForIdentity(ctx, req.Identity)
	result.DispatchRequested, result.Deferred = s.offerExternalFollowUp(ctx, req, admitted)
	if !result.DispatchRequested {
		s.CheckQueueAdmissionReadiness(ctx, req.Identity)
	}
	return result, nil
}

// LookupExternalFollowUp reads the caller-scoped admission receipt without
// inspecting the live session, dispatch state, or message content.
func (s *Service) LookupExternalFollowUp(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queueID string,
) (*ExternalFollowUpStatus, error) {
	if s.messageQueue == nil {
		return nil, errors.New("message queue is not configured")
	}
	current, err := s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
	if err != nil {
		return nil, err
	}
	if current != identity {
		return nil, messagequeue.ErrSessionIdentityMismatch
	}
	receipt, err := s.messageQueue.LookupQueueAdmissionReceipt(ctx, identity, queueID)
	if err != nil {
		return nil, err
	}
	if receipt == nil {
		return &ExternalFollowUpStatus{Found: false}, nil
	}
	return &ExternalFollowUpStatus{Found: true, QueueEntryID: receipt.AcceptedQueueID}, nil
}

func (s *Service) loadExternalFollowUpSession(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
) (*models.TaskSession, error) {
	current, err := s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
	if err != nil {
		return nil, err
	}
	if current != identity {
		return nil, messagequeue.ErrSessionIdentityMismatch
	}
	session, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil {
		return nil, err
	}
	if session == nil || session.TaskID != identity.TaskID ||
		session.QueueIncarnationID != identity.SessionIncarnationID {
		return nil, messagequeue.ErrSessionIdentityMismatch
	}
	return session, nil
}

func externalFollowUpMetadata(req ExternalUserFollowUpRequest) map[string]interface{} {
	metadata := map[string]interface{}{
		ExternalFollowUpMetadataDeliveryMode: req.DeliveryMode,
	}
	if req.ExpectedTurnID != "" {
		metadata[ExternalFollowUpMetadataExpectedTurnID] = req.ExpectedTurnID
	}
	if req.DeliveryMode == ExternalFollowUpDeliveryInterrupt {
		// A unique client identity keeps an interrupt out of automatic
		// merging, so the replacement text is exactly what was accepted.
		metadata[ExternalFollowUpMetadataClientMessageID] = req.ClientMessageID
	}
	metadata[messagequeue.MetadataQueueAdmissionIDs] = []string{req.QueueID}
	return metadata
}

// replayExternalFollowUp resolves an exact retry before fresh-send session
// checks, so a retry still succeeds after the first send moved the session to
// RUNNING. A changed payload returns the repository conflict unchanged.
func (s *Service) replayExternalFollowUp(
	ctx context.Context,
	req ExternalUserFollowUpRequest,
	metadata map[string]interface{},
) (*ExternalUserFollowUpResult, bool, error) {
	admitted, replayed, err := s.messageQueue.LookupQueueAdmissionWithClientQueueID(
		ctx, req.Identity, req.QueueID, req.Content, "", req.UserID, false, nil, metadata,
	)
	if err != nil {
		return nil, false, err
	}
	if !replayed {
		return nil, false, nil
	}
	return &ExternalUserFollowUpResult{QueueEntryID: admitted.ID, Replayed: true}, true, nil
}

func externalFollowUpAllowedStates() []string {
	return []string{
		string(models.TaskSessionStateIdle),
		string(models.TaskSessionStateWaitingForInput),
		string(models.TaskSessionStateRunning),
		string(models.TaskSessionStateStarting),
	}
}

func sessionStateAllowed(state models.TaskSessionState, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if string(state) == candidate {
			return true
		}
	}
	return false
}

func externalFollowUpAcceptsFreshSend(state models.TaskSessionState) bool {
	switch state {
	case models.TaskSessionStateIdle,
		models.TaskSessionStateWaitingForInput,
		models.TaskSessionStateRunning,
		models.TaskSessionStateStarting:
		return true
	default:
		return false
	}
}

func (s *Service) offerExternalFollowUp(
	ctx context.Context,
	req ExternalUserFollowUpRequest,
	admitted *messagequeue.QueuedMessage,
) (bool, bool) {
	if admitted == nil {
		return false, true
	}
	if req.DeliveryMode == ExternalFollowUpDeliveryInterrupt {
		return s.offerExternalInterrupt(ctx, req, admitted)
	}
	return s.offerExternalIdleDispatch(ctx, req, admitted)
}

func (s *Service) offerExternalIdleDispatch(
	ctx context.Context,
	req ExternalUserFollowUpRequest,
	admitted *messagequeue.QueuedMessage,
) (bool, bool) {
	guard := newSendNowGuard(s, req.Identity.SessionID)
	defer guard.close()
	if s.externalIdleDispatchBlocked(ctx, req.Identity) {
		return false, true
	}
	entries, ok := s.externalFollowUpHead(ctx, req, admitted, false, true)
	if !ok {
		return false, true
	}
	dispatched, err := s.claimAndDispatchSendNowWithPolicy(
		ctx, &req.Identity, req.Identity.SessionID, QueueSendNowScopeEntry, entries,
		true, true, externalFollowUpAllowedStates(),
	)
	if err != nil || !dispatched {
		s.logExternalFollowUpDispatchDeferred(ctx, req, err)
		return false, true
	}
	return true, false
}

func (s *Service) externalIdleDispatchBlocked(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
) bool {
	if s.currentCancellation(identity.SessionID) != nil ||
		s.isQueuedDispatchAccepted(identity.SessionID) ||
		s.isQueuedDispatchInFlight(identity.SessionID) ||
		s.isSteerInFlight(identity.SessionID) ||
		s.pendingQueuedDispatch(identity.SessionID) != nil {
		return true
	}
	if s.isInitialTaskBriefDispatchPending(identity.SessionID) {
		return true
	}
	if err := s.externalReplacementBlocked(ctx, identity.SessionID); err != nil {
		return true
	}
	resolvedTaskID, resolvedIdentity, _, ready := s.prepareQueueDrainDispatchIdentity(
		ctx, identity.TaskID, identity.SessionID, &identity,
	)
	if !ready || resolvedTaskID != identity.TaskID || resolvedIdentity != identity {
		return true
	}
	return false
}

func (s *Service) offerExternalInterrupt(
	ctx context.Context,
	req ExternalUserFollowUpRequest,
	admitted *messagequeue.QueuedMessage,
) (bool, bool) {
	entries, ok := s.externalFollowUpHead(ctx, req, admitted, true, false)
	if !ok {
		return false, true
	}
	dispatched, err := s.SendQueuedNowForSessionWithExpectedTurn(
		ctx, req.Identity, entries[0], req.ExpectedTurnID,
	)
	if err != nil {
		s.logExternalFollowUpDispatchDeferred(ctx, req, err)
		return false, true
	}
	if !dispatched {
		return false, true
	}
	return true, false
}

// externalFollowUpHead returns the exact accepted entry only while it is the
// session queue's single visible head. For interrupts it also verifies the
// accepted content and media so a concurrent edit cannot change the
// replacement text.
func (s *Service) externalFollowUpHead(
	ctx context.Context,
	req ExternalUserFollowUpRequest,
	admitted *messagequeue.QueuedMessage,
	requireExactContent bool,
	requireIdle bool,
) ([]messagequeue.QueuedMessage, bool) {
	session, ok := s.externalFollowUpSessionEligible(ctx, req.Identity, requireIdle)
	if !ok {
		return nil, false
	}
	if requireIdle {
		if err := s.checkSessionPromptable(req.Identity.TaskID, req.Identity.SessionID, session.State); err != nil {
			return nil, false
		}
	}
	status, err := s.messageQueue.Snapshot(ctx, req.Identity)
	if err != nil || status == nil {
		return nil, false
	}
	return selectExternalFollowUpEntry(status.Entries, admitted, req.QueueID, requireExactContent, requireIdle)
}

func (s *Service) externalFollowUpSessionEligible(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	requireIdle bool,
) (*models.TaskSession, bool) {
	session, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil || session == nil || session.TaskID != identity.TaskID {
		return nil, false
	}
	if !externalFollowUpAcceptsFreshSend(session.State) {
		return nil, false
	}
	if err := s.checkSessionRecoveryBlock(ctx, identity.SessionID); err != nil {
		return nil, false
	}
	if s.sessionHasPendingClarification(ctx, identity.SessionID) {
		return nil, false
	}
	if requireIdle {
		turnID, turnErr := s.peekActiveTurnID(ctx, identity.SessionID)
		if turnErr != nil || turnID != "" {
			return nil, false
		}
	}
	return session, true
}

func selectExternalFollowUpEntry(
	entries []messagequeue.QueuedMessage,
	admitted *messagequeue.QueuedMessage,
	queueID string,
	requireExactContent bool,
	requireIdle bool,
) ([]messagequeue.QueuedMessage, bool) {
	if admitted == nil || len(entries) == 0 || admitted.ID != queueID {
		return nil, false
	}
	if requireIdle {
		// Immediate FIFO dispatch is only safe when the accepted entry is the
		// session's sole visible head.
		if len(entries) != 1 || entries[0].ID != admitted.ID {
			return nil, false
		}
		return entries, true
	}
	for _, entry := range entries {
		if entry.ID != admitted.ID {
			continue
		}
		if requireExactContent && !externalFollowUpEntryMatches(&entry, admitted) {
			return nil, false
		}
		return []messagequeue.QueuedMessage{entry}, true
	}
	return nil, false
}

func externalFollowUpEntryMatches(current, admitted *messagequeue.QueuedMessage) bool {
	if current == nil || admitted == nil {
		return false
	}
	return current.Content == admitted.Content &&
		current.Model == admitted.Model &&
		current.PlanMode == admitted.PlanMode &&
		reflect.DeepEqual(current.Attachments, admitted.Attachments) &&
		reflect.DeepEqual(current.Metadata, admitted.Metadata)
}

func (s *Service) logExternalFollowUpDispatchDeferred(
	ctx context.Context,
	req ExternalUserFollowUpRequest,
	err error,
) {
	if err == nil {
		err = errors.New("send-now claim was not available")
	}
	s.logger.Info("external follow-up admitted without immediate dispatch",
		zap.String("task_id", req.Identity.TaskID),
		zap.String("session_id", req.Identity.SessionID),
		zap.String("queue_id", req.QueueID),
		zap.Error(err))
}

// SendQueuedNowForSessionWithExpectedTurn is the external interrupt entry
// point. The accepted entry snapshot is carried through the cancellation guard
// and the Send Now claim, and the observed turn is fenced by the same exact
// prompt-activity identity used by explicit turn cancellation.
func (s *Service) SendQueuedNowForSessionWithExpectedTurn(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	expected messagequeue.QueuedMessage,
	expectedTurnID string,
) (bool, error) {
	if err := s.authorizeSessionPrompt(ctx, identity.SessionID); err != nil {
		return false, err
	}
	if err := validateSendNowInput(identity.SessionID, QueueSendNowScopeEntry, expected.ID); err != nil {
		return false, err
	}
	if s.messageQueue == nil {
		return false, errors.New("message queue is not configured")
	}
	if err := s.checkSessionRecoveryBlock(ctx, identity.SessionID); err != nil {
		return false, nil
	}
	turnBefore, err := s.captureSendNowTurn(ctx, identity.SessionID)
	if err != nil {
		return false, err
	}
	if err := s.verifyExternalInterruptTurn(turnBefore, expectedTurnID); err != nil {
		return false, nil
	}
	return s.cancelObservedTurnForReplacement(ctx, identity, expected, expectedTurnID,
		func(actionCtx context.Context) (bool, error) {
			return s.claimAndDispatchSendNowWithPolicy(
				actionCtx, &identity, identity.SessionID, QueueSendNowScopeEntry,
				[]messagequeue.QueuedMessage{expected}, true, true, externalFollowUpAllowedStates(),
			)
		},
	)
}

func (s *Service) cancelObservedTurnForReplacement(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	expected messagequeue.QueuedMessage,
	expectedTurnID string,
	action func(context.Context) (bool, error),
) (bool, error) {
	operation, owner, registered, accepted := s.claimCancellationWithActionExclusive(
		identity.SessionID, cancellationKindQueueSendNow,
		func(actionCtx context.Context, _ *cancelOperation) (bool, error) {
			return action(actionCtx)
		},
	)
	if !accepted {
		return false, nil
	}
	if owner {
		s.setCancellationExpectedTurn(identity.SessionID, operation, expectedTurnID)
		preflight := func(preflightCtx context.Context) error {
			matches, err := s.messageQueue.SendNowEntryMatches(preflightCtx, identity, expected)
			if err != nil {
				return err
			}
			if !matches {
				return messagequeue.ErrSendNowClaimChanged
			}
			if err := s.externalReplacementBlocked(preflightCtx, identity.SessionID); err != nil {
				return err
			}
			return s.checkExternalReplacementState(preflightCtx, identity)
		}
		go s.runTurnCancellation(ctx, identity.TaskID, identity.SessionID, operation, preflight)
	}
	if err := operation.wait(ctx); err != nil {
		if isExternalInterruptDeferral(err) {
			return false, nil
		}
		return false, err
	}
	if registered == nil {
		return false, nil
	}
	dispatched, err := registered.wait(ctx)
	if err != nil && isExternalInterruptDeferral(err) {
		return dispatched, nil
	}
	return dispatched, err
}

func isExternalInterruptDeferral(err error) bool {
	return errors.Is(err, ErrTurnNotActive) ||
		errors.Is(err, ErrSendNowTurnChanged) ||
		errors.Is(err, ErrSendNowConflict) ||
		errors.Is(err, ErrSessionNotPromptable) ||
		errors.Is(err, ErrExternalFollowUpSessionState) ||
		errors.Is(err, ErrSendNowEntryNotFound) ||
		errors.Is(err, ErrSendNowQueueChanged) ||
		errors.Is(err, ErrSendNowEditConflict) ||
		errors.Is(err, agentruntime.ErrPromptActivityNotOwned) ||
		errors.Is(err, messagequeue.ErrSendNowClaimChanged) ||
		errors.Is(err, messagequeue.ErrEditConflict) ||
		errors.Is(err, messagequeue.ErrSessionIdentityMismatch)
}

// externalReplacementBlocked keeps a live clarification or provider
// permission request in ownership of the turn. The accepted follow-up stays
// queued instead of cancelling the pending user input.
func (s *Service) externalReplacementBlocked(ctx context.Context, sessionID string) error {
	if s.sessionHasLiveClarification(ctx, sessionID) {
		return ErrSessionNotPromptable
	}
	if s.sessionHasLivePendingPermission(ctx, sessionID) {
		return ErrSessionNotPromptable
	}
	return nil
}

func (s *Service) checkExternalReplacementState(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
) error {
	session, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil {
		return err
	}
	if session == nil || session.TaskID != identity.TaskID ||
		session.QueueIncarnationID != identity.SessionIncarnationID {
		return messagequeue.ErrSessionIdentityMismatch
	}
	if !externalFollowUpAcceptsFreshSend(session.State) {
		return ErrExternalFollowUpSessionState
	}
	if err := s.checkSessionRecoveryBlock(ctx, identity.SessionID); err != nil {
		return err
	}
	return nil
}

func (s *Service) verifyExternalInterruptTurn(turnBefore, expectedTurnID string) error {
	// An interrupt replaces exactly the turn the caller observed. If that turn
	// ended first, or a successor now owns the session, the accepted entry
	// stays on the normal queue instead of jumping ahead of older entries.
	if turnBefore != expectedTurnID {
		return ErrSendNowTurnChanged
	}
	return nil
}
