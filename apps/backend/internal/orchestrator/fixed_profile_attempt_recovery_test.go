package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFixedProfileAttemptPassthroughSendsOnce(t *testing.T) {
	ctx := context.Background()
	f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
	session := f.waiting(t, "pty")
	_, err := f.retry(session.ID)
	require.NoError(t, err)

	claim, err := f.svc.admitPassthroughFixedProfile(ctx, session.ID)
	require.NoError(t, err)
	require.NotNil(t, claim)
	_, err = f.svc.admitPassthroughFixedProfile(ctx, session.ID)
	assert.True(t, isFixedProfileSuspendedError(err), "got %v", err)
}

// A workflow transition moves a session out of CREATED before admission.
func TestFixedProfileWaitMarksUnlaunchedSessionAfterTransition(t *testing.T) {
	f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
	session := f.waiting(t, "transitioned")

	wait := fixedProfileWaitOf(session)

	require.NotNil(t, wait)
	assert.Equal(t, true, wait[waitNeverStartedKey])
}

func TestFixedProfileAttemptRestoresWaitAfterRestart(t *testing.T) {
	ctx := context.Background()
	f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
	session := f.waiting(t, "restarted")
	_, err := f.retry(session.ID)
	require.NoError(t, err)
	f.svc.resumeFixedProfileWaits(ctx)
	require.Nil(t, fixedProfileWaitOf(loadWaitSession(t, f.repo, session.ID)), "a live permit keeps the notice closed")

	f.svc.dropFixedProfileAttempt(session.ID) // a restart discards permits
	f.svc.resumeFixedProfileWaits(ctx)

	restored := loadWaitSession(t, f.repo, session.ID)
	assert.NotNil(t, fixedProfileWaitOf(restored))
	assert.Equal(t, models.TaskSessionStateWaitingForInput, restored.State)
}

func TestFixedProfileAttemptDropsOnlyTheSettledTurn(t *testing.T) {
	f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
	session := f.waiting(t, "reclaimed")
	_, err := f.retry(session.ID)
	require.NoError(t, err)
	require.NoError(t, f.admit(t, session.ID))
	f.svc.bindFixedProfileAttempt(session.ID, "later-turn")

	f.svc.dropSettledFixedProfileAttempt(session.ID, "earlier-turn")
	_, kept := f.svc.fixedAttempts.get(session.ID)
	assert.True(t, kept)
	f.svc.dropSettledFixedProfileAttempt(session.ID, "later-turn")
	_, kept = f.svc.fixedAttempts.get(session.ID)
	assert.False(t, kept)
}
