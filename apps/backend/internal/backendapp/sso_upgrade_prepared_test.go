package backendapp

import (
	"testing"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/orgunit"
	"github.com/stretchr/testify/require"
)

// These disposable prior snapshots exercise both expansion boundaries without
// exposing maintenance commands to the pinned control binaries.
func prepareUpgradeFixture(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	ctx := t.Context()
	before := target.snapshot(t)
	auth, grants := 3, 2
	ordinary := ssoUpgradeSelectedOrder() == "02" || ssoUpgradeSelectedOrder() == "03"
	if ordinary {
		auth, grants = 1, 1
	}
	for _, commit := range []bool{false, true} {
		tx, err := target.rawDB(t).BeginTxx(ctx, nil)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback() }()
		require.NoError(t, authstore.PrepareSSOSchemaInTransaction(ctx, tx, auth))
		require.NoError(t, orgunit.PrepareUnitGrantSchemaInTransaction(ctx, tx, grants))
		if commit {
			require.NoError(t, tx.Commit())
			return
		}
		require.NoError(t, tx.Rollback())
		after := target.snapshot(t)
		require.Equal(t, ssoTableDigests(before), ssoTableDigests(after))
		require.Equal(t, before.Files, after.Files)
		if ordinary {
			return
		}
	}
}
