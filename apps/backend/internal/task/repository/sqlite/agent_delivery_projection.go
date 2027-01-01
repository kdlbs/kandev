package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// ProjectCanonicalAgentDeliveryEvent persists output and advances the inbox
// cursor in one transaction. The result carries the committed message ID and
// whether this event appended to an existing message.
func (r *Repository) ProjectCanonicalAgentDeliveryEvent(
	ctx context.Context,
	event *models.AgentDeliveryEvent,
	effect *models.AgentDeliveryEffect,
) (models.CanonicalAgentDeliveryProjectionResult, error) {
	appendMessages, err := r.ProjectCanonicalAgentDeliveryEvents(ctx,
		[]*models.AgentDeliveryEvent{event}, []*models.AgentDeliveryEffect{effect})
	if err != nil {
		return models.CanonicalAgentDeliveryProjectionResult{}, err
	}
	if len(appendMessages) != 1 {
		return models.CanonicalAgentDeliveryProjectionResult{}, fmt.Errorf("canonical delivery projector returned %d results for one event", len(appendMessages))
	}
	return appendMessages[0], nil
}

// ProjectCanonicalAgentDeliveryEvents projects one contiguous stream batch in
// one transaction. Every inbox sequence and effect remains individually
// idempotent, while compatible message chunks share the transaction and the
// cursor advances only after each committed event has been applied.
func (r *Repository) ProjectCanonicalAgentDeliveryEvents(
	ctx context.Context,
	events []*models.AgentDeliveryEvent,
	effects []*models.AgentDeliveryEffect,
) ([]models.CanonicalAgentDeliveryProjectionResult, error) {
	results, _, err := r.ProjectCanonicalAgentDeliveryEventsWithReceipt(ctx, events, effects)
	return results, err
}

// ProjectCanonicalAgentDeliveryEventsWithReceipt returns source snapshots only
// after the message writes and inbox cursor commit together.
func (r *Repository) ProjectCanonicalAgentDeliveryEventsWithReceipt(
	ctx context.Context, events []*models.AgentDeliveryEvent, effects []*models.AgentDeliveryEffect,
) ([]models.CanonicalAgentDeliveryProjectionResult, *models.ConversationMutationReceipt, error) {
	streamID, err := validateCanonicalDeliveryBatch(events, effects)
	if err != nil {
		return nil, nil, err
	}
	if len(events) == 0 {
		return nil, nil, nil
	}
	if err := r.prepareAgentDeliveryReceiptStatement(ctx); err != nil {
		return nil, nil, err
	}
	var receipt *models.ConversationMutationReceipt
	results, err := projectCanonicalDeliveryWithRetry(ctx, func() ([]models.CanonicalAgentDeliveryProjectionResult, error) {
		var attemptResults []models.CanonicalAgentDeliveryProjectionResult
		var attemptErr error
		attemptResults, receipt, attemptErr = r.projectCanonicalDeliveryAttempt(ctx, streamID, events, effects)
		return attemptResults, attemptErr
	})
	return results, receipt, err
}

func projectCanonicalDeliveryWithRetry(ctx context.Context, attempt func() ([]models.CanonicalAgentDeliveryProjectionResult, error)) ([]models.CanonicalAgentDeliveryProjectionResult, error) {
	// The attempt releases session/stream locks before retrying task-row contention.
	delay := 10 * time.Millisecond
	for {
		result, err := attempt()
		if err == nil {
			return result, nil
		}
		if contextErr := ctx.Err(); contextErr != nil {
			return result, errors.Join(err, contextErr)
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
			return result, err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		delay = min(delay*2, 250*time.Millisecond)
	}
}

func (r *Repository) projectCanonicalDeliveryAttempt(ctx context.Context, streamID string, events []*models.AgentDeliveryEvent, effects []*models.AgentDeliveryEffect) ([]models.CanonicalAgentDeliveryProjectionResult, *models.ConversationMutationReceipt, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	sessionIDs := make([]string, 0, len(events))
	for _, event := range events {
		sessionIDs = append(sessionIDs, event.SessionID)
	}
	if err := lockAgentDeliveryEventWritesMode(ctx, tx, r.db.DriverName(), sessionIDs, []string{streamID}, sharedCanonicalDeliverySession(events, effects)); err != nil {
		return nil, nil, err
	}

	changes, err := r.beginCanonicalConversationChanges(ctx, tx, events)
	if err != nil {
		return nil, nil, err
	}

	var projectedSequence int64
	var boundary sql.NullInt64
	projectedSequence, boundary, err = loadCanonicalDeliveryCursorTx(ctx, tx, r.db.Rebind, streamID)
	if err != nil {
		return nil, nil, err
	}
	results := make([]models.CanonicalAgentDeliveryProjectionResult, len(events))
	if err := r.projectCanonicalDeliveryBatchTx(
		ctx, tx, events, effects, results, projectedSequence, boundary, changes,
	); err != nil {
		return nil, nil, err
	}
	receipt, err := changes.receipt(ctx, r, tx)
	if err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	r.refreshAgentDeliveryLag(ctx)
	return results, receipt, nil
}

func (r *Repository) projectCanonicalDeliveryBatchTx(
	ctx context.Context,
	tx *sqlx.Tx,
	events []*models.AgentDeliveryEvent,
	effects []*models.AgentDeliveryEffect,
	results []models.CanonicalAgentDeliveryProjectionResult,
	projectedSequence int64,
	boundary sql.NullInt64,
	changes *canonicalConversationChanges,
) error {
	initialProjectedSequence := projectedSequence
	boundarySequence := boundary.Int64
	boundaryInitialized := boundary.Valid
	initializeBoundary := func() {
		if boundaryInitialized {
			return
		}
		boundarySequence = initialProjectedSequence
		boundaryInitialized = true
	}
	group := make([]canonicalDeliveryBatchEntry, 0, len(events))
	flushGroup := func() error {
		if len(group) == 0 {
			return nil
		}
		if err := r.projectCanonicalDeliveryBatchGroupTx(ctx, tx, group, results, changes); err != nil {
			return err
		}
		group = group[:0]
		return nil
	}
	for i, event := range events {
		stored, projectedAt, loadErr := r.loadAgentDeliveryEventTx(ctx, tx, event.StreamID, event.Sequence)
		if loadErr != nil {
			return loadErr
		}
		matches, err := sameAgentDeliveryEvent(&stored, event)
		if err != nil {
			return err
		}
		if !matches {
			return repoerrors.ErrAgentDeliveryEventConflict
		}
		stored.EventTime = event.EventTime
		if projectedAt.Valid {
			if err := flushGroup(); err != nil {
				return err
			}
			results[i].AlreadyProjected = true
			results[i].CanonicalMessageID = stored.CanonicalMessageID
			if results[i].CanonicalMessageID == "" && stored.PayloadPrunedAt == nil && len(stored.Payload) > 0 {
				var projectedEvent streams.AgentEvent
				if err := json.Unmarshal(stored.Payload, &projectedEvent); err != nil {
					return fmt.Errorf("decode projected canonical agent event: %w", err)
				}
				results[i].CanonicalMessageID = projectedEvent.CanonicalMessageID
			}
			if stored.Sequence > projectedSequence {
				projectedSequence = stored.Sequence
			}
			continue
		}
		if stored.Sequence != projectedSequence+1 {
			return fmt.Errorf("canonical agent delivery sequence gap: expected %d, got %d", projectedSequence+1, stored.Sequence)
		}
		var agentEvent streams.AgentEvent
		if err := json.Unmarshal(stored.Payload, &agentEvent); err != nil {
			return fmt.Errorf("decode canonical agent event: %w", err)
		}
		initializeBoundary()
		if canonicalDeliverySegmentBoundary(agentEvent) {
			if err := flushGroup(); err != nil {
				return err
			}
			boundarySequence = stored.Sequence
		}
		if agentEvent.Type == streams.EventTypeMessageChunk || agentEvent.Type == streams.EventTypeReasoning {
			if agentEvent.CanonicalMessageBaseID == "" {
				agentEvent.CanonicalMessageBaseID = agentEvent.CanonicalMessageID
			}
			agentEvent.CanonicalMessageID = canonicalDeliverySegmentMessageID(agentEvent, stored.ExecutionID, boundarySequence)
		}
		results[i].CanonicalMessageID = agentEvent.CanonicalMessageID
		if len(group) > 0 && (!compatibleCanonicalDeliveryEvents(group[0].agentEvent, agentEvent) ||
			group[0].stored.ExecutionID != stored.ExecutionID) {
			if err := flushGroup(); err != nil {
				return err
			}
		}
		group = append(group, canonicalDeliveryBatchEntry{
			index:                          i,
			stored:                         stored,
			agentEvent:                     agentEvent,
			effect:                         effects[i],
			messageSegmentBoundarySequence: boundarySequence,
		})
		projectedSequence = stored.Sequence
	}
	if err := flushGroup(); err != nil {
		return err
	}
	return nil
}

type canonicalDeliveryBatchEntry struct {
	index                          int
	stored                         models.AgentDeliveryEvent
	agentEvent                     streams.AgentEvent
	effect                         *models.AgentDeliveryEffect
	messageSegmentBoundarySequence int64
	unresolved                     bool
}

// canonicalDeliverySegmentBoundary reports whether streamed text after this
// event must start a new row: a top-level tool call, rich output, content
// blocks, or an agent-posted message, each of which keeps its own presentation.
func canonicalDeliverySegmentBoundary(event streams.AgentEvent) bool {
	if event.Type == streams.EventTypeToolCall && event.ParentToolCallID == "" {
		return true
	}
	return len(event.ContentBlocks) > 0 || event.RichOutput != nil || streams.PostedMessageMetadata(event.Data) != nil
}

func compatibleCanonicalDeliveryEvents(previous, next streams.AgentEvent) bool {
	return len(previous.ContentBlocks) == 0 && len(next.ContentBlocks) == 0 && previous.Type == next.Type && previous.CanonicalMessageID != "" &&
		previous.CanonicalMessageID == next.CanonicalMessageID && !next.ReplaceMessageContent &&
		previous.ParentToolCallID == next.ParentToolCallID && previous.TurnID == next.TurnID
}

func canonicalDeliverySegmentMessageID(event streams.AgentEvent, executionID string, boundary int64) string {
	if event.Role == authorKindUser {
		return event.CanonicalMessageID
	}
	if event.Type != streams.EventTypeMessageChunk && event.Type != streams.EventTypeReasoning {
		return event.CanonicalMessageID
	}
	baseID := event.CanonicalMessageBaseID
	if baseID == "" {
		baseID = event.CanonicalMessageID
	}
	if baseID == "" {
		return baseID
	}
	if event.ParentToolCallID != "" {
		scope := baseID + ":" + normalizeSubagentExecutionID(executionID) + ":" + event.ParentToolCallID
		if event.ProtocolMessageID == "" && boundary > 0 {
			scope += ":" + fmt.Sprint(boundary)
		}
		digest := sha256.Sum256([]byte(scope))
		return "agent-delivery-segment-" + fmt.Sprintf("%x", digest[:16])
	}
	if event.ProtocolMessageID != "" {
		return event.CanonicalMessageID
	}
	if event.Type != streams.EventTypeMessageChunk || boundary <= 0 {
		return baseID
	}
	digest := sha256.Sum256([]byte(baseID + ":" + fmt.Sprint(boundary)))
	return "agent-delivery-segment-" + fmt.Sprintf("%x", digest[:16])
}

func (r *Repository) projectCanonicalDeliveryBatchGroupTx(
	ctx context.Context,
	tx *sqlx.Tx,
	group []canonicalDeliveryBatchEntry,
	results []models.CanonicalAgentDeliveryProjectionResult,
	changes *canonicalConversationChanges,
) error {
	for index := range group {
		item := &group[index]
		if item.agentEvent.Type == streams.EventTypeToolCall {
			appended, unresolved, err := r.persistCanonicalShellStartTx(ctx, tx, &item.stored, item.agentEvent)
			if err != nil {
				return err
			}
			results[item.index].Appended = appended
			if unresolved {
				item.unresolved = true
				results[item.index].CanonicalMessageID = ""
				results[item.index].Unresolved = true
			}
		} else if item.agentEvent.ShellOutput != nil || item.agentEvent.Type == streams.EventTypeShellOutputUpdate {
			unresolved, err := r.persistCanonicalShellOutputTx(ctx, tx, &item.stored, item.agentEvent)
			if err != nil {
				return err
			}
			if unresolved {
				item.unresolved = true
				results[item.index].CanonicalMessageID = ""
				results[item.index].Unresolved = true
			}
		}
	}
	if group[0].agentEvent.Type == streams.EventTypeToolCall {
		return r.markCanonicalDeliveryBatchProjectedTx(ctx, tx, group)
	}
	if group[0].agentEvent.Type == streams.EventTypeContextCompactionObservation {
		if err := r.projectContextCompactionGroupTx(ctx, tx, group, results); err != nil {
			return err
		}
		return r.markCanonicalDeliveryBatchProjectedTx(ctx, tx, group)
	}
	firstContent, content := canonicalDeliveryBatchContent(group)
	if firstContent != -1 {
		aggregate := group[firstContent].agentEvent
		if aggregate.Type == streams.EventTypeReasoning {
			aggregate.ReasoningText = content
		} else {
			aggregate.Text = content
		}
		appended, unresolved, err := r.persistCanonicalAgentMessageTx(
			ctx, tx, &group[firstContent].stored, aggregate, changes,
		)
		if err != nil {
			return err
		}
		if unresolved {
			for index := range group {
				item := &group[index]
				if canonicalDeliveryEventContent(item.agentEvent) == "" && !item.agentEvent.ReplaceMessageContent && len(item.agentEvent.ContentBlocks) == 0 {
					continue
				}
				item.unresolved = true
				results[item.index].CanonicalMessageID = ""
				results[item.index].Unresolved = true
			}
		} else {
			setCanonicalDeliveryProjectionResults(group, results, firstContent, appended)
		}
	}
	return r.markCanonicalDeliveryBatchProjectedTx(ctx, tx, group)
}

func canonicalDeliveryBatchContent(group []canonicalDeliveryBatchEntry) (int, string) {
	firstContent := -1
	var content strings.Builder
	for index, item := range group {
		chunk := canonicalDeliveryEventContent(item.agentEvent)
		if chunk == "" && !item.agentEvent.ReplaceMessageContent && len(item.agentEvent.ContentBlocks) == 0 {
			continue
		}
		if firstContent == -1 {
			firstContent = index
		}
		content.WriteString(chunk)
	}
	return firstContent, content.String()
}

func setCanonicalDeliveryProjectionResults(
	group []canonicalDeliveryBatchEntry,
	results []models.CanonicalAgentDeliveryProjectionResult,
	firstContent int,
	appended bool,
) {
	for index, item := range group {
		if canonicalDeliveryEventContent(item.agentEvent) == "" && !item.agentEvent.ReplaceMessageContent && len(item.agentEvent.ContentBlocks) == 0 {
			continue
		}
		results[item.index].Appended = appended || index > firstContent
	}
}

func (r *Repository) markCanonicalDeliveryBatchProjectedTx(
	ctx context.Context,
	tx *sqlx.Tx,
	group []canonicalDeliveryBatchEntry,
) error {
	now := r.nowUTC()
	for _, item := range group {
		if item.effect != nil {
			if _, err := insertDeliveryEffectTx(ctx, tx, r.db.Rebind, item.effect); err != nil {
				return err
			}
		}
		terminalEffect, err := deliveryTerminalSettlementEffect(&item.stored)
		if err != nil {
			return err
		}
		if terminalEffect != nil {
			if _, err := insertDeliveryEffectTx(ctx, tx, r.db.Rebind, terminalEffect); err != nil {
				return err
			}
		}
		switch {
		case item.unresolved:
			preserved := item.agentEvent
			preserved.CanonicalMessageID = ""
			preserved.CanonicalMessageBaseID = ""
			preserved.CanonicalProjection = false
			preserved.CanonicalMessageAppend = false
			payload, err := json.Marshal(preserved)
			if err != nil {
				return fmt.Errorf("encode unresolved canonical agent event: %w", err)
			}
			if _, err := tx.ExecContext(ctx, r.db.Rebind(`
				UPDATE agent_delivery_inbox
				SET payload = ?, payload_bytes = ?, canonical_message_id = '', projected_at = ?
				WHERE stream_id = ? AND sequence = ?`),
				payload, len(payload), now,
				item.stored.StreamID, item.stored.Sequence); err != nil {
				return err
			}
		case item.agentEvent.CanonicalMessageID == "":
			if _, err := tx.ExecContext(ctx, r.db.Rebind(`
				UPDATE agent_delivery_inbox SET projected_at = ?
				WHERE stream_id = ? AND sequence = ?`), now, item.stored.StreamID, item.stored.Sequence); err != nil {
				return err
			}
		case item.agentEvent.Type == streams.EventTypeMessageChunk || item.agentEvent.Type == streams.EventTypeReasoning:
			payload, err := json.Marshal(item.agentEvent)
			if err != nil {
				return fmt.Errorf("encode canonical agent event identity: %w", err)
			}
			if _, err := tx.ExecContext(ctx, r.db.Rebind(`
				UPDATE agent_delivery_inbox
				SET payload = ?, payload_bytes = ?, canonical_message_id = ?, projected_at = ?
				WHERE stream_id = ? AND sequence = ?`),
				payload, len(payload), item.agentEvent.CanonicalMessageID, now,
				item.stored.StreamID, item.stored.Sequence); err != nil {
				return err
			}
		default:
			if _, err := tx.ExecContext(ctx, r.db.Rebind(`
				UPDATE agent_delivery_inbox
				SET canonical_message_id = ?, projected_at = ?
				WHERE stream_id = ? AND sequence = ?`),
				item.agentEvent.CanonicalMessageID, now,
				item.stored.StreamID, item.stored.Sequence); err != nil {
				return err
			}
		}
	}
	lastBoundary := group[len(group)-1].messageSegmentBoundarySequence
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE agent_delivery_cursors
		SET message_segment_boundary_sequence = ?
		WHERE stream_id = ?`), lastBoundary, group[0].stored.StreamID); err != nil {
		return err
	}
	if err := advanceProjectedCursorTx(ctx, tx, r.db.Rebind, group[0].stored.StreamID, now); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE agent_delivery_cursors SET updated_at = ? WHERE stream_id = ?`),
		now, group[0].stored.StreamID)
	return err
}

func canonicalDeliveryEventContent(event streams.AgentEvent) string {
	if event.Role == authorKindUser {
		return ""
	}
	if event.Type == streams.EventTypeReasoning {
		return event.ReasoningText
	}
	return event.Text
}

func validateCanonicalDeliveryBatch(
	events []*models.AgentDeliveryEvent,
	effects []*models.AgentDeliveryEffect,
) (string, error) {
	if len(events) == 0 {
		return "", nil
	}
	if len(effects) != len(events) {
		return "", fmt.Errorf("canonical delivery events and effects must have equal lengths")
	}
	if events[0] == nil {
		return "", fmt.Errorf("event 0 is required")
	}
	streamID := events[0].StreamID
	if streamID == "" {
		return "", fmt.Errorf("event stream is required")
	}
	for i, event := range events {
		if event == nil {
			return "", fmt.Errorf("event %d is required", i)
		}
		if event.StreamID != streamID {
			return "", fmt.Errorf("canonical delivery batch contains multiple streams")
		}
	}
	return streamID, nil
}

func (r *Repository) persistCanonicalAgentMessageTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.AgentDeliveryEvent,
	agentEvent streams.AgentEvent,
	changes *canonicalConversationChanges,
) (bool, bool, error) {
	if agentEvent.Role == authorKindUser {
		return false, false, nil
	}
	content := agentEvent.Text
	messageType := "message"
	if agentEvent.RichOutput != nil {
		if agentEvent.Type != streams.EventTypeMessageChunk || agentEvent.ParentToolCallID != "" || agentEvent.CanonicalMessageID != agentEvent.ProtocolMessageID || !strings.HasPrefix(agentEvent.CanonicalMessageID, "rich-output-") {
			return false, false, fmt.Errorf("invalid rich output route")
		}
		messageType = string(models.MessageTypeToolCall)
	}
	noticeType := streams.CopilotInterruptionNoticeType(agentEvent.Data)
	if agentEvent.Type == streams.EventTypeReasoning {
		content = agentEvent.ReasoningText
		messageType = string(models.MessageTypeThinking)
	} else if noticeType != "" && agentEvent.TurnID != "" {
		messageType = string(models.MessageTypeStatus)
	}
	if content == "" && !agentEvent.ReplaceMessageContent && len(agentEvent.ContentBlocks) == 0 {
		return false, false, nil
	}
	messageID := agentEvent.CanonicalMessageID
	if messageID == "" {
		messageID = fmt.Sprintf("agent-delivery-%s-%d", event.StreamID, event.Sequence)
	}
	existing, existingErr := r.loadCanonicalMessageStateTx(ctx, tx, messageID)
	if existingErr != nil && existingErr != sql.ErrNoRows {
		return false, false, fmt.Errorf("load canonical agent message: %w", existingErr)
	}
	now := r.nowUTC()
	if existingErr == nil && agentEvent.RichOutput != nil {
		meta, err := agentEvent.RichOutput.Metadata(messageID)
		var stored map[string]any
		if err != nil || json.Unmarshal([]byte(existing.metadata), &stored) != nil || stored["rich_output_digest"] != meta["rich_output_digest"] || stored["delivery_stream_id"] != event.StreamID || existing.turnID != agentEvent.TurnID || existing.turnID == "" {
			return false, false, fmt.Errorf("conflicting rich output publication")
		}
		return false, false, nil
	}
	if existingErr == nil {
		return r.updateExistingCanonicalAgentMessageTx(
			ctx, tx, event, agentEvent, messageID, messageType, content, noticeType, existing, now, changes,
		)
	}
	if content == "" && agentEvent.ReplaceMessageContent && len(agentEvent.ContentBlocks) == 0 {
		return false, false, nil
	}
	turnID, createdTurn, unresolved, err := r.resolveCanonicalMessageTurnTx(ctx, tx, event, agentEvent)
	if err != nil {
		return false, false, err
	}
	if unresolved {
		return false, true, nil
	}
	if createdTurn {
		changes.record(models.ConversationEntityTurn, turnID)
	}
	changes.record(models.ConversationEntityMessage, messageID)
	if err := r.insertCanonicalAgentMessageTx(
		ctx, tx, event, agentEvent, messageID, messageType, content, noticeType, turnID, now,
	); err != nil {
		return false, false, err
	}
	return false, false, nil
}

func (r *Repository) updateExistingCanonicalAgentMessageTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.AgentDeliveryEvent,
	agentEvent streams.AgentEvent,
	messageID, messageType, content, noticeType string,
	existing canonicalMessageState,
	now time.Time,
	changes *canonicalConversationChanges,
) (bool, bool, error) {
	turnID, unresolved, err := r.resolveExistingCanonicalMessageTurnTx(ctx, tx, event, agentEvent, existing)
	if err != nil {
		return false, false, err
	}
	if unresolved {
		return false, true, nil
	}
	compatible, err := canonicalMessageOwnerMatches(existing, turnID, agentEvent.ParentToolCallID)
	if err != nil {
		return false, false, err
	}
	if !compatible {
		return false, true, nil
	}
	if len(agentEvent.ContentBlocks) > 0 {
		if err := r.mergeCanonicalContentBlocksTx(ctx, tx, messageID, existing.metadata, agentEvent.ContentBlocks, now); err != nil {
			return false, false, err
		}
		if content == "" {
			changes.record(models.ConversationEntityMessage, messageID)
			return false, false, nil
		}
	}
	changes.record(models.ConversationEntityMessage, messageID)
	appended, err := r.updateCanonicalAgentMessageTx(
		ctx, tx, messageID, messageType, existing.content, existing.metadata, content, now, agentEvent.ReplaceMessageContent,
	)
	return appended, false, err
}

func (r *Repository) resolveExistingCanonicalMessageTurnTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.AgentDeliveryEvent,
	agentEvent streams.AgentEvent,
	existing canonicalMessageState,
) (string, bool, error) {
	if agentEvent.ParentToolCallID != "" {
		turnID, resolved, err := r.resolveCanonicalDeliveryChildOriginTx(ctx, tx, event, agentEvent)
		if err != nil || !resolved {
			return "", !resolved, err
		}
		return turnID, false, nil
	}
	if agentEvent.TurnID != "" {
		return agentEvent.TurnID, false, nil
	}
	return existing.turnID, false, nil
}

func (r *Repository) resolveCanonicalMessageTurnTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.AgentDeliveryEvent,
	agentEvent streams.AgentEvent,
) (string, bool, bool, error) {
	var taskID string
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT task_id FROM task_sessions WHERE id = ?`), event.SessionID).Scan(&taskID); err != nil {
		return "", false, false, fmt.Errorf("load canonical message task: %w", err)
	}
	if agentEvent.ParentToolCallID != "" {
		turnID, resolved, err := r.resolveCanonicalDeliveryChildOriginTx(ctx, tx, event, agentEvent)
		if err != nil || !resolved {
			return "", false, !resolved, err
		}
		return turnID, false, false, nil
	}
	turnID, createdTurn, err := r.canonicalDeliveryTurnWithCreationTx(
		ctx, tx, event.SessionID, taskID, agentEvent.TurnID, event,
	)
	return turnID, createdTurn, false, err
}

type canonicalMessageState struct {
	content  string
	metadata string
	turnID   string
}

func (r *Repository) loadCanonicalMessageStateTx(
	ctx context.Context,
	tx *sqlx.Tx,
	messageID string,
) (canonicalMessageState, error) {
	var state canonicalMessageState
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT content, metadata, turn_id FROM task_session_messages WHERE id = ?`), messageID,
	).Scan(&state.content, &state.metadata, &state.turnID)
	return state, err
}

func canonicalMessageOwnerMatches(
	existing canonicalMessageState,
	turnID, parentToolCallID string,
) (bool, error) {
	existingParent, err := canonicalMessageParentToolCallID(existing.metadata)
	if err != nil {
		return false, err
	}
	return existing.turnID == turnID && existingParent == parentToolCallID, nil
}

func (r *Repository) insertCanonicalAgentMessageTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.AgentDeliveryEvent,
	agentEvent streams.AgentEvent,
	messageID, messageType, content, noticeType, turnID string,
	now time.Time,
) error {
	var taskID string
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT task_id FROM task_sessions WHERE id = ?`), event.SessionID).Scan(&taskID); err != nil {
		return fmt.Errorf("load canonical message task: %w", err)
	}
	messageMetadata := map[string]interface{}{
		"durable_delivery":   true,
		"delivery_stream_id": event.StreamID,
		"delivery_sequence":  event.Sequence,
	}
	if len(agentEvent.ContentBlocks) > 0 {
		messageMetadata["content_blocks"] = agentEvent.ContentBlocks
	}
	if agentEvent.RichOutput != nil {
		if turnID == "" {
			return fmt.Errorf("unbound publication")
		}
		meta, err := agentEvent.RichOutput.Metadata(messageID)
		if err != nil {
			return err
		}
		for k, v := range meta {
			messageMetadata[k] = v
		}
	}
	if agentEvent.ParentToolCallID != "" {
		messageMetadata["parent_tool_call_id"] = agentEvent.ParentToolCallID
	}
	if noticeType != "" && agentEvent.TurnID != "" {
		messageMetadata[streams.AgentEventDataCopilotInterruptionNotice] = noticeType
		messageMetadata["variant"] = streams.EventTypeCopilotInterruptionNotice
	}
	if messageType == string(models.MessageTypeMessage) {
		for key, value := range streams.PostedMessageMetadata(agentEvent.Data) {
			messageMetadata[key] = value
		}
	}
	if messageType == string(models.MessageTypeThinking) {
		messageMetadata["thinking"] = content
		content = ""
	}
	metadata, err := json.Marshal(messageMetadata)
	if err != nil {
		return fmt.Errorf("encode canonical agent message metadata: %w", err)
	}
	createdAt := canonicalEventTime(event, now)
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_session_messages
		(id, task_session_id, task_id, turn_id, author_type, author_id, content,
		 requests_input, type, metadata, created_at, updated_at, prompt_seq)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, 0)`),
		messageID, event.SessionID, taskID, turnID, string(models.MessageAuthorAgent),
		event.SubmissionID, content, messageType, string(metadata), createdAt, now); err != nil {
		return fmt.Errorf("insert canonical agent message: %w", err)
	}
	return nil
}

func canonicalMessageParentToolCallID(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" || strings.TrimSpace(raw) == "{}" {
		return "", nil
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
		return "", fmt.Errorf("decode canonical agent message metadata: %w", err)
	}
	parent, _ := metadata["parent_tool_call_id"].(string)
	return parent, nil
}

func (r *Repository) updateCanonicalAgentMessageTx(
	ctx context.Context,
	tx *sqlx.Tx,
	messageID, messageType, existingContent, existingMetadata, content string,
	now time.Time,
	replace bool,
) (bool, error) {
	if messageType == string(models.MessageTypeThinking) {
		metadata, err := mergeThinkingMetadata(existingMetadata, content, replace)
		if err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE task_session_messages
			SET metadata = ?, updated_at = ?
			WHERE id = ?`), metadata, now, messageID); err != nil {
			return false, fmt.Errorf("append canonical agent thinking message: %w", err)
		}
		return true, nil
	}
	if !replace {
		content = existingContent + content
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_session_messages
		SET content = ?, updated_at = ?
		WHERE id = ?`), content, now, messageID); err != nil {
		return false, fmt.Errorf("update canonical agent message: %w", err)
	}
	return true, nil
}

func mergeThinkingMetadata(raw, content string, replace bool) (string, error) {
	metadata := make(map[string]interface{})
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
			return "", fmt.Errorf("decode canonical agent thinking metadata: %w", err)
		}
	}
	if !replace {
		existing, _ := metadata["thinking"].(string)
		content = existing + content
	}
	metadata["thinking"] = content
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return "", fmt.Errorf("encode canonical agent thinking metadata: %w", err)
	}
	return string(encoded), nil
}

func (r *Repository) canonicalDeliveryTurnWithCreationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, taskID, requestedTurnID string,
	event *models.AgentDeliveryEvent,
) (string, bool, error) {
	if requestedTurnID != "" {
		return requestedTurnID, false, nil
	}
	var turnID string
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id FROM task_session_turns
		WHERE task_session_id = ? AND completed_at IS NULL
		ORDER BY started_at DESC, id DESC LIMIT 1`), sessionID).Scan(&turnID)
	if err == nil {
		return turnID, false, nil
	}
	if err != sql.ErrNoRows {
		return "", false, fmt.Errorf("load canonical delivery turn: %w", err)
	}
	turnID = canonicalDeliveryTurnID(event.StreamID, event.Sequence)
	metadata, err := r.canonicalDeliveryTurnMetadataTx(ctx, tx, sessionID, taskID)
	if err != nil {
		return "", false, err
	}
	now := r.nowUTC()
	startedAt := canonicalEventTime(event, now)
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_session_turns
		(id, task_session_id, task_id, started_at, completed_at, execution_profile_id,
		route_generation, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, NULL, '', 0, ?, ?, ?)
		ON CONFLICT (id) DO NOTHING`), turnID, sessionID, taskID, startedAt, metadata, startedAt, now)
	if err != nil {
		return "", false, fmt.Errorf("create canonical delivery turn: %w", err)
	}
	rows, err := result.RowsAffected()
	return turnID, rows == 1, err
}

func (r *Repository) canonicalDeliveryTurnMetadataTx(ctx context.Context, tx *sqlx.Tx, sessionID, taskID string) (string, error) {
	_, stepID, found, err := r.readTaskStepInTxMode(ctx, tx, taskID, true)
	if err != nil {
		return "", fmt.Errorf("read canonical turn workflow step: %w", err)
	}
	if !found {
		return "", repoerrors.ErrTaskNotFound
	}
	turn := &models.Turn{TaskID: taskID, TaskSessionID: sessionID}
	if stepID != "" {
		if err := r.stampTurnWorkflowEntryTx(ctx, tx, turn, stepID); err != nil {
			return "", fmt.Errorf("stamp canonical turn workflow entry: %w", err)
		}
		if err := r.stampTurnWorkflowInvocationTx(ctx, tx, turn); err != nil {
			return "", fmt.Errorf("stamp canonical turn workflow invocation: %w", err)
		}
	}
	if turn.Metadata == nil {
		return "{}", nil
	}
	raw, err := json.Marshal(turn.Metadata)
	if err != nil {
		return "", fmt.Errorf("encode canonical turn workflow stamp: %w", err)
	}
	return string(raw), nil
}

func (r *Repository) canonicalDeliveryTurnTx(ctx context.Context, tx *sqlx.Tx, sessionID, taskID, requestedTurnID string, event *models.AgentDeliveryEvent) (string, error) {
	id, _, err := r.canonicalDeliveryTurnWithCreationTx(ctx, tx, sessionID, taskID, requestedTurnID, event)
	return id, err
}
