package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestKubernetesRefreshStaleCandidateCleanup stages two replacements for the
// same current session. Only the committed candidate may become the owner;
// aborting the loser must close just that candidate's staged resources.
func TestKubernetesRefreshStaleCandidateCleanup(t *testing.T) {
	f, forwards, a, _ := newKubernetesCachedProbeFixture(t)
	server, _, _ := newStalledKubernetesHealthServer(t)
	installKubernetesCachedClient(t, f, a, server.URL)

	refresh := func() *RemoteInstanceRefresh {
		ctx, cancel := context.WithTimeout(context.Background(), remoteStatusAttemptTimeout)
		defer cancel()
		candidate, err := f.runtime.RefreshRemoteInstance(
			ctx, kubernetesRefreshInstance(a, taskPodRequest(1).Metadata),
		)
		require.NoError(t, err)
		require.NotNil(t, candidate)
		return candidate
	}

	winner := refresh()
	t.Cleanup(winner.Abort)
	winnerForward := forwards.lastSession()
	loser := refresh()
	t.Cleanup(loser.Abort)
	loserForward := forwards.lastSession()
	require.NotSame(t, winnerForward, loserForward)

	require.NoError(t, winner.Commit(nil))
	published := false
	staleErr := loser.Commit(func() { published = true })
	require.ErrorContains(t, staleErr, "active session changed",
		"a superseded candidate must not overwrite the committed session")
	require.False(t, published)
	require.False(t, winnerForward.isClosed(), "winner resources stay live")
	loser.Abort()
	require.True(t, loserForward.isClosed(), "abort must close only the loser's staged forward")

	healthCtx, cancelHealth := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelHealth()
	require.NoError(t, winner.Instance.Client.Health(healthCtx))
	installed := f.runtime.currentKubernetesSession(a.InstanceID)
	require.NotNil(t, installed)
	require.Same(t, winner.Instance.Client, installed.client)
	require.Same(t, winnerForward, installed.forward)
}
