package sqlite

import (
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipErasureDeletesStagedAndCommittedScopeData(t *testing.T) {
	runUsageOwnershipErasure(t, false)
}

func TestUsageOwnershipPostgresErasureDeletesStagedAndCommittedScopeData(t *testing.T) {
	runUsageOwnershipErasure(t, true)
}

func TestUsageOwnershipSchemaReplayPreservesStagedRows(t *testing.T) {
	runUsageOwnershipSchemaReplay(t, false)
}

func TestUsageOwnershipPostgresSchemaReplayPreservesStagedRows(t *testing.T) {
	runUsageOwnershipSchemaReplay(t, true)
}

func TestUsageOwnershipExpiredStagingCleanupRetainsAbortTombstone(t *testing.T) {
	runUsageOwnershipExpiredStagingCleanup(t, false)
}

func TestUsageOwnershipPostgresExpiredStagingCleanupRetainsAbortTombstone(t *testing.T) {
	runUsageOwnershipExpiredStagingCleanup(t, true)
}

func runUsageOwnershipErasure(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	require.NoError(t, tasks.CreateWorkspace(t.Context(), &models.Workspace{ID: "ws-2", Name: "Other", OrgID: "org-b"}))
	createCurrentTargetSessionInWorkspace(t, tasks, "ws-2", "task-2", "session-2", "00000000-0000-4000-8000-000000000002")

	scopeA := usageScopeID("ws-1", "org-a")
	scopeB := usageScopeID("ws-2", "org-b")
	seedUsageOwnershipErasureRows(t, repo, scopeA, "ws-1", "generation-a")
	seedUsageOwnershipErasureRows(t, repo, scopeB, "ws-2", "generation-b")
	require.Positive(t, usageOwnershipStorageBytes(t, repo, scopeA))
	require.Positive(t, usageOwnershipStorageBytes(t, repo, scopeB))

	repo.SetUsageHistoryEnabled(false)
	tx, err := repo.db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, repo.EraseWorkspaceUsageTx(t.Context(), tx, "ws-1"))
	require.NoError(t, tx.Commit())
	require.Zero(t, usageOwnershipStorageBytes(t, repo, scopeA))
	assertUsageOwnershipScopeRows(t, repo, scopeA, false)
	require.Positive(t, usageOwnershipStorageBytes(t, repo, scopeB), "workspace erasure must leave another scope intact")
	assertUsageOwnershipScopeRows(t, repo, scopeB, true)

	require.NoError(t, repo.EraseOrganizationUsage(t.Context(), "org-b"))
	require.Zero(t, usageOwnershipStorageBytes(t, repo, scopeB))
	assertUsageOwnershipScopeRows(t, repo, scopeB, false)
	tx, err = repo.db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	_, err = repo.authorizedUsageScopeTx(t.Context(), tx, "ws-2")
	require.ErrorIs(t, err, ErrUsageNotVisible, "a delayed stage retry cannot reopen an erased organization scope")
	require.NoError(t, tx.Rollback())
}

func runUsageOwnershipSchemaReplay(t *testing.T, postgres bool) {
	repo, _ := currentTargetDatabaseFixture(t, postgres)
	scope := usageScopeID("ws-1", "org-a")
	seedUsageOwnershipErasureRows(t, repo, scope, "ws-1", "replay-generation")
	before := usageOwnershipStorageBytes(t, repo, scope)
	_, err := NewWithDB(repo.db, repo.ro)
	require.NoError(t, err)
	require.Equal(t, before, usageOwnershipStorageBytes(t, repo, scope))
	assertUsageOwnershipScopeRows(t, repo, scope, true)
}

func runUsageOwnershipExpiredStagingCleanup(t *testing.T, postgres bool) {
	repo, _ := currentTargetDatabaseFixture(t, postgres)
	scope := usageScopeID("ws-1", "org-a")
	seedUsageOwnershipErasureRows(t, repo, scope, "ws-1", "cleanup-generation")
	_, err := repo.db.ExecContext(t.Context(), repo.db.Rebind(`UPDATE usage_ownership_generations SET expires_at = ? WHERE generation_id = ?`),
		time.Now().UTC().Add(-time.Hour), "cleanup-generation-staged")
	require.NoError(t, err)

	done := false
	for range 8 {
		var err error
		done, err = repo.collectExpiredUsageOwnershipGeneration(t.Context(), 1)
		require.NoError(t, err)
		if done {
			break
		}
	}
	require.True(t, done, "expired staging cleanup and bounded committed-generation compaction finish")

	var state string
	require.NoError(t, repo.db.GetContext(t.Context(), &state, repo.db.Rebind(`SELECT state FROM usage_ownership_generations WHERE generation_id = ?`), "cleanup-generation-staged"))
	require.Equal(t, "aborted", state)
	for _, table := range []string{"usage_ownership_claims", "usage_ownership_chunks", "usage_ownership_manifests", "usage_ownership_manifest_pages"} {
		var count int64
		require.NoError(t, repo.db.GetContext(t.Context(), &count, repo.db.Rebind(`SELECT COUNT(*) FROM `+table+` WHERE generation_id = ?`), "cleanup-generation-staged"))
		require.Zero(t, count, table)
	}
}

func seedUsageOwnershipErasureRows(t *testing.T, repo *Repository, scope, workspace, generation string) {
	t.Helper()
	collector := "plugin:collector-a"
	binding := "binding-" + workspace
	sharedKeyDigest := strings.Repeat("d", 64)
	_, err := repo.db.ExecContext(t.Context(), repo.db.Rebind(`INSERT INTO usage_ownership_namespaces
		(scope_id,collector,namespace_key,created_at) VALUES (?,?,?,CURRENT_TIMESTAMP)`), scope, collector, strings.Repeat("n", 64))
	require.NoError(t, err)
	_, err = repo.db.ExecContext(t.Context(), repo.db.Rebind(`INSERT INTO usage_collection_snapshot_grants
		(snapshot_id,scope_id,source,binding_id,source_handle) VALUES (?,?,?,?,'opaque-handle')`), "snapshot-"+workspace, scope, collector, binding)
	require.NoError(t, err)
	_, err = repo.db.ExecContext(t.Context(), repo.db.Rebind(`INSERT INTO usage_collection_snapshot_pins
		(scope_id,source,retention_role,snapshot_id) VALUES (?,?,?,?)`), scope, collector, usageSnapshotRetentionImportCurrent, "snapshot-"+workspace)
	require.NoError(t, err)
	_, err = repo.db.ExecContext(t.Context(), repo.db.Rebind(`INSERT INTO usage_ownership_scope_state
		(scope_id,scope_generation,current_generation_id,updated_at) VALUES (?,1,?,CURRENT_TIMESTAMP)`), scope, generation)
	require.NoError(t, err)
	_, err = repo.db.ExecContext(t.Context(), repo.db.Rebind(`INSERT INTO usage_ownership_outputs
		(scope_id,collector,identity_key,source_handle,binding_id,source_ordinal,reader_semantics_version,key_present,key_digest,
		 source_revision,item_id,payload_digest,generation_id)
		VALUES (?,?,?, 'source-handle', ?,0,'reader-v1',1,?,1,?,?,?)`), scope, collector, "identity-"+workspace,
		binding, sharedKeyDigest, "output-"+workspace, "output-digest", generation)
	require.NoError(t, err)
	for _, candidate := range []struct{ id, state string }{{generation + "-staged", "staging"}, {generation, "committed"}} {
		_, err = repo.db.ExecContext(t.Context(), repo.db.Rebind(`INSERT INTO usage_ownership_generations
			(generation_id,scope_id,workspace_id,collector,schema_version,state,base_scope_generation,target_snapshot_id,snapshot_upper_bound,
			 inventory_digest,expected_source_count,expected_manifest_page_count,created_at,updated_at,expires_at,receipt_id)
			VALUES (?,?,?,?,1,?,0,'snapshot',1,'inventory',1,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,?)`),
			candidate.id, scope, workspace, collector, candidate.state, "receipt-"+candidate.id)
		require.NoError(t, err)
		_, err = repo.db.ExecContext(t.Context(), repo.db.Rebind(`INSERT INTO usage_ownership_manifest_pages
			(generation_id,scope_id,page_index,page_digest,final_page,item_count,byte_count) VALUES (?,?,0,'page-digest',1,1,128)`), candidate.id, scope)
		require.NoError(t, err)
		_, err = repo.db.ExecContext(t.Context(), repo.db.Rebind(`INSERT INTO usage_ownership_manifests
			(generation_id,scope_id,page_index,binding_id,source_handle,source_order_rank,source_fingerprint,reader_semantics_version,
			 operation,expected_claim_count,expected_chunk_count,expected_prior_source_revision)
			VALUES (?,?,0,?,'source-handle',0,'source-fingerprint','reader-v1','replace',1,1,0)`), candidate.id, scope, binding)
		require.NoError(t, err)
		_, err = repo.db.ExecContext(t.Context(), repo.db.Rebind(`INSERT INTO usage_ownership_chunks
			(generation_id,scope_id,binding_id,chunk_index,chunk_digest,claim_count,byte_count) VALUES (?,?,?,0,'chunk-digest',1,256)`), candidate.id, scope, binding)
		require.NoError(t, err)
		_, err = repo.db.ExecContext(t.Context(), repo.db.Rebind(`INSERT INTO usage_ownership_claims
			(claim_id,generation_id,scope_id,collector,binding_id,source_handle,source_order_rank,reader_semantics_version,
			 source_ordinal,key_present,key_digest,payload_digest,payload,encoded_bytes,created_at)
			VALUES (?,?,?,?,?,'source-handle',0,'reader-v1',1,1,?,'payload-digest','{"model":"fixture","tokens":{"input":10}}',256,CURRENT_TIMESTAMP)`),
			"claim-"+candidate.id, candidate.id, scope, collector, binding, sharedKeyDigest)
		require.NoError(t, err)
	}
}

func usageOwnershipStorageBytes(t *testing.T, repo *Repository, scope string) int64 {
	t.Helper()
	var bytes int64
	for _, statement := range []string{
		`SELECT COALESCE(SUM(LENGTH(binding_id)+LENGTH(source_handle)),0) FROM usage_collection_snapshot_grants WHERE scope_id = ?`,
		`SELECT COALESCE(SUM(LENGTH(retention_role)+LENGTH(snapshot_id)),0) FROM usage_collection_snapshot_pins WHERE scope_id = ?`,
		`SELECT COALESCE(SUM(LENGTH(namespace_key)),0) FROM usage_ownership_namespaces WHERE scope_id = ?`,
		`SELECT COALESCE(SUM(LENGTH(current_generation_id)),0) FROM usage_ownership_scope_state WHERE scope_id = ?`,
		`SELECT COALESCE(SUM(LENGTH(identity_key)+LENGTH(source_handle)+LENGTH(item_id)+LENGTH(payload_digest)),0) FROM usage_ownership_outputs WHERE scope_id = ?`,
		`SELECT COALESCE(SUM(LENGTH(generation_id)+LENGTH(receipt_id)),0) FROM usage_ownership_generations WHERE scope_id = ?`,
		`SELECT COALESCE(SUM(LENGTH(page_digest)),0) FROM usage_ownership_manifest_pages WHERE scope_id = ?`,
		`SELECT COALESCE(SUM(LENGTH(source_handle)+LENGTH(source_fingerprint)),0) FROM usage_ownership_manifests WHERE scope_id = ?`,
		`SELECT COALESCE(SUM(LENGTH(chunk_digest)),0) FROM usage_ownership_chunks WHERE scope_id = ?`,
		`SELECT COALESCE(SUM(encoded_bytes)+SUM(LENGTH(key_digest)+LENGTH(payload)),0) FROM usage_ownership_claims WHERE scope_id = ?`,
	} {
		var value int64
		require.NoError(t, repo.db.GetContext(t.Context(), &value, repo.db.Rebind(statement), scope))
		bytes += value
	}
	return bytes
}

func assertUsageOwnershipScopeRows(t *testing.T, repo *Repository, scope string, exists bool) {
	t.Helper()
	tables := []struct {
		name  string
		count int
	}{
		{name: "usage_collection_snapshot_grants", count: 1},
		{name: "usage_collection_snapshot_pins", count: 1},
		{name: "usage_ownership_namespaces", count: 1},
		{name: "usage_ownership_scope_state", count: 1},
		{name: "usage_ownership_outputs", count: 1},
		{name: "usage_ownership_generations", count: 2},
		{name: "usage_ownership_manifest_pages", count: 2},
		{name: "usage_ownership_manifests", count: 2},
		{name: "usage_ownership_chunks", count: 2},
		{name: "usage_ownership_claims", count: 2},
	}
	for _, table := range tables {
		var count int
		require.NoError(t, repo.db.GetContext(t.Context(), &count, repo.db.Rebind(`SELECT COUNT(*) FROM `+table.name+` WHERE scope_id = ?`), scope))
		if !exists {
			table.count = 0
		}
		require.Equal(t, table.count, count, table.name)
	}
}

func TestUsageOwnershipStorageBytesAreScopeBound(t *testing.T) {
	// This small fixture makes the storage check readable in failure output.
	// The cross-database lifecycle matrix above owns the actual cleanup contract.
	if testing.Short() {
		t.Skip("uses the retained usage database fixture")
	}
	repo, _ := currentTargetDatabaseFixture(t, false)
	scope := usageScopeID("ws-1", "org-a")
	seedUsageOwnershipErasureRows(t, repo, scope, "ws-1", "bytes-generation")
	var scopeRows int
	require.NoError(t, repo.db.Get(&scopeRows, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_claims WHERE scope_id = ?`), scope))
	require.Equal(t, 2, scopeRows)
	require.Greater(t, usageOwnershipStorageBytes(t, repo, scope), int64(512))
	var payload string
	require.NoError(t, repo.db.Get(&payload, repo.db.Rebind(`SELECT payload FROM usage_ownership_claims WHERE scope_id = ? LIMIT 1`), scope))
	require.NotContains(t, payload, "raw-key")
}
