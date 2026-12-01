package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSSOInitiateLimiterOverflowDoesNotEvictExistingClients(t *testing.T) {
	s := newSSOInitiateLimiter()
	s.capacity = 1
	s.max = 2
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	require.True(t, s.allow("known", now))
	require.True(t, s.allow("unknown-a", now))
	require.True(t, s.allow("unknown-b", now))
	require.False(t, s.allow("unknown-c", now))
	require.True(t, s.allow("known", now))
	require.False(t, s.allow("known", now))
	require.True(t, s.allow("unknown-c", now.Add(s.window)))
}
