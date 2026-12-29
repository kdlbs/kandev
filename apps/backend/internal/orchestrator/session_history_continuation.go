package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type historyContinuationStore interface {
	sessionContinuityStore
	harnessGenerationExecutionStore
	FindHistoryContinuationSnapshot(context.Context, *models.HarnessSessionGeneration) (*models.ContinuationSnapshot, error)
	GetRestoreAttempt(context.Context, string) (*models.RestoreAttempt, error)
	GetAgentDeliverySubmissionMetadata(context.Context, string) (*models.AgentDeliverySubmission, error)
	ResolveHistoryContinuationBlock(context.Context, *models.SessionRecoveryBlock, string, string, time.Time) (bool, error)
}

type historyContinuationDeliveryReader interface {
	ReadHistoryContinuationDelivery(context.Context, string, string, string, *models.HarnessSessionGeneration) (*journal.Submission, error)
}

func validateHistoryContinuationBlocks(blocks []*models.SessionRecoveryBlock) error {
	for _, block := range blocks {
		if !supportsHistoryContinuationReason(block.Reason) {
			return &sessionRecoveryRequiredError{Block: block}
		}
	}
	return nil
}

func (s *Service) recoverCommittedHistoryContinuation(
	ctx context.Context, session *models.TaskSession,
) (*LaunchSessionResponse, error) {
	store, ok := s.repo.(historyContinuationStore)
	if !ok {
		return nil, errors.New("history continuation checkpoint lookup is unavailable")
	}
	incarnation := continuationIncarnation(session)
	generation, err := store.GetCurrentHarnessSessionGeneration(ctx, session.ID, incarnation)
	if errors.Is(err, models.ErrTaskSessionNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if generation.CreationReason != historyContinuationOutcome && generation.Generation != 1 {
		return nil, nil
	}
	snapshot, err := store.FindHistoryContinuationSnapshot(ctx, generation)
	if err != nil {
		return nil, err
	}
	if snapshot == nil && generation.CreationReason != historyContinuationOutcome {
		return nil, nil
	}
	blocks, err := s.listHistoryContinuationBlocks(ctx, session.ID)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return nil, historyContinuationRefusal(blocks, errors.New("committed history continuation has no checkpoint"))
	}
	return s.recoverHistoryContinuationSnapshot(ctx, store, session, generation, snapshot, blocks)
}

func (s *Service) recoverHistoryContinuationSnapshot(
	ctx context.Context, store historyContinuationStore, session *models.TaskSession,
	generation *models.HarnessSessionGeneration, snapshot *models.ContinuationSnapshot,
	blocks []*models.SessionRecoveryBlock,
) (*LaunchSessionResponse, error) {
	attempt, err := store.GetRestoreAttempt(ctx, snapshot.AttemptID)
	if err != nil {
		return nil, historyContinuationRefusal(blocks, err)
	}
	checkpoint := &continuationCheckpoint{
		store: store, taskID: session.TaskID, sessionID: session.ID, incarnationID: generation.IncarnationID,
		attemptID: attempt.ID, snapshotID: snapshot.ID, submissionID: snapshot.SubmissionID,
		expectedGen: generation.PredecessorGeneration, workspace: session.WorkspacePath, nativeID: generation.NativeSessionID,
	}
	carried, err := s.carriedHistoryContinuationBlocks(ctx, store, generation, snapshot, blocks)
	if err != nil {
		return nil, err
	}
	if snapshot.Status == models.ContinuitySnapshotConsumed && len(blocks) > 0 && len(carried) == 0 {
		return nil, validateHistoryContinuationBlocks(blocks)
	}
	if !matchesHistoryContinuationSnapshot(session, generation, attempt, snapshot) {
		return nil, historyContinuationRefusal(blocks, errors.New("saved continuation identity changed"))
	}
	if snapshot.Status != models.ContinuitySnapshotConsumed || attempt.Outcome != historyContinuationOutcome || len(carried) != 0 {
		if err := s.finishCommittedHistoryContinuation(ctx, store, generation, snapshot, checkpoint, carried); err != nil {
			return nil, err
		}
	} else if err := s.finishSessionRecovery(context.WithoutCancel(ctx), session.ID); err != nil {
		return nil, err
	}
	if checkpoint.candidateExecutionID == "" {
		// Settlement is durable even if the replacement runtime has exited.
		checkpoint.candidateExecutionID, _ = s.agentManager.GetExecutionIDForSession(ctx, session.ID)
	}
	return &LaunchSessionResponse{
		Success: true, TaskID: session.TaskID, SessionID: session.ID, State: string(session.State),
		AgentExecutionID: checkpoint.candidateExecutionID, AgentProfileID: session.AgentProfileID,
	}, nil
}

func matchesHistoryContinuationSnapshot(
	session *models.TaskSession, generation *models.HarnessSessionGeneration,
	attempt *models.RestoreAttempt, snapshot *models.ContinuationSnapshot,
) bool {
	if session.WorkspacePath != attempt.TargetWorkspace {
		return false
	}
	return session.WorkspacePath == generation.CurrentWorkspace && generation.NativeSessionID != "" && snapshot.SubmissionID != "" &&
		(snapshot.Status == models.ContinuitySnapshotConsumed || journal.SubmissionHash([]byte(snapshot.Content)) == snapshot.ContentHash)
}

func (s *Service) carriedHistoryContinuationBlocks(
	ctx context.Context, store historyContinuationStore,
	generation *models.HarnessSessionGeneration, snapshot *models.ContinuationSnapshot,
	blocks []*models.SessionRecoveryBlock,
) ([]*models.SessionRecoveryBlock, error) {
	var carried []*models.SessionRecoveryBlock
	for _, block := range blocks {
		if !supportsHistoryContinuationReason(block.Reason) {
			return nil, &sessionRecoveryRequiredError{Block: block}
		}
		if block.DeliverySubmissionID == snapshot.SubmissionID {
			return nil, historyContinuationRefusal(blocks, errors.New("the history prompt has its own recovery block"))
		}
		if snapshot.Status == models.ContinuitySnapshotConsumed && snapshot.ResolvedAt != nil &&
			block.CreatedAt.After(*snapshot.ResolvedAt) && block.CreatedAt.After(generation.CommittedAt) {
			continue
		}
		if block.CreatedAt.After(generation.CommittedAt) || !authorizedHistoryContinuationBlock(snapshot, generation, block) {
			return nil, &sessionRecoveryRequiredError{Block: block}
		}
		if err := validateHistoryContinuationSource(ctx, store, generation.PredecessorGeneration, block); err != nil {
			return nil, err
		}
		carried = append(carried, block)
	}
	if snapshot.AuthorizedBlocks != nil && snapshot.Status != models.ContinuitySnapshotConsumed &&
		len(carried) != len(snapshot.AuthorizedBlocks) {
		return nil, historyContinuationRefusal(blocks, errors.New("an authorized recovery block is missing"))
	}
	return carried, nil
}

func validateHistoryContinuationSource(ctx context.Context, store historyContinuationStore, predecessor int64, block *models.SessionRecoveryBlock) error {
	if block.DeliverySubmissionID == "" {
		return nil
	}
	source, err := store.GetAgentDeliverySubmissionMetadata(ctx, block.DeliverySubmissionID)
	if err != nil {
		return &sessionRecoveryRequiredError{Block: block, internalCause: err}
	}
	if source.SessionID != block.SessionID || source.IncarnationID != block.IncarnationID || source.HarnessGeneration != predecessor {
		return &sessionRecoveryRequiredError{Block: block}
	}
	return nil
}

func authorizedHistoryContinuationBlock(snapshot *models.ContinuationSnapshot, generation *models.HarnessSessionGeneration, block *models.SessionRecoveryBlock) bool {
	if snapshot.AuthorizedBlocks == nil {
		return block.DeliverySubmissionID != "" && !block.CreatedAt.After(snapshot.CreatedAt)
	}
	for _, prior := range snapshot.AuthorizedBlocks {
		if prior == nil || prior.ExpectedGeneration != generation.PredecessorGeneration {
			continue
		}
		expected := *prior
		expected.ExpectedGeneration = generation.Generation
		if sameHistoryContinuationBlock(&expected, block) {
			return true
		}
	}
	return false
}

func (s *Service) finishCommittedHistoryContinuation(
	ctx context.Context, store historyContinuationStore, generation *models.HarnessSessionGeneration,
	snapshot *models.ContinuationSnapshot, checkpoint *continuationCheckpoint, blocks []*models.SessionRecoveryBlock,
) error {
	if snapshot.Status == models.ContinuitySnapshotConsumed {
		return s.completeHistoryContinuation(ctx, checkpoint, blocks)
	}
	if (len(blocks) == 0 && snapshot.AuthorizedBlocks == nil) ||
		(snapshot.Status != models.ContinuitySnapshotPrepared && snapshot.Status != models.ContinuitySnapshotUncertain) {
		return historyContinuationRefusal(blocks, errors.New("no carried recovery incident matches the saved attempt"))
	}
	if err := s.bindSavedContinuationExecution(ctx, checkpoint); err != nil {
		return historyContinuationRefusal(blocks, err)
	}
	row, err := store.GetAgentDeliverySubmissionMetadata(ctx, snapshot.SubmissionID)
	if err != nil && !errors.Is(err, repoerrors.ErrAgentDeliverySubmissionNotFound) {
		return historyContinuationRefusal(blocks, err)
	}
	reader, ok := s.agentManager.(historyContinuationDeliveryReader)
	if !ok {
		return historyContinuationRefusal(blocks, errors.New("saved continuation delivery evidence is unavailable"))
	}
	peer, err := reader.ReadHistoryContinuationDelivery(ctx, checkpoint.candidateExecutionID, checkpoint.nativeID, snapshot.SubmissionID, generation)
	if err != nil {
		return historyContinuationRefusal(blocks, err)
	}
	if historyContinuationDeliveryProven(checkpoint, row, peer) {
		return s.completeHistoryContinuation(ctx, checkpoint, blocks)
	}
	if row != nil || peer != nil {
		return historyContinuationRefusal(blocks, errors.New("history prompt delivery remains uncertain"))
	}
	return s.dispatchHistoryContinuation(ctx, checkpoint, snapshot.Content, blocks)
}

func (s *Service) bindSavedContinuationExecution(ctx context.Context, checkpoint *continuationCheckpoint) error {
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, checkpoint.sessionID)
	if err != nil {
		return fmt.Errorf("load saved continuation runtime: %w", err)
	}
	if running == nil || running.TaskID != checkpoint.taskID || running.AgentExecutionID == "" {
		return errors.New("saved continuation runtime is unavailable")
	}
	checkpoint.candidateExecutionID = running.AgentExecutionID
	return nil
}

func historyContinuationDeliveryProven(
	checkpoint *continuationCheckpoint, row *models.AgentDeliverySubmission, peer *journal.Submission,
) bool {
	if !matchesHistoryContinuationDelivery(checkpoint, row, peer) {
		return false
	}
	return peer.State == journal.SubmissionAccepted ||
		(peer.TerminalSequence > 0 && terminalDeliverySubmission(models.DeliverySubmissionState(peer.State)))
}

func matchesHistoryContinuationDelivery(
	checkpoint *continuationCheckpoint, row *models.AgentDeliverySubmission, peer *journal.Submission,
) bool {
	return row != nil && peer != nil && row.ID == checkpoint.submissionID && row.SessionID == checkpoint.sessionID &&
		row.IncarnationID == checkpoint.incarnationID && row.HarnessGeneration == checkpoint.expectedGen+1 &&
		peer.ID == row.ID && peer.SessionID == row.SessionID && peer.IncarnationID == row.IncarnationID &&
		peer.HarnessGeneration == uint64(row.HarnessGeneration) && peer.Hash == row.PayloadHash &&
		!peer.Retired && peer.StreamID != ""
}

func (s *Service) dispatchHistoryContinuation(
	ctx context.Context, checkpoint *continuationCheckpoint, prompt string, blocks []*models.SessionRecoveryBlock,
	origin ...launchOrigin,
) error {
	ctx = context.WithoutCancel(ctx)
	var accepted atomic.Bool
	launchOriginValue := launchOriginManual
	if len(origin) > 0 && origin[0] != "" {
		launchOriginValue = origin[0]
	}
	options := promptTaskOptions{
		recoveryAction: sessionRecoveryActionContinueFromHistory, preservePromptContext: true, internalContinuation: true,
		deliverySubmissionID: checkpoint.submissionID, expectedDeliveryGeneration: checkpoint.expectedGen + 1,
		requiredLiveExecutionID: checkpoint.candidateExecutionID, disableDispatchRetry: true, requireNonterminalSession: true,
		afterDispatch: func() error {
			accepted.Store(true)
			return nil
		},
		beforeProviderAdmission: func() error { return s.validateHistoryContinuationAdmission(ctx, checkpoint, blocks) },
	}
	if len(blocks) > 0 {
		options.deliveryProtocol = messagequeue.DeliveryProtocolV1
	}
	_, err := s.promptTask(ctx, checkpoint.taskID, checkpoint.sessionID, prompt, "", false, nil, true, launchOriginValue, options)
	if err == nil && !accepted.Load() {
		err = historyContinuationRefusal(blocks, errors.New("history prompt was not acknowledged"))
	}
	if err != nil {
		return errors.Join(err, s.finishContinuationCheckpoint(ctx, checkpoint, models.ContinuitySnapshotUncertain))
	}
	return s.completeHistoryContinuation(ctx, checkpoint, blocks)
}

func (s *Service) validateHistoryContinuationAdmission(
	ctx context.Context, checkpoint *continuationCheckpoint, expected []*models.SessionRecoveryBlock,
) error {
	session, err := s.repo.GetTaskSession(ctx, checkpoint.sessionID)
	if err != nil {
		return err
	}
	if session == nil || session.TaskID != checkpoint.taskID || continuationIncarnation(session) != checkpoint.incarnationID ||
		session.WorkspacePath != checkpoint.workspace || s.currentACPSessionID(session.ID) != checkpoint.nativeID {
		return historyContinuationRefusal(expected, errors.New("history continuation owner changed"))
	}
	current, err := checkpoint.store.GetCurrentHarnessSessionGeneration(ctx, session.ID, checkpoint.incarnationID)
	if err != nil {
		return err
	}
	if !checkpoint.matchesGeneration(current) {
		return historyContinuationRefusal(expected, errors.New("history continuation generation changed"))
	}
	blocks, err := s.listHistoryContinuationBlocks(ctx, session.ID)
	if err != nil {
		return err
	}
	for _, block := range blocks {
		if !matchesHistoryContinuationBlock(block, expected) {
			return &sessionRecoveryRequiredError{Block: block}
		}
	}
	if len(blocks) != len(expected) {
		return historyContinuationRefusal(expected, errors.New("history continuation recovery block changed"))
	}
	return nil
}

func (c *continuationCheckpoint) matchesGeneration(current *models.HarnessSessionGeneration) bool {
	return current != nil && current.Generation == c.expectedGen+1 && current.NativeSessionID == c.nativeID &&
		current.CurrentWorkspace == c.workspace &&
		(current.HistoryContinuationSnapshotID == "" || current.HistoryContinuationSnapshotID == c.snapshotID)
}

func matchesHistoryContinuationBlock(block *models.SessionRecoveryBlock, expected []*models.SessionRecoveryBlock) bool {
	for _, prior := range expected {
		if sameHistoryContinuationBlock(prior, block) {
			return true
		}
	}
	return false
}

func sameHistoryContinuationBlock(prior, block *models.SessionRecoveryBlock) bool {
	return sameSessionRecoveryBlockIncident(prior, block) && prior.CreatedAt.Equal(block.CreatedAt) &&
		prior.ConsumerReference == block.ConsumerReference && prior.DeliverySubmissionID == block.DeliverySubmissionID &&
		prior.DeliveryStreamID == block.DeliveryStreamID && prior.DeliverySequence == block.DeliverySequence &&
		prior.DeliveryTurnID == block.DeliveryTurnID && prior.DeliveryOutcome == block.DeliveryOutcome
}

func (s *Service) completeHistoryContinuation(
	ctx context.Context, checkpoint *continuationCheckpoint, blocks []*models.SessionRecoveryBlock,
) error {
	ctx = context.WithoutCancel(ctx)
	if err := s.finishContinuationCheckpoint(ctx, checkpoint, models.ContinuitySnapshotConsumed); err != nil {
		return err
	}
	for _, block := range blocks {
		resolved, err := checkpoint.store.ResolveHistoryContinuationBlock(ctx, block, checkpoint.nativeID, checkpoint.snapshotID, time.Now().UTC())
		if err != nil || !resolved {
			return historyContinuationRefusal(blocks, errors.Join(err, incompleteSessionRecoveryResolution()))
		}
	}
	return s.finishSessionRecovery(ctx, checkpoint.sessionID)
}

func continuationIncarnation(session *models.TaskSession) string {
	if session.QueueIncarnationID != "" {
		return session.QueueIncarnationID
	}
	return session.ID
}

func historyContinuationRefusal(blocks []*models.SessionRecoveryBlock, cause error) error {
	if len(blocks) > 0 {
		return &sessionRecoveryRequiredError{Block: blocks[0], internalCause: cause}
	}
	return fmt.Errorf("%w: %v", ErrSessionRecoveryRequired, cause)
}
