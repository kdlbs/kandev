package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

var (
	ErrWorkerNotFound     = errors.New("project worker not found")
	ErrReportConflict     = errors.New("worker report submission conflicts with a previous submission")
	ErrStaleWorkerState   = errors.New("worker review state is stale")
	ErrActionConflict     = errors.New("worker action request conflicts with a previous request")
	ErrReviewIneligible   = errors.New("worker report is not eligible for acceptance")
	ErrCleanupBlocked     = errors.New("worker cleanup is blocked")
	ErrWorkerActionDenied = errors.New("worker action is not authorized")
)

func normalizedDelegationMode(value string) string {
	mode, ok := normalizeDelegationMode(value)
	if !ok {
		return DelegationModeAdvisory
	}
	return mode
}

func nowMillis() int64 { return time.Now().UTC().UnixMilli() }

func (s *Store) withTx(ctx context.Context, fn func(*sqlx.Tx) error) error {
	if s == nil || s.db == nil {
		return errors.New("project store is unavailable")
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) lockReviewRow(ctx context.Context, tx *sqlx.Tx, workerTaskID string) (*WorkerReview, error) {
	clause := s.projectRowLockClause()
	var review WorkerReview
	err := tx.GetContext(ctx, &review, s.db.Rebind(`
		SELECT worker_task_id, project_id, generation, auto_archive, state,
			latest_report_id, blocked_reason, cleanup_epoch, updated_at
		FROM project_worker_reviews WHERE worker_task_id = ?`+clause), workerTaskID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkerNotFound
	}
	if err != nil {
		return nil, err
	}
	return &review, nil
}

func (s *Store) GetReview(ctx context.Context, workerTaskID string) (*WorkerReview, error) {
	var review WorkerReview
	err := s.db.GetContext(ctx, &review, s.db.Rebind(`
		SELECT worker_task_id, project_id, generation, auto_archive, state,
			latest_report_id, blocked_reason, cleanup_epoch, updated_at
		FROM project_worker_reviews WHERE worker_task_id = ?`), workerTaskID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkerNotFound
	}
	if err != nil {
		return nil, err
	}
	return &review, nil
}

func (s *Store) EnsureReview(ctx context.Context, review WorkerReview) error {
	if review.Generation <= 0 {
		review.Generation = 1
	}
	if review.State == "" {
		review.State = WorkerStateWorking
	}
	if review.UpdatedAt == 0 {
		review.UpdatedAt = nowMillis()
	}
	_, err := s.db.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO project_worker_reviews (
			worker_task_id, project_id, generation, auto_archive, state,
			latest_report_id, blocked_reason, cleanup_epoch, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (worker_task_id) DO NOTHING
	`), review.WorkerTaskID, review.ProjectID, review.Generation, review.AutoArchive,
		review.State, review.LatestReportID, review.BlockedReason, review.CleanupEpoch, review.UpdatedAt)
	return err
}

func (s *Store) AdvanceWorkerGeneration(ctx context.Context, workerTaskID string, keepState bool) (*WorkerReview, error) {
	var review *WorkerReview
	err := s.withTx(ctx, func(tx *sqlx.Tx) error {
		current, err := s.lockReviewRow(ctx, tx, workerTaskID)
		if err != nil {
			return err
		}
		nextState := WorkerStateWorking
		if keepState {
			nextState = current.State
		}
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`
			UPDATE project_worker_reviews
			SET generation = generation + 1, state = ?, latest_report_id = '',
				blocked_reason = '', updated_at = ?
			WHERE worker_task_id = ?
		`), nextState, nowMillis(), workerTaskID); err != nil {
			return err
		}
		current.Generation++
		current.State = nextState
		current.LatestReportID = ""
		current.BlockedReason = ""
		review = current
		return nil
	})
	return review, err
}

// AdvanceWorkerReviewGeneration bumps a worker's generation once for a new
// input admission or revision, invalidating the previous latest report.
func (s *Store) AdvanceWorkerReviewGeneration(ctx context.Context, workerTaskID string, keepState bool) (*WorkerReview, error) {
	return s.AdvanceWorkerGeneration(ctx, workerTaskID, keepState)
}

// RecordWorkerActionWithGeneration advances the review and records the
// admitted action result as one database transaction.
func (s *Store) RecordWorkerActionWithGeneration(
	ctx context.Context,
	expected *WorkerReview,
	requestID, payloadHash, resultJSON string,
) (storedResult string, replayed bool, next *WorkerReview, err error) {
	if expected == nil || strings.TrimSpace(requestID) == "" {
		return "", false, nil, ErrInvalidWorkerRequest
	}
	err = s.withTx(ctx, func(tx *sqlx.Tx) error {
		current, err := s.lockReviewRow(ctx, tx, expected.WorkerTaskID)
		if err != nil {
			return err
		}
		var action struct {
			PayloadHash string `db:"payload_hash"`
			ResultJSON  string `db:"result_json"`
		}
		err = tx.GetContext(ctx, &action, s.db.Rebind(`
			SELECT payload_hash, result_json FROM project_worker_actions
			WHERE worker_task_id = ? AND request_id = ?
		`), expected.WorkerTaskID, requestID)
		if err == nil {
			if action.PayloadHash != payloadHash {
				return ErrActionConflict
			}
			storedResult = action.ResultJSON
			replayed = true
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if current.Generation != expected.Generation || current.State != expected.State || current.LatestReportID != expected.LatestReportID {
			return ErrStaleWorkerState
		}
		now := nowMillis()
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`
			UPDATE project_worker_reviews
			SET generation = generation + 1, state = ?, latest_report_id = '',
				blocked_reason = '', updated_at = ?
			WHERE worker_task_id = ?
		`), WorkerStateWorking, now, expected.WorkerTaskID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`
			INSERT INTO project_worker_actions (worker_task_id, request_id, payload_hash, result_json, created_at)
			VALUES (?, ?, ?, ?, ?)
		`), expected.WorkerTaskID, requestID, payloadHash, resultJSON, now); err != nil {
			return err
		}
		current.Generation++
		current.State = WorkerStateWorking
		current.LatestReportID = ""
		current.BlockedReason = ""
		current.UpdatedAt = now
		next = current
		storedResult = resultJSON
		return nil
	})
	return storedResult, replayed, next, err
}

func (s *Store) UpdateReview(ctx context.Context, review *WorkerReview) error {
	if review == nil {
		return ErrWorkerNotFound
	}
	review.UpdatedAt = nowMillis()
	result, err := s.db.ExecContext(ctx, s.db.Rebind(`
		UPDATE project_worker_reviews
		SET project_id = ?, generation = ?, auto_archive = ?, state = ?,
			latest_report_id = ?, blocked_reason = ?, cleanup_epoch = ?, updated_at = ?
		WHERE worker_task_id = ?
	`), review.ProjectID, review.Generation, review.AutoArchive, review.State,
		review.LatestReportID, review.BlockedReason, review.CleanupEpoch, review.UpdatedAt, review.WorkerTaskID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrWorkerNotFound
	}
	return nil
}

func (s *Store) ListReviewsByProject(ctx context.Context, projectID string) (map[string]*WorkerReview, error) {
	var rows []WorkerReview
	if err := s.db.SelectContext(ctx, &rows, s.db.Rebind(`
		SELECT worker_task_id, project_id, generation, auto_archive, state,
			latest_report_id, blocked_reason, cleanup_epoch, updated_at
		FROM project_worker_reviews WHERE project_id = ?
	`), projectID); err != nil {
		return nil, err
	}
	result := make(map[string]*WorkerReview, len(rows))
	for i := range rows {
		result[rows[i].WorkerTaskID] = &rows[i]
	}
	return result, nil
}

func (s *Store) nextEventSeqTx(ctx context.Context, tx *sqlx.Tx, projectID string) (int64, error) {
	clause := s.projectRowLockClause()
	var seq int64
	if err := tx.GetContext(ctx, &seq, s.db.Rebind(`SELECT next_event_seq FROM agent_projects WHERE id = ?`+clause), projectID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	seq++
	if _, err := tx.ExecContext(ctx, s.db.Rebind(`UPDATE agent_projects SET next_event_seq = ? WHERE id = ?`), seq, projectID); err != nil {
		return 0, err
	}
	return seq, nil
}

func (s *Store) GetReportBySubmission(ctx context.Context, workerTaskID string, generation int64, submissionID string) (*WorkerReport, error) {
	var row struct {
		ID           string `db:"id"`
		WorkerTaskID string `db:"worker_task_id"`
		ProjectID    string `db:"project_id"`
		Generation   int64  `db:"generation"`
		TurnID       string `db:"turn_id"`
		SubmissionID string `db:"submission_id"`
		Summary      string `db:"summary"`
		Artifacts    string `db:"artifacts_json"`
		CreatedAt    int64  `db:"created_at"`
	}
	err := s.db.GetContext(ctx, &row, s.db.Rebind(`
		SELECT id, worker_task_id, project_id, generation, turn_id, submission_id,
			summary, artifacts_json, created_at
		FROM project_worker_reports
		WHERE worker_task_id = ? AND generation = ? AND submission_id = ?
	`), workerTaskID, generation, submissionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	report := &WorkerReport{
		ID: row.ID, WorkerTaskID: row.WorkerTaskID, ProjectID: row.ProjectID,
		Generation: row.Generation, TurnID: row.TurnID, SubmissionID: row.SubmissionID,
		Summary: row.Summary, Artifacts: []string{}, CreatedAt: row.CreatedAt,
	}
	_ = json.Unmarshal([]byte(row.Artifacts), &report.Artifacts)
	if report.Artifacts == nil {
		report.Artifacts = []string{}
	}
	return report, nil
}

func (s *Store) GetReport(ctx context.Context, reportID string) (*WorkerReport, error) {
	var row struct {
		ID           string `db:"id"`
		WorkerTaskID string `db:"worker_task_id"`
		ProjectID    string `db:"project_id"`
		Generation   int64  `db:"generation"`
		TurnID       string `db:"turn_id"`
		SubmissionID string `db:"submission_id"`
		Summary      string `db:"summary"`
		Artifacts    string `db:"artifacts_json"`
		CreatedAt    int64  `db:"created_at"`
	}
	err := s.db.GetContext(ctx, &row, s.db.Rebind(`
		SELECT id, worker_task_id, project_id, generation, turn_id, submission_id,
			summary, artifacts_json, created_at
		FROM project_worker_reports WHERE id = ?
	`), reportID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	report := &WorkerReport{
		ID: row.ID, WorkerTaskID: row.WorkerTaskID, ProjectID: row.ProjectID,
		Generation: row.Generation, TurnID: row.TurnID, SubmissionID: row.SubmissionID,
		Summary: row.Summary, Artifacts: []string{}, CreatedAt: row.CreatedAt,
	}
	_ = json.Unmarshal([]byte(row.Artifacts), &report.Artifacts)
	if report.Artifacts == nil {
		report.Artifacts = []string{}
	}
	return report, nil
}

func (s *Store) LatestReport(ctx context.Context, workerTaskID string) (*WorkerReport, error) {
	var id string
	err := s.db.GetContext(ctx, &id, s.db.Rebind(`SELECT latest_report_id FROM project_worker_reviews WHERE worker_task_id = ?`), workerTaskID)
	if errors.Is(err, sql.ErrNoRows) || id == "" {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.GetReport(ctx, id)
}

// InsertReportAndEvent stores a report and an outbox event in the same
// transaction, assigning the next project sequence number.
func (s *Store) InsertReportAndEvent(ctx context.Context, report *WorkerReport, event *ProjectWorkerEvent) error {
	artifacts, err := json.Marshal(report.Artifacts)
	if err != nil {
		return err
	}
	if event.PayloadJSON == "" {
		event.PayloadJSON = "{}"
	}
	return s.withTx(ctx, func(tx *sqlx.Tx) error {
		current := &WorkerReview{WorkerTaskID: report.WorkerTaskID}
		clause := s.projectRowLockClause()
		if err := tx.GetContext(ctx, current, s.db.Rebind(`
			SELECT worker_task_id, project_id, generation, auto_archive, state,
				latest_report_id, blocked_reason, cleanup_epoch, updated_at
			FROM project_worker_reviews WHERE worker_task_id = ?`+clause), report.WorkerTaskID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrStaleWorkerState
			}
			return err
		}
		if current.Generation != report.Generation || current.State != WorkerStateWorking {
			return ErrStaleWorkerState
		}
		seq, err := s.nextEventSeqTx(ctx, tx, event.ProjectID)
		if err != nil {
			return err
		}
		event.Seq = seq
		event.CreatedAt = nowMillis()
		event.UpdatedAt = event.CreatedAt
		if event.Delivery == "" {
			event.Delivery = ReportDeliveryPending
		}
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`
			INSERT INTO project_worker_reports (
				id, worker_task_id, project_id, generation, turn_id, submission_id,
				summary, artifacts_json, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`), report.ID, report.WorkerTaskID, report.ProjectID, report.Generation,
			report.TurnID, report.SubmissionID, report.Summary, string(artifacts), report.CreatedAt); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`
			INSERT INTO project_worker_events (
				id, project_id, seq, session_id, incarnation, kind, source_id,
				delivery, attempts, last_error, payload_json, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`), event.ID, event.ProjectID, event.Seq, event.SessionID, event.Incarnation,
			event.Kind, event.SourceID, event.Delivery, event.Attempts, event.LastError,
			event.PayloadJSON, event.CreatedAt, event.UpdatedAt); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`
			UPDATE project_worker_reviews
			SET latest_report_id = ?, updated_at = ?
			WHERE worker_task_id = ? AND generation = ?
		`), report.ID, nowMillis(), report.WorkerTaskID, report.Generation); err != nil {
			return err
		}
		return nil
	})
}

func (s *Store) InsertWorkerEvent(ctx context.Context, event *ProjectWorkerEvent) error {
	if event.PayloadJSON == "" {
		event.PayloadJSON = "{}"
	}
	return s.withTx(ctx, func(tx *sqlx.Tx) error {
		seq, err := s.nextEventSeqTx(ctx, tx, event.ProjectID)
		if err != nil {
			return err
		}
		event.Seq = seq
		event.CreatedAt = nowMillis()
		event.UpdatedAt = event.CreatedAt
		if event.Delivery == "" {
			event.Delivery = ReportDeliveryPending
		}
		_, err = tx.ExecContext(ctx, s.db.Rebind(`
			INSERT INTO project_worker_events (
				id, project_id, seq, session_id, incarnation, kind, source_id,
				delivery, attempts, last_error, payload_json, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`), event.ID, event.ProjectID, event.Seq, event.SessionID, event.Incarnation,
			event.Kind, event.SourceID, event.Delivery, event.Attempts, event.LastError,
			event.PayloadJSON, event.CreatedAt, event.UpdatedAt)
		return err
	})
}

func (s *Store) GetEvent(ctx context.Context, eventID string) (*ProjectWorkerEvent, error) {
	var event ProjectWorkerEvent
	err := s.db.GetContext(ctx, &event, s.db.Rebind(`
		SELECT id, project_id, seq, session_id, incarnation, kind, source_id,
			delivery, attempts, last_error, payload_json, created_at, updated_at
		FROM project_worker_events WHERE id = ?
	`), eventID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &event, nil
}

func (s *Store) GetEventBySource(ctx context.Context, kind, sourceID string) (*ProjectWorkerEvent, error) {
	var event ProjectWorkerEvent
	err := s.db.GetContext(ctx, &event, s.db.Rebind(`
		SELECT id, project_id, seq, session_id, incarnation, kind, source_id,
			delivery, attempts, last_error, payload_json, created_at, updated_at
		FROM project_worker_events WHERE kind = ? AND source_id = ?
	`), kind, sourceID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &event, nil
}

func (s *Store) ListPendingEvents(ctx context.Context, projectID string) ([]ProjectWorkerEvent, error) {
	var events []ProjectWorkerEvent
	query := `
		SELECT id, project_id, seq, session_id, incarnation, kind, source_id,
			delivery, attempts, last_error, payload_json, created_at, updated_at
		FROM project_worker_events
		WHERE delivery IN ('pending','queued')`
	args := []any{}
	if projectID != "" {
		query += ` AND project_id = ?`
		args = append(args, projectID)
	}
	query += ` ORDER BY project_id, seq`
	if err := s.db.SelectContext(ctx, &events, s.db.Rebind(query), args...); err != nil {
		return nil, err
	}
	return events, nil
}

func (s *Store) UpdateEventDelivery(ctx context.Context, eventID, sessionID, incarnation, delivery, lastError string) error {
	if delivery == "" {
		delivery = ReportDeliveryPending
	}
	result, err := s.db.ExecContext(ctx, s.db.Rebind(`
		UPDATE project_worker_events
		SET session_id = CASE WHEN ? <> '' THEN ? ELSE session_id END,
			incarnation = CASE WHEN ? <> '' THEN ? ELSE incarnation END,
			delivery = ?, last_error = ?, attempts = attempts + 1, updated_at = ?
		WHERE id = ?
	`), sessionID, sessionID, incarnation, incarnation, delivery, lastError, nowMillis(), eventID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

// FreezeProjectOutput suspends undelivered report/question outbox rows when
// a project is archived. Queued task messages are purged by the project
// archive cascade, so events return to pending and their local receipts are
// cleared; a later explicit open/retry can admit them again.
func (s *Store) FreezeProjectOutput(ctx context.Context, projectID string) error {
	return s.withTx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`
			DELETE FROM project_queue_receipts
			WHERE event_id IN (SELECT id FROM project_worker_events WHERE project_id = ?)
		`), projectID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, s.db.Rebind(`
			UPDATE project_worker_events
			SET delivery = 'pending', session_id = '', incarnation = '', last_error = 'project archived', updated_at = ?
			WHERE project_id = ? AND delivery IN ('pending', 'queued')
		`), nowMillis(), projectID)
		return err
	})
}

func (s *Store) RecordQueueReceipt(ctx context.Context, eventID, messageID string, consumed bool) error {
	var consumedAt any
	if consumed {
		consumedAt = nowMillis()
	}
	_, err := s.db.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO project_queue_receipts (event_id, message_id, consumed_at)
		VALUES (?, ?, ?)
		ON CONFLICT (event_id) DO UPDATE SET
			message_id = COALESCE(project_queue_receipts.message_id, EXCLUDED.message_id),
			consumed_at = COALESCE(project_queue_receipts.consumed_at, EXCLUDED.consumed_at)
	`), eventID, messageID, consumedAt)
	return err
}

func (s *Store) GetQueueReceipt(ctx context.Context, eventID string) (messageID string, consumedAt *int64, err error) {
	var msg sql.NullString
	var consumed sql.NullInt64
	err = s.db.QueryRowxContext(ctx, s.db.Rebind(`
		SELECT message_id, consumed_at FROM project_queue_receipts WHERE event_id = ?
	`), eventID).Scan(&msg, &consumed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	if msg.Valid {
		messageID = msg.String
	}
	if consumed.Valid {
		v := consumed.Int64
		consumedAt = &v
	}
	return messageID, consumedAt, nil
}

func (s *Store) RecordWorkerAction(ctx context.Context, workerTaskID, requestID, payloadHash, resultJSON string) error {
	return s.withTx(ctx, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, s.db.Rebind(`
			INSERT INTO project_worker_actions (worker_task_id, request_id, payload_hash, result_json, created_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (worker_task_id, request_id) DO NOTHING
		`), workerTaskID, requestID, payloadHash, resultJSON, nowMillis())
		return err
	})
}

func (s *Store) GetWorkerAction(ctx context.Context, workerTaskID, requestID string) (payloadHash, resultJSON string, found bool, err error) {
	var row struct {
		PayloadHash string `db:"payload_hash"`
		ResultJSON  string `db:"result_json"`
	}
	err = s.db.GetContext(ctx, &row, s.db.Rebind(`
		SELECT payload_hash, result_json FROM project_worker_actions
		WHERE worker_task_id = ? AND request_id = ?
	`), workerTaskID, requestID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return row.PayloadHash, row.ResultJSON, true, nil
}

// AcceptReport atomically records the handoff and advances the review state.
func (s *Store) AcceptReport(ctx context.Context, review *WorkerReview, report *WorkerReport, handoffArchiveState string) error {
	artifacts, err := json.Marshal(report.Artifacts)
	if err != nil {
		return err
	}
	acceptedAt := nowMillis()
	return s.withTx(ctx, func(tx *sqlx.Tx) error {
		current, err := s.lockReviewRow(ctx, tx, review.WorkerTaskID)
		if err != nil {
			return err
		}
		if current.Generation != review.Generation || current.LatestReportID != report.ID {
			return ErrStaleWorkerState
		}
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`
			INSERT INTO project_worker_handoffs (
				report_id, project_id, worker_task_id, generation, summary,
				artifacts_json, accepted_at, archive_state
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`), report.ID, report.ProjectID, report.WorkerTaskID, report.Generation,
			report.Summary, string(artifacts), acceptedAt, handoffArchiveState); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`
			UPDATE project_worker_reviews
			SET state = ?, blocked_reason = '', updated_at = ?
			WHERE worker_task_id = ? AND generation = ? AND latest_report_id = ?
		`), review.State, nowMillis(), review.WorkerTaskID, review.Generation, report.ID); err != nil {
			return err
		}
		return nil
	})
}

func (s *Store) GetHandoffByReport(ctx context.Context, reportID string) (*WorkerHandoff, error) {
	var row struct {
		ReportID     string `db:"report_id"`
		ProjectID    string `db:"project_id"`
		WorkerTaskID string `db:"worker_task_id"`
		Generation   int64  `db:"generation"`
		Summary      string `db:"summary"`
		Artifacts    string `db:"artifacts_json"`
		AcceptedAt   int64  `db:"accepted_at"`
		ArchiveState string `db:"archive_state"`
	}
	err := s.db.GetContext(ctx, &row, s.db.Rebind(`
		SELECT report_id, project_id, worker_task_id, generation, summary,
			artifacts_json, accepted_at, archive_state
		FROM project_worker_handoffs WHERE report_id = ?
	`), reportID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	handoff := &WorkerHandoff{
		ReportID: row.ReportID, ProjectID: row.ProjectID, WorkerTaskID: row.WorkerTaskID,
		Generation: row.Generation, Summary: row.Summary, Artifacts: []string{},
		AcceptedAt: row.AcceptedAt, ArchiveState: row.ArchiveState,
	}
	_ = json.Unmarshal([]byte(row.Artifacts), &handoff.Artifacts)
	if handoff.Artifacts == nil {
		handoff.Artifacts = []string{}
	}
	return handoff, nil
}

func (s *Store) UpdateHandoffArchiveState(ctx context.Context, reportID, state string) error {
	result, err := s.db.ExecContext(ctx, s.db.Rebind(`
		UPDATE project_worker_handoffs SET archive_state = ? WHERE report_id = ?
	`), state, reportID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateHandoffArtifacts(ctx context.Context, reportID string, artifacts []string) error {
	encoded, err := json.Marshal(artifacts)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.db.Rebind(`UPDATE project_worker_handoffs SET artifacts_json = ? WHERE report_id = ?`), string(encoded), reportID)
	return err
}

func (s *Store) ListPendingArchiveReviews(ctx context.Context) ([]*WorkerReview, error) {
	var rows []WorkerReview
	if err := s.db.SelectContext(ctx, &rows, s.db.Rebind(`
		SELECT worker_task_id, project_id, generation, auto_archive, state,
			latest_report_id, blocked_reason, cleanup_epoch, updated_at
		FROM project_worker_reviews WHERE state IN ('archive_pending','archive_blocked')
	`)); err != nil {
		return nil, err
	}
	result := make([]*WorkerReview, 0, len(rows))
	for i := range rows {
		result = append(result, &rows[i])
	}
	return result, nil
}

func (s *Store) ListHistory(ctx context.Context, projectID, cursor string, limit int) ([]HistoryItem, string, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	query := `SELECT report_id, project_id, worker_task_id, generation, summary,
		artifacts_json, accepted_at, archive_state
		FROM project_worker_handoffs WHERE project_id = ?`
	args := []any{projectID}
	if cursor != "" {
		acceptedAt, reportID, err := parseHistoryCursor(cursor)
		if err != nil {
			return nil, "", err
		}
		query += ` AND (accepted_at > ? OR (accepted_at = ? AND report_id > ?))`
		args = append(args, acceptedAt, acceptedAt, reportID)
	}
	query += ` ORDER BY accepted_at ASC, report_id ASC LIMIT ?`
	args = append(args, limit+1)
	var rows []struct {
		ReportID     string `db:"report_id"`
		ProjectID    string `db:"project_id"`
		WorkerTaskID string `db:"worker_task_id"`
		Generation   int64  `db:"generation"`
		Summary      string `db:"summary"`
		Artifacts    string `db:"artifacts_json"`
		AcceptedAt   int64  `db:"accepted_at"`
		ArchiveState string `db:"archive_state"`
	}
	if err := s.db.SelectContext(ctx, &rows, s.db.Rebind(query), args...); err != nil {
		return nil, "", err
	}
	nextCursor := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		nextCursor = fmt.Sprintf("%d:%s", last.AcceptedAt, last.ReportID)
	}
	items := make([]HistoryItem, 0, len(rows))
	for _, row := range rows {
		artifacts := []string{}
		_ = json.Unmarshal([]byte(row.Artifacts), &artifacts)
		items = append(items, HistoryItem{
			WorkerTaskID: row.WorkerTaskID, Generation: row.Generation,
			ReportID: row.ReportID, Summary: row.Summary, Artifacts: artifacts,
			AcceptedAt: row.AcceptedAt, ArchiveState: row.ArchiveState,
			HistoryLink: fmt.Sprintf("/t/%s?report=%s", row.WorkerTaskID, row.ReportID),
		})
	}
	return items, nextCursor, nil
}

func parseHistoryCursor(cursor string) (int64, string, error) {
	separator := strings.IndexByte(cursor, ':')
	if separator <= 0 || separator == len(cursor)-1 {
		return 0, "", fmt.Errorf("%w: invalid history cursor", ErrInvalidProject)
	}
	value, err := strconv.ParseInt(cursor[:separator], 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("%w: invalid history cursor", ErrInvalidProject)
	}
	return value, cursor[separator+1:], nil
}

func (s *Store) projectRowLockClause() string {
	if s.db.DriverName() == "sqlite3" || s.db.DriverName() == "sqlite" {
		return ""
	}
	return " FOR UPDATE"
}
