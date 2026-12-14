package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/journal"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
)

const (
	deliveryIdentityMismatchReason  = "delivery_identity_mismatch"
	retainedEvidenceAmbiguousReason = "retained_evidence_ambiguous"
	staleDeliveryRecoveryReason     = "stale_recovery"
)

type deliveryRecordEvidenceClient interface {
	InspectDeliveryRecordEvidence(context.Context, agentruntime.DeliveryRecordEvidenceRequest) (*agentruntime.DeliveryRecordEvidence, error)
	ReadDeliveryRecordSubmission(context.Context, agentruntime.DeliveryRecordSubmissionRequest) (*agentruntime.DeliveryRecordSubmission, error)
}

func selectDeliveryReconstructionBlock(
	blocks []*models.SessionRecoveryBlock,
) (*models.SessionRecoveryBlock, string) {
	var deliveryBlock *models.SessionRecoveryBlock
	var firstBlock *models.SessionRecoveryBlock
	for _, block := range blocks {
		if block == nil {
			continue
		}
		if firstBlock == nil {
			firstBlock = block
		}
		if block.ConsumerReference != agentDeliveryConsumer {
			continue
		}
		if deliveryBlock != nil {
			return nil, deliveryIdentityMismatchReason
		}
		deliveryBlock = block
	}
	if deliveryBlock != nil {
		return deliveryBlock, ""
	}
	if firstBlock != nil {
		return nil, "independent_recovery_block"
	}
	return nil, ""
}

func (s *Service) retryMissingCanonicalDeliverySubmission(ctx context.Context, session *models.TaskSession, incarnationID string, generation int64, block *models.SessionRecoveryBlock) (*SessionDeliveryRecoveryResponse, error) {
	blocked := func(reason string) (*SessionDeliveryRecoveryResponse, error) {
		return sessionDeliveryRecoveryResponse(session.TaskID, session.ID, SessionDeliveryRecoveryBlocked, reason, 0, nil), nil
	}
	if block == nil || block.ConsumerReference != agentDeliveryConsumer {
		return blocked("independent_recovery_block")
	}
	client, ok := s.agentManager.(deliveryRecordEvidenceClient)
	if !ok {
		return blocked("missing_canonical_submission")
	}
	store, ok := s.repo.(repository.AgentDeliveryReconstructionRepository)
	if !ok {
		return blocked(recoveryStateUnavailableReason)
	}
	selected, reason, err := s.readReconstructionSelection(ctx, client, session, incarnationID, generation, block)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return blocked(reason)
	}
	request, reason, err := s.prepareReconstructionRequest(ctx, session, incarnationID, generation, block, selected)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return blocked(reason)
	}
	reason, err = s.enrichReconstructionControlIdentity(ctx, client, selected.evidence, request)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return blocked(reason)
	}
	if err := s.verifyReconstructionRetiredHistory(ctx, session, request, selected.evidence); err != nil {
		return blocked(deliveryIdentityMismatchReason)
	}
	return s.commitDeliveryReconstruction(ctx, session, store, request)
}

func (s *Service) commitDeliveryReconstruction(ctx context.Context, session *models.TaskSession, store repository.AgentDeliveryReconstructionRepository, request *models.AgentDeliveryReconstructionRequest) (*SessionDeliveryRecoveryResponse, error) {
	blocked := func(reason string) (*SessionDeliveryRecoveryResponse, error) {
		return sessionDeliveryRecoveryResponse(session.TaskID, session.ID, SessionDeliveryRecoveryBlocked, reason, 0, nil), nil
	}
	result, err := store.ReconstructAgentDeliverySubmission(ctx, request)
	if err != nil {
		if errors.Is(err, repository.ErrAgentDeliveryReconstructionConflict) {
			return blocked(deliveryIdentityMismatchReason)
		}
		if errors.Is(err, repository.ErrAgentDeliveryReconstructionStale) {
			return blocked(staleDeliveryRecoveryReason)
		}
		return nil, err
	}
	s.publishAgentDeliveryRecoveryState(ctx, session.ID)
	if !incompleteReconstructedRecovery(result.Recovery) {
		return s.RetrySessionDelivery(ctx, session.TaskID, session.ID)
	}
	identity := &SessionDeliveryRecoveryIdentity{
		SubmissionID: result.Recovery.SubmissionID, StreamID: result.Recovery.StreamID,
		IncarnationID: result.Recovery.IncarnationID, HarnessGeneration: result.Recovery.HarnessGeneration,
		PromptGeneration: result.Recovery.PromptGeneration,
	}
	return sessionDeliveryRecoveryResponse(session.TaskID, session.ID, SessionDeliveryRecoveryBlocked,
		"recovery_identity_incomplete", result.Recovery.Revision, identity), nil
}

func (s *Service) validateReconstructionMessage(ctx context.Context, session *models.TaskSession, messageID string) (string, error) {
	messages, ok := s.repo.(repository.MessageRepository)
	if !ok {
		return recoveryStateUnavailableReason, nil
	}
	message, err := messages.GetMessage(ctx, messageID)
	if err != nil || message == nil {
		if errors.Is(err, sql.ErrNoRows) || message == nil {
			return deliveryIdentityMismatchReason, nil
		}
		return "", err
	}
	if message.ID != messageID || message.TaskID != session.TaskID || message.TaskSessionID != session.ID ||
		message.AuthorType != models.MessageAuthorUser {
		return deliveryIdentityMismatchReason, nil
	}
	return "", nil
}

func selectReconstructionEvidence(
	evidence *agentruntime.DeliveryRecordEvidence,
	session *models.TaskSession,
	incarnationID string,
	generation int64,
	block *models.SessionRecoveryBlock,
) (journal.SubmissionSummary, *journal.Stream, string) {
	if evidence == nil || evidence.Descriptor.SubmissionsTruncated {
		return journal.SubmissionSummary{}, nil, retainedEvidenceAmbiguousReason
	}
	descriptor := evidence.Descriptor
	var candidate journal.SubmissionSummary
	switch {
	case descriptor.SubmissionCount == 1 && len(descriptor.Submissions) == 1:
		candidate = descriptor.Submissions[0]
	case descriptor.SubmissionCount == 0 && len(descriptor.Submissions) == 0 && evidence.StoredSubmission != nil &&
		evidence.StoredSubmission.ID == block.DeliverySubmissionID:
		candidate = journalSubmissionSummary(*evidence.StoredSubmission)
	default:
		return journal.SubmissionSummary{}, nil, retainedEvidenceAmbiguousReason
	}
	if candidate.SessionID != session.ID || candidate.IncarnationID != incarnationID ||
		candidate.HarnessGeneration != uint64(generation) || candidate.StreamID == "" ||
		(block.DeliverySubmissionID != "" && block.DeliverySubmissionID != candidate.ID) ||
		(block.DeliveryStreamID != "" && block.DeliveryStreamID != candidate.StreamID) {
		return journal.SubmissionSummary{}, nil, deliveryIdentityMismatchReason
	}
	stream := reconstructionEvidenceStream(descriptor, candidate)
	if !reconstructionStreamMatches(stream, session.ID, incarnationID, generation, candidate.StreamID) {
		return journal.SubmissionSummary{}, nil, deliveryIdentityMismatchReason
	}
	return candidate, stream, ""
}

func reconstructionEvidenceStream(descriptor journal.RecoveryDescriptor, candidate journal.SubmissionSummary) *journal.Stream {
	stream := descriptor.Stream
	if stream == nil && descriptor.StreamID == candidate.StreamID {
		stream = &journal.Stream{SessionID: candidate.SessionID, IncarnationID: candidate.IncarnationID,
			HarnessGeneration: candidate.HarnessGeneration, StreamID: candidate.StreamID, FirstRetained: 1}
	}
	return stream
}

func reconstructionStreamMatches(stream *journal.Stream, sessionID, incarnationID string, generation int64, streamID string) bool {
	return stream != nil && stream.SessionID == sessionID && stream.IncarnationID == incarnationID &&
		stream.HarnessGeneration == uint64(generation) && stream.StreamID == streamID &&
		stream.Acknowledged <= stream.HighWater && stream.FirstRetained > 0
}

func retainedPromptMessageID(submissionID string) (string, bool) {
	if !strings.HasPrefix(submissionID, "prompt:") {
		return "", false
	}
	messageID := strings.TrimPrefix(submissionID, "prompt:")
	return messageID, messageID != ""
}

func journalSequenceInt64(sequence uint64) (int64, bool) {
	const maxInt64 = 1<<63 - 1
	if sequence > maxInt64 {
		return 0, false
	}
	return int64(sequence), true
}

func cloneBool(value *bool) *bool {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func deliveryRecordEvidenceReason(err error) string {
	switch {
	case errors.Is(err, agentruntime.ErrDeliveryRecordEvidenceTruncated),
		errors.Is(err, agentruntime.ErrDeliveryRecordEvidenceAmbiguous):
		return retainedEvidenceAmbiguousReason
	case errors.Is(err, agentruntime.ErrDeliveryRecordEvidenceConflict),
		errors.Is(err, agentruntime.ErrDeliveryOwnerMismatch):
		return deliveryIdentityMismatchReason
	case errors.Is(err, agentruntime.ErrDeliveryRecordEvidenceStale):
		return staleDeliveryRecoveryReason
	default:
		return recoveryUnavailableReason
	}
}

func (s *Service) verifyReconstructionRetiredHistory(ctx context.Context, session *models.TaskSession, request *models.AgentDeliveryReconstructionRequest, evidence *agentruntime.DeliveryRecordEvidence) error {
	lister, ok := s.repo.(nativeResumeDeliverySubmissionReader)
	if !ok {
		return errors.New("reconstruction submission inventory is unavailable")
	}
	rows, err := lister.ListAgentDeliverySubmissions(ctx, session.ID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.ID == request.Submission.ID || terminalDeliverySubmission(row.State) {
			continue
		}
		if row.State != models.DeliverySubmissionInterruptedUnknown {
			return errors.New("independent reconstruction work remains live")
		}
		if err := s.verifyRetiredRestartHistory(ctx, &silentRestoreInputs{session: session, recovery: request.Recovery}, row, evidence); err != nil {
			return err
		}
		request.VerifiedRetiredSubmissions = append(request.VerifiedRetiredSubmissions, *row)
	}
	return nil
}
