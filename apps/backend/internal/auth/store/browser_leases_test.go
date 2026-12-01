package store

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/testutil"
)

func TestBrowserLeaseConfirmationSQLite(t *testing.T) {
	checkBrowserLeaseConfirmation(t, newTestStore(t))
}

func TestBrowserLeaseConfirmationPostgres(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	s, err := New(database, database)
	require.NoError(t, err)
	checkBrowserLeaseConfirmation(t, s)
}

func checkBrowserLeaseConfirmation(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	const id = "browser-a"
	first, err := s.IssueBrowserLease(ctx, id, now)
	require.NoError(t, err)
	_, err = s.BrowserOwner(ctx, id, now)
	require.ErrorIs(t, err, ErrBrowserLeaseRequired)
	_, err = s.ConfirmBrowserLease(ctx, "browser-b", first, now)
	require.ErrorIs(t, err, ErrBrowserLeaseRequired)
	confirmed, err := s.ConfirmBrowserLease(ctx, id, first, now)
	require.NoError(t, err)
	require.True(t, confirmed.LeaseUntil.After(now))

	now = now.Add(time.Hour)
	second, err := s.IssueBrowserLease(ctx, id, now)
	require.NoError(t, err)
	require.NotEqual(t, first, second)
	for _, presented := range []string{first, "unknown"} {
		stable, err := s.ConfirmBrowserLease(ctx, id, presented, now)
		require.NoError(t, err)
		require.Equal(t, confirmed, stable, "not the new issued lease")
	}
	reopened, err := New(s.db, s.ro)
	require.NoError(t, err)
	advanced, err := reopened.ConfirmBrowserLease(ctx, id, second, now)
	require.NoError(t, err)
	require.True(t, advanced.LeaseUntil.After(confirmed.LeaseUntil))
	require.Equal(t, confirmed.Revision, advanced.Revision)
	stable, err := reopened.ConfirmBrowserLease(ctx, id, first, now.Add(browserLeaseConfirmationTTL))
	require.NoError(t, err)
	require.Equal(t, advanced, stable, "pruned old leases cannot erase stable ownership")
}
