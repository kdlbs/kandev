package sqlite

import (
	"context"

	"github.com/kandev/kandev/internal/db"
)

var usageOwnershipSchemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS usage_ownership_namespaces (
			scope_id TEXT NOT NULL, collector TEXT NOT NULL, namespace_key TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY(scope_id,collector))`,
	`CREATE TABLE IF NOT EXISTS usage_ownership_scope_state (
			scope_id TEXT PRIMARY KEY, scope_generation BIGINT NOT NULL DEFAULT 0,
			current_generation_id TEXT NOT NULL DEFAULT '', updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
	`CREATE TABLE IF NOT EXISTS usage_ownership_outputs (
			scope_id TEXT NOT NULL, collector TEXT NOT NULL, identity_key TEXT NOT NULL,
			source_handle TEXT NOT NULL, binding_id TEXT NOT NULL, source_ordinal BIGINT NOT NULL,
			reader_semantics_version TEXT NOT NULL, key_present INTEGER NOT NULL, key_digest TEXT NOT NULL DEFAULT '',
			source_revision BIGINT NOT NULL, item_id TEXT NOT NULL, payload_digest TEXT NOT NULL,
			generation_id TEXT NOT NULL, PRIMARY KEY(scope_id,collector,identity_key), UNIQUE(collector,item_id))`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_outputs_binding
			ON usage_ownership_outputs(scope_id,collector,binding_id,source_handle,source_ordinal)`,
	`CREATE TABLE IF NOT EXISTS usage_ownership_aggregate_splits (
			scope_id TEXT NOT NULL, collector TEXT NOT NULL, item_id TEXT NOT NULL, revision BIGINT NOT NULL,
			binding_id TEXT NOT NULL, step_id TEXT NOT NULL DEFAULT '', transition_id BIGINT NOT NULL DEFAULT 0,
			tokens_present INTEGER NOT NULL DEFAULT 0,
			input_tokens BIGINT, output_tokens BIGINT, cache_read_tokens BIGINT, cache_write_tokens BIGINT,
			reasoning_tokens BIGINT, total_tokens BIGINT,
			cost_present INTEGER NOT NULL DEFAULT 0, cost_amount_present INTEGER NOT NULL DEFAULT 0,
			cost_subcents BIGINT, currency TEXT NOT NULL DEFAULT '', cost_basis TEXT NOT NULL DEFAULT '',
			PRIMARY KEY(scope_id,collector,item_id,revision,step_id,transition_id))`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_splits_item ON usage_ownership_aggregate_splits(scope_id,collector,item_id)`,
	`CREATE TABLE IF NOT EXISTS usage_collection_snapshot_grants (
			snapshot_id TEXT NOT NULL, scope_id TEXT NOT NULL, source TEXT NOT NULL, binding_id TEXT NOT NULL, source_handle TEXT NOT NULL DEFAULT '',
			PRIMARY KEY(snapshot_id,binding_id))`,
	`CREATE INDEX IF NOT EXISTS idx_usage_snapshot_grants_scope_source
			ON usage_collection_snapshot_grants(scope_id,source,snapshot_id,binding_id)`,
	`CREATE TABLE IF NOT EXISTS usage_ownership_generations (
			generation_id TEXT PRIMARY KEY, scope_id TEXT NOT NULL, workspace_id TEXT NOT NULL, collector TEXT NOT NULL,
			request_id TEXT NOT NULL DEFAULT '', schema_version BIGINT NOT NULL, state TEXT NOT NULL,
			reconstruct_legacy_observations INTEGER NOT NULL DEFAULT 0, legacy_reconstruction_required INTEGER NOT NULL DEFAULT 0,
			delta_generation INTEGER NOT NULL DEFAULT 0,
			base_scope_generation BIGINT NOT NULL, target_snapshot_id TEXT NOT NULL, snapshot_upper_bound BIGINT NOT NULL,
			inventory_digest TEXT NOT NULL DEFAULT '', expected_source_count BIGINT NOT NULL DEFAULT 0, expected_manifest_page_count BIGINT NOT NULL DEFAULT 0,
			sealed_manifest_digest TEXT NOT NULL DEFAULT '', receipt_id TEXT NOT NULL DEFAULT '',
			published_scope_generation BIGINT,
		source_count BIGINT NOT NULL DEFAULT 0, chunk_count BIGINT NOT NULL DEFAULT 0,
			claim_count BIGINT NOT NULL DEFAULT 0, byte_count BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			expires_at TIMESTAMP NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS usage_ownership_manifest_pages (
			generation_id TEXT NOT NULL, scope_id TEXT NOT NULL, page_index BIGINT NOT NULL,
			page_digest TEXT NOT NULL, final_page INTEGER NOT NULL, item_count BIGINT NOT NULL, byte_count BIGINT NOT NULL,
			PRIMARY KEY(generation_id,page_index))`,
	`CREATE TABLE IF NOT EXISTS usage_ownership_manifests (
			generation_id TEXT NOT NULL, scope_id TEXT NOT NULL, page_index BIGINT NOT NULL,
			page_ordinal BIGINT NOT NULL DEFAULT 0, binding_id TEXT NOT NULL, source_handle TEXT NOT NULL,
			source_order_rank BIGINT NOT NULL, source_fingerprint TEXT NOT NULL, reader_semantics_version TEXT NOT NULL,
			operation TEXT NOT NULL, expected_claim_count BIGINT NOT NULL, expected_chunk_count BIGINT NOT NULL,
			expected_prior_source_revision BIGINT NOT NULL DEFAULT 0, source_revision BIGINT NOT NULL DEFAULT 0,
			daily_coverage TEXT NOT NULL DEFAULT '[]', inherited_daily_coverage TEXT NOT NULL DEFAULT '[]',
			received_claim_count BIGINT NOT NULL DEFAULT 0, received_chunk_count BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY(generation_id,binding_id))`,
	`CREATE TABLE IF NOT EXISTS usage_ownership_chunks (
			generation_id TEXT NOT NULL, scope_id TEXT NOT NULL, binding_id TEXT NOT NULL, source_handle TEXT NOT NULL DEFAULT '', chunk_index BIGINT NOT NULL,
			chunk_digest TEXT NOT NULL, claim_count BIGINT NOT NULL, byte_count BIGINT NOT NULL,
			PRIMARY KEY(generation_id,binding_id,chunk_index))`,
	`CREATE TABLE IF NOT EXISTS usage_ownership_claims (
			claim_id TEXT PRIMARY KEY, generation_id TEXT NOT NULL, scope_id TEXT NOT NULL, collector TEXT NOT NULL,
			binding_id TEXT NOT NULL, source_handle TEXT NOT NULL, source_order_rank BIGINT NOT NULL,
			reader_semantics_version TEXT NOT NULL, source_ordinal BIGINT NOT NULL, key_present INTEGER NOT NULL,
			key_digest TEXT NOT NULL DEFAULT '', payload_digest TEXT NOT NULL, payload TEXT NOT NULL,
			ownership_winner INTEGER NOT NULL DEFAULT 0,
			encoded_bytes BIGINT NOT NULL, created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(generation_id,binding_id,source_ordinal))`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_usage_ownership_generation_request
			ON usage_ownership_generations(scope_id,collector,request_id) WHERE request_id <> ''`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_generation_scope_state
			ON usage_ownership_generations(scope_id,state,expires_at)`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_manifest_binding
			ON usage_ownership_manifests(scope_id,binding_id,generation_id)`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_manifest_page
			ON usage_ownership_manifests(generation_id,page_index,binding_id)`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_manifest_rank
			ON usage_ownership_manifests(generation_id,source_order_rank)`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_manifest_handle
			ON usage_ownership_manifests(generation_id,source_handle, binding_id)`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_claim_reverse
			ON usage_ownership_claims(scope_id,binding_id,generation_id,source_order_rank,source_ordinal)`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_claim_generation
			ON usage_ownership_claims(generation_id,claim_id)`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_claim_key
			ON usage_ownership_claims(scope_id,collector,reader_semantics_version,key_digest,source_order_rank,binding_id)
			WHERE key_present = 1`,
}

var usageOwnershipSchemaMigrations = []string{
	`ALTER TABLE usage_collection_snapshot_grants ADD COLUMN source_handle TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE usage_ownership_manifests ADD COLUMN page_ordinal BIGINT NOT NULL DEFAULT 0`,
	`ALTER TABLE usage_ownership_manifests ADD COLUMN daily_coverage TEXT NOT NULL DEFAULT '[]'`,
	`ALTER TABLE usage_ownership_manifests ADD COLUMN inherited_daily_coverage TEXT NOT NULL DEFAULT '[]'`,
	`ALTER TABLE usage_ownership_chunks ADD COLUMN source_handle TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE usage_ownership_claims ADD COLUMN ownership_winner INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE usage_ownership_generations ADD COLUMN reconstruct_legacy_observations INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE usage_ownership_generations ADD COLUMN legacy_reconstruction_required INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE usage_ownership_generations ADD COLUMN delta_generation INTEGER NOT NULL DEFAULT 0`,
	`CREATE INDEX IF NOT EXISTS idx_usage_ownership_selected_claim
			ON usage_ownership_claims(scope_id,collector,reader_semantics_version,key_digest,source_order_rank,binding_id,source_handle,source_ordinal)
			WHERE ownership_winner = 1`,
}

func (r *Repository) ensureUsageOwnershipSchema(ctx context.Context) error {
	if err := r.ensureUsageOwnershipSchemaStatements(ctx); err != nil {
		return err
	}
	return r.applyUsageOwnershipSchemaMigrations(ctx)
}

func (r *Repository) ensureUsageOwnershipSchemaStatements(ctx context.Context) error {
	for _, statement := range usageOwnershipSchemaStatements {
		if _, err := r.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) applyUsageOwnershipSchemaMigrations(ctx context.Context) error {
	for _, migration := range usageOwnershipSchemaMigrations {
		if _, err := r.db.ExecContext(ctx, migration); err != nil && !db.IsDuplicateColumnError(err) {
			return err
		}
	}
	return nil
}
