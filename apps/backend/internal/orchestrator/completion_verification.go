package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// WorkflowCompletionVerification is the bounded result of one fresh provider
// read. Provider payloads and private identities remain behind the adapter.
type WorkflowCompletionVerification struct {
	Satisfied          bool
	Reason             string
	Expected           string
	Observed           string
	Action             string
	Link               string
	CandidateID        string
	CandidateUpdatedAt time.Time
	CandidateHead      string
	CandidateBase      string
	CandidateKnown     bool
}

// WorkflowCompletionVerifier reads current evidence for a configured source
// step. Implementations must not use task-list or provider summary caches.
type WorkflowCompletionVerifier interface {
	VerifyWorkflowCompletion(
		context.Context,
		string,
		*wfmodels.WorkflowStep,
		string,
	) (WorkflowCompletionVerification, error)
}

// WorkflowCompletionStateStore persists evaluation intent and proof state.
// The repository compares expectedVersion so correction delivery can retire a
// read that was still in flight.
type WorkflowCompletionStateStore interface {
	GetWorkflowCompletionEvaluation(context.Context, string) (*models.WorkflowCompletionEvaluation, error)
	SaveWorkflowCompletionEvaluation(
		context.Context,
		*models.WorkflowCompletionEvaluation,
		int64,
	) (*models.WorkflowCompletionEvaluation, bool, error)
}

func (s *Service) verifyAutomaticWorkflowCompletion(
	ctx context.Context,
	taskID string,
	task *models.Task,
	step *wfmodels.WorkflowStep,
) (context.Context, bool) {
	if step == nil || step.CompletionConditions == nil {
		return ctx, true
	}
	attempt, ready := s.prepareWorkflowCompletionAttempt(ctx, taskID, task, step)
	if !ready {
		return ctx, false
	}
	started, ready := s.startWorkflowCompletionAttempt(attempt)
	if !ready {
		return attempt.ctx, false
	}
	return s.finishWorkflowCompletionAttempt(attempt, started)
}

type workflowCompletionAttempt struct {
	ctx        context.Context
	task       *models.Task
	step       *wfmodels.WorkflowStep
	workflowID string
	entryID    int64
	evaluation *models.WorkflowCompletionEvaluation
	version    int64
}

type workflowCompletionRetryIntent struct {
	operationID        string
	state              string
	version            int64
	correctionSequence int64
}

type workflowCompletionRetryIntentKey struct{}

func withWorkflowCompletionRetryIntent(
	ctx context.Context,
	intent workflowCompletionRetryIntent,
) context.Context {
	return context.WithValue(ctx, workflowCompletionRetryIntentKey{}, intent)
}

func workflowCompletionRetryIntentFromContext(ctx context.Context) (workflowCompletionRetryIntent, bool) {
	intent, ok := ctx.Value(workflowCompletionRetryIntentKey{}).(workflowCompletionRetryIntent)
	return intent, ok
}

func (s *Service) prepareWorkflowCompletionAttempt(
	ctx context.Context,
	taskID string,
	task *models.Task,
	step *wfmodels.WorkflowStep,
) (*workflowCompletionAttempt, bool) {
	if task == nil || task.ID != taskID || task.WorkflowStepID != step.ID {
		return nil, false
	}
	if err := step.CompletionConditions.Validate(); err != nil {
		s.recordWorkflowCompletionVerificationFailure(ctx, taskID, step.ID, WorkflowCompletionVerification{
			Reason: "policy_invalid", Expected: "a supported workflow completion policy",
			Observed: "workflow completion policy is invalid", Action: "repair_workflow_policy",
		})
		return nil, false
	}
	entryReader, entryReadable := s.repo.(workflowTaskStepEntryReader)
	if !entryReadable || s.workflowCompletionStateStore == nil {
		s.recordWorkflowCompletionVerificationFailure(ctx, taskID, step.ID, WorkflowCompletionVerification{
			Reason: "provider_read_failed", Expected: "durable workflow completion authority",
			Observed: "workflow completion storage is unavailable", Action: "refresh_evidence",
		})
		return nil, false
	}
	workflowID, currentStepID, entryID, err := entryReader.GetTaskWorkflowStepEntry(ctx, taskID)
	if err != nil || workflowID != task.WorkflowID || currentStepID != step.ID {
		return nil, false
	}
	ctx = models.WithWorkflowStepTransitionGuard(ctx, taskID, step.ID, entryID)
	ownerGuard, hasOwner := models.WorkflowSessionOwnerGuardFromContext(ctx, taskID, step.ID)
	state, err := s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, taskID)
	if err != nil {
		s.recordWorkflowCompletionVerificationFailure(ctx, taskID, step.ID, WorkflowCompletionVerification{
			Reason: "provider_read_failed", Expected: "durable workflow completion authority",
			Observed: "workflow completion state is unavailable", Action: "refresh_evidence",
		})
		return nil, false
	}
	if !s.workflowCompletionRetryIntentMatches(ctx, taskID, state) {
		return nil, false
	}
	evaluation := workflowCompletionAttemptEvaluation(task, step, workflowID, entryID, ownerGuard, hasOwner, ctx)
	return restoreWorkflowCompletionAttempt(ctx, task, step, workflowID, entryID, evaluation, state), true
}

func (s *Service) workflowCompletionRetryIntentMatches(
	ctx context.Context,
	taskID string,
	state *models.WorkflowCompletionEvaluation,
) bool {
	intent, ok := workflowCompletionRetryIntentFromContext(ctx)
	if !ok {
		return true
	}
	if state == nil || state.TaskID != taskID || state.State != intent.state ||
		state.Version != intent.version || state.CorrectionSequence != intent.correctionSequence {
		return false
	}
	if intent.operationID == "" {
		return true
	}
	store, ok := s.workflowCompletionStateStore.(interface {
		GetWorkflowCompletionOperationForVersion(context.Context, string, int64) (string, error)
	})
	if !ok {
		return false
	}
	operationID, err := store.GetWorkflowCompletionOperationForVersion(ctx, taskID, state.Version)
	return err == nil && operationID == intent.operationID
}

func workflowCompletionAttemptEvaluation(
	task *models.Task,
	step *wfmodels.WorkflowStep,
	workflowID string,
	entryID int64,
	owner models.WorkflowSessionOwnerGuard,
	hasOwner bool,
	ctx context.Context,
) *models.WorkflowCompletionEvaluation {
	evaluation := &models.WorkflowCompletionEvaluation{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: workflowID, StepID: step.ID,
		State: models.WorkflowCompletionStateChecking, EntryID: entryID, PolicyUpdatedAt: step.UpdatedAt,
		Cause: models.WorkflowCompletionCauseFromContext(ctx, task.ID),
	}
	if hasOwner {
		evaluation.OwnerEpoch = int64(owner.OwnerEpoch)
		evaluation.OwnerSessionID = owner.SessionID
		evaluation.OwnerTurnID = owner.TurnID
	}
	return evaluation
}

func restoreWorkflowCompletionAttempt(
	ctx context.Context,
	task *models.Task,
	step *wfmodels.WorkflowStep,
	workflowID string,
	entryID int64,
	evaluation *models.WorkflowCompletionEvaluation,
	state *models.WorkflowCompletionEvaluation,
) *workflowCompletionAttempt {
	attempt := &workflowCompletionAttempt{
		ctx: ctx, task: task, step: step, workflowID: workflowID, entryID: entryID, evaluation: evaluation,
	}
	if state == nil {
		evaluation.StartedAt = time.Now().UTC()
		return attempt
	}
	attempt.version = state.Version
	evaluation.CorrectionSequence = state.CorrectionSequence
	if !workflowCompletionEvaluationMatchesSource(state, evaluation) {
		evaluation.StartedAt = time.Now().UTC()
		return attempt
	}
	evaluation.CandidateGeneration = state.CandidateGeneration
	evaluation.PolicyGeneration = state.PolicyGeneration
	evaluation.SelectedCandidateID = state.SelectedCandidateID
	evaluation.CandidateID = state.CandidateID
	evaluation.CandidateUpdatedAt = state.CandidateUpdatedAt
	evaluation.CandidateHeadSHA = state.CandidateHeadSHA
	evaluation.CandidateBaseSHA = state.CandidateBaseSHA
	evaluation.StartedAt = state.StartedAt
	evaluation.Evaluations = state.Evaluations
	if evaluation.StartedAt.IsZero() {
		evaluation.StartedAt = time.Now().UTC()
		evaluation.Evaluations = 0
	}
	return attempt
}

func workflowCompletionEvaluationMatchesSource(
	current, evaluation *models.WorkflowCompletionEvaluation,
) bool {
	return current.WorkflowID == evaluation.WorkflowID && current.StepID == evaluation.StepID &&
		current.EntryID == evaluation.EntryID && current.PolicyUpdatedAt.Equal(evaluation.PolicyUpdatedAt) &&
		current.OwnerEpoch == evaluation.OwnerEpoch && current.OwnerSessionID == evaluation.OwnerSessionID &&
		current.OwnerTurnID == evaluation.OwnerTurnID && current.Cause == evaluation.Cause
}

func (s *Service) startWorkflowCompletionAttempt(
	attempt *workflowCompletionAttempt,
) (*models.WorkflowCompletionEvaluation, bool) {
	started, applied, err := s.workflowCompletionStateStore.SaveWorkflowCompletionEvaluation(
		attempt.ctx, attempt.evaluation, attempt.version)
	if errors.Is(err, models.ErrWorkflowCompletionRateLimited) {
		s.persistWorkflowCompletionExhausted(attempt)
		return nil, false
	}
	if err != nil || !applied {
		return nil, false
	}
	s.publishWorkflowCompletionChanged(attempt.ctx, attempt.task.ID)
	return started, true
}

func (s *Service) persistWorkflowCompletionExhausted(attempt *workflowCompletionAttempt) {
	evaluation := attempt.evaluation
	markWorkflowCompletionExhausted(evaluation)
	if _, saved, err := s.workflowCompletionStateStore.SaveWorkflowCompletionEvaluation(attempt.ctx, evaluation, attempt.version); err == nil && saved {
		s.publishWorkflowCompletionChanged(attempt.ctx, attempt.task.ID)
	}
}

func markWorkflowCompletionExhausted(evaluation *models.WorkflowCompletionEvaluation) {
	evaluation.State = models.WorkflowCompletionStateExhausted
	evaluation.Reason = "budget_exhausted"
	evaluation.Expected = "workflow completion evidence within the evaluation budget"
	evaluation.Observed = "the evidence evaluation limit was reached"
	evaluation.Action = string(RouteActionRetry)
	startedAt := evaluation.StartedAt
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}
	evaluation.RetryAt = startedAt.Add(models.WorkflowCompletionEvaluationWindow)
}

// workflowCompletionNextRetryAt uses the bounded exponential automatic
// schedule from the continuity design with deterministic positive jitter.
func workflowCompletionNextRetryAt(
	now time.Time,
	evaluations int,
	taskID string,
	version int64,
) time.Time {
	if evaluations < 1 {
		evaluations = 1
	}
	const maxDelay = 5 * time.Minute
	base := 15 * time.Second
	for i := 1; i < evaluations && base < maxDelay; i++ {
		base *= 2
		if base > maxDelay {
			base = maxDelay
		}
	}
	maxJitter := base / 5
	jitter := time.Duration(0)
	if maxJitter > 0 {
		digest := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", taskID, version, evaluations)))
		jitter = time.Duration(binary.BigEndian.Uint64(digest[:8])%uint64(maxJitter)) + 1
	}
	delay := base + jitter
	if delay > maxDelay {
		delay = maxDelay
	}
	return now.UTC().Add(delay)
}

func (s *Service) finishWorkflowCompletionAttempt(
	attempt *workflowCompletionAttempt,
	started *models.WorkflowCompletionEvaluation,
) (context.Context, bool) {
	if s.workflowCompletionVerifier == nil {
		return s.persistWorkflowCompletionBlocked(attempt, started, WorkflowCompletionVerification{
			Reason: "provider_read_failed", Expected: "fresh authorized provider evidence",
			Observed: "workflow completion evidence reader is unavailable", Action: "refresh_evidence",
		})
	}
	verification, err := s.workflowCompletionVerifier.VerifyWorkflowCompletion(
		attempt.ctx, attempt.task.ID, attempt.step, started.SelectedCandidateID)
	if err != nil {
		s.logger.Warn("workflow completion evidence read failed",
			zap.String("task_id", attempt.task.ID), zap.String("step_id", attempt.step.ID), zap.Error(err))
		verification = WorkflowCompletionVerification{
			Reason: "provider_read_failed", Expected: "fresh authorized provider evidence",
			Observed: "provider evidence is unavailable", Action: "refresh_evidence",
		}
	}
	if workflowCompletionVerificationHasCandidate(verification) {
		return s.persistWorkflowCompletionReady(attempt, started, verification)
	}
	if verification.Satisfied {
		verification = WorkflowCompletionVerification{
			Reason: "candidate_unknown", Expected: "one current linked change request",
			Observed: "provider evidence did not include a complete candidate identity", Action: "select_change_request",
		}
	}
	return s.persistWorkflowCompletionBlocked(attempt, started, verification)
}

func workflowCompletionVerificationHasCandidate(verification WorkflowCompletionVerification) bool {
	return verification.Satisfied && verification.CandidateKnown && verification.CandidateID != "" &&
		!verification.CandidateUpdatedAt.IsZero() && verification.CandidateHead != "" && verification.CandidateBase != ""
}

func (s *Service) persistWorkflowCompletionReady(
	attempt *workflowCompletionAttempt,
	started *models.WorkflowCompletionEvaluation,
	verification WorkflowCompletionVerification,
) (context.Context, bool) {
	started.State = models.WorkflowCompletionStateReady
	started.Reason, started.Expected, started.Observed, started.Action = "", "", "", ""
	started.SafeURL = verification.Link
	started.CandidateID = verification.CandidateID
	started.CandidateUpdatedAt = verification.CandidateUpdatedAt
	started.CandidateHeadSHA = verification.CandidateHead
	started.CandidateBaseSHA = verification.CandidateBase
	started.ProofID = models.NewWorkflowCompletionProofID()
	ready, saved, err := s.workflowCompletionStateStore.SaveWorkflowCompletionEvaluation(attempt.ctx, started, started.Version)
	if err != nil || !saved {
		return attempt.ctx, false
	}
	s.publishWorkflowCompletionChanged(attempt.ctx, attempt.task.ID)
	return models.WithWorkflowCompletionProof(attempt.ctx, models.WorkflowCompletionProof{
		TaskID: attempt.task.ID, WorkspaceID: attempt.task.WorkspaceID, WorkflowID: attempt.workflowID,
		SourceStepID: attempt.step.ID, EntryID: attempt.entryID, OwnerEpoch: ready.OwnerEpoch,
		OwnerSessionID: ready.OwnerSessionID, OwnerTurnID: ready.OwnerTurnID,
		PolicyUpdatedAt: attempt.step.UpdatedAt, CandidateID: ready.CandidateID,
		CandidateUpdatedAt: ready.CandidateUpdatedAt, CandidateHeadSHA: ready.CandidateHeadSHA,
		CandidateBaseSHA: ready.CandidateBaseSHA, CorrectionSequence: ready.CorrectionSequence,
		StateVersion: ready.Version, ProofID: ready.ProofID,
	}), true
}

func (s *Service) persistWorkflowCompletionBlocked(
	attempt *workflowCompletionAttempt,
	started *models.WorkflowCompletionEvaluation,
	verification WorkflowCompletionVerification,
) (context.Context, bool) {
	s.recordWorkflowCompletionVerificationFailure(attempt.ctx, attempt.task.ID, attempt.step.ID, verification)
	now := time.Now().UTC()
	started.State = models.WorkflowCompletionStateBlocked
	started.Reason, started.Expected = verification.Reason, verification.Expected
	started.Observed, started.Action = verification.Observed, verification.Action
	started.SafeURL = verification.Link
	started.ProofID = ""
	if started.Evaluations >= models.WorkflowCompletionEvaluationLimit ||
		(!started.StartedAt.IsZero() && now.Sub(started.StartedAt) >= models.WorkflowCompletionEvaluationWindow) {
		markWorkflowCompletionExhausted(started)
	} else {
		started.RetryAt = workflowCompletionNextRetryAt(now, started.Evaluations, attempt.task.ID, started.Version)
		windowEnd := started.StartedAt.Add(models.WorkflowCompletionEvaluationWindow)
		if !started.StartedAt.IsZero() && started.RetryAt.After(windowEnd) {
			started.RetryAt = windowEnd
		}
	}
	if _, saved, err := s.workflowCompletionStateStore.SaveWorkflowCompletionEvaluation(attempt.ctx, started, started.Version); err == nil && saved {
		s.publishWorkflowCompletionChanged(attempt.ctx, attempt.task.ID)
	}
	return attempt.ctx, false
}

func (s *Service) publishWorkflowCompletionChanged(ctx context.Context, taskID string) {
	if s.eventBus == nil {
		return
	}
	event := bus.NewEvent(events.WorkflowCompletionUpdated, "orchestrator", map[string]string{"task_id": taskID})
	if err := s.eventBus.Publish(ctx, events.WorkflowCompletionUpdated, event); err != nil {
		s.logger.Warn("failed to publish workflow completion status change",
			zap.String("task_id", taskID), zap.Error(err))
	}
}

func (s *Service) markWorkflowCompletionProofStale(ctx context.Context, taskID, sourceStepID string) {
	proof, hasProof := models.WorkflowCompletionProofFromContext(ctx, taskID, sourceStepID)
	if !hasProof || s.workflowCompletionStateStore == nil {
		return
	}
	current, err := s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to reload workflow completion proof after admission refusal",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	if current == nil || current.State != models.WorkflowCompletionStateReady ||
		current.Version != proof.StateVersion || current.ProofID != proof.ProofID ||
		current.CorrectionSequence != proof.CorrectionSequence {
		return
	}
	current.State = models.WorkflowCompletionStateStale
	current.Reason = "source_changed"
	current.Expected = "the same workflow visit and provider evidence"
	current.Observed = "the workflow source changed before admission"
	current.Action = "retry"
	current.ProofID = ""
	_, saved, err := s.workflowCompletionStateStore.SaveWorkflowCompletionEvaluation(ctx, current, current.Version)
	if err != nil {
		s.logger.Warn("failed to retire stale workflow completion proof",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	if saved {
		s.publishWorkflowCompletionChanged(ctx, taskID)
	}
}

func (s *Service) recordWorkflowCompletionVerificationFailure(
	ctx context.Context,
	taskID, stepID string,
	verification WorkflowCompletionVerification,
) {
	if verification.Reason == "" {
		verification = WorkflowCompletionVerification{
			Reason: "provider_read_failed", Expected: "fresh authorized provider evidence",
			Observed: "provider evidence is incomplete", Action: "refresh_evidence",
		}
	}
	s.logger.Info("automatic workflow completion is waiting for provider evidence",
		zap.String("task_id", taskID), zap.String("step_id", stepID),
		zap.String("reason", verification.Reason), zap.String("action", verification.Action))
}
