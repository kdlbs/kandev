package sqlite

import (
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestHistoryContinuationGenerationCommit(t *testing.T) {
	for _, engine := range []struct {
		name string
		open func(*testing.T) *Repository
	}{
		{name: "sqlite", open: newRepoForSessionTests},
		{name: "postgres", open: openPostgresRepo},
	} {
		t.Run(engine.name, func(t *testing.T) {
			repo := engine.open(t)
			f := newSilentRestoreFixture(t, repo, "history-binding", models.TaskSessionStateWaitingForInput)
			ctx := t.Context()
			for _, id := range []string{"abandoned", "selected"} {
				require.NoError(t, repo.CreateRestoreAttempt(ctx, &models.RestoreAttempt{
					ID: id, SessionID: f.session.ID, IncarnationID: f.session.QueueIncarnationID,
					ExpectedGeneration: 1, Action: "continue_from_history", Outcome: "blocked",
					Authorized: true, TargetWorkspace: f.session.WorkspacePath,
				}))
				require.NoError(t, repo.CreateContinuationSnapshot(ctx, &models.ContinuationSnapshot{
					ID: id, AttemptID: id, SessionID: f.session.ID, TargetGeneration: 2,
					SubmissionID: "prompt:" + id, Status: models.ContinuitySnapshotPrepared,
					AuthorizedBlocks: []*models.SessionRecoveryBlock{&f.block},
				}))
			}
			generation := models.HarnessSessionGeneration{
				SessionID: f.session.ID, IncarnationID: f.session.QueueIncarnationID,
				Generation: 2, PredecessorGeneration: 1, NativeSessionID: "replacement",
				CurrentWorkspace: f.session.WorkspacePath, CreationReason: contextContinuationOutcome,
				HistoryContinuationSnapshotID: "selected",
			}
			changed, err := repo.CommitHarnessSessionGenerationForExecution(ctx, &generation, 1, f.task.ID, "rotated")
			require.NoError(t, err)
			require.False(t, changed)
			changed, err = repo.CommitHarnessSessionGenerationForExecution(ctx, &generation, 1, f.task.ID, f.recovery.AgentExecutionID)
			require.NoError(t, err)
			require.True(t, changed)
			running, err := repo.GetExecutorRunningBySessionID(ctx, f.session.ID)
			require.NoError(t, err)
			require.Equal(t, generation.NativeSessionID, running.ResumeToken)
			current, err := repo.GetCurrentHarnessSessionGeneration(ctx, f.session.ID, f.session.QueueIncarnationID)
			require.NoError(t, err)
			snapshot, err := repo.FindHistoryContinuationSnapshot(ctx, current)
			require.NoError(t, err)
			require.NotNil(t, snapshot)
			require.Equal(t, generation.HistoryContinuationSnapshotID, snapshot.ID)
			require.Len(t, snapshot.AuthorizedBlocks, 1)
			require.Equal(t, f.block.ID, snapshot.AuthorizedBlocks[0].ID)

			at := time.Now().UTC().Truncate(time.Microsecond)
			require.NoError(t, repo.CompleteContinuationSnapshot(ctx, snapshot.ID, models.ContinuitySnapshotConsumed, at))
			block, err := repo.GetSessionRecoveryBlock(ctx, f.block.ID)
			require.NoError(t, err)
			staleBlock := *block
			staleBlock.ExpectedGeneration--
			resolved, err := repo.ResolveHistoryContinuationBlock(ctx, &staleBlock, generation.NativeSessionID, snapshot.ID, at)
			require.NoError(t, err)
			require.False(t, resolved)
			resolved, err = repo.ResolveHistoryContinuationBlock(ctx, block, generation.NativeSessionID, snapshot.ID, at)
			require.NoError(t, err)
			require.True(t, resolved)
		})
	}
}
