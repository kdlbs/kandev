package sqlite

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kdlbs/kandev/pluginsdk"
)

const (
	usageOwnershipGenerationStaging   = "staging"
	usageOwnershipGenerationSealed    = "sealed"
	usageOwnershipGenerationCommitted = "committed"
	usageOwnershipGenerationAborted   = "aborted"
	usageOwnershipGenerationTTL       = 24 * time.Hour
)

type usageOwnershipGenerationRow struct {
	GenerationID              string        `db:"generation_id"`
	ScopeID                   string        `db:"scope_id"`
	WorkspaceID               string        `db:"workspace_id"`
	Collector                 string        `db:"collector"`
	RequestID                 string        `db:"request_id"`
	SchemaVersion             int64         `db:"schema_version"`
	State                     string        `db:"state"`
	ReconstructLegacy         int64         `db:"reconstruct_legacy_observations"`
	LegacyReconstruction      int64         `db:"legacy_reconstruction_required"`
	DeltaGeneration           int64         `db:"delta_generation"`
	BaseScopeGeneration       int64         `db:"base_scope_generation"`
	TargetSnapshotID          string        `db:"target_snapshot_id"`
	SnapshotUpperBound        int64         `db:"snapshot_upper_bound"`
	InventoryDigest           string        `db:"inventory_digest"`
	ExpectedSourceCount       int64         `db:"expected_source_count"`
	ExpectedManifestPageCount int64         `db:"expected_manifest_page_count"`
	SealedManifestDigest      string        `db:"sealed_manifest_digest"`
	ReceiptID                 string        `db:"receipt_id"`
	PublishedScopeGeneration  sql.NullInt64 `db:"published_scope_generation"`
	SourceCount               int64         `db:"source_count"`
	ChunkCount                int64         `db:"chunk_count"`
	ClaimCount                int64         `db:"claim_count"`
	ByteCount                 int64         `db:"byte_count"`
	CreatedAt                 time.Time     `db:"created_at"`
	UpdatedAt                 time.Time     `db:"updated_at"`
	ExpiresAt                 time.Time     `db:"expires_at"`
}

var _ interface {
	BeginUsageOwnershipGeneration(context.Context, string, pluginsdk.UsageOwnershipGenerationBeginRequestV1) (pluginsdk.UsageOwnershipGenerationV1, error)
	StageUsageOwnershipManifestPage(context.Context, string, pluginsdk.UsageOwnershipManifestPageV1) (pluginsdk.UsageOwnershipManifestPageResultV1, error)
	StageUsageOwnershipClaimChunk(context.Context, string, pluginsdk.UsageOwnershipClaimChunkV1) (pluginsdk.UsageOwnershipClaimChunkResultV1, error)
	SealUsageOwnershipGeneration(context.Context, string, pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, error)
	GetUsageOwnershipGenerationReceipt(context.Context, string, string) (pluginsdk.UsageOwnershipReceiptResultV1, error)
	AbortUsageOwnershipGeneration(context.Context, string, string) (pluginsdk.UsageOwnershipAbortResultV1, error)
} = (*Repository)(nil)

func (r *Repository) BeginUsageOwnershipGeneration(ctx context.Context, collector string, request pluginsdk.UsageOwnershipGenerationBeginRequestV1) (pluginsdk.UsageOwnershipGenerationV1, error) {
	source, err := collectorSource(collector)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	requestUUID, err := parseUsageOwnershipBeginRequest(request)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	return r.beginUsageOwnershipGeneration(ctx, source, request, requestUUID)
}

func (r *Repository) beginUsageOwnershipGeneration(ctx context.Context, source string, request pluginsdk.UsageOwnershipGenerationBeginRequestV1, requestUUID uuid.UUID) (pluginsdk.UsageOwnershipGenerationV1, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	defer func() { _ = tx.Rollback() }()
	scope, err := r.authorizedUsageScopeTx(ctx, tx, request.WorkspaceID)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	result, found, err := r.usageOwnershipExistingBeginTx(ctx, tx, scope, source, request, requestUUID, true)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	if found {
		return result, tx.Commit()
	}
	complete, err := r.validateNewUsageOwnershipBeginSnapshotTx(ctx, tx, request, source, scope)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	if !complete {
		return pluginsdk.UsageOwnershipGenerationV1{Status: pluginsdk.UsageOwnershipStatusIncompleteV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, nil
	}
	result, err = r.beginNewUsageOwnershipGenerationTx(ctx, tx, scope, source, request, requestUUID)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	return result, tx.Commit()
}

func (r *Repository) beginNewUsageOwnershipGenerationTx(ctx context.Context, tx *sqlx.Tx, scope, source string, request pluginsdk.UsageOwnershipGenerationBeginRequestV1, requestUUID uuid.UUID) (pluginsdk.UsageOwnershipGenerationV1, error) {
	if _, _, err := r.lockUsageProjectionScopeTx(ctx, tx, scope); err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	legacyRequired, err := r.hasUnownedLegacyUsageObservationsTx(ctx, tx, scope, source)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	if legacyRequired && (!request.ReconstructLegacyObservations || request.DeltaGeneration) {
		result := pluginsdk.UsageOwnershipGenerationV1{
			Status:                       pluginsdk.UsageOwnershipStatusLegacyReconstructionRequiredV1,
			SupportedSchemaVersion:       pluginsdk.UsageOwnershipSchemaVersionV1,
			LegacyReconstructionRequired: true,
		}
		return result, nil
	}
	baseGeneration, err := r.ensureUsageOwnershipScopeStateTx(ctx, tx, scope)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	// Serialize concurrent retries with the scope generation row, then check
	// the idempotency key again before creating a generation.
	result, found, err := r.usageOwnershipExistingBeginTx(ctx, tx, scope, source, request, requestUUID, false)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	if found {
		return result, nil
	}
	generation, key, err := r.insertUsageOwnershipGenerationTx(ctx, tx, scope, source, request, requestUUID, baseGeneration, legacyRequired)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	return usageOwnershipBeginResult(generation, key), nil
}

func (r *Repository) validateNewUsageOwnershipBeginSnapshotTx(ctx context.Context, tx *sqlx.Tx, request pluginsdk.UsageOwnershipGenerationBeginRequestV1, source, scope string) (bool, error) {
	var upper int64
	if err := tx.GetContext(ctx, &upper, r.db.Rebind(`SELECT upper_bound FROM usage_collection_snapshots WHERE snapshot_id = ? AND source = ? AND workspace_id = ? AND scope_id = ?`), request.TargetSnapshotID, source, request.WorkspaceID, scope); err != nil || upper != request.TargetSnapshotUpperBound {
		return false, ErrUsageNotVisible
	}
	return r.usageOwnershipSnapshotCompleteTx(ctx, tx, request.TargetSnapshotID, source, scope, upper)
}

func parseUsageOwnershipBeginRequest(request pluginsdk.UsageOwnershipGenerationBeginRequestV1) (uuid.UUID, error) {
	requestUUID, err := uuid.Parse(request.RequestID)
	if err != nil || requestUUID == uuid.Nil || request.WorkspaceID == "" || request.TargetSnapshotID == "" || request.TargetSnapshotUpperBound < 0 {
		return uuid.Nil, errors.New("invalid usage ownership generation request")
	}
	if len(request.WorkspaceID) > 200 || len(request.TargetSnapshotID) > 256 {
		return uuid.Nil, errors.New("usage ownership generation request exceeds the size limit")
	}
	return requestUUID, nil
}

func (r *Repository) usageOwnershipExistingBeginTx(ctx context.Context, tx *sqlx.Tx, scope, source string, request pluginsdk.UsageOwnershipGenerationBeginRequestV1, requestUUID uuid.UUID, validateStaging bool) (pluginsdk.UsageOwnershipGenerationV1, bool, error) {
	var generation usageOwnershipGenerationRow
	err := tx.GetContext(ctx, &generation, r.db.Rebind(`SELECT * FROM usage_ownership_generations WHERE scope_id = ? AND collector = ? AND request_id = ?`), scope, source, requestUUID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return pluginsdk.UsageOwnershipGenerationV1{}, false, nil
	}
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, false, err
	}
	if !usageOwnershipBeginRequestMatches(generation, request) {
		return pluginsdk.UsageOwnershipGenerationV1{Status: pluginsdk.UsageOwnershipStatusConflictV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, true, nil
	}
	key, err := r.usageOwnershipNamespaceKeyTx(ctx, tx, scope, source)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, false, err
	}
	result := usageOwnershipBeginResult(generation, key)
	if validateStaging && generation.State == usageOwnershipGenerationStaging {
		if err := r.validateExistingUsageOwnershipBeginTx(ctx, tx, generation, request, source, &result); err != nil {
			return pluginsdk.UsageOwnershipGenerationV1{}, false, err
		}
	}
	return result, true, nil
}

func usageOwnershipBeginRequestMatches(generation usageOwnershipGenerationRow, request pluginsdk.UsageOwnershipGenerationBeginRequestV1) bool {
	return generation.WorkspaceID == request.WorkspaceID && generation.TargetSnapshotID == request.TargetSnapshotID &&
		generation.SnapshotUpperBound == request.TargetSnapshotUpperBound && generation.SchemaVersion == int64(pluginsdk.UsageOwnershipSchemaVersionV1) &&
		generation.ReconstructLegacy == int64(boolInt(request.ReconstructLegacyObservations)) &&
		generation.DeltaGeneration == int64(boolInt(request.DeltaGeneration))
}

func (r *Repository) validateExistingUsageOwnershipBeginTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow, request pluginsdk.UsageOwnershipGenerationBeginRequestV1, source string, result *pluginsdk.UsageOwnershipGenerationV1) error {
	var upper int64
	if err := tx.GetContext(ctx, &upper, r.db.Rebind(`SELECT upper_bound FROM usage_collection_snapshots WHERE snapshot_id = ? AND source = ? AND workspace_id = ? AND scope_id = ?`), request.TargetSnapshotID, source, request.WorkspaceID, generation.ScopeID); err != nil || upper != request.TargetSnapshotUpperBound {
		result.Status = pluginsdk.UsageOwnershipStatusScopeChangedV1
	} else {
		complete, err := r.usageOwnershipSnapshotCompleteTx(ctx, tx, request.TargetSnapshotID, source, generation.ScopeID, upper)
		if err != nil {
			return err
		}
		if !complete {
			result.Status = pluginsdk.UsageOwnershipStatusIncompleteV1
		}
	}
	expired, err := r.usageOwnershipGenerationExpiredTx(ctx, tx, generation.GenerationID)
	if err != nil {
		return err
	}
	if expired {
		result.Status = pluginsdk.UsageOwnershipStatusGenerationOverflowV1
	}
	return nil
}

func (r *Repository) insertUsageOwnershipGenerationTx(ctx context.Context, tx *sqlx.Tx, scope, source string, request pluginsdk.UsageOwnershipGenerationBeginRequestV1, requestUUID uuid.UUID, baseGeneration int64, legacyRequired bool) (usageOwnershipGenerationRow, []byte, error) {
	key, err := r.usageOwnershipNamespaceKeyTx(ctx, tx, scope, source)
	if err != nil {
		return usageOwnershipGenerationRow{}, nil, err
	}
	generationID := uuid.NewString()
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_generations
		(generation_id,scope_id,workspace_id,collector,request_id,schema_version,state,reconstruct_legacy_observations,legacy_reconstruction_required,delta_generation,base_scope_generation,target_snapshot_id,snapshot_upper_bound,
		 inventory_digest,expected_source_count,expected_manifest_page_count,sealed_manifest_digest,receipt_id,source_count,chunk_count,claim_count,byte_count,
		 created_at,updated_at,expires_at)
		VALUES (?,?,?,?,?,?,'staging',?,?,?,?,?,?,'',0,0,'','',0,0,0,0,?,?,?)`),
		generationID, scope, request.WorkspaceID, source, requestUUID.String(), pluginsdk.UsageOwnershipSchemaVersionV1,
		boolInt(request.ReconstructLegacyObservations), boolInt(legacyRequired), boolInt(request.DeltaGeneration), baseGeneration, request.TargetSnapshotID, request.TargetSnapshotUpperBound, now, now, now.Add(usageOwnershipGenerationTTL))
	if err != nil {
		return usageOwnershipGenerationRow{}, nil, err
	}
	generation := usageOwnershipGenerationRow{
		GenerationID: generationID, ScopeID: scope, WorkspaceID: request.WorkspaceID, Collector: source,
		RequestID: requestUUID.String(), SchemaVersion: int64(pluginsdk.UsageOwnershipSchemaVersionV1), State: usageOwnershipGenerationStaging,
		ReconstructLegacy: int64(boolInt(request.ReconstructLegacyObservations)), LegacyReconstruction: int64(boolInt(legacyRequired)),
		DeltaGeneration: int64(boolInt(request.DeltaGeneration)), BaseScopeGeneration: baseGeneration, TargetSnapshotID: request.TargetSnapshotID, SnapshotUpperBound: request.TargetSnapshotUpperBound,
		CreatedAt: now, UpdatedAt: now, ExpiresAt: now.Add(usageOwnershipGenerationTTL),
	}
	return generation, key, nil
}

func usageOwnershipBeginResult(generation usageOwnershipGenerationRow, key []byte) pluginsdk.UsageOwnershipGenerationV1 {
	status := pluginsdk.UsageOwnershipStatusAcceptedV1
	switch generation.State {
	case usageOwnershipGenerationSealed:
		status = pluginsdk.UsageOwnershipStatusSealedV1
	case usageOwnershipGenerationCommitted:
		status = pluginsdk.UsageOwnershipStatusCommittedV1
	case usageOwnershipGenerationAborted:
		status = pluginsdk.UsageOwnershipStatusAbortedV1
	}
	return pluginsdk.UsageOwnershipGenerationV1{
		Status: status, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1,
		GenerationID: generation.GenerationID, NamespaceKey: append([]byte(nil), key...), BaseScopeGeneration: generation.BaseScopeGeneration,
		LegacyReconstructionRequired: generation.LegacyReconstruction != 0,
		Limits: pluginsdk.UsageOwnershipGenerationLimitsV1{
			MaxClaimsPerChunk: pluginsdk.UsageOwnershipMaxClaimsPerChunkV1, MaxChunkBytes: pluginsdk.UsageOwnershipMaxChunkBytesV1,
			MaxManifestPageBytes: pluginsdk.UsageOwnershipMaxManifestPageBytesV1,
			MaxSourcesPerPage:    pluginsdk.UsageOwnershipMaxSourcesPerPageV1, MaxManifestPages: pluginsdk.UsageOwnershipMaxManifestPagesV1,
			MaxSources: pluginsdk.UsageOwnershipMaxSourcesV1, MaxChunks: pluginsdk.UsageOwnershipMaxChunksV1,
			MaxGenerationBytes: pluginsdk.UsageOwnershipMaxGenerationBytesV1,
		},
	}
}

func (r *Repository) ensureUsageOwnershipScopeStateTx(ctx context.Context, tx *sqlx.Tx, scope string) (int64, error) {
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_scope_state (scope_id,scope_generation,current_generation_id,updated_at)
		VALUES (?,0,'',?) ON CONFLICT(scope_id) DO NOTHING`), scope, time.Now().UTC()); err != nil {
		return 0, err
	}
	query := `SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	var generation int64
	if err := tx.GetContext(ctx, &generation, r.db.Rebind(query), scope); err != nil {
		return 0, err
	}
	return generation, nil
}

func (r *Repository) usageOwnershipSnapshotCompleteTx(ctx context.Context, tx *sqlx.Tx, snapshotID, source, scope string, upper int64) (bool, error) {
	var targetCount, grantCount int64
	if err := tx.GetContext(ctx, &targetCount, r.db.Rebind(`SELECT COUNT(*) FROM usage_collection_bindings b WHERE b.scope_id = ? AND b.sequence <= ?
		AND NOT EXISTS (SELECT 1 FROM usage_collection_bindings n WHERE n.subject_id = b.subject_id AND n.sequence > b.sequence AND n.sequence <= ?)`), scope, upper, upper); err != nil {
		return false, err
	}
	if err := tx.GetContext(ctx, &grantCount, r.db.Rebind(`SELECT COUNT(*) FROM usage_collection_snapshot_grants WHERE snapshot_id = ? AND scope_id = ? AND source = ?`), snapshotID, scope, source); err != nil {
		return false, err
	}
	return targetCount == grantCount, nil
}

func (r *Repository) usageOwnershipGenerationExpiredTx(ctx context.Context, tx *sqlx.Tx, generationID string) (bool, error) {
	currentTimestamp := `CURRENT_TIMESTAMP`
	if dialect.IsPostgres(r.db.DriverName()) {
		currentTimestamp = `(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')`
	}
	var expired bool
	err := tx.GetContext(ctx, &expired, r.db.Rebind(`SELECT expires_at < `+currentTimestamp+` FROM usage_ownership_generations WHERE generation_id = ?`), generationID)
	return expired, err
}

func (r *Repository) ownershipGenerationTx(ctx context.Context, tx *sqlx.Tx, collector, generationID string, lock bool) (usageOwnershipGenerationRow, error) {
	var generation usageOwnershipGenerationRow
	query := `SELECT * FROM usage_ownership_generations WHERE generation_id = ? AND collector = ?`
	if err := tx.GetContext(ctx, &generation, r.db.Rebind(query), generationID, collector); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return usageOwnershipGenerationRow{}, ErrUsageNotVisible
		}
		return usageOwnershipGenerationRow{}, err
	}
	scope, err := r.authorizedUsageScopeTx(ctx, tx, generation.WorkspaceID)
	if err != nil || scope != generation.ScopeID {
		return usageOwnershipGenerationRow{}, ErrUsageNotVisible
	}
	if lock && dialect.IsPostgres(r.db.DriverName()) {
		if err := tx.GetContext(ctx, &generation, r.db.Rebind(query+` FOR UPDATE`), generationID, collector); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return usageOwnershipGenerationRow{}, ErrUsageNotVisible
			}
			return usageOwnershipGenerationRow{}, err
		}
		if generation.ScopeID != scope {
			return usageOwnershipGenerationRow{}, ErrUsageNotVisible
		}
	}
	return generation, nil
}

func (r *Repository) GetUsageOwnershipGenerationReceipt(ctx context.Context, collector, generationID string) (pluginsdk.UsageOwnershipReceiptResultV1, error) {
	source, err := collectorSource(collector)
	if err != nil {
		return pluginsdk.UsageOwnershipReceiptResultV1{}, err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return pluginsdk.UsageOwnershipReceiptResultV1{}, err
	}
	defer func() { _ = tx.Rollback() }()
	generation, err := r.ownershipGenerationTx(ctx, tx, source, generationID, false)
	if errors.Is(err, ErrUsageNotVisible) {
		return pluginsdk.UsageOwnershipReceiptResultV1{Status: pluginsdk.UsageOwnershipStatusNotFoundV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, nil
	}
	if err != nil {
		return pluginsdk.UsageOwnershipReceiptResultV1{}, err
	}
	if generation.State == usageOwnershipGenerationStaging {
		return pluginsdk.UsageOwnershipReceiptResultV1{Status: pluginsdk.UsageOwnershipStatusNotFoundV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, tx.Commit()
	}
	if generation.State == usageOwnershipGenerationAborted {
		return pluginsdk.UsageOwnershipReceiptResultV1{Status: pluginsdk.UsageOwnershipStatusAbortedV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, tx.Commit()
	}
	receipt, err := usageOwnershipReceiptFromRow(generation)
	if err != nil {
		return pluginsdk.UsageOwnershipReceiptResultV1{}, err
	}
	return pluginsdk.UsageOwnershipReceiptResultV1{
		Status: pluginsdk.UsageOwnershipStatusFoundV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1, Receipt: &receipt,
	}, tx.Commit()
}

func usageOwnershipReceiptFromRow(generation usageOwnershipGenerationRow) (pluginsdk.UsageOwnershipGenerationReceiptV1, error) {
	digest, err := hex.DecodeString(generation.SealedManifestDigest)
	if err != nil || len(digest) != pluginsdk.UsageOwnershipDigestSizeV1 || generation.ReceiptID == "" {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, errors.New("stored usage ownership receipt is invalid")
	}
	state := pluginsdk.UsageOwnershipReceiptStateSealedV1
	if generation.State == usageOwnershipGenerationCommitted {
		state = pluginsdk.UsageOwnershipReceiptStateCommittedV1
	}
	created := generation.CreatedAt.UTC().Format(time.RFC3339Nano)
	receipt := pluginsdk.UsageOwnershipGenerationReceiptV1{
		GenerationID: generation.GenerationID, ReceiptID: generation.ReceiptID, State: state,
		BaseScopeGeneration: generation.BaseScopeGeneration, ManifestDigest: digest, CreatedAt: &created,
	}
	if generation.PublishedScopeGeneration.Valid {
		value := generation.PublishedScopeGeneration.Int64
		receipt.PublishedScopeGeneration = &value
		completed := generation.UpdatedAt.UTC().Format(time.RFC3339Nano)
		receipt.CompletedAt = &completed
	}
	return receipt, nil
}

func (r *Repository) AbortUsageOwnershipGeneration(ctx context.Context, collector, generationID string) (pluginsdk.UsageOwnershipAbortResultV1, error) {
	source, err := collectorSource(collector)
	if err != nil {
		return pluginsdk.UsageOwnershipAbortResultV1{}, err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return pluginsdk.UsageOwnershipAbortResultV1{}, err
	}
	defer func() { _ = tx.Rollback() }()
	generation, err := r.ownershipGenerationTx(ctx, tx, source, generationID, true)
	if errors.Is(err, ErrUsageNotVisible) {
		return pluginsdk.UsageOwnershipAbortResultV1{Status: pluginsdk.UsageOwnershipStatusNotFoundV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, nil
	}
	if err != nil {
		return pluginsdk.UsageOwnershipAbortResultV1{}, err
	}
	if generation.State == usageOwnershipGenerationSealed {
		return pluginsdk.UsageOwnershipAbortResultV1{Status: pluginsdk.UsageOwnershipStatusSealedV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, tx.Commit()
	}
	if generation.State == usageOwnershipGenerationCommitted {
		return pluginsdk.UsageOwnershipAbortResultV1{Status: pluginsdk.UsageOwnershipStatusCommittedV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, tx.Commit()
	}
	if generation.State == usageOwnershipGenerationAborted {
		return pluginsdk.UsageOwnershipAbortResultV1{Status: pluginsdk.UsageOwnershipStatusAlreadyAbortedV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, tx.Commit()
	}
	if generation.State != usageOwnershipGenerationStaging {
		return pluginsdk.UsageOwnershipAbortResultV1{Status: pluginsdk.UsageOwnershipStatusConflictV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, tx.Commit()
	}
	if err := r.deleteUsageOwnershipGenerationBatchTx(ctx, tx, generation.GenerationID, generation.ScopeID, usageHistoryBatchLimit); err != nil {
		return pluginsdk.UsageOwnershipAbortResultV1{}, err
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`UPDATE usage_ownership_generations SET state = 'aborted',updated_at = ? WHERE generation_id = ? AND state = 'staging'`), time.Now().UTC(), generationID)
	if err != nil {
		return pluginsdk.UsageOwnershipAbortResultV1{}, err
	}
	return pluginsdk.UsageOwnershipAbortResultV1{Status: pluginsdk.UsageOwnershipStatusAbortedV1, SupportedSchemaVersion: pluginsdk.UsageOwnershipSchemaVersionV1}, tx.Commit()
}

func usageOwnershipGenerationIDValid(generationID string) bool {
	return generationID != "" && len(generationID) <= 256 && strings.TrimSpace(generationID) == generationID
}

func ownershipEncodedByteCount(value any) (int64, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return 0, err
	}
	return int64(len(encoded)), nil
}

func ownershipHexDigest(value []byte) string { return hex.EncodeToString(value) }
