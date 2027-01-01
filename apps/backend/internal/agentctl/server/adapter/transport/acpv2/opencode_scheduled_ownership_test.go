package acpv2

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func v2ScheduledAdmission(
	binding opencodeplugin.ScheduledTurnBinding, kind, eventID string, run int64,
) opencodeplugin.Admission {
	return opencodeplugin.Admission{
		EventID:          eventID,
		BehaviorID:       opencodeplugin.BehaviorScheduledTurns,
		NativeSessionID:  binding.NativeSessionID,
		NativeGeneration: binding.NativeGeneration,
		Scheduled: &opencodeplugin.ScheduledTurnPayload{
			Kind: "scheduled.turn." + kind, AutomationID: "aut_1", Run: run,
		},
	}
}

func replaceV2Session(t *testing.T, fixture *wireFixture, id string) {
	t.Helper()
	done := asyncCall(func() error {
		selected, err := fixture.adapter.NewSession(fixture.ctx, nil)
		if err == nil && selected != id {
			t.Errorf("selected session = %q, want %q", selected, id)
		}
		return err
	})
	fixture.reply(fixture.read("session/new"), map[string]any{"sessionId": id})
	fixture.reply(fixture.read("session/close"), map[string]any{})
	require.NoError(t, fixture.wait(done))
	fixture.event(streams.EventTypeSessionStatus)
	fixture.event(streams.EventTypeSessionModels)
}

func v2MessageChunkNotification(
	t *testing.T, sessionID, text string,
) wire.UpdateSessionNotification {
	t.Helper()
	raw := `{"sessionId":"` + sessionID + `","update":{` +
		`"sessionUpdate":"agent_message_chunk","messageId":"unsolicited-msg",` +
		`"content":{"type":"text","text":"` + text + `"}}}`
	var notification wire.UpdateSessionNotification
	require.NoError(t, json.Unmarshal([]byte(raw), &notification))
	return notification
}

func TestOpenCodeACPv2ScheduledBindingSerializesPromptsAndFencesSuccessors(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.adapter.cfg.AgentID = openCodeAgentID
	fixture.initialize()
	fixture.newSession("ses-v2")

	binding, ok := fixture.adapter.OpenCodePluginScheduledBinding()
	require.True(t, ok)
	require.Equal(t, "ses-v2", binding.NativeSessionID)
	require.NotZero(t, binding.NativeGeneration)

	start := v2ScheduledAdmission(binding, "started", "v2-start-1", 1)
	onCommit, _, _, err := fixture.adapter.BeginOpenCodePluginScheduledObservation(start)
	require.NoError(t, err)
	onCommit()
	require.True(t, fixture.adapter.OpenCodePluginScheduledTurnActive())
	_, reserved := fixture.adapter.ReserveOpenCodePluginPrompt()
	require.False(t, reserved)

	duplicateCommit, _, _, err := fixture.adapter.BeginOpenCodePluginScheduledObservation(start)
	require.NoError(t, err)
	duplicateCommit()

	unsolicited := v2MessageChunkNotification(t, "ses-v2", "duplicate")
	require.NoError(t, fixture.adapter.handleUpdate(fixture.ctx, unsolicited))
	select {
	case event := <-fixture.adapter.Updates():
		t.Fatalf("scheduled ownership projected unsolicited ACP frame: %#v", event)
	default:
	}

	promptCtx, cancelPrompt := context.WithTimeout(fixture.ctx, 20*time.Millisecond)
	defer cancelPrompt()
	require.ErrorIs(t, fixture.adapter.Prompt(promptCtx, "blocked", nil, 11), context.DeadlineExceeded)

	terminal := v2ScheduledAdmission(binding, "completed", "v2-terminal-1", 1)
	terminalCommit, _, terminalPublished, err := fixture.adapter.BeginOpenCodePluginScheduledObservation(terminal)
	require.NoError(t, err)
	terminalCommit()
	require.True(t, fixture.adapter.OpenCodePluginScheduledTurnActive())
	_, reserved = fixture.adapter.ReserveOpenCodePluginPrompt()
	require.False(t, reserved, "terminal ownership releases only after publication")
	terminalPublished()
	require.False(t, fixture.adapter.OpenCodePluginScheduledTurnActive())
	require.NoError(t, fixture.adapter.handleUpdate(fixture.ctx, unsolicited))
	require.Equal(t, streams.EventTypeMessageChunk, fixture.event(streams.EventTypeMessageChunk).Type)
	releaseReservation, reserved := fixture.adapter.ReserveOpenCodePluginPrompt()
	require.True(t, reserved)
	releaseReservation()

	nextStart := v2ScheduledAdmission(binding, "started", "v2-start-2", 2)
	nextCommit, _, _, err := fixture.adapter.BeginOpenCodePluginScheduledObservation(nextStart)
	require.NoError(t, err)
	nextCommit()
	nextTerminalCommit, _, nextTerminalPublished, err := fixture.adapter.BeginOpenCodePluginScheduledObservation(
		v2ScheduledAdmission(binding, "completed", "v2-terminal-2", 2),
	)
	require.NoError(t, err)
	nextTerminalCommit()
	nextTerminalPublished()
	require.False(t, fixture.adapter.OpenCodePluginScheduledTurnActive())

	blockedStart := v2ScheduledAdmission(binding, "started", "v2-start-3", 3)
	reservedRelease, reserved := fixture.adapter.ReserveOpenCodePluginPrompt()
	require.True(t, reserved)
	_, _, _, err = fixture.adapter.BeginOpenCodePluginScheduledObservation(blockedStart)
	require.ErrorIs(t, err, opencodeplugin.ErrAdmissionRevoked)
	reservedRelease()

	successorCommit, _, _, err := fixture.adapter.BeginOpenCodePluginScheduledObservation(blockedStart)
	require.NoError(t, err)
	successorCommit()

	replaceV2Session(t, fixture, "ses-v2-next")
	nextBinding, ok := fixture.adapter.OpenCodePluginScheduledBinding()
	require.True(t, ok)
	require.Equal(t, "ses-v2-next", nextBinding.NativeSessionID)
	require.Greater(t, nextBinding.NativeGeneration, binding.NativeGeneration)
	require.False(t, fixture.adapter.OpenCodePluginScheduledTurnActive())

	_, _, _, err = fixture.adapter.BeginOpenCodePluginScheduledObservation(
		v2ScheduledAdmission(binding, "completed", "v2-stale-terminal", 3),
	)
	require.ErrorIs(t, err, opencodeplugin.ErrAdmissionRevoked)

	newCommit, _, _, err := fixture.adapter.BeginOpenCodePluginScheduledObservation(
		v2ScheduledAdmission(nextBinding, "started", "v2-next-start", 1),
	)
	require.NoError(t, err)
	newCommit()
	require.True(t, fixture.adapter.OpenCodePluginScheduledTurnActive())

	require.False(t, fixture.adapter.ValidateOpenCodePluginAdmission(opencodeplugin.Admission{
		BehaviorID: opencodeplugin.BehaviorShellOutcomes,
	}))
}

func TestOpenCodeACPv2AutomaticCancel(t *testing.T) {
	f := newWireFixture(t)
	a := f.adapter
	a.cfg.AgentID = openCodeAgentID
	f.initialize()
	f.newSession(fixtureSession)
	a.mu.Lock()
	a.openInteractionScopeLocked(fixtureSession)
	scope := a.scope
	a.mu.Unlock()
	require.NotNil(t, scope)
	modeResult := "failed"
	a.SetAutomaticControl(func(_ context.Context, id string, generation uint64, mode string) (string, error) {
		require.Equal(t, fixtureSession, id)
		require.NotZero(t, generation)
		require.Equal(t, "interrupt", mode)
		return modeResult, nil
	})
	require.Error(t, a.Cancel(f.ctx))
	require.NoError(t, scope.ctx.Err())
	modeResult = "interrupted"
	confirmed, err := a.CancelWithEvidence(f.ctx)
	require.NoError(t, err)
	require.True(t, confirmed)
	require.ErrorIs(t, scope.ctx.Err(), context.Canceled)
}

func TestOpenCodeResumeFailureLeavesPromptAdmissionRetryable(t *testing.T) {
	f := newWireFixture(t)
	a := f.adapter
	a.cfg.AgentID = openCodeAgentID
	f.initialize()
	f.newSession(fixtureSession)
	fail := true
	a.SetAutomaticControl(func(_ context.Context, _ string, _ uint64, _ string) (string, error) {
		if fail {
			return "", context.DeadlineExceeded
		}
		return "enabled", nil
	})
	_, _, err := a.AdmitPrompt(f.ctx, "Continue", nil, 1)
	require.ErrorIs(t, err, streams.ErrPromptAdmissionDeferred)
	fail = false
	_, abort, err := a.AdmitPrompt(f.ctx, "Continue", nil, 2)
	require.NoError(t, err)
	abort()
}

func TestOpenCodeACPv2WakeupHoldControlsAreSessionScoped(t *testing.T) {
	f := newWireFixture(t)
	a := f.adapter
	a.cfg.AgentID = openCodeAgentID
	f.initialize()
	f.newSession(fixtureSession)
	state := streams.WakeupAvailable
	var calls []string
	a.SetAutomaticControl(func(_ context.Context, id string, generation uint64, mode string) (string, error) {
		require.Equal(t, fixtureSession, id)
		require.NotZero(t, generation)
		calls = append(calls, mode)
		if mode == streams.WakeupInspect {
			return state, nil
		}
		state = mode
		return mode, nil
	})
	binding, ok := a.OpenCodePluginScheduledBinding()
	require.True(t, ok)

	paused, err := a.ControlWakeups(f.ctx, binding, streams.BackgroundWorkActionRequest{
		Action: streams.SessionActionWakeups, Data: streams.WakeupPaused,
	})
	require.NoError(t, err)
	require.Equal(t, streams.WakeupPaused, paused)
	require.Equal(t, streams.WakeupPaused, state)

	enabled, err := a.ControlWakeups(f.ctx, binding, streams.BackgroundWorkActionRequest{
		Action: streams.SessionActionWakeups, Data: streams.WakeupEnabled,
	})
	require.NoError(t, err)
	require.Equal(t, streams.WakeupAvailable, enabled)
	require.Equal(t, streams.WakeupEnabled, state)
	require.Equal(t, []string{
		streams.WakeupInspect, streams.WakeupPaused, streams.WakeupInspect, streams.WakeupEnabled,
	}, calls)
}

func TestOpenCodeCommandWaitUnsupported(t *testing.T) {
	f := newWireFixture(t)
	f.adapter.cfg.AgentID = openCodeAgentID
	f.initialize()
	f.newSession("root")
	b, ok := f.adapter.OpenCodePluginScheduledBinding()
	require.True(t, ok)
	_, ok = f.adapter.BeginOpenCodePluginAdmission(opencodeplugin.Admission{BehaviorID: opencodeplugin.BehaviorShellOutcomes, NativeSessionID: "root", NativeGeneration: b.NativeGeneration, ClaimKey: "shell"})
	require.False(t, ok)
}
