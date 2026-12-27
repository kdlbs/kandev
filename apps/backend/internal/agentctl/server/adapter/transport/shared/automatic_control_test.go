package shared

import (
	"context"
	"errors"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestWakeupControlOwnerAndResume(t *testing.T) {
	var c AutomaticControl
	state := "available"
	failed := true
	c.SetAutomaticControl(func(_ context.Context, id string, generation uint64, mode string) (string, error) {
		require.Equal(t, "root", id)
		require.EqualValues(t, 2, generation)
		if mode == "inspect" {
			return state, nil
		}
		if mode == "enabled" && failed {
			return "", errors.New("no acknowledgement")
		}
		state = mode
		return mode, nil
	})
	ctx := t.Context()
	b := opencodeplugin.ScheduledTurnBinding{NativeSessionID: "root", NativeGeneration: 2}
	act := func(token, mode string) (string, error) {
		return c.ControlWakeups(ctx, b, streams.BackgroundWorkActionRequest{RunID: token, Data: mode})
	}
	_, err := act("stop", "paused")
	require.Error(t, err)
	_, err = act("stop", "inspect")
	require.NoError(t, err)
	_, err = act("stale", "paused")
	require.Error(t, err)
	_, err = act("stop", "paused")
	require.NoError(t, err)
	require.Error(t, c.BeforeUserPrompt(ctx, b))
	require.Equal(t, "paused", state)
	stillPaused, err := act("stop", "inspect")
	require.NoError(t, err)
	require.Equal(t, "paused", stillPaused)
	failed = false
	require.NoError(t, c.BeforeUserPrompt(ctx, b))
	require.Equal(t, "enabled", state)
	state = "available"
	got, err := act("stop", "inspect")
	require.NoError(t, err)
	require.Equal(t, "none", got)
	_, err = act("stop", "paused")
	require.Error(t, err)
}
