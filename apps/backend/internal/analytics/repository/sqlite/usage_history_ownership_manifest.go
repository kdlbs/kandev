package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/pluginsdk"
)

func (r *Repository) StageUsageOwnershipManifestPage(ctx context.Context, collector string, page pluginsdk.UsageOwnershipManifestPageV1) (pluginsdk.UsageOwnershipManifestPageResultV1, error) {
	source, err := collectorSource(collector)
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	digest, err := page.ComputeDigestV1()
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	if !usageOwnershipGenerationIDValid(page.GenerationID) {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, errors.New("invalid usage ownership generation id")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	defer func() { _ = tx.Rollback() }()
	generation, err := r.ownershipGenerationTx(ctx, tx, source, page.GenerationID, true)
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	result, err := r.stageUsageOwnershipManifestPageTx(ctx, tx, generation, page, digest)
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	if err := tx.Commit(); err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	return result, nil
}

type usageOwnershipPreparedManifestSource struct {
	entry                  pluginsdk.UsageOwnershipSourceManifestV1
	pageOrdinal            int64
	sourceRevision         int64
	receivedClaims         int64
	receivedChunks         int64
	dailyCoverage          string
	inheritedDailyCoverage string
}

func (r *Repository) stageUsageOwnershipManifestPageTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, page pluginsdk.UsageOwnershipManifestPageV1, digest []byte) (pluginsdk.UsageOwnershipManifestPageResultV1, error) {
	if page.PageIndex < pluginsdk.UsageOwnershipMaxManifestPagesV1 {
		if result, found, err := r.usageOwnershipManifestPageReplayTx(ctx, tx, generation.GenerationID, page.PageIndex, ownershipHexDigest(digest)); err != nil {
			return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
		} else if found {
			return result, nil
		}
	}
	status, err := r.validateUsageOwnershipManifestPageStartTx(ctx, tx, generation, page)
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	if status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return usageOwnershipManifestPageResult(status, page.PageIndex), nil
	}
	pageDigest := ownershipHexDigest(digest)
	pageBytes, err := ownershipEncodedByteCount(page)
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	pageBytes += int64(len(digest))
	prepared, status, inheritedBytes, err := r.prepareUsageOwnershipManifestSourcesTx(ctx, tx, generation, page)
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	if status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return usageOwnershipManifestPageResult(status, page.PageIndex), nil
	}
	pageBytes += inheritedBytes
	if generation.ByteCount+pageBytes > int64(pluginsdk.UsageOwnershipMaxGenerationBytesV1) {
		return usageOwnershipManifestPageResult(pluginsdk.UsageOwnershipStatusGenerationOverflowV1, page.PageIndex), nil
	}
	for _, row := range prepared {
		if err := r.insertUsageOwnershipManifestSourceTx(ctx, tx, generation, page, row); err != nil {
			if isUsageOwnershipUniqueViolation(err) {
				return usageOwnershipManifestPageResult(pluginsdk.UsageOwnershipStatusConflictV1, page.PageIndex), nil
			}
			return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
		}
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_manifest_pages
		(generation_id,scope_id,page_index,page_digest,final_page,item_count,byte_count) VALUES (?,?,?, ?,0,?,?)`),
		generation.GenerationID, generation.ScopeID, page.PageIndex, pageDigest, len(page.Sources), pageBytes)
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_generations SET byte_count = byte_count + ?,updated_at = ? WHERE generation_id = ? AND state = 'staging'`), pageBytes, time.Now().UTC(), generation.GenerationID)
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	return usageOwnershipManifestPageResult(pluginsdk.UsageOwnershipStatusAcceptedV1, page.PageIndex), nil
}

func (r *Repository) validateUsageOwnershipManifestPageStartTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, page pluginsdk.UsageOwnershipManifestPageV1) (string, error) {
	if page.PageIndex >= pluginsdk.UsageOwnershipMaxManifestPagesV1 {
		return pluginsdk.UsageOwnershipStatusSourceOverflowV1, nil
	}
	if generation.State != usageOwnershipGenerationStaging {
		return pluginsdk.UsageOwnershipStatusConflictV1, nil
	}
	expired, err := r.usageOwnershipGenerationExpiredTx(ctx, tx, generation.GenerationID)
	if err != nil {
		return "", err
	}
	if expired {
		return pluginsdk.UsageOwnershipStatusGenerationOverflowV1, nil
	}
	var sourceRows int64
	if err := tx.GetContext(ctx, &sourceRows, r.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_manifests WHERE generation_id = ?`), generation.GenerationID); err != nil {
		return "", err
	}
	if sourceRows+int64(len(page.Sources)) > int64(pluginsdk.UsageOwnershipMaxSourcesV1) {
		return pluginsdk.UsageOwnershipStatusSourceOverflowV1, nil
	}
	return pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func (r *Repository) usageOwnershipManifestPageReplayTx(ctx context.Context, tx *sqlx.Tx, generationID string, pageIndex uint32, digest string) (pluginsdk.UsageOwnershipManifestPageResultV1, bool, error) {
	var existingDigest string
	err := tx.GetContext(ctx, &existingDigest, r.db.Rebind(`SELECT page_digest FROM usage_ownership_manifest_pages WHERE generation_id = ? AND page_index = ?`), generationID, pageIndex)
	if errors.Is(err, sql.ErrNoRows) {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, false, nil
	}
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, false, err
	}
	status := pluginsdk.UsageOwnershipStatusAcceptedV1
	if existingDigest != digest {
		status = pluginsdk.UsageOwnershipStatusConflictV1
	}
	return usageOwnershipManifestPageResult(status, pageIndex), true, nil
}

func (r *Repository) prepareUsageOwnershipManifestSourcesTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, page pluginsdk.UsageOwnershipManifestPageV1) ([]usageOwnershipPreparedManifestSource, string, int64, error) {
	prepared := make([]usageOwnershipPreparedManifestSource, 0, len(page.Sources))
	var inheritedBytes int64
	for index, entry := range page.Sources {
		row, status, err := r.prepareUsageOwnershipManifestSourceTx(ctx, tx, generation, page, index, entry)
		if err != nil {
			return nil, "", 0, err
		}
		if status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
			return nil, status, 0, nil
		}
		inheritedBytes += int64(len(row.inheritedDailyCoverage))
		prepared = append(prepared, row)
	}
	return prepared, pluginsdk.UsageOwnershipStatusAcceptedV1, inheritedBytes, nil
}

func (r *Repository) prepareUsageOwnershipManifestSourceTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, page pluginsdk.UsageOwnershipManifestPageV1, index int, entry pluginsdk.UsageOwnershipSourceManifestV1) (usageOwnershipPreparedManifestSource, string, error) {
	if entry.SourceOrderRank > math.MaxInt64 || entry.ExpectedClaimCount > math.MaxInt64 {
		return usageOwnershipPreparedManifestSource{}, "", errors.New("usage ownership manifest count exceeds the retained storage limit")
	}
	status, sourceRevision, err := r.validateUsageOwnershipSourceManifestTx(ctx, tx, generation, entry)
	if err != nil || status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return usageOwnershipPreparedManifestSource{}, status, err
	}
	chunks, claims, err := r.validateUsageOwnershipManifestChunksTx(ctx, tx, generation, entry)
	if err != nil {
		if status := manifestChunkValidationStatus(err); status != "" {
			return usageOwnershipPreparedManifestSource{}, status, nil
		}
		return usageOwnershipPreparedManifestSource{}, "", err
	}
	if err := r.validateUsageOwnershipAliasTx(ctx, tx, generation.GenerationID, entry); err != nil {
		if errors.Is(err, errUsageOwnershipChunkConflict) {
			return usageOwnershipPreparedManifestSource{}, pluginsdk.UsageOwnershipStatusConflictV1, nil
		}
		return usageOwnershipPreparedManifestSource{}, "", err
	}
	dailyCoverage, err := encodeUsageOwnershipDailyCoverage(entry.DailyCoverage)
	if err != nil {
		return usageOwnershipPreparedManifestSource{}, "", err
	}
	inheritedCoverage := "[]"
	if entry.Operation == pluginsdk.UsageOwnershipSourcePreserveV1 && len(entry.DailyCoverage) == 0 {
		prior, found, err := r.usageOwnershipPriorSourceTx(ctx, tx, generation, entry.SubjectBinding, ownershipHexDigest(entry.SourceHandle))
		if err != nil {
			return usageOwnershipPreparedManifestSource{}, "", err
		}
		if !found {
			return usageOwnershipPreparedManifestSource{}, pluginsdk.UsageOwnershipStatusConflictV1, nil
		}
		inheritedCoverage = usageOwnershipPriorEffectiveDailyCoverage(prior)
	}
	return usageOwnershipPreparedManifestSource{
		entry: entry, pageOrdinal: int64(index), sourceRevision: sourceRevision, receivedClaims: claims,
		receivedChunks: chunks, dailyCoverage: dailyCoverage, inheritedDailyCoverage: inheritedCoverage,
	}, pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func manifestChunkValidationStatus(err error) string {
	if errors.Is(err, errUsageOwnershipIncomplete) {
		return pluginsdk.UsageOwnershipStatusIncompleteV1
	}
	if errors.Is(err, errUsageOwnershipChunkConflict) {
		return pluginsdk.UsageOwnershipStatusConflictV1
	}
	return ""
}

func (r *Repository) insertUsageOwnershipManifestSourceTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, page pluginsdk.UsageOwnershipManifestPageV1, row usageOwnershipPreparedManifestSource) error {
	_, err := tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_manifests
		(generation_id,scope_id,page_index,page_ordinal,binding_id,source_handle,source_order_rank,source_fingerprint,reader_semantics_version,
		 operation,expected_claim_count,expected_chunk_count,expected_prior_source_revision,source_revision,daily_coverage,inherited_daily_coverage,
		 received_claim_count,received_chunk_count) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`),
		generation.GenerationID, generation.ScopeID, page.PageIndex, row.pageOrdinal,
		row.entry.SubjectBinding, ownershipHexDigest(row.entry.SourceHandle), int64(row.entry.SourceOrderRank), row.entry.SourceFingerprint, row.entry.ReaderSemanticsVersion,
		row.entry.Operation, int64(row.entry.ExpectedClaimCount), row.entry.ExpectedChunkCount, row.entry.ExpectedPriorSourceRevision, row.sourceRevision,
		row.dailyCoverage, row.inheritedDailyCoverage, row.receivedClaims, row.receivedChunks)
	return err
}

func encodeUsageOwnershipDailyCoverage(ranges []pluginsdk.UsageOwnershipDayRangeV1) (string, error) {
	if len(ranges) == 0 {
		return "[]", nil
	}
	encoded, err := json.Marshal(ranges)
	return string(encoded), err
}

func usageOwnershipPriorEffectiveDailyCoverage(prior usageOwnershipPriorSource) string {
	if prior.Operation == pluginsdk.UsageOwnershipSourcePreserveV1 && prior.DailyCoverage == "[]" {
		if prior.InheritedDailyCoverage != "" {
			return prior.InheritedDailyCoverage
		}
		return "[]"
	}
	if prior.DailyCoverage == "" {
		return "[]"
	}
	return prior.DailyCoverage
}

func usageOwnershipManifestPageResult(status string, pageIndex uint32) pluginsdk.UsageOwnershipManifestPageResultV1 {
	return pluginsdk.UsageOwnershipManifestPageResultV1{Status: status, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1, AcceptedPageIndex: pageIndex}
}

func (r *Repository) ownershipLatestCommittedGenerationTx(ctx context.Context, tx *sqlx.Tx, scope, collector string) (string, error) {
	var generationID string
	err := tx.GetContext(ctx, &generationID, r.db.Rebind(`SELECT generation_id FROM usage_ownership_generations
		WHERE scope_id = ? AND collector = ? AND state = 'committed'
		ORDER BY COALESCE(published_scope_generation,0) DESC,updated_at DESC,generation_id DESC LIMIT 1`), scope, collector)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return generationID, err
}

func (r *Repository) usageOwnershipPriorSourceTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, binding, handle string) (usageOwnershipPriorSource, bool, error) {
	priorGenerationID, err := r.ownershipLatestCommittedGenerationTx(ctx, tx, generation.ScopeID, generation.Collector)
	if err != nil || priorGenerationID == "" {
		return usageOwnershipPriorSource{}, false, err
	}
	var prior usageOwnershipPriorSource
	err = tx.GetContext(ctx, &prior, r.db.Rebind(`SELECT generation_id,source_handle,binding_id,source_order_rank,source_fingerprint,reader_semantics_version,operation,source_revision,
		daily_coverage,inherited_daily_coverage
		FROM usage_ownership_manifests WHERE generation_id = ? AND binding_id IN `+ownershipBindingLineageSQL("?")+` AND source_handle = ? AND operation IN ('replace','preserve')
		ORDER BY CASE WHEN binding_id = ? THEN 0 ELSE 1 END, binding_id LIMIT 1`),
		priorGenerationID, binding, handle, binding)
	if errors.Is(err, sql.ErrNoRows) {
		return usageOwnershipPriorSource{}, false, nil
	}
	return prior, err == nil, err
}

func (r *Repository) validateUsageOwnershipSourceManifestTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, entry pluginsdk.UsageOwnershipSourceManifestV1) (string, int64, error) {
	state, status, err := r.loadUsageOwnershipSourceManifestStateTx(ctx, tx, generation, entry)
	if err != nil || status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return status, 0, err
	}
	switch entry.Operation {
	case pluginsdk.UsageOwnershipSourcePreserveV1:
		return validateUsageOwnershipPreserveSource(state, entry)
	case pluginsdk.UsageOwnershipSourceReplaceV1:
		return validateUsageOwnershipReplaceSource(state)
	case pluginsdk.UsageOwnershipSourceRetireV1:
		return validateUsageOwnershipRetireSource(state)
	default:
		return pluginsdk.UsageOwnershipStatusConflictV1, 0, nil
	}
}

type usageOwnershipSourceManifestState struct {
	target        usageOwnershipSnapshotTarget
	targetMatch   bool
	prior         usageOwnershipPriorSource
	hasPrior      bool
	priorRevision int64
}

func (r *Repository) loadUsageOwnershipSourceManifestStateTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, entry pluginsdk.UsageOwnershipSourceManifestV1) (usageOwnershipSourceManifestState, string, error) {
	handle := ownershipHexDigest(entry.SourceHandle)
	target, targetMatch, err := r.usageOwnershipCurrentTargetTx(ctx, tx, generation, entry.SubjectBinding, entry.SourceHandle)
	if err != nil {
		return usageOwnershipSourceManifestState{}, "", err
	}
	prior, hasPrior, err := r.usageOwnershipPriorSourceTx(ctx, tx, generation, entry.SubjectBinding, handle)
	if err != nil {
		return usageOwnershipSourceManifestState{}, "", err
	}
	priorRevision := int64(0)
	if hasPrior {
		priorRevision = prior.Revision
	}
	if entry.ExpectedPriorSourceRevision != priorRevision {
		return usageOwnershipSourceManifestState{}, pluginsdk.UsageOwnershipStatusConflictV1, nil
	}
	if hasPrior && prior.BindingID != entry.SubjectBinding && (!targetMatch || !ownershipSnapshotTargetIsEligible(target)) {
		return usageOwnershipSourceManifestState{}, pluginsdk.UsageOwnershipStatusAuthorizationChangedV1, nil
	}
	if !targetMatch && !hasPrior {
		return usageOwnershipSourceManifestState{}, pluginsdk.UsageOwnershipStatusAuthorizationChangedV1, nil
	}
	return usageOwnershipSourceManifestState{target: target, targetMatch: targetMatch, prior: prior, hasPrior: hasPrior, priorRevision: priorRevision},
		pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func validateUsageOwnershipPreserveSource(state usageOwnershipSourceManifestState, entry pluginsdk.UsageOwnershipSourceManifestV1) (string, int64, error) {
	canRefreshMetadata := state.targetMatch && ownershipSnapshotTargetIsEligible(state.target)
	if !state.hasPrior || (state.prior.SourceOrderRank != int64(entry.SourceOrderRank) && !canRefreshMetadata) ||
		state.prior.Fingerprint != entry.SourceFingerprint || state.prior.Semantics != entry.ReaderSemanticsVersion {
		return pluginsdk.UsageOwnershipStatusConflictV1, 0, nil
	}
	if len(entry.DailyCoverage) != 0 && !canRefreshMetadata {
		return pluginsdk.UsageOwnershipStatusAuthorizationChangedV1, 0, nil
	}
	return pluginsdk.UsageOwnershipStatusAcceptedV1, state.priorRevision, nil
}

func validateUsageOwnershipReplaceSource(state usageOwnershipSourceManifestState) (string, int64, error) {
	if !state.targetMatch || !ownershipSnapshotTargetIsEligible(state.target) {
		return pluginsdk.UsageOwnershipStatusAuthorizationChangedV1, 0, nil
	}
	return usageOwnershipNextSourceRevision(state.priorRevision)
}

func validateUsageOwnershipRetireSource(state usageOwnershipSourceManifestState) (string, int64, error) {
	if !state.hasPrior || !state.targetMatch || !ownershipSnapshotTargetIsEligible(state.target) {
		return pluginsdk.UsageOwnershipStatusAuthorizationChangedV1, 0, nil
	}
	return usageOwnershipNextSourceRevision(state.priorRevision)
}

func usageOwnershipNextSourceRevision(priorRevision int64) (string, int64, error) {
	if priorRevision == math.MaxInt64 {
		return pluginsdk.UsageOwnershipStatusSourceOverflowV1, 0, nil
	}
	return pluginsdk.UsageOwnershipStatusAcceptedV1, priorRevision + 1, nil
}

var errUsageOwnershipIncomplete = errors.New("usage ownership inventory is incomplete")

func (r *Repository) validateUsageOwnershipManifestChunksTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, entry pluginsdk.UsageOwnershipSourceManifestV1) (int64, int64, error) {
	var chunks, claims int64
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT COUNT(*),COALESCE(SUM(claim_count),0) FROM usage_ownership_chunks
		WHERE generation_id = ? AND binding_id = ? AND source_handle = ?`), generation.GenerationID, entry.SubjectBinding, ownershipHexDigest(entry.SourceHandle)).Scan(&chunks, &claims); err != nil {
		return 0, 0, err
	}
	if entry.Operation == pluginsdk.UsageOwnershipSourcePreserveV1 || entry.Operation == pluginsdk.UsageOwnershipSourceRetireV1 {
		if chunks != 0 || claims != 0 {
			return 0, 0, errUsageOwnershipChunkConflict
		}
		return chunks, claims, nil
	}
	if chunks > int64(entry.ExpectedChunkCount) || claims > int64(entry.ExpectedClaimCount) {
		return 0, 0, errUsageOwnershipChunkConflict
	}
	return chunks, claims, nil
}

func (r *Repository) validateUsageOwnershipAliasTx(ctx context.Context, tx *sqlx.Tx, generationID string, entry pluginsdk.UsageOwnershipSourceManifestV1) error {
	var conflicts int64
	err := tx.GetContext(ctx, &conflicts, r.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_manifests
		WHERE generation_id = ? AND source_handle = ? AND (source_order_rank <> ? OR source_fingerprint <> ? OR reader_semantics_version <> ?)`),
		generationID, ownershipHexDigest(entry.SourceHandle), entry.SourceOrderRank, entry.SourceFingerprint, entry.ReaderSemanticsVersion)
	if err != nil {
		return err
	}
	if conflicts != 0 {
		return errUsageOwnershipChunkConflict
	}
	return nil
}

func isUsageOwnershipUniqueViolation(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint") || strings.Contains(message, "duplicate key")
}
