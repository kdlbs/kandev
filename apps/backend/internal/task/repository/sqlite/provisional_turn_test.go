package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

const (
	provisionalTaskID    = "task-provisional"
	provisionalSessionID = "session-provisional"
	provisionalTurnID    = "turn-provisional"
)

// @covers AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.4
func TestReleaseProvisionalTurn(t *testing.T) {
	for _, test := range []struct {
		name       string
		state      models.TaskSessionState
		referenced bool
		completed  bool
		want       models.ProvisionalTurnRelease
	}{
		{name: "idle unused", state: models.TaskSessionStateWaitingForInput, want: models.ProvisionalTurnRemoved},
		{name: "idle referenced", state: models.TaskSessionStateIdle, referenced: true, want: models.ProvisionalTurnClosed},
		{name: "failed unused", state: models.TaskSessionStateFailed, want: models.ProvisionalTurnRemoved},
		{name: "running unused", state: models.TaskSessionStateRunning, want: models.ProvisionalTurnKept},
		{name: "running referenced", state: models.TaskSessionStateRunning, referenced: true, want: models.ProvisionalTurnKept},
		{name: "starting unused", state: models.TaskSessionStateStarting, want: models.ProvisionalTurnKept},
		{name: "idle completed", state: models.TaskSessionStateWaitingForInput, completed: true, want: models.ProvisionalTurnKept},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := newRepoForSessionTests(t)
			ctx := context.Background()
			seedSessionForTurns(t, repo, provisionalTaskID, provisionalSessionID)
			createRecoveryTurn(t, repo, provisionalTaskID, provisionalSessionID, provisionalTurnID, time.Now().UTC(), nil)
			if test.referenced {
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{
					ID: "message-provisional", TaskSessionID: provisionalSessionID, TaskID: provisionalTaskID,
					TurnID: provisionalTurnID, AuthorType: models.MessageAuthorUser, Content: "adopted",
				}))
			}
			if test.completed {
				require.NoError(t, repo.CompleteTurn(ctx, provisionalTurnID))
			}
			require.NoError(t, repo.UpdateTaskSessionState(ctx, provisionalSessionID, test.state, ""))

			got, err := repo.ReleaseProvisionalTurn(ctx, provisionalSessionID, provisionalTurnID)
			require.NoError(t, err)
			require.Equal(t, test.want, got)

			turn, err := repo.GetTurn(ctx, provisionalTurnID)
			if test.want == models.ProvisionalTurnRemoved {
				require.ErrorIs(t, err, sql.ErrNoRows)
				return
			}
			require.NoError(t, err)
			closed := test.completed || test.want == models.ProvisionalTurnClosed
			require.Equal(t, closed, turn.CompletedAt != nil)
		})
	}
}

func TestMarkTurnLifecycleOnlyAndCompleteRetainsMessage(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedSessionForTurns(t, repo, provisionalTaskID, provisionalSessionID)
	createRecoveryTurn(t, repo, provisionalTaskID, provisionalSessionID, provisionalTurnID, time.Now().UTC(), nil)
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "message-held-workflow", TaskSessionID: provisionalSessionID, TaskID: provisionalTaskID,
		TurnID: provisionalTurnID, AuthorType: models.MessageAuthorUser, Content: "held prompt",
	}))

	updated, err := repo.MarkTurnLifecycleOnlyAndComplete(ctx, provisionalSessionID, provisionalTurnID, "unsupported")
	require.NoError(t, err)
	require.True(t, updated)
	turn, err := repo.GetTurn(ctx, provisionalTurnID)
	require.NoError(t, err)
	require.NotNil(t, turn.CompletedAt)
	require.Equal(t, true, turn.Metadata[models.TurnMetaKeyLifecycleOnly])
	require.Equal(t, "unsupported", turn.Metadata[models.TurnMetaKeyWorkflowEndpointUnattachedReason])
	messages, err := repo.ListMessages(ctx, provisionalSessionID)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.Equal(t, "held prompt", messages[0].Content)

	updated, err = repo.MarkTurnLifecycleOnlyAndComplete(ctx, provisionalSessionID, provisionalTurnID, "unsupported")
	require.NoError(t, err)
	require.True(t, updated, "closing a held turn is idempotent")
	updated, err = repo.MarkTurnLifecycleOnlyAndComplete(ctx, provisionalSessionID, "missing-turn", "unsupported")
	require.NoError(t, err)
	require.False(t, updated)
}

// A release must wait for an uncommitted prompt claim, then keep its turn.
func TestReleaseProvisionalTurnWaitsForPostgresPromptClaim(t *testing.T) {
	db := openIsolatedPostgresMultiConn(t, testutil.PostgresDSNFromEnv(t), 6)
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	ctx := context.Background()
	now := time.Now().UTC()
	seedPendingActionSession(t, repo, provisionalTaskID, provisionalSessionID)
	createPendingActionTurn(t, repo, provisionalTaskID, provisionalSessionID, provisionalTurnID, now, now)
	require.NoError(t, repo.UpdateTaskSessionState(ctx, provisionalSessionID, models.TaskSessionStateWaitingForInput, ""))

	claim, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = claim.Rollback() })
	_, err = claim.Exec(`UPDATE task_sessions SET state = $1 WHERE id = $2`,
		models.TaskSessionStateRunning, provisionalSessionID)
	require.NoError(t, err)

	type release struct {
		outcome models.ProvisionalTurnRelease
		err     error
	}
	done := make(chan release, 1)
	go func() {
		outcome, releaseErr := repo.ReleaseProvisionalTurn(ctx, provisionalSessionID, provisionalTurnID)
		done <- release{outcome, releaseErr}
	}()
	waitForPostgresLockWait(t, ctx, repo, "SELECT state FROM task_sessions")
	require.NoError(t, claim.Commit())
	select {
	case got := <-done:
		require.NoError(t, got.err)
		require.Equal(t, models.ProvisionalTurnKept, got.outcome)
	case <-time.After(5 * time.Second):
		t.Fatal("release did not finish after the claim committed")
	}
	turn, err := repo.GetTurn(ctx, provisionalTurnID)
	require.NoError(t, err)
	require.Nil(t, turn.CompletedAt)
}
