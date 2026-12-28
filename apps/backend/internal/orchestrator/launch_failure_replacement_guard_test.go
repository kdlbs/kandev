package orchestrator

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"
)

func TestLaunchFailureReusesReplacementSessionGuard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := &Service{}
		guard, release := svc.acquireCancelInFlightGuard("session")
		defer release()
		guard.Lock()
		ctx := withExecutionReplacementStopOwnerGuardHeldForSession(context.Background(), "session")
		done := make(chan bool, 1)
		go func() {
			_, unlock, owns := svc.lockLaunchFailureTransition(ctx, "session", true)
			unlock()
			done <- owns
		}()
		synctest.Wait()
		select {
		case owns := <-done:
			require.False(t, owns)
			require.False(t, guard.TryLock(), "settlement must retain the caller's guard")
			guard.Unlock()
		default:
			guard.Unlock()
			<-done
			t.Fatal("launch failure reacquired its replacement owner's session guard")
		}
	})
}

func TestLaunchFailureDoesNotBorrowAnotherSessionGuard(t *testing.T) {
	svc := &Service{}
	ctx := withExecutionReplacementStopOwnerGuardHeldForSession(context.Background(), "other-session")
	_, unlock, owns := svc.lockLaunchFailureTransition(ctx, "session", true)
	defer unlock()
	require.True(t, owns)
	guard, release := svc.acquireCancelInFlightGuard("session")
	defer release()
	require.False(t, guard.TryLock(), "settlement must serialize with the target session")
}
