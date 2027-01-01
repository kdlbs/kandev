package github

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWorkspaceConnectionPairLockStripeCollisionsAndReverseOrder(t *testing.T) {
	svc := &Service{}
	first, collision, second := "workspace-a", "workspace-!", "workspace-b"
	require.Equal(t, svc.workspaceConnectionMutationIndex(first), svc.workspaceConnectionMutationIndex(collision))
	require.NotEqual(t, svc.workspaceConnectionMutationIndex(first), svc.workspaceConnectionMutationIndex(second))
	done := make(chan struct{})
	go func() {
		unlock := svc.lockWorkspaceConnectionPair(first, collision)
		unlock()
		var wg sync.WaitGroup
		for _, pair := range [][2]string{{first, second}, {second, collision}, {collision, first}} {
			wg.Go(func() {
				for range 100 {
					unlock := svc.lockWorkspaceConnectionPair(pair[0], pair[1])
					unlock()
				}
			})
		}
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("connection pair mutation gates deadlocked")
	}
}
