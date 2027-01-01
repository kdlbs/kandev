package lifecycle

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSpritesForegroundWakeLateJoinGetsTerminalResult(t *testing.T) {
	fixture := newForegroundWakeFixture(t, "sprites_1", "session-wake-late-join")
	row := fixture.rows[0]
	var wakeCalls atomic.Int32
	fixture.backend.probes[row.SessionID] = foregroundRecoveryProbe{
		State: foregroundRecoveryCold,
		Wake: func(context.Context) error {
			wakeCalls.Add(1)
			return errors.New("provider temporarily unavailable")
		},
	}

	progressBlocked := make(chan struct{})
	releaseProgress := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(releaseProgress) })
	var blockOnce sync.Once
	fixture.mgr.SetRemoteRecoveryProgressListener(func(sessionID string) {
		progress := fixture.mgr.RemoteRecoveryProgress(sessionID, row.AgentExecutionID)
		if progress != nil && progress.Reason != "" {
			blockOnce.Do(func() {
				close(progressBlocked)
				<-releaseProgress
			})
		}
	})
	type result struct {
		value RemoteRecoveryForegroundResult
		err   error
	}
	done := make(chan result, 2)
	request := func() {
		value, err := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), row.SessionID)
		done <- result{value: value, err: err}
	}
	go request()
	select {
	case <-progressBlocked:
	case <-time.After(time.Second):
		t.Fatal("wake failure did not reach its progress notification")
	}

	go request()
	require.Eventually(t, func() bool {
		fixture.mgr.remoteWakeMu.Lock()
		defer fixture.mgr.remoteWakeMu.Unlock()
		for _, op := range fixture.mgr.remoteWakes {
			if len(op.waiters) == 2 {
				return true
			}
		}
		return false
	}, time.Second, time.Millisecond, "late caller must join the active wake")

	releaseOnce.Do(func() { close(releaseProgress) })
	for index := 0; index < 2; index++ {
		select {
		case outcome := <-done:
			require.NoError(t, outcome.err)
			require.True(t, outcome.value.Checked)
			require.Equal(t, RemoteRecoveryReasonControllerUnavailable, outcome.value.Reason)
		case <-time.After(time.Second):
			t.Fatal("joined caller did not receive the completed wake result")
		}
	}
	require.EqualValues(t, 1, wakeCalls.Load(), "overlapping requests must share one wake")
	progress := fixture.mgr.RemoteRecoveryProgress(row.SessionID, row.AgentExecutionID)
	require.NotNil(t, progress)
	require.Equal(t, RemoteRecoveryStageChecking, progress.Stage)
	require.Equal(t, RemoteRecoveryReasonControllerUnavailable, progress.Reason)
}

func TestSpritesForegroundWakeLateJoinAlreadyAttached(t *testing.T) {
	for _, exact := range []bool{true, false} {
		fixture := newForegroundWakeFixture(t, "sprites_1", "late-attached")
		row := fixture.rows[0]
		mgr := fixture.mgr
		waiter := &remoteWakeWaiter{sessionID: row.SessionID, executionID: row.AgentExecutionID}
		ctx, cancel := context.WithCancel(context.Background())
		op := &remoteWakeOperation{
			key: "wake", ctx: ctx, cancel: cancel, done: make(chan struct{}),
			waiters: map[*remoteWakeWaiter]struct{}{waiter: {}},
			results: make(map[*remoteWakeWaiter]RemoteRecoveryForegroundResult),
		}
		mgr.remoteRecoveryMu.Lock()
		delete(mgr.remoteRecoveryPending, row.SessionID)
		mgr.remoteRecoveryMu.Unlock()
		id := row.AgentExecutionID
		if !exact {
			id += "replacement"
		}
		require.NoError(t, mgr.executionStore.Add(&AgentExecution{ID: id, SessionID: row.SessionID, TaskID: row.TaskID}))
		mgr.finishRemoteWakeResults(op, nil)
		result := op.results[waiter]
		require.True(t, result.Checked)
		require.Equal(t, exact, result.Attached)
		if !exact {
			require.Equal(t, RemoteRecoveryReasonOwnerMismatch, result.Reason)
		}
	}
}
