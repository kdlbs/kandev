package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
)

func TestEnvironmentSetupSchemaMigrationsFreshAndUpgradeAreReplayable(t *testing.T) {
	t.Run("fresh", func(t *testing.T) {
		repo := newRepoForEntityTests(t)
		if err := repo.initEnvironmentSetupSchema(); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.GetEnvironmentSetupRevision(context.Background(), "missing"); !errors.Is(err, models.ErrEnvironmentSetupRevisionNotFound) {
			t.Fatalf("missing revision lookup = %v", err)
		}
		assertEnvironmentSetupRevisionColumnsReadable(t, repo.db)
	})

	t.Run("upgrade", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "environment-setup-old.db")
		dbConn, err := db.OpenSQLite(path)
		if err != nil {
			t.Fatal(err)
		}
		database := sqlx.NewDb(dbConn, "sqlite3")
		t.Cleanup(func() { _ = database.Close() })
		_, err = database.Exec(`
			CREATE TABLE executor_environment_setup_revisions (
				id TEXT PRIMARY KEY, executor_profile_id TEXT NOT NULL, run_id TEXT NOT NULL DEFAULT '',
				source TEXT NOT NULL DEFAULT 'manual', status TEXT NOT NULL, shared_script TEXT NOT NULL DEFAULT '',
				repositories TEXT NOT NULL DEFAULT '[]', required_secrets TEXT NOT NULL DEFAULT '[]',
				secret_bindings TEXT NOT NULL DEFAULT '[]', summary TEXT NOT NULL DEFAULT '', digest TEXT NOT NULL DEFAULT '',
				approved_by TEXT NOT NULL DEFAULT '', approved_at TIMESTAMP, created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL
			);
			INSERT INTO executor_environment_setup_revisions
				(id, executor_profile_id, status, shared_script, created_at, updated_at)
			VALUES ('old-revision', 'old-profile', 'proposed', 'echo old', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
		`)
		if err != nil {
			t.Fatal(err)
		}
		repo := NewWithInitializedDB(database, database, nil)
		if err := repo.initEnvironmentSetupSchema(); err != nil {
			t.Fatal(err)
		}
		if err := repo.initEnvironmentSetupSchema(); err != nil {
			t.Fatal(err)
		}
		assertEnvironmentSetupRevisionColumnsReadable(t, repo.db)
		revision, err := repo.GetEnvironmentSetupRevision(context.Background(), "old-revision")
		if err != nil || revision.SharedScript != "echo old" || revision.SourceTaskID != "" ||
			revision.SourceSessionID != "" || revision.PrepareScript != nil || revision.BasePrepareScript != nil {
			t.Fatalf("upgraded revision = %+v, %v", revision, err)
		}
	})
}

func assertEnvironmentSetupRevisionColumnsReadable(t *testing.T, database *sqlx.DB) {
	t.Helper()
	var sourceTaskID, sourceSessionID string
	var prepareScript, basePrepareScript sql.NullString
	if err := database.QueryRow(`SELECT source_task_id, source_session_id, prepare_script, base_prepare_script FROM executor_environment_setup_revisions LIMIT 1`).Scan(&sourceTaskID, &sourceSessionID, &prepareScript, &basePrepareScript); err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("new prepare script columns are unavailable: %v", err)
	}
}

func TestEnvironmentSetupTaskProposalIsOwnedAndReplacesOnlyItsOwner(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "task-proposal-profile", nil)

	first := taskEnvironmentSetupProposal("task-1", "session-1", "echo first")
	if err := repo.CreateEnvironmentSetupProposal(ctx, first, ""); err != nil {
		t.Fatal(err)
	}
	second := taskEnvironmentSetupProposal("task-1", "session-1", "echo second")
	if err := repo.CreateEnvironmentSetupProposal(ctx, second, ""); err != nil {
		t.Fatalf("same owner replacement: %v", err)
	}
	loadedFirst, err := repo.GetEnvironmentSetupRevision(ctx, first.ID)
	if err != nil || loadedFirst.Status != models.EnvironmentSetupRevisionDiscarded {
		t.Fatalf("previous proposal = %+v, %v; want discarded", loadedFirst, err)
	}
	loadedSecond, err := repo.GetEnvironmentSetupRevision(ctx, second.ID)
	if err != nil || loadedSecond.SourceTaskID != "task-1" || loadedSecond.SourceSessionID != "session-1" {
		t.Fatalf("proposal owner = %+v, %v", loadedSecond, err)
	}

	other := taskEnvironmentSetupProposal("task-2", "session-2", "echo other")
	if err := repo.CreateEnvironmentSetupProposal(ctx, other, ""); !errors.Is(err, models.ErrEnvironmentSetupProposalOpen) {
		t.Fatalf("other owner error = %v; want proposal open", err)
	}
	unchanged, err := repo.GetEnvironmentSetupRevision(ctx, second.ID)
	if err != nil || unchanged.Status != models.EnvironmentSetupRevisionProposed {
		t.Fatalf("existing proposal = %+v, %v; want unchanged", unchanged, err)
	}
}

func TestEnvironmentSetupProposalRejectsChangedActiveRevisionWithoutWriting(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "active-revision-fence-profile", nil)
	active := &models.EnvironmentSetupRevision{
		ExecutorProfileID: "active-revision-fence-profile", Source: "manual",
		Status: models.EnvironmentSetupRevisionProposed, SharedScript: "echo B",
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, active); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, active.ID, active.Digest, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.ActivateEnvironmentSetupRevision(ctx, active.ExecutorProfileID, active.ID, nil, nil); err != nil {
		t.Fatal(err)
	}

	stale := taskEnvironmentSetupProposal("task-1", "session-1", "echo stale merge")
	stale.ExecutorProfileID = active.ExecutorProfileID
	if err := repo.CreateEnvironmentSetupProposal(ctx, stale, "active-A"); !errors.Is(err, models.ErrEnvironmentSetupActiveRevisionChanged) {
		t.Fatalf("stale active revision error = %v, want active revision changed", err)
	}
	open, err := repo.GetOpenEnvironmentSetupRevision(ctx, active.ExecutorProfileID)
	if err != nil || open != nil {
		t.Fatalf("open proposal after stale insert = %+v, %v; want none", open, err)
	}
	stored, err := repo.GetEnvironmentSetupRevision(ctx, stale.ID)
	if !errors.Is(err, models.ErrEnvironmentSetupRevisionNotFound) || stored != nil {
		t.Fatalf("stale proposal row = %+v, %v; want no row", stored, err)
	}
}

func TestEnvironmentSetupTaskProposalRefusesActiveRunAndCheck(t *testing.T) {
	for _, kind := range []string{"run", "check"} {
		t.Run(kind, func(t *testing.T) {
			repo := newRepoForEntityTests(t)
			ctx := context.Background()
			seedEnvironmentSetupProfile(t, repo, "task-proposal-profile", nil)
			if kind == "run" {
				if err := repo.CreateEnvironmentSetupRun(ctx, &models.EnvironmentSetupRun{
					ExecutorProfileID: "task-proposal-profile", Status: models.EnvironmentSetupRunActive,
				}); err != nil {
					t.Fatal(err)
				}
			} else if err := repo.CreateEnvironmentSetupCheck(ctx, &models.EnvironmentSetupCheck{
				ExecutorProfileID: "task-proposal-profile", Status: models.EnvironmentSetupCheckRunning,
			}); err != nil {
				t.Fatal(err)
			}
			if err := repo.CreateEnvironmentSetupProposal(ctx, taskEnvironmentSetupProposal("task-1", "session-1", "echo proposal"), ""); kind == "run" {
				if !errors.Is(err, models.ErrEnvironmentSetupRunActive) {
					t.Fatalf("proposal error = %v; want run active", err)
				}
			} else if !errors.Is(err, models.ErrEnvironmentSetupCheckRunning) {
				t.Fatalf("proposal error = %v; want check running", err)
			}
		})
	}
}

func TestEnvironmentSetupRunStartsWhileProposalIsOpen(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "task-proposal-profile", nil)
	proposal := taskEnvironmentSetupProposal("task-1", "session-1", "echo proposal")
	if err := repo.CreateEnvironmentSetupProposal(ctx, proposal, ""); err != nil {
		t.Fatal(err)
	}
	run := &models.EnvironmentSetupRun{
		ExecutorProfileID: "task-proposal-profile", Status: models.EnvironmentSetupRunStarting,
	}
	if err := repo.CreateEnvironmentSetupRun(ctx, run); err != nil {
		t.Fatalf("run creation error = %v; want run to start", err)
	}
	stored, err := repo.GetEnvironmentSetupRevision(ctx, proposal.ID)
	if err != nil || stored.Status != models.EnvironmentSetupRevisionProposed {
		t.Fatalf("proposal after refused run = %+v, %v", stored, err)
	}
	if err := repo.CreateEnvironmentSetupProposal(ctx, taskEnvironmentSetupProposal("later-task", "later-session", "echo blocked"), ""); !errors.Is(err, models.ErrEnvironmentSetupRunActive) {
		t.Fatalf("ordinary proposal during active run error = %v, want run active", err)
	}
	if err := repo.CreateEnvironmentSetupProposal(ctx, &models.EnvironmentSetupRevision{
		ExecutorProfileID: run.ExecutorProfileID, RunID: run.ID,
		SourceTaskID: "setup-task", SourceSessionID: "setup-session", Status: models.EnvironmentSetupRevisionProposed,
	}, ""); err != nil {
		t.Fatalf("active run proposal did not replace open proposal: %v", err)
	}
	stored, err = repo.GetEnvironmentSetupRevision(ctx, proposal.ID)
	if err != nil || stored.Status != models.EnvironmentSetupRevisionDiscarded {
		t.Fatalf("old proposal after active run proposal = %+v, %v", stored, err)
	}
}

func TestSetEnvironmentSetupRevisionCheckingRejectsStalePrepareScript(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "stale-prepare-profile", nil)
	profile, err := repo.GetExecutorProfile(ctx, "stale-prepare-profile")
	if err != nil {
		t.Fatal(err)
	}
	profile.PrepareScript = "current prepare"
	if err := repo.UpdateExecutorProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	base, proposed := "old prepare", "proposed prepare"
	revision := &models.EnvironmentSetupRevision{
		ExecutorProfileID: profile.ID, Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		PrepareScript: &proposed, BasePrepareScript: &base,
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, revision); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, revision.ID, revision.Digest, "user-1", nil); !errors.Is(err, models.ErrEnvironmentSetupPrepareScriptChanged) {
		t.Fatalf("stale approval error = %v, want prepare_script_changed", err)
	}
	stored, err := repo.GetEnvironmentSetupRevision(ctx, revision.ID)
	if err != nil || stored.Status != models.EnvironmentSetupRevisionFailed {
		t.Fatalf("stale revision status = %+v, %v; want failed", stored, err)
	}
}

func taskEnvironmentSetupProposal(taskID, sessionID, script string) *models.EnvironmentSetupRevision {
	return &models.EnvironmentSetupRevision{
		ExecutorProfileID: "task-proposal-profile",
		Source:            "agent",
		Status:            models.EnvironmentSetupRevisionProposed,
		SourceTaskID:      taskID,
		SourceSessionID:   sessionID,
		SharedScript:      script,
	}
}

func TestEnvironmentSetupPrepareScriptActivationChecksBaseAndUpdatesProfile(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "prepare-script-profile", nil)
	profile, err := repo.GetExecutorProfile(ctx, "prepare-script-profile")
	if err != nil {
		t.Fatal(err)
	}
	profile.PrepareScript = "old prepare"
	if err := repo.UpdateExecutorProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}

	base, proposed := "old prepare", "new prepare"
	revision := &models.EnvironmentSetupRevision{
		ExecutorProfileID: "prepare-script-profile", Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		PrepareScript: &proposed, BasePrepareScript: &base,
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, revision); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, revision.ID, revision.Digest, "user-1", nil); err != nil {
		t.Fatal(err)
	}
	activatedProfile, activated, err := repo.ActivateEnvironmentSetupRevision(ctx, "prepare-script-profile", revision.ID, nil, nil)
	if err != nil || activated.Status != models.EnvironmentSetupRevisionActive || activatedProfile.PrepareScript != proposed {
		t.Fatalf("activation = %+v, %+v, %v", activatedProfile, activated, err)
	}

	base, proposed = "new prepare", "proposal prepare"
	changed := &models.EnvironmentSetupRevision{
		ExecutorProfileID: "prepare-script-profile", Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		PrepareScript: &proposed, BasePrepareScript: &base,
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, changed); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, changed.ID, changed.Digest, "user-1", nil); err != nil {
		t.Fatal(err)
	}
	profile, err = repo.GetExecutorProfile(ctx, "prepare-script-profile")
	if err != nil {
		t.Fatal(err)
	}
	profile.PrepareScript = "user edit"
	if err := repo.UpdateExecutorProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.ActivateEnvironmentSetupRevision(ctx, "prepare-script-profile", changed.ID, nil, nil); !errors.Is(err, models.ErrEnvironmentSetupPrepareScriptChanged) {
		t.Fatalf("changed prepare base error = %v; want prepare script changed", err)
	}
	profile, err = repo.GetExecutorProfile(ctx, "prepare-script-profile")
	if err != nil || profile.PrepareScript != "user edit" {
		t.Fatalf("user prepare edit = %q, %v; want preserved", profile.PrepareScript, err)
	}
}

func TestEnvironmentSetupPrepareScriptActivationRollsBackProfileOnRevisionFailure(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "prepare-script-rollback-profile", nil)
	base, proposed := "old prepare", "approved prepare"
	profile, err := repo.GetExecutorProfile(ctx, "prepare-script-rollback-profile")
	if err != nil {
		t.Fatal(err)
	}
	profile.PrepareScript = base
	if err := repo.UpdateExecutorProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	revision := &models.EnvironmentSetupRevision{
		ExecutorProfileID: profile.ID, Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		PrepareScript: &proposed, BasePrepareScript: &base,
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, revision); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, revision.ID, revision.Digest, "user-1", nil); err != nil {
		t.Fatal(err)
	}
	_, err = repo.db.Exec(`CREATE TRIGGER fail_prepare_revision_activation
		BEFORE UPDATE OF status ON executor_environment_setup_revisions
		WHEN NEW.id = '` + revision.ID + `' AND NEW.status = 'active'
		BEGIN SELECT RAISE(ABORT, 'forced activation failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.ActivateEnvironmentSetupRevision(ctx, profile.ID, revision.ID, nil, nil); err == nil {
		t.Fatal("activation succeeded despite the revision update failure")
	}
	profile, err = repo.GetExecutorProfile(ctx, profile.ID)
	if err != nil || profile.PrepareScript != base {
		t.Fatalf("profile after rollback = %+v, %v; want old prepare script", profile, err)
	}
	stored, err := repo.GetEnvironmentSetupRevision(ctx, revision.ID)
	if err != nil || stored.Status != models.EnvironmentSetupRevisionChecking {
		t.Fatalf("revision after rollback = %+v, %v; want checking", stored, err)
	}
}
