package handlers

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestStepCompleteHeldTurn(t *testing.T) {
	runHeldTurnCompletionChecks(t)
}

func TestHeldTurnHasNoAuthority(t *testing.T) {
	runHeldTurnCompletionChecks(t)
}

func runHeldTurnCompletionChecks(t *testing.T) {
	t.Helper()
	f := newSelfStartedFixture(t)
	_, err := f.repo.DB().Exec(`UPDATE task_session_turns SET completed_at = NULL WHERE id = ?`, selfStartedPrompt)
	require.NoError(t, err)
	createStepCompleteRecoveryTurn(t, f.repo, "held-turn", "task", "session")
	require.NoError(t, f.repo.CreateMessage(t.Context(), &models.Message{
		ID: "held-prompt-message", TaskSessionID: "session", TaskID: "task", TurnID: "held-turn",
		AuthorType: models.MessageAuthorUser, Content: "held step prompt", CreatedAt: time.Now().UTC(),
	}))
	require.NoError(t, f.svc.MarkTurnLifecycleOnlyAndComplete(t.Context(), "session", "held-turn", "unsupported"))

	held, err := f.repo.GetTurn(t.Context(), "held-turn")
	require.NoError(t, err)
	require.NotNil(t, held.CompletedAt)
	require.Equal(t, true, held.Metadata[models.TurnMetaKeyLifecycleOnly])
	require.Equal(t, "unsupported", held.Metadata[models.TurnMetaKeyWorkflowEndpointUnattachedReason])

	refused := f.signal(t, "session", "held-turn")
	require.Equal(t, "VALIDATION_ERROR", refused["code"])
	require.Contains(t, refused["message"], "cannot signal workflow completion")
	require.Equal(t, "stale", f.wait(t, "session", "held-turn")["status"])
	f.requireUntouched(t)

	accepted := f.signal(t, "session", selfStartedPrompt)
	require.Equal(t, true, accepted["accepted"], "the previous owner turn keeps its late-call rights: %v", accepted)
	session, err := f.repo.GetTaskSession(t.Context(), "session")
	require.NoError(t, err)
	signal, ok := models.LoadPendingStepSignal(session.Metadata)
	require.True(t, ok)
	require.Equal(t, selfStartedPrompt, signal.SourceTurnID)

	f = newSelfStartedFixture(t)
	createStepCompleteRecoveryTurn(t, f.repo, "held-turn", "task", "session")
	require.NoError(t, f.svc.MarkTurnLifecycleOnlyAndComplete(t.Context(), "session", "held-turn", "background_work"))
	createStepCompleteRecoveryTurn(t, f.repo, "send-now-turn", "task", "session")

	accepted = f.signal(t, "session", "send-now-turn")
	require.Equal(t, true, accepted["accepted"], "Send Now gets a fresh completion owner: %v", accepted)
	refused = f.signal(t, "session", "held-turn")
	require.Equal(t, "VALIDATION_ERROR", refused["code"])
	require.Contains(t, refused["message"], "Wait for the work to finish")
	session, err = f.repo.GetTaskSession(t.Context(), "session")
	require.NoError(t, err)
	signal, ok = models.LoadPendingStepSignal(session.Metadata)
	require.True(t, ok)
	require.Equal(t, "send-now-turn", signal.SourceTurnID)
}
