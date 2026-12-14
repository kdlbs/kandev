package sqlite

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestDismissLastAgentErrorPostgresBehavior(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	testAgentErrorDismissalBehavior(t, repo)
}
