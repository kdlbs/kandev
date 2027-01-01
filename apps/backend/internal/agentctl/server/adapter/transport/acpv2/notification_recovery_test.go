package acpv2

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func requireNoAdapterEvent(t *testing.T, fixture *wireFixture, wait time.Duration) {
	t.Helper()
	select {
	case event := <-fixture.adapter.Updates():
		t.Fatalf("unexpected event while expecting silence: %+v", event)
	case <-time.After(wait):
	}
}

func requireSyntheticNotificationComplete(t *testing.T, fixture *wireFixture) streams.AgentEvent {
	t.Helper()
	event := fixture.event(streams.EventTypeComplete)
	require.Zero(t, event.PromptGeneration)
	require.Equal(t, true, event.Data[streams.AgentEventDataSynthetic])
	require.Equal(t, streams.SyntheticReasonAsyncTurnIdle, event.Data[streams.AgentEventDataSyntheticReason])
	require.Equal(t, "end_turn", event.Data["stop_reason"])
	require.Equal(t, streams.ReplyDispositionExcluded, event.ReplyDisposition)
	require.True(t, event.ProviderTurnEndEvidence)
	return event
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationSettlesOnceWithTurnEndEvidence(t *testing.T) {
	fixture := backgroundFixture(t)
	done, request := fixture.prompt()
	fixture.reply(request, map[string]any{"messageId": "user-message"})
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "answer", "parent")
	require.Equal(t, "parent", fixture.event(streams.EventTypeMessageChunk).Text)
	fixture.state("idle", "end_turn")
	parent := fixture.event(streams.EventTypeComplete)
	require.EqualValues(t, 27, parent.PromptGeneration)
	require.NoError(t, fixture.wait(done))

	fixture.state("running", "")
	fixture.chunk(fixtureSession, "followup", "Finished notification")
	chunk := fixture.event(streams.EventTypeMessageChunk)
	require.Equal(t, "Finished notification", chunk.Text)
	require.Zero(t, chunk.PromptGeneration)
	fixture.state("idle", "end_turn")
	requireSyntheticNotificationComplete(t, fixture)

	// Duplicate and stale idle frames cannot settle a second time.
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

	// A later notification owns exactly one new synthetic completion.
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "followup-2", "Second notification")
	require.Equal(t, "Second notification", fixture.event(streams.EventTypeMessageChunk).Text)
	fixture.state("idle", "end_turn")
	requireSyntheticNotificationComplete(t, fixture)
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationRequiresLiveActivity(t *testing.T) {
	fixture := backgroundFixture(t)
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

	fixture.state("running", "")
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

	fixture.state("running", "")
	fixture.state("idle", "")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

	fixture.chunk(fixtureSession, "followup", "Finished notification")
	require.Equal(t, "Finished notification", fixture.event(streams.EventTypeMessageChunk).Text)
	fixture.state("idle", "")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	fixture.state("idle", "end_turn")
	requireSyntheticNotificationComplete(t, fixture)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationErrorWithoutOutputSettlesFailureOnce(t *testing.T) {
	fixture := backgroundFixture(t)
	fixture.state("idle", "error")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

	fixture.state("running", "")
	fixture.state("idle", "error")
	failure := fixture.event(streams.EventTypeError)
	require.Zero(t, failure.PromptGeneration)
	require.Equal(t, true, failure.Data[streams.AgentEventDataSynthetic])
	require.NotContains(t, failure.Data, streams.AgentEventDataMaintenanceOnly)
	require.NotNil(t, failure.ProviderError)
	require.Equal(t, "failure fixture", failure.ProviderError.Message)

	fixture.state("idle", "error")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.2
// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationCannotClosePendingSuccessor(t *testing.T) {
	fixture := backgroundFixture(t)
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "followup", "Pending notification")
	require.Zero(t, fixture.event(streams.EventTypeMessageChunk).PromptGeneration)

	done, request := fixture.prompt()
	fixture.reply(request, map[string]any{"messageId": "user-message"})
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "answer", "successor response")
	chunk := fixture.event(streams.EventTypeMessageChunk)
	require.EqualValues(t, 27, chunk.PromptGeneration)
	fixture.state("idle", "end_turn")
	outcome := fixture.event(streams.EventTypeComplete)
	require.EqualValues(t, 27, outcome.PromptGeneration)
	require.NoError(t, fixture.wait(done))

	// The pending notification activity was cleared by the successor prompt;
	// a stale idle after it settles cannot close another turn.
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationReconnectReplayIsStale(t *testing.T) {
	fixture := backgroundFixture(t)
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "followup", "Activity before reconnect")
	require.Equal(t, "Activity before reconnect", fixture.event(streams.EventTypeMessageChunk).Text)

	// Buffer a post-replay-complete frame to prove commit-time replay never
	// synthesizes a completion for activity that predates the resume.
	load := asyncCall(func() error {
		return fixture.adapter.ResumeSession(fixture.ctx, fixtureSession, nil)
	})
	request := fixture.read("session/resume")
	fixture.chunk(fixtureSession, "old", "persisted notification")
	fixture.state("idle", "end_turn")
	fixture.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
	fixture.chunk(fixtureSession, "buffered", "buffered during resume")
	fixture.state("idle", "end_turn")
	fixture.reply(request, map[string]any{})
	require.NoError(t, fixture.wait(load))
	fixture.event(streams.EventTypeSessionStatus)
	fixture.event(streams.EventTypeSessionModels)
	// Post-replay frames still project as live content, but the replayed idle
	// boundary cannot synthesize a stale completion.
	require.Equal(t, "buffered during resume", fixture.event(streams.EventTypeMessageChunk).Text)
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

	// Pending pre-reconnect activity is gone, so an idle after reconnect is stale.
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

	// Fresh live notification activity after reconnect settles once.
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "fresh", "Fresh notification")
	require.Equal(t, "Fresh notification", fixture.event(streams.EventTypeMessageChunk).Text)
	fixture.state("idle", "end_turn")
	requireSyntheticNotificationComplete(t, fixture)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationReconnectPostReplayCycleSettlesOnce(t *testing.T) {
	fixture := backgroundFixture(t)
	load := asyncCall(func() error {
		return fixture.adapter.ResumeSession(fixture.ctx, fixtureSession, nil)
	})
	request := fixture.read("session/resume")
	fixture.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "new-notification", "post-replay notification")
	fixture.state("idle", "end_turn")
	fixture.reply(request, map[string]any{})
	require.NoError(t, fixture.wait(load))

	fixture.event(streams.EventTypeSessionStatus)
	fixture.event(streams.EventTypeSessionModels)
	require.Equal(t, "post-replay notification", fixture.event(streams.EventTypeMessageChunk).Text)
	requireSyntheticNotificationComplete(t, fixture)

	// Duplicate stale idle boundaries after commit cannot settle a second time.
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

	fixture.state("running", "")
	fixture.chunk(fixtureSession, "next-notification", "second post-replay notification")
	require.Equal(t, "second post-replay notification", fixture.event(streams.EventTypeMessageChunk).Text)
	fixture.state("idle", "end_turn")
	requireSyntheticNotificationComplete(t, fixture)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationReconnectErrorSettlesFailureOnce(t *testing.T) {
	fixture := backgroundFixture(t)
	load := asyncCall(func() error {
		return fixture.adapter.ResumeSession(fixture.ctx, fixtureSession, nil)
	})
	request := fixture.read("session/resume")
	fixture.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "replay-failure", "replayed failure")
	fixture.state("idle", "error")
	fixture.reply(request, map[string]any{})
	require.NoError(t, fixture.wait(load))

	fixture.event(streams.EventTypeSessionStatus)
	fixture.event(streams.EventTypeSessionModels)
	require.Equal(t, "replayed failure", fixture.event(streams.EventTypeMessageChunk).Text)
	failure := fixture.event(streams.EventTypeError)
	require.Equal(t, streams.ACPForegroundFailureMessage, failure.Error)
	require.NotNil(t, failure.ProviderError)
	require.Equal(t, "failure fixture", failure.ProviderError.Message)
	require.Equal(t, 10, failure.ProviderError.RPCCode)
	require.Equal(t, true, failure.Data[streams.AgentEventDataSynthetic])
	require.Equal(t, "error", failure.Data["stop_reason"])
	require.Zero(t, failure.PromptGeneration)

	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	fixture.state("idle", "error")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.2
// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationReconnectPendingActivityCannotCloseSuccessor(t *testing.T) {
	fixture := backgroundFixture(t)
	load := asyncCall(func() error {
		return fixture.adapter.ResumeSession(fixture.ctx, fixtureSession, nil)
	})
	request := fixture.read("session/resume")
	fixture.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "pending-replay", "pending post-replay notification")
	fixture.reply(request, map[string]any{})
	require.NoError(t, fixture.wait(load))

	fixture.event(streams.EventTypeSessionStatus)
	fixture.event(streams.EventTypeSessionModels)
	require.Equal(t, "pending post-replay notification", fixture.event(streams.EventTypeMessageChunk).Text)

	// A foreground prompt takes ownership; the pending notification activity
	// must not close the successor turn or synthesize a late completion.
	done, promptRequest := fixture.prompt()
	fixture.reply(promptRequest, map[string]any{"messageId": "user-message"})
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "answer", "foreground answer")
	answer := fixture.event(streams.EventTypeMessageChunk)
	require.EqualValues(t, 27, answer.PromptGeneration)
	fixture.state("idle", "end_turn")
	complete := fixture.event(streams.EventTypeComplete)
	require.EqualValues(t, 27, complete.PromptGeneration)
	require.NoError(t, fixture.wait(done))

	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationErrorSettlesFailureOnce(t *testing.T) {
	fixture := backgroundFixture(t)
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "followup", "notification failed")
	require.Equal(t, "notification failed", fixture.event(streams.EventTypeMessageChunk).Text)

	fixture.state("idle", "error")
	failure := fixture.event(streams.EventTypeError)
	require.Equal(t, streams.ACPForegroundFailureMessage, failure.Error)
	require.NotNil(t, failure.ProviderError)
	require.Equal(t, "failure fixture", failure.ProviderError.Message)
	require.Equal(t, 10, failure.ProviderError.RPCCode)
	require.Equal(t, true, failure.Data[streams.AgentEventDataSynthetic])
	require.Equal(t, "error", failure.Data["stop_reason"])
	require.Zero(t, failure.PromptGeneration)

	fixture.state("idle", "error")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationCancelledSettlesOnce(t *testing.T) {
	fixture := backgroundFixture(t)
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "followup", "notification cancelled")
	require.Equal(t, "notification cancelled", fixture.event(streams.EventTypeMessageChunk).Text)

	fixture.state("idle", "cancelled")
	event := fixture.event(streams.EventTypeComplete)
	require.Zero(t, event.PromptGeneration)
	require.Equal(t, true, event.Data[streams.AgentEventDataSynthetic])
	require.Equal(t, "cancelled", event.Data["stop_reason"])
	fixture.state("idle", "cancelled")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.2
// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireUnsolicitedNotificationErrorCannotCloseSuccessor(t *testing.T) {
	fixture := backgroundFixture(t)
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "followup", "pending notification")
	require.Zero(t, fixture.event(streams.EventTypeMessageChunk).PromptGeneration)

	done, request := fixture.prompt()
	fixture.reply(request, map[string]any{"messageId": "user-message"})
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "answer", "successor response")
	require.EqualValues(t, 27, fixture.event(streams.EventTypeMessageChunk).PromptGeneration)
	fixture.state("idle", "error")
	failure := fixture.event(streams.EventTypeError)
	require.EqualValues(t, 27, failure.PromptGeneration)
	require.EqualError(t, fixture.wait(done), streams.ACPForegroundFailureMessage)

	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestWireBackgroundShellExitDoesNotCompleteNotificationTurn(t *testing.T) {
	fixture := backgroundFixture(t)
	_ = addBackgroundTerminal(fixture, "terminal")
	fixture.update(fixtureSession, backgroundState(backgroundEntries("terminal"), true))
	fixture.event(streams.EventTypeBackgroundWorkUpdated)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "terminal_update", "terminalId": "terminal",
		"output":     map[string]any{"data": encodeTerminalOutput("shell finished")},
		"exitStatus": map[string]any{"exitCode": 0},
	})
	fixture.event(streams.EventTypeToolUpdate)
	fixture.event(streams.EventTypeBackgroundWorkUpdated)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "state_update", "state": "idle", "stopReason": "end_turn",
		"background": backgroundEntries("terminal"),
	})
	requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

	fixture.state("running", "")
	fixture.chunk(fixtureSession, "followup", "Finished notification")
	require.Equal(t, "Finished notification", fixture.event(streams.EventTypeMessageChunk).Text)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "state_update", "state": "idle", "stopReason": "end_turn",
		"background": backgroundEntries("terminal"),
	})
	requireSyntheticNotificationComplete(t, fixture)
}

// @covers AC-AGENTS-ACP-V2-002.2
func TestWireWakeSettlement(t *testing.T) {
	for _, mode := range []string{"permission", "form"} {
		t.Run(mode+" request only", func(t *testing.T) {
			fixture := newWireFixture(t)
			permissions := make(chan *types.PermissionRequest, 2)
			forms := make(chan *types.UserInputRequest, 2)
			fixture.adapter.SetPermissionHandler(func(_ context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
				permissions <- req
				return &types.PermissionResponse{OptionID: "reject"}, nil
			})
			fixture.adapter.SetUserInputRequestHandler(func(_ context.Context, req *types.UserInputRequest) (*types.UserInputResponse, error) {
				forms <- req
				return &types.UserInputResponse{Rejected: true}, nil
			})
			fixture.initialize()
			fixture.newSession(fixtureSession)

			done, prompt := fixture.prompt()
			fixture.reply(prompt, map[string]any{"messageId": "parent-user-message"})
			fixture.state("running", "")
			fixture.state("idle", "end_turn")
			fixture.event(streams.EventTypeComplete)
			require.NoError(t, fixture.wait(done))

			fixture.state("requires_action", "")
			if mode == "permission" {
				fixture.send(permissionFrame("wake-request", fixtureSession, "read", "tool-1"))
				awaitPermissionInvocation(t, permissions, "read")
				reply := readRequestReply(t, fixture, "wake-request")
				require.JSONEq(t, `{"outcome":{"outcome":"selected","optionId":"reject"}}`, string(reply.Result))
			} else {
				fixture.send(elicitationFrame("wake-request", fixtureSession, "Continue?", choiceSchema()))
				awaitElicitationInvocation(t, forms, "Continue?")
				reply := readRequestReply(t, fixture, "wake-request")
				require.JSONEq(t, `{"action":"decline"}`, string(reply.Result))
			}

			fixture.state("idle", "end_turn")
			requireSyntheticNotificationComplete(t, fixture)
			fixture.state("idle", "end_turn")
			requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

			// A successor foreground turn still settles exactly once.
			done, prompt = fixture.prompt()
			fixture.reply(prompt, map[string]any{"messageId": "successor-user-message"})
			fixture.state("running", "")
			fixture.chunk(fixtureSession, "successor-answer", "successor")
			chunk := fixture.event(streams.EventTypeMessageChunk)
			require.EqualValues(t, 27, chunk.PromptGeneration)
			fixture.state("idle", "end_turn")
			complete := fixture.event(streams.EventTypeComplete)
			require.EqualValues(t, 27, complete.PromptGeneration)
			require.NoError(t, fixture.wait(done))
		})
	}

	t.Run("post replay requires_action fresh cycle", func(t *testing.T) {
		fixture := newWireFixture(t)
		permissions := make(chan *types.PermissionRequest, 2)
		fixture.adapter.SetPermissionHandler(func(_ context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
			permissions <- req
			return &types.PermissionResponse{OptionID: "reject"}, nil
		})
		fixture.initialize()
		fixture.newSession(fixtureSession)
		load := asyncCall(func() error {
			return fixture.adapter.ResumeSession(fixture.ctx, fixtureSession, nil)
		})
		request := fixture.read("session/resume")
		fixture.chunk(fixtureSession, "old-replay", "persisted notification")
		fixture.state("idle", "end_turn")
		fixture.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
		fixture.state("requires_action", "")
		fixture.reply(request, map[string]any{})
		require.NoError(t, fixture.wait(load))
		fixture.event(streams.EventTypeSessionStatus)
		fixture.event(streams.EventTypeSessionModels)
		requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

		fixture.send(permissionFrame("post-replay", fixtureSession, "read", "tool-1"))
		awaitPermissionInvocation(t, permissions, "read")
		reply := readRequestReply(t, fixture, "post-replay")
		require.JSONEq(t, `{"outcome":{"outcome":"selected","optionId":"reject"}}`, string(reply.Result))
		fixture.state("idle", "end_turn")
		requireSyntheticNotificationComplete(t, fixture)
		fixture.state("idle", "end_turn")
		requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	})

	t.Run("state only replay cycle emits nothing", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		load := asyncCall(func() error {
			return fixture.adapter.ResumeSession(fixture.ctx, fixtureSession, nil)
		})
		request := fixture.read("session/resume")
		fixture.chunk(fixtureSession, "old-replay", "persisted notification")
		fixture.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
		fixture.state("requires_action", "")
		fixture.state("idle", "end_turn")
		fixture.reply(request, map[string]any{})
		require.NoError(t, fixture.wait(load))
		fixture.event(streams.EventTypeSessionStatus)
		fixture.event(streams.EventTypeSessionModels)
		requireNoAdapterEvent(t, fixture, 120*time.Millisecond)

		fixture.state("idle", "end_turn")
		requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	})
}

func compactionUpdate(fixture *wireFixture, id, status string) {
	fixture.t.Helper()
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "compaction_update", "compactionId": id, "status": status,
	})
}

func expectMaintenanceOnlyComplete(t *testing.T, fixture *wireFixture, want bool) streams.AgentEvent {
	t.Helper()
	complete := requireSyntheticNotificationComplete(t, fixture)
	maintenance, _ := complete.Data["maintenance_only"].(bool)
	require.Equal(t, want, maintenance)
	return complete
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.11
func TestWireCompactionOnlyTurnSettles(t *testing.T) {
	for _, status := range []string{"completed", "failed", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			fixture := newWireFixture(t)
			fixture.initialize()
			fixture.newSession(fixtureSession)
			fixture.state("running", "")
			compactionUpdate(fixture, "compact-"+status, "in_progress")
			fixture.event(streams.EventTypeToolCall)
			compactionUpdate(fixture, "compact-"+status, status)
			fixture.event(streams.EventTypeToolUpdate)
			fixture.state("idle", "end_turn")
			expectMaintenanceOnlyComplete(t, fixture, true)
			fixture.state("idle", "end_turn")
			requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
		})
	}

	t.Run("mixed message cycle keeps normal completion", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.state("running", "")
		compactionUpdate(fixture, "compact-mixed", "in_progress")
		fixture.event(streams.EventTypeToolCall)
		fixture.chunk(fixtureSession, "notification-message", "Working")
		fixture.event(streams.EventTypeMessageChunk)
		compactionUpdate(fixture, "compact-mixed", "completed")
		fixture.event(streams.EventTypeToolUpdate)
		fixture.state("idle", "end_turn")
		expectMaintenanceOnlyComplete(t, fixture, false)
	})

	t.Run("permission dispatch clears maintenance marker", func(t *testing.T) {
		fixture := newWireFixture(t)
		invocations := make(chan *types.PermissionRequest, 1)
		fixture.adapter.SetPermissionHandler(func(_ context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
			invocations <- req
			return &types.PermissionResponse{OptionID: "reject"}, nil
		})
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.state("running", "")
		compactionUpdate(fixture, "compact-permission", "in_progress")
		fixture.event(streams.EventTypeToolCall)
		fixture.send(permissionFrame("compaction-permission", fixtureSession, "read", "tool-1"))
		awaitPermissionInvocation(t, invocations, "read")
		reply := readRequestReply(t, fixture, "compaction-permission")
		require.JSONEq(t, `{"outcome":{"outcome":"selected","optionId":"reject"}}`, string(reply.Result))
		compactionUpdate(fixture, "compact-permission", "completed")
		fixture.event(streams.EventTypeToolUpdate)
		fixture.state("idle", "end_turn")
		expectMaintenanceOnlyComplete(t, fixture, false)
	})

	t.Run("terminal update for a known compaction does not arm", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.state("running", "")
		compactionUpdate(fixture, "compact-known", "in_progress")
		fixture.event(streams.EventTypeToolCall)
		compactionUpdate(fixture, "compact-known", "completed")
		fixture.event(streams.EventTypeToolUpdate)
		fixture.state("idle", "end_turn")
		expectMaintenanceOnlyComplete(t, fixture, true)

		fixture.state("running", "")
		compactionUpdate(fixture, "compact-known", "completed")
		fixture.event(streams.EventTypeToolUpdate)
		fixture.state("idle", "end_turn")
		requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	})

	t.Run("child compaction does not arm root", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		addBackgroundChild(fixture, "child", "child-launch")
		fixture.update("child", map[string]any{
			"sessionUpdate": "compaction_update", "compactionId": "shared", "status": "in_progress",
		})
		child := fixture.event(streams.EventTypeToolCall)
		require.Equal(t, fixtureSession, child.SessionID)
		fixture.state("idle", "end_turn")
		requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	})

	t.Run("replayed compaction does not arm", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		load := asyncCall(func() error {
			return fixture.adapter.ResumeSession(fixture.ctx, fixtureSession, nil)
		})
		request := fixture.read("session/resume")
		compactionUpdate(fixture, "replay-compact", "in_progress")
		fixture.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
		fixture.reply(request, map[string]any{})
		require.NoError(t, fixture.wait(load))
		fixture.event(streams.EventTypeSessionStatus)
		fixture.event(streams.EventTypeSessionModels)
		fixture.state("idle", "end_turn")
		requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	})

	t.Run("prompt during compaction owns completion", func(t *testing.T) {
		fixture := newWireFixture(t)
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.state("running", "")
		compactionUpdate(fixture, "compact-prompt", "in_progress")
		fixture.event(streams.EventTypeToolCall)
		done, promptRequest := fixture.prompt()
		fixture.reply(promptRequest, map[string]any{"messageId": "user-message"})
		fixture.state("running", "")
		fixture.chunk(fixtureSession, "answer", "prompt answer")
		require.Equal(t, "prompt answer", fixture.event(streams.EventTypeMessageChunk).Text)
		fixture.state("idle", "end_turn")
		complete := fixture.event(streams.EventTypeComplete)
		require.EqualValues(t, 27, complete.PromptGeneration)
		require.NoError(t, fixture.wait(done))
		fixture.state("idle", "end_turn")
		requireNoAdapterEvent(t, fixture, 120*time.Millisecond)
	})
}
