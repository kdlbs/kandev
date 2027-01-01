package plugins

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	analyticssqlite "github.com/kandev/kandev/internal/analytics/repository/sqlite"
	analyticsservice "github.com/kandev/kandev/internal/analytics/service"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/plugins/manifest"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

// @covers AC-COSTS-USAGE-HISTORY-004.8
func TestSessionCostHostAPIAcceptsTwoTranscriptTargetsForOneSession(t *testing.T) {
	raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "usage-ownership.db"))
	require.NoError(t, err)
	database := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	tasks, err := tasksqlite.NewWithDB(database, database, nil)
	require.NoError(t, err)
	analytics, err := analyticssqlite.NewWithDB(database, database)
	require.NoError(t, err)
	tasks.SetUsageHistoryRetainer(analytics)
	ctx := context.Background()
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	require.NoError(t, tasks.CreateWorkspace(ctx, &taskmodels.Workspace{ID: "usage-ws", Name: "Usage", OrgID: "org-a"}))
	require.NoError(t, tasks.CreateTask(ctx, &taskmodels.Task{ID: "usage-task", WorkspaceID: "usage-ws", Title: "Usage"}))
	require.NoError(t, tasks.CreateTaskSession(ctx, &taskmodels.TaskSession{
		ID: "usage-session", TaskID: "usage-task", StartedAt: startedAt,
		Metadata: map[string]any{"acp": map[string]any{"session_id": "old-transcript"}},
	}))

	service := analyticsservice.New(analytics)
	fixture := newTestDataHost(manifest.Capabilities{APIRead: []string{"session_usage"}, APIWrite: []string{"session_usage"}})
	fixture.tasks.workspaces = []*taskmodels.Workspace{{ID: "usage-ws", OrgID: "org-a"}}
	fixture.host.pluginID = "kandev-session-cost"
	fixture.host.usageDep = func() sessionUsageSource { return service }
	host := dialPluginHostOverWire(t, fixture.host)
	history, ok := pluginsdk.HostUsageHistory(host)
	require.True(t, ok)
	ownership, ok := pluginsdk.HostUsageOwnership(host)
	require.True(t, ok)
	finishHostUsageMigration(t, analytics)

	initial, err := history.ListTargets(ctx, pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "usage-ws", Limit: 50})
	require.NoError(t, err)
	require.Len(t, initial.Targets, 1)
	first := initial.Targets[0]
	require.NotNil(t, first.ExternalSessionID)
	require.NotNil(t, first.SessionID)
	require.Equal(t, "old-transcript", *first.ExternalSessionID)
	commitHostUsageOwnershipSources(t, ownership, initial, []pluginsdk.UsageOwnershipSourceManifestV1{
		hostUsageOwnershipManifest(first, 0, pluginsdk.UsageOwnershipSourceReplaceV1, 0, "old-source-v1"),
	})

	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "usage-session", map[string]any{
		"acp": map[string]any{"session_id": "new-transcript"},
	}))
	updated, err := history.ListTargets(ctx, pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "usage-ws", Limit: 50})
	require.NoError(t, err)
	require.Len(t, updated.Targets, 2)
	byTranscript := make(map[string]pluginsdk.UsageCollectionTargetV1, len(updated.Targets))
	for _, target := range updated.Targets {
		require.NotNil(t, target.ExternalSessionID)
		require.NotNil(t, target.SessionID)
		byTranscript[*target.ExternalSessionID] = target
		require.Equal(t, "usage-session", *target.SessionID)
	}
	retained, ok := byTranscript["old-transcript"]
	require.True(t, ok)
	current, ok := byTranscript["new-transcript"]
	require.True(t, ok)
	require.NotNil(t, retained.PriorOwnershipSource)
	require.Nil(t, current.PriorOwnershipSource)

	prior := retained.PriorOwnershipSource
	commitHostUsageOwnershipSources(t, ownership, updated, []pluginsdk.UsageOwnershipSourceManifestV1{
		hostUsageOwnershipManifest(retained, prior.SourceOrderRank, pluginsdk.UsageOwnershipSourcePreserveV1,
			prior.SourceRevision, prior.SourceFingerprint),
		hostUsageOwnershipManifest(current, 1, pluginsdk.UsageOwnershipSourceReplaceV1, 0, "new-source-v1"),
	})
}

func hostUsageOwnershipManifest(target pluginsdk.UsageCollectionTargetV1, rank uint64, operation string, priorRevision int64, fingerprint string) pluginsdk.UsageOwnershipSourceManifestV1 {
	manifest := pluginsdk.UsageOwnershipSourceManifestV1{
		SourceHandle: target.OwnershipSourceHandle, SubjectBinding: target.SubjectBinding, SourceOrderRank: rank,
		SourceFingerprint: fingerprint, ReaderSemanticsVersion: "session-cost-api-test-v1", Operation: operation,
	}
	if operation == pluginsdk.UsageOwnershipSourcePreserveV1 {
		manifest.ExpectedPriorSourceRevision = priorRevision
	}
	return manifest
}

func commitHostUsageOwnershipSources(t *testing.T, ownership pluginsdk.UsageOwnershipAPI, snapshot pluginsdk.UsageCollectionTargetPageV1, sources []pluginsdk.UsageOwnershipSourceManifestV1) {
	t.Helper()
	started, err := ownership.BeginGeneration(t.Context(), pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: pluginsdk.NewUsageOwnershipRequestIDV1(), WorkspaceID: "usage-ws",
		TargetSnapshotID: snapshot.SnapshotID, TargetSnapshotUpperBound: snapshot.SnapshotUpperBound,
	})
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, started.Status)
	manifest := pluginsdk.UsageOwnershipManifestPageV1{GenerationID: started.GenerationID, PageIndex: 0, Sources: sources}
	staged, err := ownership.StageManifestPage(t.Context(), manifest)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, staged.Status)
	digest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1([]pluginsdk.UsageOwnershipManifestPageV1{manifest})
	require.NoError(t, err)
	sealed, err := ownership.SealGeneration(t.Context(), pluginsdk.UsageOwnershipSealRequestV1{
		GenerationID: started.GenerationID, ManifestPageCount: 1, SourceCount: uint64(len(sources)), ManifestDigest: digest,
	})
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusCommittedV1, sealed.Status)
	require.NotNil(t, sealed.Receipt)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, sealed.Receipt.State)
}
