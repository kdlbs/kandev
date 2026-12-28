package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

func (r *Repository) collectSupersededUsageOwnershipTx(ctx context.Context, tx *sqlx.Tx, limit int) (bool, error) {
	limit = projectionLimit(limit)
	var scope string
	query := `SELECT s.scope_id FROM usage_ownership_scope_state s
		JOIN usage_ownership_generations current_generation ON current_generation.generation_id=s.current_generation_id
		WHERE current_generation.state='committed' AND (
			EXISTS(SELECT 1 FROM ` + supersededOwnershipClaimGroupsSQL("s.scope_id") + ` superseded)
			OR EXISTS(SELECT 1 FROM usage_ownership_chunks c JOIN usage_ownership_generations g ON g.generation_id=c.generation_id
				WHERE c.scope_id=s.scope_id AND g.state='committed' AND ` + ownershipClaimNotCurrentSQL("c", "g.collector") + `)
			OR EXISTS(SELECT 1 FROM usage_ownership_manifest_pages p JOIN usage_ownership_generations g ON g.generation_id=p.generation_id
				WHERE p.scope_id=s.scope_id AND g.state='committed' AND NOT (` + ownershipGenerationLatestSQL("g") + `))
			OR EXISTS(SELECT 1 FROM usage_ownership_manifests m JOIN usage_ownership_generations g ON g.generation_id=m.generation_id
				WHERE m.scope_id=s.scope_id AND g.state='committed' AND NOT (` + ownershipGenerationLatestSQL("g") + `)
				AND ` + ownershipManifestNotCurrentSQL("m", "g") + `)
		) ORDER BY s.updated_at,s.scope_id LIMIT 1`
	err := tx.QueryRowxContext(ctx, query).Scan(&scope)
	if errors.Is(err, sql.ErrNoRows) {
		return true, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	if _, err := r.lockUsageOwnershipPublishStateTx(ctx, tx, scope); err != nil {
		return false, err
	}
	for _, statement := range ownershipCompactionDeletes(scope, limit) {
		result, err := tx.ExecContext(ctx, r.db.Rebind(statement.query), statement.args...)
		if err != nil {
			return false, err
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return false, err
		}
		if deleted == int64(limit) {
			return false, tx.Commit()
		}
	}
	return true, tx.Commit()
}

type ownershipCompactionDelete struct {
	query string
	args  []any
}

func ownershipCompactionDeletes(scope string, limit int) []ownershipCompactionDelete {
	return []ownershipCompactionDelete{
		{
			query: `DELETE FROM usage_ownership_claims WHERE claim_id IN (
				SELECT c.claim_id FROM ` + supersededOwnershipClaimGroupsSQL("?") + ` superseded
				JOIN usage_ownership_claims c ON c.scope_id=superseded.scope_id AND c.generation_id=superseded.generation_id
					AND c.binding_id=superseded.binding_id AND c.source_handle=superseded.source_handle
					AND c.collector=superseded.collector
				LIMIT ?)`,
			args: []any{scope, limit},
		},
		{
			query: `DELETE FROM usage_ownership_chunks WHERE (generation_id,binding_id,chunk_index) IN (
				SELECT c.generation_id,c.binding_id,c.chunk_index FROM usage_ownership_chunks c JOIN usage_ownership_generations g ON g.generation_id=c.generation_id
				WHERE c.scope_id=? AND g.state='committed' AND ` + ownershipClaimNotCurrentSQL("c", "g.collector") + ` LIMIT ?)`,
			args: []any{scope, limit},
		},
		{
			query: `DELETE FROM usage_ownership_manifest_pages WHERE (generation_id,page_index) IN (
				SELECT p.generation_id,p.page_index FROM usage_ownership_manifest_pages p JOIN usage_ownership_generations g ON g.generation_id=p.generation_id
				WHERE p.scope_id=? AND g.state='committed' AND NOT (` + ownershipGenerationLatestSQL("g") + `) LIMIT ?)`,
			args: []any{scope, limit},
		},
		{
			query: `DELETE FROM usage_ownership_manifests WHERE (generation_id,binding_id) IN (
				SELECT m.generation_id,m.binding_id FROM usage_ownership_manifests m JOIN usage_ownership_generations g ON g.generation_id=m.generation_id
				WHERE m.scope_id=? AND g.state='committed' AND NOT (` + ownershipGenerationLatestSQL("g") + `)
				AND ` + ownershipManifestNotCurrentSQL("m", "g") + ` LIMIT ?)`,
			args: []any{scope, limit},
		},
	}
}

// supersededOwnershipClaimGroupsSQL selects the distinct claim sources that no
// longer back the current report. Every claim in a group shares all columns the
// currency check reads, so the check runs once per source, not once per claim.
func supersededOwnershipClaimGroupsSQL(scope string) string {
	return `(SELECT c.scope_id,c.generation_id,c.binding_id,c.source_handle,c.collector
		FROM (SELECT DISTINCT scope_id,generation_id,binding_id,source_handle,collector
			FROM usage_ownership_claims WHERE scope_id=` + scope + `) c
		JOIN usage_ownership_generations g ON g.generation_id=c.generation_id
		WHERE g.state='committed' AND ` + ownershipClaimNotCurrentSQL("c", "c.collector") + `)`
}

func ownershipClaimNotCurrentSQL(alias, collector string) string {
	return `NOT EXISTS (
		SELECT 1 FROM usage_ownership_generations active_generation
		JOIN usage_ownership_manifests active_manifest ON active_manifest.generation_id=active_generation.generation_id
		WHERE active_generation.scope_id=` + alias + `.scope_id AND active_generation.state='committed'
		AND active_generation.collector=` + collector + `
		AND ` + ownershipGenerationLatestSQL("active_generation") + `
		AND ` + alias + `.binding_id IN ` + ownershipBindingLineageSQL("active_manifest.binding_id") + ` AND active_manifest.source_handle=` + alias + `.source_handle
		AND active_manifest.operation IN ('replace','preserve')
		AND ` + alias + `.generation_id=CASE active_manifest.operation
			WHEN 'replace' THEN active_manifest.generation_id
			WHEN 'preserve' THEN (
				SELECT prior.generation_id FROM usage_ownership_manifests prior
				JOIN usage_ownership_generations prior_generation ON prior_generation.generation_id=prior.generation_id
				WHERE prior.scope_id=active_manifest.scope_id AND prior.binding_id IN ` + ownershipBindingLineageSQL("active_manifest.binding_id") + `
				AND prior.source_handle=active_manifest.source_handle AND prior.source_revision=active_manifest.source_revision
				AND prior.operation='replace' AND prior_generation.collector=active_generation.collector AND prior_generation.state='committed'
				ORDER BY prior_generation.published_scope_generation DESC,prior.generation_id DESC LIMIT 1
			)
		END
	)`
}

func ownershipManifestNotCurrentSQL(manifestAlias, generationAlias string) string {
	return `NOT EXISTS (
		SELECT 1 FROM usage_ownership_generations active_generation
		JOIN usage_ownership_manifests active_manifest ON active_manifest.generation_id=active_generation.generation_id
		WHERE active_generation.scope_id=` + manifestAlias + `.scope_id AND active_generation.collector=` + generationAlias + `.collector
		AND active_generation.state='committed' AND active_manifest.operation='preserve'
		AND ` + ownershipGenerationLatestSQL("active_generation") + `
		AND ` + manifestAlias + `.binding_id IN ` + ownershipBindingLineageSQL("active_manifest.binding_id") + ` AND active_manifest.source_handle=` + manifestAlias + `.source_handle
		AND active_manifest.source_revision=` + manifestAlias + `.source_revision AND ` + manifestAlias + `.operation='replace'
		AND ` + manifestAlias + `.generation_id=(
			SELECT prior.generation_id FROM usage_ownership_manifests prior
			JOIN usage_ownership_generations prior_generation ON prior_generation.generation_id=prior.generation_id
			WHERE prior.scope_id=active_manifest.scope_id AND prior.binding_id IN ` + ownershipBindingLineageSQL("active_manifest.binding_id") + `
			AND prior.source_handle=active_manifest.source_handle AND prior.source_revision=active_manifest.source_revision
			AND prior.operation='replace' AND prior_generation.collector=active_generation.collector AND prior_generation.state='committed'
			ORDER BY prior_generation.published_scope_generation DESC,prior.generation_id DESC LIMIT 1
		)
	)`
}

func ownershipGenerationLatestSQL(alias string) string {
	return `NOT EXISTS (
		SELECT 1 FROM usage_ownership_generations newer
		WHERE newer.scope_id=` + alias + `.scope_id AND newer.collector=` + alias + `.collector AND newer.state='committed'
		AND (COALESCE(newer.published_scope_generation,0)>COALESCE(` + alias + `.published_scope_generation,0)
			OR (COALESCE(newer.published_scope_generation,0)=COALESCE(` + alias + `.published_scope_generation,0)
				AND (newer.updated_at>` + alias + `.updated_at OR (newer.updated_at=` + alias + `.updated_at AND newer.generation_id>` + alias + `.generation_id))))
	)`
}
