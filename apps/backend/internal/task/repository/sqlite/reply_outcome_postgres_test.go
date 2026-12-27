package sqlite

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

var errTurnPatchNotApplied = errors.New("turn metadata patch was not applied")

// openReplyOutcomePostgresRepo keeps several pooled connections so a held
// session lock is exercised across connections rather than serialized by the
// test pool.
func openReplyOutcomePostgresRepo(t *testing.T) *Repository {
	t.Helper()
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	db.SetMaxOpenConns(4)
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	return repo
}

// TestCompleteTurnWithOutcomeSerializesOnSessionTurnLock verifies the
// non-receipt writer participates in the same PostgreSQL session turn-write
// authority as the receipt writer and PatchTurnMetadata. A held lock must block
// completion rather than letting it reread and overwrite a prior decision.
func TestCompleteTurnWithOutcomeSerializesOnSessionTurnLock(t *testing.T) {
	repo := openReplyOutcomePostgresRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	const (
		taskID    = "task-reply-outcome-lock"
		sessionID = "session-reply-outcome-lock"
		turnID    = "turn-reply-outcome-lock"
	)
	seedPostgresSession(t, repo, taskID, sessionID, turnID, time.Now().UTC())
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "message-reply-outcome-lock", TaskSessionID: sessionID, TaskID: taskID,
		TurnID: turnID, AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
		Content: "Summarize the changes",
	}))

	blocker, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, lockSessionTurnWrites(ctx, blocker, repo.db.DriverName(), sessionID))

	done := make(chan error, 1)
	go func() {
		_, completeErr := repo.CompleteTurnWithOutcome(ctx, turnID, models.TurnCompletionRequest{
			ReplyDisposition: streams.ReplyDispositionCompleted,
		})
		done <- completeErr
	}()
	select {
	case err := <-done:
		t.Fatalf("completion did not wait for the session turn-write lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, blocker.Rollback())
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("completion did not proceed after the lock was released")
	}

	stored, err := repo.GetTurn(ctx, turnID)
	require.NoError(t, err)
	require.Equal(t, "empty", stored.Metadata["reply_outcome"])
}

// TestCompleteTurnWithOutcomeConcurrentRetryPreservesDecisionAndPatch covers
// two duplicate completions racing with each other and a metadata patch. Both
// completions must observe the same committed decision, and the patch must
// survive the completion's full-metadata write.
func TestCompleteTurnWithOutcomeConcurrentRetryPreservesDecisionAndPatch(t *testing.T) {
	repo := openReplyOutcomePostgresRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	const (
		taskID    = "task-reply-outcome-retry"
		sessionID = "session-reply-outcome-retry"
		turnID    = "turn-reply-outcome-retry"
	)
	seedPostgresSession(t, repo, taskID, sessionID, turnID, time.Now().UTC())
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "message-reply-outcome-retry", TaskSessionID: sessionID, TaskID: taskID,
		TurnID: turnID, AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
		Content: "Summarize the changes",
	}))

	type completion struct {
		outcome string
		err     error
	}
	results := make(chan completion, 2)
	patchResult := make(chan error, 1)
	var start sync.WaitGroup
	start.Add(1)
	for _, disposition := range []streams.ReplyDisposition{
		streams.ReplyDispositionCompleted,
		streams.ReplyDispositionContentFiltered,
	} {
		disposition := disposition
		go func() {
			start.Wait()
			result, err := repo.CompleteTurnWithOutcome(ctx, turnID, models.TurnCompletionRequest{
				ReplyDisposition: disposition,
			})
			results <- completion{outcome: result.ReplyOutcome, err: err}
		}()
	}
	go func() {
		start.Wait()
		updated, _, err := repo.PatchTurnMetadata(ctx, sessionID, turnID, map[string]interface{}{
			"patched": "keep-me",
		})
		if err == nil && !updated {
			err = errTurnPatchNotApplied
		}
		patchResult <- err
	}()
	start.Done()

	first := <-results
	second := <-results
	require.NoError(t, first.err)
	require.NoError(t, second.err)
	require.NoError(t, <-patchResult)
	require.Equal(t, first.outcome, second.outcome,
		"duplicate completion observed different terminal decisions")
	stored, err := repo.GetTurn(ctx, turnID)
	require.NoError(t, err)
	require.Equal(t, first.outcome, stored.Metadata["reply_outcome"])
	require.Equal(t, "keep-me", stored.Metadata["patched"])
}
