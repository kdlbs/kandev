package sqlite

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWorkflowOwner(t *testing.T) {
	t.Run("owner-1", func(t *testing.T) {
		repo := newTurnStepStampTestRepo(t)
		seedTurnStepStampSession(t, repo, "task", "step-a", "session-owner")
		createWorkflowOwnerSession(t, repo, "task", "session-peer")
		entry := workflowOwnerSQLiteEntry(t, repo, "task")
		require.NoError(t, repo.SetTaskMetadataKey(t.Context(), "task", models.MetaKeyWorkflowSessionRoute,
			workflowOwnerSQLiteRoute("task", "step-a", "session-owner", entry, 1)))

		_, claimed, err := repo.ClaimStepCompletionSignal(t.Context(), "task", "session-peer", models.PendingStepCompletionSignal{
			StepID: "step-a", WorkflowStepTransitionID: &entry, Summary: "peer result",
		})
		require.ErrorIs(t, err, ErrStepCompletionOwnerRequired)
		require.False(t, claimed)
		peer, err := repo.GetTaskSession(t.Context(), "session-peer")
		require.NoError(t, err)
		_, hasSignal := models.LoadPendingStepSignal(peer.Metadata)
		require.False(t, hasSignal)

		turn := &models.Turn{ID: "owner-turn", TaskID: "task", TaskSessionID: "session-owner", StartedAt: time.Now().UTC()}
		_, err = repo.CreateTurnWithStepStamp(t.Context(), turn)
		require.NoError(t, err)
		signal := models.PendingStepCompletionSignal{
			StepID: "step-a", WorkflowStepTransitionID: &entry, SourceTurnID: turn.ID,
			WorkflowSessionOwnerEpoch: 1, Summary: "owner result",
		}
		accepted, claimed, err := repo.ClaimStepCompletionSignal(t.Context(), "task", "session-owner", signal)
		require.NoError(t, err)
		require.True(t, claimed)
		duplicate, claimed, err := repo.ClaimStepCompletionSignal(t.Context(), "task", "session-owner", accepted)
		require.NoError(t, err)
		require.False(t, claimed)
		require.Equal(t, accepted.SignalID, duplicate.SignalID)
	})

	t.Run("owner-2", func(t *testing.T) {
		repo := newTurnStepStampTestRepo(t)
		seedTurnStepStampSession(t, repo, "task", "step-a", "session-owner")
		entry := workflowOwnerSQLiteEntry(t, repo, "task")
		require.NoError(t, repo.SetTaskMetadataKey(t.Context(), "task", models.MetaKeyWorkflowSessionRoute,
			workflowOwnerSQLiteRoute("task", "step-a", "session-owner", entry, 1)))
		turn := &models.Turn{ID: "owner-turn", TaskID: "task", TaskSessionID: "session-owner", StartedAt: time.Now().UTC()}
		_, err := repo.CreateTurnWithStepStamp(t.Context(), turn)
		require.NoError(t, err)
		ownerEpoch, valid := models.WorkflowSessionOwnerEpochFromAny(turn.Metadata[models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart])
		require.True(t, valid)
		require.EqualValues(t, 1, ownerEpoch)

		task, err := repo.GetTask(t.Context(), "task")
		require.NoError(t, err)
		oldCtx := workflowOwnerSQLiteGuard(t.Context(), entry, 1, "session-owner", turn.ID)
		require.NoError(t, repo.SetTaskMetadataKey(t.Context(), "task", models.MetaKeyWorkflowSessionRoute,
			workflowOwnerSQLiteRoute("task", "step-a", "session-owner", entry, 2)))
		applied, err := repo.UpdateTaskWithWorkflowStepAdmissionIfAtStep(oldCtx, task, "step-a", "step-b", 0)
		require.NoError(t, err)
		require.False(t, applied, "route replacement invalidates the previously observed owner epoch")

		task, err = repo.GetTask(t.Context(), "task")
		require.NoError(t, err)
		nextTurn := &models.Turn{ID: "owner-turn-next", TaskID: "task", TaskSessionID: "session-owner", StartedAt: time.Now().UTC()}
		_, err = repo.CreateTurnWithStepStamp(t.Context(), nextTurn)
		require.NoError(t, err)
		newCtx := workflowOwnerSQLiteGuard(t.Context(), entry, 2, "session-owner", nextTurn.ID)
		applied, err = repo.UpdateTaskWithWorkflowStepAdmissionIfAtStep(newCtx, task, "step-a", "step-b", 0)
		require.NoError(t, err)
		require.True(t, applied, "the committed recipient can advance with the current owner epoch")
	})
}

func workflowOwnerSQLiteEntry(t *testing.T, repo *Repository, taskID string) int64 {
	t.Helper()
	_, _, entry, err := repo.GetTaskWorkflowStepEntry(t.Context(), taskID)
	require.NoError(t, err)
	return entry
}

func createWorkflowOwnerSession(t *testing.T, repo *Repository, taskID, sessionID string) {
	t.Helper()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTaskSession(t.Context(), &models.TaskSession{
		ID: sessionID, TaskID: taskID, State: models.TaskSessionStateRunning, StartedAt: now, UpdatedAt: now,
	}))
}

func workflowOwnerSQLiteRoute(taskID, stepID, sessionID string, entryID int64, epoch uint64) models.WorkflowSessionRoute {
	entry := workflowOwnerSQLiteEntryIdentity(entryID)
	return models.WorkflowSessionRoute{
		OperationID:   "workflow-session:" + taskID + ":" + stepID + ":" + entry,
		EntryIdentity: entry, DestinationStepID: stepID, TargetKind: "profile", DestinationID: sessionID,
		OwnerEpoch: epoch, OwnerEntryID: entryID, OwnerEntryIDSet: true, Phase: "committed",
	}
}

func workflowOwnerSQLiteEntryIdentity(entryID int64) string {
	return "entry:" + fmt.Sprintf("%020d", entryID)
}

func workflowOwnerSQLiteGuard(ctx context.Context, entryID int64, epoch uint64, sessionID, turnID string) context.Context {
	ctx = models.WithWorkflowStepTransitionGuard(ctx, "task", "step-a", entryID)
	return models.WithWorkflowSessionOwnerGuard(ctx, "task", "step-a", models.WorkflowSessionOwnerGuard{
		EntryID: entryID, OwnerEpoch: epoch, SessionID: sessionID, TurnID: turnID,
	})
}
