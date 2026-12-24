package sqlite

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/testutil"
)

func TestPostgresReserveRemoteRecoveryGeneration(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	for _, step := range []struct{ floor, want uint64 }{
		{floor: 2000, want: 2000},
		{floor: 1000, want: 2001},
		{floor: 3000, want: 3000},
	} {
		got, err := repo.ReserveRemoteRecoveryGeneration(context.Background(), step.floor)
		if err != nil {
			t.Fatalf("reserve with floor %d: %v", step.floor, err)
		}
		if got != step.want {
			t.Fatalf("reserve with floor %d = %d, want %d", step.floor, got, step.want)
		}
	}
}
