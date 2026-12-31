package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/pluginsdk"
)

type usageOwnershipManifestPageRow struct {
	PageIndex  int64  `db:"page_index"`
	PageDigest string `db:"page_digest"`
	ItemCount  int64  `db:"item_count"`
}

type usageOwnershipManifestEntryRow struct {
	PageIndex       int64  `db:"page_index"`
	PageOrdinal     int64  `db:"page_ordinal"`
	BindingID       string `db:"binding_id"`
	SourceHandle    string `db:"source_handle"`
	SourceOrderRank int64  `db:"source_order_rank"`
	Fingerprint     string `db:"source_fingerprint"`
	Semantics       string `db:"reader_semantics_version"`
	Operation       string `db:"operation"`
	ExpectedClaims  int64  `db:"expected_claim_count"`
	ExpectedChunks  int64  `db:"expected_chunk_count"`
	ExpectedPrior   int64  `db:"expected_prior_source_revision"`
	SourceRevision  int64  `db:"source_revision"`
	DailyCoverage   string `db:"daily_coverage"`
}

func (r *Repository) SealUsageOwnershipGeneration(ctx context.Context, collector string, request pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, error) {
	source, err := collectorSource(collector)
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	if !usageOwnershipGenerationIDValid(request.GenerationID) || len(request.ManifestDigest) != pluginsdk.UsageOwnershipDigestSizeV1 ||
		request.ManifestPageCount > pluginsdk.UsageOwnershipMaxManifestPagesV1 || request.SourceCount > pluginsdk.UsageOwnershipMaxSourcesV1 {
		return pluginsdk.UsageOwnershipSealResultV1{}, errors.New("invalid usage ownership seal request")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	defer func() { _ = tx.Rollback() }()
	generation, err := r.ownershipGenerationTx(ctx, tx, source, request.GenerationID, false)
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	baseGeneration, err := r.ensureUsageOwnershipScopeStateTx(ctx, tx, generation.ScopeID)
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	generation, err = r.ownershipGenerationTx(ctx, tx, source, request.GenerationID, true)
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	result, err := r.sealUsageOwnershipGenerationTx(ctx, tx, generation, baseGeneration, request)
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	if err := tx.Commit(); err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	return result, nil
}

func (r *Repository) sealUsageOwnershipGenerationTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, baseGeneration int64, request pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, error) {
	if generation.State == usageOwnershipGenerationSealed {
		expired, err := r.usageOwnershipGenerationExpiredTx(ctx, tx, generation.GenerationID)
		if err != nil {
			return pluginsdk.UsageOwnershipSealResultV1{}, err
		}
		if expired {
			return usageOwnershipSealResult(pluginsdk.UsageOwnershipStatusGenerationOverflowV1, nil), nil
		}
	}
	if result, handled, err := usageOwnershipSealedReplayTx(generation, request); err != nil || handled {
		return result, err
	}
	status, err := r.validateUsageOwnershipSealGenerationTx(ctx, tx, generation, baseGeneration)
	if err != nil || status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return usageOwnershipSealResult(status, nil), err
	}
	status, err = r.validateUsageOwnershipSealSnapshotTx(ctx, tx, generation)
	if err != nil || status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return usageOwnershipSealResult(status, nil), err
	}
	pages, digest, sourceCount, status, err := r.validateUsageOwnershipSealManifestTx(ctx, tx, generation, request)
	if err != nil || status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return usageOwnershipSealResult(status, nil), err
	}
	chunks, claims, status, err := r.validateUsageOwnershipSealClaimsTx(ctx, tx, generation, pages)
	if err != nil || status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return usageOwnershipSealResult(status, nil), err
	}
	receipt, err := r.persistSealedUsageOwnershipGenerationTx(ctx, tx, generation, request, pages, digest, sourceCount, chunks, claims)
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	return usageOwnershipSealResult(pluginsdk.UsageOwnershipStatusSealedV1, &receipt), nil
}

func usageOwnershipSealedReplayTx(generation usageOwnershipGenerationRow, request pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, bool, error) {
	if generation.State != usageOwnershipGenerationSealed && generation.State != usageOwnershipGenerationCommitted {
		return pluginsdk.UsageOwnershipSealResultV1{}, false, nil
	}
	if generation.SealedManifestDigest != ownershipHexDigest(request.ManifestDigest) || generation.ExpectedManifestPageCount != int64(request.ManifestPageCount) || generation.ExpectedSourceCount != int64(request.SourceCount) {
		return usageOwnershipSealResult(pluginsdk.UsageOwnershipStatusConflictV1, nil), true, nil
	}
	status := pluginsdk.UsageOwnershipStatusSealedV1
	if generation.State == usageOwnershipGenerationCommitted {
		status = pluginsdk.UsageOwnershipStatusCommittedV1
	}
	receipt, err := usageOwnershipReceiptFromRow(generation)
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, true, err
	}
	return usageOwnershipSealResult(status, &receipt), true, nil
}

func (r *Repository) validateUsageOwnershipSealGenerationTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, baseGeneration int64) (string, error) {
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
	if baseGeneration != generation.BaseScopeGeneration {
		return pluginsdk.UsageOwnershipStatusScopeChangedV1, nil
	}
	var pending int64
	err = tx.GetContext(ctx, &pending, r.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_generations
		WHERE scope_id = ? AND state = 'sealed' AND base_scope_generation = ? AND generation_id <> ?`),
		generation.ScopeID, generation.BaseScopeGeneration, generation.GenerationID)
	if err != nil {
		return "", err
	}
	if pending != 0 {
		return pluginsdk.UsageOwnershipStatusScopeChangedV1, nil
	}
	return pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func (r *Repository) validateUsageOwnershipSealSnapshotTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) (string, error) {
	var snapshotUpper int64
	err := tx.GetContext(ctx, &snapshotUpper, r.db.Rebind(`SELECT upper_bound FROM usage_collection_snapshots WHERE snapshot_id = ? AND source = ? AND workspace_id = ? AND scope_id = ?`),
		generation.TargetSnapshotID, generation.Collector, generation.WorkspaceID, generation.ScopeID)
	if err != nil || snapshotUpper != generation.SnapshotUpperBound {
		return pluginsdk.UsageOwnershipStatusAuthorizationChangedV1, nil
	}
	complete, err := r.usageOwnershipSnapshotCompleteTx(ctx, tx, generation.TargetSnapshotID, generation.Collector, generation.ScopeID, generation.SnapshotUpperBound)
	if err != nil {
		return "", err
	}
	if !complete {
		return pluginsdk.UsageOwnershipStatusIncompleteV1, nil
	}
	return pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func (r *Repository) validateUsageOwnershipSealManifestTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, request pluginsdk.UsageOwnershipSealRequestV1) ([]pluginsdk.UsageOwnershipManifestPageV1, []byte, uint64, string, error) {
	pages, err := r.readUsageOwnershipManifestPagesTx(ctx, tx, generation.GenerationID)
	if err != nil {
		return nil, nil, 0, "", err
	}
	if uint32(len(pages)) != request.ManifestPageCount {
		return nil, nil, 0, pluginsdk.UsageOwnershipStatusIncompleteV1, nil
	}
	digest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1(pages)
	if err != nil {
		return nil, nil, 0, pluginsdk.UsageOwnershipStatusIncompleteV1, nil
	}
	if !ownershipDigestEqual(digest, request.ManifestDigest) {
		return nil, nil, 0, pluginsdk.UsageOwnershipStatusConflictV1, nil
	}
	sourceCount := pluginsdk.CountUsageOwnershipSourceHandlesV1(pages)
	if sourceCount != request.SourceCount || sourceCount > pluginsdk.UsageOwnershipMaxSourcesV1 {
		return nil, nil, 0, pluginsdk.UsageOwnershipStatusIncompleteV1, nil
	}
	status, err := r.validateUsageOwnershipCompleteInventoryTx(ctx, tx, generation, pages)
	return pages, digest, sourceCount, status, err
}

func (r *Repository) validateUsageOwnershipSealClaimsTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, pages []pluginsdk.UsageOwnershipManifestPageV1) (int64, int64, string, error) {
	var chunks, claims int64
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT COUNT(*),COALESCE(SUM(claim_count),0)
		FROM usage_ownership_chunks WHERE generation_id = ?`), generation.GenerationID).Scan(&chunks, &claims); err != nil {
		return 0, 0, "", err
	}
	if chunks > int64(pluginsdk.UsageOwnershipMaxChunksV1) || generation.ByteCount > int64(pluginsdk.UsageOwnershipMaxGenerationBytesV1) {
		return 0, 0, pluginsdk.UsageOwnershipStatusGenerationOverflowV1, nil
	}
	if err := r.validateUsageOwnershipClaimCountsTx(ctx, tx, generation, pages); err != nil {
		if status := claimCountValidationStatus(err); status != "" {
			return 0, 0, status, nil
		}
		return 0, 0, "", err
	}
	return chunks, claims, pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func claimCountValidationStatus(err error) string {
	if errors.Is(err, errUsageOwnershipIncomplete) {
		return pluginsdk.UsageOwnershipStatusIncompleteV1
	}
	if errors.Is(err, errUsageOwnershipChunkConflict) {
		return pluginsdk.UsageOwnershipStatusConflictV1
	}
	return ""
}

func (r *Repository) persistSealedUsageOwnershipGenerationTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, request pluginsdk.UsageOwnershipSealRequestV1, pages []pluginsdk.UsageOwnershipManifestPageV1, manifestDigest []byte, sourceCount uint64, chunks, claims int64) (pluginsdk.UsageOwnershipGenerationReceiptV1, error) {
	if err := r.updateUsageOwnershipClaimRanksTx(ctx, tx, generation.GenerationID, pages); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	now := time.Now().UTC()
	receiptID := uuid.NewString()
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_manifest_pages SET final_page = 0 WHERE generation_id = ?`), generation.GenerationID); err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	if request.ManifestPageCount > 0 {
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_manifest_pages SET final_page = 1 WHERE generation_id = ? AND page_index = ?`), generation.GenerationID, request.ManifestPageCount-1); err != nil {
			return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
		}
	}
	_, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_generations SET state = 'sealed',inventory_digest = ?,sealed_manifest_digest = ?,
		expected_source_count = ?,expected_manifest_page_count = ?,receipt_id = ?,source_count = ?,chunk_count = ?,claim_count = ?,byte_count = ?,updated_at = ?
		WHERE generation_id = ? AND state = 'staging'`), ownershipHexDigest(manifestDigest), ownershipHexDigest(manifestDigest), int64(sourceCount),
		request.ManifestPageCount, receiptID, int64(sourceCount), chunks, claims, generation.ByteCount, now, generation.GenerationID)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, err
	}
	generation.State = usageOwnershipGenerationSealed
	generation.InventoryDigest = ownershipHexDigest(manifestDigest)
	generation.SealedManifestDigest = ownershipHexDigest(manifestDigest)
	generation.ExpectedSourceCount = int64(sourceCount)
	generation.ExpectedManifestPageCount = int64(request.ManifestPageCount)
	generation.ReceiptID = receiptID
	generation.SourceCount = int64(sourceCount)
	generation.ChunkCount = chunks
	generation.ClaimCount = claims
	generation.UpdatedAt = now
	return usageOwnershipReceiptFromRow(generation)
}

func (r *Repository) updateUsageOwnershipClaimRanksTx(ctx context.Context, tx *sqlx.Tx, generationID string, pages []pluginsdk.UsageOwnershipManifestPageV1) error {
	for _, page := range pages {
		for _, entry := range page.Sources {
			_, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_claims SET source_order_rank = ?,reader_semantics_version = ?
				WHERE generation_id = ? AND binding_id = ? AND source_handle = ?`), entry.SourceOrderRank, entry.ReaderSemanticsVersion,
				generationID, entry.SubjectBinding, ownershipHexDigest(entry.SourceHandle))
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func usageOwnershipSealResult(status string, receipt *pluginsdk.UsageOwnershipGenerationReceiptV1) pluginsdk.UsageOwnershipSealResultV1 {
	return pluginsdk.UsageOwnershipSealResultV1{Status: status, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1, Receipt: receipt}
}

func ownershipDigestEqual(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	var difference byte
	for i := range left {
		difference |= left[i] ^ right[i]
	}
	return difference == 0
}

func (r *Repository) readUsageOwnershipManifestPagesTx(ctx context.Context, tx *sqlx.Tx, generationID string) ([]pluginsdk.UsageOwnershipManifestPageV1, error) {
	var pageRows []usageOwnershipManifestPageRow
	if err := tx.SelectContext(ctx, &pageRows, r.db.Rebind(`SELECT page_index,page_digest,item_count FROM usage_ownership_manifest_pages WHERE generation_id = ? ORDER BY page_index`), generationID); err != nil {
		return nil, err
	}
	pages := make([]pluginsdk.UsageOwnershipManifestPageV1, 0, len(pageRows))
	for i, pageRow := range pageRows {
		if pageRow.PageIndex != int64(i) || pageRow.ItemCount <= 0 || pageRow.ItemCount > pluginsdk.UsageOwnershipMaxSourcesPerPageV1 {
			return nil, errUsageOwnershipIncomplete
		}
		page, err := r.readUsageOwnershipManifestPageTx(ctx, tx, generationID, pageRow)
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	return pages, nil
}

func (r *Repository) readUsageOwnershipManifestPageTx(ctx context.Context, tx *sqlx.Tx, generationID string, pageRow usageOwnershipManifestPageRow) (pluginsdk.UsageOwnershipManifestPageV1, error) {
	var sourceRows []usageOwnershipManifestEntryRow
	query := `SELECT page_index,page_ordinal,binding_id,source_handle,source_order_rank,source_fingerprint,
		reader_semantics_version,operation,expected_claim_count,expected_chunk_count,expected_prior_source_revision,source_revision,daily_coverage
		FROM usage_ownership_manifests WHERE generation_id = ? AND page_index = ? ORDER BY page_ordinal`
	if err := tx.SelectContext(ctx, &sourceRows, r.db.Rebind(query), generationID, pageRow.PageIndex); err != nil {
		return pluginsdk.UsageOwnershipManifestPageV1{}, err
	}
	if int64(len(sourceRows)) != pageRow.ItemCount {
		return pluginsdk.UsageOwnershipManifestPageV1{}, errUsageOwnershipIncomplete
	}
	page := pluginsdk.UsageOwnershipManifestPageV1{GenerationID: generationID, PageIndex: uint32(pageRow.PageIndex)}
	for index, row := range sourceRows {
		if row.PageIndex != pageRow.PageIndex || row.PageOrdinal != int64(index) {
			return pluginsdk.UsageOwnershipManifestPageV1{}, errUsageOwnershipIncomplete
		}
		entry, err := usageOwnershipManifestEntryFromRow(row)
		if err != nil {
			return pluginsdk.UsageOwnershipManifestPageV1{}, errUsageOwnershipIncomplete
		}
		page.Sources = append(page.Sources, entry)
	}
	digest, err := page.ComputeDigestV1()
	if err != nil || ownershipHexDigest(digest) != pageRow.PageDigest {
		return pluginsdk.UsageOwnershipManifestPageV1{}, errUsageOwnershipIncomplete
	}
	return page, nil
}

func usageOwnershipManifestEntryFromRow(row usageOwnershipManifestEntryRow) (pluginsdk.UsageOwnershipSourceManifestV1, error) {
	handle, err := parseOwnershipHandle(row.SourceHandle)
	if err != nil || row.SourceOrderRank < 0 || row.ExpectedClaims < 0 || row.ExpectedChunks < 0 || row.ExpectedPrior < 0 {
		return pluginsdk.UsageOwnershipSourceManifestV1{}, errUsageOwnershipIncomplete
	}
	var dailyCoverage []pluginsdk.UsageOwnershipDayRangeV1
	if err := json.Unmarshal([]byte(row.DailyCoverage), &dailyCoverage); err != nil {
		return pluginsdk.UsageOwnershipSourceManifestV1{}, errUsageOwnershipIncomplete
	}
	return pluginsdk.UsageOwnershipSourceManifestV1{
		SourceHandle: handle, SubjectBinding: row.BindingID, SourceOrderRank: uint64(row.SourceOrderRank),
		SourceFingerprint: row.Fingerprint, ReaderSemanticsVersion: row.Semantics, Operation: row.Operation,
		ExpectedClaimCount: uint64(row.ExpectedClaims), ExpectedChunkCount: uint32(row.ExpectedChunks), ExpectedPriorSourceRevision: row.ExpectedPrior,
		DailyCoverage: dailyCoverage,
	}, nil
}

func (r *Repository) validateUsageOwnershipCompleteInventoryTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, pages []pluginsdk.UsageOwnershipManifestPageV1) (string, error) {
	manifestRows, status, err := r.validateUsageOwnershipManifestRowsTx(ctx, tx, generation, pages)
	if err != nil || status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return status, err
	}
	if manifestRows > int64(pluginsdk.UsageOwnershipMaxManifestPagesV1*pluginsdk.UsageOwnershipMaxSourcesPerPageV1) {
		return pluginsdk.UsageOwnershipStatusSourceOverflowV1, nil
	}
	if generation.DeltaGeneration != 0 {
		return r.validateUsageOwnershipDeltaInventoryTx(ctx, tx, generation, pages)
	}
	status, err = r.validateUsageOwnershipInventoryMembershipTx(ctx, tx, generation)
	if err != nil || status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return status, err
	}
	return r.validateUsageOwnershipInventoryRanksAndChunksTx(ctx, tx, generation)
}

func (r *Repository) validateUsageOwnershipManifestRowsTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, pages []pluginsdk.UsageOwnershipManifestPageV1) (int64, string, error) {
	manifestRows := int64(0)
	for _, page := range pages {
		manifestRows += int64(len(page.Sources))
		for _, entry := range page.Sources {
			status, _, err := r.validateUsageOwnershipSourceManifestTx(ctx, tx, generation, entry)
			if err != nil {
				return 0, "", err
			}
			if status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
				return 0, status, nil
			}
			if err := r.validateUsageOwnershipAliasTx(ctx, tx, generation.GenerationID, entry); err != nil {
				return 0, pluginsdk.UsageOwnershipStatusConflictV1, nil
			}
		}
	}
	return manifestRows, pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func (r *Repository) validateUsageOwnershipInventoryMembershipTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) (string, error) {
	priorGenerationID, err := r.ownershipLatestCommittedGenerationTx(ctx, tx, generation.ScopeID, generation.Collector)
	if err != nil {
		return "", err
	}
	var missingPrior int64
	if priorGenerationID != "" {
		if err := tx.GetContext(ctx, &missingPrior, r.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_manifests prior
			WHERE prior.generation_id = ? AND prior.operation IN ('replace','preserve')
			AND NOT EXISTS (SELECT 1 FROM usage_ownership_manifests current WHERE current.generation_id = ?
				AND current.source_handle = prior.source_handle AND prior.binding_id IN `+ownershipBindingLineageSQL("current.binding_id")+`)`), priorGenerationID, generation.GenerationID); err != nil {
			return "", err
		}
	}
	if missingPrior != 0 {
		return pluginsdk.UsageOwnershipStatusIncompleteV1, nil
	}
	return r.validateUsageOwnershipLegacyInventoryTx(ctx, tx, generation)
}

func (r *Repository) validateUsageOwnershipInventoryRanksAndChunksTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) (string, error) {
	var uniqueHandles, uniqueRanks int64
	var minimumRank, maximumRank sql.NullInt64
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT COUNT(DISTINCT source_handle),COUNT(DISTINCT source_order_rank),MIN(source_order_rank),MAX(source_order_rank)
		FROM usage_ownership_manifests WHERE generation_id = ?`), generation.GenerationID).Scan(&uniqueHandles, &uniqueRanks, &minimumRank, &maximumRank); err != nil {
		return "", err
	}
	if uniqueHandles != uniqueRanks || (uniqueHandles > 0 && (!minimumRank.Valid || !maximumRank.Valid || minimumRank.Int64 != 0 || maximumRank.Int64 != uniqueHandles-1)) {
		return pluginsdk.UsageOwnershipStatusIncompleteV1, nil
	}
	var unstagedChunks int64
	if err := tx.GetContext(ctx, &unstagedChunks, r.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_chunks c
		LEFT JOIN usage_ownership_manifests m ON m.generation_id = c.generation_id AND m.binding_id = c.binding_id AND m.source_handle = c.source_handle
		WHERE c.generation_id = ? AND (m.binding_id IS NULL OR m.operation <> 'replace')`), generation.GenerationID); err != nil {
		return "", err
	}
	if unstagedChunks != 0 {
		return pluginsdk.UsageOwnershipStatusIncompleteV1, nil
	}
	return pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func (r *Repository) validateUsageOwnershipClaimCountsTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, pages []pluginsdk.UsageOwnershipManifestPageV1) error {
	for _, page := range pages {
		for _, entry := range page.Sources {
			var chunkCount, claimCount int64
			var minimumChunk, maximumChunk sql.NullInt64
			if err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT COUNT(*),COALESCE(SUM(claim_count),0),MIN(chunk_index),MAX(chunk_index)
				FROM usage_ownership_chunks WHERE generation_id = ? AND binding_id = ? AND source_handle = ?`),
				generation.GenerationID, entry.SubjectBinding, ownershipHexDigest(entry.SourceHandle)).Scan(&chunkCount, &claimCount, &minimumChunk, &maximumChunk); err != nil {
				return err
			}
			if chunkCount != int64(entry.ExpectedChunkCount) || claimCount != int64(entry.ExpectedClaimCount) {
				return errUsageOwnershipIncomplete
			}
			if chunkCount > 0 && (!minimumChunk.Valid || !maximumChunk.Valid || minimumChunk.Int64 != 0 || maximumChunk.Int64 != chunkCount-1) {
				return errUsageOwnershipIncomplete
			}
		}
	}
	return nil
}

func (r *Repository) validateUsageOwnershipDeltaInventoryTx(
	ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, pages []pluginsdk.UsageOwnershipManifestPageV1,
) (string, error) {
	status, err := r.validateUsageOwnershipLegacyInventoryTx(ctx, tx, generation)
	if err != nil || status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return status, err
	}
	maxPriorRank, err := r.usageOwnershipPriorMaxRankTx(ctx, tx, generation)
	if err != nil {
		return "", err
	}
	seenRanks := make(map[uint64]string)
	for _, page := range pages {
		for _, entry := range page.Sources {
			valid, err := r.validateUsageOwnershipDeltaSourceTx(ctx, tx, generation, entry, maxPriorRank, seenRanks)
			if err != nil {
				return "", err
			}
			if !valid {
				return pluginsdk.UsageOwnershipStatusConflictV1, nil
			}
		}
	}
	// Every staged replacement must stage its claims; every preserve/retire none.
	var unstagedChunks int64
	if err := tx.GetContext(ctx, &unstagedChunks, r.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_chunks c
		LEFT JOIN usage_ownership_manifests m ON m.generation_id = c.generation_id AND m.binding_id = c.binding_id AND m.source_handle = c.source_handle
		WHERE c.generation_id = ? AND (m.binding_id IS NULL OR m.operation <> 'replace')`), generation.GenerationID); err != nil {
		return "", err
	}
	if unstagedChunks != 0 {
		return pluginsdk.UsageOwnershipStatusIncompleteV1, nil
	}
	return pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func (r *Repository) usageOwnershipPriorMaxRankTx(
	ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow,
) (int64, error) {
	priorGenerationID, err := r.ownershipLatestCommittedGenerationTx(ctx, tx, generation.ScopeID, generation.Collector)
	if err != nil || priorGenerationID == "" {
		return -1, err
	}
	var maxRank sql.NullInt64
	if err := tx.GetContext(ctx, &maxRank, r.db.Rebind(`SELECT MAX(source_order_rank) FROM usage_ownership_manifests
		WHERE generation_id = ? AND operation IN ('replace','preserve')`), priorGenerationID); err != nil {
		return 0, err
	}
	if !maxRank.Valid {
		return -1, nil
	}
	return maxRank.Int64, nil
}

func (r *Repository) validateUsageOwnershipDeltaSourceTx(
	ctx context.Context,
	tx *sqlx.Tx,
	generation usageOwnershipGenerationRow,
	entry pluginsdk.UsageOwnershipSourceManifestV1,
	maxPriorRank int64,
	seenRanks map[uint64]string,
) (bool, error) {
	handle := ownershipHexDigest(entry.SourceHandle)
	prior, found, err := r.usageOwnershipPriorSourceTx(ctx, tx, generation, entry.SubjectBinding, handle)
	if err != nil {
		return false, err
	}
	if found {
		return uint64(prior.SourceOrderRank) == entry.SourceOrderRank, nil
	}
	if entry.Operation != pluginsdk.UsageOwnershipSourceReplaceV1 || entry.ExpectedPriorSourceRevision != 0 ||
		entry.SourceOrderRank <= uint64(maxPriorRank) {
		return false, nil
	}
	if existing, ok := seenRanks[entry.SourceOrderRank]; ok && existing != handle {
		return false, nil
	}
	seenRanks[entry.SourceOrderRank] = handle
	return true, nil
}

// materializeDeltaEffectiveManifestsTx copies unchanged effective source rows
// into a delta generation after seal. They are not part of the staged pages or
// digest, but make the next generation's prior lookup and full-generation
// membership checks complete without copying claims or rewriting outputs.
func (r *Repository) materializeDeltaEffectiveManifestsTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	priorGenerationID, err := r.ownershipLatestCommittedGenerationTx(ctx, tx, generation.ScopeID, generation.Collector)
	if err != nil || priorGenerationID == "" {
		return err
	}
	var stagedBindings []string
	if err := tx.SelectContext(ctx, &stagedBindings, r.db.Rebind(`SELECT binding_id FROM usage_ownership_manifests
		WHERE generation_id = ? AND page_index >= 0`), generation.GenerationID); err != nil {
		return err
	}
	stagedSet := make(map[string]struct{}, len(stagedBindings))
	for _, binding := range stagedBindings {
		stagedSet[binding] = struct{}{}
	}
	type priorManifest struct {
		BindingID         string `db:"binding_id"`
		SourceHandle      string `db:"source_handle"`
		Rank              int64  `db:"source_order_rank"`
		Fingerprint       string `db:"source_fingerprint"`
		Semantics         string `db:"reader_semantics_version"`
		Revision          int64  `db:"source_revision"`
		DailyCoverage     string `db:"daily_coverage"`
		InheritedCoverage string `db:"inherited_daily_coverage"`
	}
	var priorRows []priorManifest
	if err := tx.SelectContext(ctx, &priorRows, r.db.Rebind(`SELECT binding_id,source_handle,source_order_rank,source_fingerprint,
		reader_semantics_version,source_revision,daily_coverage,inherited_daily_coverage
		FROM usage_ownership_manifests WHERE generation_id = ? AND operation IN ('replace','preserve')
		ORDER BY source_order_rank,binding_id`), priorGenerationID); err != nil {
		return err
	}
	for _, row := range priorRows {
		if _, staged := stagedSet[row.BindingID]; staged {
			continue
		}
		var superseded bool
		if err := tx.GetContext(ctx, &superseded, r.db.Rebind(`SELECT EXISTS(SELECT 1 FROM usage_ownership_manifests staged
			WHERE staged.generation_id = ? AND staged.page_index >= 0 AND staged.source_handle = ?
			AND ? IN `+ownershipBindingLineageSQL("staged.binding_id")+`)`),
			generation.GenerationID, row.SourceHandle, row.BindingID); err != nil {
			return err
		}
		if superseded {
			continue
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_manifests
			(generation_id,scope_id,page_index,page_ordinal,binding_id,source_handle,source_order_rank,source_fingerprint,
			 reader_semantics_version,operation,expected_claim_count,expected_chunk_count,expected_prior_source_revision,
			 source_revision,daily_coverage,inherited_daily_coverage,received_claim_count,received_chunk_count)
			VALUES (?,?,?, ?,?,?,?,?,?,?,0,0,?,?,?,?,0,0)`),
			generation.GenerationID, generation.ScopeID, -1, 0, row.BindingID, row.SourceHandle, row.Rank,
			row.Fingerprint, row.Semantics, pluginsdk.UsageOwnershipSourcePreserveV1, row.Revision, row.Revision,
			row.DailyCoverage, row.InheritedCoverage); err != nil {
			return err
		}
	}
	return nil
}
