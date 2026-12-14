package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const newerLiveSessionID = "session-newer-live"

// newNewerLivePromotionFixture seeds the primary fixture session in
// primaryState, then a non-primary session started one minute later.
func newNewerLivePromotionFixture(
	t *testing.T, primaryState models.TaskSessionState, primaryError string, newer *models.TaskSession,
) (*Service, func() string) {
	t.Helper()
	svc, repo := newPrimaryPromotionFixture(t, "")
	ctx := context.Background()
	require.NoError(t, repo.UpdateTaskSessionState(ctx, primaryStoppedID, primaryState, primaryError))
	primary, err := repo.GetTaskSession(ctx, primaryStoppedID)
	require.NoError(t, err)
	newer.TaskID = primaryTaskID
	newer.StartedAt = primary.StartedAt.Add(time.Minute)
	newer.UpdatedAt = newer.StartedAt
	require.NoError(t, repo.CreateTaskSession(ctx, newer))
	return svc, func() string { return primarySessionID(t, repo) }
}

func liveNewerSession() *models.TaskSession {
	return &models.TaskSession{ID: newerLiveSessionID, State: models.TaskSessionStateWaitingForInput}
}

// @covers AC-TASKS-PRIMARY-SESSION-OWNERSHIP-001.5
func TestNewerLiveSessionReplacesDeadPrimary(t *testing.T) {
	cases := []struct {
		name  string
		state models.TaskSessionState
		error string
	}{
		{name: "completed", state: models.TaskSessionStateCompleted},
		{name: "failed", state: models.TaskSessionStateFailed},
		{name: "cancelled", state: models.TaskSessionStateCancelled},
		{name: "guarded", state: models.TaskSessionStateWaitingForInput,
			error: (&SessionRecoveryGuardError{Retryable: true}).Error()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, primary := newNewerLivePromotionFixture(t, tc.state, tc.error, liveNewerSession())
			svc.maybePromotePrimary(context.Background(), primaryTaskID, newerLiveSessionID,
				models.TaskSessionStateWaitingForInput)
			require.Equal(t, newerLiveSessionID, primary())
		})
	}
}

// @covers AC-TASKS-PRIMARY-SESSION-OWNERSHIP-001.2
func TestNewerLivePromotionPreservesUnacceptedPrimaryResumeOwnership(t *testing.T) {
	cases := []struct {
		name          string
		acceptAttempt bool
		wantPrimary   string
	}{
		{name: "unaccepted attempt keeps failed primary", wantPrimary: primaryStoppedID},
		{name: "accepted attempt allows promotion", acceptAttempt: true, wantPrimary: newerLiveSessionID},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, primary := newNewerLivePromotionFixture(t, models.TaskSessionStateFailed, "", liveNewerSession())
			attempt, started := svc.resumeAttemptStore().begin(ctx, primaryTaskID, primaryStoppedID)
			require.True(t, started)
			t.Cleanup(func() { attempt.finish(svc.resumeAttemptStore()) })
			if tc.acceptAttempt {
				require.True(t, svc.resumeAttemptStore().accept(attempt, "accepted-resume-execution"))
			}

			svc.maybePromotePrimary(ctx, primaryTaskID, newerLiveSessionID, models.TaskSessionStateWaitingForInput)

			require.Equal(t, tc.wantPrimary, primary())
		})
	}
}

// @covers AC-TASKS-PRIMARY-SESSION-OWNERSHIP-001.5
func TestNewerLiveSessionReplacesActionRequiredPrimary(t *testing.T) {
	svc, repo := newPrimaryPromotionFixture(t, "")
	ctx := context.Background()
	primary, err := repo.GetTaskSession(ctx, primaryStoppedID)
	require.NoError(t, err)
	primary.State = models.TaskSessionStateWaitingForInput
	primary.RouteState = dynamicRouteStatusActionRequired
	primary.RouteGeneration = 1
	require.NoError(t, repo.UpdateTaskSession(ctx, primary))
	newer := liveNewerSession()
	newer.TaskID = primaryTaskID
	newer.StartedAt = primary.StartedAt.Add(time.Minute)
	newer.UpdatedAt = newer.StartedAt
	require.NoError(t, repo.CreateTaskSession(ctx, newer))

	svc.maybePromotePrimary(ctx, primaryTaskID, newerLiveSessionID, models.TaskSessionStateRunning)
	require.Equal(t, newerLiveSessionID, primarySessionID(t, repo))
}

// @covers AC-TASKS-PRIMARY-SESSION-OWNERSHIP-001.5
func TestNewerLiveSessionKeepsHealthyPrimary(t *testing.T) {
	svc, primary := newNewerLivePromotionFixture(t, models.TaskSessionStateWaitingForInput, "", liveNewerSession())
	svc.maybePromotePrimary(context.Background(), primaryTaskID, newerLiveSessionID, models.TaskSessionStateRunning)
	require.Equal(t, primaryStoppedID, primary())
}

// @covers AC-TASKS-PRIMARY-SESSION-OWNERSHIP-001.5
func TestNewerLiveSessionPromotionRequiresHealthyLiveCandidate(t *testing.T) {
	cases := []struct {
		name     string
		session  *models.TaskSession
		newState models.TaskSessionState
	}{
		{name: "starting", newState: models.TaskSessionStateStarting,
			session: &models.TaskSession{ID: newerLiveSessionID, State: models.TaskSessionStateStarting}},
		{name: "errored", newState: models.TaskSessionStateWaitingForInput,
			session: &models.TaskSession{ID: newerLiveSessionID, State: models.TaskSessionStateWaitingForInput,
				ErrorMessage: "agent crashed"}},
		{name: "action-required", newState: models.TaskSessionStateWaitingForInput,
			session: &models.TaskSession{ID: newerLiveSessionID, State: models.TaskSessionStateWaitingForInput,
				RouteState: dynamicRouteStatusActionRequired, RouteGeneration: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, primary := newNewerLivePromotionFixture(t, models.TaskSessionStateFailed, "", tc.session)
			svc.maybePromotePrimary(context.Background(), primaryTaskID, newerLiveSessionID, tc.newState)
			require.Equal(t, primaryStoppedID, primary())
		})
	}
}

// @covers AC-TASKS-PRIMARY-SESSION-OWNERSHIP-001.5
func TestOlderLiveSessionDoesNotReplaceDeadPrimary(t *testing.T) {
	older := liveNewerSession()
	svc, repo := newPrimaryPromotionFixture(t, "")
	ctx := context.Background()
	require.NoError(t, repo.UpdateTaskSessionState(ctx, primaryStoppedID, models.TaskSessionStateFailed, ""))
	primary, err := repo.GetTaskSession(ctx, primaryStoppedID)
	require.NoError(t, err)
	older.TaskID = primaryTaskID
	older.StartedAt = primary.StartedAt.Add(-time.Minute)
	older.UpdatedAt = older.StartedAt
	require.NoError(t, repo.CreateTaskSession(ctx, older))

	svc.maybePromotePrimary(ctx, primaryTaskID, newerLiveSessionID, models.TaskSessionStateWaitingForInput)
	require.Equal(t, primaryStoppedID, primarySessionID(t, repo))
}
