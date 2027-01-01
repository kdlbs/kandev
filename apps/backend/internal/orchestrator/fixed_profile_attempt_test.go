package orchestrator

import (
	"context"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamic "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type attemptFixture struct {
	svc      *Service
	repo     *sqliterepo.Repository
	resolver *agentruntime.ProfileExecutionResolver
}

type stubActiveTurn struct{ TurnService }

func (*stubActiveTurn) GetActiveTurn(context.Context, string) (*models.Turn, error) { return nil, nil }

type stubOpenTurn struct{ TurnService }

func (*stubOpenTurn) GetActiveTurn(context.Context, string) (*models.Turn, error) {
	return &models.Turn{ID: "queued-message-turn"}, nil
}

func newAttemptFixture(t *testing.T, code routingerr.Code) attemptFixture {
	t.Helper()
	svc, _, repo := capacityTestService(t, 4)
	useCountingCapacityManager(t, svc, repo)
	resolver := newExplicitOnlyProfileExecutionResolver(t, waitProfileID)
	svc.SetProfileExecutionResolver(resolver)
	fixture := attemptFixture{svc: svc, repo: repo, resolver: resolver}
	fixture.limit(code)
	return fixture
}

func (f attemptFixture) limit(code routingerr.Code) {
	failure := &routingerr.Error{Code: code, Confidence: routingerr.ConfHigh}
	if !routingerr.HoldsUntilRelease(code) {
		reset := time.Now().Add(time.Hour)
		failure.ResetHint = &reset
	}
	f.resolver.RecordFixedProfileFailure(context.Background(), waitProfileID,
		dynamic.ResourceKey(dynamic.ScopeProfile, waitProfileID), failure)
}

// waiting returns a session whose wait is recorded, like a drain or refusal leaves it.
func (f attemptFixture) waiting(t *testing.T, id string) *models.TaskSession {
	t.Helper()
	session := seedWaitSession(t, f.repo, id, models.TaskSessionStateWaitingForInput, "")
	require.True(t, f.svc.queueDrainBlockedByFixedProfile(context.Background(), session.ID))
	return loadWaitSession(t, f.repo, session.ID)
}

func (f attemptFixture) retry(sessionID string) (*RouteActionResult, error) {
	return f.svc.ApplyRouteAction(context.Background(), RouteActionRequest{SessionID: sessionID, Action: RouteActionRetry})
}

func (f attemptFixture) admit(t *testing.T, sessionID string) error {
	t.Helper()
	_, err := f.svc.admitFixedSessionPrompt(context.Background(), loadWaitSession(t, f.repo, sessionID))
	return err
}

func TestFixedProfileAttemptPermitsOneTurn(t *testing.T) {
	f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
	first := f.waiting(t, "first")
	second := f.waiting(t, "second")

	for range 2 {
		result, err := f.retry(first.ID)
		require.NoError(t, err)
		assert.Equal(t, "ready", result.State)
		assert.Zero(t, result.RouteGeneration)
	}
	assert.Nil(t, loadWaitSession(t, f.repo, first.ID).Metadata[fixedProfileWaitMetadataKey])
	assert.False(t, f.svc.queueDrainBlockedByFixedProfile(context.Background(), first.ID), "a drain does not use the permit")

	require.NoError(t, f.admit(t, first.ID))
	assert.True(t, isFixedProfileSuspendedError(f.admit(t, first.ID)), "one permit sends one prompt")
	assert.True(t, f.svc.queueDrainBlockedByFixedProfile(context.Background(), first.ID))
	assert.True(t, isFixedProfileSuspendedError(f.admit(t, second.ID)))
}

func TestFixedProfileAttemptRefusals(t *testing.T) {
	t.Run("account hold", func(t *testing.T) {
		f := newAttemptFixture(t, routingerr.CodeAccountBlocked)
		session := f.waiting(t, "held")
		_, err := f.retry(session.ID)
		assert.ErrorIs(t, err, ErrFixedProfileHeld)
		assert.Error(t, f.admit(t, session.ID))
	})
	t.Run("view only", func(t *testing.T) {
		f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
		session := f.waiting(t, "viewer")
		denied := assert.AnError
		f.svc.SetSessionPromptChecker(func(context.Context, string) error { return denied })
		_, err := f.retry(session.ID)
		assert.ErrorIs(t, err, denied)
		assert.Error(t, f.admit(t, session.ID))
	})
	t.Run("feature off", func(t *testing.T) {
		f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
		session := f.waiting(t, "off")
		f.resolver.SetEnabled(false)
		_, err := f.retry(session.ID)
		assert.ErrorIs(t, err, ErrRouteActionRequiresDynamicProfile)
	})
}

// A message sent during a wait leaves its turn open until it is delivered.
func TestFixedProfileAttemptTurnState(t *testing.T) {
	ctx := context.Background()
	for state, refused := range map[models.TaskSessionState]bool{
		models.TaskSessionStateWaitingForInput: false,
		models.TaskSessionStateRunning:         true,
		models.TaskSessionStateStarting:        true,
	} {
		t.Run(string(state), func(t *testing.T) {
			f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
			session := f.waiting(t, "open-turn")
			f.svc.turnService = &stubOpenTurn{}
			require.NoError(t, f.repo.UpdateTaskSessionState(ctx, session.ID, state, ""))

			_, err := f.retry(session.ID)

			if refused {
				assert.ErrorIs(t, err, ErrRouteActionActiveTurn)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestFixedProfileAttemptOutcomes(t *testing.T) {
	ctx := context.Background()
	key := dynamic.ResourceKey(dynamic.ScopeProfile, waitProfileID)
	granted := func(t *testing.T) (attemptFixture, *models.TaskSession, *models.TaskSession) {
		f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
		first := f.waiting(t, "first")
		second := f.waiting(t, "second")
		_, err := f.retry(first.ID)
		require.NoError(t, err)
		require.NoError(t, f.admit(t, first.ID))
		f.svc.bindFixedProfileAttempt(first.ID, "turn-1")
		return f, first, second
	}

	t.Run("clean bound turn releases every session", func(t *testing.T) {
		f, first, second := granted(t)
		settle := f.svc.settleCleanFixedProfileAttempt(first.ID, "turn-1", key)
		settle(true)
		assert.NoError(t, f.admit(t, second.ID))
	})
	t.Run("another turn proves nothing", func(t *testing.T) {
		f, first, second := granted(t)
		f.svc.settleCleanFixedProfileAttempt(first.ID, "turn-0", key)(true)
		assert.Error(t, f.admit(t, second.ID))
	})
	t.Run("unsettled completion keeps the permit for its turn", func(t *testing.T) {
		f, first, second := granted(t)
		f.svc.settleCleanFixedProfileAttempt(first.ID, "turn-1", key)(false)
		assert.Error(t, f.admit(t, second.ID))
		f.svc.settleCleanFixedProfileAttempt(first.ID, "turn-1", key)(true)
		assert.NoError(t, f.admit(t, second.ID))
	})
	t.Run("a new limit invalidates the proof", func(t *testing.T) {
		f, first, second := granted(t)
		f.limit(routingerr.CodeQuotaLimited)
		f.svc.settleCleanFixedProfileAttempt(first.ID, "turn-1", key)(true)
		assert.Error(t, f.admit(t, second.ID))
	})
	t.Run("a turn that ends otherwise shows the wait again", func(t *testing.T) {
		f, first, second := granted(t)
		f.svc.turnService = &stubActiveTurn{}
		f.svc.reconcileFixedProfileAttempts(ctx)
		assert.NotNil(t, loadWaitSession(t, f.repo, first.ID).Metadata[fixedProfileWaitMetadataKey])
		assert.Error(t, f.admit(t, first.ID))
		assert.Error(t, f.admit(t, second.ID))
	})
	t.Run("a failure before dispatch keeps the permit", func(t *testing.T) {
		f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
		session := f.waiting(t, "returned")
		_, err := f.retry(session.ID)
		require.NoError(t, err)
		require.NoError(t, f.admit(t, session.ID))
		f.svc.returnFixedProfileAttempt(session.ID)
		assert.NoError(t, f.admit(t, session.ID))
	})
}
