package orchestrator

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	wfrepo "github.com/kandev/kandev/internal/workflow/repository"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestWorkflowOwner(t *testing.T) {
	t.Run("owner-1", func(t *testing.T) {
		ctx := context.Background()
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		configureReviewDestination(t, fixture, "step-review", "Review the change.")
		entry := workflowOwnerEntry(t, fixture.repo, "t1")
		require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute,
			workflowOwnerRoute("t1", "step-a", "session-a", entry, 1)))
		workflowOwnerPeer(t, fixture.repo, "session-peer")

		_, claimed, err := fixture.repo.ClaimStepCompletionSignal(ctx, "t1", "session-peer", models.PendingStepCompletionSignal{
			StepID: "step-a", WorkflowStepTransitionID: &entry, Summary: "peer result",
		})
		require.ErrorIs(t, err, sqliterepo.ErrStepCompletionOwnerRequired)
		require.False(t, claimed)
		peer, err := fixture.repo.GetTaskSession(ctx, "session-peer")
		require.NoError(t, err)
		_, hasSignal := models.LoadPendingStepSignal(peer.Metadata)
		require.False(t, hasSignal)

		ownerTurn := &models.Turn{
			ID: "owner-turn", TaskID: "t1", TaskSessionID: "session-a",
			StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(),
		}
		_, err = fixture.repo.CreateTurnWithStepStamp(ctx, ownerTurn)
		require.NoError(t, err)
		ownerSignal, claimed, err := fixture.repo.ClaimStepCompletionSignal(ctx, "t1", "session-a", models.PendingStepCompletionSignal{
			StepID: "step-a", WorkflowStepTransitionID: &entry, SourceTurnID: ownerTurn.ID,
			WorkflowSessionOwnerEpoch: 1, Summary: "owner result",
		})
		require.NoError(t, err)
		require.True(t, claimed)
		duplicate, claimed, err := fixture.repo.ClaimStepCompletionSignal(ctx, "t1", "session-a", ownerSignal)
		require.NoError(t, err)
		require.False(t, claimed)
		require.Equal(t, ownerSignal.SignalID, duplicate.SignalID)
	})

	t.Run("owner-2", func(t *testing.T) {
		ctx := context.Background()
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		configureReviewDestination(t, fixture, "step-review", "Review the change.")
		fixture.stepGetter.steps["step-a"].AutoAdvanceRequiresSignal = false
		fixture.svc.initWorkflowEngine()
		entry := workflowOwnerEntry(t, fixture.repo, "t1")
		require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute,
			workflowOwnerRoute("t1", "step-a", "session-a", entry, 1)))
		peer := workflowOwnerPeer(t, fixture.repo, "session-peer")
		_, err := fixture.repo.CreateTurnWithStepStamp(ctx, &models.Turn{
			ID: "peer-turn", TaskID: "t1", TaskSessionID: peer.ID,
			StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(),
		})
		require.NoError(t, err)

		require.False(t, fixture.svc.processOnTurnCompleteViaEngine(ctx, "t1", peer),
			"an uncorrelated peer turn cannot complete a routed step whose signal gate is off")
		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID)
		require.Equal(t, v1.TaskStateInProgress, task.State)

		ownerTurn := &models.Turn{
			ID: "owner-turn", TaskID: "t1", TaskSessionID: fixture.current.ID,
			StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(),
		}
		_, err = fixture.repo.CreateTurnWithStepStamp(ctx, ownerTurn)
		require.NoError(t, err)
		ownerCtx := models.WithWorkflowCompletionTurnID(ctx, "t1", fixture.current.ID, ownerTurn.ID)
		task, err = fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		step := fixture.stepGetter.steps["step-a"]
		oldOwnerCtx, ownerAllowed := fixture.svc.withWorkflowSessionOwnerGuardForCompletion(ownerCtx, task, fixture.current, step)
		require.True(t, ownerAllowed)
		require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute,
			workflowOwnerRoute("t1", "step-a", "session-a", entry, 2)))
		applied, err := fixture.repo.UpdateTaskWithWorkflowStepAdmissionIfAtStep(oldOwnerCtx, task, "step-a", "step-review", 0)
		require.NoError(t, err)
		require.False(t, applied, "a route replacement between evaluation and commit invalidates the old owner epoch")
		task, err = fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID)
		require.False(t, fixture.svc.processOnTurnCompleteViaEngine(ownerCtx, "t1", fixture.current),
			"a turn started under the previous owner epoch cannot advance after same-session rerouting")
		nextOwnerTurn := &models.Turn{
			ID: "owner-turn-next", TaskID: "t1", TaskSessionID: fixture.current.ID,
			StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(),
		}
		_, err = fixture.repo.CreateTurnWithStepStamp(ctx, nextOwnerTurn)
		require.NoError(t, err)
		ownerEpoch, validOwnerEpoch := models.WorkflowSessionOwnerEpochFromAny(
			nextOwnerTurn.Metadata[models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart],
		)
		require.True(t, validOwnerEpoch)
		require.Equal(t, uint64(2), ownerEpoch)
		nextOwnerCtx := models.WithWorkflowCompletionTurnID(ctx, "t1", fixture.current.ID, nextOwnerTurn.ID)
		nextSession, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
		require.NoError(t, err)
		lastConsumed, hasConsumed := fixture.svc.turnCompletionConsumedGeneration.Load(nextSession.ID)
		require.True(t, hasConsumed, "the rejected stale-owner completion records its session generation")
		require.True(t, nextSession.UpdatedAt.After(lastConsumed.(time.Time)),
			"a new owner turn must advance the session generation: consumed=%s next=%s",
			lastConsumed.(time.Time).Format(time.RFC3339Nano), nextSession.UpdatedAt.Format(time.RFC3339Nano))
		latestTurn, err := fixture.repo.GetLatestTurnBySessionID(ctx, nextSession.ID)
		require.NoError(t, err)
		require.Equal(t, nextOwnerTurn.ID, latestTurn.ID, "the epoch 2 turn is the latest committed owner turn")
		persistedOwnerEpoch, validPersistedOwnerEpoch := models.WorkflowSessionOwnerEpochFromAny(
			latestTurn.Metadata[models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart],
		)
		require.True(t, validPersistedOwnerEpoch)
		require.Equal(t, uint64(2), persistedOwnerEpoch)

		require.True(t, fixture.svc.processOnTurnCompleteViaEngine(nextOwnerCtx, "t1", nextSession),
			"the committed recipient's correlated turn can complete the routed step")
		task, err = fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, "step-review", task.WorkflowStepID)
	})
}

func workflowOwnerEntry(t *testing.T, repo *sqliterepo.Repository, taskID string) int64 {
	t.Helper()
	_, _, entry, err := repo.GetTaskWorkflowStepEntry(t.Context(), taskID)
	require.NoError(t, err)
	require.Positive(t, entry)
	return entry
}

func persistTestWorkflowSteps(t testing.TB, repo *sqliterepo.Repository, steps ...*wfmodels.WorkflowStep) {
	t.Helper()
	workflowRepo, err := wfrepo.NewWithDB(repo.DBX(), repo.DBX(), nil)
	require.NoError(t, err)
	for _, step := range steps {
		persisted := *step
		require.NoError(t, workflowRepo.CreateStep(t.Context(), &persisted))
	}
}

func workflowOwnerRoute(taskID, stepID, sessionID string, entryID int64, epoch uint64) models.WorkflowSessionRoute {
	entryIdentity := workflowOwnerEntryIdentity(entryID)
	return models.WorkflowSessionRoute{
		OperationID:   "workflow-session:" + taskID + ":" + stepID + ":" + entryIdentity,
		EntryIdentity: entryIdentity, DestinationStepID: stepID, TargetKind: workflowSessionRouteTargetProfile,
		DestinationID: sessionID, OwnerEpoch: epoch, OwnerEntryID: entryID, OwnerEntryIDSet: true,
		Phase: workflowSessionRouteCommitted,
	}
}

func workflowOwnerEntryIdentity(entryID int64) string {
	return "entry:" + formatWorkflowOwnerEntryID(entryID)
}

func formatWorkflowOwnerEntryID(entryID int64) string {
	return fmt.Sprintf("%020d", entryID)
}

func workflowOwnerPeer(t *testing.T, repo *sqliterepo.Repository, sessionID string) *models.TaskSession {
	t.Helper()
	now := time.Now().UTC()
	peer := &models.TaskSession{
		ID: sessionID, TaskID: "t1", AgentProfileID: "profile-a", ExecutorID: "exec-local",
		ExecutorProfileID: "ep1", TaskEnvironmentID: "env-1", State: models.TaskSessionStateRunning,
		StartedAt: now, UpdatedAt: now,
	}
	require.NoError(t, repo.CreateTaskSession(t.Context(), peer))
	return peer
}
