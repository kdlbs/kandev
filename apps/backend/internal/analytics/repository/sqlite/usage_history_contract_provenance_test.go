package sqlite

import (
	"context"
	"fmt"
	"testing"

	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageHistoryPublicObservationCannotClaimInternalOwnershipKey(t *testing.T) {
	repo, api := historyRetainedContractFixture(t)
	tasks, err := tasksqlite.NewWithDB(repo.db, repo.db, nil)
	require.NoError(t, err)
	tasks.SetUsageHistoryRetainer(repo)
	createCurrentTargetSession(t, tasks, "task-2", "session-2", "transcript-2")

	page, err := api.ListUsageCollectionTargets(context.Background(), "collector-a", pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "ws-1", Limit: 10})
	require.NoError(t, err)
	require.Len(t, page.Targets, 2)
	authority := "codex"
	identity := &pluginsdk.UsageWorkIdentityV1{Scheme: "ownership_key", Authority: &authority, ID: "shared-internal-key"}
	workKeys := make([]string, 0, len(page.Targets))
	for index, target := range page.Targets {
		item := contractObservation(t, target.SubjectBinding, fmt.Sprintf("spoof-%d", index), 1, "model", 10)
		item.WorkIdentity = identity
		sealContractObservation(t, &item)
		result, err := api.ReportUsageObservations(context.Background(), "collector-a", pluginsdk.UsageObservationBatchV1{
			SchemaVersion: pluginsdk.UsageObservationSchemaVersionV1,
			Observations:  []pluginsdk.UsageObservationV1{item},
		})
		require.NoError(t, err)
		require.Len(t, result.Results, 1)
		require.Equal(t, "accepted", result.Results[0].Status)
		require.Equal(t, usageIdentityUnproven, result.Results[0].WorkIdentityStatus)
		var workKey string
		require.NoError(t, repo.db.Get(&workKey, `SELECT selection_partition FROM session_usage_measurements WHERE item_id = ?`, item.ItemID))
		workKeys = append(workKeys, workKey)
	}
	require.NotEqual(t, workKeys[0], workKeys[1], "public v1 identities cannot join work across subjects")
}
