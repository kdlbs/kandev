package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func TestReplyOutcomeReceipt(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	const (
		taskID    = "task-reply-outcome"
		sessionID = "session-reply-outcome"
		turnID    = "turn-reply-outcome"
	)
	seedForMsgTest(t, repo, taskID, sessionID, turnID)
	insertAgentMsg(t, repo, "message-reply-prompt", sessionID, turnID, "user", "Summarize the changes", time.Now().UTC())

	receipt, err := repo.CompleteTurnWithConversationReceiptAndOutcome(ctx, turnID, models.TurnCompletionRequest{
		ReplyDisposition: streams.ReplyDispositionCompleted,
	})
	if err != nil {
		t.Fatalf("complete turn: %v", err)
	}
	if len(receipt.Operations) != 1 || receipt.Operations[0].Turn == nil {
		t.Fatalf("receipt operations = %#v", receipt.Operations)
	}
	operation := receipt.Operations[0]
	if operation.HadOutput == nil || *operation.HadOutput {
		t.Fatalf("receipt had_output = %v, want false", operation.HadOutput)
	}
	if got := operation.Turn.Metadata["reply_outcome"]; got != "empty" {
		t.Fatalf("receipt reply_outcome = %#v, want empty", got)
	}
	if operation.Turn.CompletedAt == nil {
		t.Fatal("receipt turn was not completed")
	}
	firstRevision := receipt.Revision

	// A duplicate completion must preserve the first terminal decision, even
	// when later evidence claims a different outcome.
	retry, err := repo.CompleteTurnWithConversationReceiptAndOutcome(ctx, turnID, models.TurnCompletionRequest{
		ReplyDisposition: streams.ReplyDispositionContentFiltered,
	})
	if err != nil {
		t.Fatalf("retry complete turn: %v", err)
	}
	if retry.Revision <= firstRevision {
		t.Fatalf("retry revision = %d, want greater than %d", retry.Revision, firstRevision)
	}
	if got := retry.Operations[0].Turn.Metadata["reply_outcome"]; got != "empty" {
		t.Fatalf("retry replaced first decision with %#v", got)
	}

	stored, err := repo.GetTurn(ctx, turnID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if got := stored.Metadata["reply_outcome"]; got != "empty" {
		t.Fatalf("stored reply_outcome = %#v, want empty", got)
	}
}

func TestReplyOutcomeReceiptExcludesCancellation(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	const (
		taskID    = "task-reply-excluded"
		sessionID = "session-reply-excluded"
		turnID    = "turn-reply-excluded"
	)
	seedForMsgTest(t, repo, taskID, sessionID, turnID)
	insertAgentMsg(t, repo, "message-reply-prompt", sessionID, turnID, "user", "Cancel me", time.Now().UTC())

	receipt, err := repo.CompleteTurnWithConversationReceiptAndOutcome(ctx, turnID, models.TurnCompletionRequest{
		ReplyDisposition: streams.ReplyDispositionExcluded,
	})
	if err != nil {
		t.Fatalf("complete turn: %v", err)
	}
	if got := receipt.Operations[0].Turn.Metadata["reply_outcome"]; got != "none" {
		t.Fatalf("reply_outcome = %#v, want none", got)
	}
}

func TestReplyOutcomeReceiptValidatesConfigurationResult(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	const (
		taskID    = "task-reply-receipt"
		sessionID = "session-reply-receipt"
		turnID    = "turn-reply-receipt"
	)
	seedForMsgTest(t, repo, taskID, sessionID, turnID)
	insertAgentMsg(t, repo, "message-reply-prompt", sessionID, turnID, "user", "/model Mock Smart", time.Now().UTC())

	result := &streams.ConfigurationCommandResult{
		Status: "applied", ConfigID: "model", Requested: "Mock Smart", Effective: "Mock Smart", Confirmed: true,
	}
	receipt, err := repo.CompleteTurnWithConversationReceiptAndOutcome(ctx, turnID, models.TurnCompletionRequest{
		ReplyDisposition:    streams.ReplyDispositionCompleted,
		ConfigurationResult: result,
	})
	if err != nil {
		t.Fatalf("complete turn: %v", err)
	}
	operation := receipt.Operations[0]
	if got := operation.Turn.Metadata["reply_outcome"]; got != "none" {
		t.Fatalf("reply_outcome = %#v, want none for a validated receipt", got)
	}
	if operation.ConfigurationCommandResult == nil || *operation.ConfigurationCommandResult != *result {
		t.Fatalf("receipt configuration result = %#v, want %+v", operation.ConfigurationCommandResult, result)
	}
}

func TestCompleteTurnWithOutcomeWithoutReceipt(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	const (
		taskID    = "task-reply-no-receipt"
		sessionID = "session-reply-no-receipt"
		turnID    = "turn-reply-no-receipt"
	)
	seedForMsgTest(t, repo, taskID, sessionID, turnID)
	insertAgentMsg(t, repo, "message-reply-prompt", sessionID, turnID, "user", "hello", time.Now().UTC())

	result, err := repo.CompleteTurnWithOutcome(ctx, turnID, models.TurnCompletionRequest{
		ReplyDisposition: streams.ReplyDispositionContentFiltered,
	})
	if err != nil {
		t.Fatalf("CompleteTurnWithOutcome: %v", err)
	}
	if result.ReplyOutcome != "content_filtered" || result.HadOutput {
		t.Fatalf("result = %+v, want content_filtered without output", result)
	}
	stored, err := repo.GetTurn(ctx, turnID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if got := stored.Metadata["reply_outcome"]; got != "content_filtered" {
		t.Fatalf("stored reply_outcome = %#v, want content_filtered", got)
	}
	if stored.CompletedAt == nil {
		t.Fatal("turn was not marked complete")
	}
}

func TestCompleteTurnWithOutcomePreservesPatchedMetadata(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	const (
		taskID    = "task-reply-patched"
		sessionID = "session-reply-patched"
		turnID    = "turn-reply-patched"
	)
	seedForMsgTest(t, repo, taskID, sessionID, turnID)
	insertAgentMsg(t, repo, "message-reply-prompt", sessionID, turnID, "user", "hello", time.Now().UTC())
	updated, _, err := repo.PatchTurnMetadata(ctx, sessionID, turnID, map[string]interface{}{"patched": "keep-me"})
	if err != nil || !updated {
		t.Fatalf("PatchTurnMetadata: updated=%v err=%v", updated, err)
	}
	if _, err := repo.CompleteTurnWithOutcome(ctx, turnID, models.TurnCompletionRequest{
		ReplyDisposition: streams.ReplyDispositionCompleted,
	}); err != nil {
		t.Fatalf("CompleteTurnWithOutcome: %v", err)
	}
	stored, err := repo.GetTurn(ctx, turnID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if got := stored.Metadata["patched"]; got != "keep-me" {
		t.Fatalf("patched metadata = %#v, want keep-me", got)
	}
	if got := stored.Metadata["reply_outcome"]; got != "empty" {
		t.Fatalf("reply_outcome = %#v, want empty", got)
	}
}

func TestCompleteTurnWithOutcomeMessageReadFailureLeavesTurnOpen(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	const (
		taskID    = "task-reply-read-failure"
		sessionID = "session-reply-read-failure"
		turnID    = "turn-reply-read-failure"
	)
	seedForMsgTest(t, repo, taskID, sessionID, turnID)
	if _, err := repo.db.ExecContext(ctx, `ALTER TABLE task_session_messages RENAME TO task_session_messages_unavailable`); err != nil {
		t.Fatalf("inject message read failure: %v", err)
	}
	if _, err := repo.CompleteTurnWithOutcome(ctx, turnID, models.TurnCompletionRequest{
		ReplyDisposition: streams.ReplyDispositionCompleted,
	}); err == nil {
		t.Fatal("CompleteTurnWithOutcome succeeded after the message read failed")
	}
	stored, err := repo.GetTurn(ctx, turnID)
	if err != nil {
		t.Fatalf("GetTurn: %v", err)
	}
	if stored.CompletedAt != nil {
		t.Fatal("turn was completed despite the failed message read")
	}
	if _, exists := stored.Metadata["reply_outcome"]; exists {
		t.Fatal("reply outcome was persisted from an uncertain message read")
	}
}
