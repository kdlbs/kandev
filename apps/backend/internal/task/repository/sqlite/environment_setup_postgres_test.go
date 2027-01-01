package sqlite

import (
	"context"
	"errors"
	"fmt"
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
	_, err := db.Exec(`
		CREATE TABLE executor_environment_setup_revisions (
			id TEXT PRIMARY KEY, executor_profile_id TEXT NOT NULL, run_id TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL DEFAULT 'manual', status TEXT NOT NULL, shared_script TEXT NOT NULL DEFAULT '',
			repositories TEXT NOT NULL DEFAULT '[]', required_secrets TEXT NOT NULL DEFAULT '[]',
			secret_bindings TEXT NOT NULL DEFAULT '[]', summary TEXT NOT NULL DEFAULT '', digest TEXT NOT NULL DEFAULT '',
			approved_by TEXT NOT NULL DEFAULT '', approved_at TIMESTAMP, created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL
		)
	`)
	if err != nil {
		t.Fatalf("create previous environment setup schema: %v", err)
	}
	_, err = db.Exec(`
		INSERT INTO executor_environment_setup_revisions
			(id, executor_profile_id, status, shared_script, created_at, updated_at)
		VALUES ('previous-schema-revision', 'previous-schema-profile', 'proposed', 'echo old', NOW(), NOW())
	`)
	if err != nil {
		t.Fatalf("insert previous environment setup row: %v", err)
	}
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	if err := repo.initEnvironmentSetupSchema(); err != nil {
		t.Fatalf("replay environment setup migrations: %v", err)
	}
	previous, err := repo.GetEnvironmentSetupRevision(context.Background(), "previous-schema-revision")
	if err != nil || previous.SharedScript != "echo old" || previous.SourceTaskID != "" ||
		previous.SourceSessionID != "" || previous.PrepareScript != nil || previous.BasePrepareScript != nil {
		t.Fatalf("previous-schema revision = %+v, %v", previous, err)
	}
	assertPostgresEnvironmentSetupReservationsAreExclusive(t, repo)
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

	base, proposed := "", "approved prepare"
	prepareRevision := &models.EnvironmentSetupRevision{
		ExecutorProfileID: profileID, Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		PrepareScript: &proposed, BasePrepareScript: &base,
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, prepareRevision); err != nil {
		t.Fatalf("Create prepare script revision: %v", err)
	}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, prepareRevision.ID, prepareRevision.Digest, "user-1", nil); err != nil {
		t.Fatalf("Set prepare script revision checking: %v", err)
	}
	profile, active, err = repo.ActivateEnvironmentSetupRevision(ctx, profileID, prepareRevision.ID, nil, nil)
	if err != nil || profile.PrepareScript != proposed || active.Status != models.EnvironmentSetupRevisionActive {
		t.Fatalf("prepare script activation = %+v, %+v, %v", profile, active, err)
	}

	staleBase, staleProposal := proposed, "stale proposal"
	stale := &models.EnvironmentSetupRevision{
		ExecutorProfileID: profileID, Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		PrepareScript: &staleProposal, BasePrepareScript: &staleBase,
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, stale); err != nil {
		t.Fatalf("Create stale prepare script revision: %v", err)
	}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, stale.ID, stale.Digest, "user-1", nil); err != nil {
		t.Fatalf("Set stale prepare script revision checking: %v", err)
	}
	profile, err = repo.GetExecutorProfile(ctx, profileID)
	if err != nil {
		t.Fatal(err)
	}
	profile.PrepareScript = "concurrent edit"
	if err := repo.UpdateExecutorProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.ActivateEnvironmentSetupRevision(ctx, profileID, stale.ID, nil, nil); !errors.Is(err, models.ErrEnvironmentSetupPrepareScriptChanged) {
		t.Fatalf("stale prepare script activation error = %v", err)
	}
	profile, err = repo.GetExecutorProfile(ctx, profileID)
	if err != nil || profile.PrepareScript != "concurrent edit" {
		t.Fatalf("concurrent prepare edit = %+v, %v", profile, err)
	}
	if err := repo.UpdateEnvironmentSetupRevisionStatus(ctx, stale.ID,
		[]models.EnvironmentSetupRevisionStatus{models.EnvironmentSetupRevisionChecking}, models.EnvironmentSetupRevisionDiscarded); err != nil {
		t.Fatal(err)
	}

	rollbackBase, rollbackProposed := profile.PrepareScript, "rollback proposal"
	rollbackRevision := &models.EnvironmentSetupRevision{
		ExecutorProfileID: profileID, Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		PrepareScript: &rollbackProposed, BasePrepareScript: &rollbackBase,
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, rollbackRevision); err != nil {
		t.Fatalf("Create rollback prepare script revision: %v", err)
	}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, rollbackRevision.ID, rollbackRevision.Digest, "user-1", nil); err != nil {
		t.Fatalf("Set rollback prepare script revision checking: %v", err)
	}
	_, err = repo.db.Exec(`
		CREATE FUNCTION fail_env_setup_activation() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'forced environment setup activation failure'; END;
		$$
	`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = repo.db.Exec(`CREATE TRIGGER fail_env_setup_activation BEFORE UPDATE OF status ON executor_environment_setup_revisions
		FOR EACH ROW WHEN (NEW.status = 'active') EXECUTE FUNCTION fail_env_setup_activation();
	`)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.ActivateEnvironmentSetupRevision(ctx, profileID, rollbackRevision.ID, nil, nil); err == nil {
		t.Fatal("activation succeeded despite the revision update failure")
	}
	profile, err = repo.GetExecutorProfile(ctx, profileID)
	if err != nil || profile.PrepareScript != rollbackBase {
		t.Fatalf("profile after failed activation = %+v, %v", profile, err)
	}
	stored, err := repo.GetEnvironmentSetupRevision(ctx, rollbackRevision.ID)
	if err != nil || stored.Status != models.EnvironmentSetupRevisionChecking {
		t.Fatalf("revision after failed activation = %+v, %v", stored, err)
	}
}

func assertPostgresEnvironmentSetupReservationsAreExclusive(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "run-proposal-race-profile", nil)
	start := make(chan struct{})
	runResult := make(chan error, 1)
	proposalResult := make(chan error, 1)
	go func() {
		<-start
		runResult <- repo.CreateEnvironmentSetupRun(ctx, &models.EnvironmentSetupRun{
			ExecutorProfileID: "run-proposal-race-profile", Status: models.EnvironmentSetupRunStarting,
		})
	}()
	go func() {
		<-start
		proposalResult <- repo.CreateEnvironmentSetupProposal(ctx, &models.EnvironmentSetupRevision{
			ExecutorProfileID: "run-proposal-race-profile", Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
			SourceTaskID: "task-1", SourceSessionID: "session-1",
		}, "")
	}()
	close(start)
	if err := <-runResult; err != nil {
		t.Fatalf("run with an ordinary proposal race error = %v, want success", err)
	}
	if err := <-proposalResult; err != nil && !errors.Is(err, models.ErrEnvironmentSetupRunActive) {
		t.Fatalf("proposal during run race error = %v, want success or run active", err)
	}

	seedEnvironmentSetupProfile(t, repo, "run-with-open-proposal-profile", nil)
	oldProposal := &models.EnvironmentSetupRevision{
		ExecutorProfileID: "run-with-open-proposal-profile", Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		SourceTaskID: "ordinary-task", SourceSessionID: "ordinary-session",
	}
	if err := repo.CreateEnvironmentSetupProposal(ctx, oldProposal, ""); err != nil {
		t.Fatalf("create open proposal before run: %v", err)
	}
	activeRun := &models.EnvironmentSetupRun{
		ExecutorProfileID: "run-with-open-proposal-profile", Status: models.EnvironmentSetupRunStarting,
	}
	if err := repo.CreateEnvironmentSetupRun(ctx, activeRun); err != nil {
		t.Fatalf("run did not start with an open proposal: %v", err)
	}
	if err := repo.CreateEnvironmentSetupProposal(ctx, &models.EnvironmentSetupRevision{
		ExecutorProfileID: activeRun.ExecutorProfileID, Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		SourceTaskID: "later-task", SourceSessionID: "later-session",
	}, ""); !errors.Is(err, models.ErrEnvironmentSetupRunActive) {
		t.Fatalf("ordinary proposal after run start = %v, want run active", err)
	}
	activeProposal := &models.EnvironmentSetupRevision{
		ExecutorProfileID: activeRun.ExecutorProfileID, RunID: activeRun.ID,
		Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		SourceTaskID: "setup-task", SourceSessionID: "setup-session",
	}
	if err := repo.CreateEnvironmentSetupProposal(ctx, activeProposal, ""); err != nil {
		t.Fatalf("active run proposal error = %v, want success", err)
	}
	storedProposal, err := repo.GetEnvironmentSetupRevision(ctx, oldProposal.ID)
	if err != nil || storedProposal.Status != models.EnvironmentSetupRevisionDiscarded {
		t.Fatalf("old proposal after active run proposal = %+v, %v", storedProposal, err)
	}

	seedEnvironmentSetupProfile(t, repo, "proposal-race-profile", nil)
	start = make(chan struct{})
	results := make(chan error, 2)
	for index := 1; index <= 2; index++ {
		index := index
		go func() {
			<-start
			results <- repo.CreateEnvironmentSetupProposal(ctx, &models.EnvironmentSetupRevision{
				ExecutorProfileID: "proposal-race-profile", Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
				SourceTaskID: fmt.Sprintf("task-%d", index), SourceSessionID: fmt.Sprintf("session-%d", index),
			}, "")
		}()
	}
	close(start)
	first, second := <-results, <-results
	assertOneEnvironmentSetupReservationWon(t, first, second)

	seedEnvironmentSetupProfile(t, repo, "active-revision-fence-profile", nil)
	active := &models.EnvironmentSetupRevision{
		ExecutorProfileID: "active-revision-fence-profile", Source: "manual",
		Status: models.EnvironmentSetupRevisionProposed, SharedScript: "echo activated B",
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, active); err != nil {
		t.Fatalf("create active revision fence fixture: %v", err)
	}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, active.ID, active.Digest, "", nil); err != nil {
		t.Fatalf("check active revision fence fixture: %v", err)
	}
	if _, _, err := repo.ActivateEnvironmentSetupRevision(ctx, active.ExecutorProfileID, active.ID, nil, nil); err != nil {
		t.Fatalf("activate active revision fence fixture: %v", err)
	}
	stale := taskEnvironmentSetupProposal("stale-task", "stale-session", "echo merged old setup")
	stale.ExecutorProfileID = active.ExecutorProfileID
	if err := repo.CreateEnvironmentSetupProposal(ctx, stale, "before-B"); !errors.Is(err, models.ErrEnvironmentSetupActiveRevisionChanged) {
		t.Fatalf("stale active revision proposal error = %v, want active revision changed", err)
	}
	open, err := repo.GetOpenEnvironmentSetupRevision(ctx, active.ExecutorProfileID)
	if err != nil || open != nil {
		t.Fatalf("open proposal after stale revision mismatch = %+v, %v; want none", open, err)
	}
}

func assertOneEnvironmentSetupReservationWon(t *testing.T, first, second error) {
	t.Helper()
	if first == nil && errors.Is(second, models.ErrEnvironmentSetupProposalOpen) ||
		second == nil && errors.Is(first, models.ErrEnvironmentSetupProposalOpen) ||
		first == nil && errors.Is(second, models.ErrEnvironmentSetupRunActive) ||
		second == nil && errors.Is(first, models.ErrEnvironmentSetupRunActive) {
		return
	}
	t.Fatalf("reservation race errors = %v / %v; want one winner and one conflict", first, second)
}
