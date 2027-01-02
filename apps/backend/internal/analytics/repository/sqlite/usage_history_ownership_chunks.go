package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/pluginsdk"
)

type usageOwnershipSnapshotTarget struct {
	BindingID    string `db:"binding_id"`
	ScopeID      string `db:"scope_id"`
	SourceHandle string `db:"source_handle"`
	ExternalID   string `db:"external_session_id"`
	ScopeStatus  string `db:"source_scope_status"`
	Granted      bool   `db:"granted"`
}

type usageOwnershipPriorSource struct {
	GenerationID           string `db:"generation_id"`
	SourceHandle           string `db:"source_handle"`
	BindingID              string `db:"binding_id"`
	SourceOrderRank        int64  `db:"source_order_rank"`
	Fingerprint            string `db:"source_fingerprint"`
	Semantics              string `db:"reader_semantics_version"`
	Operation              string `db:"operation"`
	Revision               int64  `db:"source_revision"`
	DailyCoverage          string `db:"daily_coverage"`
	InheritedDailyCoverage string `db:"inherited_daily_coverage"`
}

func (r *Repository) StageUsageOwnershipClaimChunk(ctx context.Context, collector string, chunk pluginsdk.UsageOwnershipClaimChunkV1) (pluginsdk.UsageOwnershipClaimChunkResultV1, error) {
	source, err := collectorSource(collector)
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	digest, err := chunk.ComputeDigestV1()
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	if !usageOwnershipGenerationIDValid(chunk.GenerationID) {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, errors.New("invalid usage ownership generation id")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	defer func() { _ = tx.Rollback() }()
	generation, err := r.ownershipGenerationTx(ctx, tx, source, chunk.GenerationID, true)
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	result, err := r.stageUsageOwnershipClaimChunkTx(ctx, tx, source, generation, chunk, digest)
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	if err := tx.Commit(); err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	return result, nil
}

func (r *Repository) stageUsageOwnershipClaimChunkTx(ctx context.Context, tx *sqlx.Tx, source string, generation usageOwnershipGenerationRow, chunk pluginsdk.UsageOwnershipClaimChunkV1, digest []byte) (pluginsdk.UsageOwnershipClaimChunkResultV1, error) {
	if generation.State != usageOwnershipGenerationStaging {
		return r.usageOwnershipChunkReplayTx(ctx, tx, generation, chunk, digest)
	}
	status, err := r.validateUsageOwnershipChunkTargetTx(ctx, tx, generation, chunk)
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	if status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return ownershipChunkResult(status, chunk), nil
	}
	if result, found, err := r.usageOwnershipExistingChunkTx(ctx, tx, generation.GenerationID, chunk, digest); err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	} else if found {
		return result, nil
	}
	if generation.ChunkCount >= int64(pluginsdk.UsageOwnershipMaxChunksV1) || chunk.ChunkIndex >= pluginsdk.UsageOwnershipMaxChunksV1 {
		return ownershipChunkResult(pluginsdk.UsageOwnershipStatusGenerationOverflowV1, chunk), nil
	}
	status, err = r.validateOwnershipChunkManifestTx(ctx, tx, generation.GenerationID, chunk)
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	if status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
		return ownershipChunkResult(status, chunk), nil
	}
	claimsJSON, ordinals, err := ownershipClaimChunkPayloadAndOrdinals(chunk.Claims)
	if err != nil {
		if errors.Is(err, errUsageOwnershipChunkConflict) {
			return ownershipChunkResult(pluginsdk.UsageOwnershipStatusConflictV1, chunk), nil
		}
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	chunkBytes := int64(len(claimsJSON) + len(digest) + len(chunk.SourceHandle) + len(chunk.SubjectBinding) + 32)
	if generation.ByteCount+chunkBytes > int64(pluginsdk.UsageOwnershipMaxGenerationBytesV1) {
		return ownershipChunkResult(pluginsdk.UsageOwnershipStatusGenerationOverflowV1, chunk), nil
	}
	if err := r.usageOwnershipOrdinalsAvailableTx(ctx, tx, generation.GenerationID, chunk.SubjectBinding, ordinals); err != nil {
		if errors.Is(err, errUsageOwnershipChunkConflict) {
			return ownershipChunkResult(pluginsdk.UsageOwnershipStatusConflictV1, chunk), nil
		}
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	return r.persistUsageOwnershipClaimChunkTx(ctx, tx, source, generation, chunk, digest, claimsJSON, chunkBytes)
}

func (r *Repository) validateUsageOwnershipChunkTargetTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, chunk pluginsdk.UsageOwnershipClaimChunkV1) (string, error) {
	expired, err := r.usageOwnershipGenerationExpiredTx(ctx, tx, generation.GenerationID)
	if err != nil {
		return "", err
	}
	if expired {
		return pluginsdk.UsageOwnershipStatusGenerationOverflowV1, nil
	}
	target, valid, err := r.usageOwnershipCurrentTargetTx(ctx, tx, generation, chunk.SubjectBinding, chunk.SourceHandle)
	if err != nil {
		return "", err
	}
	if !valid || !ownershipSnapshotTargetIsEligible(target) {
		return pluginsdk.UsageOwnershipStatusAuthorizationChangedV1, nil
	}
	return pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func (r *Repository) usageOwnershipChunkReplayTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, chunk pluginsdk.UsageOwnershipClaimChunkV1, digest []byte) (pluginsdk.UsageOwnershipClaimChunkResultV1, error) {
	var priorDigest string
	if err := tx.GetContext(ctx, &priorDigest, r.db.Rebind(`SELECT chunk_digest FROM usage_ownership_chunks WHERE generation_id = ? AND binding_id = ? AND chunk_index = ?`), generation.GenerationID, chunk.SubjectBinding, chunk.ChunkIndex); err == nil && priorDigest == ownershipHexDigest(digest) {
		return ownershipChunkResult(pluginsdk.UsageOwnershipStatusAcceptedV1, chunk), nil
	}
	return ownershipChunkResult(pluginsdk.UsageOwnershipStatusConflictV1, chunk), nil
}

func (r *Repository) usageOwnershipExistingChunkTx(ctx context.Context, tx *sqlx.Tx, generationID string, chunk pluginsdk.UsageOwnershipClaimChunkV1, digest []byte) (pluginsdk.UsageOwnershipClaimChunkResultV1, bool, error) {
	var existingDigest string
	err := tx.GetContext(ctx, &existingDigest, r.db.Rebind(`SELECT chunk_digest FROM usage_ownership_chunks
		WHERE generation_id = ? AND binding_id = ? AND chunk_index = ?`), generationID, chunk.SubjectBinding, chunk.ChunkIndex)
	if errors.Is(err, sql.ErrNoRows) {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, false, nil
	}
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, false, err
	}
	status := pluginsdk.UsageOwnershipStatusAcceptedV1
	if existingDigest != ownershipHexDigest(digest) {
		status = pluginsdk.UsageOwnershipStatusConflictV1
	}
	return ownershipChunkResult(status, chunk), true, nil
}

func (r *Repository) validateOwnershipChunkManifestTx(ctx context.Context, tx *sqlx.Tx, generationID string, chunk pluginsdk.UsageOwnershipClaimChunkV1) (string, error) {
	var manifest struct {
		Operation          string `db:"operation"`
		ExpectedClaimCount int64  `db:"expected_claim_count"`
		ExpectedChunkCount int64  `db:"expected_chunk_count"`
		ReceivedClaimCount int64  `db:"received_claim_count"`
	}
	err := tx.GetContext(ctx, &manifest, r.db.Rebind(`SELECT operation,expected_claim_count,expected_chunk_count,received_claim_count
		FROM usage_ownership_manifests WHERE generation_id = ? AND binding_id = ? AND source_handle = ?`), generationID, chunk.SubjectBinding, ownershipHexDigest(chunk.SourceHandle))
	if errors.Is(err, sql.ErrNoRows) {
		return pluginsdk.UsageOwnershipStatusAcceptedV1, nil
	}
	if err != nil {
		return "", err
	}
	if manifest.Operation != pluginsdk.UsageOwnershipSourceReplaceV1 || int64(chunk.ChunkIndex) >= manifest.ExpectedChunkCount || manifest.ReceivedClaimCount+int64(len(chunk.Claims)) > manifest.ExpectedClaimCount {
		return pluginsdk.UsageOwnershipStatusConflictV1, nil
	}
	return pluginsdk.UsageOwnershipStatusAcceptedV1, nil
}

func ownershipClaimChunkPayloadAndOrdinals(claims []pluginsdk.UsageOwnershipClaimV1) ([]byte, []int64, error) {
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return nil, nil, err
	}
	ordinals := make([]int64, 0, len(claims))
	seenOrdinals := make(map[uint64]struct{}, len(claims))
	for _, claim := range claims {
		if claim.SourceOrdinal > math.MaxInt64 {
			return nil, nil, errors.New("usage ownership source ordinal exceeds the retained storage limit")
		}
		if _, ok := seenOrdinals[claim.SourceOrdinal]; ok {
			return nil, nil, errUsageOwnershipChunkConflict
		}
		seenOrdinals[claim.SourceOrdinal] = struct{}{}
		ordinals = append(ordinals, int64(claim.SourceOrdinal))
	}
	return claimsJSON, ordinals, nil
}

func (r *Repository) persistUsageOwnershipClaimChunkTx(ctx context.Context, tx *sqlx.Tx, source string, generation usageOwnershipGenerationRow, chunk pluginsdk.UsageOwnershipClaimChunkV1, digest, claimsJSON []byte, chunkBytes int64) (pluginsdk.UsageOwnershipClaimChunkResultV1, error) {
	now := time.Now().UTC()
	_, err := tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_chunks
		(generation_id,scope_id,binding_id,source_handle,chunk_index,chunk_digest,claim_count,byte_count)
		VALUES (?,?,?,?,?,?,?,?)`), generation.GenerationID, generation.ScopeID, chunk.SubjectBinding, ownershipHexDigest(chunk.SourceHandle),
		chunk.ChunkIndex, ownershipHexDigest(digest), len(chunk.Claims), chunkBytes)
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	for _, claim := range chunk.Claims {
		payload, err := json.Marshal(claim)
		if err != nil {
			return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
		}
		payloadDigest := sha256.Sum256(payload)
		keyDigest := ""
		if claim.KeyPresent {
			keyDigest = ownershipHexDigest(claim.KeyDigest)
		}
		_, err = tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_claims
			(claim_id,generation_id,scope_id,collector,binding_id,source_handle,source_order_rank,reader_semantics_version,source_ordinal,
			 key_present,key_digest,payload_digest,payload,encoded_bytes,created_at)
			VALUES (?,?,?,?,?,?,0,'',?,?,?,?,?,?,?)`), uuid.NewString(), generation.GenerationID, generation.ScopeID, source, chunk.SubjectBinding,
			ownershipHexDigest(chunk.SourceHandle), int64(claim.SourceOrdinal), boolInt(claim.KeyPresent), keyDigest, hex.EncodeToString(payloadDigest[:]), string(payload), len(payload), now)
		if err != nil {
			return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
		}
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_generations
		SET chunk_count = chunk_count + 1, claim_count = claim_count + ?, byte_count = byte_count + ?, updated_at = ?
		WHERE generation_id = ? AND state = 'staging'`), len(chunk.Claims), chunkBytes, now, generation.GenerationID)
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_manifests SET received_chunk_count = received_chunk_count + 1,
		received_claim_count = received_claim_count + ? WHERE generation_id = ? AND binding_id = ? AND source_handle = ?`),
		len(chunk.Claims), generation.GenerationID, chunk.SubjectBinding, ownershipHexDigest(chunk.SourceHandle))
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	return ownershipChunkResult(pluginsdk.UsageOwnershipStatusAcceptedV1, chunk), nil
}

func ownershipChunkResult(status string, chunk pluginsdk.UsageOwnershipClaimChunkV1) pluginsdk.UsageOwnershipClaimChunkResultV1 {
	return pluginsdk.UsageOwnershipClaimChunkResultV1{
		Status: status, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1,
		SourceHandle: append([]byte(nil), chunk.SourceHandle...), SubjectBinding: chunk.SubjectBinding, AcceptedChunkIndex: chunk.ChunkIndex,
	}
}

func (r *Repository) usageOwnershipCurrentTargetTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, binding string, handle []byte) (usageOwnershipSnapshotTarget, bool, error) {
	var target usageOwnershipSnapshotTarget
	err := tx.GetContext(ctx, &target, r.db.Rebind(`SELECT b.binding_id,b.scope_id,b.external_session_id,b.source_scope_status,sg.source_handle,
		EXISTS(SELECT 1 FROM usage_collection_grants g WHERE g.source = ? AND g.binding_id = b.binding_id AND g.scope_id = b.scope_id) AS granted
		FROM usage_collection_snapshot_grants sg JOIN usage_collection_bindings b ON b.binding_id = sg.binding_id AND b.scope_id = sg.scope_id
		WHERE sg.snapshot_id = ? AND sg.scope_id = ? AND sg.source = ? AND sg.binding_id = ?`), generation.Collector,
		generation.TargetSnapshotID, generation.ScopeID, generation.Collector, binding)
	if errors.Is(err, sql.ErrNoRows) {
		return usageOwnershipSnapshotTarget{}, false, nil
	}
	if err != nil {
		return usageOwnershipSnapshotTarget{}, false, err
	}
	if target.ScopeStatus, err = r.currentUsageSourceStatusTx(ctx, tx, binding); err != nil {
		return usageOwnershipSnapshotTarget{}, false, err
	}
	if target.ScopeID != generation.ScopeID || target.BindingID != binding || target.SourceHandle == "" || target.SourceHandle != ownershipHexDigest(handle) {
		return target, false, nil
	}
	key, err := r.usageOwnershipNamespaceKeyTx(ctx, tx, generation.ScopeID, generation.Collector)
	if err != nil {
		return target, false, err
	}
	derived, err := pluginsdk.ComputeUsageTranscriptHandle(key, target.ExternalID)
	if err != nil || ownershipHexDigest(derived) != target.SourceHandle {
		return target, false, nil
	}
	return target, true, nil
}

var errUsageOwnershipChunkConflict = errors.New("usage ownership claim ordinal already staged")

func (r *Repository) usageOwnershipOrdinalsAvailableTx(ctx context.Context, tx *sqlx.Tx, generationID, binding string, ordinals []int64) error {
	if len(ordinals) == 0 {
		return nil
	}
	if len(ordinals) > pluginsdk.UsageOwnershipMaxClaimsPerChunkV1 {
		return errUsageOwnershipChunkConflict
	}
	arguments := make([]any, 0, len(ordinals)+2)
	arguments = append(arguments, generationID, binding)
	for _, ordinal := range ordinals {
		arguments = append(arguments, ordinal)
	}
	query := `SELECT COUNT(*) FROM usage_ownership_claims WHERE generation_id = ? AND binding_id = ? AND source_ordinal IN (` + placeholders(len(ordinals)) + `)`
	var count int64
	if err := tx.GetContext(ctx, &count, r.db.Rebind(query), arguments...); err != nil {
		return err
	}
	if count != 0 {
		return errUsageOwnershipChunkConflict
	}
	return nil
}

func parseOwnershipHandle(value string) ([]byte, error) {
	handle, err := hex.DecodeString(value)
	if err != nil || len(handle) != pluginsdk.UsageOwnershipDigestSizeV1 {
		return nil, errors.New("usage ownership source handle is invalid")
	}
	return handle, nil
}

func ownershipSnapshotTargetIsEligible(target usageOwnershipSnapshotTarget) bool {
	return target.ScopeStatus == usageSourceEligible && target.Granted
}
