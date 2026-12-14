package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// repairBatchSize bounds startup work for a session with many retained shells.
// Tests may lower it to exercise keyset pagination.
var repairBatchSize = 200

// RepairUnverifiedBackgroundLaunches reclassifies legacy running shell rows
// whose retained launch transcript is explicitly unverified. It repairs the
// workload and its matched run in one transaction and leaves rows without
// exact launch evidence to normal provider or process-end reconciliation.
func (r *Repository) RepairUnverifiedBackgroundLaunches(
	ctx context.Context,
	sessionID string,
) ([]*models.BackgroundWorkload, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, nil
	}
	tx, err := r.beginBackgroundWorkTx(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	var repaired []*models.BackgroundWorkload
	afterID := ""
	for {
		candidates, err := r.openShellCandidatesTx(ctx, tx, sessionID, afterID)
		if err != nil {
			return nil, err
		}
		if len(candidates) == 0 {
			break
		}
		for _, work := range candidates {
			runs, err := backgroundRunsTx(ctx, tx, sessionID, work.ID)
			if err != nil {
				return nil, err
			}
			payload, run, ok := matchUnverifiedLaunchTx(ctx, tx, work, runs)
			if !ok {
				if r.log != nil {
					r.log.Debug("skipping background-work repair without exact launch evidence",
						zap.String("session_id", sessionID),
						zap.String("work_id", work.ID),
						zap.String("source_call_id", work.SourceCallID))
				}
				continue
			}
			changed, err := repairMatchedLaunchTx(ctx, tx, work, run, payload, now)
			if err != nil {
				return nil, err
			}
			if changed {
				repaired = append(repaired, work)
			}
		}
		afterID = candidates[len(candidates)-1].ID
		if len(candidates) < repairBatchSize {
			break
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return repaired, nil
}

func (r *Repository) openShellCandidatesTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, afterID string,
) ([]*models.BackgroundWorkload, error) {
	query, args, err := sqlx.In(`SELECT w.* FROM task_session_background_work w
  WHERE w.session_id = ? AND w.kind = ? AND w.id > ? AND (w.state = ? OR EXISTS (
   SELECT 1 FROM task_session_background_runs r WHERE r.session_id = w.session_id
    AND r.workload_id = w.id AND r.state = ?))
  ORDER BY w.id LIMIT ?`,
		sessionID, streams.WorkloadKindShell, afterID,
		streams.RunStateRunning, streams.RunStateRunning, repairBatchSize)
	if err != nil {
		return nil, err
	}
	if dialect.IsPostgres(tx.DriverName()) {
		query += forUpdateClause
	}
	var workloads []*models.BackgroundWorkload
	if err := tx.SelectContext(ctx, &workloads, tx.Rebind(query), args...); err != nil {
		return nil, err
	}
	return workloads, nil
}

func backgroundRunsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, workloadID string,
) ([]*models.BackgroundRun, error) {
	query := `SELECT * FROM task_session_background_runs WHERE session_id = ? AND workload_id = ? ORDER BY created_at ASC`
	if dialect.IsPostgres(tx.DriverName()) {
		query += forUpdateClause
	}
	var runs []*models.BackgroundRun
	if err := tx.SelectContext(ctx, &runs, tx.Rebind(query), sessionID, workloadID); err != nil {
		return nil, err
	}
	return runs, nil
}

// matchUnverifiedLaunch resolves the persisted launch transcript and requires
// the exact session, call, workload, run, and typed unverified marker.
func matchUnverifiedLaunchTx(
	ctx context.Context,
	tx *sqlx.Tx,
	work *models.BackgroundWorkload,
	runs []*models.BackgroundRun,
) (*streams.NormalizedPayload, *models.BackgroundRun, bool) {
	payload, ok := loadLaunchPayloadTx(ctx, tx, work)
	if !ok {
		return nil, nil, false
	}
	background := payload.BackgroundWork()
	if background == nil ||
		background.Kind != streams.BackgroundWorkKindShell ||
		!background.Detached ||
		background.Ended ||
		!background.Unverified ||
		background.WorkID != work.ID ||
		background.RunID == "" {
		return nil, nil, false
	}
	for _, run := range runs {
		if run != nil && run.ID == background.RunID {
			return payload, run, true
		}
	}
	return nil, nil, false
}

func loadLaunchPayloadTx(
	ctx context.Context,
	tx *sqlx.Tx,
	work *models.BackgroundWorkload,
) (*streams.NormalizedPayload, bool) {
	var message *models.Message
	var err error
	if work.SourceCallID != "" {
		message, err = launchMessageByToolCallIDTx(ctx, tx, work.SessionID, work.SourceCallID)
		if err != nil {
			return nil, false
		}
	}
	if message == nil && work.SourceMessageID != "" {
		message, err = launchMessageByIDTx(ctx, tx, work.SourceMessageID)
		if err != nil || message == nil {
			return nil, false
		}
	}
	if message == nil || message.TaskSessionID != work.SessionID {
		return nil, false
	}
	if work.SourceCallID != "" && metadataStringValue(message.Metadata, "tool_call_id") != work.SourceCallID {
		return nil, false
	}
	normalized, ok := message.Metadata["normalized"]
	if !ok {
		return nil, false
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return nil, false
	}
	var payload streams.NormalizedPayload
	if err := json.Unmarshal(encoded, &payload); err != nil {
		return nil, false
	}
	return &payload, true
}

func launchMessageByToolCallIDTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, toolCallID string,
) (*models.Message, error) {
	query := fmt.Sprintf(`SELECT id, task_session_id, task_id, turn_id, author_type, author_id,
	       content, requests_input, type, metadata, created_at, updated_at
	FROM task_session_messages WHERE task_session_id = ? AND %s = ?
	  AND type != 'permission_request' ORDER BY created_at ASC LIMIT 1`,
		dialect.JSONExtract(tx.DriverName(), "metadata", "tool_call_id"))
	return scanLaunchMessage(tx.QueryRowContext(ctx, tx.Rebind(query), sessionID, toolCallID))
}

func launchMessageByIDTx(
	ctx context.Context,
	tx *sqlx.Tx,
	messageID string,
) (*models.Message, error) {
	const query = `SELECT id, task_session_id, task_id, turn_id, author_type, author_id,
	       content, requests_input, type, metadata, created_at, updated_at
	FROM task_session_messages WHERE id = ? LIMIT 1`
	return scanLaunchMessage(tx.QueryRowContext(ctx, tx.Rebind(query), messageID))
}

func scanLaunchMessage(row *sql.Row) (*models.Message, error) {
	message := &models.Message{}
	var requestsInput int
	var messageType, metadataJSON string
	err := row.Scan(&message.ID, &message.TaskSessionID, &message.TaskID, &message.TurnID,
		&message.AuthorType, &message.AuthorID, &message.Content, &requestsInput,
		&messageType, &metadataJSON, &message.CreatedAt, &message.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	message.RequestsInput = requestsInput == 1
	message.Type = models.MessageType(messageType)
	if metadataJSON != "" {
		_ = json.Unmarshal([]byte(metadataJSON), &message.Metadata)
	}
	return message, nil
}

func metadataStringValue(metadata map[string]interface{}, key string) string {
	value, _ := metadata[key].(string)
	return value
}

// repairMatchedLaunchTx moves the matched open pair to Unknown. A terminal
// workload preserves its recorded outcome and only repairs an open run. Title
// is filled from the launch command without overwriting an existing label.
func repairMatchedLaunchTx(
	ctx context.Context,
	tx *sqlx.Tx,
	work *models.BackgroundWorkload,
	run *models.BackgroundRun,
	payload *streams.NormalizedPayload,
	now time.Time,
) (bool, error) {
	title := launchTitle(payload)
	workChanged := work.State != string(streams.RunStateUnknown)
	if work.Title == "" && title != "" {
		work.Title = title
		workChanged = true
	}
	var runChanged bool
	var err error
	switch {
	case streams.RunState(work.State).IsTerminal():
		runChanged, err = repairRunWhenDifferent(
			ctx, tx, run, work.State, work.ExitCode, work.FinishedAt, now,
		)
	case streams.RunState(run.State).IsTerminal():
		work.State = run.State
		work.ExitCode = run.ExitCode
		work.FinishedAt = run.FinishedAt
		workChanged = true
	case work.State == string(streams.RunStateRunning) || run.State == string(streams.RunStateRunning):
		work.State = string(streams.RunStateUnknown)
		workChanged = true
		runChanged, err = repairRunWhenDifferent(
			ctx, tx, run, work.State, run.ExitCode, run.FinishedAt, now,
		)
	}
	if err != nil {
		return false, err
	}
	if !workChanged && !runChanged {
		return false, nil
	}
	work.Revision++
	work.UpdatedAt = now
	if _, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE task_session_background_work
   SET title=?, state=?, exit_code=?, finished_at=?, revision=?, updated_at=?
   WHERE session_id=? AND id=?`),
		work.Title, work.State, work.ExitCode, work.FinishedAt,
		work.Revision, work.UpdatedAt, work.SessionID, work.ID); err != nil {
		return false, err
	}
	return true, nil
}

func repairRunWhenDifferent(
	ctx context.Context,
	tx *sqlx.Tx,
	run *models.BackgroundRun,
	state string,
	exitCode *int,
	finishedAt *time.Time,
	now time.Time,
) (bool, error) {
	if run.State == state {
		return false, nil
	}
	return true, updateRepairedRun(ctx, tx, run, state, exitCode, finishedAt, now)
}

func updateRepairedRun(
	ctx context.Context,
	tx *sqlx.Tx,
	run *models.BackgroundRun,
	state string,
	exitCode *int,
	finishedAt *time.Time,
	now time.Time,
) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE task_session_background_runs
   SET state=?, exit_code=?, finished_at=?, updated_at=? WHERE session_id=? AND id=?`),
		state, exitCode, finishedAt, now, run.SessionID, run.ID)
	return err
}

func launchTitle(payload *streams.NormalizedPayload) string {
	if payload == nil || payload.ShellExec() == nil {
		return ""
	}
	shell := payload.ShellExec()
	for _, title := range []string{shell.Description, shell.Command} {
		if title = strings.TrimSpace(title); title != "" {
			return title
		}
	}
	return ""
}
