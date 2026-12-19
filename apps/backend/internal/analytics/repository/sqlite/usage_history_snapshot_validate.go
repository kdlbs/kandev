package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
)

type usageTargetSnapshotAuthorization struct {
	UpperBound     int64  `db:"upper_bound"`
	ScopeID        string `db:"scope_id"`
	OrganizationID string `db:"organization_id"`
	ErasureActive  bool   `db:"erasure_active"`
	GrantRevoked   bool   `db:"grant_revoked"`
}

func (r *Repository) validateExistingUsageTargetSnapshot(
	ctx context.Context,
	source string,
	query pluginsdk.UsageCollectionTargetQueryV1,
) (pluginsdk.UsageCollectionTargetPageV1, error) {
	if !validExistingUsageTargetSnapshotQuery(ctx, query) {
		return pluginsdk.UsageCollectionTargetPageV1{}, ErrUsageNotVisible
	}
	var authorization usageTargetSnapshotAuthorization
	err := r.ro.GetContext(ctx, &authorization, r.ro.Rebind(`SELECT s.upper_bound,COALESCE(w.org_id,'') AS organization_id,s.scope_id,
		EXISTS(SELECT 1 FROM usage_scope_fences f WHERE
			(f.fence_kind='workspace' AND f.fence_id=w.id OR f.fence_kind='organization' AND f.fence_id=COALESCE(w.org_id,''))
			AND f.state <> ?) AS erasure_active,
		EXISTS(SELECT 1 FROM usage_collection_snapshot_grants sg WHERE sg.snapshot_id=s.snapshot_id AND sg.scope_id=s.scope_id AND sg.source=s.source
			AND NOT EXISTS(SELECT 1 FROM usage_collection_grants g WHERE g.source=sg.source AND g.scope_id=sg.scope_id AND g.binding_id=sg.binding_id)) AS grant_revoked
		FROM usage_collection_snapshots s JOIN workspaces w ON w.id=s.workspace_id
		WHERE s.snapshot_id=? AND s.source=? AND s.workspace_id=?`),
		usageFenceActive, query.SnapshotID, source, query.WorkspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return pluginsdk.UsageCollectionTargetPageV1{}, ErrUsageNotVisible
	}
	if err != nil {
		return pluginsdk.UsageCollectionTargetPageV1{}, err
	}
	if !validUsageTargetSnapshotAuthorization(ctx, query, authorization) {
		return pluginsdk.UsageCollectionTargetPageV1{}, ErrUsageNotVisible
	}
	return pluginsdk.UsageCollectionTargetPageV1{SnapshotID: query.SnapshotID, SnapshotUpperBound: authorization.UpperBound}, nil
}

func validExistingUsageTargetSnapshotQuery(ctx context.Context, query pluginsdk.UsageCollectionTargetQueryV1) bool {
	return query.WorkspaceID != "" && query.SnapshotID != "" && query.Cursor == "" && query.Limit == 1 &&
		query.CurrentTarget == nil && usagehistory.WorkspaceAllowed(ctx, query.WorkspaceID)
}

func validUsageTargetSnapshotAuthorization(ctx context.Context, query pluginsdk.UsageCollectionTargetQueryV1, authorization usageTargetSnapshotAuthorization) bool {
	if authorization.ScopeID != usageScopeID(query.WorkspaceID, authorization.OrganizationID) || authorization.ErasureActive || authorization.GrantRevoked {
		return false
	}
	identity, ok := authn.IdentityFromContext(ctx)
	if ok && !identity.Synthetic && (identity.Instance || identity.OrgID != authorization.OrganizationID) {
		return false
	}
	return true
}
