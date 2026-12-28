package sqlite

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipCompactsSupersededGenerations(t *testing.T) {
	runUsageOwnershipCompactsSupersededGenerations(t, false)
}

func TestUsageOwnershipPostgresCompactsSupersededGenerations(t *testing.T) {
	runUsageOwnershipCompactsSupersededGenerations(t, true)
}

func TestUsageOwnershipCompactionRetainsLatestGenerationPerCollector(t *testing.T) {
	runUsageOwnershipCompactionRetainsLatestGenerationPerCollector(t, false)
}

func TestUsageOwnershipPostgresCompactionRetainsLatestGenerationPerCollector(t *testing.T) {
	runUsageOwnershipCompactionRetainsLatestGenerationPerCollector(t, true)
}

func runUsageOwnershipCompactionRetainsLatestGenerationPerCollector(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	transcript := uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(transcript)))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	namespaceKey := bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1)

	firstSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	firstTarget := ownershipTargetsByTranscript(t, firstSnapshot.Targets)[transcript]
	first := beginOwnershipTestGeneration(t, repo, ctx, firstSnapshot, uuid.NewString(), []ownershipTestSource{{
		target: firstTarget, rank: 0, fingerprint: "owner-a-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		claims: ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "owner-a-v1", ordinal: 0, tokens: 10}}),
	}})
	sealOwnershipTestGeneration(t, repo, ctx, first)
	publisher := requireOwnershipTestPublisher(t, repo)
	_, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
	require.NoError(t, err)
	priorRevision := ownershipTestSourceRevision(t, repo, firstTarget.SubjectBinding)
	second := beginOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), uuid.NewString(), []ownershipTestSource{{
		target: firstTarget, rank: 0, fingerprint: "owner-a-v2", operation: pluginsdk.UsageOwnershipSourceReplaceV1, prior: priorRevision,
		claims: ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "owner-a-v2", ordinal: 0, tokens: 20}}),
	}})
	sealOwnershipTestGeneration(t, repo, ctx, second)
	_, err = publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, second.id)
	require.NoError(t, err)

	const secondCollector = "ownership-reader-two"
	secondSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, secondCollector)
	secondTarget := ownershipTargetsByTranscript(t, secondSnapshot.Targets)[transcript]
	other := beginOwnershipTestGenerationForCollector(t, repo, ctx, secondCollector, secondSnapshot, uuid.NewString(), []ownershipTestSource{{
		target: secondTarget, rank: 0, fingerprint: "owner-b-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		claims: ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "owner-b", ordinal: 0, tokens: 30}}),
	}})
	sealOwnershipTestGenerationForCollector(t, repo, ctx, secondCollector, other)
	_, err = publisher.PublishUsageOwnershipGeneration(ctx, secondCollector, other.id)
	require.NoError(t, err)
	for index, collector := range []string{"plugin:" + ownershipTestCollector, "plugin:" + secondCollector} {
		var staleClaims int64
		query := `SELECT COUNT(*) FROM usage_ownership_claims c JOIN usage_ownership_generations g ON g.generation_id=c.generation_id
			WHERE c.scope_id=? AND c.collector=? AND g.state='committed' AND ` + ownershipClaimNotCurrentSQL("c", "c.collector")
		require.NoError(t, repo.db.GetContext(ctx, &staleClaims, repo.db.Rebind(query), usageScopeID("ws-1", "org-a"), collector))
		expectedStaleClaims := int64(0)
		if index == 0 {
			expectedStaleClaims = 1
		}
		require.Equal(t, expectedStaleClaims, staleClaims, "only superseded claims are stale before compaction for %s", collector)
	}
	drainOwnershipGenerationCompaction(t, repo)

	scope := usageScopeID("ws-1", "org-a")
	for _, collector := range []string{"plugin:" + ownershipTestCollector, "plugin:" + secondCollector} {
		var claimCount, manifestCount, pageCount int64
		require.NoError(t, repo.db.GetContext(ctx, &claimCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_claims WHERE scope_id=? AND collector=?`), scope, collector))
		require.EqualValues(t, 1, claimCount, "collector %s keeps its latest committed replacement claims", collector)
		require.NoError(t, repo.db.GetContext(ctx, &manifestCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_manifests m JOIN usage_ownership_generations g ON g.generation_id=m.generation_id WHERE m.scope_id=? AND g.collector=?`), scope, collector))
		require.EqualValues(t, 1, manifestCount, "another collector cannot cause current evidence to be compacted")
		require.NoError(t, repo.db.GetContext(ctx, &pageCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_manifest_pages p JOIN usage_ownership_generations g ON g.generation_id=p.generation_id WHERE p.scope_id=? AND g.collector=?`), scope, collector))
		require.EqualValues(t, 1, pageCount, "each collector keeps its latest inventory page")
	}
	assertOwnershipReportInputTokens(t, preparedOwnershipTestReport(t, repo, ctx, "model"), 50)
}

func runUsageOwnershipCompactsSupersededGenerations(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	transcript := uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(transcript)))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	namespaceKey := bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1)

	firstClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "first", ordinal: 0, tokens: 10}})
	first := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "source-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: firstClaims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, first)
	publisher := requireOwnershipTestPublisher(t, repo)
	_, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
	require.NoError(t, err)

	priorRevision := ownershipTestSourceRevision(t, repo, target.SubjectBinding)
	secondClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "second", ordinal: 0, tokens: 20}})
	second := beginOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), uuid.NewString(), []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "source-v2", operation: pluginsdk.UsageOwnershipSourceReplaceV1, prior: priorRevision, claims: secondClaims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, second)
	_, err = publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, second.id)
	require.NoError(t, err)

	for index := range 5 {
		priorRevision = ownershipTestSourceRevision(t, repo, target.SubjectBinding)
		preserve := beginOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), uuid.NewString(), []ownershipTestSource{{
			target: target, rank: 0, fingerprint: "source-v2", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: priorRevision,
		}})
		sealOwnershipTestGeneration(t, repo, ctx, preserve)
		_, err = publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, preserve.id)
		require.NoError(t, err)
		drainOwnershipGenerationCompaction(t, repo)
		assertOwnershipCompactionBounds(t, repo, preserve.id, second.id, index+3)
	}

	report := preparedOwnershipTestReport(t, repo, ctx, "model")
	assertOwnershipReportInputTokens(t, report, 20)
}

func beginOwnershipTestGenerationForCollector(
	t *testing.T, repo *Repository, ctx context.Context, collector string,
	snapshot pluginsdk.UsageCollectionTargetPageV1, requestID string, sources []ownershipTestSource,
) ownershipTestGeneration {
	t.Helper()
	pages := ownershipTestManifestPages(t, "", sources, 1)
	started, err := repo.BeginUsageOwnershipGeneration(ctx, collector, pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: requestID, WorkspaceID: "ws-1", TargetSnapshotID: snapshot.SnapshotID, TargetSnapshotUpperBound: snapshot.SnapshotUpperBound,
	})
	require.NoError(t, err)
	for index := range pages {
		pages[index].GenerationID = started.GenerationID
		result, err := repo.StageUsageOwnershipManifestPage(ctx, collector, pages[index])
		require.NoError(t, err)
		require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, result.Status)
	}
	for _, source := range sources {
		if len(source.claims) == 0 {
			continue
		}
		result, err := repo.StageUsageOwnershipClaimChunk(ctx, collector, pluginsdk.UsageOwnershipClaimChunkV1{
			GenerationID: started.GenerationID, SourceHandle: source.target.OwnershipSourceHandle,
			SubjectBinding: source.target.SubjectBinding, ChunkIndex: 0, Claims: source.claims,
		})
		require.NoError(t, err)
		require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, result.Status)
	}
	digest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1(pages)
	require.NoError(t, err)
	seal := pluginsdk.UsageOwnershipSealRequestV1{
		GenerationID: started.GenerationID, ManifestPageCount: uint32(len(pages)),
		SourceCount: pluginsdk.CountUsageOwnershipSourceHandlesV1(pages), ManifestDigest: digest,
	}
	return ownershipTestGeneration{id: started.GenerationID, pages: pages, seal: seal, sources: sources}
}

func sealOwnershipTestGenerationForCollector(t *testing.T, repo *Repository, ctx context.Context, collector string, generation ownershipTestGeneration) {
	t.Helper()
	sealed, err := repo.SealUsageOwnershipGeneration(ctx, collector, generation.seal)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusSealedV1, sealed.Status)
	require.NotNil(t, sealed.Receipt)
}

func drainOwnershipGenerationCompaction(t *testing.T, repo *Repository) {
	t.Helper()
	for range 100 {
		done, err := repo.collectExpiredUsageOwnershipGeneration(t.Context(), 1)
		require.NoError(t, err)
		if done {
			return
		}
	}
	t.Fatal("bounded ownership compaction did not finish")
}

func assertOwnershipCompactionBounds(t *testing.T, repo *Repository, current, retainedSource string, receiptCount int) {
	t.Helper()
	scope, source := usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector
	counts := map[string]int64{
		"claims": 0, "chunks": 0, "manifests": 0, "pages": 0, "receipts": 0,
	}
	queries := map[string]string{
		"claims":    `SELECT COUNT(*) FROM usage_ownership_claims WHERE scope_id=? AND collector=?`,
		"chunks":    `SELECT COUNT(*) FROM usage_ownership_chunks WHERE scope_id=?`,
		"manifests": `SELECT COUNT(*) FROM usage_ownership_manifests WHERE scope_id=?`,
		"pages":     `SELECT COUNT(*) FROM usage_ownership_manifest_pages WHERE scope_id=?`,
		"receipts":  `SELECT COUNT(*) FROM usage_ownership_generations WHERE scope_id=? AND state='committed'`,
	}
	for name, query := range queries {
		args := []any{scope}
		if name == "claims" {
			args = append(args, source)
		}
		var count int64
		require.NoError(t, repo.db.GetContext(t.Context(), &count, repo.db.Rebind(query), args...))
		counts[name] = count
	}
	require.EqualValues(t, 1, counts["claims"], "the latest replacement retains all claims while older payloads are compacted")
	require.EqualValues(t, 1, counts["chunks"], "the latest active replacement retains its chunk evidence")
	require.EqualValues(t, 2, counts["manifests"], "only the current inventory and its referenced replacement metadata remain")
	require.EqualValues(t, 1, counts["pages"], "only the current complete inventory page remains")
	require.EqualValues(t, receiptCount, counts["receipts"], "compaction retains every committed receipt")
	var currentID, outputGeneration string
	require.NoError(t, repo.db.GetContext(t.Context(), &currentID, repo.db.Rebind(`SELECT current_generation_id FROM usage_ownership_scope_state WHERE scope_id=?`), scope))
	require.Equal(t, current, currentID)
	require.NoError(t, repo.db.GetContext(t.Context(), &outputGeneration, repo.db.Rebind(`SELECT generation_id FROM usage_ownership_outputs WHERE scope_id=? AND collector=?`), scope, source))
	require.Equal(t, retainedSource, outputGeneration, "unchanged output mapping is not rewritten")
}

func TestUsageOwnershipExpiredSealedGenerationCanBeDiscarded(t *testing.T) {
	runUsageOwnershipExpiredSealedGenerationCanBeDiscarded(t, false)
}

func TestUsageOwnershipPostgresExpiredSealedGenerationCanBeDiscarded(t *testing.T) {
	runUsageOwnershipExpiredSealedGenerationCanBeDiscarded(t, true)
}

func runUsageOwnershipExpiredSealedGenerationCanBeDiscarded(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	transcript := uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(transcript)))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{key: "sealed", ordinal: 0, tokens: 5}})
	generation := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "sealed-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	_, err := repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE usage_ownership_generations SET expires_at=? WHERE generation_id=?`), time.Now().UTC().Add(-time.Hour), generation.id)
	require.NoError(t, err)
	_, err = requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.Error(t, err, "an expired sealed generation cannot publish")

	drainOwnershipGenerationCompaction(t, repo)
	var state string
	require.NoError(t, repo.db.GetContext(ctx, &state, repo.db.Rebind(`SELECT state FROM usage_ownership_generations WHERE generation_id=?`), generation.id))
	require.Equal(t, usageOwnershipGenerationAborted, state)
	var receiptCount int64
	require.NoError(t, repo.db.GetContext(ctx, &receiptCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_generations WHERE generation_id=? AND receipt_id<>''`), generation.id))
	require.EqualValues(t, 1, receiptCount, "the sealed receipt remains as an abort tombstone")
	var claimCount, chunkCount, manifestCount, pageCount, scopeGeneration int64
	require.NoError(t, repo.db.GetContext(ctx, &claimCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_claims WHERE generation_id=?`), generation.id))
	require.NoError(t, repo.db.GetContext(ctx, &chunkCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_chunks WHERE generation_id=?`), generation.id))
	require.NoError(t, repo.db.GetContext(ctx, &manifestCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_manifests WHERE generation_id=?`), generation.id))
	require.NoError(t, repo.db.GetContext(ctx, &pageCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_manifest_pages WHERE generation_id=?`), generation.id))
	require.Zero(t, claimCount)
	require.Zero(t, chunkCount)
	require.Zero(t, manifestCount)
	require.Zero(t, pageCount)
	require.NoError(t, repo.db.GetContext(ctx, &scopeGeneration, repo.db.Rebind(`SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id=?`), usageScopeID("ws-1", "org-a")))
	require.Zero(t, scopeGeneration, "discarding the expired staging generation leaves the previous visible generation intact")
}

// The idle pass runs every second on the only writer connection, so its cost
// must follow the number of sources, not the number of retained claims.
func TestUsageOwnershipIdleCompactionStaysFastWithManyClaims(t *testing.T) {
	const sourceCount, claimsPerSource = 150, 400
	repo, tasks := currentTargetDatabaseFixture(t, false)
	transcript := uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(transcript)))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	namespaceKey := bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1)
	generation := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "source-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		claims: ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "first", ordinal: 0, tokens: 10}}),
	}})
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	_, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.NoError(t, err)

	// Statistics gathered while the tables were small make SQLite scan every
	// source for each currency check, as on a long-lived installation.
	_, err = repo.db.ExecContext(ctx, `ANALYZE`)
	require.NoError(t, err)

	_, err = repo.db.ExecContext(ctx, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<?)
		INSERT INTO usage_ownership_manifests(generation_id,scope_id,page_index,page_ordinal,binding_id,source_handle,source_order_rank,
			source_fingerprint,reader_semantics_version,operation,expected_claim_count,expected_chunk_count,source_revision)
		SELECT m.generation_id,m.scope_id,m.page_index,m.page_ordinal+n.i,'binding-'||n.i,'source-'||n.i,m.source_order_rank+n.i,
			m.source_fingerprint,m.reader_semantics_version,m.operation,0,0,m.source_revision
		FROM usage_ownership_manifests m CROSS JOIN n`, sourceCount)
	require.NoError(t, err)
	_, err = repo.db.ExecContext(ctx, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<?)
		INSERT INTO usage_ownership_claims(claim_id,generation_id,scope_id,collector,binding_id,source_handle,source_order_rank,
			reader_semantics_version,source_ordinal,key_present,payload_digest,payload,encoded_bytes)
		SELECT m.binding_id||'-'||n.i,c.generation_id,c.scope_id,c.collector,m.binding_id,m.source_handle,m.source_order_rank,
			c.reader_semantics_version,n.i,0,c.payload_digest,c.payload,c.encoded_bytes
		FROM usage_ownership_claims c CROSS JOIN usage_ownership_manifests m CROSS JOIN n WHERE m.binding_id<>c.binding_id`, claimsPerSource)
	require.NoError(t, err)

	idle, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	begin := time.Now()
	done, err := repo.collectExpiredUsageOwnershipGeneration(idle, 200)
	t.Logf("idle compaction over %d sources with %d claims each took %s", sourceCount, claimsPerSource, time.Since(begin).Round(time.Millisecond))
	require.NoError(t, err)
	require.True(t, done)
	var retained int
	require.NoError(t, repo.db.GetContext(ctx, &retained, `SELECT COUNT(*) FROM usage_ownership_claims`))
	require.Equal(t, sourceCount*claimsPerSource+1, retained, "an idle pass retains every current claim")
}
