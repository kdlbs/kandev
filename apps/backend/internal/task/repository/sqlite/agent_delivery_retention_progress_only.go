package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

// agentDeliveryRetentionProgressOnlyPage carries the reader-verified discovery
// page whose every selected row is protected. The writer persists only the
// derived progress after re-reading the same page under its lock.
type agentDeliveryRetentionProgressOnlyPage struct {
	progress       agentDeliveryRetentionProgress
	selected       []agentDeliveryRetentionCandidate
	promptSelected []agentDeliveryPromptRetentionCandidate
	visit          agentDeliveryReceiptVisit
	promptWrapped  bool
	next           agentDeliveryRetentionProgress
	result         models.AgentDeliveryRetentionBatchResult
}

func newAgentDeliveryRetentionProgressOnlyPage(
	progress agentDeliveryRetentionProgress,
	selected []agentDeliveryRetentionCandidate,
	promptSelected []agentDeliveryPromptRetentionCandidate,
	candidates []agentDeliveryRetentionCandidate,
	prompts []agentDeliveryPromptRetentionCandidate,
	visit agentDeliveryReceiptVisit, promptWrapped bool,
) *agentDeliveryRetentionProgressOnlyPage {
	if !agentDeliveryRetentionCandidatesMatch(selected, candidates) ||
		!agentDeliveryRetentionPromptsMatch(promptSelected, prompts) {
		return nil
	}
	next := nextAgentDeliveryRetentionProgress(progress, selected, promptSelected, visit, promptWrapped)
	if agentDeliveryDiscoveryVector(next) == agentDeliveryDiscoveryVector(progress) {
		return nil
	}
	return &agentDeliveryRetentionProgressOnlyPage{
		progress:       progress,
		selected:       selected,
		promptSelected: promptSelected,
		visit:          visit,
		promptWrapped:  promptWrapped,
		next:           next,
		result: models.AgentDeliveryRetentionBatchResult{
			DiscoveryBefore:          agentDeliveryDiscoveryVector(progress),
			DiscoveryAfter:           agentDeliveryDiscoveryVector(next),
			DiscoveryAdvanced:        agentDeliveryDiscoveryAdvanced(progress, selected, promptSelected, visit),
			Candidates:               len(candidates) + len(prompts),
			EligibleCandidates:       0,
			OldestEligibleAgeSeconds: -1,
		},
	}
}

func agentDeliveryRetentionCandidatesMatch(
	selected, reloaded []agentDeliveryRetentionCandidate,
) bool {
	if len(selected) != len(reloaded) {
		return false
	}
	for index := range selected {
		if selected[index].event.StreamID != reloaded[index].event.StreamID ||
			selected[index].event.Sequence != reloaded[index].event.Sequence ||
			selected[index].compactionSource != reloaded[index].compactionSource ||
			selected[index].projectedAt.Valid != reloaded[index].projectedAt.Valid ||
			(selected[index].projectedAt.Valid && !selected[index].projectedAt.Time.Equal(reloaded[index].projectedAt.Time)) {
			return false
		}
	}
	return true
}

func agentDeliveryRetentionPromptsMatch(
	selected, reloaded []agentDeliveryPromptRetentionCandidate,
) bool {
	if len(selected) != len(reloaded) {
		return false
	}
	for index := range selected {
		if selected[index].submissionID != reloaded[index].submissionID {
			return false
		}
	}
	return true
}

func sameAgentDeliveryRetentionProgress(a, b agentDeliveryRetentionProgress) bool {
	if a.lastSessionID != b.lastSessionID ||
		a.eventSweepPhase != b.eventSweepPhase ||
		a.sweepPhase != b.sweepPhase ||
		a.lastStreamID != b.lastStreamID ||
		a.lastSequence != b.lastSequence ||
		a.lastSubmissionID != b.lastSubmissionID ||
		a.lastCompactionStreamID != b.lastCompactionStreamID ||
		a.lastCompactionSequence != b.lastCompactionSequence ||
		a.lastCompactionAt.Valid != b.lastCompactionAt.Valid {
		return false
	}
	return !a.lastCompactionAt.Valid || a.lastCompactionAt.Time.Equal(b.lastCompactionAt.Time)
}

// commitAgentDeliveryRetentionProgressOnly re-runs discovery under the state
// row lock and persists only the progress row when the locked page is the one
// the reader proved protected. It reports false without error when the
// observation changed, so the caller can take the ordinary full writer path
// within the remaining budget. This path mutates no delivery row, so reader
// eligibility never authorizes deletion; a row that becomes eligible after the
// reader observation is revisited when the receipt cursor wraps.
func (r *Repository) commitAgentDeliveryRetentionProgressOnly(
	ctx context.Context,
	options models.AgentDeliveryRetentionBatchOptions,
	now time.Time,
	page *agentDeliveryRetentionProgressOnlyPage,
) (models.AgentDeliveryRetentionBatchResult, bool, error) {
	if page == nil {
		return models.AgentDeliveryRetentionBatchResult{}, false, nil
	}
	if err := ctx.Err(); err != nil {
		return models.AgentDeliveryRetentionBatchResult{}, false, err
	}
	if r.agentDeliveryRetentionBeginTxHook != nil {
		r.agentDeliveryRetentionBeginTxHook()
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return models.AgentDeliveryRetentionBatchResult{}, false, fmt.Errorf("begin agent delivery retention progress batch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_delivery_retention_state SET updated_at = updated_at WHERE id = 1`); err != nil {
		return models.AgentDeliveryRetentionBatchResult{}, false, fmt.Errorf("lock agent delivery retention state: %w", err)
	}
	locked, verified, err := r.lockedAgentDeliveryProgressOnlyPage(ctx, tx, options, now, page)
	if err != nil {
		return models.AgentDeliveryRetentionBatchResult{}, false, err
	}
	if !verified {
		return models.AgentDeliveryRetentionBatchResult{}, false, nil
	}
	if err := r.writeAgentDeliveryRetentionProgress(
		ctx, tx, locked.progress, locked.selected, locked.promptSelected, now,
		locked.visit, locked.promptWrapped, locked.nextPhase,
	); err != nil {
		return models.AgentDeliveryRetentionBatchResult{}, false, err
	}
	if err := ctx.Err(); err != nil {
		return models.AgentDeliveryRetentionBatchResult{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return models.AgentDeliveryRetentionBatchResult{}, false, fmt.Errorf("commit agent delivery retention progress batch: %w", err)
	}
	return page.result, true, nil
}

type agentDeliveryRetentionLockedPage struct {
	progress       agentDeliveryRetentionProgress
	selected       []agentDeliveryRetentionCandidate
	promptSelected []agentDeliveryPromptRetentionCandidate
	visit          agentDeliveryReceiptVisit
	promptWrapped  bool
	nextPhase      string
}

func (r *Repository) lockedAgentDeliveryProgressOnlyPage(
	ctx context.Context,
	tx *sqlx.Tx,
	options models.AgentDeliveryRetentionBatchOptions,
	now time.Time,
	page *agentDeliveryRetentionProgressOnlyPage,
) (agentDeliveryRetentionLockedPage, bool, error) {
	progress, err := loadAgentDeliveryRetentionProgress(ctx, tx, r.db.Rebind)
	if err != nil {
		return agentDeliveryRetentionLockedPage{}, false, err
	}
	if !sameAgentDeliveryRetentionProgress(progress, page.progress) {
		return agentDeliveryRetentionLockedPage{}, false, nil
	}
	cutoff := now.Add(-options.PayloadGrace)
	ageCutoff := now.Add(-options.ReplayAge)
	selected, promptSelected, visit, promptWrapped, nextPhase, err := r.selectAgentDeliveryRetentionBatch(
		ctx, tx, progress, options, cutoff, ageCutoff,
	)
	if err != nil {
		return agentDeliveryRetentionLockedPage{}, false, err
	}
	if !agentDeliveryRetentionLockedPageMatches(page, selected, promptSelected, visit, promptWrapped) {
		return agentDeliveryRetentionLockedPage{}, false, nil
	}
	next := nextAgentDeliveryRetentionProgress(progress, selected, promptSelected, visit, promptWrapped)
	if !sameAgentDeliveryRetentionProgress(next, page.next) {
		return agentDeliveryRetentionLockedPage{}, false, nil
	}
	return agentDeliveryRetentionLockedPage{
		progress:       progress,
		selected:       selected,
		promptSelected: promptSelected,
		visit:          visit,
		promptWrapped:  promptWrapped,
		nextPhase:      nextPhase,
	}, true, nil
}

func agentDeliveryRetentionLockedPageMatches(
	page *agentDeliveryRetentionProgressOnlyPage,
	selected []agentDeliveryRetentionCandidate,
	promptSelected []agentDeliveryPromptRetentionCandidate,
	visit agentDeliveryReceiptVisit, promptWrapped bool,
) bool {
	if visit != page.visit || promptWrapped != page.promptWrapped {
		return false
	}
	return agentDeliveryRetentionCandidatesMatch(page.selected, selected) &&
		agentDeliveryRetentionPromptsMatch(page.promptSelected, promptSelected)
}
