package dataretention

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// skipInvalidMessage is a row stored under another task, or one the agent did
// not author; it is never reduced.
const skipInvalidMessage = "invalid_message"

func captureMessageUpper(ctx context.Context, q sqlx.QueryerContext, p *progress) error {
	upperTask, err := tasksqlite.HistoryUpperTaskID(ctx, q)
	if err != nil {
		return err
	}
	upperRow, upperID, err := tasksqlite.HistoryUpperMessageBoundary(ctx, q)
	if err != nil {
		return err
	}
	p.UpperTask = upperTask
	p.UpperMessageRow = upperRow
	p.UpperMessageID = upperID
	return nil
}

// scanMessageBatch reduces tool payload metadata of finished or archived tasks
// until the batch is full or no candidate task remains below the upper cursor.
// Steps that skip a task or open a session do not charge a row, so the loop is
// also bounded by step count and the batch time budget.
func (s *Service) scanMessageBatch(ctx context.Context, q sqlx.QueryerContext, r *record, b *batch) (done, complete bool, err error) {
	// Re-validate the open task at the start of every batch: a task can become
	// ineligible between batches and must not keep being credited.
	p := &r.Progress
	if p.UpperMessageID != "" {
		matches, err := tasksqlite.HistoryMessageBoundaryMatches(ctx, q, p.UpperMessageRow, p.UpperMessageID)
		if err != nil {
			return false, false, err
		}
		if !matches {
			markMessageBoundaryChanged(r)
			return true, false, nil
		}
	} else if p.UpperMessageRow != 0 {
		// An older in-progress record has no captured row identity. End it
		// without scanning because a deleted upper row could have been reused.
		markMessageBoundaryChanged(r)
		return true, false, nil
	}
	validated := ""
	for step := 0; step < batchRows && !b.full(); step++ {
		if step > 0 && time.Since(b.started) >= statementBudget {
			return false, false, nil
		}
		ready, done, err := s.advanceMessageCursor(ctx, q, r, &validated)
		if err != nil || done {
			return done, done, err
		}
		if !ready {
			continue
		}
		deferred, err := s.consumeMessagePage(ctx, q, r, b)
		if err != nil || deferred {
			return false, false, err
		}
	}
	return false, false, nil
}

func markMessageBoundaryChanged(r *record) {
	r.Operation.result(TargetMessages).Skipped[skipMessageBoundaryChanged]++
}

// advanceMessageCursor resolves the next task and session to read. It reports
// ready when a session page can be consumed, and done when no candidate task
// remains below the upper cursor.
func (s *Service) advanceMessageCursor(ctx context.Context, q sqlx.QueryerContext, r *record, validated *string) (ready, done bool, err error) {
	p := &r.Progress
	if p.Task == "" {
		id, err := tasksqlite.NextHistoryTaskID(ctx, q, p.TaskAfter, p.UpperTask)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, false, err
		}
		if err != nil || id == "" {
			finishMessageTask(p)
			return false, true, nil
		}
		p.Task = id
	}
	if *validated != p.Task {
		eligible, err := s.messageTaskEligible(ctx, q, r)
		if err != nil {
			return false, false, err
		}
		if !eligible {
			finishMessageTask(p)
			return false, false, nil
		}
		*validated = p.Task
	}
	if p.Session == "" {
		return false, false, openMessageSession(ctx, q, p)
	}
	return true, false, nil
}

// messageTaskEligible decides whether the current task may be reduced and
// records why it is kept. A budget timeout is a skip, not a failed batch.
func (s *Service) messageTaskEligible(ctx context.Context, q sqlx.QueryerContext, r *record) (bool, error) {
	result := r.Operation.result(TargetMessages)
	eligible, err := tasksqlite.HistoryTaskEligible(ctx, q, s.driverName(), r.Progress.Task, r.Operation.Cutoffs[TargetMessages])
	if isEligibilityBudget(err) {
		result.Skipped[skipEligibilityBudget]++
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !eligible {
		result.Skipped[skipProtected]++
	}
	return eligible, nil
}

func isEligibilityBudget(err error) bool {
	return errors.Is(err, tasksqlite.ErrArchivedTaskEligibilityBudget) || errors.Is(err, tasksqlite.ErrPayloadEligibilityBudget)
}

func openMessageSession(ctx context.Context, q sqlx.QueryerContext, p *progress) error {
	id, err := tasksqlite.NextSessionID(ctx, q, p.Task, p.SessionAfter)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err != nil || id == "" {
		finishMessageTask(p)
		return nil
	}
	upper, err := tasksqlite.SessionUpperMessageRowID(ctx, q, id)
	if err != nil {
		return err
	}
	// A session opened later in the pass is still bounded by the pass-start
	// message cursor, so rows appended after the pass started are never walked.
	p.Session = id
	p.UpperMessage = min(upper, p.UpperMessageRow)
	return nil
}

// consumeMessagePage handles one bounded page of the open session and reports
// whether the batch must stop (byte or time budget spent before the next row).
func (s *Service) consumeMessagePage(ctx context.Context, q sqlx.QueryerContext, r *record, b *batch) (bool, error) {
	p := &r.Progress
	limit := int(batchRows - b.rows)
	rows, err := tasksqlite.NextArchivedMessageRows(ctx, q, p.Session, p.Message, p.UpperMessage, r.Operation.StartedAt, limit)
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		finishSession(p)
		return false, nil
	}
	result := r.Operation.result(TargetMessages)
	for _, row := range rows {
		rowBytes := row.Bytes + row.StoredBytes
		if row.Bytes <= models.ToolPayloadMaxBytes && !b.admits(rowBytes) {
			return true, nil
		}
		if b.full() {
			return true, nil
		}
		p.Message = row.RowID
		b.rows++
		result.Rows++
		result.TotalBytes += rowBytes
		// Eligibility was decided for the task being walked; a row stored under
		// another task, or one the agent did not author, is never reduced.
		if row.TaskID != p.Task || row.AuthorType != "agent" {
			result.Skipped[skipInvalidMessage]++
			continue
		}
		if row.Bytes > models.ToolPayloadMaxBytes {
			result.Oversized++
			result.Skipped[skipOversize]++
			continue
		}
		b.bytes += rowBytes
		if err := s.reduceMessage(ctx, q, r, row, b); err != nil {
			return false, err
		}
	}
	return false, nil
}

// reduceMessage shares the tool payload reducer with the tool payload policy, so
// both write the same removal marker and the second is a no-op on a row the
// first already handled. The task gate runs once per task in the writer batch.
func (s *Service) reduceMessage(ctx context.Context, q sqlx.QueryerContext, r *record, row tasksqlite.ArchivedMessageRow, b *batch) error {
	result := r.Operation.result(TargetMessages)
	raw, err := tasksqlite.ArchivedMessageMetadata(ctx, q, row.RowID, row.ID, row.Bytes)
	if errors.Is(err, sql.ErrNoRows) {
		result.Skipped[skipChanged]++
		return nil
	}
	if err != nil {
		return err
	}
	reduced, err := models.ReduceToolPayloadWithStoredPayload(
		row.Type, []byte(raw), r.Operation.StartedAt, models.ToolPayloadRuleSetV1,
		models.StoredPayload(row.PayloadDigest, row.StoredBytes),
	)
	if err != nil {
		return err
	}
	if reduced.Reason != "" {
		result.Skipped[reduced.Reason]++
		return nil
	}
	result.Eligible++
	if !b.mutate {
		result.Bytes += reduced.RemovedBytes
		return nil
	}
	tx, ok := q.(*sqlx.Tx)
	if !ok {
		return errWriterRequired
	}
	if err := tasksqlite.WriteReducedMessageMetadata(ctx, tx, row.ID, raw, string(reduced.Metadata), row.PayloadDigest); err != nil {
		return err
	}
	// Incremental shell output lives in its own chunk rows; a reduced payload
	// drops them in the same transaction, as the tool payload policy does.
	var metadata map[string]any
	if json.Unmarshal([]byte(raw), &metadata) == nil && models.HasIncrementalShellOutput(metadata) {
		if err := tasksqlite.RemoveMessageShellOutputTx(ctx, tx, row.ID); err != nil {
			return err
		}
	}
	result.Bytes += reduced.RemovedBytes
	result.Reduced++
	r.FirstMutation = true
	b.changed = append(b.changed, row.ID)
	return nil
}

func finishSession(p *progress) {
	p.SessionAfter = p.Session
	p.Session = ""
	p.Message = 0
	p.UpperMessage = 0
}

// finishMessageTask retires the current task. The task cursor only advances
// when a task was open, so an empty Task never rewinds TaskAfter.
func finishMessageTask(p *progress) {
	if p.Task != "" {
		p.TaskAfter = p.Task
	}
	p.Task = ""
	p.Session = ""
	p.SessionAfter = ""
	p.Message = 0
	p.UpperMessage = 0
}
