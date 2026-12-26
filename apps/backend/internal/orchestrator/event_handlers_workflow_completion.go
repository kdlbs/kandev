package orchestrator

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
)

type workflowCompletionRecoveryStore interface {
	ListDueWorkflowCompletionIntents(context.Context, time.Time, int) ([]*models.WorkflowCompletionEvaluation, error)
	GetWorkflowCompletionOperationForVersion(context.Context, string, int64) (string, error)
}

const workflowCompletionRecoveryInterval = 5 * time.Second

func (s *Service) subscribeWorkflowCompletionEvents() {
	if s.eventBus == nil {
		return
	}
	if _, err := s.eventBus.Subscribe(events.WorkflowCompletionRetryRequested, s.handleWorkflowCompletionRetryRequested); err != nil {
		s.logger.Error("failed to subscribe to workflow completion retry requests", zap.Error(err))
	}
	s.subscribeWorkflowVerificationEvents()
}

func (s *Service) handleWorkflowCompletionRetryRequested(ctx context.Context, event *bus.Event) error {
	if event == nil {
		return nil
	}
	data, ok := event.Data.(map[string]string)
	if !ok || data["task_id"] == "" {
		return nil
	}
	taskID := data["task_id"]
	operationID := data["operation_id"]
	if s.workflowCompletionStateStore == nil {
		return nil
	}
	state, err := s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, taskID)
	if err != nil {
		return err
	}
	if state == nil || state.State != models.WorkflowCompletionStateReserved || operationID == "" {
		return nil
	}
	if !s.workflowCompletionRetryRequestMatches(ctx, taskID, state, operationID) {
		return nil
	}
	go s.runWorkflowCompletionRetryIntent(context.WithoutCancel(ctx), taskID, state, operationID)
	return nil
}

func (s *Service) runWorkflowCompletionRetry(ctx context.Context, taskID string, requested *models.WorkflowCompletionEvaluation) {
	operationID := ""
	if requested != nil && requested.State == models.WorkflowCompletionStateReserved {
		if store, ok := s.workflowCompletionRecoveryStore(); ok {
			operationID, _ = store.GetWorkflowCompletionOperationForVersion(ctx, taskID, requested.Version)
		}
	}
	s.runWorkflowCompletionRetryIntent(ctx, taskID, requested, operationID)
}

func (s *Service) runWorkflowCompletionRetryIntent(
	ctx context.Context,
	taskID string,
	requested *models.WorkflowCompletionEvaluation,
	operationID string,
) {
	if !s.workflowCompletionRetryRequestMatches(ctx, taskID, requested, operationID) {
		return
	}
	session, current := s.currentWorkflowCompletionRetrySession(ctx, taskID, requested)
	if !current {
		return
	}
	ctx = withWorkflowCompletionRetryIntent(ctx, workflowCompletionRetryIntent{
		operationID: operationID, state: requested.State, version: requested.Version,
		correctionSequence: requested.CorrectionSequence,
	})
	if requested.OwnerTurnID != "" {
		ctx = models.WithWorkflowCompletionTurnID(ctx, taskID, session.ID, requested.OwnerTurnID)
	}
	cause := turnCompletionCauseAgentTurn
	if requested.Cause == string(turnCompletionCauseUserCancellation) {
		cause = turnCompletionCauseUserCancellation
	}
	if !s.processOnTurnCompleteViaEngineWithCause(ctx, taskID, session, cause) {
		s.deferUnchangedWorkflowCompletionIntent(ctx, taskID, requested)
		s.logger.Info("workflow completion retry remains pending", zap.String("task_id", taskID))
	}
}

func (s *Service) deferUnchangedWorkflowCompletionIntent(
	ctx context.Context,
	taskID string,
	requested *models.WorkflowCompletionEvaluation,
) {
	if requested == nil || requested.State != models.WorkflowCompletionStateBlocked ||
		s.workflowCompletionStateStore == nil {
		return
	}
	current, err := s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, taskID)
	if err != nil || current == nil || current.State != models.WorkflowCompletionStateBlocked ||
		current.Version != requested.Version || current.RetryAt.After(time.Now().UTC()) {
		return
	}
	current.RetryAt = workflowCompletionNextRetryAt(time.Now().UTC(), current.Evaluations, taskID, current.Version)
	if _, saved, saveErr := s.workflowCompletionStateStore.SaveWorkflowCompletionEvaluation(ctx, current, current.Version); saveErr == nil && saved {
		s.publishWorkflowCompletionChanged(ctx, taskID)
	}
}

func (s *Service) workflowCompletionRetryRequestMatches(
	ctx context.Context,
	taskID string,
	requested *models.WorkflowCompletionEvaluation,
	operationID string,
) bool {
	if requested == nil || taskID == "" || s.workflowCompletionStateStore == nil {
		return false
	}
	if requested.State != models.WorkflowCompletionStateReserved &&
		requested.State != models.WorkflowCompletionStateBlocked &&
		requested.State != models.WorkflowCompletionStateReady {
		return false
	}
	current, err := s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, taskID)
	if err != nil || current == nil {
		return false
	}
	if !workflowCompletionRetryStateMatches(taskID, current, requested) {
		return false
	}
	if requested.State != models.WorkflowCompletionStateReserved {
		return true
	}
	return s.workflowCompletionRetryOperationMatches(ctx, taskID, current.Version, operationID)
}

func workflowCompletionRetryStateMatches(
	taskID string,
	current, requested *models.WorkflowCompletionEvaluation,
) bool {
	return current.TaskID == taskID && current.WorkflowID == requested.WorkflowID &&
		current.StepID == requested.StepID && current.EntryID == requested.EntryID &&
		current.OwnerEpoch == requested.OwnerEpoch && current.OwnerSessionID == requested.OwnerSessionID &&
		current.OwnerTurnID == requested.OwnerTurnID && current.Cause == requested.Cause &&
		current.PolicyUpdatedAt.Equal(requested.PolicyUpdatedAt) &&
		current.CorrectionSequence == requested.CorrectionSequence &&
		current.Version == requested.Version && current.State == requested.State
}

func (s *Service) workflowCompletionRetryOperationMatches(
	ctx context.Context,
	taskID string,
	version int64,
	operationID string,
) bool {
	if operationID == "" {
		return false
	}
	store, ok := s.workflowCompletionRecoveryStore()
	if !ok {
		return false
	}
	storedOperation, err := store.GetWorkflowCompletionOperationForVersion(ctx, taskID, version)
	return err == nil && storedOperation == operationID
}

func (s *Service) workflowCompletionRecoveryStore() (workflowCompletionRecoveryStore, bool) {
	if s.workflowCompletionStateStore == nil {
		return nil, false
	}
	store, ok := s.workflowCompletionStateStore.(workflowCompletionRecoveryStore)
	return store, ok && store != nil
}

func (s *Service) startWorkflowCompletionRecovery(ctx context.Context) {
	if _, ok := s.workflowCompletionRecoveryStore(); !ok || ctx == nil || ctx.Err() != nil {
		return
	}
	recoveryCtx, cancel := context.WithCancel(ctx)
	s.workflowCompletionRecoveryMu.Lock()
	if s.workflowCompletionRecoveryCancel != nil {
		s.workflowCompletionRecoveryMu.Unlock()
		cancel()
		return
	}
	s.workflowCompletionRecoveryCancel = cancel
	s.workflowCompletionRecoveryWorkers.Add(1)
	s.workflowCompletionRecoveryMu.Unlock()
	go func() {
		defer s.workflowCompletionRecoveryWorkers.Done()
		ticker := time.NewTicker(workflowCompletionRecoveryInterval)
		defer ticker.Stop()
		s.runWorkflowCompletionRecovery(recoveryCtx)
		for {
			select {
			case <-recoveryCtx.Done():
				return
			case <-ticker.C:
				s.runWorkflowCompletionRecovery(recoveryCtx)
			}
		}
	}()
}

func (s *Service) stopWorkflowCompletionRecovery() {
	s.workflowCompletionRecoveryMu.Lock()
	cancel := s.workflowCompletionRecoveryCancel
	s.workflowCompletionRecoveryCancel = nil
	s.workflowCompletionRecoveryMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.workflowCompletionRecoveryWorkers.Wait()
}

func (s *Service) runWorkflowCompletionRecovery(ctx context.Context) {
	if ctx == nil || ctx.Err() != nil {
		return
	}
	store, ok := s.workflowCompletionRecoveryStore()
	if !ok {
		return
	}
	intents, err := store.ListDueWorkflowCompletionIntents(ctx, time.Now().UTC(), 128)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to list due workflow completion intents", zap.Error(err))
		}
		return
	}
	for _, intent := range intents {
		if ctx.Err() != nil {
			return
		}
		s.recoverWorkflowCompletionIntent(ctx, store, intent)
	}
}

func (s *Service) recoverWorkflowCompletionIntent(
	ctx context.Context,
	store workflowCompletionRecoveryStore,
	intent *models.WorkflowCompletionEvaluation,
) {
	if intent == nil {
		return
	}
	if intent.State == models.WorkflowCompletionStateChecking ||
		intent.State == models.WorkflowCompletionStateReady {
		recovered, ok := s.recoverExpiredWorkflowCompletionIntent(ctx, intent)
		if !ok {
			return
		}
		intent = recovered
	}
	operationID := ""
	if intent.State == models.WorkflowCompletionStateReserved {
		storedOperation, err := store.GetWorkflowCompletionOperationForVersion(ctx, intent.TaskID, intent.Version)
		if err != nil || storedOperation == "" {
			return
		}
		operationID = storedOperation
	} else if intent.State != models.WorkflowCompletionStateBlocked &&
		intent.State != models.WorkflowCompletionStateReady {
		return
	}
	s.runWorkflowCompletionRetryIntent(ctx, intent.TaskID, intent, operationID)
}

// recoverExpiredWorkflowCompletionIntent advances an interrupted checking or
// ready intent under CAS so a delayed provider result or proof using the old
// version cannot be applied after recovery.
func (s *Service) recoverExpiredWorkflowCompletionIntent(
	ctx context.Context,
	intent *models.WorkflowCompletionEvaluation,
) (*models.WorkflowCompletionEvaluation, bool) {
	if intent == nil ||
		(intent.State != models.WorkflowCompletionStateChecking && intent.State != models.WorkflowCompletionStateReady) ||
		s.workflowCompletionStateStore == nil {
		return nil, false
	}
	now := time.Now().UTC()
	current, err := s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, intent.TaskID)
	if err != nil || current == nil || current.Version != intent.Version ||
		current.State != intent.State || current.EntryID != intent.EntryID ||
		!models.WorkflowCompletionLeaseExpired(current, now) {
		return nil, false
	}
	current.State = models.WorkflowCompletionStateBlocked
	current.Reason = "provider_read_failed"
	current.Expected = "fresh authorized provider evidence"
	if intent.State == models.WorkflowCompletionStateReady {
		current.Observed = "the workflow movement was interrupted after verification"
	} else {
		current.Observed = "the previous verification attempt was interrupted before its result"
	}
	current.Action = string(RouteActionRetry)
	current.ProofID = ""
	current.RetryAt = now
	current.Deadline = time.Time{}
	saved, applied, err := s.workflowCompletionStateStore.SaveWorkflowCompletionEvaluation(ctx, current, current.Version)
	if err != nil || !applied || saved == nil {
		return nil, false
	}
	s.publishWorkflowCompletionChanged(ctx, saved.TaskID)
	return saved, true
}

func (s *Service) currentWorkflowCompletionRetrySession(
	ctx context.Context,
	taskID string,
	requested *models.WorkflowCompletionEvaluation,
) (*models.TaskSession, bool) {
	if requested == nil || s.workflowStepGetter == nil {
		return nil, false
	}
	if !s.workflowCompletionRetryTaskMatches(ctx, taskID, requested) {
		return nil, false
	}
	session, current := s.workflowCompletionRetrySession(ctx, taskID, requested.OwnerSessionID)
	if !current || !s.workflowCompletionRetryEntryMatches(ctx, taskID, requested) ||
		!s.workflowCompletionRetryPolicyMatches(ctx, requested) {
		return nil, false
	}
	return session, true
}

func (s *Service) workflowCompletionRetryTaskMatches(
	ctx context.Context,
	taskID string,
	requested *models.WorkflowCompletionEvaluation,
) bool {
	task, err := s.repo.GetTask(ctx, taskID)
	return err == nil && task != nil && task.WorkflowID == requested.WorkflowID && task.WorkflowStepID == requested.StepID
}

func (s *Service) workflowCompletionRetrySession(
	ctx context.Context,
	taskID, sessionID string,
) (*models.TaskSession, bool) {
	var session *models.TaskSession
	var err error
	if sessionID == "" {
		session, err = s.repo.GetActiveTaskSessionByTaskID(ctx, taskID)
	} else {
		session, err = s.repo.GetTaskSession(ctx, sessionID)
	}
	if err != nil || session == nil || session.TaskID != taskID || isTerminalSessionState(session.State) {
		return nil, false
	}
	return session, true
}

func (s *Service) workflowCompletionRetryEntryMatches(
	ctx context.Context,
	taskID string,
	requested *models.WorkflowCompletionEvaluation,
) bool {
	entryReader, ok := s.repo.(workflowTaskStepEntryReader)
	if !ok {
		return false
	}
	workflowID, stepID, entryID, err := entryReader.GetTaskWorkflowStepEntry(ctx, taskID)
	return err == nil && workflowID == requested.WorkflowID && stepID == requested.StepID && entryID == requested.EntryID
}

func (s *Service) workflowCompletionRetryPolicyMatches(
	ctx context.Context,
	requested *models.WorkflowCompletionEvaluation,
) bool {
	step, err := s.workflowStepGetter.GetStep(ctx, requested.StepID)
	return err == nil && step != nil && step.UpdatedAt.Equal(requested.PolicyUpdatedAt)
}
