package sqlite

import (
	"context"
	"maps"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/replyoutcome"
)

// CompleteTurnWithConversationReceiptAndOutcome completes a turn and records
// its reply outcome in the same transaction as the conversation receipt. The
// outcome is computed from the turn's persisted messages after pending tools
// settle, so the live event and the saved metadata agree.
func (r *Repository) CompleteTurnWithConversationReceiptAndOutcome(
	ctx context.Context,
	turnID string,
	request models.TurnCompletionRequest,
) (*models.ConversationMutationReceipt, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	turn, err := r.readConversationTurnTx(ctx, tx, turnID)
	if err != nil {
		return nil, err
	}
	base, err := r.prepareConversationMutation(ctx, tx, turn.TaskSessionID)
	if err != nil {
		return nil, err
	}
	result, err := r.applyTurnCompletionOutcomeTx(ctx, tx, turn, request)
	if err != nil {
		return nil, err
	}
	receipt := &models.ConversationMutationReceipt{}
	if err := r.populateConversationTurnReceipt(ctx, tx, receipt, base, turn, models.ConversationMutationUpsert); err != nil {
		return nil, err
	}
	applyCompletionOutcomeToReceipt(receipt, turnID, result)
	if err := r.finishConversationMutation(tx); err != nil {
		return nil, err
	}
	return receipt, nil
}

// CompleteTurnWithOutcome applies the same completion semantics without a
// conversation receipt.
func (r *Repository) CompleteTurnWithOutcome(
	ctx context.Context,
	turnID string,
	request models.TurnCompletionRequest,
) (models.TurnCompletionResult, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return models.TurnCompletionResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	turn, err := r.readConversationTurnTx(ctx, tx, turnID)
	if err != nil {
		return models.TurnCompletionResult{}, err
	}
	// Serialize the reread with the same session turn-write authority used by
	// the receipt path. Without it, concurrent duplicate completions can both
	// observe no outcome and overwrite the first decision on PostgreSQL, and a
	// completion can lose concurrent PatchTurnMetadata changes when it writes
	// the merged metadata map.
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), turn.TaskSessionID); err != nil {
		return models.TurnCompletionResult{}, err
	}
	result, err := r.applyTurnCompletionOutcomeTx(ctx, tx, turn, request)
	if err != nil {
		return models.TurnCompletionResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.TurnCompletionResult{}, err
	}
	return result, nil
}

func (r *Repository) applyTurnCompletionOutcomeTx(
	ctx context.Context,
	tx *sqlx.Tx,
	turn *models.Turn,
	request models.TurnCompletionRequest,
) (models.TurnCompletionResult, error) {
	if _, err := r.completePendingToolCallsForTurnTx(ctx, tx, turn.ID); err != nil {
		return models.TurnCompletionResult{}, err
	}
	// Re-read under the session turn-write lock so a concurrent or retried
	// completion cannot overwrite the first terminal decision with stale
	// metadata.
	current, err := r.readConversationTurnTx(ctx, tx, turn.ID)
	if err != nil {
		return models.TurnCompletionResult{}, err
	}
	turn = current
	messages, err := r.listMessagesByTurnIDTx(ctx, tx, turn.ID)
	if err != nil {
		return models.TurnCompletionResult{}, err
	}
	errorTerminated, _ := turn.Metadata[models.TurnMetaKeyErrorTerminated].(bool)
	hadOutput := errorTerminated || replyoutcome.HadAgentOutput(messages, turn.ID)
	userMessage := replyoutcome.UserMessage(messages, turn.ID)
	configurationResult := request.ConfigurationResult
	if !replyoutcome.IsConfigurationCommandMessage(userMessage, configurationResult) {
		configurationResult = nil
	}

	outcome := replyoutcome.Read(turn.Metadata)
	if outcome == "" {
		outcome = replyoutcome.Resolve(
			request.ReplyDisposition,
			userMessage != nil,
			hadOutput,
			configurationResult != nil,
		)
	}
	metadata := maps.Clone(turn.Metadata)
	if metadata == nil {
		metadata = map[string]interface{}{}
	}
	if current, _ := metadata[replyoutcome.MetadataKey].(string); current != outcome {
		metadata[replyoutcome.MetadataKey] = outcome
	}
	serialized, err := serializeTurnMetadata(metadata)
	if err != nil {
		return models.TurnCompletionResult{}, err
	}
	now := r.nowUTC()
	completedAt := turnCompletionTime(ctx, turn.StartedAt, now)
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE task_session_turns
		SET completed_at = COALESCE(completed_at, ?), metadata = ?, updated_at = ?
		WHERE id = ?
	`), completedAt, serialized, now, turn.ID); err != nil {
		return models.TurnCompletionResult{}, err
	}
	return models.TurnCompletionResult{
		HadOutput:           hadOutput,
		ReplyOutcome:        outcome,
		ConfigurationResult: configurationResult,
	}, nil
}

func (r *Repository) listMessagesByTurnIDTx(
	ctx context.Context,
	tx *sqlx.Tx,
	turnID string,
) ([]*models.Message, error) {
	rows, err := tx.QueryContext(ctx, tx.Rebind(`
		SELECT id, task_session_id, task_id, turn_id, author_type, author_id, content,
		       requests_input, type, metadata, created_at, updated_at
		FROM task_session_messages WHERE turn_id = ? ORDER BY created_at ASC
	`), turnID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	messages, _, err := scanMessageRows(rows, 0)
	return messages, err
}

func applyCompletionOutcomeToReceipt(
	receipt *models.ConversationMutationReceipt,
	turnID string,
	result models.TurnCompletionResult,
) {
	if receipt == nil {
		return
	}
	for index := range receipt.Operations {
		operation := &receipt.Operations[index]
		if operation.Entity != models.ConversationEntityTurn || operation.ID != turnID {
			continue
		}
		hadOutput := result.HadOutput
		operation.HadOutput = &hadOutput
		if result.ConfigurationResult != nil {
			configurationResult := *result.ConfigurationResult
			operation.ConfigurationCommandResult = &configurationResult
		}
		return
	}
}
