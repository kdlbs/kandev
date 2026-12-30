package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

// TestPostgresEnvironmentSetupConflictsAndActivation covers the parts of the
// store that depend on the database: unique-index conflicts are recognized from
// the driver's error text, and activation locks the profile row.
// Skips unless KANDEV_TEST_POSTGRES_DSN is set.
func TestPostgresEnvironmentSetupConflictsAndActivation(t *testing.T) {
	db := openIsolatedPostgresMultiConn(t, testutil.PostgresDSNFromEnv(t), 2)
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	ctx := context.Background()
	const profileID = "profile-pg"
	seedEnvironmentSetupProfile(t, repo, profileID, []models.ProfileEnvVar{{Key: "KEEP", Value: "value"}})

	newRun := func() *models.EnvironmentSetupRun {
		return &models.EnvironmentSetupRun{ExecutorProfileID: profileID, WorkspaceID: "ws-1", Status: models.EnvironmentSetupRunActive}
	}
	if err := repo.CreateEnvironmentSetupRun(ctx, newRun()); err != nil {
		t.Fatalf("CreateEnvironmentSetupRun: %v", err)
	}
	if err := repo.CreateEnvironmentSetupRun(ctx, newRun()); !errors.Is(err, models.ErrEnvironmentSetupRunActive) {
		t.Fatalf("second active run error = %v, want run active", err)
	}

	newRevision := func() *models.EnvironmentSetupRevision {
		return &models.EnvironmentSetupRevision{
			ExecutorProfileID: profileID, Source: "manual",
			Status: models.EnvironmentSetupRevisionProposed, SharedScript: "echo shared",
		}
	}
	revision := newRevision()
	if err := repo.CreateEnvironmentSetupRevision(ctx, revision); err != nil {
		t.Fatalf("CreateEnvironmentSetupRevision: %v", err)
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, newRevision()); !errors.Is(err, models.ErrEnvironmentSetupRevisionChanged) {
		t.Fatalf("second open revision error = %v, want revision changed", err)
	}

	newCheck := func() *models.EnvironmentSetupCheck {
		return &models.EnvironmentSetupCheck{
			ExecutorProfileID: profileID, RevisionID: revision.ID,
			Kind: models.EnvironmentSetupCheckCandidate, Status: models.EnvironmentSetupCheckRunning,
		}
	}
	if err := repo.CreateEnvironmentSetupCheck(ctx, newCheck()); err != nil {
		t.Fatalf("CreateEnvironmentSetupCheck: %v", err)
	}
	if err := repo.CreateEnvironmentSetupCheck(ctx, newCheck()); !errors.Is(err, models.ErrEnvironmentSetupCheckRunning) {
		t.Fatalf("second running check error = %v, want check running", err)
	}

	bindings := []models.EnvironmentSetupSecretBinding{{Key: "NPM_TOKEN", SecretID: "secret-1"}}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, revision.ID, revision.Digest, "user-1", bindings); err != nil {
		t.Fatalf("SetEnvironmentSetupRevisionChecking: %v", err)
	}
	profile, active, err := repo.ActivateEnvironmentSetupRevision(ctx, profileID, revision.ID, bindings, nil)
	if err != nil {
		t.Fatalf("ActivateEnvironmentSetupRevision: %v", err)
	}
	if active.Status != models.EnvironmentSetupRevisionActive || len(profile.EnvVars) != 2 {
		t.Fatalf("activation = status %q with %d env vars, want active with 2", active.Status, len(profile.EnvVars))
	}
}
