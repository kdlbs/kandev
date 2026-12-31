package client

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/journal"
)

func TestReplayEventTimeUsesAgeAtThePeer(t *testing.T) {
	local := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	peer := local.Add(-time.Hour) // the peer clock is one hour slow
	events := []journal.Event{{CreatedAt: peer.Add(-5 * time.Minute)}}

	setLocalCreatedAt(events, peer, local)
	require.Equal(t, local.Add(-5*time.Minute), events[0].LocalCreatedAt)

	older := []journal.Event{{CreatedAt: peer}}
	setLocalCreatedAt(older, time.Time{}, local)
	require.True(t, older[0].LocalCreatedAt.IsZero(), "a peer without server time keeps CreatedAt")
}
