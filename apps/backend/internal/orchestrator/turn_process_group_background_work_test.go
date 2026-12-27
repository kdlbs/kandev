package orchestrator

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestTurnProcessGroupReportedWorkUsesToolCallStartTime(t *testing.T) {
	for _, tt := range []struct {
		name        string
		setIdentity bool
	}{
		{name: "recognized on initial call", setIdentity: true},
		{name: "recognized on later update"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			startedAt := time.Date(2026, 12, 24, 22, 0, 0, 123456000, time.UTC)
			payload := streams.NewShellExec("sleep 31", "", "", 0, true)
			if tt.setIdentity {
				payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "reported-shell", true, false)
			}
			payload.SetToolCallStartedAt(startedAt)
			if !tt.setIdentity {
				payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "reported-shell", true, false)
			}

			encoded, err := json.Marshal(payload.Snapshot())
			require.NoError(t, err)
			var transported streams.NormalizedPayload
			require.NoError(t, json.Unmarshal(encoded, &transported))

			observation := buildObservationFromNormalized(&lifecycle.AgentStreamEventPayload{
				SessionID: "session-1",
				Data: &lifecycle.AgentStreamEventData{
					ToolCallID: "reported-shell",
					Normalized: &transported,
				},
			}, "turn-1")

			require.NotNil(t, observation)
			require.NotNil(t, observation.StartedAt)
			require.Equal(t, startedAt, *observation.StartedAt)
		})
	}
}
