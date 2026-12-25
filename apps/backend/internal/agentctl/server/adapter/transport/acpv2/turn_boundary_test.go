package acpv2

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestPromptRecordsPerTurnBoundaryAndEmitsTurnStarted(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	f.newSession(fixtureSession)

	_, ok := f.adapter.RecordedTurnStart(fixtureSession)
	require.False(t, ok, "a newly attached session has no dispatched prompt boundary")

	firstDone, firstRequest := f.prompt()
	firstStart, ok := f.adapter.RecordedTurnStart(fixtureSession)
	require.True(t, ok)
	f.reply(firstRequest, map[string]any{"messageId": "accepted-1"})
	f.state("running", "")
	f.state("idle", "end_turn")
	f.event(streams.EventTypeComplete)
	require.NoError(t, f.wait(firstDone))

	time.Sleep(time.Millisecond)
	secondDone, secondRequest := f.prompt()
	secondStart, ok := f.adapter.RecordedTurnStart(fixtureSession)
	require.True(t, ok)
	require.True(t, secondStart.After(firstStart),
		"each dispatched prompt advances the liveness baseline")
	require.False(t, secondStart.Equal(f.adapter.sessionStarted),
		"the per-turn boundary is not the session attach timestamp")
	f.reply(secondRequest, map[string]any{"messageId": "accepted-2"})
	f.state("running", "")
	f.state("idle", "end_turn")
	f.event(streams.EventTypeComplete)
	require.NoError(t, f.wait(secondDone))
}

func TestAbortedPromptAdmissionDoesNotStartTurnBoundary(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	f.newSession(fixtureSession)

	_, abort, err := f.adapter.AdmitPrompt(f.ctx, "aborted", nil, 28)
	require.NoError(t, err)
	abort()

	_, ok := f.adapter.RecordedTurnStart(fixtureSession)
	require.False(t, ok, "an aborted admission must not establish a turn boundary")
	select {
	case event := <-f.adapter.Updates():
		t.Fatalf("aborted admission emitted %q", event.Type)
	default:
	}
}

func TestUnsolicitedProviderWakeDoesNotAdvanceRecordedTurnStart(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	f.newSession(fixtureSession)

	f.state("running", "")
	f.state("idle", "end_turn")

	_, ok := f.adapter.RecordedTurnStart(fixtureSession)
	require.False(t, ok, "a provider-initiated continuation without prompt dispatch keeps the prior boundary")
}

func TestUnsolicitedProviderWakePreservesRecordedTurnStart(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	f.newSession(fixtureSession)
	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "accepted"})
	f.state("running", "")
	f.state("idle", "end_turn")
	f.event(streams.EventTypeComplete)
	require.NoError(t, f.wait(done))
	firstStart, ok := f.adapter.RecordedTurnStart(fixtureSession)
	require.True(t, ok)

	f.state("running", "")
	f.chunk(fixtureSession, "wake-message", "background finished")
	require.Equal(t, "background finished", f.event(streams.EventTypeMessageChunk).Text)
	f.state("idle", "end_turn")
	f.event(streams.EventTypeComplete)

	afterWake, ok := f.adapter.RecordedTurnStart(fixtureSession)
	require.True(t, ok)
	require.Equal(t, firstStart, afterWake,
		"an unsolicited wake without prompt dispatch must preserve the populated baseline")
}

func TestProviderReplacementSettlementUsesGenerationBaseline(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	f.newSession(fixtureSession)

	_, ok := f.adapter.RecordedTurnStart(fixtureSession)
	require.False(t, ok)
	generationStart, ok := f.adapter.RecordedProviderSettlementStart(fixtureSession)
	require.True(t, ok)
	require.False(t, generationStart.IsZero())

	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "accepted"})
	f.state("running", "")
	f.state("idle", "end_turn")
	f.event(streams.EventTypeComplete)
	require.NoError(t, f.wait(done))
	promptStart, ok := f.adapter.RecordedTurnStart(fixtureSession)
	require.True(t, ok)
	require.True(t, promptStart.After(generationStart))

	settlementStart, ok := f.adapter.RecordedProviderSettlementStart(fixtureSession)
	require.True(t, ok)
	require.Equal(t, generationStart, settlementStart,
		"prompt dispatch must not narrow the replacement-safety baseline")
	_, ok = f.adapter.RecordedProviderSettlementStart("wrong-session")
	require.False(t, ok)
}

func TestNativeSessionChangeClearsRecordedTurnStart(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	f.newSession(fixtureSession)

	done, request := f.prompt()
	f.reply(request, map[string]any{"messageId": "accepted"})
	f.state("running", "")
	f.state("idle", "end_turn")
	f.event(streams.EventTypeComplete)
	require.NoError(t, f.wait(done))
	_, ok := f.adapter.RecordedTurnStart(fixtureSession)
	require.True(t, ok)

	replacement := asyncCall(func() error {
		_, err := f.adapter.ResetSession(f.ctx, nil)
		return err
	})
	f.reply(f.read("session/new"), map[string]any{"sessionId": "replacement-session"})
	f.reply(f.read("session/close"), map[string]any{})
	require.NoError(t, f.wait(replacement))
	_, ok = f.adapter.RecordedTurnStart(fixtureSession)
	require.False(t, ok, "the previous native session's baseline must be cleared")
	_, ok = f.adapter.RecordedTurnStart("replacement-session")
	require.False(t, ok, "the replacement session has no prompt boundary yet")
}
