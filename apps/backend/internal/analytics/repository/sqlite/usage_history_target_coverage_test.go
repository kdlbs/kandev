package sqlite

import (
	"testing"

	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageHistoryExternalCoverageDoesNotChangeSourceBinding(t *testing.T) {
	repo, api := historyContractFixture(t)
	query := pluginsdk.UsageCollectionTargetQueryV1{
		WorkspaceID: "ws-1",
		CurrentTarget: &pluginsdk.UsageCollectionCurrentTargetQueryV1{
			TaskID: "task-1", SessionID: "session-1", ExternalSessionID: "transcript-1",
		},
	}
	before, err := api.ListUsageCollectionTargets(t.Context(), "collector-a", query)
	require.NoError(t, err)
	require.Len(t, before.Targets, 1)
	target := before.Targets[0]
	require.Equal(t, "eligible", target.SourceScopeStatus)
	require.Equal(t, "transcript-1", *target.ExternalSessionID)
	require.Nil(t, target.CoverageStart)
	require.Nil(t, target.CoverageEnd)

	item := contractObservation(t, target.SubjectBinding, "imported-range", 1, "model", 100)
	item.Coverage = &pluginsdk.UsageCoverageV1{
		CoverageStart: stringPtr("2026-01-01T00:00:00Z"),
		CoverageEnd:   stringPtr("2026-01-02T00:00:00Z"),
	}
	sealContractObservation(t, &item)
	receipt := reportContractObservation(t, api, "collector-a", item)
	require.Equal(t, "accepted", receipt.Status)
	require.EqualValues(t, 1, receipt.CurrentRevision)
	require.Equal(t, item.PayloadDigest, receipt.CurrentDigest)

	var source string
	require.NoError(t, repo.db.Get(&source, `SELECT source FROM session_usage_buckets WHERE item_id = ? AND retired = 0`, item.ItemID))
	require.Equal(t, "plugin:collector-a", source)

	after, err := api.ListUsageCollectionTargets(t.Context(), "collector-a", query)
	require.NoError(t, err)
	require.Len(t, after.Targets, 1)
	current := after.Targets[0]
	require.Equal(t, target.SubjectBinding, current.SubjectBinding)
	require.Equal(t, "eligible", current.SourceScopeStatus)
	require.Equal(t, "transcript-1", *current.ExternalSessionID)
	require.Nil(t, current.CoverageStart)
	require.Nil(t, current.CoverageEnd)
}
