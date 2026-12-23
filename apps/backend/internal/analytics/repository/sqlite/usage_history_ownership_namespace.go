package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/pluginsdk"
)

func (r *Repository) usageOwnershipNamespaceKeyTx(ctx context.Context, tx *sqlx.Tx, scope, collector string) ([]byte, error) {
	var encoded string
	err := tx.GetContext(ctx, &encoded, r.db.Rebind(`SELECT namespace_key FROM usage_ownership_namespaces WHERE scope_id = ? AND collector = ?`), scope, collector)
	if errors.Is(err, sql.ErrNoRows) {
		key := make([]byte, pluginsdk.UsageOwnershipNamespaceKeySizeV1)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_namespaces (scope_id,collector,namespace_key) VALUES (?,?,?) ON CONFLICT(scope_id,collector) DO NOTHING`), scope, collector, hex.EncodeToString(key))
		if err != nil {
			return nil, err
		}
		if err := tx.GetContext(ctx, &encoded, r.db.Rebind(`SELECT namespace_key FROM usage_ownership_namespaces WHERE scope_id = ? AND collector = ?`), scope, collector); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	key, err := hex.DecodeString(encoded)
	if err != nil || len(key) != pluginsdk.UsageOwnershipNamespaceKeySizeV1 {
		return nil, errors.New("stored usage ownership namespace is invalid")
	}
	return key, nil
}

func (r *Repository) attachUsageOwnershipSourceHandleTx(ctx context.Context, tx *sqlx.Tx, collector string, target *retainedTarget) error {
	target.OwnershipSourceHandle = nil
	target.PriorOwnershipSource = nil
	if target.SourceScopeStatus == usageSourceEligible && target.ExternalSessionID != "" {
		if err := r.attachUsageAgentTx(ctx, tx, target); err != nil {
			return err
		}
	}
	if pluginsdk.ValidUsageTranscriptID(target.ExternalSessionID) {
		return r.attachReadableUsageOwnershipSourceTx(ctx, tx, collector, target)
	}
	return r.attachPriorUsageOwnershipSourceByBindingTx(ctx, tx, collector, target)
}

func (r *Repository) attachUsageAgentTx(ctx context.Context, tx *sqlx.Tx, target *retainedTarget) error {
	var created time.Time
	var raw []byte
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT t.created_at, ts.agent_profile_snapshot
		FROM task_sessions ts JOIN tasks t ON t.id=ts.task_id
		WHERE ts.id=? AND ts.task_id=? AND t.workspace_id=? AND COALESCE(NULLIF(ts.queue_incarnation_id,''),ts.id)=?`),
		target.SessionID, target.TaskID, target.WorkspaceID, target.SessionIncarnationID).Scan(&created, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil || usageTaskIncarnationID(created) != target.TaskIncarnationID || len(raw) == 0 {
		return err
	}
	var snapshot struct {
		AgentName string `json:"agent_name"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return err
	}
	target.AgentRegistryID = snapshot.AgentName
	return nil
}

func (r *Repository) attachReadableUsageOwnershipSourceTx(ctx context.Context, tx *sqlx.Tx, collector string, target *retainedTarget) error {
	key, err := r.usageOwnershipNamespaceKeyTx(ctx, tx, target.ScopeID, collector)
	if err != nil {
		return err
	}
	target.OwnershipSourceHandle, err = pluginsdk.ComputeUsageTranscriptHandle(key, target.ExternalSessionID)
	if err != nil {
		return err
	}
	target.PriorOwnershipSource, err = r.usageOwnershipPriorTargetTx(ctx, tx, collector, target.ScopeID, target.BindingID, ownershipHexDigest(target.OwnershipSourceHandle))
	return err
}

func (r *Repository) attachPriorUsageOwnershipSourceByBindingTx(ctx context.Context, tx *sqlx.Tx, collector string, target *retainedTarget) error {
	previousHandle, prior, err := r.usageOwnershipPriorHandleByBindingTx(ctx, tx, collector, target.ScopeID, target.BindingID)
	if err != nil {
		return err
	}
	target.OwnershipSourceHandle = previousHandle
	target.PriorOwnershipSource = prior
	return nil
}

func (r *Repository) usageOwnershipPriorHandleByBindingTx(ctx context.Context, tx *sqlx.Tx, collector, scope, binding string) ([]byte, *pluginsdk.UsageOwnershipPriorSourceV1, error) {
	generationID, err := r.ownershipLatestCommittedGenerationTx(ctx, tx, scope, collector)
	if err != nil || generationID == "" {
		return nil, nil, err
	}
	var prior usageOwnershipPriorSource
	err = tx.GetContext(ctx, &prior, r.db.Rebind(`SELECT source_handle,source_order_rank,source_fingerprint,reader_semantics_version,source_revision
		FROM usage_ownership_manifests WHERE generation_id = ? AND binding_id = ? AND operation IN ('replace','preserve')`), generationID, binding)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return usageOwnershipPriorTargetValues(prior)
}

func (r *Repository) usageOwnershipPriorTargetTx(ctx context.Context, tx *sqlx.Tx, collector, scope, binding, handle string) (*pluginsdk.UsageOwnershipPriorSourceV1, error) {
	generationID, err := r.ownershipLatestCommittedGenerationTx(ctx, tx, scope, collector)
	if err != nil || generationID == "" {
		return nil, err
	}
	var prior usageOwnershipPriorSource
	err = tx.GetContext(ctx, &prior, r.db.Rebind(`SELECT source_handle,source_order_rank,source_fingerprint,reader_semantics_version,source_revision
		FROM usage_ownership_manifests WHERE generation_id = ? AND binding_id = ? AND source_handle = ? AND operation IN ('replace','preserve')`),
		generationID, binding, handle)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_, metadata, err := usageOwnershipPriorTargetValues(prior)
	return metadata, err
}

func usageOwnershipPriorTargetValues(prior usageOwnershipPriorSource) ([]byte, *pluginsdk.UsageOwnershipPriorSourceV1, error) {
	handle, err := parseOwnershipHandle(prior.SourceHandle)
	if err != nil || prior.SourceOrderRank < 0 || prior.Revision <= 0 || prior.Fingerprint == "" || prior.Semantics == "" {
		return nil, nil, errors.New("stored usage ownership prior source is invalid")
	}
	return handle, &pluginsdk.UsageOwnershipPriorSourceV1{
		SourceOrderRank: uint64(prior.SourceOrderRank), SourceFingerprint: prior.Fingerprint,
		ReaderSemanticsVersion: prior.Semantics, SourceRevision: prior.Revision,
	}, nil
}
