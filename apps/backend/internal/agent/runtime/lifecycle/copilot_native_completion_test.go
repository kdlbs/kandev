package lifecycle

import (
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.1
func TestCopilotNativeShellCompletionSettlesCancelledTurnWithoutStartingNewTurn(t *testing.T) {
	fixture := newCancelledShellFixture(t)
	fixture.execution.wakeupHold = &models.WakeupHold{
		Revision: "held-after-stop", TurnID: "cancelled-turn", State: models.WakeupHoldStateHeld,
	}
	fixture.execution.wakeupHoldLoaded = true
	var projected agentctl.AgentEvent
	originalCallback := fixture.streams.callbacks.OnAgentEvent
	fixture.streams.callbacks.OnAgentEvent = func(execution *AgentExecution, event agentctl.AgentEvent) {
		projected = event
		originalCallback(execution, event)
	}

	exitCode := 3
	finishedAt := time.Now().UTC()
	payload := streams.NewShellExec("sleep 600", "/tmp", "", 0, false)
	payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "shell-a", true, true)
	payload.SetBackgroundWorkCapabilities(streams.InspectionOnlyWorkloadCapabilities())
	payload.ShellExec().Output = &streams.ShellExecOutput{ExitCode: &exitCode}

	fixture.sequence++
	fixture.project(fixture.sequence, streams.EventTypeToolUpdate, streams.AgentEvent{
		Type: streams.EventTypeToolUpdate, SessionID: fixture.execution.SessionID,
		ToolCallID: "shell-a", ToolStatus: "error",
		NormalizedPayload: payload,
		BackgroundWork: &streams.WorkloadRunObservation{
			WorkID: "shell-a", Kind: streams.WorkloadKindShell, Title: "Background shell",
			State: streams.RunStateFailed, ExitCode: &exitCode, FinishedAt: &finishedAt,
			Capabilities: streams.InspectionOnlyWorkloadCapabilities(),
		},
	})

	require.True(t, projected.SettledToolUpdate,
		"the cancelled turn's completed shell must project as historical settlement")
	require.Equal(t, v1.AgentStatusReady, fixture.execution.Status)
	require.Zero(t, fixture.runningEvents(), "shell completion must not start a new agent turn")
	turns, err := fixture.repo.ListTurnsBySession(fixture.ctx, fixture.execution.SessionID)
	require.NoError(t, err)
	require.Len(t, turns, 1, "completion must remain attached to the cancelled turn")
	require.Equal(t, models.WakeupHoldStateHeld, fixture.execution.wakeupHold.State)
}
