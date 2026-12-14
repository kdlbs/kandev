package orchestrator

import (
	"context"
	"database/sql"
	"errors"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/journal"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
)

type reconstructionSelection struct {
	evidence   *agentruntime.DeliveryRecordEvidence
	submission *journal.Submission
	stream     *journal.Stream
	messageID  string
	canonical  *models.AgentDeliverySubmission
}

func (s *Service) readReconstructionSelection(ctx context.Context, client deliveryRecordEvidenceClient, session *models.TaskSession, incarnationID string, generation int64, block *models.SessionRecoveryBlock) (*reconstructionSelection, string, error) {
	blocked := func(reason string) (*reconstructionSelection, string, error) { return nil, reason, nil }
	evidence, err := client.InspectDeliveryRecordEvidence(ctx, agentruntime.DeliveryRecordEvidenceRequest{
		TaskID: session.TaskID, SessionID: session.ID, IncarnationID: incarnationID,
		HarnessGeneration: uint64(generation), StoredSubmissionID: block.DeliverySubmissionID,
	})
	if err != nil {
		return blocked(deliveryRecordEvidenceReason(err))
	}
	candidate, stream, reason := selectReconstructionEvidence(evidence, session, incarnationID, generation, block)
	if reason != "" {
		return blocked(reason)
	}
	messageID, ok := retainedPromptMessageID(candidate.ID)
	if !ok {
		return blocked(deliveryIdentityMismatchReason)
	}
	canonical, reason, err := s.reconstructionMessageAuthority(ctx, session, candidate, messageID)
	if err != nil {
		return nil, "", err
	} else if reason != "" {
		return blocked(reason)
	}
	if selected, ok := reconstructionFromRetiredStoredSource(candidate, evidence, canonical); ok {
		return &reconstructionSelection{evidence: evidence, submission: selected, stream: stream, messageID: messageID, canonical: canonical}, "", nil
	}
	selected, err := client.ReadDeliveryRecordSubmission(ctx, agentruntime.DeliveryRecordSubmissionRequest{
		TaskID: session.TaskID, SessionID: session.ID, IncarnationID: incarnationID,
		HarnessGeneration: uint64(generation), Candidate: candidate,
	})
	if err != nil {
		return blocked(deliveryRecordEvidenceReason(err))
	}
	if selected == nil || journal.VerifyReconstructionSubmission(*selected, candidate) != nil {
		return blocked(deliveryIdentityMismatchReason)
	}
	return &reconstructionSelection{evidence: evidence, submission: selected, stream: stream, messageID: messageID, canonical: canonical}, "", nil
}

func reconstructionFromRetiredStoredSource(
	candidate journal.SubmissionSummary,
	evidence *agentruntime.DeliveryRecordEvidence,
	canonical *models.AgentDeliverySubmission,
) (*journal.Submission, bool) {
	if evidence == nil || evidence.StoredSubmission == nil || canonical == nil {
		return nil, false
	}
	stored := evidence.StoredSubmission
	if !stored.Retired || !journal.HasUnprovenOutcome(*stored) ||
		!journal.SubmissionSummariesEqual(candidate, journalSubmissionSummary(*stored)) ||
		canonical.ID != stored.ID || canonical.SessionID != stored.SessionID || canonical.IncarnationID != stored.IncarnationID ||
		canonical.HarnessGeneration != int64(stored.HarnessGeneration) || canonical.PayloadHash != stored.Hash {
		return nil, false
	}
	selected := *stored
	selected.Payload = append([]byte(nil), canonical.Payload...)
	return &selected, true
}

func journalSubmissionSummary(submission journal.Submission) journal.SubmissionSummary {
	return journal.SubmissionSummary{
		ID: submission.ID, SessionID: submission.SessionID, IncarnationID: submission.IncarnationID,
		HarnessGeneration: submission.HarnessGeneration, StreamID: submission.StreamID, Hash: submission.Hash,
		State: submission.State, TerminalEventRetained: submission.TerminalEventRetained,
		TerminalSequence: submission.TerminalSequence, CreatedAt: submission.CreatedAt, UpdatedAt: submission.UpdatedAt,
	}
}

func (s *Service) prepareReconstructionRequest(ctx context.Context, session *models.TaskSession, incarnationID string, generation int64, block *models.SessionRecoveryBlock, selection *reconstructionSelection) (*models.AgentDeliveryReconstructionRequest, string, error) {
	blocked := func(reason string) (*models.AgentDeliveryReconstructionRequest, string, error) {
		return nil, reason, nil
	}
	evidence, selected, stream, messageID := selection.evidence, selection.submission, selection.stream, selection.messageID
	continuity, ok := s.repo.(sessionContinuityStore)
	if !ok {
		return blocked(recoveryStateUnavailableReason)
	}
	current, err := continuity.GetCurrentHarnessSessionGeneration(ctx, session.ID, incarnationID)
	if err != nil || current == nil || current.Generation != generation || current.NativeSessionID == "" {
		return blocked(staleDeliveryRecoveryReason)
	}
	submissions, ok := s.repo.(repository.AgentDeliveryRepository)
	if !ok {
		return blocked(recoveryStateUnavailableReason)
	}
	cursor, err := submissions.GetAgentDeliveryCursor(ctx, stream.StreamID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, "", err
	}
	var expectedCursor *models.AgentDeliveryCursor
	if err == nil {
		expectedCursor = cursor
	}
	streamHighWater, okHigh := journalSequenceInt64(stream.HighWater)
	streamAcknowledged, okAcknowledged := journalSequenceInt64(stream.Acknowledged)
	streamFirstRetained, okFirst := journalSequenceInt64(stream.FirstRetained)
	if !okHigh || !okAcknowledged || !okFirst {
		return blocked(deliveryIdentityMismatchReason)
	}
	dispatchAttemptID := messageID
	if selection.canonical != nil {
		dispatchAttemptID = selection.canonical.DispatchAttemptID
	}
	payloadHash := selected.Hash
	state := models.DeliverySubmissionInterruptedUnknown
	request := &models.AgentDeliveryReconstructionRequest{
		ExistingSubmissionOnly: selection.canonical != nil,
		TaskID:                 session.TaskID, SessionID: session.ID, IncarnationID: incarnationID,
		HarnessGeneration: generation, ExpectedExecutionID: session.AgentExecutionID,
		ExpectedSessionState: session.State, ExpectedWorkspacePath: session.WorkspacePath,
		NativeSessionID: current.NativeSessionID, MessageID: messageID, ExpectedBlock: *block,
		SourceStreamHighWater: streamHighWater, SourceStreamAcknowledged: streamAcknowledged,
		SourceStreamFirstRetained: streamFirstRetained, ExpectedCursor: expectedCursor,
		Submission: models.AgentDeliverySubmission{
			ID: selected.ID, SessionID: selected.SessionID, IncarnationID: selected.IncarnationID,
			HarnessGeneration: int64(selected.HarnessGeneration), OwnerGeneration: int64(selected.HarnessGeneration),
			DispatchAttemptID: dispatchAttemptID, PayloadHash: payloadHash, Payload: append([]byte(nil), selected.Payload...),
			State: state, Outcome: "reconstructed_unknown", CreatedAt: selected.CreatedAt, UpdatedAt: selected.UpdatedAt,
		},
		Recovery: models.AgentDeliveryRecovery{
			Phase: models.AgentDeliveryRecoveryUncertain, SessionID: session.ID,
			SubmissionID: selected.ID, StreamID: selected.StreamID, IncarnationID: incarnationID,
			HarnessGeneration: generation,
			Reconstruction: &models.AgentDeliveryReconstructionProvenance{
				SourceSessionID: selected.SessionID, SourceIncarnationID: selected.IncarnationID,
				SourceHarnessGeneration: int64(selected.HarnessGeneration), SourceStreamID: selected.StreamID,
				PayloadHash: payloadHash, ObservedState: string(selected.State),
				SourceStreamHighWater: streamHighWater, SourceStreamAcknowledged: streamAcknowledged,
				SourceStreamFirstRetained: streamFirstRetained,
				ProcessTerminated:         cloneBool(evidence.ProcessTerminated),
			},
		},
	}
	if existing, present := models.LoadAgentDeliveryRecovery(session.Metadata); present {
		request.Recovery.Revision = existing.Revision
	}
	request.Recovery.HistoryGap = reconstructionHistoryGap(request, evidence)
	return request, "", nil
}

func reconstructionHistoryGap(request *models.AgentDeliveryReconstructionRequest, evidence *agentruntime.DeliveryRecordEvidence) *models.AgentDeliveryHistoryGap {
	if evidence.ProcessTerminated == nil || !*evidence.ProcessTerminated {
		return nil
	}
	var received, projected int64
	if cursor := request.ExpectedCursor; cursor != nil {
		received, projected = cursor.ReceivedSequence, cursor.ProjectedSequence
	}
	gap := models.AgentDeliveryHistoryGap{FirstSequence: received + 1, LastSequence: request.SourceStreamHighWater,
		ReceivedSequence: received, ProjectedSequence: projected}
	if !gap.MatchesPrunedStream(received, projected, request.SourceStreamHighWater, request.SourceStreamAcknowledged, request.SourceStreamFirstRetained) {
		return nil
	}
	request.Recovery.Message = "delivery_history_gap"
	return &gap
}
