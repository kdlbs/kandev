package sqlite

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

// TestListSessionTurnTimingsPostgres runs the same fixture and assertions as
// TestListSessionTurnTimings against PostgreSQL. It skips unless
// KANDEV_TEST_POSTGRES_DSN is set.
func TestListSessionTurnTimingsPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	seedSessionTurnTimingFixture(t, repo)
	assertSessionTurnTimingQueries(t, repo)
}
