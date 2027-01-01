package sqlite

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipInventoryAllowsUnadmittedEligibleTarget(t *testing.T) {
	runUsageOwnershipInventoryAllowsUnadmittedEligibleTarget(t, false)
}

func TestUsageOwnershipPostgresInventoryAllowsUnadmittedEligibleTarget(t *testing.T) {
	runUsageOwnershipInventoryAllowsUnadmittedEligibleTarget(t, true)
}

func runUsageOwnershipInventoryAllowsUnadmittedEligibleTarget(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	activeTranscript, closedTranscript := uuid.NewString(), uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(activeTranscript)))
	require.NoError(t, tasks.UpdateTaskSessionState(t.Context(), "session-1", taskmodels.TaskSessionStateRunning, ""))
	createCurrentTargetSession(t, tasks, "task-closed", "session-closed", closedTranscript)
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-closed", transcriptMetadata(closedTranscript)))
	require.NoError(t, tasks.UpdateTaskSessionState(t.Context(), "session-closed", taskmodels.TaskSessionStateCompleted, ""))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets := ownershipTargetsByTranscript(t, snapshot.Targets)
	require.Len(t, targets, 2)
	active, found := targets[activeTranscript]
	require.True(t, found)
	unimportedClosed, found := targets[closedTranscript]
	require.True(t, found)
	require.Equal(t, "eligible", active.SourceScopeStatus)
	require.Equal(t, "eligible", unimportedClosed.SourceScopeStatus)

	namespaceKey := bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1)
	claims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "admitted", ordinal: 0, tokens: 10}})
	first := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: active, rank: 0, fingerprint: "active-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, first)
	firstReceipt, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, firstReceipt.State)

	var outputCount int64
	scope, source := usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector
	require.NoError(t, repo.db.GetContext(ctx, &outputCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_outputs WHERE scope_id=? AND collector=?`), scope, source))
	require.EqualValues(t, 1, outputCount, "a never-admitted eligible target contributes no ownership output")

	priorRevision := ownershipTestSourceRevision(t, repo, active.SubjectBinding)
	second := beginOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), uuid.NewString(), []ownershipTestSource{{
		target: active, rank: 0, fingerprint: "active-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: priorRevision,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, second)
	secondReceipt, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, second.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, secondReceipt.State)
	var outputGeneration string
	require.NoError(t, repo.db.GetContext(ctx, &outputGeneration, repo.db.Rebind(`SELECT generation_id FROM usage_ownership_outputs WHERE scope_id=? AND collector=?`), scope, source))
	require.Equal(t, first.id, outputGeneration, "unchanged preserved output is not rewritten")

	newClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "newly-admitted", ordinal: 0, tokens: 4}})
	omittedPrior := beginOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), uuid.NewString(), []ownershipTestSource{{
		target: unimportedClosed, rank: 0, fingerprint: "closed-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: newClaims,
	}})
	incomplete, err := repo.SealUsageOwnershipGeneration(ctx, ownershipTestCollector, omittedPrior.seal)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusIncompleteV1, incomplete.Status, "a caller cannot omit a previously retained source")
	require.Nil(t, incomplete.Receipt)
}
