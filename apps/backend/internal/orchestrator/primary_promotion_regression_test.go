package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

func TestPrimaryRecoveryStopUsesDurableRouteWhenProjectionIsStale(t *testing.T) {
	ctx := context.Background()
	const candidateID = "session-primary-stale-route-projection"
	svc, repo := newPrimaryPromotionFixture(t, "", &models.TaskSession{
		ID: candidateID, State: models.TaskSessionStateRunning,
		AgentProfileID: "profile-durable-route", RouteGeneration: 1, RouteState: routeStatusRetryWait,
	})
	require.NoError(t, repo.SaveRouteState(ctx, dynamicruntime.RouteState{
		SessionID: candidateID, LogicalProfileID: "profile-durable-route",
		Generation: 2, Status: dynamicRouteStatusActionRequired, UpdatedAt: time.Now().UTC(),
	}))

	stopPrimary(t, svc, repo)

	require.Equal(t, primaryStoppedID, primarySessionID(t, repo),
		"a stale session projection must not hide an operator action in the durable route")
}

type primaryBlockBeforeWriteRepo struct {
	Repository      *sqliterepo.Repository
	targetSessionID string
	blockOpened     bool
}

func (r *primaryBlockBeforeWriteRepo) SetSessionPrimaryIfAutomaticCandidate(
	ctx context.Context, taskID, sessionID string,
	activeOnly, allowRecoveryFallback, awaitingRecoveryAction bool,
) (bool, error) {
	if sessionID == r.targetSessionID && !r.blockOpened {
		session, err := r.Repository.GetTaskSession(ctx, sessionID)
		if err != nil {
			return false, err
		}
		err = r.Repository.UpsertSessionRecoveryBlock(ctx, &models.SessionRecoveryBlock{
			ID: "recovery-block-opened-before-primary-write", SessionID: sessionID,
			IncarnationID: session.QueueIncarnationID, Reason: "unknown_prompt_outcome",
			State: models.RecoveryBlockOpen,
		})
		if err != nil {
			return false, err
		}
		r.blockOpened = true
	}
	return r.Repository.SetSessionPrimaryIfAutomaticCandidate(
		ctx, taskID, sessionID, activeOnly, allowRecoveryFallback, awaitingRecoveryAction,
	)
}

func TestPrimaryRecoveryStopRechecksEligibilityAtPrimaryWrite(t *testing.T) {
	const candidateID = "session-primary-new-recovery-block"
	svc, repo := newPrimaryPromotionFixture(t, "", &models.TaskSession{
		ID: candidateID, State: models.TaskSessionStateRunning,
	})
	writeRepo := &primaryBlockBeforeWriteRepo{Repository: repo, targetSessionID: candidateID}
	svc.repo = newRepoDouble(writeRepo)

	stopPrimary(t, svc, repo)

	require.True(t, writeRepo.blockOpened, "the recovery block must open after ranking")
	require.Equal(t, primaryStoppedID, primarySessionID(t, repo),
		"automatic promotion must not outrun a recovery block committed before the role write")
}

func TestPrimaryRemovalReranksWhenRecoveryBlockOpensBeforePrimaryWrite(t *testing.T) {
	const candidateID = "session-primary-removal-new-recovery-block"
	svc, repo := newPrimaryPromotionFixture(t, "",
		&models.TaskSession{ID: candidateID, State: models.TaskSessionStateRunning},
		&models.TaskSession{ID: "session-primary-removal-healthy", State: models.TaskSessionStateStarting},
	)
	writeRepo := &primaryBlockBeforeWriteRepo{Repository: repo, targetSessionID: candidateID}
	svc.repo = newRepoDouble(writeRepo)

	svc.promoteNextPrimaryAfterRemoval(context.Background(), primaryTaskID, primaryStoppedID)

	require.True(t, writeRepo.blockOpened, "the recovery block must open after ranking")
	require.Equal(t, "session-primary-removal-healthy", primarySessionID(t, repo),
		"removal promotion must rank a newly blocked session behind a healthy peer")
}

func TestPrimaryRemovalKeepsNewlyBlockedCandidateAsFallback(t *testing.T) {
	const candidateID = "session-primary-removal-recovery-fallback"
	svc, repo := newPrimaryPromotionFixture(t, "",
		&models.TaskSession{ID: candidateID, State: models.TaskSessionStateRunning},
	)
	writeRepo := &primaryBlockBeforeWriteRepo{Repository: repo, targetSessionID: candidateID}
	svc.repo = newRepoDouble(writeRepo)

	svc.promoteNextPrimaryAfterRemoval(context.Background(), primaryTaskID, primaryStoppedID)

	require.True(t, writeRepo.blockOpened, "the recovery block must open after ranking")
	require.Equal(t, candidateID, primarySessionID(t, repo),
		"removal may re-rank the candidate as its final recovery fallback")
}
