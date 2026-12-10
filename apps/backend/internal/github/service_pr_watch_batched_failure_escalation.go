package github

import (
	"context"
	"fmt"
	"time"
)

// maxBatchedFailureEscalations bounds full status reads caused by uncovered
// rollup failures in one workspace cycle. Covered failures never escalate, so
// this only limits evidence that has no settled selected sample yet.
const maxBatchedFailureEscalations = 5

// batchedFailureEscalationSuccessTTL keeps a completed escalation's throttle
// entry for one head and failure count. A selection can count fewer records
// than the rollup after provider-level deduplication, so the same count must
// not repeat a full read every freshness window.
const batchedFailureEscalationSuccessTTL = time.Hour

// batchedFailureEscalation records the last attempt for one watch, head, and
// rollup failure count. Failed attempts retry after the freshness window;
// successful ones wait for the long TTL.
type batchedFailureEscalation struct {
	observedAt time.Time
	succeeded  bool
}

// batchedFailureEscalationBudget is shared by one numbered batch phase.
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

// pruneBatchedFailureEscalations drops throttle entries older than the success
// TTL at the start of a cycle so watch/head churn stays bounded.
func (s *Service) pruneBatchedFailureEscalations(now time.Time) {
	if s == nil {
		return
	}
	s.prFailureEscalationMu.Lock()
	defer s.prFailureEscalationMu.Unlock()
	for key, record := range s.prFailureEscalations {
		if now.Sub(record.observedAt) >= batchedFailureEscalationSuccessTTL {
			delete(s.prFailureEscalations, key)
		}
	}
}

// claimBatchedFailureEscalation reserves one escalation for a watch, head, and
// failure count. A failed attempt is retryable after the freshness window; a
// successful one only after the long TTL.
func (s *Service) claimBatchedFailureEscalation(key string, now time.Time) bool {
	if s == nil || key == "" {
		return false
	}
	s.prFailureEscalationMu.Lock()
	defer s.prFailureEscalationMu.Unlock()
	if record, ok := s.prFailureEscalations[key]; ok {
		ttl := PRSyncFreshnessWindow
		if record.succeeded {
			ttl = batchedFailureEscalationSuccessTTL
		}
		if now.Sub(record.observedAt) < ttl {
			return false
		}
	}
	if s.prFailureEscalations == nil {
		s.prFailureEscalations = make(map[string]batchedFailureEscalation)
	}
	s.prFailureEscalations[key] = batchedFailureEscalation{observedAt: now}
	return true
}

// markBatchedFailureEscalationSucceeded holds the completed key for the long
// TTL so a settled count is not re-read every freshness window.
func (s *Service) markBatchedFailureEscalationSucceeded(key string, now time.Time) {
	if s == nil || key == "" {
		return
	}
	s.prFailureEscalationMu.Lock()
	defer s.prFailureEscalationMu.Unlock()
	if s.prFailureEscalations == nil {
		s.prFailureEscalations = make(map[string]batchedFailureEscalation)
	}
	record := s.prFailureEscalations[key]
	record.observedAt = now
	record.succeeded = true
	s.prFailureEscalations[key] = record
}

func batchedFailureEscalationKey(watchID, headSHA string, failureRecords int) string {
	return fmt.Sprintf("%s|%s|%d", watchID, headSHA, failureRecords)
}

// batchedFailureEscalationSettled reports whether this watch, head, and rollup
// failure count already completed a full status read inside the success TTL.
func (s *Service) batchedFailureEscalationSettled(key string, now time.Time) bool {
	if s == nil || key == "" {
		return false
	}
	s.prFailureEscalationMu.Lock()
	defer s.prFailureEscalationMu.Unlock()
	record, ok := s.prFailureEscalations[key]
	return ok && record.succeeded && now.Sub(record.observedAt) < batchedFailureEscalationSuccessTTL
}

// preserveSettledBatchedFailureDisplay keeps the evidence from a completed
// escalation. A later identical rollup count must not overwrite it just because
// the selected read legitimately counted fewer records after provider-level
// deduplication.
func preserveSettledBatchedFailureDisplay(status *PRStatus, previous *CheckDisplayObservation) {
	if status == nil || previous == nil {
		return
	}
	status.CheckDisplay = cloneCheckDisplayObservation(previous)
}

// escalatableBatchedFailure resolves the watch and batch status an escalation
// would replace. A nil status means there is nothing to escalate. Budget is
// checked on the read path so a settled display is preserved even when the
// cycle has no reads left.
func escalatableBatchedFailure(
	group *prWatchBatchGroup, statuses *batchedWatchStatuses,
) (*PRWatch, *PRStatus) {
	if group == nil || group.representative == nil || statuses == nil {
		return nil, nil
	}
	statusKey := prStatusCacheKey(group.target.Owner, group.target.Repo, group.target.PRNumber)
	status := statuses.byKey[statusKey]
	if status == nil || status.PR == nil || group.representative.ID == "" ||
		status.PR.HeadSHA == "" {
		return nil, nil
	}
	return group.representative, status
}

// escalateBatchedFailure replaces a rollup failure with the selected check
// evidence of the same watch. A skipped, deferred, or failed read leaves the
// rollup status in place, which keeps the previous behavior for that cycle.
// A rollup failure without counters carries no usable evidence, so it is only
// persisted and never escalates. A completed read settles the watch, head, and
// rollup count for the success TTL, so identical rollups reuse that evidence.
func (s *Service) escalateBatchedFailure(
	req batchedPRWatchSync, group *prWatchBatchGroup, statuses *batchedWatchStatuses,
	now time.Time, budget *batchedFailureEscalationBudget,
) {
	watch, status := escalatableBatchedFailure(group, statuses)
	if status == nil {
		return
	}
	display := statusCheckDisplayObservation(status)
	if display == nil || display.State != checkConclusionFail || display.FailureRecords <= 0 {
		return
	}
	headSHA := status.PR.HeadSHA
	key := batchedFailureEscalationKey(watch.ID, headSHA, display.FailureRecords)
	if s.batchedFailureEscalationSettled(key, now) {
		preserveSettledBatchedFailureDisplay(status, s.storedEscalationDisplay(req.ctx, watch, headSHA))
		return
	}
	if budget == nil || budget.remaining <= 0 {
		return
	}
	if !s.claimBatchedFailureEscalation(key, now) || !budget.consume() {
		return
	}
	selected, _, err := s.checkPRWatchWithClient(req.ctx, req.client, req.cacheScope, watch)
	if err != nil || selected == nil || selected.PR == nil || selected.PR.HeadSHA != headSHA {
		return
	}
	s.markBatchedFailureEscalationSucceeded(key, now)
	applySelectedBatchedCheckEvidence(status, selected)
}

// applySelectedBatchedCheckEvidence copies the selected check result onto the
// batch status. The selected read does not observe merge-queue entries or
// review-thread state, so replacing the whole status would erase fields the
// batch just observed.
func applySelectedBatchedCheckEvidence(target, selected *PRStatus) {
	if target == nil || selected == nil {
		return
	}
	target.ChecksState = selected.ChecksState
	target.ChecksObservedNone = selected.ChecksObservedNone
	target.ChecksTotal = selected.ChecksTotal
	target.ChecksPassing = selected.ChecksPassing
	target.CheckSummary = selected.CheckSummary
	target.CheckDisplay = selected.CheckDisplay
	target.ChecksPopulated = selected.ChecksPopulated
}

// storedEscalationDisplay reads the persisted same-head display sample for one
// watch. A missing row or a different head never covers rollup evidence.
func (s *Service) storedEscalationDisplay(
	ctx context.Context, watch *PRWatch, headSHA string,
) *CheckDisplayObservation {
	if s == nil || s.store == nil || watch == nil || headSHA == "" {
		return nil
	}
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
