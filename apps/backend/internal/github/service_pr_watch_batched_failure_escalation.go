package github

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
)

const maxBatchedFailureEscalations = 5

// Stable failure counts without active work use the longer settlement window.
const batchedFailureEscalationSuccessTTL = time.Hour

// batchedFailureConfirmationBudget bounds all confirmation reads in one phase.
const batchedFailureConfirmationBudget = 20 * time.Second

var errBatchedFailureUnconfirmed = errors.New("selected checks do not describe the batched PR head")

// batchedFailureConfirmationContext lets a confirmation finish its sequential
// requests. Non-blocking admission would defer every request after the first.
func batchedFailureConfirmationContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(withWaitingGitHubAdmission(ctx), batchedFailureConfirmationBudget)
}

type batchedFailureSignature struct {
	head     string
	failures int
	active   int
}

// Keep only the latest signature per target so an earlier settlement cannot
// cover a later recurrence of the same counters.
type batchedFailureEscalation struct {
	signature     batchedFailureSignature
	batchAt       time.Time
	attemptedAt   time.Time
	lastFullRead  time.Time
	includeCounts bool
	inFlight      bool
	succeeded     bool
}

type batchedFailureEscalationBudget struct {
	remaining int
}

func newBatchedFailureEscalationBudget() *batchedFailureEscalationBudget {
	return &batchedFailureEscalationBudget{remaining: maxBatchedFailureEscalations}
}

func (budget *batchedFailureEscalationBudget) consume() bool {
	if budget == nil || budget.remaining <= 0 {
		return false
	}
	budget.remaining--
	return true
}

func (s *Service) pruneBatchedFailureEscalations(now time.Time) {
	s.prFailureEscalationMu.Lock()
	defer s.prFailureEscalationMu.Unlock()
	for key, record := range s.prFailureEscalations {
		if !record.inFlight && now.Sub(record.batchAt) >= batchedFailureEscalationSuccessTTL {
			delete(s.prFailureEscalations, key)
		}
	}
}

type batchedFailureRead struct {
	key           string
	status        *PRStatus
	includeCounts bool
	fetch         func() (*PRStatus, error)
	stored        func() *CheckDisplayObservation
}

func (s *Service) claimBatchedFailureEscalation(
	read batchedFailureRead, signature batchedFailureSignature, observedAt, now time.Time, budget *batchedFailureEscalationBudget,
) (*batchedFailureEscalation, bool) {
	s.prFailureEscalationMu.Lock()
	defer s.prFailureEscalationMu.Unlock()
	record := s.prFailureEscalations[read.key]
	if record != nil && observedAt.Before(record.batchAt) {
		return nil, false
	}
	if record == nil || record.signature != signature {
		record = nextBatchedFailureEscalation(record, signature)
		s.prFailureEscalations[read.key] = record
	}
	record.batchAt = observedAt
	includeCounts := read.includeCounts && now.Sub(record.lastFullRead) >= batchedFailureEscalationSuccessTTL
	if record.inFlight || record.withinRetryWindow(now, includeCounts) || !budget.consume() {
		return nil, record.succeeded
	}
	attempt := *record
	attempt.attemptedAt = now
	attempt.includeCounts = includeCounts
	attempt.inFlight = true
	attempt.succeeded = false
	s.prFailureEscalations[read.key] = &attempt
	return &attempt, false
}

func (r *batchedFailureEscalation) withinRetryWindow(now time.Time, includeCounts bool) bool {
	if r.attemptedAt.IsZero() {
		return false
	}
	if !r.succeeded || r.signature.active > 0 {
		return now.Sub(r.attemptedAt) < PRSyncFreshnessWindow
	}
	return !includeCounts && now.Sub(r.attemptedAt) < batchedFailureEscalationSuccessTTL
}

func nextBatchedFailureEscalation(previous *batchedFailureEscalation, signature batchedFailureSignature) *batchedFailureEscalation {
	next := &batchedFailureEscalation{signature: signature}
	if previous != nil && previous.signature.head == signature.head && previous.signature.failures == signature.failures {
		next.lastFullRead = previous.lastFullRead
	}
	return next
}

func (s *Service) finishBatchedFailureEscalation(key string, attempt *batchedFailureEscalation, succeeded bool) bool {
	s.prFailureEscalationMu.Lock()
	defer s.prFailureEscalationMu.Unlock()
	if s.prFailureEscalations[key] != attempt {
		return false
	}
	attempt.inFlight = false
	attempt.succeeded = succeeded
	if succeeded && attempt.includeCounts {
		attempt.lastFullRead = attempt.attemptedAt
	}
	return succeeded
}

func (s *Service) clearBatchedFailureEscalation(key string, observedAt time.Time) {
	s.prFailureEscalationMu.Lock()
	defer s.prFailureEscalationMu.Unlock()
	if record := s.prFailureEscalations[key]; record != nil && !observedAt.Before(record.batchAt) {
		delete(s.prFailureEscalations, key)
	}
}

func batchedWatchFailureKey(cacheScope string, watch *PRWatch) string {
	return scopedCacheKey(cacheScope, "watch:"+watch.ID)
}

func (s *Service) batchedFailureAttemptTimes(keys []string) map[string]time.Time {
	out := make(map[string]time.Time, len(keys))
	s.prFailureEscalationMu.Lock()
	defer s.prFailureEscalationMu.Unlock()
	for _, key := range keys {
		if record := s.prFailureEscalations[key]; record != nil {
			out[key] = record.attemptedAt
		}
	}
	return out
}

func rollupFailureSignature(status *PRStatus, display *CheckDisplayObservation) batchedFailureSignature {
	active := -1
	if display.rollupActiveRecords != nil {
		active = *display.rollupActiveRecords
	}
	return batchedFailureSignature{head: status.PR.HeadSHA, failures: display.FailureRecords, active: active}
}

func (sig batchedFailureSignature) canValidate(state string, includeCounts bool) bool {
	return state == prStateOpen && sig.head != "" && sig.failures > 0 && (includeCounts || sig.active > 0)
}

// splitBatchedFailureGroups separates groups that may need a confirmation read
// so waiting for one cannot withhold a finished update for another PR.
func splitBatchedFailureGroups(
	groups []*prWatchBatchGroup, statuses *batchedWatchStatuses,
) (settled, unconfirmed []*prWatchBatchGroup) {
	for _, group := range groups {
		status := statuses.byKey[prStatusCacheKey(group.target.Owner, group.target.Repo, group.target.PRNumber)]
		if needsBatchedFailureConfirmation(status, true) {
			unconfirmed = append(unconfirmed, group)
			continue
		}
		settled = append(settled, group)
	}
	return settled, unconfirmed
}

func needsBatchedFailureConfirmation(status *PRStatus, includeCounts bool) bool {
	display := statusCheckDisplayObservation(status)
	if display == nil || display.Source != checkDisplaySourceRollup || status.PR == nil {
		return false
	}
	return rollupFailureSignature(status, display).canValidate(
		status.PR.State, includeCounts && display.State == checkConclusionFail,
	)
}

func (s *Service) escalateBatchedFailure(
	ctx context.Context, req batchedPRWatchSync, group *prWatchBatchGroup, statuses *batchedWatchStatuses,
	now time.Time, budget *batchedFailureEscalationBudget,
) {
	watch := group.representative
	if watch == nil || watch.ID == "" {
		return
	}
	statusKey := prStatusCacheKey(group.target.Owner, group.target.Repo, group.target.PRNumber)
	status := statuses.byKey[statusKey]
	s.confirmBatchedFailureDisplay(ctx, batchedFailureRead{
		key: batchedWatchFailureKey(req.cacheScope, watch), status: status, includeCounts: true,
		fetch: func() (*PRStatus, error) {
			selected, _, err := s.checkPRWatchWithClient(ctx, req.client, req.cacheScope, watch)
			return selected, err
		},
		stored: func() *CheckDisplayObservation {
			return s.storedEscalationDisplay(req.ctx, watch, status.PR.HeadSHA)
		},
	}, now, budget)
}

func (s *Service) confirmBatchedFailureDisplay(
	ctx context.Context, read batchedFailureRead, now time.Time, budget *batchedFailureEscalationBudget,
) {
	status := read.status
	display := statusCheckDisplayObservation(status)
	if display == nil || display.Source != checkDisplaySourceRollup || status.PR == nil {
		return
	}
	signature := rollupFailureSignature(status, display)
	read.includeCounts = read.includeCounts && display.State == checkConclusionFail
	if !signature.canValidate(status.PR.State, read.includeCounts) {
		s.clearBatchedFailureEscalation(read.key, display.ObservedAt)
		return
	}
	if ctx.Err() != nil {
		budget.remaining = 0
	}
	attempt, reuse := s.claimBatchedFailureEscalation(read, signature, display.ObservedAt, now, budget)
	if attempt == nil {
		if reuse {
			if previous := read.stored(); previous != nil {
				status.CheckDisplay = preserveCoveredCheckDisplay(previous, display)
			}
		}
		return
	}
	selected, observed, err := read.confirmSelection(ctx, signature.head, attempt.includeCounts)
	if err != nil {
		s.logger.Debug("PR check confirmation did not complete",
			zap.String("owner", status.PR.RepoOwner), zap.String("repo", status.PR.RepoName),
			zap.Int("pr_number", status.PR.Number), zap.Error(err))
	}
	if !s.finishBatchedFailureEscalation(read.key, attempt, observed != nil) {
		return
	}
	if attempt.includeCounts {
		applySelectedBatchedCheckEvidence(status, selected)
	} else {
		status.CheckDisplay = observed
	}
}

// confirmSelection rejects a result that outlived ctx even without an error. A
// status read drops Actions errors, and without that evidence a superseded
// failure looks current, so a result without workflow evidence is not settled.
func (read batchedFailureRead) confirmSelection(
	ctx context.Context, head string, includeCounts bool,
) (*PRStatus, *CheckDisplayObservation, error) {
	selected, err := read.fetch()
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return nil, nil, err
	}
	if selected == nil || selected.PR == nil || selected.PR.HeadSHA != head || !hasWorkflowEvidence(selected) {
		return nil, nil, errBatchedFailureUnconfirmed
	}
	observed := statusCheckDisplayObservation(selected)
	if observed == nil || !includeCounts && observed.Source != checkDisplaySourceSelected {
		return nil, nil, errBatchedFailureUnconfirmed
	}
	return selected, observed, nil
}

// hasWorkflowEvidence reports whether the Actions runs read behind the
// selection succeeded. Unknown attention means the runs or their jobs were not
// read, so the selection may still count superseded runs.
func hasWorkflowEvidence(status *PRStatus) bool {
	return status.WorkflowAttention != nil && status.WorkflowAttention.State != WorkflowAttentionUnknown
}

// A full check read updates check fields while the batch still owns the
// current merge queue and review-thread observations.
func applySelectedBatchedCheckEvidence(target, selected *PRStatus) {
	target.ChecksState = selected.ChecksState
	target.ChecksObservedNone = selected.ChecksObservedNone
	target.ChecksTotal = selected.ChecksTotal
	target.ChecksPassing = selected.ChecksPassing
	target.CheckSummary = selected.CheckSummary
	target.CheckDisplay = selected.CheckDisplay
	target.ChecksPopulated = selected.ChecksPopulated
}

func (s *Service) storedEscalationDisplay(
	ctx context.Context, watch *PRWatch, headSHA string,
) *CheckDisplayObservation {
	taskID := s.resolveEffectiveAssociationTaskIDForSession(
		ctx, watch.SessionID, watch.TaskID, watch.RepositoryID,
	)
	if taskID == "" {
		return nil
	}
	taskPR, err := s.store.GetTaskPRByRepoAndNumber(ctx, taskID, watch.RepositoryID, watch.PRNumber)
	if err != nil || taskPR == nil || taskPR.HeadSHA != headSHA {
		return nil
	}
	return storedCheckDisplay(taskPR.CheckSummary, headSHA)
}
