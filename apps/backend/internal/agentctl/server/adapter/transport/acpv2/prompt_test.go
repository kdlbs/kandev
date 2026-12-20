package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestWireRemotePromptErrorRetainsRuntime(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	done, request := fixture.prompt()
	fixture.send(map[string]any{
		"id": request.ID, "error": map[string]any{
			"code": -32603, "message": "Internal error: Failed to execute statement",
		},
	})
	failure := fixture.event(streams.EventTypeError)
	require.Equal(t, streams.PromptFailureDispositionRetainRuntime, failure.PromptFailureDisposition)
	require.Equal(t, uint64(27), failure.PromptGeneration)
	require.Equal(t, "prompt:stable", failure.DeliverySubmissionID)
	require.Equal(t, "Internal error: Failed to execute statement", failure.Error)
	require.NotNil(t, failure.ProviderError)
	require.True(t, failure.ProviderError.Valid())
	require.NoError(t, fixture.wait(done))

	done, request = fixture.prompt()
	fixture.reply(request, map[string]any{"messageId": "follow-up"})
	fixture.state("running", "")
	fixture.state("idle", "end_turn")
	fixture.event(streams.EventTypeComplete)
	require.NoError(t, fixture.wait(done))
}
