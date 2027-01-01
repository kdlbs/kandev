package sqlite

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipWinnerMaterializationIndexesPriorIdentityAndKeepsTies(t *testing.T) {
	repo, _ := currentTargetDatabaseFixture(t, false)
	ctx := context.Background()
	scope := usageScopeID("ws-1", "org-a")
	source := "plugin:" + ownershipTestCollector
	sharedHandle := "opaque-source-handle"
	const priorGeneration = "prior-generation"
	const currentGeneration = "current-generation"

	for _, binding := range []string{"binding-a", "binding-b"} {
		_, err := repo.db.ExecContext(ctx, repo.db.Rebind(`INSERT INTO usage_ownership_manifests
			(generation_id,scope_id,page_index,binding_id,source_handle,source_order_rank,source_fingerprint,
			 reader_semantics_version,operation,expected_claim_count,expected_chunk_count,source_revision)
			VALUES(?,?,0,?,?,0,'fingerprint','semantics','replace',3,1,1)`),
			currentGeneration, scope, binding, sharedHandle)
		require.NoError(t, err)
	}
	insert := func(id, generation, binding string, ordinal int64, keyPresent int, keyDigest string, winner bool) {
		t.Helper()
		winnerValue := 0
		if winner {
			winnerValue = 1
		}
		_, err := repo.db.ExecContext(ctx, repo.db.Rebind(`INSERT INTO usage_ownership_claims
			(claim_id,generation_id,scope_id,collector,binding_id,source_handle,source_order_rank,
			 reader_semantics_version,source_ordinal,key_present,key_digest,payload_digest,payload,ownership_winner,encoded_bytes)
			VALUES(?,?,?,?,?,?,0,'semantics',?,?,?,?,'{}',?,2)`),
			id, generation, scope, source, binding, sharedHandle, ordinal, keyPresent, keyDigest,
			strings.Repeat("a", 64), winnerValue)
		require.NoError(t, err)
	}

	// The prior binding is deliberately not the lexical winner. A new tied
	// generation must keep its proven keyed and keyless assignment.
	insert("prior-keyless", priorGeneration, "binding-b", 0, 0, "", true)
	insert("prior-keyed", priorGeneration, "binding-b", 1, 1, strings.Repeat("b", 64), true)
	insert("current-a-keyless", currentGeneration, "binding-a", 0, 0, "", false)
	insert("current-a-keyed", currentGeneration, "binding-a", 1, 1, strings.Repeat("b", 64), false)
	insert("current-a-new", currentGeneration, "binding-a", 2, 1, strings.Repeat("c", 64), false)
	insert("current-b-keyless", currentGeneration, "binding-b", 0, 0, "", false)
	insert("current-b-keyed", currentGeneration, "binding-b", 1, 1, strings.Repeat("b", 64), false)

	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	generation := usageOwnershipGenerationRow{
		GenerationID: currentGeneration, ScopeID: scope, Collector: source,
	}
	require.NoError(t, repo.materializeUsageOwnershipWinnersTx(ctx, tx, generation))

	planRows, err := tx.QueryxContext(ctx, `EXPLAIN QUERY PLAN `+
		ownershipPublicationRankedCTE()+` SELECT identity_key FROM ranked`, ownershipPublicationCandidateArgs(generation)...)
	require.NoError(t, err)
	defer func() { _ = planRows.Close() }()
	var plan []string
	for planRows.Next() {
		var id, parent, detailOrder int
		var detail string
		require.NoError(t, planRows.Scan(&id, &parent, &detailOrder, &detail))
		plan = append(plan, detail)
	}
	require.NoError(t, planRows.Err())
	priorLookupPlan := strings.Join(plan, "\n")
	require.Contains(t, priorLookupPlan, "SEARCH prior USING")
	require.NotContains(t, priorLookupPlan, "SCAN prior")

	var winners []struct {
		ClaimID     string `db:"claim_id"`
		IdentityKey string `db:"identity_key"`
		BindingID   string `db:"binding_id"`
	}
	require.NoError(t, tx.SelectContext(ctx, &winners, `SELECT claim_id,identity_key,binding_id
		FROM usage_ownership_publish_winners ORDER BY identity_key`))
	require.Len(t, winners, 3)
	assignments := map[string]string{}
	for _, winner := range winners {
		assignments[winner.ClaimID] = winner.BindingID
	}
	require.Equal(t, "binding-b", assignments["current-b-keyless"])
	require.Equal(t, "binding-b", assignments["current-b-keyed"])
	require.Equal(t, "binding-a", assignments["current-a-new"])
	for _, winner := range winners {
		require.NotEqual(t, "current-a-keyless", winner.ClaimID)
		require.NotEqual(t, "current-a-keyed", winner.ClaimID)
	}
}

func TestUsageOwnershipPublicationTempTablesAreRemovedAfterCancellation(t *testing.T) {
	repo, _ := currentTargetDatabaseFixture(t, false)
	tx, err := repo.db.BeginTxx(context.Background(), nil)
	require.NoError(t, err)
	require.NoError(t, ensureUsageOwnershipPublicationTempTablesTx(context.Background(), tx))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = repo.materializeUsageOwnershipWinnersTx(ctx, tx, usageOwnershipGenerationRow{
		GenerationID: "cancelled-generation", ScopeID: "cancelled-scope", Collector: "plugin:cancelled-collector",
	})
	require.Error(t, err)
	_ = tx.Rollback()

	var leaked int
	require.NoError(t, repo.db.Get(&leaked, `SELECT COUNT(*) FROM sqlite_temp_master
		WHERE type='table' AND name IN ('usage_ownership_publish_previous_winners','usage_ownership_publish_winners')`))
	require.Zero(t, leaked)
}

func BenchmarkUsageOwnershipWinnerMaterialization324Sources105kClaims(b *testing.B) {
	for _, scenario := range []struct {
		name               string
		previousGeneration bool
	}{
		{name: "first_no_previous_winners"},
		{name: "repeat_preserve_previous_winners", previousGeneration: true},
	} {
		b.Run(scenario.name, func(b *testing.B) {
			repo, generation := seedOwnershipWinnerMaterializationBenchmark(b, scenario.previousGeneration)
			ctx := context.Background()
			setupTx, err := repo.db.BeginTxx(ctx, nil)
			if err != nil {
				b.Fatal(err)
			}
			if err := repo.materializeUsageOwnershipWinnersTx(ctx, setupTx, generation); err != nil {
				b.Fatal(err)
			}
			assertOwnershipWinnerMaterializationCount(b, ctx, setupTx, 104877)
			if err := dropUsageOwnershipPublicationTempTablesTx(ctx, setupTx); err != nil {
				b.Fatal(err)
			}
			if err := setupTx.Rollback(); err != nil {
				b.Fatal(err)
			}

			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				tx, err := repo.db.BeginTxx(ctx, nil)
				if err != nil {
					b.Fatal(err)
				}
				if err := repo.materializeUsageOwnershipWinnersTx(ctx, tx, generation); err != nil {
					b.Fatal(err)
				}
				if err := dropUsageOwnershipPublicationTempTablesTx(ctx, tx); err != nil {
					b.Fatal(err)
				}
				if err := tx.Commit(); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(104877, "claims/op")
			b.ReportMetric(324, "sources/op")
		})
	}
}

func seedOwnershipWinnerMaterializationBenchmark(tb testing.TB, previousGeneration bool) (*Repository, usageOwnershipGenerationRow) {
	tb.Helper()
	repo, _ := currentTargetDatabaseFixture(tb, false)
	const sourceCount = 324
	const claimCount = 104877
	const priorGeneration = "synthetic-prior-generation"
	const preserveGeneration = "synthetic-preserve-generation"
	scope := usageScopeID("ws-1", "org-a")
	source := "plugin:" + ownershipTestCollector

	tx, err := repo.db.BeginTxx(context.Background(), nil)
	require.NoError(tb, err)
	for sourceIndex := range sourceCount {
		binding := fmt.Sprintf("binding-%03d", sourceIndex)
		handle := fmt.Sprintf("handle-%03d", sourceIndex)
		sourceClaims := claimCount / sourceCount
		if sourceIndex < claimCount%sourceCount {
			sourceClaims++
		}
		_, err := tx.ExecContext(context.Background(), repo.db.Rebind(`INSERT INTO usage_ownership_manifests
			(generation_id,scope_id,page_index,binding_id,source_handle,source_order_rank,source_fingerprint,
			 reader_semantics_version,operation,expected_claim_count,expected_chunk_count,source_revision)
			VALUES(?,?,0,?,?,?,'fixture-fingerprint','fixture-semantics','replace',?,?,1)`),
			priorGeneration, scope, binding, handle, sourceIndex, sourceClaims, (sourceClaims+199)/200)
		require.NoError(tb, err)
	}
	require.NoError(tb, tx.Commit())

	claimRows := make([][]any, 0, claimCount)
	globalOrdinal := 0
	for sourceIndex := range sourceCount {
		binding := fmt.Sprintf("binding-%03d", sourceIndex)
		handle := fmt.Sprintf("handle-%03d", sourceIndex)
		sourceClaims := claimCount / sourceCount
		if sourceIndex < claimCount%sourceCount {
			sourceClaims++
		}
		for ordinal := 0; ordinal < sourceClaims; ordinal++ {
			keyPresent, keyDigest := 1, fmt.Sprintf("%064x", globalOrdinal+1)
			if ordinal%17 == 0 {
				keyPresent, keyDigest = 0, ""
			}
			claimRows = append(claimRows, []any{
				fmt.Sprintf("claim-%06d", globalOrdinal), priorGeneration, scope, source, binding, handle, sourceIndex,
				"fixture-semantics", ordinal, keyPresent, keyDigest, strings.Repeat("a", 64), "{}", 0, 2,
			})
			globalOrdinal++
		}
	}
	insertOwnershipMaterializationClaims(tb, repo, claimRows)
	if !previousGeneration {
		return repo, usageOwnershipGenerationRow{GenerationID: priorGeneration, ScopeID: scope, Collector: source}
	}

	_, err = repo.db.ExecContext(context.Background(), repo.db.Rebind(`UPDATE usage_ownership_claims SET ownership_winner=1 WHERE generation_id=?`), priorGeneration)
	require.NoError(tb, err)
	_, err = repo.db.ExecContext(context.Background(), repo.db.Rebind(`INSERT INTO usage_ownership_generations
		(generation_id,scope_id,workspace_id,collector,schema_version,state,base_scope_generation,target_snapshot_id,snapshot_upper_bound,expires_at)
		VALUES(?,?,?, ?,1,'committed',0,'synthetic-snapshot',0,?)`),
		priorGeneration, scope, "ws-1", source, time.Now().Add(time.Hour))
	require.NoError(tb, err)
	tx, err = repo.db.BeginTxx(context.Background(), nil)
	require.NoError(tb, err)
	for sourceIndex := range sourceCount {
		binding := fmt.Sprintf("binding-%03d", sourceIndex)
		handle := fmt.Sprintf("handle-%03d", sourceIndex)
		sourceClaims := claimCount / sourceCount
		if sourceIndex < claimCount%sourceCount {
			sourceClaims++
		}
		_, err := tx.ExecContext(context.Background(), repo.db.Rebind(`INSERT INTO usage_ownership_manifests
			(generation_id,scope_id,page_index,binding_id,source_handle,source_order_rank,source_fingerprint,
			 reader_semantics_version,operation,expected_claim_count,expected_chunk_count,expected_prior_source_revision,source_revision)
			VALUES(?,?,0,?,?,?,'fixture-fingerprint','fixture-semantics','preserve',?,?,1,1)`),
			preserveGeneration, scope, binding, handle, sourceIndex, sourceClaims, (sourceClaims+199)/200)
		require.NoError(tb, err)
	}
	require.NoError(tb, tx.Commit())
	return repo, usageOwnershipGenerationRow{GenerationID: preserveGeneration, ScopeID: scope, Collector: source}
}

func insertOwnershipMaterializationClaims(t testing.TB, repo *Repository, rows [][]any) {
	t.Helper()
	const columns = 15
	const batchSize = 100
	tx, err := repo.db.BeginTxx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	for start := 0; start < len(rows); start += batchSize {
		end := min(start+batchSize, len(rows))
		placeholders := make([]string, end-start)
		args := make([]any, 0, (end-start)*columns)
		for index, row := range rows[start:end] {
			require.Len(t, row, columns)
			placeholders[index] = "(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
			args = append(args, row...)
		}
		query := `INSERT INTO usage_ownership_claims
			(claim_id,generation_id,scope_id,collector,binding_id,source_handle,source_order_rank,reader_semantics_version,
			 source_ordinal,key_present,key_digest,payload_digest,payload,ownership_winner,encoded_bytes) VALUES ` + strings.Join(placeholders, ",")
		_, err := tx.ExecContext(context.Background(), repo.db.Rebind(query), args...)
		require.NoError(t, err)
	}
	require.NoError(t, tx.Commit())
}

func assertOwnershipWinnerMaterializationCount(t testing.TB, ctx context.Context, tx interface {
	GetContext(context.Context, any, string, ...any) error
}, expected int) {
	t.Helper()
	var count int
	require.NoError(t, tx.GetContext(ctx, &count, `SELECT COUNT(*) FROM usage_ownership_publish_winners`))
	require.Equal(t, expected, count)
}
