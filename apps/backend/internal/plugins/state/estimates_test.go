package state

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestEstimateSQLite(t *testing.T) {
	conn := newUserStoreSQLite(t)
	testEstimates(t, db.NewPool(conn, conn))
}

func TestEstimatePostgres(t *testing.T) {
	conn := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	testEstimates(t, db.NewPool(conn, conn))
}

func testEstimates(t *testing.T, p *db.Pool) {
	ctx := context.Background()
	s, err := NewUserStore(p)
	require.NoError(t, err)
	n := int64(10000)
	e := Estimate{ID: "a", Model: "voice", NanoUSD: &n, Task: "t", Session: "s"}
	for _, u := range []string{"me", "me", "you"} {
		require.NoError(t, s.RecordEstimate(ctx, "v", u, e))
	}
	s, err = NewUserStore(p)
	require.NoError(t, err)
	require.NoError(t, s.RecordEstimate(ctx, "v", "me", Estimate{ID: "b", Model: "custom"}))
	require.ErrorIs(t, s.AttachEstimate(ctx, "v", "me", "missing", "t"), ErrEstimateMissing)
	for range 2 {
		require.NoError(t, s.AttachEstimate(ctx, "v", "me", "b", "t"))
	}
	require.ErrorIs(t, s.AttachEstimate(ctx, "v", "me", "b", "other"), ErrConflict)
	require.ErrorIs(t, s.AttachEstimate(ctx, "v", "me", "a", "t"), ErrConflict)
	_, err = s.EstimateTotals(ctx, "me", "", "", "s", "")
	require.Error(t, err)
	rows, err := s.EstimateTotals(ctx, "me", "", "t", "s", "")
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, 1, rows[0].TaskOnly)
	require.Equal(t, int64(1), rows[0].Unpriced)
	require.Equal(t, n, rows[1].NanoUSD)
	rows, err = s.EstimateTotals(ctx, "me", "", "t", "other", "")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.NoError(t, s.ClearEstimates(ctx, "v", "me"))
	rows, err = s.EstimateTotals(ctx, "me", "v", "", "", "")
	require.NoError(t, err)
	require.Empty(t, rows)
	rows, err = s.EstimateTotals(ctx, "you", "v", "", "", "")
	require.NoError(t, err)
	require.Len(t, rows, 1)
}
