package messagequeue

import (
	"context"
	"testing"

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
				map[string]interface{}{"workflow_endpoint_held": true})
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

func TestWorkflowEndpointHeldQueueEntryDoesNotSkipDurableBarrier(t *testing.T) {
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
			sessionID := "workflow-hold-barrier-" + test.name
			_, err := svc.QueueMessageWithMetadata(ctx, sessionID, "task", "held step prompt", "", QueuedByUser, false, nil,
				map[string]interface{}{"workflow_endpoint_held": true})
			require.NoError(t, err)
			durable, err := svc.QueueMessageWithMetadata(ctx, sessionID, "task", "durable lifecycle", "", QueuedByUser, false, nil,
				map[string]interface{}{MetadataLifecycleDurable: true})
			require.NoError(t, err)
			_, err = svc.QueueMessageWithMetadata(ctx, sessionID, "task", "person message", "", QueuedByUser, false, nil, nil)
			require.NoError(t, err)

			message, ok := test.take(svc, sessionID)
			require.False(t, ok, "the durable row must keep its FIFO position")
			require.Nil(t, message)
			remaining := svc.GetStatus(ctx, sessionID)
			require.Len(t, remaining.Entries, 3)
			require.Equal(t, durable.ID, remaining.Entries[1].ID)
		})
	}
}
