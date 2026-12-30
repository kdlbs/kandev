package sqlite

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// A task deleted after a catalog write reads the session's task and before it
// locks the task row has removed the session: every owner-fenced catalog
// write treats that as no eligible owner, like a session already missing.
// @covers AC-AGENTS-SESSION-CATALOG-001.4
// @covers AC-AGENTS-SESSION-CATALOG-001.7
func TestSessionCatalogOwnerFenceTaskDeletedBeforeLockPostgres(t *testing.T) {
	owner := sessioncatalog.Owner{ExecutionID: "departing-execution", AttemptID: "departing-attempt", SourceGeneration: 1}
	observation := sessioncatalog.Observation{Owner: owner, ProfileID: "profile", Disposition: "host_candidates", Models: []sessioncatalog.Choice{{ID: "candidate", Name: "Candidate"}}}
	settled := observation
	settled.Disposition, settled.Reason, settled.Models = "cleared", "discovery_complete", nil
	settled.Result = &sessioncatalog.Discovery{Outcome: sessioncatalog.OutcomeComplete, Models: sessioncatalog.Surface{Present: true, Supported: true, Choices: []sessioncatalog.Choice{}}}
	for _, tc := range []struct {
		name  string
		write func(context.Context, *Repository) (bool, error)
	}{
		{name: "publication", write: func(ctx context.Context, repo *Repository) (bool, error) {
			record, err := repo.PublishSessionCatalog(ctx, "departing-session", owner.ExecutionID, "profile", nil, observation)
			return record != nil, err
		}},
		{name: "discovery begin", write: func(ctx context.Context, repo *Repository) (bool, error) {
			launch, err := repo.BeginSessionCatalogDiscovery(ctx, "departing-session", "profile", owner, sessioncatalog.PolicyStrict)
			return launch != nil, err
		}},
		{name: "discovery settlement", write: func(ctx context.Context, repo *Repository) (bool, error) {
			record, err := repo.SettleSessionCatalogDiscovery(ctx, "departing-session", owner.ExecutionID, "profile", nil, settled)
			return record != nil, err
		}},
		{name: "provider availability", write: func(ctx context.Context, repo *Repository) (bool, error) {
			provider, err := repo.PersistSessionCatalogAvailability(ctx, "departing-session", owner, *settled.Result)
			return provider != nil, err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			seeder, writer, holderDB := newTaskPostgresRepoPair(t)
			seedDepartingCatalogSession(t, seeder, owner)
			writerPID := pgBackendPID(t, writer.db)
			holder, err := holderDB.BeginTxx(ctx, nil)
			require.NoError(t, err)
			t.Cleanup(func() { _ = holder.Rollback() })
			_, err = holder.ExecContext(ctx, `DELETE FROM task_sessions WHERE task_id = $1`, "departing-task")
			require.NoError(t, err)
			_, err = holder.ExecContext(ctx, `DELETE FROM tasks WHERE id = $1`, "departing-task")
			require.NoError(t, err)

			type outcome struct {
				wrote bool
				err   error
			}
			done := make(chan outcome, 1)
			go func() {
				wrote, writeErr := tc.write(ctx, writer)
				done <- outcome{wrote, writeErr}
			}()
			waitForWaitingLocks(t, holder, writerPID, 1, "catalog write behind the deleted task row")
			require.NoError(t, holder.Commit())

			result := <-done
			require.NoError(t, result.err)
			require.False(t, result.wrote)
			_, err = seeder.GetTaskSession(ctx, "departing-session")
			require.ErrorIs(t, err, models.ErrTaskSessionNotFound)
		})
	}
}

func seedDepartingCatalogSession(t *testing.T, repo *Repository, owner sessioncatalog.Owner) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "departing-task", Title: "Departing task"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "departing-session", TaskID: "departing-task", AgentProfileID: "profile", ExecutionProfileID: "profile", State: models.TaskSessionStateIdle}))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{ID: "departing-runtime", TaskID: "departing-task", SessionID: "departing-session", AgentExecutionID: owner.ExecutionID, ExecutionProfileID: "profile", Status: models.ExecutorRunningStatusReady}))
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "departing-session", models.SessionMetaKeyACPModelState, map[string]any{"settings_source_execution_id": owner.ExecutionID, "settings_attempt_id": owner.AttemptID, "settings_source_generation": owner.SourceGeneration}))
}
