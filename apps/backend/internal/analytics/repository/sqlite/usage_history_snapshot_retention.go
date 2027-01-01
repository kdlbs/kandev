package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kdlbs/kandev/pluginsdk"
)

const usageTargetSnapshotEphemeralRetention = 16

const (
	usageSnapshotRetentionImportPending  = "import_pending"
	usageSnapshotRetentionImportCurrent  = "import_current"
	usageSnapshotRetentionReconciliation = "reconciliation"
)

func validUsageSnapshotRetentionRole(role string) bool {
	switch role {
	case usageSnapshotRetentionImportPending, usageSnapshotRetentionImportCurrent, usageSnapshotRetentionReconciliation:
		return true
	default:
		return false
	}
}

func validUsageSnapshotRetentionQuery(ctx context.Context, query pluginsdk.UsageCollectionTargetQueryV1) bool {
	if query.WorkspaceID == "" || !usagehistory.WorkspaceAllowed(ctx, query.WorkspaceID) || query.CurrentTarget != nil ||
		query.ValidateSnapshotOnly || query.Cursor != "" || !validUsageSnapshotRetentionRole(query.SnapshotRetentionRole) {
		return false
	}
	if query.SnapshotID != "" && query.Limit != 1 {
		return false
	}
	if query.ReleaseSnapshotRetention {
		return query.SnapshotID != ""
	}
	return true
}

func (r *Repository) updateUsageCollectionSnapshotRetention(
	ctx context.Context,
	source string,
	query pluginsdk.UsageCollectionTargetQueryV1,
) (pluginsdk.UsageCollectionTargetPageV1, error) {
	if !validUsageSnapshotRetentionQuery(ctx, query) || query.SnapshotID == "" {
		return pluginsdk.UsageCollectionTargetPageV1{}, ErrUsageNotVisible
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return pluginsdk.UsageCollectionTargetPageV1{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockUsageCollectionSnapshotWorkspaceTx(ctx, tx, query.WorkspaceID); err != nil {
		return pluginsdk.UsageCollectionTargetPageV1{}, ErrUsageNotVisible
	}
	scope, err := r.authorizedUsageScopeTx(ctx, tx, query.WorkspaceID)
	if err != nil {
		return pluginsdk.UsageCollectionTargetPageV1{}, ErrUsageNotVisible
	}
	if query.ReleaseSnapshotRetention {
		return r.releaseUsageCollectionSnapshotRetentionTx(ctx, tx, source, scope, query)
	}
	return r.retainUsageCollectionSnapshotRetentionTx(ctx, tx, source, scope, query)
}

func (r *Repository) releaseUsageCollectionSnapshotRetentionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	source, scope string,
	query pluginsdk.UsageCollectionTargetQueryV1,
) (pluginsdk.UsageCollectionTargetPageV1, error) {
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM usage_collection_snapshot_pins
		WHERE scope_id=? AND source=? AND retention_role=? AND snapshot_id=?`), scope, source, query.SnapshotRetentionRole, query.SnapshotID); err != nil {
		return pluginsdk.UsageCollectionTargetPageV1{}, err
	}
	if err := r.compactUsageCollectionSnapshotsTx(ctx, tx, source, scope, ""); err != nil {
		return pluginsdk.UsageCollectionTargetPageV1{}, err
	}
	if err := tx.Commit(); err != nil {
		return pluginsdk.UsageCollectionTargetPageV1{}, err
	}
	return pluginsdk.UsageCollectionTargetPageV1{SnapshotID: query.SnapshotID, SnapshotRetentionApplied: true}, nil
}

func (r *Repository) retainUsageCollectionSnapshotRetentionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	source, scope string,
	query pluginsdk.UsageCollectionTargetQueryV1,
) (pluginsdk.UsageCollectionTargetPageV1, error) {
	authorization, err := r.usageCollectionSnapshotAuthorizationTx(ctx, tx, source, query)
	if err != nil || !validUsageTargetSnapshotAuthorization(ctx, query, authorization) || authorization.ScopeID != scope {
		return pluginsdk.UsageCollectionTargetPageV1{}, ErrUsageNotVisible
	}
	if err := r.pinUsageCollectionSnapshotTx(ctx, tx, scope, source, query.SnapshotRetentionRole, query.SnapshotID); err != nil {
		return pluginsdk.UsageCollectionTargetPageV1{}, err
	}
	if err := r.compactUsageCollectionSnapshotsTx(ctx, tx, source, scope, query.SnapshotID); err != nil {
		return pluginsdk.UsageCollectionTargetPageV1{}, err
	}
	if err := tx.Commit(); err != nil {
		return pluginsdk.UsageCollectionTargetPageV1{}, err
	}
	return pluginsdk.UsageCollectionTargetPageV1{
		SnapshotID: query.SnapshotID, SnapshotUpperBound: authorization.UpperBound, SnapshotRetentionApplied: true,
	}, nil
}

func (r *Repository) usageCollectionSnapshotAuthorizationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	source string,
	query pluginsdk.UsageCollectionTargetQueryV1,
) (usageTargetSnapshotAuthorization, error) {
	var authorization usageTargetSnapshotAuthorization
	err := tx.GetContext(ctx, &authorization, r.db.Rebind(`SELECT s.upper_bound,COALESCE(w.org_id,'') AS organization_id,s.scope_id,
		EXISTS(SELECT 1 FROM usage_scope_fences f WHERE
			(f.fence_kind='workspace' AND f.fence_id=w.id OR f.fence_kind='organization' AND f.fence_id=COALESCE(w.org_id,''))
			AND f.state <> ?) AS erasure_active,
		EXISTS(SELECT 1 FROM usage_collection_snapshot_grants sg WHERE sg.snapshot_id=s.snapshot_id AND sg.scope_id=s.scope_id AND sg.source=s.source
			AND NOT EXISTS(SELECT 1 FROM usage_collection_grants g WHERE g.source=sg.source AND g.scope_id=sg.scope_id AND g.binding_id=sg.binding_id)) AS grant_revoked
		FROM usage_collection_snapshots s JOIN workspaces w ON w.id=s.workspace_id
		WHERE s.snapshot_id=? AND s.source=? AND s.workspace_id=?`),
		usageFenceActive, query.SnapshotID, source, query.WorkspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return authorization, ErrUsageNotVisible
	}
	return authorization, err
}

func (r *Repository) pinUsageCollectionSnapshotTx(
	ctx context.Context,
	tx *sqlx.Tx,
	scope, source, role, snapshot string,
) error {
	if !validUsageSnapshotRetentionRole(role) {
		return ErrUsageNotVisible
	}
	_, err := tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_collection_snapshot_pins
		(scope_id,source,retention_role,snapshot_id,created_at) VALUES (?,?,?,?,?)
		ON CONFLICT(scope_id,source,retention_role) DO UPDATE SET snapshot_id=excluded.snapshot_id,created_at=excluded.created_at`),
		scope, source, role, snapshot, time.Now().UTC())
	return err
}

func (r *Repository) promoteUsageCollectionImportSnapshotTx(ctx context.Context, tx *sqlx.Tx, generation usageOwnershipGenerationRow) error {
	var pending string
	err := tx.GetContext(ctx, &pending, r.db.Rebind(`SELECT snapshot_id FROM usage_collection_snapshot_pins
		WHERE scope_id=? AND source=? AND retention_role=?`), generation.ScopeID, generation.Collector, usageSnapshotRetentionImportPending)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUsageNotVisible
	}
	if err != nil {
		return err
	}
	if pending != generation.TargetSnapshotID {
		return ErrUsageNotVisible
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_collection_snapshot_pins
		(scope_id,source,retention_role,snapshot_id,created_at) VALUES (?,?,?,?,?)
		ON CONFLICT(scope_id,source,retention_role) DO UPDATE SET snapshot_id=excluded.snapshot_id,created_at=excluded.created_at`),
		generation.ScopeID, generation.Collector, usageSnapshotRetentionImportCurrent, generation.TargetSnapshotID, time.Now().UTC()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM usage_collection_snapshot_pins
		WHERE scope_id=? AND source=? AND retention_role=?`), generation.ScopeID, generation.Collector, usageSnapshotRetentionImportPending); err != nil {
		return err
	}
	return r.compactUsageCollectionSnapshotsTx(ctx, tx, generation.Collector, generation.ScopeID, generation.TargetSnapshotID)
}

func (r *Repository) compactUsageCollectionSnapshotsTx(ctx context.Context, tx *sqlx.Tx, source, scope, current string) error {
	keep, err := r.usageCollectionSnapshotKeepSetTx(ctx, tx, source, scope, current)
	if err != nil {
		return err
	}
	return r.deleteEvictedUsageCollectionSnapshotsTx(ctx, tx, source, scope, keep)
}

func (r *Repository) usageCollectionSnapshotKeepSetTx(ctx context.Context, tx *sqlx.Tx, source, scope, current string) (map[string]struct{}, error) {
	if err := r.deleteInvalidUsageCollectionSnapshotPinsTx(ctx, tx, source, scope); err != nil {
		return nil, err
	}
	var pinned []string
	if err := tx.SelectContext(ctx, &pinned, r.db.Rebind(`SELECT snapshot_id FROM usage_collection_snapshot_pins WHERE scope_id=? AND source=?`), scope, source); err != nil {
		return nil, err
	}
	keep := make(map[string]struct{}, len(pinned)+usageTargetSnapshotEphemeralRetention+1)
	for _, snapshot := range pinned {
		keep[snapshot] = struct{}{}
	}
	var active []string
	if err := tx.SelectContext(ctx, &active, r.db.Rebind(`SELECT target_snapshot_id FROM usage_ownership_generations
		WHERE scope_id=? AND collector=? AND state IN (?,?) AND expires_at>?`),
		scope, source, usageOwnershipGenerationStaging, usageOwnershipGenerationSealed, time.Now().UTC()); err != nil {
		return nil, err
	}
	for _, snapshot := range active {
		keep[snapshot] = struct{}{}
	}
	if current != "" {
		keep[current] = struct{}{}
	}
	var ephemeral []string
	if err := tx.SelectContext(ctx, &ephemeral, r.db.Rebind(`SELECT s.snapshot_id FROM usage_collection_snapshots s
		WHERE s.scope_id=? AND s.source=?
		AND NOT EXISTS(SELECT 1 FROM usage_collection_snapshot_pins p WHERE p.scope_id=s.scope_id AND p.source=s.source AND p.snapshot_id=s.snapshot_id)
		AND NOT EXISTS(SELECT 1 FROM usage_ownership_generations g WHERE g.scope_id=s.scope_id AND g.collector=s.source
			AND g.target_snapshot_id=s.snapshot_id AND g.state IN (?,?) AND g.expires_at>?)
		ORDER BY s.created_at DESC,s.snapshot_id DESC`), scope, source, usageOwnershipGenerationStaging, usageOwnershipGenerationSealed, time.Now().UTC()); err != nil {
		return nil, err
	}
	addRecentEphemeralSnapshots(keep, ephemeral, current)
	return keep, nil
}

func (r *Repository) deleteInvalidUsageCollectionSnapshotPinsTx(ctx context.Context, tx *sqlx.Tx, source, scope string) error {
	_, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM usage_collection_snapshot_pins
		WHERE scope_id=? AND source=? AND (
			NOT EXISTS(SELECT 1 FROM usage_collection_snapshots s WHERE s.snapshot_id=usage_collection_snapshot_pins.snapshot_id AND s.scope_id=usage_collection_snapshot_pins.scope_id AND s.source=usage_collection_snapshot_pins.source)
			OR EXISTS(SELECT 1 FROM usage_collection_snapshot_grants sg WHERE sg.snapshot_id=usage_collection_snapshot_pins.snapshot_id AND sg.scope_id=usage_collection_snapshot_pins.scope_id AND sg.source=usage_collection_snapshot_pins.source
				AND NOT EXISTS(SELECT 1 FROM usage_collection_grants g WHERE g.source=sg.source AND g.scope_id=sg.scope_id AND g.binding_id=sg.binding_id))
			OR EXISTS(SELECT 1 FROM usage_collection_snapshots s JOIN workspaces w ON w.id=s.workspace_id
				JOIN usage_scope_fences f ON (f.fence_kind='workspace' AND f.fence_id=w.id OR f.fence_kind='organization' AND f.fence_id=COALESCE(w.org_id,''))
				WHERE s.snapshot_id=usage_collection_snapshot_pins.snapshot_id AND f.state<>?))`), scope, source, usageFenceActive)
	return err
}

func addRecentEphemeralSnapshots(keep map[string]struct{}, snapshots []string, current string) {
	retained := 0
	for _, snapshot := range snapshots {
		if snapshot == current {
			keep[snapshot] = struct{}{}
			retained++
			continue
		}
		if retained < usageTargetSnapshotEphemeralRetention {
			keep[snapshot] = struct{}{}
			retained++
		}
	}
}

func (r *Repository) deleteEvictedUsageCollectionSnapshotsTx(ctx context.Context, tx *sqlx.Tx, source, scope string, keep map[string]struct{}) error {
	var snapshots []string
	if err := tx.SelectContext(ctx, &snapshots, r.db.Rebind(`SELECT snapshot_id FROM usage_collection_snapshots WHERE scope_id=? AND source=?`), scope, source); err != nil {
		return err
	}
	for _, snapshot := range snapshots {
		if _, retained := keep[snapshot]; retained {
			continue
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM usage_collection_snapshot_grants WHERE snapshot_id=? AND scope_id=? AND source=?`), snapshot, scope, source); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM usage_collection_snapshots WHERE snapshot_id=? AND scope_id=? AND source=?`), snapshot, scope, source); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) lockUsageCollectionSnapshotWorkspaceTx(ctx context.Context, tx *sqlx.Tx, workspace string) error {
	if dialect.IsPostgres(r.db.DriverName()) {
		var workspaceID string
		if err := tx.GetContext(ctx, &workspaceID, r.db.Rebind(`SELECT id FROM workspaces WHERE id=? FOR UPDATE`), workspace); err != nil {
			return err
		}
	}
	return nil
}
