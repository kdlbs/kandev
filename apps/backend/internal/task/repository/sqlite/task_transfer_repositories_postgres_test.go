package sqlite

// PostgreSQL proof for the repository remap, its reservation, and the durable
// retry rule. It skips unless KANDEV_TEST_POSTGRES_DSN is set.

import (
	"testing"

	"github.com/kandev/kandev/internal/testutil"
)

func newPostgresRepositoryTransferRepo(t *testing.T) *Repository {
	t.Helper()
	db := openIsolatedPostgresMultiConn(t, testutil.PostgresDSNFromEnv(t), 2)
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	return repo
}

func TestPostgresTransferTaskRepositoryBindings(t *testing.T) {
	runRepositoryTransferBindingsScenario(t, newPostgresRepositoryTransferRepo(t))
}

func TestPostgresTransferTaskRepositoryProofInvalidatedUnderReservationStaysRetryable(t *testing.T) {
	runRepositoryProofInvalidatedScenario(t, newPostgresRepositoryTransferRepo(t))
}

func TestPostgresTransferTaskRepositoryRemoteContributionIsUnsupported(t *testing.T) {
	runRepositoryRemoteContributionScenario(t, newPostgresRepositoryTransferRepo)
}

func TestPostgresTransferTaskRepositoryOneSidedProviderIDStaysRetryable(t *testing.T) {
	runRepositoryOneSidedProviderIDScenario(t, newPostgresRepositoryTransferRepo(t))
}
