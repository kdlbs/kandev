package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

type nativeRebindFixture struct {
	session       *models.TaskSession
	incarnationID string
	request       models.HarnessNativeRebind
}

func newNativeRebindFixture(t *testing.T, repo *Repository, suffix string) *nativeRebindFixture {
	t.Helper()
	ctx := context.Background()
	workspace := &models.Workspace{ID: "workspace-rebind-" + suffix, Name: "Rebind"}
	task := &models.Task{ID: "task-rebind-" + suffix, Title: "Rebind", WorkspaceID: workspace.ID}
	session := &models.TaskSession{ID: "session-rebind-" + suffix, TaskID: task.ID, State: models.TaskSessionStateRunning}
	require.NoError(t, repo.CreateWorkspace(ctx, workspace))
	require.NoError(t, repo.CreateTask(ctx, task))
	require.NoError(t, repo.CreateTaskSession(ctx, session))
	session, err := repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: session.ID, SessionID: session.ID, TaskID: task.ID, AgentExecutionID: "execution-" + suffix, Status: "ready",
	}))
	require.NoError(t, repo.UpdateResumeToken(ctx, session.ID, "execution-"+suffix, "native-old-"+suffix, ""))
	require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: session.ID, IncarnationID: incarnationID, Generation: 1,
		NativeSessionID: "native-old-" + suffix, CreationReason: "native_started",
	}))
	return &nativeRebindFixture{session: session, incarnationID: incarnationID, request: models.HarnessNativeRebind{
		SessionID: session.ID, IncarnationID: incarnationID, Generation: 1, TaskID: task.ID, ExecutionID: "execution-" + suffix,
		PreviousNativeSessionID: "native-old-" + suffix, NativeSessionID: "native-new-" + suffix,
	}}
}

func requireNativeIdentity(t *testing.T, repo *Repository, fixture *nativeRebindFixture, native string, history int) {
	t.Helper()
	requireNativeRebindState(t, repo, fixture, native, native, history)
}

func requireNativeRebindState(
	t *testing.T, repo *Repository, fixture *nativeRebindFixture, generationNative, token string, history int,
) {
	t.Helper()
	ctx := context.Background()
	current, err := repo.GetCurrentHarnessSessionGeneration(ctx, fixture.session.ID, fixture.incarnationID)
	require.NoError(t, err)
	require.Equal(t, generationNative, current.NativeSessionID)
	running, err := repo.GetExecutorRunningBySessionID(ctx, fixture.session.ID)
	require.NoError(t, err)
	require.Equal(t, token, running.ResumeToken)
	var count int
	require.NoError(t, repo.DB().QueryRowContext(ctx, repo.db.Rebind(
		`SELECT COUNT(*) FROM harness_native_session_rebinds WHERE session_id = ?`), fixture.session.ID).Scan(&count))
	require.Equal(t, history, count)
}

func TestRebindHarnessGenerationNativeSession(t *testing.T) {
	testRebindHarnessGenerationNativeSession(t, newRepoForSessionTests)
}

func TestPostgresRebindHarnessGenerationNativeSession(t *testing.T) {
	testRebindHarnessGenerationNativeSession(t, func(t *testing.T) *Repository {
		database := openIsolatedPostgresMultiConn(t, testutil.PostgresDSNFromEnv(t), 2)
		repo, err := NewWithDB(database, database, nil)
		require.NoError(t, err)
		return repo
	})
}

func testRebindHarnessGenerationNativeSession(t *testing.T, open func(*testing.T) *Repository) {
	ctx := context.Background()

	t.Run("rebinds token and generation together", func(t *testing.T) {
		repo := open(t)
		fixture := newNativeRebindFixture(t, repo, "accept")
		rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
		require.NoError(t, err)
		require.True(t, rebound)
		requireNativeIdentity(t, repo, fixture, fixture.request.NativeSessionID, 1)

		rebound, err = repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
		require.NoError(t, err)
		require.True(t, rebound, "a repeated rebind to the same native session is idempotent")
		requireNativeIdentity(t, repo, fixture, fixture.request.NativeSessionID, 1)
	})

	t.Run("accepts a token already stored by the fresh session event", func(t *testing.T) {
		repo := open(t)
		fixture := newNativeRebindFixture(t, repo, "raced")
		require.NoError(t, repo.UpdateResumeToken(ctx, fixture.session.ID, fixture.request.ExecutionID, fixture.request.NativeSessionID, ""))
		rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
		require.NoError(t, err)
		require.True(t, rebound)
		requireNativeIdentity(t, repo, fixture, fixture.request.NativeSessionID, 1)
	})

	t.Run("accepts an independently verified resumed token", func(t *testing.T) {
		repo := open(t)
		fixture := newNativeRebindFixture(t, repo, "resumed")
		const resumedToken = "native-resumed-resumed"
		require.NoError(t, repo.UpdateResumeToken(
			ctx, fixture.session.ID, fixture.request.ExecutionID, resumedToken, "cursor-before-reset",
		))
		fixture.request.ExpectedResumeToken = resumedToken
		rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
		require.NoError(t, err)
		require.True(t, rebound)
		requireNativeIdentity(t, repo, fixture, fixture.request.NativeSessionID, 1)
		running, err := repo.GetExecutorRunningBySessionID(ctx, fixture.session.ID)
		require.NoError(t, err)
		require.Empty(t, running.LastMessageUUID, "the previous conversation cursor must not survive the rebind")
	})

	t.Run("accepts a verified return to the committed native id without history", func(t *testing.T) {
		repo := open(t)
		fixture := newNativeRebindFixture(t, repo, "returned")
		const resumedToken = "native-resumed-returned"
		require.NoError(t, repo.UpdateResumeToken(
			ctx, fixture.session.ID, fixture.request.ExecutionID, resumedToken, "cursor-before-return",
		))
		fixture.request.ExpectedResumeToken = resumedToken
		fixture.request.NativeSessionID = fixture.request.PreviousNativeSessionID
		rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
		require.NoError(t, err)
		require.True(t, rebound)
		requireNativeRebindState(t, repo, fixture, fixture.request.PreviousNativeSessionID, fixture.request.PreviousNativeSessionID, 0)
		running, err := repo.GetExecutorRunningBySessionID(ctx, fixture.session.ID)
		require.NoError(t, err)
		require.Empty(t, running.LastMessageUUID, "the previous conversation cursor must not survive the return")
	})

	t.Run("refuses a return with a competing token", func(t *testing.T) {
		repo := open(t)
		fixture := newNativeRebindFixture(t, repo, "competing")
		const competingToken = "native-competing"
		require.NoError(t, repo.UpdateResumeToken(
			ctx, fixture.session.ID, fixture.request.ExecutionID, competingToken, "competing-cursor",
		))
		fixture.request.ExpectedResumeToken = "native-resumed-competing"
		fixture.request.NativeSessionID = fixture.request.PreviousNativeSessionID
		rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
		require.NoError(t, err)
		require.False(t, rebound)
		requireNativeRebindState(t, repo, fixture, fixture.request.PreviousNativeSessionID, competingToken, 0)
		running, err := repo.GetExecutorRunningBySessionID(ctx, fixture.session.ID)
		require.NoError(t, err)
		require.Equal(t, "competing-cursor", running.LastMessageUUID)
	})

	t.Run("refuses a return during a pending restore", func(t *testing.T) {
		repo := open(t)
		fixture := newNativeRebindFixture(t, repo, "pending-return")
		const resumedToken = "native-resumed-pending"
		require.NoError(t, repo.UpdateResumeToken(
			ctx, fixture.session.ID, fixture.request.ExecutionID, resumedToken, "pending-cursor",
		))
		_, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`INSERT INTO session_restore_attempts
			(id, session_id, incarnation_id, expected_generation, action, outcome, created_at)
			VALUES (?, ?, ?, 1, 'silent_restart_restore', 'pending', ?)`),
			"attempt-pending-"+fixture.session.ID, fixture.session.ID, fixture.incarnationID, time.Now().UTC())
		require.NoError(t, err)
		fixture.request.ExpectedResumeToken = resumedToken
		fixture.request.NativeSessionID = fixture.request.PreviousNativeSessionID
		rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
		require.NoError(t, err)
		require.False(t, rebound)
		requireNativeRebindState(t, repo, fixture, fixture.request.PreviousNativeSessionID, resumedToken, 0)
		running, err := repo.GetExecutorRunningBySessionID(ctx, fixture.session.ID)
		require.NoError(t, err)
		require.Equal(t, "pending-cursor", running.LastMessageUUID)
	})

	t.Run("refuses an unverified resumed token", func(t *testing.T) {
		repo := open(t)
		fixture := newNativeRebindFixture(t, repo, "unverified-token")
		const resumedToken = "native-resumed-unverified"
		require.NoError(t, repo.UpdateResumeToken(ctx, fixture.session.ID, fixture.request.ExecutionID, resumedToken, ""))
		fixture.request.ExpectedResumeToken = "native-foreign-unverified"
		rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
		require.NoError(t, err)
		require.False(t, rebound)
		requireNativeRebindState(t, repo, fixture, fixture.request.PreviousNativeSessionID, resumedToken, 0)
	})

	t.Run("refuses a token outside the expected identity", func(t *testing.T) {
		repo := open(t)
		fixture := newNativeRebindFixture(t, repo, "outside-token")
		fixture.request.ExpectedResumeToken = "native-resumed-outside"
		rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
		require.NoError(t, err)
		require.False(t, rebound)
		requireNativeIdentity(t, repo, fixture, fixture.request.PreviousNativeSessionID, 0)
	})

	t.Run("refuses a rotated execution with a resumed token", func(t *testing.T) {
		repo := open(t)
		fixture := newNativeRebindFixture(t, repo, "rotated")
		const resumedToken = "native-resumed-rotated"
		require.NoError(t, repo.UpdateResumeToken(ctx, fixture.session.ID, fixture.request.ExecutionID, resumedToken, ""))
		require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
			ID: fixture.session.ID, SessionID: fixture.session.ID, TaskID: fixture.request.TaskID,
			AgentExecutionID: "execution-rotated-owner", ResumeToken: resumedToken, Status: "ready",
		}))
		fixture.request.ExpectedResumeToken = resumedToken
		rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
		require.NoError(t, err)
		require.False(t, rebound)
		requireNativeRebindState(t, repo, fixture, fixture.request.PreviousNativeSessionID, resumedToken, 0)
	})

	refusals := map[string]func(*testing.T, *Repository, *nativeRebindFixture){
		"wrong previous native session": func(_ *testing.T, _ *Repository, fixture *nativeRebindFixture) {
			fixture.request.PreviousNativeSessionID = "native-foreign"
		},
		"foreign execution": func(_ *testing.T, _ *Repository, fixture *nativeRebindFixture) {
			fixture.request.ExecutionID = "execution-foreign"
		},
		"foreign task": func(_ *testing.T, _ *Repository, fixture *nativeRebindFixture) {
			fixture.request.TaskID = "task-foreign"
		},
		"foreign incarnation": func(_ *testing.T, _ *Repository, fixture *nativeRebindFixture) {
			fixture.request.IncarnationID = "incarnation-foreign"
		},
		"newer generation": func(t *testing.T, repo *Repository, fixture *nativeRebindFixture) {
			require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
				SessionID: fixture.session.ID, IncarnationID: fixture.incarnationID, Generation: 2,
				PredecessorGeneration: 1, NativeSessionID: fixture.request.PreviousNativeSessionID, CreationReason: "context_continued",
			}))
		},
		"incomplete restore attempt": func(t *testing.T, repo *Repository, fixture *nativeRebindFixture) {
			_, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`INSERT INTO session_restore_attempts
				(id, session_id, incarnation_id, expected_generation, action, outcome, created_at)
				VALUES (?, ?, ?, 1, 'silent_restart_restore', 'pending', ?)`),
				"attempt-"+fixture.session.ID, fixture.session.ID, fixture.incarnationID, time.Now().UTC())
			require.NoError(t, err)
		},
	}
	for name, prepare := range refusals {
		t.Run("refuses "+name, func(t *testing.T) {
			repo := open(t)
			fixture := newNativeRebindFixture(t, repo, "refuse")
			previous := fixture.request.PreviousNativeSessionID
			prepare(t, repo, fixture)
			rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
			require.NoError(t, err)
			require.False(t, rebound)
			requireNativeIdentity(t, repo, fixture, previous, 0)
		})
	}
}

// TestRebindHarnessGenerationNativeSessionRollsBackPartialWrite forces the
// history insert to fail after the token and generation updates have run. The
// whole transaction must roll back, including the cleared cursor.
func TestRebindHarnessGenerationNativeSessionRollsBackPartialWrite(t *testing.T) {
	ctx := context.Background()
	repo := newRepoForSessionTests(t)
	fixture := newNativeRebindFixture(t, repo, "rollback")
	require.NoError(t, repo.UpdateResumeToken(
		ctx, fixture.session.ID, fixture.request.ExecutionID, fixture.request.PreviousNativeSessionID, "cursor-before-rollback",
	))
	_, err := repo.DB().ExecContext(ctx, `CREATE TRIGGER fail_rebind_history
		BEFORE INSERT ON harness_native_session_rebinds
		BEGIN SELECT RAISE(ABORT, 'forced rebind history failure'); END`)
	require.NoError(t, err)

	rebound, err := repo.RebindHarnessGenerationNativeSession(ctx, fixture.request)
	require.Error(t, err)
	require.False(t, rebound)
	requireNativeRebindState(t, repo, fixture, fixture.request.PreviousNativeSessionID, fixture.request.PreviousNativeSessionID, 0)
	running, err := repo.GetExecutorRunningBySessionID(ctx, fixture.session.ID)
	require.NoError(t, err)
	require.Equal(t, "cursor-before-rollback", running.LastMessageUUID,
		"a rolled-back rebind must restore the previous conversation cursor")
}
