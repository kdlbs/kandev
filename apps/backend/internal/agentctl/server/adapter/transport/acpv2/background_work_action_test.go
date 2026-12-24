package acpv2

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

type actionResult struct {
	resp *streams.BackgroundWorkActionResponse
	err  error
}

func addCancellableBackgroundTerminal(
	fixture *wireFixture, terminalID, callID string, cancellable bool,
) {
	fixture.t.Helper()
	update := map[string]any{
		"sessionUpdate": "terminal_update", "terminalId": terminalID,
		"command": "go test ./...", "cwd": "/workspace",
		"output": map[string]any{"data": encodeTerminalOutput("initial output")},
	}
	if cancellable {
		update["capabilities"] = map[string]any{"cancel": map[string]any{}}
	}
	fixture.update(fixtureSession, update)
	fixture.event(streams.EventTypeToolCall)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": callID, "name": "Bash",
		"title": "Run tests", "kind": "execute", "status": "completed",
		"content": []any{map[string]any{"type": "terminal", "terminalId": terminalID}},
	})
	fixture.event(streams.EventTypeToolCall)
}

func backgroundObservationsByWorkID(
	t *testing.T, fixture *wireFixture, markerID string,
) map[string]streams.WorkloadRunObservation {
	t.Helper()
	events := backgroundEventsBeforeMarker(fixture, markerID)
	result := make(map[string]streams.WorkloadRunObservation, len(events))
	for _, event := range events {
		if event.BackgroundWork != nil {
			result[event.BackgroundWork.WorkID] = *event.BackgroundWork
		}
	}
	return result
}

func startBackgroundAction(
	fixture *wireFixture,
	ctx context.Context, req streams.BackgroundWorkActionRequest,
) <-chan actionResult {
	done := make(chan actionResult, 1)
	go func() {
		resp, err := fixture.adapter.PerformBackgroundWorkAction(ctx, req)
		done <- actionResult{resp: resp, err: err}
	}()
	return done
}

func awaitBackgroundAction(t *testing.T, done <-chan actionResult) actionResult {
	t.Helper()
	select {
	case result := <-done:
		return result
	case <-time.After(3 * time.Second):
		t.Fatal("background action did not finish")
		return actionResult{}
	}
}

func expectBackgroundActionRejectedNoWire(
	t *testing.T, fixture *wireFixture, req streams.BackgroundWorkActionRequest,
) streams.BackgroundWorkActionResponse {
	t.Helper()
	done := startBackgroundAction(fixture, fixture.ctx, req)
	select {
	case result := <-done:
		require.NoError(t, result.err)
		require.NotNil(t, result.resp)
		require.False(t, result.resp.Success)
		require.False(t, result.resp.Uncertain)
		require.NotEmpty(t, result.resp.Error)
		return *result.resp
	case <-time.After(500 * time.Millisecond):
		t.Fatal("rejected action blocked or wrote a wire request")
		return streams.BackgroundWorkActionResponse{}
	}
}

func requireNoCancellationResend(t *testing.T, fixture *wireFixture, wait time.Duration) {
	t.Helper()
	require.NoError(t, fixture.peer.SetReadDeadline(time.Now().Add(wait)))
	for {
		var frame peerFrame
		err := fixture.decoder.Decode(&frame)
		if err != nil {
			return
		}
		require.NotEqual(t, "terminal/cancel", frame.Method, "a terminal cancel was resent")
		require.NotEqual(t, "session/cancel", frame.Method, "stop must never cancel the session")
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-003.1
// @covers AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.3
func TestWireBackgroundShellStop(t *testing.T) {
	for _, target := range []string{"launch-id", "shell-id"} {
		t.Run(target, func(t *testing.T) {
			fixture := backgroundFixture(t)
			addCancellableBackgroundTerminal(fixture, "term-a", "launch-a", true)
			addCancellableBackgroundTerminal(fixture, "term-b", "launch-b", true)
			fixture.update(fixtureSession, backgroundState(backgroundEntries("term-a", "term-b"), true))
			byWorkID := backgroundObservationsByWorkID(t, fixture, "stop-running-marker")
			require.Len(t, byWorkID, 2)
			launchWorkID := entityID(fixtureSession, "launch-a")
			shellWorkID := entityID(fixtureSession, "shell:term-a")
			workA, ok := byWorkID[shellWorkID]
			require.True(t, ok)
			require.Equal(t, launchWorkID, workA.SourceCallID)
			require.True(t, workA.Capabilities.Actions[streams.WorkloadActionStop].Supported)
			require.True(t, workA.Capabilities.Actions[streams.WorkloadActionStop].Available)
			workB := byWorkID[entityID(fixtureSession, "shell:term-b")]
			require.True(t, workB.Capabilities.Actions[streams.WorkloadActionStop].Available)

			workID := launchWorkID
			if target == "shell-id" {
				workID = shellWorkID
			}
			done := startBackgroundAction(fixture, fixture.ctx, streams.BackgroundWorkActionRequest{
				WorkID: workID, Action: streams.WorkloadActionStop,
			})
			request := fixture.read("terminal/cancel")
			require.Equal(t, fixtureSession, request.Params["sessionId"])
			require.Equal(t, "term-a", request.Params["terminalId"])

			// The adapter lock must not stay held while the peer answers.
			sessionResult := make(chan string, 1)
			go func() { sessionResult <- fixture.adapter.GetSessionID() }()
			select {
			case sessionID := <-sessionResult:
				require.Equal(t, fixtureSession, sessionID)
			case <-time.After(200 * time.Millisecond):
				t.Fatal("adapter lock was held during the cancellation request")
			}

			fixture.reply(request, map[string]any{})
			result := awaitBackgroundAction(t, done)
			require.NoError(t, result.err)
			require.NotNil(t, result.resp)
			require.True(t, result.resp.Success)
			require.False(t, result.resp.Uncertain)
			require.Equal(t, workID, result.resp.WorkID)
			require.Equal(t, streams.WorkloadActionStop, result.resp.Action)

			// The acknowledgement leaves both jobs running until their exits.
			snapshot, err := fixture.adapter.BackgroundWorkSnapshot(fixture.ctx)
			require.NoError(t, err)
			snapshotByID := make(map[string]streams.WorkloadRunObservation, len(snapshot.Workloads))
			for _, workload := range snapshot.Workloads {
				snapshotByID[workload.WorkID] = workload
			}
			require.Equal(t, streams.RunStateRunning, snapshotByID[shellWorkID].State)
			require.Equal(t, streams.RunStateRunning, snapshotByID[entityID(fixtureSession, "shell:term-b")].State)

			fixture.update(fixtureSession, map[string]any{
				"sessionUpdate": "terminal_update", "terminalId": "term-a",
				"command": "go test ./...", "exitStatus": map[string]any{"exitCode": 0},
			})
			fixture.event(streams.EventTypeToolUpdate)
			exited := backgroundObservationsByWorkID(t, fixture, "stop-exit-marker")
			require.Len(t, exited, 1)
			require.Equal(t, streams.RunStateCompleted, exited[shellWorkID].State)
			updated, err := fixture.adapter.BackgroundWorkSnapshot(fixture.ctx)
			require.NoError(t, err)
			updatedByID := make(map[string]streams.WorkloadRunObservation, len(updated.Workloads))
			for _, workload := range updated.Workloads {
				updatedByID[workload.WorkID] = workload
			}
			require.Equal(t, streams.RunStateCompleted, updatedByID[shellWorkID].State)
			require.Equal(t, streams.RunStateRunning, updatedByID[entityID(fixtureSession, "shell:term-b")].State)
		})
	}

	t.Run("capability withdrawal and absent fields", func(t *testing.T) {
		fixture := backgroundFixture(t)
		addCancellableBackgroundTerminal(fixture, "term-a", "launch-a", true)
		fixture.update(fixtureSession, backgroundState(backgroundEntries("term-a"), true))
		initial := backgroundObservationsByWorkID(t, fixture, "capability-initial-marker")
		shellID := entityID(fixtureSession, "shell:term-a")
		require.True(t, initial[shellID].Capabilities.Actions[streams.WorkloadActionStop].Available)

		// An absent capabilities field keeps the previous advertisement.
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "terminal_update", "terminalId": "term-a",
			"output": map[string]any{"data": encodeTerminalOutput("more output")},
		})
		fixture.event(streams.EventTypeToolUpdate)
		retained := backgroundObservationsByWorkID(t, fixture, "capability-retained-marker")
		require.True(t, retained[shellID].Capabilities.Actions[streams.WorkloadActionStop].Supported)
		require.True(t, retained[shellID].Capabilities.Actions[streams.WorkloadActionStop].Available)

		// Null clears the capability and the declaration becomes unavailable.
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "terminal_update", "terminalId": "term-a", "capabilities": nil,
		})
		fixture.event(streams.EventTypeToolUpdate)
		withdrawn := backgroundObservationsByWorkID(t, fixture, "capability-withdrawn-marker")
		require.False(t, withdrawn[shellID].Capabilities.Actions[streams.WorkloadActionStop].Supported)
		require.False(t, withdrawn[shellID].Capabilities.Actions[streams.WorkloadActionStop].Available)
	})

	t.Run("rejected targets send nothing", func(t *testing.T) {
		t.Run("unknown job", func(t *testing.T) {
			fixture := backgroundFixture(t)
			expectBackgroundActionRejectedNoWire(t, fixture, streams.BackgroundWorkActionRequest{
				WorkID: entityID(fixtureSession, "missing-launch"), Action: streams.WorkloadActionStop,
			})
		})

		t.Run("ended job", func(t *testing.T) {
			fixture := backgroundFixture(t)
			addCancellableBackgroundTerminal(fixture, "term-a", "launch-a", true)
			fixture.update(fixtureSession, backgroundState(backgroundEntries("term-a"), true))
			backgroundObservationsByWorkID(t, fixture, "ended-setup-marker")
			fixture.update(fixtureSession, map[string]any{
				"sessionUpdate": "terminal_update", "terminalId": "term-a",
				"command": "go test ./...", "exitStatus": map[string]any{"exitCode": 0},
			})
			fixture.event(streams.EventTypeToolUpdate)
			backgroundObservationsByWorkID(t, fixture, "ended-state-marker")
			expectBackgroundActionRejectedNoWire(t, fixture, streams.BackgroundWorkActionRequest{
				WorkID: entityID(fixtureSession, "launch-a"), Action: streams.WorkloadActionStop,
			})
		})

		t.Run("delisted job", func(t *testing.T) {
			fixture := backgroundFixture(t)
			addCancellableBackgroundTerminal(fixture, "term-a", "launch-a", true)
			fixture.update(fixtureSession, backgroundState(backgroundEntries("term-a"), true))
			backgroundObservationsByWorkID(t, fixture, "delisted-setup-marker")
			fixture.update(fixtureSession, backgroundState(backgroundEntries(), true))
			delisted := backgroundObservationsByWorkID(t, fixture, "delisted-state-marker")
			capability := delisted[entityID(fixtureSession, "shell:term-a")].
				Capabilities.Actions[streams.WorkloadActionStop]
			require.False(t, capability.Available)
			require.Equal(t, string(streams.ActionReasonNotRunning), capability.Reason)
			expectBackgroundActionRejectedNoWire(t, fixture, streams.BackgroundWorkActionRequest{
				WorkID: entityID(fixtureSession, "launch-a"), Action: streams.WorkloadActionStop,
			})
		})

		t.Run("withdrawn capability", func(t *testing.T) {
			fixture := backgroundFixture(t)
			addCancellableBackgroundTerminal(fixture, "term-a", "launch-a", true)
			fixture.update(fixtureSession, backgroundState(backgroundEntries("term-a"), true))
			backgroundObservationsByWorkID(t, fixture, "withdrawn-setup-marker")
			fixture.update(fixtureSession, map[string]any{
				"sessionUpdate": "terminal_update", "terminalId": "term-a", "capabilities": nil,
			})
			fixture.event(streams.EventTypeToolUpdate)
			backgroundObservationsByWorkID(t, fixture, "withdrawn-state-marker")
			expectBackgroundActionRejectedNoWire(t, fixture, streams.BackgroundWorkActionRequest{
				WorkID: entityID(fixtureSession, "launch-a"), Action: streams.WorkloadActionStop,
			})
		})

		t.Run("foreign session job", func(t *testing.T) {
			fixture := backgroundFixture(t)
			addCancellableBackgroundTerminal(fixture, "term-a", "launch-a", true)
			fixture.update(fixtureSession, backgroundState(backgroundEntries("term-a"), true))
			backgroundObservationsByWorkID(t, fixture, "foreign-setup-marker")
			expectBackgroundActionRejectedNoWire(t, fixture, streams.BackgroundWorkActionRequest{
				WorkID: entityID("foreign-session", "launch-a"), Action: streams.WorkloadActionStop,
			})
		})

		t.Run("non-Claude adapter", func(t *testing.T) {
			fixture := newWireFixture(t)
			fixture.adapter.cfg.AgentBackgroundWorkEnabled = true
			fixture.adapter.cfg.AgentID = "other-acp"
			fixture.initialize()
			fixture.newSession(fixtureSession)
			addCancellableBackgroundTerminal(fixture, "term-a", "launch-a", true)
			fixture.update(fixtureSession, backgroundState(backgroundEntries("term-a"), true))
			observed := backgroundObservationsByWorkID(t, fixture, "other-agent-marker")
			capability := observed[entityID(fixtureSession, "shell:term-a")].Capabilities.Actions[streams.WorkloadActionStop]
			require.False(t, capability.Supported)
			require.False(t, capability.Available)
			expectBackgroundActionRejectedNoWire(t, fixture, streams.BackgroundWorkActionRequest{
				WorkID: entityID(fixtureSession, "launch-a"), Action: streams.WorkloadActionStop,
			})
		})

		t.Run("unsupported action", func(t *testing.T) {
			fixture := backgroundFixture(t)
			expectBackgroundActionRejectedNoWire(t, fixture, streams.BackgroundWorkActionRequest{
				WorkID: entityID(fixtureSession, "launch-a"), Action: streams.WorkloadActionInterrupt,
			})
		})
	})

	t.Run("peer error returns failure without resend", func(t *testing.T) {
		fixture := backgroundFixture(t)
		addCancellableBackgroundTerminal(fixture, "term-a", "launch-a", true)
		fixture.update(fixtureSession, backgroundState(backgroundEntries("term-a"), true))
		backgroundObservationsByWorkID(t, fixture, "peer-error-marker")
		done := startBackgroundAction(fixture, fixture.ctx, streams.BackgroundWorkActionRequest{
			WorkID: entityID(fixtureSession, "launch-a"), Action: streams.WorkloadActionStop,
		})
		request := fixture.read("terminal/cancel")
		fixture.send(map[string]any{
			"id": request.ID, "error": map[string]any{"code": -32602, "message": "terminal is not cancellable"},
		})
		result := awaitBackgroundAction(t, done)
		require.NoError(t, result.err)
		require.NotNil(t, result.resp)
		require.False(t, result.resp.Success)
		require.False(t, result.resp.Uncertain)
		require.NotEmpty(t, result.resp.Error)
		requireNoCancellationResend(t, fixture, 100*time.Millisecond)
	})

	t.Run("timeout returns uncertain without resend", func(t *testing.T) {
		fixture := backgroundFixture(t)
		addCancellableBackgroundTerminal(fixture, "term-a", "launch-a", true)
		fixture.update(fixtureSession, backgroundState(backgroundEntries("term-a"), true))
		backgroundObservationsByWorkID(t, fixture, "timeout-marker")
		actionCtx, cancel := context.WithTimeout(fixture.ctx, 150*time.Millisecond)
		defer cancel()
		done := startBackgroundAction(fixture, actionCtx, streams.BackgroundWorkActionRequest{
			WorkID: entityID(fixtureSession, "launch-a"), Action: streams.WorkloadActionStop,
		})
		fixture.read("terminal/cancel")
		result := awaitBackgroundAction(t, done)
		require.NoError(t, result.err)
		require.NotNil(t, result.resp)
		require.False(t, result.resp.Success)
		require.True(t, result.resp.Uncertain)
		requireNoCancellationResend(t, fixture, 100*time.Millisecond)
	})
}
