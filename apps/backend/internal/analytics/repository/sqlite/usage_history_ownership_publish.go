package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/stepusage"
	"github.com/kdlbs/kandev/pluginsdk"
)

const ownershipPublishPageSize = 100
const ownershipPublishWinnerPageSize = 500
const ownershipCostCurrencyUSD = "USD"

type ownershipPublishManifest struct {
	BindingID      string `db:"binding_id"`
	SourceHandle   string `db:"source_handle"`
	Rank           int64  `db:"source_order_rank"`
	Fingerprint    string `db:"source_fingerprint"`
	Semantics      string `db:"reader_semantics_version"`
	Operation      string `db:"operation"`
	SourceRevision int64  `db:"source_revision"`
	ExpectedPrior  int64  `db:"expected_prior_source_revision"`
	DailyCoverage  string `db:"daily_coverage"`
}

type ownershipPublishWinner struct {
	ClaimID        string          `db:"claim_id"`
	IdentityKey    string          `db:"identity_key"`
	SourceHandle   string          `db:"source_handle"`
	BindingID      string          `db:"binding_id"`
	Rank           int64           `db:"source_order_rank"`
	Semantics      string          `db:"reader_semantics_version"`
	SourceRevision int64           `db:"source_revision"`
	SourceOrdinal  int64           `db:"source_ordinal"`
	KeyPresent     int             `db:"key_present"`
	KeyDigest      string          `db:"key_digest"`
	PayloadDigest  string          `db:"payload_digest"`
	Payload        string          `db:"payload"`
	DailyCoverage  string          `db:"daily_coverage"`
	SplitStamp     stepusage.Stamp `db:"-"`
}

type ownershipPublishOutput struct {
	IdentityKey    string `db:"identity_key"`
	SourceHandle   string `db:"source_handle"`
	BindingID      string `db:"binding_id"`
	SourceOrdinal  int64  `db:"source_ordinal"`
	SourceRevision int64  `db:"source_revision"`
	ItemID         string `db:"item_id"`
	PayloadDigest  string `db:"payload_digest"`
	GenerationID   string `db:"generation_id"`
}

type ownershipPublishGenerationState struct {
	Generation int64  `db:"scope_generation"`
	CurrentID  string `db:"current_generation_id"`
}

var _ interface {
	PublishUsageOwnershipGeneration(context.Context, string, string) (pluginsdk.UsageOwnershipGenerationReceiptV1, error)
} = (*Repository)(nil)

// PublishUsageOwnershipGeneration materializes the complete ownership winner
// set behind the existing projection generation, then advances the durable
// ownership pointer in the same scope transaction.
func (r *Repository) PublishUsageOwnershipGeneration(ctx context.Context, collector, generationID string) (pluginsdk.UsageOwnershipGenerationReceiptV1, error) {
	source, err := collectorSource(collector)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	defer func() { _ = tx.Rollback() }()
	receipt, err := r.publishUsageOwnershipGenerationTx(ctx, tx, source, generationID)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if err := dropUsageOwnershipPublicationTempTablesTx(ctx, tx); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if err := tx.Commit(); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	return receipt, nil
}

func (r *Repository) publishUsageOwnershipGenerationTx(ctx context.Context, tx *sqlx.Tx, source, generationID string) (pluginsdk.UsageOwnershipGenerationReceiptV1, error) {
	generation, err := r.ownershipGenerationTx(ctx, tx, source, generationID, true)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if generation.State == usageOwnershipGenerationCommitted {
		receipt, err := usageOwnershipReceiptFromRow(generation)
		if err != nil {
			return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
		}
		return receipt, nil
	}
	if generation.State != usageOwnershipGenerationSealed {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, errors.New("usage ownership generation is not sealed")
	}
	expired, err := r.usageOwnershipGenerationExpiredTx(ctx, tx, generation.GenerationID)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if expired {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, errors.New("usage ownership generation has expired")
	}
	projectionSequence, _, err := r.lockUsageProjectionScopeTx(ctx, tx, generation.ScopeID)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if _, err := r.ensureUsageOwnershipScopeStateTx(ctx, tx, generation.ScopeID); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	state, err := r.lockUsageOwnershipPublishStateTx(ctx, tx, generation.ScopeID)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	return r.publishSealedUsageOwnershipGenerationTx(ctx, tx, generation, state, projectionSequence)
}

func (r *Repository) publishSealedUsageOwnershipGenerationTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, state ownershipPublishGenerationState, projectionSequence int64) (pluginsdk.UsageOwnershipGenerationReceiptV1, error) {
	if state.Generation != generation.BaseScopeGeneration {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, errors.New("usage ownership scope generation changed")
	}
	if state.Generation == math.MaxInt64 {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, errors.New("usage ownership scope generation exhausted")
	}
	if generation.SealedManifestDigest == "" {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, errors.New("sealed usage ownership manifest is unavailable")
	}
	if err := r.revalidateUsageOwnershipPublicationTx(ctx, tx, generation); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if err := r.validateUsageOwnershipAliasClaimsTx(ctx, tx, generation); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if err := r.retireReconstructedLegacyUsageTx(ctx, tx, generation); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if generation.DeltaGeneration != 0 {
		if err := r.materializeDeltaEffectiveManifestsTx(ctx, tx, generation); err != nil {
			return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
		}
	}
	publicationGeneration := state.Generation + 1
	if err := r.publishUsageOwnershipWinnerPagesTx(ctx, tx, generation, publicationGeneration); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if err := r.groupUsageOwnershipProjectionWritesTx(ctx, tx, generation.ScopeID, projectionSequence); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	now := time.Now().UTC()
	if err := r.advanceUsageOwnershipScopeTx(ctx, tx, generation, state, publicationGeneration, now); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if generation.ReconstructLegacy != 0 {
		if err := r.promoteUsageCollectionImportSnapshotTx(ctx, tx, generation); err != nil {
			return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
		}
	}
	generation.State = usageOwnershipGenerationCommitted
	generation.PublishedScopeGeneration = sql.NullInt64{Int64: publicationGeneration, Valid: true}
	generation.UpdatedAt = now
	return usageOwnershipReceiptFromRow(generation)
}

func (r *Repository) advanceUsageOwnershipScopeTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, state ownershipPublishGenerationState, publicationGeneration int64, now time.Time) error {
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_scope_state
		SET scope_generation = ?,current_generation_id = ?,updated_at = ?
		WHERE scope_id = ? AND scope_generation = ? AND current_generation_id = ?`), publicationGeneration, generation.GenerationID, now,
		generation.ScopeID, state.Generation, state.CurrentID)
	if err != nil {
		return err
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			return err
		}
		return errors.New("usage ownership publication lost its scope compare-and-swap")
	}
	result, err = tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_generations SET state = ?,published_scope_generation = ?,updated_at = ?
		WHERE generation_id = ? AND collector = ? AND state = ? AND base_scope_generation = ?`),
		usageOwnershipGenerationCommitted, publicationGeneration, now, generation.GenerationID, generation.Collector,
		usageOwnershipGenerationSealed, generation.BaseScopeGeneration)
	if err != nil {
		return err
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			return err
		}
		return errors.New("usage ownership generation changed before publication")
	}
	return nil
}

func (r *Repository) lockUsageOwnershipPublishStateTx(ctx context.Context, tx *sqlx.Tx, scope string) (ownershipPublishGenerationState, error) {
	query := `SELECT scope_generation,current_generation_id FROM usage_ownership_scope_state WHERE scope_id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += usageForUpdate
	}
	var state ownershipPublishGenerationState
	err := tx.GetContext(ctx, &state, r.db.Rebind(query), scope)
	return state, err
}

func (r *Repository) revalidateUsageOwnershipPublicationTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	var upper int64
	err := tx.GetContext(ctx, &upper, r.db.Rebind(`SELECT upper_bound FROM usage_collection_snapshots
		WHERE snapshot_id = ? AND source = ? AND workspace_id = ? AND scope_id = ?`),
		generation.TargetSnapshotID, generation.Collector, generation.WorkspaceID, generation.ScopeID)
	if err != nil || upper != generation.SnapshotUpperBound {
		return ErrUsageNotVisible
	}
	complete, err := r.usageOwnershipSnapshotCompleteTx(ctx, tx, generation.TargetSnapshotID, generation.Collector, generation.ScopeID, generation.SnapshotUpperBound)
	if err != nil {
		return err
	}
	if !complete {
		return ErrUsageNotVisible
	}
	pages, err := r.readUsageOwnershipManifestPagesTx(ctx, tx, generation.GenerationID)
	if err != nil || int64(len(pages)) != generation.ExpectedManifestPageCount {
		return errors.New("sealed usage ownership inventory is incomplete")
	}
	digest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1(pages)
	if err != nil || ownershipHexDigest(digest) != generation.SealedManifestDigest {
		return errors.New("sealed usage ownership inventory changed")
	}
	var sources []ownershipPublishManifest
	if err := tx.SelectContext(ctx, &sources, r.db.Rebind(`SELECT binding_id,source_handle,source_order_rank,source_fingerprint,reader_semantics_version,
		operation,source_revision,expected_prior_source_revision,daily_coverage FROM usage_ownership_manifests
		WHERE generation_id = ? ORDER BY source_order_rank,binding_id`), generation.GenerationID); err != nil {
		return err
	}
	if int64(pluginsdk.CountUsageOwnershipSourceHandlesV1(pages)) != generation.ExpectedSourceCount {
		return errors.New("sealed usage ownership source count changed")
	}
	for _, manifest := range sources {
		if err := r.validateUsageOwnershipPublicationManifestTx(ctx, tx, generation, manifest); err != nil {
			return err
		}
	}
	legacyStatus, err := r.validateUsageOwnershipLegacyInventoryTx(ctx, tx, generation)
	if err != nil {
		return err
	}
	if legacyStatus != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return ErrUsageNotVisible
	}
	return nil
}

func (r *Repository) validateUsageOwnershipPublicationManifestTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, manifest ownershipPublishManifest) error {
	if manifest.SourceRevision < 1 {
		return errors.New("usage ownership source revision is invalid")
	}
	switch manifest.Operation {
	case pluginsdk.UsageOwnershipSourceReplaceV1, pluginsdk.UsageOwnershipSourceRetireV1:
		return r.validateUsageOwnershipManifestGrantTx(ctx, tx, generation, manifest)
	case pluginsdk.UsageOwnershipSourcePreserveV1:
		return r.validateUsageOwnershipPreservedManifestTx(ctx, tx, generation, manifest)
	default:
		return errors.New("usage ownership operation is not publishable")
	}
}

func (r *Repository) validateUsageOwnershipPreservedManifestTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, manifest ownershipPublishManifest) error {
	if manifest.ExpectedPrior <= 0 || manifest.ExpectedPrior != manifest.SourceRevision {
		return errors.New("preserved usage ownership revision is stale")
	}
	prior, err := r.currentOwnershipSourceManifestTx(ctx, tx, generation, manifest)
	if err != nil {
		return err
	}
	if prior.SourceRevision != manifest.SourceRevision || prior.Fingerprint != manifest.Fingerprint ||
		prior.Semantics != manifest.Semantics || prior.Operation == pluginsdk.UsageOwnershipSourceRetireV1 {
		return errors.New("preserved usage ownership metadata changed")
	}
	if manifest.BindingID == prior.BindingID && manifest.Rank == prior.Rank && manifest.DailyCoverage == "[]" {
		return nil
	}
	return r.validateUsageOwnershipMetadataRefreshTx(ctx, tx, generation, manifest)
}

func (r *Repository) currentOwnershipSourceManifestTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, manifest ownershipPublishManifest) (ownershipPublishManifest, error) {
	prior, found, err := r.usageOwnershipPriorSourceTx(ctx, tx, generation, manifest.BindingID, manifest.SourceHandle)
	if err != nil {
		return ownershipPublishManifest{}, err
	}
	if !found {
		return ownershipPublishManifest{}, errors.New("preserved usage ownership source is unavailable")
	}
	return ownershipPublishManifest{
		BindingID: prior.BindingID, SourceHandle: prior.SourceHandle, Rank: prior.SourceOrderRank,
		Fingerprint: prior.Fingerprint, Semantics: prior.Semantics, Operation: prior.Operation,
		SourceRevision: prior.Revision, DailyCoverage: prior.DailyCoverage,
	}, nil
}

func (r *Repository) validateUsageOwnershipMetadataRefreshTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, manifest ownershipPublishManifest) error {
	handle, err := parseOwnershipHandle(manifest.SourceHandle)
	if err != nil {
		return ErrUsageNotVisible
	}
	target, valid, err := r.usageOwnershipCurrentTargetTx(ctx, tx, generation, manifest.BindingID, handle)
	if err != nil {
		return err
	}
	if !valid || !ownershipSnapshotTargetIsEligible(target) {
		return ErrUsageNotVisible
	}
	return nil
}

func (r *Repository) validateUsageOwnershipManifestGrantTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, manifest ownershipPublishManifest) error {
	handle, err := parseOwnershipHandle(manifest.SourceHandle)
	if err != nil {
		return ErrUsageNotVisible
	}
	target, valid, err := r.usageOwnershipCurrentTargetTx(ctx, tx, generation, manifest.BindingID, handle)
	if err != nil {
		return err
	}
	if !valid || !target.Granted || target.ScopeStatus != usageSourceEligible {
		return ErrUsageNotVisible
	}
	return nil
}

func ownershipPublicationCandidatesCTE() string {
	return `WITH resolved_sources AS MATERIALIZED (
		SELECT m.scope_id,m.generation_id,m.binding_id,m.source_handle,m.source_order_rank,m.reader_semantics_version,m.source_revision,
			CASE WHEN m.operation = 'preserve' AND m.daily_coverage = '[]' THEN m.inherited_daily_coverage ELSE m.daily_coverage END AS daily_coverage,
			CASE WHEN m.operation = 'replace' THEN m.generation_id ELSE (
				SELECT prior.generation_id FROM usage_ownership_manifests prior
				JOIN usage_ownership_generations pg ON pg.generation_id = prior.generation_id
				WHERE prior.scope_id = m.scope_id AND prior.source_handle = m.source_handle
					AND prior.binding_id IN ` + ownershipBindingLineageSQL("m.binding_id") + `
					AND prior.source_revision = m.source_revision AND prior.operation = 'replace'
					AND pg.collector = ? AND pg.state = 'committed'
				ORDER BY pg.published_scope_generation DESC,prior.generation_id DESC LIMIT 1
			) END AS claim_generation_id
		FROM usage_ownership_manifests m
		WHERE m.generation_id = ? AND m.operation IN ('replace','preserve')
	), claim_sources AS MATERIALIZED (
		SELECT m.*, origin.binding_id AS claim_binding_id
		FROM resolved_sources m
		JOIN usage_ownership_manifests origin ON origin.generation_id=m.claim_generation_id
			AND origin.source_handle=m.source_handle AND origin.operation='replace'
			AND origin.binding_id IN ` + ownershipBindingLineageSQL("m.binding_id") + `
	), active_claims AS (
		SELECT m.scope_id,m.binding_id,m.claim_binding_id,m.source_handle,m.source_order_rank,m.reader_semantics_version,m.source_revision,m.daily_coverage,
			c.claim_id,c.generation_id AS claim_generation_id,c.source_ordinal,c.key_present,c.key_digest,c.payload_digest,c.payload
		FROM claim_sources m
		JOIN usage_ownership_claims c ON c.scope_id = m.scope_id AND c.binding_id = m.claim_binding_id AND c.source_handle = m.source_handle
			AND c.collector = ? AND c.generation_id = m.claim_generation_id
	)`
}

func ownershipPublicationCandidateArgs(generation usageOwnershipGenerationRow) []any {
	return []any{generation.Collector, generation.GenerationID, generation.Collector}
}

func (r *Repository) markUsageOwnershipClaimWinnersTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_claims SET ownership_winner=0
		WHERE scope_id=? AND collector=? AND ownership_winner=1 AND NOT EXISTS (
			SELECT 1 FROM usage_ownership_publish_winners w WHERE w.claim_id=usage_ownership_claims.claim_id)`),
		generation.ScopeID, generation.Collector); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_claims SET ownership_winner=1
		WHERE scope_id=? AND collector=? AND ownership_winner=0 AND claim_id IN (
			SELECT claim_id FROM usage_ownership_publish_winners)`), generation.ScopeID, generation.Collector); err != nil {
		return err
	}
	return nil
}

func ownershipPublicationRankedCTE() string {
	return ownershipPublicationCandidatesCTE() + `, normalized AS (
		SELECT active_claims.*,
			CASE WHEN key_present = 1 THEN 'k:' || CAST(LENGTH(reader_semantics_version) AS TEXT) || ':' || reader_semantics_version || ':' || key_digest
			ELSE 'a:' || source_handle || ':' || CAST(source_ordinal AS TEXT) END AS identity_key
		FROM active_claims
	), ranked AS (
		SELECT n.*,ROW_NUMBER() OVER (PARTITION BY n.identity_key ORDER BY n.source_order_rank,n.source_ordinal,
			CASE WHEN prior.binding_id = n.claim_binding_id AND prior.source_handle = n.source_handle AND prior.source_ordinal = n.source_ordinal THEN 0 ELSE 1 END,
			n.binding_id,n.source_handle) AS ownership_rank
		FROM normalized n LEFT JOIN usage_ownership_publish_previous_winners prior ON prior.identity_key = n.identity_key
	)`
}

func (r *Repository) populateUsageOwnershipPreviousWinnersTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	previous := `WITH normalized_previous AS (
		SELECT c.binding_id,c.source_handle,c.source_ordinal,c.source_order_rank,
			CASE WHEN c.key_present = 1 THEN 'k:' || CAST(LENGTH(c.reader_semantics_version) AS TEXT) || ':' || c.reader_semantics_version || ':' || c.key_digest
			ELSE 'a:' || c.source_handle || ':' || CAST(c.source_ordinal AS TEXT) END AS identity_key
		FROM usage_ownership_claims c WHERE c.scope_id = ? AND c.collector = ? AND c.ownership_winner = 1
	), ranked_previous AS (
		SELECT normalized_previous.*,ROW_NUMBER() OVER (PARTITION BY identity_key
			ORDER BY source_order_rank,source_ordinal,binding_id,source_handle) AS previous_rank
		FROM normalized_previous
	)
	INSERT INTO usage_ownership_publish_previous_winners(identity_key,binding_id,source_handle,source_ordinal)
	SELECT identity_key,binding_id,source_handle,source_ordinal FROM ranked_previous WHERE previous_rank = 1`
	_, err := tx.ExecContext(ctx, r.db.Rebind(previous), generation.ScopeID, generation.Collector)
	return err
}

func (r *Repository) materializeUsageOwnershipWinnersTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	if err := ensureUsageOwnershipPublicationTempTablesTx(ctx, tx); err != nil {
		return err
	}
	if err := r.populateUsageOwnershipPreviousWinnersTx(ctx, tx, generation); err != nil {
		return err
	}
	query := ownershipPublicationRankedCTE() + `
		INSERT INTO usage_ownership_publish_winners
			(claim_id,identity_key,source_handle,binding_id,source_order_rank,reader_semantics_version,source_revision,
			 source_ordinal,key_present,key_digest,payload_digest,payload,daily_coverage)
		SELECT claim_id,identity_key,source_handle,binding_id,source_order_rank,reader_semantics_version,source_revision,
			source_ordinal,key_present,key_digest,payload_digest,payload,daily_coverage
		FROM ranked WHERE ownership_rank = 1`
	_, err := tx.ExecContext(ctx, r.db.Rebind(query), ownershipPublicationCandidateArgs(generation)...)
	return err
}

func (r *Repository) materializeDeltaUsageOwnershipWinnersTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	if err := ensureUsageOwnershipPublicationTempTablesTx(ctx, tx); err != nil {
		return err
	}
	if err := r.populateUsageOwnershipPreviousWinnersTx(ctx, tx, generation); err != nil {
		return err
	}
	if err := r.populateUsageOwnershipAffectedKeysTx(ctx, tx, generation); err != nil {
		return err
	}
	insertWinners := ownershipPublicationRankedCTE() + `
		INSERT INTO usage_ownership_publish_winners
			(claim_id,identity_key,source_handle,binding_id,source_order_rank,reader_semantics_version,source_revision,
			 source_ordinal,key_present,key_digest,payload_digest,payload,daily_coverage)
		SELECT claim_id,identity_key,source_handle,binding_id,source_order_rank,reader_semantics_version,source_revision,
			source_ordinal,key_present,key_digest,payload_digest,payload,daily_coverage
		FROM ranked WHERE ownership_rank = 1
			AND identity_key IN (SELECT identity_key FROM usage_ownership_publish_affected_keys)`
	bindingKeys := ownershipPublicationRankedCTE() + `
		SELECT DISTINCT identity_key FROM ranked WHERE binding_id = ?`
	seenBindings := make(map[string]struct{})
	for {
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM usage_ownership_publish_winners`)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(insertWinners), ownershipPublicationCandidateArgs(generation)...); err != nil {
			return err
		}
		var bindings []string
		if err := tx.SelectContext(ctx, &bindings, r.db.Rebind(`SELECT DISTINCT binding_id FROM usage_ownership_publish_winners ORDER BY binding_id`)); err != nil {
			return err
		}
		addedBinding := false
		for _, binding := range bindings {
			if _, seen := seenBindings[binding]; seen || binding == "" {
				continue
			}
			seenBindings[binding] = struct{}{}
			addedBinding = true
			var keys []string
			args := append(ownershipPublicationCandidateArgs(generation), binding)
			if err := tx.SelectContext(ctx, &keys, r.db.Rebind(bindingKeys), args...); err != nil {
				return err
			}
			for _, key := range keys {
				if _, err := tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_publish_affected_keys(identity_key) VALUES (?) ON CONFLICT (identity_key) DO NOTHING`), key); err != nil {
					return err
				}
			}
		}
		if !addedBinding {
			return nil
		}
	}
}

func (r *Repository) populateUsageOwnershipAffectedKeysTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	newClaims := `INSERT INTO usage_ownership_publish_affected_keys(identity_key)
		SELECT CASE WHEN c.key_present = 1 THEN 'k:' || CAST(LENGTH(c.reader_semantics_version) AS TEXT) || ':' || c.reader_semantics_version || ':' || c.key_digest
			ELSE 'a:' || c.source_handle || ':' || CAST(c.source_ordinal AS TEXT) END
		FROM usage_ownership_claims c
		JOIN usage_ownership_manifests m ON m.generation_id = c.generation_id AND m.binding_id = c.binding_id
		WHERE c.generation_id = ? AND m.page_index >= 0
		ON CONFLICT (identity_key) DO NOTHING`
	if _, err := tx.ExecContext(ctx, r.db.Rebind(newClaims), generation.GenerationID); err != nil {
		return err
	}
	oldOutputs := `INSERT INTO usage_ownership_publish_affected_keys(identity_key)
		SELECT identity_key FROM usage_ownership_outputs
		WHERE scope_id = ? AND collector = ? AND (
			binding_id IN (SELECT binding_id FROM usage_ownership_manifests WHERE generation_id = ? AND page_index >= 0)
			OR source_handle IN (SELECT source_handle FROM usage_ownership_manifests WHERE generation_id = ? AND page_index >= 0))
		ON CONFLICT (identity_key) DO NOTHING`
	if _, err := tx.ExecContext(ctx, r.db.Rebind(oldOutputs), generation.ScopeID, generation.Collector, generation.GenerationID, generation.GenerationID); err != nil {
		return err
	}
	oldClaims := `INSERT INTO usage_ownership_publish_affected_keys(identity_key)
		SELECT DISTINCT CASE WHEN c.key_present = 1 THEN 'k:' || CAST(LENGTH(c.reader_semantics_version) AS TEXT) || ':' || c.reader_semantics_version || ':' || c.key_digest
			ELSE 'a:' || c.source_handle || ':' || CAST(c.source_ordinal AS TEXT) END
		FROM usage_ownership_claims c
		JOIN usage_ownership_manifests m ON m.generation_id = c.generation_id AND m.binding_id = c.binding_id
		JOIN usage_ownership_generations g ON g.generation_id = c.generation_id AND g.state = 'committed'
		WHERE m.scope_id = ? AND g.collector = ? AND m.operation = 'replace' AND (
			m.binding_id IN (SELECT binding_id FROM usage_ownership_manifests WHERE generation_id = ? AND page_index >= 0)
			OR m.source_handle IN (SELECT source_handle FROM usage_ownership_manifests WHERE generation_id = ? AND page_index >= 0))
		ON CONFLICT (identity_key) DO NOTHING`
	if _, err := tx.ExecContext(ctx, r.db.Rebind(oldClaims), generation.ScopeID, generation.Collector, generation.GenerationID, generation.GenerationID); err != nil {
		return err
	}
	return nil
}

func (r *Repository) readAffectedUsageOwnershipWinnerPageTx(ctx context.Context, tx *sqlx.Tx, after string, limit int) ([]ownershipPublishWinner, error) {
	query := `SELECT w.claim_id,w.identity_key,w.source_handle,w.binding_id,w.source_order_rank,w.reader_semantics_version,w.source_revision,
			w.source_ordinal,w.key_present,w.key_digest,w.payload_digest,w.payload,w.daily_coverage
		FROM usage_ownership_publish_winners w
		JOIN usage_ownership_publish_affected_keys k ON k.identity_key = w.identity_key
		WHERE w.identity_key > ? ORDER BY w.identity_key LIMIT ?`
	var winners []ownershipPublishWinner
	err := tx.SelectContext(ctx, &winners, r.db.Rebind(query), after, limit)
	return winners, err
}

func (r *Repository) markUsageOwnershipAffectedClaimWinnersTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	clear := `UPDATE usage_ownership_claims SET ownership_winner = 0
		WHERE scope_id = ? AND collector = ? AND ownership_winner = 1
			AND claim_id IN (
				SELECT c.claim_id FROM usage_ownership_claims c
				JOIN usage_ownership_publish_affected_keys k ON k.identity_key = CASE
					WHEN c.key_present = 1 THEN 'k:' || CAST(LENGTH(c.reader_semantics_version) AS TEXT) || ':' || c.reader_semantics_version || ':' || c.key_digest
					ELSE 'a:' || c.source_handle || ':' || CAST(c.source_ordinal AS TEXT) END
				WHERE c.scope_id = ? AND c.collector = ?)`
	if _, err := tx.ExecContext(ctx, r.db.Rebind(clear), generation.ScopeID, generation.Collector, generation.ScopeID, generation.Collector); err != nil {
		return err
	}
	set := `UPDATE usage_ownership_claims SET ownership_winner = 1
		WHERE scope_id = ? AND collector = ? AND ownership_winner = 0 AND claim_id IN (
			SELECT claim_id FROM usage_ownership_publish_winners)`
	_, err := tx.ExecContext(ctx, r.db.Rebind(set), generation.ScopeID, generation.Collector)
	return err
}

func ensureUsageOwnershipPublicationTempTablesTx(ctx context.Context, tx *sqlx.Tx) error {
	statements := []string{
		`CREATE TEMP TABLE IF NOT EXISTS usage_ownership_publish_previous_winners (
			identity_key TEXT PRIMARY KEY,binding_id TEXT NOT NULL,source_handle TEXT NOT NULL,source_ordinal BIGINT NOT NULL)`,
		`CREATE TEMP TABLE IF NOT EXISTS usage_ownership_publish_winners (
			claim_id TEXT NOT NULL,identity_key TEXT PRIMARY KEY,source_handle TEXT NOT NULL,binding_id TEXT NOT NULL,
			source_order_rank BIGINT NOT NULL,reader_semantics_version TEXT NOT NULL,source_revision BIGINT NOT NULL,
			source_ordinal BIGINT NOT NULL,key_present INTEGER NOT NULL,key_digest TEXT NOT NULL,payload_digest TEXT NOT NULL,
			payload TEXT NOT NULL,daily_coverage TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS idx_usage_ownership_publish_winner_claim
			ON usage_ownership_publish_winners(claim_id)`,
		`CREATE TEMP TABLE IF NOT EXISTS usage_ownership_publish_affected_keys (
			identity_key TEXT PRIMARY KEY)`,
		`DELETE FROM usage_ownership_publish_previous_winners`,
		`DELETE FROM usage_ownership_publish_winners`,
		`DELETE FROM usage_ownership_publish_affected_keys`,
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func dropUsageOwnershipPublicationTempTablesTx(ctx context.Context, tx *sqlx.Tx) error {
	for _, table := range []string{"usage_ownership_publish_winners", "usage_ownership_publish_previous_winners", "usage_ownership_publish_affected_keys"} {
		if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS `+table); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) validateUsageOwnershipAliasClaimsTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	query := ownershipPublicationCandidatesCTE() + `
		SELECT EXISTS(SELECT 1 FROM active_claims GROUP BY source_handle,source_ordinal
			HAVING COUNT(DISTINCT payload_digest) > 1 LIMIT 1)`
	var conflict bool
	if err := tx.GetContext(ctx, &conflict, r.db.Rebind(query), ownershipPublicationCandidateArgs(generation)...); err != nil {
		return err
	}
	if conflict {
		return errors.New("ownership source aliases disagree on their retained claim")
	}
	return nil
}

func (r *Repository) publishUsageOwnershipWinnerPagesTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, publishedGeneration int64) error {
	delta := generation.DeltaGeneration != 0
	if delta {
		if err := r.materializeDeltaUsageOwnershipWinnersTx(ctx, tx, generation); err != nil {
			return err
		}
	} else if err := r.materializeUsageOwnershipWinnersTx(ctx, tx, generation); err != nil {
		return err
	}
	groups := make(map[string]*ownershipUsageAggregate)
	resolver := newOwnershipSplitResolver(ctx, r, tx)
	after := ""
	for {
		var winners []ownershipPublishWinner
		var err error
		if delta {
			winners, err = r.readAffectedUsageOwnershipWinnerPageTx(ctx, tx, after, ownershipPublishWinnerPageSize)
		} else {
			winners, err = r.readUsageOwnershipWinnerPageTx(ctx, tx, generation, after, ownershipPublishWinnerPageSize)
		}
		if err != nil {
			return err
		}
		if len(winners) == 0 {
			break
		}
		for i := range winners {
			winner := winners[i]
			claim, _, err := ownershipWinnerClaimAndHandle(winner)
			if err != nil {
				return err
			}
			stamp, err := resolver.stampForWinner(winner, claim)
			if err != nil {
				return err
			}
			winner.SplitStamp = stamp
			if err := addOwnershipWinnerToAggregate(groups, winner, claim, ""); err != nil {
				return err
			}
		}
		after = winners[len(winners)-1].IdentityKey
	}
	if err := r.publishUsageOwnershipAggregatesTx(ctx, tx, generation, publishedGeneration, groups, delta); err != nil {
		return err
	}
	if delta {
		return r.markUsageOwnershipAffectedClaimWinnersTx(ctx, tx, generation)
	}
	return r.markUsageOwnershipClaimWinnersTx(ctx, tx, generation)
}

func (r *Repository) readUsageOwnershipWinnerPageTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, after string, limit int) ([]ownershipPublishWinner, error) {
	query := `SELECT claim_id,identity_key,source_handle,binding_id,source_order_rank,reader_semantics_version,source_revision,
			source_ordinal,key_present,key_digest,payload_digest,payload,daily_coverage
		FROM usage_ownership_publish_winners WHERE identity_key > ? ORDER BY identity_key LIMIT ?`
	var winners []ownershipPublishWinner
	err := tx.SelectContext(ctx, &winners, r.db.Rebind(query), after, limit)
	return winners, err
}

func ownershipWinnerClaimAndHandle(winner ownershipPublishWinner) (pluginsdk.UsageOwnershipClaimV1, []byte, error) {
	claim, err := decodeUsageOwnershipClaim(winner.Payload)
	if err != nil {
		return claim, nil, err
	}
	handle, err := parseOwnershipHandle(winner.SourceHandle)
	if err != nil || winner.SourceRevision < 1 || winner.SourceOrdinal < 0 {
		return claim, nil, errors.New("ownership winner has an invalid retained identity")
	}
	if winner.IdentityKey != ownershipOutputIdentityKey(winner.Semantics, winner.SourceHandle, winner.KeyPresent, winner.KeyDigest, winner.SourceOrdinal) {
		return claim, nil, errors.New("ownership winner identity is inconsistent")
	}
	return claim, handle, nil
}

func (r *Repository) usageOwnershipOutputByIdentityTx(ctx context.Context, tx *sqlx.Tx, scope, collector, identityKey string) (ownershipPublishOutput, bool, error) {
	var output ownershipPublishOutput
	err := tx.GetContext(ctx, &output, r.db.Rebind(`SELECT identity_key,source_handle,binding_id,source_ordinal,source_revision,item_id,payload_digest,generation_id
		FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND identity_key=?`), scope, collector, identityKey)
	if errors.Is(err, sql.ErrNoRows) {
		return ownershipPublishOutput{}, false, nil
	}
	return output, err == nil, err
}

func (r *Repository) validateUsageOwnershipOutputTargetTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, binding string, handle []byte) error {
	target, valid, err := r.usageOwnershipCurrentTargetTx(ctx, tx, generation, binding, handle)
	if err != nil {
		return err
	}
	if !valid || !target.Granted || target.ScopeStatus != usageSourceEligible {
		return ErrUsageNotVisible
	}
	return nil
}

func (r *Repository) applyUsageOwnershipOutputObservationsTx(ctx context.Context, tx *sqlx.Tx, source string, batch pluginsdk.UsageObservationBatchV1) error {
	if len(batch.Observations) == 0 {
		return nil
	}
	if err := r.lockUsageBatchScopesTx(ctx, tx, source, batch); err != nil {
		return err
	}
	result, _, err := r.applyUsageBatchTx(ctx, tx, source, batch, pluginsdk.UsageObservationBatchResultV1{
		Status: usageWriteAccepted, SupportedSchemaVersion: pluginsdk.UsageObservationSchemaVersionV2,
	}, true)
	if err != nil {
		return err
	}
	if result.Status != usageWriteAccepted {
		return ErrUsageNotVisible
	}
	for _, item := range result.Results {
		if item.Status != usageWriteAccepted && item.Status != usageWriteUnchanged {
			return ErrUsageNotVisible
		}
	}
	return nil
}

func (r *Repository) retireUnownedUsageOwnershipOutputsTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, publishedGeneration int64, activeKeys map[string]struct{}) error {
	after := ""
	for {
		query := `SELECT identity_key,source_handle,binding_id,source_ordinal,source_revision,item_id,payload_digest,generation_id
			FROM usage_ownership_outputs WHERE scope_id = ? AND collector = ? AND identity_key > ?
			ORDER BY identity_key LIMIT ?`
		args := []any{generation.ScopeID, generation.Collector, after, ownershipPublishPageSize}
		var outputs []ownershipPublishOutput
		if err := tx.SelectContext(ctx, &outputs, r.db.Rebind(query), args...); err != nil {
			return err
		}
		if len(outputs) == 0 {
			return nil
		}
		for _, output := range outputs {
			if _, present := activeKeys[output.IdentityKey]; present {
				continue
			}
			if err := r.retireUsageOwnershipOutputTx(ctx, tx, generation.Collector, generation.ScopeID, output, publishedGeneration); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM usage_ownership_outputs
				WHERE scope_id = ? AND collector = ? AND identity_key = ?`), generation.ScopeID, generation.Collector, output.IdentityKey); err != nil {
				return err
			}
		}
		after = outputs[len(outputs)-1].IdentityKey
	}
}

func (r *Repository) retireUsageOwnershipOutputTx(ctx context.Context, tx *sqlx.Tx, source, scope string, output ownershipPublishOutput, publishedGeneration int64) error {
	if err := r.deleteUsageOwnershipAggregateSplitsTx(ctx, tx, scope, source, output.ItemID); err != nil {
		return err
	}
	item, err := r.findObservationItemTx(ctx, tx, source, output.ItemID)
	if errors.Is(err, sql.ErrNoRows) || item.ScopeID != scope || item.BindingID != output.BindingID || item.Retired != 0 || item.SourceTable == "" {
		return errors.New("published ownership output is unavailable for retirement")
	}
	if err != nil {
		return err
	}
	revision := output.SourceRevision + 1
	if revision <= publishedGeneration {
		revision = publishedGeneration + 1
	}
	tombstone := pluginsdk.UsageObservationTombstoneV1{SubjectBinding: output.BindingID, ItemID: output.ItemID, Revision: revision}
	tombstone.PayloadDigest, err = tombstone.ComputePayloadDigestV1()
	if err != nil {
		return err
	}
	_, err = r.retireObservationItemTx(ctx, tx, item, tombstone.Revision, tombstone.PayloadDigest)
	return err
}

func (r *Repository) groupUsageOwnershipProjectionWritesTx(ctx context.Context, tx *sqlx.Tx, scope string, before int64) error {
	groupID := uuid.NewString()
	_, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_projection_log SET publication_group = ?
		WHERE scope_id = ? AND commit_sequence > ?`), groupID, scope, before)
	return err
}

func decodeUsageOwnershipClaim(payload string) (pluginsdk.UsageOwnershipClaimV1, error) {
	var claim pluginsdk.UsageOwnershipClaimV1
	if err := json.Unmarshal([]byte(payload), &claim); err != nil {
		return claim, errors.New("retained usage ownership claim is invalid")
	}
	return claim, nil
}

func ownershipClaimObservation(winner ownershipPublishWinner, claim pluginsdk.UsageOwnershipClaimV1, itemID string, revision int64) (pluginsdk.UsageObservationV1, error) {
	if claim.Tokens == nil && claim.Cost == nil {
		return pluginsdk.UsageObservationV1{}, errors.New("ownership claim has no usage metrics")
	}
	modelID := claim.RawModelID
	if modelID == "" {
		modelID = claim.ModelGroup
	}
	modelProvider, agentClient := claim.ModelProvider, claim.Client
	observation := pluginsdk.UsageObservationV1{
		SubjectBinding: winner.BindingID, ItemID: itemID, SourceRecordID: itemID, SourceVersion: winner.Semantics,
		Revision: revision, ModelID: stringPointer(modelID), ModelProvider: stringPointer(modelProvider),
		AgentClient: stringPointer(agentClient), Tokens: claim.Tokens,
		Quality: &pluginsdk.UsageObservationQualityV1{
			TokenCoverageComplete: claim.Tokens != nil && claim.Tokens.TotalTokens != nil,
			CostCoverageComplete:  claim.Cost != nil && claim.Cost.PriceCoverageComplete,
		},
	}
	observation.WorkIdentity = ownershipClaimWorkIdentity(winner)
	if claim.Cost != nil {
		cost, err := ownershipClaimCost(claim.Cost)
		if err != nil {
			return pluginsdk.UsageObservationV1{}, err
		}
		observation.Cost = cost
	}
	coverage, err := ownershipClaimCoverage(claim, winner.DailyCoverage)
	if err != nil {
		return pluginsdk.UsageObservationV1{}, err
	}
	observation.Coverage = coverage
	if claim.ServiceTier != nil && *claim.ServiceTier != "" {
		observation.RawSourceLabels = map[string]string{"service_tier": *claim.ServiceTier}
	}
	return observation, nil
}

func ownershipClaimWorkIdentity(winner ownershipPublishWinner) *pluginsdk.UsageWorkIdentityV1 {
	authority, workID := winner.Semantics, winner.KeyDigest
	if winner.KeyPresent == 0 {
		authority = "keyless:" + winner.Semantics
		workID = winner.SourceHandle + ":" + strconv.FormatInt(winner.SourceOrdinal, 10)
	}
	return &pluginsdk.UsageWorkIdentityV1{Scheme: "ownership_key", Authority: &authority, ID: workID}
}

func ownershipClaimCost(input *pluginsdk.UsageOwnershipCostV1) (*pluginsdk.UsageCostV1, error) {
	cost := &pluginsdk.UsageCostV1{Basis: pluginsdk.UsageCostBasisUnknown}
	if input.ExactUSD != nil {
		amount := *input.ExactUSD * 10_000
		if math.IsNaN(amount) || math.IsInf(amount, 0) || amount > math.MaxInt64 || amount < math.MinInt64 {
			return nil, errors.New("ownership claim cost exceeds retained precision")
		}
		fixed := int64(math.Round(amount))
		currency := ownershipCostCurrencyUSD
		cost.Amount, cost.Currency = &fixed, &currency
	}
	basis, provenance, err := ownershipClaimCostMetadata(input, input.ExactUSD != nil)
	if err != nil {
		return nil, err
	}
	cost.Basis, cost.PricingProvenance = basis, provenance
	return cost, nil
}

func ownershipClaimCoverage(claim pluginsdk.UsageOwnershipClaimV1, effectiveRanges string) (*pluginsdk.UsageCoverageV1, error) {
	if claim.SourceDay == nil || claim.Undated {
		return nil, nil
	}
	var ranges []pluginsdk.UsageOwnershipDayRangeV1
	if err := json.Unmarshal([]byte(effectiveRanges), &ranges); err != nil {
		return nil, errors.New("retained usage ownership coverage is invalid")
	}
	covered := false
	for _, dayRange := range ranges {
		if claim.SourceTimezone == dayRange.SourceTimezone && *claim.SourceDay >= dayRange.StartDay && *claim.SourceDay <= dayRange.EndDay {
			covered = true
			break
		}
	}
	if !covered {
		return nil, nil
	}
	location, err := time.LoadLocation(claim.SourceTimezone)
	if err != nil {
		return nil, errors.New("ownership claim source timezone is invalid")
	}
	day, err := time.ParseInLocation(time.DateOnly, *claim.SourceDay, location)
	if err != nil {
		return nil, errors.New("ownership claim source date is invalid")
	}
	start, end := day.UTC(), day.AddDate(0, 0, 1).UTC()
	startText, endText := start.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano)
	dayText, timezone := *claim.SourceDay, claim.SourceTimezone
	return &pluginsdk.UsageCoverageV1{CoverageStart: &startText, CoverageEnd: &endText, SourceDate: &dayText, SourceTimezone: &timezone}, nil
}

func stringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func ownershipOutputItemID(generationID, identityKey, sourceHandle, binding string, ordinal int64) string {
	value := "usage-ownership-output-v1\x00" + generationID + "\x00" + identityKey + "\x00" + sourceHandle + "\x00" + binding + "\x00" + strconv.FormatInt(ordinal, 10)
	digest := uuid.NewSHA1(uuid.NameSpaceURL, []byte(value)).String()
	return "ownership-v1-" + digest
}

func ownershipOutputIdentityKey(semantics, sourceHandle string, keyPresent int, keyDigest string, ordinal int64) string {
	if keyPresent != 0 {
		return "k:" + strconv.Itoa(len(semantics)) + ":" + semantics + ":" + keyDigest
	}
	return "a:" + sourceHandle + ":" + strconv.FormatInt(ordinal, 10)
}

func (r *Repository) insertOrUpdateOwnershipAggregateOutputTx(ctx context.Context, tx *sqlx.Tx, scope, collector string, output ownershipPublishOutput) error {
	_, err := tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_outputs
		(scope_id,collector,identity_key,source_handle,binding_id,source_ordinal,reader_semantics_version,key_present,key_digest,
		 source_revision,item_id,payload_digest,generation_id) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(scope_id,collector,identity_key) DO UPDATE SET source_handle=excluded.source_handle,
		 binding_id=excluded.binding_id,source_ordinal=excluded.source_ordinal,reader_semantics_version=excluded.reader_semantics_version,
		 key_present=excluded.key_present,key_digest=excluded.key_digest,source_revision=excluded.source_revision,
		 item_id=excluded.item_id,payload_digest=excluded.payload_digest,generation_id=excluded.generation_id`),
		scope, collector, output.IdentityKey, output.SourceHandle, output.BindingID, 0,
		ownershipAggregateSemantics, 1, output.IdentityKey[2:], output.SourceRevision, output.ItemID, output.PayloadDigest, output.GenerationID)
	return err
}
