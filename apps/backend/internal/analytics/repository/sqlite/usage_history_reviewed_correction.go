package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/common/usagehistory"
)

// ApplyReviewedNativeCorrectionTx applies a verified ledger correction to
// retained history and queues the affected native partitions for publication.
// The coordinator owns the transaction, proof, and ledger correction.
func ApplyReviewedNativeCorrectionTx(
	ctx context.Context, db *sqlx.DB, tx *sqlx.Tx, workspace string, entry usagecorrection.Entry, remove bool,
) error {
	r := &Repository{db: db}
	if entry.Kind == "add" && !remove {
		return r.retainReviewedAdditionTx(ctx, tx, workspace, entry)
	}
	old, err := r.loadReviewedNativeTx(ctx, tx, workspace, entry.TargetEventID)
	if err != nil {
		return err
	}
	switch {
	case remove:
		return r.removeReviewedNativeTx(ctx, tx, old)
	case entry.Kind == "move":
		return r.moveReviewedNativeTx(ctx, tx, workspace, entry, old)
	default:
		return r.adjustReviewedNativeTx(ctx, tx, entry, old)
	}
}

func (r *Repository) loadReviewedNativeTx(ctx context.Context, tx *sqlx.Tx, workspace, eventID string) (indexedObservation, error) {
	var id string
	if err := tx.GetContext(ctx, &id, tx.Rebind(`
		SELECT b.id FROM session_usage_buckets b JOIN usage_scopes s ON s.scope_id = b.scope_id
		 WHERE s.workspace_id = ? AND b.source = 'native' AND b.source_record_id = ? AND b.retired = 0`),
		workspace, eventID); err != nil {
		return indexedObservation{}, err
	}
	return r.loadIndexedObservationTx(ctx, tx, usageBucketsTable, id)
}

func reviewedNativeUsage(entry usagecorrection.Entry) usagehistory.NativeUsage {
	v := entry.After
	return usagehistory.NativeUsage{
		UsageEventID: entry.TargetEventID, TaskID: entry.TaskID, SessionID: entry.SessionID, TurnID: entry.TurnID,
		Model: entry.Model, Provider: entry.Provider, AgentClient: entry.AgentType,
		ProviderThreadID: entry.ProviderThreadID, ProviderTurnID: entry.ProviderTurnID, ProviderResponseID: entry.ProviderResponseID,
		NativeScope: entry.NativeScope, MeasurementSource: entry.MeasurementSource, UsageCompleteness: entry.UsageCompleteness,
		UsageSchemaVersion: 1, ContractVersion: 1, Estimated: entry.UsageCompleteness == "estimated",
		InputTokens: v.TokensIn, OutputTokens: &v.TokensOut, CacheReadTokens: &v.TokensCachedRead,
		CacheWriteTokens: &v.TokensCachedWrite, TotalTokens: v.TokensTotal,
		CostSubcents: v.CostSubcents, CostPresent: entry.CostSource != "unpriced", CostSource: entry.CostSource,
		PricingCatalogVersion: entry.PricingCatalogVersion, OccurredAt: entry.OccurredAt, CollectedAt: time.Now().UTC(),
	}
}

func (r *Repository) retainReviewedAdditionTx(ctx context.Context, tx *sqlx.Tx, workspace string, entry usagecorrection.Entry) error {
	if _, err := r.loadReviewedNativeTx(ctx, tx, workspace, entry.TargetEventID); !errors.Is(err, sql.ErrNoRows) {
		if err != nil {
			return err
		}
		return errors.New("retained native correction identity already exists")
	}
	native := reviewedNativeUsage(entry)
	scope, err := r.resolveNativeScopeTx(ctx, tx, native)
	if err != nil {
		return err
	}
	if scope.WorkspaceID != workspace || scope.SessionID != entry.SessionID {
		return errors.New("retained correction destination changed")
	}
	return r.persistScopedNativeUsageTx(ctx, tx, native, scope)
}

func (r *Repository) adjustReviewedNativeTx(ctx context.Context, tx *sqlx.Tx, entry usagecorrection.Entry, old indexedObservation) error {
	m := old.Measurement
	if m.TaskID != entry.TaskID || m.SessionID != entry.SessionID {
		return errors.New("retained correction owner changed")
	}
	v := entry.Before
	if valueOrZero(m.InputTokens) != v.TokensIn || valueOrZero(m.OutputTokens) != v.TokensOut ||
		valueOrZero(m.CacheReadTokens) != v.TokensCachedRead || valueOrZero(m.CacheWriteTokens) != v.TokensCachedWrite ||
		valueOrZero(m.TotalTokens) != v.TokensTotal || valueOrZero(m.CostSubcents) != v.CostSubcents {
		return errors.New("retained correction values changed")
	}
	v = entry.After
	m.InputTokens = reviewedAmount(m.InputTokens, v.TokensIn)
	m.OutputTokens = reviewedAmount(m.OutputTokens, v.TokensOut)
	m.CacheReadTokens = reviewedAmount(m.CacheReadTokens, v.TokensCachedRead)
	m.CacheWriteTokens = reviewedAmount(m.CacheWriteTokens, v.TokensCachedWrite)
	m.TotalTokens = reviewedAmount(m.TotalTokens, v.TokensTotal)
	m.CostSubcents = reviewedAmount(m.CostSubcents, v.CostSubcents)
	m.PayloadDigest = nativeUsageDigest(m)
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE session_usage_buckets SET input_tokens = ?, output_tokens = ?,
			cache_read_tokens = ?, cache_write_tokens = ?, total_tokens = ?,
			cost_subcents = ?, payload_digest = ?, revision = revision + 1
		WHERE id = ?`), m.InputTokens, m.OutputTokens, m.CacheReadTokens, m.CacheWriteTokens,
		m.TotalTokens, m.CostSubcents, m.PayloadDigest, m.ID); err != nil {
		return err
	}
	updated, err := r.loadIndexedObservationTx(ctx, tx, usageBucketsTable, m.ID)
	if err != nil {
		return err
	}
	_, err = r.recordUsageMutationTx(ctx, tx, "observation", &old, &updated)
	return err
}

func reviewedAmount(previous *int64, value int64) *int64 {
	if previous == nil && value == 0 {
		return nil
	}
	return &value
}

func (r *Repository) moveReviewedNativeTx(ctx context.Context, tx *sqlx.Tx, workspace string, entry usagecorrection.Entry, old indexedObservation) error {
	m := old.Measurement
	if m.TaskID != entry.SourceTaskID || m.SessionID != entry.SourceSessionID {
		return errors.New("retained move source changed")
	}
	native := reviewedNativeUsage(entry)
	scope, err := r.resolveNativeScopeTx(ctx, tx, native)
	if err != nil {
		return err
	}
	if scope.WorkspaceID != workspace || scope.SessionID != entry.SessionID || scope.ScopeID != m.ScopeID {
		return errors.New("retained copy cannot move to this scope")
	}
	native.OutputTokens, native.CacheReadTokens, native.CacheWriteTokens = m.OutputTokens, m.CacheReadTokens, m.CacheWriteTokens
	native.ThoughtTokens, native.ReasoningOutputTokens = m.ReasoningTokens, m.ReasoningOutputTokens
	native.ReportedTotalTokens, native.ReportedCacheWriteTokens = m.SourceTotalTokens, m.ReportedCacheWriteTokens
	native.TokenSemanticsVersion, native.ReasoningInsideOutput, native.CacheReadInsideInput =
		m.TokenSemanticsVersion, m.ReasoningInsideOutput, m.CacheReadInsideInput
	native.CostBasis, native.CostPresent = m.CostBasis, m.CostSubcents != nil
	native.CollectedAt = m.CollectedAt
	sequence, _, err := r.lockUsageProjectionScopeTx(ctx, tx, scope.ScopeID)
	if err != nil {
		return err
	}
	if err := r.removeReviewedNativeTx(ctx, tx, old); err != nil {
		return err
	}
	if err := r.persistScopedNativeUsageTx(ctx, tx, native, scope); err != nil {
		return err
	}
	return r.groupUsageOwnershipProjectionWritesTx(ctx, tx, scope.ScopeID, sequence)
}

func (r *Repository) removeReviewedNativeTx(ctx context.Context, tx *sqlx.Tx, old indexedObservation) error {
	m := old.Measurement
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM usage_live_links WHERE source_table = ? AND observation_id = ?`), usageBucketsTable, m.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM usage_work_identities WHERE scope_id = ? AND subject_id = ? AND event_id = ?`),
		m.ScopeID, m.SubjectID, m.SourceRecordID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM session_usage_buckets WHERE id = ?`), m.ID); err != nil {
		return err
	}
	_, err := r.recordUsageMutationTx(ctx, tx, "tombstone", &old, nil)
	return err
}
