package messagequeue

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.6
func TestBuildAutoMergedEntryIgnoresSendOperationID(t *testing.T) {
	target := sortTestEntry("A1", "A")
	target.Metadata[models.MetaKeySendOperationID] = "op-1"
	source := sortTestEntry("A2", "A")
	source.Metadata[models.MetaKeySendOperationID] = "op-2"

	values, merged := buildAutoMergedEntry(target, source)
	require.True(t, merged)
	require.Equal(t, "A1\n\nA2", values.content)
	require.Equal(t, "op-1", values.metadata[models.MetaKeySendOperationID])

	target.Metadata["different"] = "target"
	source.Metadata["different"] = "source"
	_, merged = buildAutoMergedEntry(target, source)
	require.False(t, merged, "other metadata differences must still block the fold")
}

// @covers AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.6
func TestAutoSortMergeAdmissionIgnoresSendOperationID(t *testing.T) {
	for backend, makeRepo := range map[string]func(*testing.T) Repository{
		"memory": func(*testing.T) Repository { return NewMemoryRepository() },
		"sqlite": newTestSQLiteRepo,
	} {
		t.Run(backend, func(t *testing.T) {
			repo := makeRepo(t)
			ctx := context.Background()
			identity := QueueSessionIdentity{TaskID: "task", SessionID: "session", SessionIncarnationID: "inc"}
			seedQueueSessionIdentity(t, repo, identity)
			first := sortTestEntry("A1", "A")
			first.Metadata[models.MetaKeySendOperationID] = "op-1"
			for _, row := range []*QueuedMessage{first, sortTestEntry("B1", "B")} {
				require.NoError(t, repo.InsertForSession(ctx, identity, row, 0))
			}
			service := NewService(repo, 10, logger.Default())
			service.SetGlobalAutoMergePolicy(AutoMergePolicy{Enabled: true})

			accepted, err := service.QueueMessageWithMetadataForSession(ctx, identity, "A2", "", QueuedByAgent, false, nil, map[string]any{
				MetadataSenderTaskID:          "A",
				models.MetaKeySendOperationID: "op-2",
			})
			require.NoError(t, err)
			require.Equal(t, first.ID, accepted.ID)
			after, err := repo.ListBySession(ctx, identity.SessionID)
			require.NoError(t, err)
			require.Equal(t, []string{"A1\n\nA2", "B1"}, sortTestContents(after))
			require.Equal(t, "op-1", after[0].Metadata[models.MetaKeySendOperationID])
		})
	}
}
