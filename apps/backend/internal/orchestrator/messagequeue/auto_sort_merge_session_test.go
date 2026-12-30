package messagequeue

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
)

func sessionSortEntry(content, sessionID string) *QueuedMessage {
	entry := sortTestEntry(content, "child")
	entry.Metadata[MetadataSenderSessionID] = sessionID
	return entry
}

// @covers AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.6
// @covers AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.11
func TestAutoSortMergeGroupsBySenderSession(t *testing.T) {
	for backend, makeRepo := range map[string]func(*testing.T) Repository{
		"memory": func(*testing.T) Repository { return NewMemoryRepository() },
		"sqlite": newTestSQLiteRepo, "postgres": newTestPostgresRepo,
	} {
		for _, full := range []bool{false, true} {
			t.Run(backend+map[bool]string{false: "/space", true: "/full"}[full], func(t *testing.T) {
				repo := makeRepo(t)
				ctx := context.Background()
				identity := QueueSessionIdentity{TaskID: "task", SessionID: "session", SessionIncarnationID: "inc"}
				seedQueueSessionIdentity(t, repo, identity)
				rows := []*QueuedMessage{
					sessionSortEntry("A1", "a"), sessionSortEntry("B1", "b"), sessionSortEntry("C1", "c"),
				}
				for _, row := range rows {
					require.NoError(t, repo.InsertForSession(ctx, identity, row, 0))
				}
				capacity := 10
				if full {
					capacity = 3
				}
				service := NewService(repo, capacity, logger.Default())
				for _, next := range []*QueuedMessage{sessionSortEntry("A2", "a"), sessionSortEntry("B2", "b")} {
					_, err := service.QueueMessageWithMetadataForSession(ctx, identity, next.Content, "", QueuedByAgent, false, nil, next.Metadata)
					require.NoError(t, err)
				}
				after, err := repo.ListBySession(ctx, identity.SessionID)
				require.NoError(t, err)
				require.Equal(t, []string{"A1\n\nA2", "B1\n\nB2", "C1"}, sortTestContents(after))
				require.Equal(t, rows[0].ID, after[0].ID)
				require.Equal(t, rows[1].ID, after[1].ID)
			})
		}
	}
}

// @covers AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.11
func TestAutoSortMergeCompactionGroupsBySenderSession(t *testing.T) {
	result := compactQueueRows([]*QueuedMessage{
		sessionSortEntry("A1", "a"), sessionSortEntry("B1", "b"),
		sessionSortEntry("A2", "a"), sessionSortEntry("B2", "b"),
	}, nil, nil)
	require.Len(t, result.kept, 2)
	require.Equal(t, "A1\n\nA2", result.kept[0].merged.Content)
	require.Equal(t, "B1\n\nB2", result.kept[1].merged.Content)
}
