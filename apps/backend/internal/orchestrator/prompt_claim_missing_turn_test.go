package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

const (
	missingTurnTaskID    = "task-missing-turn"
	missingTurnSessionID = "session-missing-turn"
)

// claimThenLoseTurn claims an idle session through the production path, then
// closes the claimed turn before the prompt reaches the agent.
func claimThenLoseTurn(t *testing.T, adoptOpenTurn, queued bool) (*Service, *sqliterepo.Repository, promptClaimRollback) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, missingTurnTaskID, missingTurnSessionID, models.TaskSessionStateWaitingForInput)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	svc.turnService = &repoTurnService{repo: repo}
	if adoptOpenTurn {
		_, err := svc.turnService.StartTurn(ctx, missingTurnSessionID)
		require.NoError(t, err)
	}
	entryID := ""
	if queued {
		entryID = "entry-missing-turn"
		svc.markQueuedDispatchInFlight(missingTurnSessionID, entryID)
	}
	_, rollback, err := svc.claimPromptDispatch(
		ctx, missingTurnTaskID, missingTurnSessionID, entryID, !queued, false, nil, nil, nil, "", false,
	)
	require.NoError(t, err)
	if queued {
		rollback.dispatchGuardRelease()
	}
	require.Equal(t, !adoptOpenTurn, rollback.createdTurn)
	require.NoError(t, svc.turnService.AbandonOpenTurns(ctx, missingTurnSessionID))
	return svc, repo, rollback
}

func requireMissingTurnSessionState(t *testing.T, repo *sqliterepo.Repository, want models.TaskSessionState) {
	t.Helper()
	session, err := repo.GetTaskSession(context.Background(), missingTurnSessionID)
	require.NoError(t, err)
	require.Equal(t, want, session.State)
}

// @covers AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.5
func TestRollbackPromptClaimRestoresMissingTurn(t *testing.T) {
	for _, test := range []struct {
		name                  string
		adoptOpenTurn, queued bool
	}{
		{name: "lifecycle claim created turn"},
		{name: "lifecycle claim adopted turn", adoptOpenTurn: true},
		{name: "queued claim created turn", queued: true},
		{name: "queued claim adopted turn", adoptOpenTurn: true, queued: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			svc, repo, rollback := claimThenLoseTurn(t, test.adoptOpenTurn, test.queued)

			svc.rollbackPromptClaim(ctx, missingTurnTaskID, missingTurnSessionID, rollback)
			requireMissingTurnSessionState(t, repo, models.TaskSessionStateWaitingForInput)

			_, retry, err := svc.claimLifecyclePromptDispatch(ctx, missingTurnTaskID, missingTurnSessionID, "", nil)
			require.NoError(t, err, "queued work must be able to claim the session again")
			require.NotEqual(t, rollback.turnID, retry.turnID, "the retry must not reuse the closed turn")
			retry.dispatchGuard.release()
		})
	}
}

// @covers AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.5
func TestRollbackPromptClaimKeepsStateWithoutOwnership(t *testing.T) {
	tests := map[string]func(*testing.T, *Service, *sqliterepo.Repository, *promptClaimRollback){
		"accepted prompt": func(_ *testing.T, _ *Service, _ *sqliterepo.Repository, rollback *promptClaimRollback) {
			rollback.dispatchAccepted = true
		},
		"new session revision": func(t *testing.T, _ *Service, repo *sqliterepo.Repository, _ *promptClaimRollback) {
			require.NoError(t, repo.UpdateTaskSessionState(
				context.Background(), missingTurnSessionID, models.TaskSessionStateRunning, "",
			))
		},
		"replacement execution": func(t *testing.T, _ *Service, repo *sqliterepo.Repository, _ *promptClaimRollback) {
			require.NoError(t, repo.UpsertExecutorRunning(context.Background(), &models.ExecutorRunning{
				ID: missingTurnSessionID, SessionID: missingTurnSessionID, TaskID: missingTurnTaskID,
				AgentExecutionID: "replacement", Status: "ready",
			}))
		},
		"replacement session": func(t *testing.T, _ *Service, repo *sqliterepo.Repository, _ *promptClaimRollback) {
			_, err := repo.DB().Exec(
				`UPDATE task_sessions SET queue_incarnation_id = 'replacement' WHERE id = ?`, missingTurnSessionID,
			)
			require.NoError(t, err)
		},
		"context reset": func(_ *testing.T, svc *Service, _ *sqliterepo.Repository, _ *promptClaimRollback) {
			svc.setSessionResetInProgress(missingTurnSessionID, true)
		},
	}
	for name, loseOwnership := range tests {
		t.Run(name, func(t *testing.T) {
			svc, repo, rollback := claimThenLoseTurn(t, true, true)
			loseOwnership(t, svc, repo, &rollback)
			svc.rollbackPromptClaim(context.Background(), missingTurnTaskID, missingTurnSessionID, rollback)
			requireMissingTurnSessionState(t, repo, models.TaskSessionStateRunning)
		})
	}
}
