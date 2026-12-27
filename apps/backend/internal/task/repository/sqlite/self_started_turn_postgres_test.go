package sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/testutil"
)

// @covers AC-TASKS-STEP-AUTHORITY-001.3
func TestPostgresSelfStartedTurnContinuationStamp(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	seedTurnStepStampSession(t, repo, "task", "step-a", "session")
	assertSelfStartedTurnContinuation(t, repo)
}
