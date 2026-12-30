package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
)

const stoppedManagedInputID = "managed-input-stopped"

// A managed input that Stop proves unsent is settled as cancelled and leaves
// the shared FIFO. The stopped branch must not reconcile it as an attempt whose
// outcome is unknown.
func TestCancelStoppedManagedInputLeavesFIFOCancelled(t *testing.T) {
	ctx := context.Background()
	fixture := newStoppedDispatchFixture(t)
	identity, err := fixture.service.messageQueue.ResolveSessionIdentity(ctx, stoppedTaskID, stoppedSessionID)
	require.NoError(t, err)
	_, _, err = fixture.storage.AdmitManagedInput(ctx, identity, messagequeue.ManagedInputRequest{
		ID: stoppedManagedInputID, OccurrenceKey: "occurrence-stopped", PayloadDigest: "sha256:stopped",
		Payload: stoppedPrompt, Origin: messagequeue.ManagedInputOriginHuman, ConversationRevision: 1,
	}, 10)
	require.NoError(t, err)
	queued, reserved, _, err := fixture.service.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	require.NoError(t, err)
	require.True(t, reserved)
	require.Len(t, fixture.entries(), 1, "the reserved managed input stays in the FIFO until settled")

	fixture.service.cancelStoppedManagedInput(ctx, identity, queued, stoppedManagedInputID)

	receipt, err := fixture.storage.GetManagedInput(ctx, identity, stoppedManagedInputID)
	require.NoError(t, err)
	require.Equal(t, messagequeue.ManagedInputStateCancelled, receipt.State)
	require.Empty(t, fixture.entries(), "a cancelled managed input must leave the shared FIFO")
	require.Empty(t, fixture.manager.sentPrompts(), "the stopped input must not reach the agent")
}
