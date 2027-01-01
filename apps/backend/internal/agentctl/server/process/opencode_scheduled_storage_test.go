package process

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
)

func TestScheduledTurnBindingRequiresDurableStorage(t *testing.T) {
	manager := &Manager{
		cfg:    &config.InstanceConfig{SessionID: "session", DeliveryStreamID: "stream"},
		logger: newTestLogger(t),
	}
	fixture := startScheduledTurnHost(t, manager)
	handshakeScheduledHost(t, fixture.bootstrap)
	manager.syncOpenCodePluginScheduledBinding(fixture.host, &scheduledBindingAdapter{
		binding: opencodeplugin.ScheduledTurnBinding{NativeSessionID: "ses-root", NativeGeneration: 2},
	})
	config := scheduledHostConfig(t, fixture.bootstrap)
	require.JSONEq(t, `{}`, string(config.Behaviors[opencodeplugin.BehaviorScheduledTurns].Data))

	response := postScheduledHostEvents(t, fixture.bootstrap, scheduledHostEvent(t,
		"scheduled-without-journal", "scheduled.turn.started", 1, map[string]any{
			"automationId": "aut_1", "run": 1, "inboxId": "inbox-1",
		},
	))
	require.Empty(t, response.Accepted)
	require.Len(t, response.Rejected, 1)
	require.Equal(t, "invalid_observation", response.Rejected[0].Code)
	require.ErrorIs(t, commitScheduled(t, manager, recoveredScheduledAdmission(
		"scheduled-without-journal-direct", "scheduled.turn.started", 1, nil,
	)), opencodeplugin.ErrAdmissionRevoked)
}
