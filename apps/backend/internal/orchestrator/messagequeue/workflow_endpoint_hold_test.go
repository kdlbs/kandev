package messagequeue

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/plancomments"
	"github.com/stretchr/testify/require"
)

func TestWorkflowEndpointHeldQueueEntryDoesNotBreakFIFO(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		name string
		take func(*Service, string) (*QueuedMessage, bool)
	}{
		{
			name: "reserve",
			take: func(svc *Service, sessionID string) (*QueuedMessage, bool) {
				message, ok, autoRun := svc.ReserveQueuedWithAutoRun(ctx, sessionID)
				return message, ok && autoRun
			},
		},
		{
			name: "take",
			take: func(svc *Service, sessionID string) (*QueuedMessage, bool) {
				return svc.TakeQueuedIfAutoRun(ctx, sessionID)
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc := setupService(t)
			sessionID := "workflow-hold-" + test.name
			held, err := svc.QueueMessageWithMetadata(ctx, sessionID, "task", "held step prompt", "", QueuedByUser, false, nil,
				map[string]interface{}{MetadataWorkflowEndpointHeld: true})
			require.NoError(t, err)
			_, err = svc.QueueMessageWithMetadata(ctx, sessionID, "task", "person message", "", QueuedByUser, false, nil, nil)
			require.NoError(t, err)

			message, ok := test.take(svc, sessionID)
			require.True(t, ok)
			require.Equal(t, "person message", message.Content)
			remaining := svc.GetStatus(ctx, sessionID)
			require.Len(t, remaining.Entries, 1)
			require.Equal(t, held.ID, remaining.Entries[0].ID)
		})
	}
}

func TestDurableEntryBehindHeldPromptIsReservedAndRetained(t *testing.T) {
	ctx := context.Background()
	for _, backend := range []struct {
		name string
		repo func(*testing.T) Repository
	}{
		{name: "memory", repo: func(*testing.T) Repository { return NewMemoryRepository() }},
		{name: "sqlite", repo: newTestSQLiteRepo},
	} {
		for _, durable := range []struct {
			name     string
			metadata map[string]interface{}
		}{
			{name: "lifecycle", metadata: map[string]interface{}{MetadataLifecycleDurable: true}},
			{name: "plan comment", metadata: map[string]interface{}{
				plancomments.MetadataClientQueueID:      "client-queue-id",
				plancomments.MetadataRequestFingerprint: "fingerprint",
			}},
		} {
			t.Run(backend.name+" "+durable.name, func(t *testing.T) {
				repo := backend.repo(t)
				const sessionID = "durable-behind-hold"
				insert := func(id string, metadata map[string]interface{}) {
					require.NoError(t, repo.Insert(ctx, &QueuedMessage{
						ID: id, SessionID: sessionID, TaskID: "task", Content: id,
						QueuedBy: QueuedByUser, Metadata: metadata,
					}, 0))
				}
				insert("held", map[string]interface{}{MetadataWorkflowEndpointHeld: true})
				insert("durable", durable.metadata)

				reserved, err := repo.ReserveHead(ctx, sessionID)
				require.NoError(t, err)
				require.NotNil(t, reserved)
				require.Equal(t, "durable", reserved.ID)
				entries, err := repo.ListBySession(ctx, sessionID)
				require.NoError(t, err)
				require.Len(t, entries, 2, "the durable row stays until it is acknowledged")
				require.True(t, entries[1].IsReservedInFlight())
			})
		}
	}
}
