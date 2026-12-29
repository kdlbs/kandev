package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

// agentDeliveryRetentionPreflight captures the verified reader observation
// that lets the writer choose between an idle return, a progress-only commit,
// and the ordinary full eligibility proof.
type agentDeliveryRetentionPreflight struct {
	result       models.AgentDeliveryRetentionBatchResult
	idle         bool
	progressOnly *agentDeliveryRetentionProgressOnlyPage
}

// preflightAgentDeliveryRetentionBatch evaluates the same discovery, reload,
// and eligibility rules as the writer path on the read-only pool. It reports
// idle only when no compaction, prompt, or receipt expiry is eligible and the
// persisted discovery vector does not move. A receipt sweep that visits every
// stream in one batch ends at the reset cursor, so it needs no writer.
func (r *Repository) preflightAgentDeliveryRetentionBatch(
	ctx context.Context,
	options models.AgentDeliveryRetentionBatchOptions,
	now time.Time,
) (agentDeliveryRetentionPreflight, error) {
	reader := r.ro
	if reader == nil {
		reader = r.db
	}
	tx, err := reader.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return agentDeliveryRetentionPreflight{}, fmt.Errorf("begin agent delivery retention preflight: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	progress, err := loadAgentDeliveryRetentionProgress(ctx, tx, r.db.Rebind)
	if err != nil {
		return agentDeliveryRetentionPreflight{}, err
	}
	cutoff := now.Add(-options.PayloadGrace)
	ageCutoff := now.Add(-options.ReplayAge)
	selected, promptSelected, visit, promptWrapped, _, err := r.selectAgentDeliveryRetentionBatch(
		ctx, tx, progress, options, cutoff, ageCutoff,
	)
	if err != nil {
		return agentDeliveryRetentionPreflight{}, err
	}
	eventByteLimit := options.MaxPayloadBytes - promptRetentionPayloadBytes(promptSelected)
	if eventByteLimit < 0 {
		eventByteLimit = 0
	}
	candidates, err := r.reloadAgentDeliverySelectedCandidatesReadOnly(ctx, tx, selected, eventByteLimit, cutoff)
	if err != nil {
		return agentDeliveryRetentionPreflight{}, err
	}
	prompts, err := r.reloadAgentDeliveryPromptRetentionCandidates(ctx, tx, promptSelected, cutoff)
	if err != nil {
		return agentDeliveryRetentionPreflight{}, err
	}
	previous := agentDeliveryDiscoveryVector(progress)
	next := agentDeliveryDiscoveryVector(nextAgentDeliveryRetentionProgress(progress, candidates, prompts, visit, promptWrapped))
	shouldWrite, pageActionable, err := r.agentDeliveryRetentionPreflightShouldWrite(
		ctx, tx, progress, options, now, cutoff, ageCutoff,
		previous, next, candidates, prompts, eventByteLimit,
	)
	if err != nil {
		return agentDeliveryRetentionPreflight{}, err
	}
	if !shouldWrite {
		discovery := agentDeliveryDiscoveryVector(progress)
		return agentDeliveryRetentionPreflight{
			result: models.AgentDeliveryRetentionBatchResult{
				DiscoveryBefore:          discovery,
				DiscoveryAfter:           discovery,
				Candidates:               len(candidates) + len(prompts),
				EligibleCandidates:       0,
				OldestEligibleAgeSeconds: -1,
			},
			idle: true,
		}, nil
	}
	if pageActionable {
		return agentDeliveryRetentionPreflight{}, nil
	}
	return agentDeliveryRetentionPreflight{
		progressOnly: newAgentDeliveryRetentionProgressOnlyPage(
			progress, selected, promptSelected, candidates, prompts, visit, promptWrapped,
		),
	}, nil
}

func (r *Repository) agentDeliveryRetentionPreflightShouldWrite(
	ctx context.Context,
	tx *sqlx.Tx,
	progress agentDeliveryRetentionProgress,
	options models.AgentDeliveryRetentionBatchOptions,
	now, cutoff, ageCutoff time.Time,
	previous, next models.AgentDeliveryRetentionDiscovery,
	candidates []agentDeliveryRetentionCandidate,
	prompts []agentDeliveryPromptRetentionCandidate,
	eventByteLimit int64,
) (bool, bool, error) {
	if next != previous {
		actionable, err := r.agentDeliveryRetentionPageActionable(
			ctx, candidates, prompts, now, options, eventByteLimit,
		)
		return true, actionable, err
	}
	actionable, err := r.agentDeliveryRetentionPreflightActionable(
		ctx, tx, progress, options, now, cutoff, ageCutoff, candidates, prompts, eventByteLimit,
	)
	return actionable, actionable, err
}

func (r *Repository) agentDeliveryRetentionPageActionable(
	ctx context.Context,
	candidates []agentDeliveryRetentionCandidate,
	prompts []agentDeliveryPromptRetentionCandidate,
	now time.Time,
	options models.AgentDeliveryRetentionBatchOptions,
	eventByteLimit int64,
) (bool, error) {
	compactionResult := models.AgentDeliveryRetentionBatchResult{}
	compact, err := agentDeliveryCandidatesForCompaction(ctx, candidates, eventByteLimit, &compactionResult)
	if err != nil {
		return false, err
	}
	if len(compact) > 0 {
		return true, nil
	}
	if agentDeliveryRetentionHasExpiry(candidates, newAgentDeliveryExpiryWindow(options, now)) {
		return true, nil
	}
	return agentDeliveryRetentionHasPrunablePrompt(prompts, options.MaxPayloadBytes, compactionResult.PayloadBytesRead), nil
}

func (r *Repository) agentDeliveryRetentionPreflightActionable(
	ctx context.Context,
	tx *sqlx.Tx,
	progress agentDeliveryRetentionProgress,
	options models.AgentDeliveryRetentionBatchOptions,
	now, cutoff, ageCutoff time.Time,
	candidates []agentDeliveryRetentionCandidate,
	prompts []agentDeliveryPromptRetentionCandidate,
	eventByteLimit int64,
) (bool, error) {
	actionable, err := r.agentDeliveryRetentionPageActionable(
		ctx, candidates, prompts, now, options, eventByteLimit,
	)
	if err != nil || actionable {
		return actionable, err
	}
	return r.agentDeliveryRetentionSupplementalActionable(
		ctx, tx, progress, options, now, cutoff, ageCutoff,
	)
}

// agentDeliveryRetentionSupplementalActionable evaluates each source with its
// own full candidate budget. The active sweep phase can allocate the whole
// budget to one source; without this check an idle fast path would never toggle
// the phase and could starve the other source indefinitely.
func (r *Repository) agentDeliveryRetentionSupplementalActionable(
	ctx context.Context,
	tx *sqlx.Tx,
	progress agentDeliveryRetentionProgress,
	options models.AgentDeliveryRetentionBatchOptions,
	now, cutoff, ageCutoff time.Time,
) (bool, error) {
	compactionSelected, err := r.selectAgentDeliveryCompactionCandidates(
		ctx, tx, progress, options.MaxCandidates, cutoff,
	)
	if err != nil {
		return false, err
	}
	compactionReloaded, err := r.reloadAgentDeliverySelectedCandidatesReadOnly(
		ctx, tx, compactionSelected, options.MaxPayloadBytes, cutoff,
	)
	if err != nil {
		return false, err
	}
	compactionResult := models.AgentDeliveryRetentionBatchResult{}
	compact, err := agentDeliveryCandidatesForCompaction(ctx, compactionReloaded, options.MaxPayloadBytes, &compactionResult)
	if err != nil {
		return false, err
	}
	if len(compact) > 0 {
		return true, nil
	}

	receiptsSelected, visit, err := r.selectAgentDeliveryReceiptCandidates(
		ctx, tx, progress, options.MaxCandidates, ageCutoff, options.ReplayEvents,
	)
	if err != nil {
		return false, err
	}
	// A writer must toggle the source phase before this visit can be persisted.
	if visit.streamID != progress.lastStreamID {
		return true, nil
	}
	receiptsReloaded, err := r.reloadAgentDeliverySelectedCandidatesReadOnly(
		ctx, tx, receiptsSelected, options.MaxPayloadBytes, cutoff,
	)
	if err != nil {
		return false, err
	}
	if agentDeliveryRetentionHasExpiry(receiptsReloaded, newAgentDeliveryExpiryWindow(options, now)) {
		return true, nil
	}

	promptsSelected, _, err := r.selectAgentDeliveryPromptRetentionCandidates(
		ctx, tx, progress.lastSubmissionID, options.MaxCandidates, options.MaxPayloadBytes, cutoff,
	)
	if err != nil {
		return false, err
	}
	promptsReloaded, err := r.reloadAgentDeliveryPromptRetentionCandidates(ctx, tx, promptsSelected, cutoff)
	if err != nil {
		return false, err
	}
	// A prompt-first pass starts with a fresh byte budget, so only the
	// per-prompt ceiling matters for starvation detection here.
	return agentDeliveryRetentionHasPrunablePrompt(promptsReloaded, options.MaxPayloadBytes, 0), nil
}

func agentDeliveryRetentionHasExpiry(candidates []agentDeliveryRetentionCandidate, window agentDeliveryExpiryWindow) bool {
	for _, group := range retentionCandidateStreamGroups(candidates) {
		if planAgentDeliveryStreamExpiry(group, window).advances(group[0].retiredSequence) {
			return true
		}
	}
	return false
}

func agentDeliveryRetentionHasPrunablePrompt(
	prompts []agentDeliveryPromptRetentionCandidate,
	byteLimit, usedBytes int64,
) bool {
	for _, candidate := range prompts {
		if !candidate.canPrune || candidate.payloadLength <= 0 || candidate.payloadLength > byteLimit-usedBytes {
			continue
		}
		if candidate.payloadBytes != 0 && candidate.payloadBytes != candidate.payloadLength {
			continue
		}
		return true
	}
	return false
}
