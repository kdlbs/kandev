package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestWireSilentModelCommandReportsConfigurationResult(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.initialize()
	done := asyncCall(func() error {
		_, err := fixture.adapter.NewSession(fixture.ctx, nil)
		return err
	})
	request := fixture.read("session/new")
	fixture.reply(request, map[string]any{
		"sessionId": fixtureSession, "configOptions": modelCatalogOptions("model-a", true),
	})
	require.NoError(t, fixture.wait(done))
	fixture.event(streams.EventTypeSessionStatus)
	fixture.event(streams.EventTypeSessionModels)

	ctx := streams.WithPromptSubmissionID(fixture.ctx, "prompt:stable")
	done = asyncCall(func() error {
		return fixture.adapter.Prompt(ctx, "/model model-b", nil, 28)
	})
	request = fixture.read("session/prompt")
	fixture.event(streams.EventTypeTurnStarted)
	fixture.reply(request, map[string]any{"messageId": "user-message"})
	fixture.state("running", "")
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "config_option_update", "configOptions": modelCatalogOptions("model-b", true),
	})
	fixture.event(streams.EventTypeSessionModels)
	fixture.state("idle", "end_turn")
	complete := fixture.event(streams.EventTypeComplete)
	require.NotNil(t, complete.ConfigurationCommandResult)
	require.Equal(t, "applied", complete.ConfigurationCommandResult.Status)
	require.Equal(t, "provider-model", complete.ConfigurationCommandResult.ConfigID)
	require.Equal(t, "Model B", complete.ConfigurationCommandResult.Requested)
	require.Equal(t, "Model B", complete.ConfigurationCommandResult.Effective)
	require.True(t, complete.ConfigurationCommandResult.Confirmed)
	require.NoError(t, fixture.wait(done))
}
