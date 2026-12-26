package acp

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func scheduledTestAdmission(kind string) opencodeplugin.Admission {
	return opencodeplugin.Admission{
		EventID:          "evt-" + kind,
		BehaviorID:       opencodeplugin.BehaviorScheduledTurns,
		NativeSessionID:  "ses-scheduled",
		NativeGeneration: 1,
		ClaimKey:         "aut_1:1",
		Scheduled: &opencodeplugin.ScheduledTurnPayload{
			Kind:         kind,
			AutomationID: "aut_1",
			Run:          1,
		},
	}
}

func newScheduledOwnershipAdapter(t *testing.T) *Adapter {
	t.Helper()
	adapter := openCodeBackgroundAdapter(t, true)
	adapter.mu.Lock()
	adapter.sessionID = "ses-scheduled"
	adapter.nativeGeneration = 1
	adapter.mu.Unlock()
	t.Cleanup(func() { _ = adapter.Close() })
	return adapter
}

func TestOpenCodeScheduledTurnSerializesPromptBeforeRunningProjection(t *testing.T) {
	adapter := newScheduledOwnershipAdapter(t)
	onCommit, onAbort, onPublished, err := adapter.BeginOpenCodePluginScheduledObservation(
		scheduledTestAdmission("scheduled.turn.started"),
	)
	require.NoError(t, err)
	require.NotNil(t, onCommit)
	require.NotNil(t, onAbort)
	require.NotNil(t, onPublished)
	onCommit()

	require.True(t, adapter.OpenCodePluginScheduledTurnActive())
	releaseReservation, reserved := adapter.ReserveOpenCodePluginPrompt()
	require.False(t, reserved, "a foreground prompt admitted before RUNNING projection must be refused")
	require.Nil(t, releaseReservation)

	promptCtx, promptTurn := newPromptTurnState(context.Background(), 1, false)
	acquired := make(chan error, 1)
	go func() {
		acquired <- adapter.acquirePromptTurn(promptCtx, promptTurn, true)
	}()
	select {
	case err := <-acquired:
		t.Fatalf("foreground prompt acquired ownership during scheduled turn: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	// A replayed start for the same run stays idempotent and keeps ownership.
	dupCommit, _, _, err := adapter.BeginOpenCodePluginScheduledObservation(
		scheduledTestAdmission("scheduled.turn.started"),
	)
	require.NoError(t, err)
	dupCommit()

	onCommit, onAbort, onPublished, err = adapter.BeginOpenCodePluginScheduledObservation(
		scheduledTestAdmission("scheduled.turn.completed"),
	)
	require.NoError(t, err)
	onCommit()
	select {
	case err := <-acquired:
		t.Fatalf("foreground prompt acquired ownership before terminal publication: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	onPublished()
	select {
	case err := <-acquired:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("foreground prompt did not acquire ownership after scheduled terminal publication")
	}
	adapter.finishPromptTurn(promptTurn)
	require.False(t, adapter.OpenCodePluginScheduledTurnActive())

	releaseReservation, reserved = adapter.ReserveOpenCodePluginPrompt()
	require.True(t, reserved)
	releaseReservation()
	_ = onAbort
}

func TestOpenCodeScheduledTurnRejectsStartWhileForegroundPromptOwnsAdmission(t *testing.T) {
	adapter := newScheduledOwnershipAdapter(t)
	release, reserved := adapter.ReserveOpenCodePluginPrompt()
	require.True(t, reserved)
	_, _, _, err := adapter.BeginOpenCodePluginScheduledObservation(
		scheduledTestAdmission("scheduled.turn.started"),
	)
	require.ErrorIs(t, err, opencodeplugin.ErrAdmissionRevoked)
	release()

	promptCtx, promptTurn := newPromptTurnState(context.Background(), 2, false)
	require.NoError(t, adapter.acquirePromptTurn(promptCtx, promptTurn, true))
	_, _, _, err = adapter.BeginOpenCodePluginScheduledObservation(
		scheduledTestAdmission("scheduled.turn.started"),
	)
	require.ErrorIs(t, err, opencodeplugin.ErrAdmissionRevoked)
	adapter.finishPromptTurn(promptTurn)

	onCommit, _, _, err := adapter.BeginOpenCodePluginScheduledObservation(
		scheduledTestAdmission("scheduled.turn.started"),
	)
	require.NoError(t, err)
	onCommit()
	adapter.invalidateScheduledTurnOwnership()
}

func TestOpenCodeScheduledTurnFencesTerminalAfterSuccessorOwnsSession(t *testing.T) {
	adapter := newScheduledOwnershipAdapter(t)
	onCommit, _, _, err := adapter.BeginOpenCodePluginScheduledObservation(
		scheduledTestAdmission("scheduled.turn.started"),
	)
	require.NoError(t, err)
	onCommit()

	// Replacing the native generation revokes the old owner and frees the gate.
	adapter.mu.Lock()
	adapter.nativeGeneration = 2
	adapter.mu.Unlock()
	adapter.invalidateScheduledTurnOwnership()

	stale := scheduledTestAdmission("scheduled.turn.completed")
	_, _, _, err = adapter.BeginOpenCodePluginScheduledObservation(stale)
	require.ErrorIs(t, err, opencodeplugin.ErrAdmissionRevoked)

	successor := scheduledTestAdmission("scheduled.turn.started")
	successor.NativeGeneration = 2
	successor.ClaimKey = "aut_2:1"
	successor.Scheduled.AutomationID = "aut_2"
	onCommit, _, onPublished, err := adapter.BeginOpenCodePluginScheduledObservation(successor)
	require.NoError(t, err)
	onCommit()

	// A terminal for the superseded run cannot settle the successor run.
	oldRunTerminal := scheduledTestAdmission("scheduled.turn.completed")
	oldRunTerminal.NativeGeneration = 2
	_, _, _, err = adapter.BeginOpenCodePluginScheduledObservation(oldRunTerminal)
	require.ErrorIs(t, err, opencodeplugin.ErrAdmissionRevoked)

	successorTerminal := scheduledTestAdmission("scheduled.turn.completed")
	successorTerminal.NativeGeneration = 2
	successorTerminal.ClaimKey = "aut_2:1"
	successorTerminal.Scheduled.AutomationID = "aut_2"
	terminalCommit, _, terminalPublished, err := adapter.BeginOpenCodePluginScheduledObservation(successorTerminal)
	require.NoError(t, err)
	terminalCommit()
	terminalPublished()
	require.False(t, adapter.OpenCodePluginScheduledTurnActive())
	reserved, ok := adapter.ReserveOpenCodePluginPrompt()
	require.True(t, ok)
	reserved()
	_ = onPublished

	// A second terminal for the same already-released run is fenced.
	_, _, _, err = adapter.BeginOpenCodePluginScheduledObservation(successorTerminal)
	require.ErrorIs(t, err, opencodeplugin.ErrAdmissionRevoked)
}

func TestOpenCodeStopInterruptsScheduledOwner(t *testing.T) {
	a := newScheduledOwnershipAdapter(t)
	commit, _, _, err := a.BeginOpenCodePluginScheduledObservation(scheduledTestAdmission("scheduled.turn.started"))
	require.NoError(t, err)
	commit()
	calls := 0
	a.SetAutomaticControl(func(_ context.Context, id string, generation uint64, mode string) (string, error) {
		calls++
		require.Equal(t, "ses-scheduled", id)
		require.EqualValues(t, 1, generation)
		require.Equal(t, "interrupt", mode)
		return "interrupted", nil
	})
	confirmed, err := a.CancelWithEvidence(t.Context())
	require.NoError(t, err)
	require.True(t, confirmed)
	require.Equal(t, 1, calls)
}

func TestOpenCodeWakeupHoldControlsAreSessionScoped(t *testing.T) {
	a := newScheduledOwnershipAdapter(t)
	state := streams.WakeupAvailable
	var calls []string
	a.SetAutomaticControl(func(_ context.Context, id string, generation uint64, mode string) (string, error) {
		require.Equal(t, "ses-scheduled", id)
		require.EqualValues(t, 1, generation)
		calls = append(calls, mode)
		if mode == streams.WakeupInspect {
			return state, nil
		}
		state = mode
		return mode, nil
	})
	binding, ok := a.OpenCodePluginScheduledBinding()
	require.True(t, ok)

	paused, err := a.ControlWakeups(t.Context(), binding, streams.BackgroundWorkActionRequest{
		Action: streams.SessionActionWakeups, Data: streams.WakeupPaused,
	})
	require.NoError(t, err)
	require.Equal(t, streams.WakeupPaused, paused)
	require.Equal(t, streams.WakeupPaused, state)

	enabled, err := a.ControlWakeups(t.Context(), binding, streams.BackgroundWorkActionRequest{
		Action: streams.SessionActionWakeups, Data: streams.WakeupEnabled,
	})
	require.NoError(t, err)
	require.Equal(t, streams.WakeupAvailable, enabled)
	require.Equal(t, streams.WakeupEnabled, state)
	require.Equal(t, []string{
		streams.WakeupInspect, streams.WakeupPaused, streams.WakeupInspect, streams.WakeupEnabled,
	}, calls)
}
