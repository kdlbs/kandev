package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/steptelemetry"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/testutil"
)

type repairLaunchFixture struct {
	shellID   string
	callID    string
	title     string
	verified  bool
	omitWork  bool
	otherWork string
}

func seedRepairWorkload(
	t *testing.T,
	repo *Repository,
	taskID, sessionID string,
	shellID, state string,
	callID string,
	revision int64,
) {
	t.Helper()
	ctx := context.Background()
	exitCode := 0
	var finishedAt *time.Time
	if streams.RunState(state).IsTerminal() {
		now := time.Now().UTC()
		finishedAt = &now
	}
	require.NoError(t, repo.UpsertBackgroundWorkloadAndRun(ctx, &models.BackgroundWorkload{
		ID: shellID, TaskID: taskID, SessionID: sessionID, Kind: "shell",
		State: state, SourceCallID: callID, Revision: revision, ExitCode: exitCodePtr(state, exitCode),
	}, &models.BackgroundRun{
		ID: shellID, WorkloadID: shellID, SessionID: sessionID,
		ProviderRunKey: callID, State: state,
		FinishedAt: finishedAt, ExitCode: exitCodePtr(state, exitCode),
	}))
}

func exitCodePtr(state string, exitCode int) *int {
	if state == string(streams.RunStateCompleted) {
		return &exitCode
	}
	return nil
}

func seedRepairLaunchMessage(
	t *testing.T,
	repo *Repository,
	taskID, sessionID string,
	fixture repairLaunchFixture,
) {
	t.Helper()
	metadata := map[string]interface{}{"tool_call_id": fixture.callID}
	if !fixture.omitWork {
		payload := streams.NewShellExec(fixture.title, "", "", 0, true)
		workID := fixture.shellID
		if fixture.otherWork != "" {
			workID = fixture.otherWork
		}
		if fixture.verified {
			payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, workID, true, false)
		} else {
			payload.SetUnverifiedBackgroundWorkIdentity(streams.BackgroundWorkKindShell, workID, true, false)
		}
		payload.SetBackgroundWorkRunID(workID)
		metadata["normalized"] = payload
	}
	require.NoError(t, repo.CreateMessage(context.Background(), &models.Message{
		ID:            "message-" + fixture.callID,
		TaskSessionID: sessionID,
		TaskID:        taskID,
		TurnID:        "turn-repair",
		AuthorType:    models.MessageAuthorAgent,
		Type:          models.MessageTypeToolCall,
		Metadata:      metadata,
	}))
}

func seedRepairFixture(t *testing.T, repo *Repository) (string, string) {
	t.Helper()
	const taskID = "task-repair-launches"
	const sessionID = "session-repair-launches"
	seedSessionForTurns(t, repo, taskID, sessionID)
	require.NoError(t, repo.CreateTurn(context.Background(), &models.Turn{
		ID: "turn-repair", TaskSessionID: sessionID, TaskID: taskID,
	}))

	fixtures := []repairLaunchFixture{
		{shellID: "shell-match", callID: "call-match", title: "gh pr checks --watch"},
		{shellID: "shell-verified", callID: "call-verified", title: "go test ./...", verified: true},
		{shellID: "shell-missing", callID: "call-missing", title: "missing marker", omitWork: true},
		{shellID: "shell-ambiguous", callID: "call-ambiguous", title: "ambiguous link", otherWork: "shell-other"},
	}
	for _, fixture := range fixtures {
		seedRepairLaunchMessage(t, repo, taskID, sessionID, fixture)
		seedRepairWorkload(t, repo, taskID, sessionID, fixture.shellID, "running", fixture.callID, 1)
	}
	seedRepairWorkload(t, repo, taskID, sessionID, "shell-terminal", "completed", "call-terminal", 2)

	// A partial write can leave one side of the pair terminal while the other
	// still reports running. The terminal outcome is authoritative.
	terminalRunAt := time.Now().UTC()
	terminalExit := 0
	require.NoError(t, repo.UpsertBackgroundWorkloadAndRun(context.Background(), &models.BackgroundWorkload{
		ID: "shell-terminal-run", TaskID: taskID, SessionID: sessionID, Kind: "shell",
		State: "running", SourceCallID: "call-terminal-run", Revision: 1,
	}, &models.BackgroundRun{
		ID: "shell-terminal-run", WorkloadID: "shell-terminal-run", SessionID: sessionID,
		ProviderRunKey: "call-terminal-run", State: "completed",
		ExitCode: &terminalExit, FinishedAt: &terminalRunAt,
	}))
	seedRepairLaunchMessage(t, repo, taskID, sessionID, repairLaunchFixture{
		shellID: "shell-terminal-run", callID: "call-terminal-run", title: "terminal run",
	})

	// A previous partial repair left the workload unknown while its run still
	// reported running.
	require.NoError(t, repo.UpsertBackgroundWorkloadAndRun(context.Background(), &models.BackgroundWorkload{
		ID: "shell-partial", TaskID: taskID, SessionID: sessionID, Kind: "shell",
		State: "unknown", SourceCallID: "call-partial", Revision: 2,
	}, &models.BackgroundRun{
		ID: "shell-partial", WorkloadID: "shell-partial", SessionID: sessionID,
		ProviderRunKey: "call-partial", State: "running",
	}))
	seedRepairLaunchMessage(t, repo, taskID, sessionID, repairLaunchFixture{
		shellID: "shell-partial", callID: "call-partial", title: "partial repair",
	})
	return taskID, sessionID
}

// TestRepairUnverifiedBackgroundLaunches pins exact-evidence reclassification:
// only the matched unverified pair moves to Unknown, while verified, terminal,
// marker-less, and ambiguous rows keep their state. A second pass converges.
func TestRepairUnverifiedBackgroundLaunches(t *testing.T) {
	repo := newRepoForSessionTests(t)
	_, sessionID := seedRepairFixture(t, repo)
	ctx := context.Background()

	repaired, err := repo.RepairUnverifiedBackgroundLaunches(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, repaired, 3)

	terminalRun, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-terminal-run")
	require.NoError(t, err)
	require.Equal(t, "completed", terminalRun.State)
	require.NotNil(t, terminalRun.ExitCode)
	require.Equal(t, 0, *terminalRun.ExitCode)
	require.NotNil(t, terminalRun.FinishedAt)
	terminalRunRecord, err := repo.GetBackgroundRun(ctx, sessionID, "shell-terminal-run")
	require.NoError(t, err)
	require.Equal(t, "completed", terminalRunRecord.State, "a terminal run keeps its outcome")

	match, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-match")
	require.NoError(t, err)
	require.Equal(t, "unknown", match.State)
	require.Equal(t, "gh pr checks --watch", match.Title)
	require.Equal(t, int64(2), match.Revision)
	matchRun, err := repo.GetBackgroundRun(ctx, sessionID, "shell-match")
	require.NoError(t, err)
	require.Equal(t, "unknown", matchRun.State)

	for _, shellID := range []string{"shell-verified", "shell-missing", "shell-ambiguous"} {
		work, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.Equal(t, "running", work.State, "%s must keep its unproven state", shellID)
	}
	terminal, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-terminal")
	require.NoError(t, err)
	require.Equal(t, "completed", terminal.State)
	require.NotNil(t, terminal.ExitCode)

	partial, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-partial")
	require.NoError(t, err)
	require.Equal(t, "unknown", partial.State)
	require.Equal(t, int64(3), partial.Revision, "a changed pair advances the workload revision")
	partialRun, err := repo.GetBackgroundRun(ctx, sessionID, "shell-partial")
	require.NoError(t, err)
	require.Equal(t, "unknown", partialRun.State)

	again, err := repo.RepairUnverifiedBackgroundLaunches(ctx, sessionID)
	require.NoError(t, err)
	require.Empty(t, again, "a second repair must converge")
	matchAgain, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-match")
	require.NoError(t, err)
	require.Equal(t, int64(2), matchAgain.Revision)
	partialAgain, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-partial")
	require.NoError(t, err)
	require.Equal(t, int64(3), partialAgain.Revision)
}

// TestRepairUnverifiedBackgroundLaunchesKeepsConcurrentOutcome proves a
// terminal outcome written before repair keeps precedence over the launch.
func TestRepairUnverifiedBackgroundLaunchesKeepsConcurrentOutcome(t *testing.T) {
	repo := newRepoForSessionTests(t)
	_, sessionID := seedRepairFixture(t, repo)
	ctx := context.Background()

	terminal := time.Now().UTC()
	require.NoError(t, repo.UpsertBackgroundWorkloadAndRun(ctx, &models.BackgroundWorkload{
		ID: "shell-match", TaskID: "task-repair-launches", SessionID: sessionID, Kind: "shell",
		State: "completed", SourceCallID: "call-match", Revision: 5,
		ExitCode: exitPtr(0), FinishedAt: &terminal,
	}, &models.BackgroundRun{
		ID: "shell-match", WorkloadID: "shell-match", SessionID: sessionID,
		ProviderRunKey: "call-match", State: "completed", ExitCode: exitPtr(0), FinishedAt: &terminal,
	}))

	_, err := repo.RepairUnverifiedBackgroundLaunches(ctx, sessionID)
	require.NoError(t, err)
	work, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-match")
	require.NoError(t, err)
	require.Equal(t, "completed", work.State)
	require.Equal(t, int64(5), work.Revision)
	require.NotNil(t, work.ExitCode)
}

func TestRepairUnverifiedBackgroundLaunchesRollsBackRunFailure(t *testing.T) {
	repo := newRepoForSessionTests(t)
	_, sessionID := seedRepairFixture(t, repo)
	ctx := context.Background()

	_, err := repo.DB().Exec(`CREATE TRIGGER reject_repair_run BEFORE UPDATE ON task_session_background_runs BEGIN SELECT RAISE(ABORT, 'injected repair failure'); END`)
	require.NoError(t, err)
	_, err = repo.RepairUnverifiedBackgroundLaunches(ctx, sessionID)
	require.ErrorContains(t, err, "injected repair failure")

	work, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-match")
	require.NoError(t, err)
	require.Equal(t, "running", work.State, "the workload update must roll back with the run")
	require.Equal(t, int64(1), work.Revision)
	partialRun, err := repo.GetBackgroundRun(ctx, sessionID, "shell-partial")
	require.NoError(t, err)
	require.Equal(t, "running", partialRun.State)
}

func TestPostgresRepairUnverifiedBackgroundLaunches(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS kandev_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '')`)
	require.NoError(t, err)
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	_, sessionID := seedRepairFixture(t, repo)
	ctx := context.Background()

	repaired, err := repo.RepairUnverifiedBackgroundLaunches(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, repaired, 3)
	work, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-match")
	require.NoError(t, err)
	require.Equal(t, "unknown", work.State)
	require.Equal(t, int64(2), work.Revision)
	run, err := repo.GetBackgroundRun(ctx, sessionID, "shell-match")
	require.NoError(t, err)
	require.Equal(t, "unknown", run.State)
	again, err := repo.RepairUnverifiedBackgroundLaunches(ctx, sessionID)
	require.NoError(t, err)
	require.Empty(t, again)
}

func exitPtr(code int) *int { return &code }

// TestRepairUnverifiedBackgroundLaunchesWalksPastSkippedCandidates pins keyset
// pagination: a full first batch of ineligible rows must not hide an eligible
// row that sorts after it.
func TestRepairUnverifiedBackgroundLaunchesWalksPastSkippedCandidates(t *testing.T) {
	repo := newRepoForSessionTests(t)
	const taskID, sessionID = "task-repair-cursor", "session-repair-cursor"
	seedSessionForTurns(t, repo, taskID, sessionID)
	require.NoError(t, repo.CreateTurn(context.Background(), &models.Turn{
		ID: "turn-repair", TaskSessionID: sessionID, TaskID: taskID,
	}))
	previousBatchSize := repairBatchSize
	repairBatchSize = 2
	t.Cleanup(func() { repairBatchSize = previousBatchSize })

	seedRepairWorkload(t, repo, taskID, sessionID, "shell-1-skip", "running", "call-1-skip", 1)
	seedRepairWorkload(t, repo, taskID, sessionID, "shell-2-skip", "running", "call-2-skip", 1)
	seedRepairLaunchMessage(t, repo, taskID, sessionID, repairLaunchFixture{
		shellID: "shell-3-match", callID: "call-3-match", title: "eligible after skipped batch",
	})
	seedRepairWorkload(t, repo, taskID, sessionID, "shell-3-match", "running", "call-3-match", 1)

	repaired, err := repo.RepairUnverifiedBackgroundLaunches(context.Background(), sessionID)
	require.NoError(t, err)
	require.Len(t, repaired, 1)
	match, err := repo.GetBackgroundWorkload(context.Background(), sessionID, "shell-3-match")
	require.NoError(t, err)
	require.Equal(t, "unknown", match.State)
}

// TestBackgroundWorkPairWriteRejectsStaleRevision pins the compare-and-set
// fence: a writer based on revision R cannot commit its paired run after a
// concurrent writer already produced R+1.
func TestBackgroundWorkPairWriteRejectsStaleRevision(t *testing.T) {
	repo := newRepoForSessionTests(t)
	const taskID, sessionID = "task-pair-cas", "session-pair-cas"
	seedSessionForTurns(t, repo, taskID, sessionID)
	ctx := context.Background()
	require.NoError(t, repo.UpsertBackgroundWorkloadAndRun(ctx, &models.BackgroundWorkload{
		ID: "work", TaskID: taskID, SessionID: sessionID, Kind: "shell",
		State: "running", Revision: 1,
	}, &models.BackgroundRun{
		ID: "run", WorkloadID: "work", SessionID: sessionID, State: "running",
	}))
	expected := int64(1)
	exitCode := 0
	finishedAt := time.Now().UTC()
	committedWork, committedRun, err := repo.CompareAndSwapBackgroundWorkloadAndRun(ctx,
		&models.BackgroundWorkload{
			ID: "work", TaskID: taskID, SessionID: sessionID, Kind: "shell",
			State: "completed", ExitCode: &exitCode, FinishedAt: &finishedAt, Revision: 2,
		},
		&models.BackgroundRun{
			ID: "run", WorkloadID: "work", SessionID: sessionID, State: "completed",
			ExitCode: &exitCode, FinishedAt: &finishedAt,
		},
		&expected,
	)
	require.NoError(t, err)
	require.Equal(t, "completed", committedWork.State)
	require.Equal(t, "completed", committedRun.State)

	_, _, err = repo.CompareAndSwapBackgroundWorkloadAndRun(ctx,
		&models.BackgroundWorkload{
			ID: "work", TaskID: taskID, SessionID: sessionID, Kind: "shell",
			State: "failed", Revision: 2,
		},
		&models.BackgroundRun{
			ID: "run", WorkloadID: "work", SessionID: sessionID, State: "failed",
		},
		&expected,
	)
	require.ErrorIs(t, err, repoerrors.ErrBackgroundWorkVersionConflict)
	storedWork, err := repo.GetBackgroundWorkload(ctx, sessionID, "work")
	require.NoError(t, err)
	require.Equal(t, "completed", storedWork.State)
	require.Equal(t, int64(2), storedWork.Revision)
	storedRun, err := repo.GetBackgroundRun(ctx, sessionID, "run")
	require.NoError(t, err)
	require.Equal(t, "completed", storedRun.State, "the stale writer must not update the paired run")
}

func TestCommandWaitRecovery(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			repo := newRepoForSessionTests(t)
			if driver == "postgres" {
				database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
				_, err := database.Exec("CREATE TABLE kandev_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '')")
				require.NoError(t, err)
				repo, err = NewWithDB(database, database, nil)
				require.NoError(t, err)
			}
			ctx := context.Background()
			_, err := repo.db.Exec("ALTER TABLE task_session_background_runs DROP COLUMN command_wait_json")
			require.NoError(t, err)
			require.NoError(t, repo.runMigrations(ctx))
			require.NoError(t, repo.runMigrations(ctx))
			seedSessionForTurns(t, repo, "task", "session")
			raw := `{"version":1,"phase":"exited","turn":"origin","outcome":"completed","deadline":60000}`
			run := &models.BackgroundRun{ID: "job", WorkloadID: "job", SessionID: "session", State: "completed", CommandWaitJSON: &raw}
			require.NoError(t, repo.UpsertBackgroundRun(ctx, run))
			run.CommandWaitJSON = nil
			require.NoError(t, repo.UpsertBackgroundRun(ctx, run))
			saved, err := repo.GetBackgroundRun(ctx, "session", "job")
			require.NoError(t, err)
			require.Equal(t, raw, *saved.CommandWaitJSON)
			ids, err := repo.CommandWaitSessions(ctx)
			require.NoError(t, err)
			require.Contains(t, ids, "session")
			moveCtx := models.WithWorkflowCompletionTurnID(ctx, "task", "session", "origin")
			moveCtx = steptelemetry.WithAttribution(moveCtx, steptelemetry.Attribution{Trigger: steptelemetry.TriggerEngineTransition, SessionID: "session", ActorKind: steptelemetry.ActorAgent})
			tx, err := repo.db.BeginTxx(ctx, nil)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback() }()
			entry, err := repo.recordStepTransition(moveCtx, tx, stepTransitionInput{taskID: "task", toWorkflowStepID: "review", occurredAt: time.Now().UTC()})
			require.NoError(t, err)
			if dialect.IsPostgres(repo.db.DriverName()) {
				repo.db.SetMaxOpenConns(2)
				assertCommandFactRowLocked(t, ctx, repo)
			}
			require.NoError(t, tx.Commit())
			saved, err = repo.GetBackgroundRun(ctx, "session", "job")
			require.NoError(t, err)
			fact, valid := saved.CommandFact()
			require.True(t, valid)
			require.Equal(t, entry, fact.Entry)
			require.Equal(t, "review", fact.Step)
			require.EqualValues(t, 60000, fact.Deadline)
			ok, err := repo.UpdateCommandFact(ctx, *saved, models.CommandFact{Version: 1, Phase: "retired"})
			require.NoError(t, err)
			require.True(t, ok)
			ids, err = repo.CommandWaitSessions(ctx)
			require.NoError(t, err)
			require.NotContains(t, ids, "session")
		})
	}
}

func assertCommandFactRowLocked(t *testing.T, ctx context.Context, repo *Repository) {
	t.Helper()
	probe, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = probe.Rollback() }()
	_, err = probe.ExecContext(ctx, "SET LOCAL lock_timeout = '250ms'")
	require.NoError(t, err)
	_, err = backgroundRunTx(ctx, probe, "session", "job", true)
	require.ErrorContains(t, err, "55P03")
}
