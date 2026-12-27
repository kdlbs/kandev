package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/steptelemetry"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
)

type workflowWaitTurnReader interface {
	HasWorkflowWaitForTurn(ctx context.Context, taskID, sessionID, incarnationID, turnID string) (bool, error)
}

type workflowWaitTurnYielder interface {
	YieldWorkflowWaitForTurn(ctx context.Context, taskID, sessionID, incarnationID, turnID string, now time.Time) (bool, error)
}

type workflowWaitRecoveryStore interface {
	ListWorkflowWaitsForTaskCandidate(context.Context, string, string) ([]*models.WorkflowWait, error)
	ListExpiredWorkflowWaits(context.Context, time.Time, int) ([]*models.WorkflowWait, error)
	ListDueWorkflowWaits(context.Context, time.Time, int) ([]*models.WorkflowWait, error)
	ListDueWorkflowWaitsByKind(context.Context, string, time.Time, int) ([]*models.WorkflowWait, error)
	ListActiveWorkflowWaitsByKind(context.Context, string, int) ([]*models.WorkflowWait, error)
	ListActiveWorkflowWaitsForTaskByKind(context.Context, string, string, int) ([]*models.WorkflowWait, error)
	ListActiveWorkflowWaitsForSessionCandidate(context.Context, string, string, string, string, string) ([]*models.WorkflowWait, error)
	ListWorkflowWaitsToDispatch(context.Context, time.Time, int) ([]*models.WorkflowWait, error)
	ClaimWorkflowWaitEvaluation(context.Context, string, time.Time, bool) (*models.WorkflowWait, bool, bool, error)
	ClaimWorkflowWaitRestartEvaluation(context.Context, string, time.Time) (*models.WorkflowWait, bool, bool, error)
	ClaimWorkflowWaitProbeEvaluation(context.Context, string, time.Time) (*models.WorkflowWait, bool, bool, error)
	ClaimWorkflowWaitHintObservation(context.Context, string, time.Time, string, int, int) (*models.WorkflowWait, bool, error)
	MarkWorkflowWaitEventPending(context.Context, string, time.Time) (bool, error)
	ReleaseWorkflowWaitEvaluation(context.Context, string, int64) error
	RebaseWorkflowWaitCI(context.Context, string, int64, string) error
	ReleaseWorkflowWaitEventEvaluation(context.Context, string, int64) error
	SettleWorkflowWait(context.Context, string, int64, string, string, time.Time) (*models.WorkflowWait, bool, error)
	SupersedeWorkflowWait(context.Context, string, string, time.Time) (*models.WorkflowWait, bool, error)
	ClaimWorkflowWaitDispatch(context.Context, string, time.Time) (*models.WorkflowWait, bool, error)
	ReleaseWorkflowWaitDispatch(context.Context, string, int64, time.Time, time.Time) error
	MarkWorkflowWaitDispatched(context.Context, string, int64, time.Time) (bool, error)
	AbandonWorkflowWaitDispatch(context.Context, string, int64, time.Time) (bool, error)
	GetWorkflowWait(context.Context, string, string) (*models.WorkflowWait, error)
}

const workflowWaitKindReviewerReply = "reviewer_reply"

type workflowWaitReviewReader interface {
	ListWorkflowReviewCandidatesForSession(context.Context, string, string) ([]*models.WorkflowReviewCandidate, error)
}

const workflowWaitDispatchRetry = 10 * time.Second

type workflowWaitClaimMode int

const (
	workflowWaitClaimScheduled workflowWaitClaimMode = iota
	workflowWaitClaimEvent
	workflowWaitClaimRestart
	workflowWaitClaimProbe
)

func claimWorkflowWaitForMode(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	waitID string,
	now time.Time,
	mode workflowWaitClaimMode,
) (*models.WorkflowWait, bool, bool, error) {
	switch mode {
	case workflowWaitClaimEvent:
		return store.ClaimWorkflowWaitEvaluation(ctx, waitID, now, true)
	case workflowWaitClaimRestart:
		return store.ClaimWorkflowWaitRestartEvaluation(ctx, waitID, now)
	case workflowWaitClaimProbe:
		return store.ClaimWorkflowWaitProbeEvaluation(ctx, waitID, now)
	default:
		return store.ClaimWorkflowWaitEvaluation(ctx, waitID, now, false)
	}
}

func (s *Service) retryPendingWorkflowWaitRecheck(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	claimed *models.WorkflowWait,
	retry func(context.Context, workflowWaitRecoveryStore, *models.WorkflowWait) *models.WorkflowWait,
) *models.WorkflowWait {
	if claimed == nil {
		return nil
	}
	current, err := store.GetWorkflowWait(ctx, claimed.TaskID, claimed.WaitID)
	if err != nil || current == nil {
		return nil
	}
	now := time.Now().UTC()
	if (current.State != models.WorkflowWaitStateRegistered && current.State != models.WorkflowWaitStateWaiting) ||
		!current.Deadline.After(now) || current.NextAttemptAt.After(now) {
		return nil
	}
	return retry(ctx, store, current)
}

var legacyWorkflowHintIDMu sync.Mutex

func workflowHintKey(event *bus.Event, kind string) string {
	if event == nil {
		return kind + ":unversioned"
	}
	legacyWorkflowHintIDMu.Lock()
	if strings.TrimSpace(event.ID) == "" && event.Timestamp.IsZero() {
		event.ID = "legacy-" + uuid.NewString()
	}
	id := strings.TrimSpace(event.ID)
	timestamp := event.Timestamp
	legacyWorkflowHintIDMu.Unlock()
	if id != "" {
		return kind + ":id:" + id
	}
	return kind + ":ts:" + timestamp.UTC().Format(time.RFC3339Nano)
}

func (s *Service) retryWorkflowWaitEventPending(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	waitID string,
	claimed *models.WorkflowWait,
	now time.Time,
	retry func(context.Context, workflowWaitRecoveryStore, *models.WorkflowWait) *models.WorkflowWait,
) *models.WorkflowWait {
	if claimed == nil {
		return nil
	}
	marked, err := store.MarkWorkflowWaitEventPending(ctx, waitID, now)
	if err != nil || !marked {
		return nil
	}
	return s.retryPendingWorkflowWaitRecheck(ctx, store, claimed, retry)
}

func releaseWorkflowWaitEvaluation(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	waitID string,
	version int64,
	consumedEvent bool,
) {
	if consumedEvent {
		_ = store.ReleaseWorkflowWaitEventEvaluation(ctx, waitID, version)
		return
	}
	_ = store.ReleaseWorkflowWaitEvaluation(ctx, waitID, version)
}

func (s *Service) workflowWaitStore() (workflowWaitRecoveryStore, bool) {
	store, ok := s.repo.(workflowWaitRecoveryStore)
	return store, ok && s.repo != nil
}

func (s *Service) handleWorkflowWaitPRUpdate(ctx context.Context, pr *github.TaskPR) {
	if pr == nil || github.IsObservationTaskPR(pr) || pr.TaskID == "" || pr.ID == "" || s.githubService == nil {
		return
	}
	store, ok := s.workflowWaitStore()
	if !ok {
		return
	}
	waits, err := store.ListWorkflowWaitsForTaskCandidate(ctx, pr.TaskID, pr.ID)
	if err != nil {
		s.logger.Warn("failed to list workflow waits for PR update", zap.String("task_id", pr.TaskID), zap.Error(err))
		return
	}
	for _, wait := range waits {
		if wait == nil {
			continue
		}
		s.reconcileWorkflowWaitEvent(ctx, store, wait)
	}
}

func (s *Service) reconcileWorkflowWaitEvent(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
) {
	claimed, acquired, exhausted, err := store.ClaimWorkflowWaitEvaluation(ctx, wait.WaitID, time.Now().UTC(), true)
	if err != nil {
		s.logger.Warn("failed to claim event reconciliation for workflow wait", zap.String("wait_id", wait.WaitID), zap.Error(err))
		return
	}
	if exhausted {
		s.settleWorkflowWaitAndRelay(ctx, store, claimed, models.WorkflowWaitStateReady,
			"ci:observation_budget_exhausted", time.Now().UTC())
		return
	}
	if !acquired {
		steptelemetry.RecordWorkflowDuplicateRequest("provider", "coalesced")
		return
	}
	prsByTask, err := s.githubService.ListTaskPRs(ctx, []string{wait.TaskID})
	if err != nil {
		_ = store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, claimed.Version)
		return
	}
	settled := s.reconcileWorkflowWaitSnapshot(ctx, store, claimed, prsByTask[wait.TaskID])
	if settled != nil {
		s.relayWorkflowWait(ctx, store, settled)
	}
}

func (s *Service) reconcileWorkflowWaitSnapshot(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	prs []*github.TaskPR,
) *models.WorkflowWait {
	if wait == nil {
		return nil
	}
	current := workflowWaitPRByCandidateID(prs, wait.CandidateRef)
	if current == nil || github.IsObservationTaskPR(current) || !strings.EqualFold(strings.TrimSpace(current.State), "open") ||
		strings.TrimSpace(current.HeadSHA) != wait.SourceGeneration {
		settled, changed, err := store.SettleWorkflowWait(ctx, wait.WaitID, wait.Version,
			models.WorkflowWaitStateSuperseded, "ci:source_changed", time.Now().UTC())
		if err != nil {
			s.logger.Warn("failed to settle superseded workflow wait", zap.String("wait_id", wait.WaitID), zap.Error(err))
			return nil
		}
		if changed {
			return settled
		}
		return nil
	}
	observation := s.workflowWaitCIObservation(ctx, current)
	result, rebase := observation.Compare(wait.SourceCursor)
	if rebase {
		if err := store.RebaseWorkflowWaitCI(ctx, wait.WaitID, wait.Version, observation.Cursor); err != nil {
			s.logger.Warn("failed to advance CI wait baseline", zap.Error(err))
		}
		return nil
	}
	if result != "" {
		settled, changed, err := store.SettleWorkflowWait(ctx, wait.WaitID, wait.Version,
			models.WorkflowWaitStateReady, result, time.Now().UTC())
		if err != nil {
			s.logger.Warn("failed to settle updated workflow wait", zap.String("wait_id", wait.WaitID), zap.Error(err))
			return nil
		}
		if changed {
			return settled
		}
		return nil
	}
	if err := store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, wait.Version); err != nil && !errors.Is(err, context.Canceled) {
		s.logger.Warn("failed to release workflow wait evaluation", zap.String("wait_id", wait.WaitID), zap.Error(err))
	}
	return nil
}

func workflowWaitPRByCandidateID(prs []*github.TaskPR, candidateID string) *github.TaskPR {
	for _, pr := range prs {
		if pr != nil && pr.ID == candidateID {
			return pr
		}
	}
	return nil
}

func (s *Service) workflowWaitCIObservation(ctx context.Context, pr *github.TaskPR) models.WorkflowWaitCIObservation {
	observation := github.TaskPRWorkflowWaitObservation(pr)
	if observation.State != "" || pr.ChecksState != ciAutomationCheckFailure || s.githubService == nil {
		return observation
	}
	// A failure aggregate alone cannot distinguish a cancelled job from
	// a failing current job. Reuse the workspace-scoped feedback cache.
	readCtx, cancel := context.WithTimeout(github.WorkflowWaitFeedbackContext(ctx, pr), time.Minute)
	defer cancel()
	feedback, err := s.githubService.GetPRFeedbackForAutomation(readCtx, pr.WorkspaceID, pr.Owner, pr.Repo, pr.PRNumber)
	if err != nil {
		return observation
	}
	return github.WorkflowWaitFeedbackObservation(pr, feedback)
}

func (s *Service) startWorkflowWaitRecovery(ctx context.Context) {
	store, ok := s.workflowWaitStore()
	if !ok || ctx == nil || ctx.Err() != nil {
		return
	}
	recoveryCtx, cancel := context.WithCancel(ctx)
	s.workflowWaitRecoveryMu.Lock()
	if s.workflowWaitRecoveryCancel != nil {
		s.workflowWaitRecoveryMu.Unlock()
		cancel()
		return
	}
	s.workflowWaitRecoveryCancel = cancel
	s.workflowWaitRecoveryWorkers.Add(1)
	s.workflowWaitRecoveryMu.Unlock()
	go func() {
		defer s.workflowWaitRecoveryWorkers.Done()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		s.runWorkflowWaitStartupRecovery(recoveryCtx, store)
		for {
			select {
			case <-recoveryCtx.Done():
				return
			case <-ticker.C:
				s.runWorkflowWaitRecovery(recoveryCtx, store)
			}
		}
	}()
}

func (s *Service) stopWorkflowWaitRecovery() {
	s.workflowWaitRecoveryMu.Lock()
	cancel := s.workflowWaitRecoveryCancel
	s.workflowWaitRecoveryCancel = nil
	s.workflowWaitRecoveryMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.workflowWaitRecoveryWorkers.Wait()
}

// runWorkflowWaitRecovery is the periodic scheduled pass. It never consumes the
// five-minute event-refresh slot; those slots belong to source hints and the
// one-time restart reconciliation.
func (s *Service) runWorkflowWaitRecovery(ctx context.Context, store workflowWaitRecoveryStore) {
	if ctx.Err() != nil {
		return
	}
	s.reconcileDueWorkflowWaitsAt(ctx, store, time.Now().UTC())
	s.relayReadyWorkflowWaits(ctx, store, "")
}

func (s *Service) runWorkflowWaitStartupRecovery(ctx context.Context, store workflowWaitRecoveryStore) {
	if ctx.Err() != nil {
		return
	}
	now := time.Now().UTC()
	s.expireWorkflowWaits(ctx, store, now)
	s.reconcileActiveWorkflowProcessWaits(ctx, store)
	s.reconcileActiveWorkflowVerificationWaits(ctx, store)
	s.reconcileScheduledWorkflowWaits(ctx, store, now)
	s.relayReadyWorkflowWaits(ctx, store, "")
}

func (s *Service) reconcileDueWorkflowWaitsAt(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	now time.Time,
) {
	s.expireWorkflowWaits(ctx, store, now)
	s.reconcileScheduledWorkflowWaits(ctx, store, now)
}

func (s *Service) expireWorkflowWaits(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	now time.Time,
) {
	waits, err := store.ListExpiredWorkflowWaits(ctx, now, 128)
	if err != nil {
		s.logger.Warn("failed to list expired workflow waits", zap.Error(err))
		return
	}
	for _, wait := range waits {
		if ctx.Err() != nil || wait == nil {
			return
		}
		s.settleWorkflowWaitAndRelay(ctx, store, wait, models.WorkflowWaitStateExpired, "timeout", now)
	}
}

func (s *Service) reconcileScheduledWorkflowWaits(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	now time.Time,
) {
	s.reconcileScheduledWorkflowProcessWaits(ctx, store, now)
	s.reconcileScheduledWorkflowVerificationWaits(ctx, store, now)
	s.reconcileDueWorkflowWaitKinds(ctx, store, now)
}

func (s *Service) reconcileDueWorkflowWaitKinds(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	now time.Time,
) {
	waits, err := store.ListDueWorkflowWaits(ctx, now, 128)
	if err != nil {
		s.logger.Warn("failed to list due workflow waits", zap.Error(err))
		return
	}
	claimedPRByTask := make(map[string][]*models.WorkflowWait)
	for _, wait := range waits {
		if ctx.Err() != nil || wait == nil {
			return
		}
		if wait.Kind == workflowWaitKindProcess || wait.Kind == models.WorkflowWaitKindVerification {
			continue
		}
		claimed := s.reconcileDueWorkflowWait(ctx, store, wait, now)
		if claimed == nil {
			continue
		}
		switch claimed.Kind {
		case models.WorkflowWaitKindCI:
			claimedPRByTask[claimed.TaskID] = append(claimedPRByTask[claimed.TaskID], claimed)
		case workflowWaitKindReviewerReply:
			s.reconcileClaimedReviewWorkflowWait(ctx, store, claimed)
		default:
			_ = store.ReleaseWorkflowWaitEvaluation(ctx, claimed.WaitID, claimed.Version)
		}
	}
	for taskID, claimed := range claimedPRByTask {
		if ctx.Err() != nil {
			return
		}
		s.reconcileClaimedWorkflowWaits(ctx, store, taskID, claimed)
	}
}

func (s *Service) reconcileDueWorkflowWait(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	now time.Time,
) *models.WorkflowWait {
	if !wait.Deadline.After(now) {
		s.settleWorkflowWaitAndRelay(ctx, store, wait, models.WorkflowWaitStateExpired, "timeout", now)
		return nil
	}
	claimed, acquired, exhausted, err := store.ClaimWorkflowWaitEvaluation(ctx, wait.WaitID, now, false)
	if err != nil {
		s.logger.Warn("failed to claim fallback workflow wait evaluation", zap.String("wait_id", wait.WaitID), zap.Error(err))
		return nil
	}
	if exhausted {
		resultRef := "ci:observation_budget_exhausted"
		if claimed.Kind == workflowWaitKindReviewerReply {
			resultRef = "review:observation_budget_exhausted"
		}
		s.settleWorkflowWaitAndRelay(ctx, store, claimed, models.WorkflowWaitStateReady, resultRef, now)
		return nil
	}
	if !acquired {
		return nil
	}
	return claimed
}

func (s *Service) reconcileClaimedReviewWorkflowWait(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
) {
	if wait == nil {
		return
	}
	reader, ok := s.repo.(workflowWaitReviewReader)
	if !ok {
		_ = store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, wait.Version)
		return
	}
	candidates, err := reader.ListWorkflowReviewCandidatesForSession(ctx, wait.TaskID, wait.SessionID)
	if err != nil {
		_ = store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, wait.Version)
		s.logger.Warn("failed to read workflow review candidate for wait", zap.String("wait_id", wait.WaitID), zap.Error(err))
		return
	}
	var candidate *models.WorkflowReviewCandidate
	for _, value := range candidates {
		if value != nil && value.TaskID == wait.TaskID && value.CandidateRef == wait.CandidateRef {
			candidate = value
			break
		}
	}
	if candidate == nil || candidate.ReviewState == models.WorkflowReviewStateStale ||
		candidate.ReviewState == models.WorkflowReviewStateSkipped {
		s.settleWorkflowWaitAndRelay(ctx, store, wait, models.WorkflowWaitStateSuperseded, "review:source_changed", time.Now().UTC())
		return
	}
	if models.WorkflowReviewWaitGeneration(candidate) != wait.SourceGeneration ||
		models.WorkflowReviewWaitCursor(candidate) != wait.SourceCursor {
		resultRef := "review:updated:" + safeWorkflowReviewState(candidate.ReviewState)
		s.settleWorkflowWaitAndRelay(ctx, store, wait, models.WorkflowWaitStateReady, resultRef, time.Now().UTC())
		return
	}
	_ = store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, wait.Version)
}

func safeWorkflowReviewState(state string) string {
	switch state {
	case models.WorkflowReviewStateRequested, models.WorkflowReviewStateChangesRequested,
		models.WorkflowReviewStateApproved, models.WorkflowReviewStateBlocked:
		return state
	default:
		return "updated"
	}
}

func (s *Service) settleWorkflowWaitAndRelay(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
	state, resultRef string,
	now time.Time,
) {
	settled, changed, err := store.SettleWorkflowWait(ctx, wait.WaitID, wait.Version, state, resultRef, now)
	if err == nil && changed {
		if settled != nil {
			s.publishWorkflowCompletionChanged(ctx, settled.TaskID)
		}
		s.relayWorkflowWait(ctx, store, settled)
	}
}

func (s *Service) reconcileClaimedWorkflowWaits(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	taskID string,
	claimed []*models.WorkflowWait,
) {
	if s.githubService == nil {
		releaseWorkflowWaitEvaluations(ctx, store, claimed)
		return
	}
	syncCtx, cancel := context.WithTimeout(ctx, time.Minute)
	_, syncErr := s.githubService.TriggerPRSyncAll(syncCtx, taskID)
	cancel()
	if syncErr != nil {
		releaseWorkflowWaitEvaluations(ctx, store, claimed)
		s.logger.Warn("failed to refresh PRs for workflow waits", zap.String("task_id", taskID), zap.Error(syncErr))
		return
	}
	prsByTask, readErr := s.githubService.ListTaskPRs(ctx, []string{taskID})
	if readErr != nil {
		releaseWorkflowWaitEvaluations(ctx, store, claimed)
		s.logger.Warn("failed to read refreshed PRs for workflow waits", zap.String("task_id", taskID), zap.Error(readErr))
		return
	}
	for _, wait := range claimed {
		if settled := s.reconcileWorkflowWaitSnapshot(ctx, store, wait, prsByTask[taskID]); settled != nil {
			s.relayWorkflowWait(ctx, store, settled)
		}
	}
}

func releaseWorkflowWaitEvaluations(ctx context.Context, store workflowWaitRecoveryStore, waits []*models.WorkflowWait) {
	for _, wait := range waits {
		if wait != nil {
			_ = store.ReleaseWorkflowWaitEvaluation(ctx, wait.WaitID, wait.Version)
		}
	}
}

func (s *Service) relayReadyWorkflowWaits(ctx context.Context, store workflowWaitRecoveryStore, sessionID string) {
	waits, err := store.ListWorkflowWaitsToDispatch(ctx, time.Now().UTC(), 128)
	if err != nil {
		s.logger.Warn("failed to list settled workflow waits", zap.Error(err))
		return
	}
	for _, wait := range waits {
		if wait == nil || (sessionID != "" && wait.SessionID != sessionID) {
			continue
		}
		s.relayWorkflowWait(ctx, store, wait)
	}
}

func (s *Service) relayWorkflowWait(ctx context.Context, store workflowWaitRecoveryStore, wait *models.WorkflowWait) {
	if ctx.Err() != nil || wait == nil || s.messageQueue == nil || s.repo == nil {
		return
	}
	current, err := s.workflowWaitVisitCurrent(ctx, wait)
	if err != nil {
		s.logger.Warn("failed to verify workflow wait visit", zap.Error(err))
		return
	}
	if !current {
		_, _, _ = store.SupersedeWorkflowWait(ctx, wait.WaitID, "moved", time.Now().UTC())
		s.publishWorkflowCompletionChanged(ctx, wait.TaskID)
		steptelemetry.RecordWorkflowWake(wait.Kind, "superseded")
		return
	}
	session, ok := s.loadWorkflowWaitRelaySession(ctx, store, wait)
	if !ok {
		return
	}
	if s.sessionHasPendingClarification(ctx, session.ID) {
		return
	}
	claimed, ok, err := store.ClaimWorkflowWaitDispatch(ctx, wait.WaitID, time.Now().UTC())
	if err != nil || !ok {
		return
	}
	s.admitWorkflowWaitWake(ctx, store, claimed)
}

func (s *Service) loadWorkflowWaitRelaySession(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
) (*models.TaskSession, bool) {
	session, err := s.repo.GetTaskSession(ctx, wait.SessionID)
	if err != nil || session == nil || session.TaskID != wait.TaskID || session.QueueIncarnationID != wait.SessionIncarnationID {
		_, _ = store.AbandonWorkflowWaitDispatch(ctx, wait.WaitID, wait.Version, time.Now().UTC())
		return nil, false
	}
	if session.State == models.TaskSessionStateCompleted || session.State == models.TaskSessionStateFailed ||
		session.State == models.TaskSessionStateCancelled {
		_, _ = store.AbandonWorkflowWaitDispatch(ctx, wait.WaitID, wait.Version, time.Now().UTC())
		return nil, false
	}
	return session, true
}

func (s *Service) admitWorkflowWaitWake(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	claimed *models.WorkflowWait,
) {
	identity := messagequeue.QueueSessionIdentity{
		TaskID: claimed.TaskID, SessionID: claimed.SessionID, SessionIncarnationID: claimed.SessionIncarnationID,
	}
	queued, _, err := s.messageQueue.QueueMessageWithMetadataForSessionWithClientQueueIDInStates(
		models.WithWorkflowWaitDelivery(ctx, claimed.QueueMessageID), identity, claimed.QueueMessageID, workflowWaitWakeMessage(claimed), "",
		messagequeue.QueuedByServer, false, nil, map[string]interface{}{
			"workflow_wait_id": claimed.WaitID, "workflow_wait_settlement_id": claimed.SettlementID,
			"workflow_wait_kind": claimed.Kind,
		}, nil, externalFollowUpAllowedStates(),
	)
	if err != nil {
		if !errors.Is(err, messagequeue.ErrSessionStateNotAdmissible) {
			s.logger.Warn("failed to admit workflow wait wake",
				zap.String("wait_id", claimed.WaitID), zap.Error(err))
		}
		s.releaseWorkflowWaitDispatch(ctx, store, claimed)
		return
	}
	if queued == nil {
		s.logger.Warn("workflow wait wake admission returned no queue entry",
			zap.String("wait_id", claimed.WaitID))
		s.releaseWorkflowWaitDispatch(ctx, store, claimed)
		return
	}
	marked, err := store.MarkWorkflowWaitDispatched(ctx, claimed.WaitID, claimed.Version, time.Now().UTC())
	if err == nil && marked {
		steptelemetry.RecordWorkflowWake(claimed.Kind, "dispatched")
	}
	if err != nil || !marked {
		if _, removeErr := s.messageQueue.RemoveEntryForSession(context.WithoutCancel(ctx), identity, claimed.QueueMessageID); removeErr != nil &&
			s.logger != nil {
			s.logger.Debug("workflow wait wake was superseded before dispatch",
				zap.String("wait_id", claimed.WaitID), zap.Error(removeErr))
		}
		return
	}
	s.publishWorkflowCompletionChanged(ctx, claimed.TaskID)
	s.publishQueueStatusEventForIdentity(ctx, identity)
	s.CheckQueueAdmissionReadiness(ctx, identity)
}

func (s *Service) releaseWorkflowWaitDispatch(
	ctx context.Context,
	store workflowWaitRecoveryStore,
	wait *models.WorkflowWait,
) {
	now := time.Now().UTC()
	_ = store.ReleaseWorkflowWaitDispatch(ctx, wait.WaitID, wait.Version,
		now.Add(workflowWaitDispatchRetry), now)
}

func workflowWaitWakeMessage(wait *models.WorkflowWait) string {
	if wait.ResultRef == "timeout" {
		label := strings.TrimSpace(wait.SourceLabel)
		switch {
		case label != "":
		case wait.Kind == workflowWaitKindProcess:
			label = "the subscribed managed process"
		case wait.Kind == models.WorkflowWaitKindVerification:
			label = "the trusted verification source"
		default:
			label = "the subscribed event source"
		}
		if wait.Kind == workflowWaitKindProcess {
			return fmt.Sprintf("%s did not finish before its deadline and may still be running. Inspect the process output manually. This does not complete the workflow step.", label)
		}
		return fmt.Sprintf("The deadline for %s expired. Check the source manually. This does not complete the workflow step.", label)
	}
	if wait.Kind == workflowWaitKindProcess {
		return processWorkflowWaitWakeMessage(wait)
	}
	if wait.Kind == models.WorkflowWaitKindVerification {
		return verificationWorkflowWaitWakeMessage(wait)
	}
	label := strings.TrimSpace(wait.SourceLabel)
	if label == "" {
		label = "the subscribed event source"
	}
	switch wait.ResultRef {
	case "ci:source_changed", "review:source_changed", "verification:source_changed":
		return fmt.Sprintf("%s changed identity. Discover the current source and review it manually; no replacement was selected. This does not complete the workflow step.", label)
	case "ci:observation_budget_exhausted", "review:observation_budget_exhausted", "verification:observation_budget_exhausted":
		return fmt.Sprintf("The observer could not confirm a change for %s within its read budget. Check the current state manually. This does not complete the workflow step.", label)
	}
	if wait.Kind == workflowWaitKindReviewerReply {
		return fmt.Sprintf("The subscribed source %s changed (review state: %s). Recheck the latest review disposition and findings before taking action. This event does not complete the workflow step.",
			label, strings.TrimPrefix(wait.ResultRef, "review:updated:"))
	}
	switch wait.ResultRef {
	case "ci:updated:success", "ci:updated:failure":
		return fmt.Sprintf("%s reported %s. Check the latest run results before taking action. This event does not complete the workflow step.", label, strings.TrimPrefix(wait.ResultRef, "ci:updated:"))
	default:
		return fmt.Sprintf("Check the latest run results for %s. This event does not complete the workflow step.", label)
	}
}

// RequestWorkflowWaitDispatch retries a ready subscription after an existing
// question or owner-controlled pause is cleared.
func (s *Service) RequestWorkflowWaitDispatch(ctx context.Context, sessionID string) {
	store, ok := s.workflowWaitStore()
	if ok {
		s.relayReadyWorkflowWaits(ctx, store, sessionID)
	}
}

func (s *Service) suppressTurnCompletionForWorkflowWait(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
) bool {
	if s == nil || s.repo == nil || !workflowWaitSessionMatchesTask(session, taskID) {
		return false
	}
	turnID := workflowWaitTurnIDFromContext(ctx, taskID, session.ID)
	if turnID == "" {
		return false
	}
	reader, ok := s.repo.(workflowWaitTurnReader)
	if !ok {
		return false
	}
	found, err := reader.HasWorkflowWaitForTurn(ctx, taskID, session.ID, session.QueueIncarnationID, turnID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to read workflow wait turn disposition",
				zap.String("task_id", taskID), zap.String("session_id", session.ID), zap.Error(err))
		}
		return true
	}
	if !found {
		return false
	}
	yielder, ok := s.repo.(workflowWaitTurnYielder)
	if !ok {
		return true
	}
	found, err = yielder.YieldWorkflowWaitForTurn(ctx, taskID, session.ID,
		session.QueueIncarnationID, turnID, time.Now().UTC())
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to persist workflow wait turn disposition",
				zap.String("task_id", taskID), zap.String("session_id", session.ID), zap.Error(err))
		}
		return true
	}
	return found
}

func workflowWaitSessionMatchesTask(session *models.TaskSession, taskID string) bool {
	return session != nil && taskID != "" && session.TaskID == taskID &&
		session.ID != "" && session.QueueIncarnationID != ""
}

func workflowWaitTurnIDFromContext(ctx context.Context, taskID, sessionID string) string {
	turnID := models.WorkflowCompletionTurnIDFromContext(ctx, taskID, sessionID)
	if turnID == "" {
		if effect := workflowEffectFromContext(ctx); effect != nil && effect.TaskID == taskID && effect.SessionID == sessionID {
			turnID = effect.TurnID
		}
	}
	if turnID == "" {
		if authorization, ok := nativeAsyncStepCompletionAuthorizationFromContext(ctx); ok &&
			authorization.taskID == taskID && authorization.sessionID == sessionID {
			turnID = authorization.closedTurnID
		}
	}
	return turnID
}
