package orchestrator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	durableDeliveryUnresolvedReason  = "unresolved_durable_work"
	durableDeliveryStorageNotDurable = "storage_not_durable"
)

type durableDeliveryCapabilityReader = agentruntime.DurableDeliveryCapabilityReader

type deliveryClaimUpdater func(context.Context, string, string, string) error

type agentDeliverySubmissionRuntime struct {
	expected     *models.AgentDeliverySubmission
	store        repository.AgentDeliveryRepository
	id           string
	sessionID    string
	completed    bool
	dispatchOnly bool
}

func (r *agentDeliverySubmissionRuntime) markInterrupted(
	ctx context.Context,
	outcome string,
) error {
	if r == nil || r.store == nil || r.id == "" || r.completed {
		return nil
	}
	_, err := r.store.TransitionAgentDeliverySubmission(
		ctx,
		r.id,
		models.DeliverySubmissionDispatching,
		models.DeliverySubmissionInterruptedUnknown,
		outcome,
		time.Now().UTC(),
	)
	return err
}

func (r *agentDeliverySubmissionRuntime) markCompleted(ctx context.Context) error {
	if r == nil || r.store == nil || r.id == "" || r.completed || r.dispatchOnly {
		return nil
	}
	changed, err := r.store.TransitionAgentDeliverySubmission(
		ctx,
		r.id,
		models.DeliverySubmissionDispatching,
		models.DeliverySubmissionCompleted,
		"completed",
		time.Now().UTC(),
	)
	if err != nil {
		return err
	}
	if !changed {
		// Terminal projection can settle the submission before the prompt RPC
		// returns. Preserve that outcome instead of creating a recovery block.
		stored, readErr := r.submissionMetadata(ctx)
		if readErr != nil {
			return fmt.Errorf("read delivery submission after completion race: %w", readErr)
		}
		if stored == nil || stored.SessionID != r.sessionID || !terminalDeliverySubmission(stored.State) {
			return fmt.Errorf("delivery submission %q was not dispatching", r.id)
		}
	}
	r.completed = true
	return nil
}

func (r *agentDeliverySubmissionRuntime) submissionMetadata(ctx context.Context) (*models.AgentDeliverySubmission, error) {
	if reader, ok := r.store.(interface {
		GetAgentDeliverySubmissionMetadata(context.Context, string) (*models.AgentDeliverySubmission, error)
	}); ok {
		return reader.GetAgentDeliverySubmissionMetadata(ctx, r.id)
	}
	return r.store.GetAgentDeliverySubmission(ctx, r.id)
}

type agentDeliveryPromptPayload struct {
	Text        string                 `json:"text"`
	Attachments []v1.MessageAttachment `json:"attachments,omitempty"`
	Steer       bool                   `json:"steer,omitempty"`
}

func marshalAgentDeliveryPromptPayload(
	prompt string,
	attachments []v1.MessageAttachment,
) ([]byte, error) {
	return json.Marshal(agentDeliveryPromptPayload{
		Text: prompt, Attachments: attachments,
	})
}

func normalizeDeliverySubmissionID(id string) string {
	if strings.HasPrefix(id, "prompt:") {
		return id
	}
	return "prompt:" + id
}

func (s *Service) deliveryRecoveryError(
	ctx context.Context,
	sessionID string,
	reason string,
	submissions ...*agentDeliverySubmissionRuntime,
) error {
	recoveryErr := &sessionRecoveryRequiredError{
		Block: &models.SessionRecoveryBlock{Reason: reason},
	}
	if len(submissions) > 0 && submissions[0] != nil {
		recoveryErr.Block.DeliverySubmissionID = submissions[0].id
		recoveryErr.Block.ConsumerReference = "agent_delivery"
	}
	if err := s.recordSessionRecoveryBlock(ctx, sessionID, "agent_delivery", recoveryErr); err != nil {
		return errors.Join(recoveryErr, fmt.Errorf("persist durable delivery recovery block: %w", err))
	}
	return recoveryErr
}

func (s *Service) deliveryCapabilityForExecution(
	ctx context.Context,
	executionID string,
) (agentruntime.DurableDeliveryDecision, bool) {
	reader, ok := s.agentManager.(durableDeliveryCapabilityReader)
	if !ok {
		return agentruntime.DurableDeliveryDecision{
			Mode:   agentruntime.DurableDeliveryLegacy,
			Reason: "legacy_peer",
		}, false
	}
	capability, advertised := reader.DurableDeliveryCapabilityForExecution(ctx, executionID)
	if !advertised {
		return agentruntime.DurableDeliveryDecision{
			Mode:   agentruntime.DurableDeliveryLegacy,
			Reason: "legacy_peer",
		}, false
	}
	peerVersion := capability.Version
	if journal.SupportsDeliveryVersion(peerVersion) && !capability.Durable && capability.Reason == durableDeliveryStorageNotDurable {
		// Supported peers without retained storage use legacy delivery;
		// unresolved work still blocks that negotiation.
		peerVersion = 0
	}
	return agentruntime.NegotiateDurableDelivery(
		journal.StorageCapability{
			Version: journal.CurrentProtocolVersion,
			Durable: true,
		},
		peerVersion,
		capability.Durable,
		capability.Unresolved,
	), true
}

func (s *Service) currentDeliveryGeneration(
	ctx context.Context,
	session *models.TaskSession,
	incarnationID string,
) (int64, error) {
	if continuity, ok := s.repo.(sessionContinuityStore); ok {
		current, err := continuity.GetCurrentHarnessSessionGeneration(
			ctx, session.ID, incarnationID,
		)
		switch {
		case err == nil && current != nil && current.Generation > 0:
			return current.Generation, nil
		case err == nil:
		case errors.Is(err, models.ErrTaskSessionNotFound), errors.Is(err, sql.ErrNoRows):
		default:
			return 0, fmt.Errorf("load current harness generation: %w", err)
		}
	}
	return 1, nil
}

func (s *Service) prepareAgentDeliverySubmission(
	ctx context.Context,
	session *models.TaskSession,
	executionID string,
	prompt string,
	attachments []v1.MessageAttachment,
	options promptTaskOptions,
) (*agentDeliverySubmissionRuntime, error) {
	sessionID := ""
	if session != nil {
		sessionID = session.ID
	}
	s.logger.Debug("preparing direct agent delivery submission",
		zap.String("session_id", sessionID), zap.String("execution_id", executionID),
		zap.String("submission_id", options.deliverySubmissionID))
	if session == nil {
		return nil, nil
	}

	if options.recoveryAction != sessionRecoveryActionContinueFromHistory {
		if err := s.checkUnknownPromptAdmission(ctx, session.ID); err != nil {
			return nil, err
		}
	}

	protocol, err := s.resolveDeliveryProtocol(
		ctx, session.ID, executionID, options.deliveryProtocol,
	)
	if err != nil {
		return nil, err
	}
	s.logger.Debug("resolved direct agent delivery protocol",
		zap.String("session_id", session.ID), zap.String("execution_id", executionID),
		zap.String("submission_id", options.deliverySubmissionID), zap.String("protocol", protocol))

	if protocol == messagequeue.DeliveryProtocolLegacy {
		if err := persistDeliveryClaim(
			ctx, options.deliveryClaimUpdater, protocol, options.deliverySubmissionID, "",
		); err != nil {
			return nil, err
		}
		return nil, nil
	}

	if options.deliverySubmissionID == "" {
		options.deliverySubmissionID = "internal:" + uuid.NewString()
	}
	payload, err := marshalAgentDeliveryPromptPayload(prompt, attachments)
	if err != nil {
		return nil, fmt.Errorf("marshal durable delivery payload: %w", err)
	}
	payloadHash := journal.SubmissionHash(payload)
	if options.deliveryPayloadHash != "" && options.deliveryPayloadHash != payloadHash {
		return nil, s.deliveryRecoveryError(ctx, session.ID, "delivery_payload_changed")
	}
	if err := persistDeliveryClaim(
		ctx, options.deliveryClaimUpdater, messagequeue.DeliveryProtocolV1,
		options.deliverySubmissionID, payloadHash,
	); err != nil {
		return nil, err
	}
	return s.prepareBackendDeliverySubmission(ctx, session, options, payload, payloadHash)
}

func (s *Service) resolveDeliveryProtocol(
	ctx context.Context,
	sessionID, executionID, requested string,
) (string, error) {
	protocol := requested
	if protocol == "" {
		protocol = messagequeue.DeliveryProtocolPending
	}
	switch protocol {
	case messagequeue.DeliveryProtocolLegacy:
		return protocol, nil
	case messagequeue.DeliveryProtocolV1:
		return s.validateV1DeliveryProtocol(ctx, sessionID, executionID)
	case messagequeue.DeliveryProtocolPending:
		return s.resolvePendingDeliveryProtocol(ctx, sessionID, executionID)
	default:
		return "", s.deliveryRecoveryError(ctx, sessionID, "unknown_delivery_protocol")
	}
}

func (s *Service) resolvePendingDeliveryProtocol(
	ctx context.Context,
	sessionID, executionID string,
) (string, error) {
	decision, _ := s.deliveryCapabilityForExecution(ctx, executionID)
	switch decision.Mode {
	case agentruntime.DurableDeliveryLegacy:
		return messagequeue.DeliveryProtocolLegacy, nil
	case agentruntime.DurableDeliveryV1:
		if decision.Reason == durableDeliveryUnresolvedReason {
			return s.reconcileUnresolvedDeliveryProtocol(ctx, sessionID, executionID)
		}
		return messagequeue.DeliveryProtocolV1, nil
	default:
		return "", s.deliveryRecoveryError(ctx, sessionID, decision.Reason)
	}
}

func (s *Service) validateV1DeliveryProtocol(
	ctx context.Context,
	sessionID, executionID string,
) (string, error) {
	decision, advertised := s.deliveryCapabilityForExecution(ctx, executionID)
	if !advertised || decision.Mode != agentruntime.DurableDeliveryV1 {
		reason := decision.Reason
		if reason == "" {
			reason = "incompatible_delivery_version"
		}
		return "", s.deliveryRecoveryError(ctx, sessionID, reason)
	}
	if decision.Reason == durableDeliveryUnresolvedReason {
		return s.reconcileUnresolvedDeliveryProtocol(ctx, sessionID, executionID)
	}
	return messagequeue.DeliveryProtocolV1, nil
}

func persistDeliveryClaim(
	ctx context.Context,
	updater deliveryClaimUpdater,
	protocol, submissionID, payloadHash string,
) error {
	if updater == nil {
		return nil
	}
	err := updater(ctx, protocol, submissionID, payloadHash)
	if err == nil {
		return nil
	}
	if errors.Is(err, messagequeue.ErrQueueDispatchClaimChanged) ||
		errors.Is(err, messagequeue.ErrSendNowClaimChanged) {
		return errQueuedDispatchSuperseded
	}
	return fmt.Errorf("persist %s delivery protocol: %w", protocol, err)
}

func (s *Service) prepareBackendDeliverySubmission(
	ctx context.Context,
	session *models.TaskSession,
	options promptTaskOptions,
	payload []byte,
	payloadHash string,
) (*agentDeliverySubmissionRuntime, error) {
	store, ok := s.repo.(repository.AgentDeliveryRepository)
	if !ok {
		return nil, s.deliveryRecoveryError(ctx, session.ID, "backend_delivery_storage_unavailable")
	}
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	generation, err := s.currentDeliveryGeneration(ctx, session, incarnationID)
	if err != nil {
		return nil, s.deliveryRecoveryError(ctx, session.ID, "harness_generation_unavailable")
	}
	if options.expectedDeliveryGeneration > 0 && generation != options.expectedDeliveryGeneration {
		return nil, s.deliveryRecoveryError(ctx, session.ID, "harness_generation_changed")
	}
	submissionID := normalizeDeliverySubmissionID(options.deliverySubmissionID)
	now := time.Now().UTC()
	submission := &models.AgentDeliverySubmission{
		ID:                submissionID,
		SessionID:         session.ID,
		IncarnationID:     incarnationID,
		HarnessGeneration: generation,
		OwnerGeneration:   generation,
		DispatchAttemptID: options.deliverySubmissionID,
		PayloadHash:       payloadHash,
		Payload:           payload,
		State:             models.DeliverySubmissionPrepared,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if reason := admitBackendDeliverySubmission(ctx, store, submission, now); reason != "" {
		return nil, s.deliveryRecoveryError(ctx, session.ID, reason)
	}
	s.logger.Debug("admitted canonical agent delivery submission",
		zap.String("session_id", session.ID), zap.String("submission_id", submissionID),
		zap.Int64("harness_generation", generation))
	return &agentDeliverySubmissionRuntime{
		store: store, id: submissionID, sessionID: session.ID, expected: submission,
		dispatchOnly: false,
	}, nil
}

func admitBackendDeliverySubmission(
	ctx context.Context,
	store repository.AgentDeliveryRepository,
	submission *models.AgentDeliverySubmission,
	now time.Time,
) string {
	if _, err := store.PrepareAgentDeliverySubmission(ctx, submission); err != nil {
		if errors.Is(err, repository.ErrAgentDeliverySubmissionConflict) {
			return "delivery_submission_conflict"
		}
		return "backend_delivery_admission_failed"
	}
	stored, err := store.GetAgentDeliverySubmission(ctx, submission.ID)
	if err != nil {
		return "backend_delivery_admission_unreadable"
	}
	switch stored.State {
	case models.DeliverySubmissionPrepared:
		changed, transitionErr := store.TransitionAgentDeliverySubmission(
			ctx, submission.ID, models.DeliverySubmissionPrepared,
			models.DeliverySubmissionAccepted, "accepted", now,
		)
		if transitionErr != nil || !changed {
			return "backend_delivery_acceptance_failed"
		}
		stored.State = models.DeliverySubmissionAccepted
	case models.DeliverySubmissionAccepted:
	case models.DeliverySubmissionDispatching,
		models.DeliverySubmissionInterruptedUnknown,
		models.DeliverySubmissionCompleted,
		models.DeliverySubmissionFailed,
		models.DeliverySubmissionCancelled:
		return "delivery_submission_requires_reconciliation"
	default:
		return "unknown_delivery_submission_state"
	}
	if stored.State != models.DeliverySubmissionAccepted {
		return ""
	}
	changed, transitionErr := store.TransitionAgentDeliverySubmission(
		ctx, submission.ID, models.DeliverySubmissionAccepted,
		models.DeliverySubmissionDispatching, "dispatching", now,
	)
	if transitionErr != nil || !changed {
		return "backend_delivery_dispatch_admission_failed"
	}
	return ""
}

// PromptTaskWithDeliverySubmissionID retains the accepted context and message
// identity through provider admission.
func (s *Service) PromptTaskWithDeliverySubmissionID(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	submissionID string,
	accepted ...DirectPromptStartOptions,
) (*PromptResult, error) {
	options := promptTaskOptions{
		deliverySubmissionID: submissionID,
		deliveryMessageID:    submissionID,
		userInitiatedPrompt:  true,
	}
	if len(accepted) > 0 {
		options.promptAlreadyComposed = true
		options.fallbackUsesEffectivePrompt = true
		options.promptReferenceContext = accepted[0].PromptReferenceContext
		options.promptReferencesPrepared = accepted[0].PromptReferencesPrepared
		options.entityReferences = append([]v1.EntityReference(nil), accepted[0].References...)
		options.initialTaskBriefDispatchOwner = accepted[0].InitialTaskBriefDispatchOwner
		options.resumeStopID = accepted[0].ResumeStopID
	}
	return s.promptTask(
		ctx, taskID, sessionID, prompt, model, planMode, attachments, dispatchOnly,
		launchOriginManual, options,
	)
}
