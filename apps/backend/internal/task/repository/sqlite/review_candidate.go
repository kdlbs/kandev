package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

const workflowReviewCandidateColumns = `candidate_ref, task_id, workspace_id, workflow_id,
	source_step_id, destination_step_id, source_entry_id, source_session_id,
	reviewer_session_id, request_id, lineage_id, source_signal_id,
	generation, evidence_version, review_state, disposition, input_digest, input_generation,
	created_at, updated_at`

const workflowReviewFindingColumns = `finding_id, task_id, lineage_id, candidate_ref,
	request_id, author_session_id, status, created_at, updated_at`

type reviewCandidateScanner interface {
	Scan(...any) error
}

func scanWorkflowReviewCandidate(row reviewCandidateScanner) (*models.WorkflowReviewCandidate, error) {
	var candidate models.WorkflowReviewCandidate
	err := row.Scan(
		&candidate.CandidateRef, &candidate.TaskID, &candidate.WorkspaceID, &candidate.WorkflowID,
		&candidate.SourceStepID, &candidate.DestinationStepID, &candidate.SourceEntryID,
		&candidate.SourceSessionID, &candidate.ReviewerSessionID, &candidate.RequestID,
		&candidate.LineageID, &candidate.SourceSignalID, &candidate.Generation,
		&candidate.EvidenceVersion, &candidate.ReviewState, &candidate.Disposition,
		&candidate.InputDigest, &candidate.InputGeneration, &candidate.CreatedAt, &candidate.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &candidate, nil
}

func scanWorkflowReviewFinding(row reviewCandidateScanner) (*models.WorkflowReviewFinding, error) {
	var finding models.WorkflowReviewFinding
	err := row.Scan(
		&finding.FindingID, &finding.TaskID, &finding.LineageID, &finding.CandidateRef,
		&finding.RequestID, &finding.AuthorSessionID, &finding.Status,
		&finding.CreatedAt, &finding.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &finding, nil
}

// CreateWorkflowReviewCandidate persists one offered review candidate. A
// repeated source signal returns the same candidate instead of minting a
// second finding lineage.
func (r *Repository) CreateWorkflowReviewCandidate(
	ctx context.Context,
	candidate *models.WorkflowReviewCandidate,
) (*models.WorkflowReviewCandidate, bool, error) {
	return r.createWorkflowReviewCandidate(ctx, candidate, "")
}

// RenewWorkflowReviewCandidate retires the previous request and inserts its
// successor under the same task lock. Concurrent discoveries can only replace
// the request they actually observed.
func (r *Repository) RenewWorkflowReviewCandidate(
	ctx context.Context, previous *models.WorkflowReviewCandidate, digest string, generation int64,
) (*models.WorkflowReviewCandidate, bool, error) {
	if previous == nil || previous.CandidateRef == "" {
		return nil, false, models.ErrWorkflowReviewNotFound
	}
	renewed := *previous
	renewed.CandidateRef = ""
	renewed.RequestID = ""
	renewed.SourceSignalID = ""
	renewed.Generation++
	renewed.EvidenceVersion++
	renewed.ReviewState = models.WorkflowReviewStateRequested
	renewed.Disposition = ""
	renewed.InputDigest = digest
	renewed.InputGeneration = generation
	return r.createWorkflowReviewCandidate(ctx, &renewed, previous.CandidateRef)
}

func (r *Repository) createWorkflowReviewCandidate(
	ctx context.Context, candidate *models.WorkflowReviewCandidate, previousRef string,
) (*models.WorkflowReviewCandidate, bool, error) {
	if !workflowReviewCandidateIdentityComplete(candidate) {
		return nil, false, errors.New("workflow review candidate identity is incomplete")
	}
	if err := r.ensureWorkflowReviewInputTriggers(ctx); err != nil {
		return nil, false, err
	}
	prepareWorkflowReviewCandidate(candidate, r.nowUTC())
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, candidate.TaskID); err != nil {
		return nil, false, err
	}
	existing, replay, err := workflowReviewCandidateReplayTx(ctx, tx, r.db, candidate)
	if err != nil {
		return nil, false, err
	}
	if replay {
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}
		return existing, false, nil
	}
	generation, err := workflowReviewInputGenerationQuery(
		ctx, tx, r.db.Rebind, r.db.DriverName(), candidate.TaskID, true,
	)
	if err != nil {
		return nil, false, err
	}
	if previousRef != "" {
		if generation != candidate.InputGeneration {
			return nil, false, models.ErrWorkflowReviewStale
		}
		changed, err := retireWorkflowReviewForRenewalTx(ctx, tx, r.db, previousRef, candidate)
		if err != nil || !changed {
			return nil, false, err
		}
	}
	candidate.InputGeneration = generation
	if err := insertWorkflowReviewCandidateTx(ctx, tx, r.db, candidate); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	copyCandidate := *candidate
	return &copyCandidate, true, nil
}

func retireWorkflowReviewForRenewalTx(
	ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, previousRef string, next *models.WorkflowReviewCandidate,
) (bool, error) {
	result, err := tx.ExecContext(ctx, db.Rebind(`UPDATE workflow_review_candidates
		SET review_state = ?, disposition = '', updated_at = ?
		WHERE task_id = ? AND candidate_ref = ? AND review_state NOT IN (?, ?)
		AND candidate_ref = (
			SELECT candidate_ref FROM workflow_review_candidates WHERE task_id = ?
			ORDER BY generation DESC, updated_at DESC, created_at DESC LIMIT 1
		)`),
		models.WorkflowReviewStateStale, next.CreatedAt, next.TaskID, previousRef,
		models.WorkflowReviewStateStale, models.WorkflowReviewStateSkipped, next.TaskID)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}

func workflowReviewCandidateIdentityComplete(candidate *models.WorkflowReviewCandidate) bool {
	return candidate != nil && strings.TrimSpace(candidate.TaskID) != "" &&
		strings.TrimSpace(candidate.WorkspaceID) != "" && strings.TrimSpace(candidate.SourceStepID) != "" &&
		strings.TrimSpace(candidate.SourceSessionID) != ""
}

func prepareWorkflowReviewCandidate(candidate *models.WorkflowReviewCandidate, now time.Time) {
	if candidate.CandidateRef == "" {
		candidate.CandidateRef = models.NewWorkflowReviewID("revcand_")
	}
	if candidate.RequestID == "" {
		candidate.RequestID = models.NewWorkflowReviewID("revreq_")
	}
	if candidate.LineageID == "" {
		candidate.LineageID = models.NewWorkflowReviewID("revline_")
	}
	if candidate.Generation <= 0 {
		candidate.Generation = 1
	}
	if candidate.EvidenceVersion <= 0 {
		candidate.EvidenceVersion = 1
	}
	if candidate.ReviewState == "" {
		candidate.ReviewState = models.WorkflowReviewStateRequested
	}
	candidate.CreatedAt = now
	candidate.UpdatedAt = now
}

func workflowReviewCandidateReplayTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	candidate *models.WorkflowReviewCandidate,
) (*models.WorkflowReviewCandidate, bool, error) {
	if candidate.SourceSignalID == "" {
		return nil, false, nil
	}
	existing, err := workflowReviewCandidateBySignalTx(ctx, tx, db, candidate.TaskID, candidate.SourceSignalID)
	if err != nil || existing == nil {
		return nil, false, err
	}
	return existing, true, nil
}

func insertWorkflowReviewCandidateTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	candidate *models.WorkflowReviewCandidate,
) error {
	_, err := tx.ExecContext(ctx, db.Rebind(`INSERT INTO workflow_review_candidates (`+workflowReviewCandidateColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		candidate.CandidateRef, candidate.TaskID, candidate.WorkspaceID, candidate.WorkflowID,
		candidate.SourceStepID, candidate.DestinationStepID, candidate.SourceEntryID,
		candidate.SourceSessionID, candidate.ReviewerSessionID, candidate.RequestID,
		candidate.LineageID, candidate.SourceSignalID, candidate.Generation,
		candidate.EvidenceVersion, candidate.ReviewState, candidate.Disposition,
		candidate.InputDigest, candidate.InputGeneration, candidate.CreatedAt.UTC(), candidate.UpdatedAt.UTC())
	if err != nil {
		return fmt.Errorf("create workflow review candidate: %w", err)
	}
	return nil
}

func workflowReviewCandidateBySignalTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	taskID, signalID string,
) (*models.WorkflowReviewCandidate, error) {
	row := tx.QueryRowxContext(ctx, db.Rebind(`SELECT `+workflowReviewCandidateColumns+`
		FROM workflow_review_candidates WHERE task_id = ? AND source_signal_id = ?`), taskID, signalID)
	candidate, err := scanWorkflowReviewCandidate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return candidate, err
}

// GetWorkflowReviewCandidate reads one candidate by opaque reference.
func (r *Repository) GetWorkflowReviewCandidate(
	ctx context.Context,
	candidateRef string,
) (*models.WorkflowReviewCandidate, error) {
	row := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`SELECT `+workflowReviewCandidateColumns+`
		FROM workflow_review_candidates WHERE candidate_ref = ?`), candidateRef)
	candidate, err := scanWorkflowReviewCandidate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, models.ErrWorkflowReviewNotFound
	}
	return candidate, err
}

// GetLatestWorkflowReviewCandidate returns the newest candidate for a task.
func (r *Repository) GetLatestWorkflowReviewCandidate(
	ctx context.Context,
	taskID string,
) (*models.WorkflowReviewCandidate, error) {
	row := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`SELECT `+workflowReviewCandidateColumns+`
		FROM workflow_review_candidates WHERE task_id = ?
		ORDER BY generation DESC, updated_at DESC, created_at DESC LIMIT 1`), taskID)
	candidate, err := scanWorkflowReviewCandidate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return candidate, err
}

// BindWorkflowReviewReviewer assigns the distinct recipient of a committed
// route to the newest unassigned candidate for that destination step. A
// self-assignment stays unbound for explicit reassignment.
func (r *Repository) BindWorkflowReviewReviewer(
	ctx context.Context,
	taskID, destinationStepID, reviewerSessionID string,
) (*models.WorkflowReviewCandidate, error) {
	if strings.TrimSpace(taskID) == "" || strings.TrimSpace(destinationStepID) == "" ||
		strings.TrimSpace(reviewerSessionID) == "" {
		return nil, nil
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, taskID); err != nil {
		return nil, err
	}
	row := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT `+workflowReviewCandidateColumns+`
		FROM workflow_review_candidates
		WHERE task_id = ? AND destination_step_id = ? AND reviewer_session_id = ''
		  AND review_state IN (?, ?)
		ORDER BY generation DESC, created_at DESC LIMIT 1`),
		taskID, destinationStepID, models.WorkflowReviewStateRequested, models.WorkflowReviewStateChangesRequested)
	candidate, err := scanWorkflowReviewCandidate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if candidate.SourceSessionID == reviewerSessionID {
		return nil, nil
	}
	now := r.nowUTC()
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_review_candidates
		SET reviewer_session_id = ?, updated_at = ? WHERE candidate_ref = ?`),
		reviewerSessionID, now.UTC(), candidate.CandidateRef); err != nil {
		return nil, err
	}
	candidate.ReviewerSessionID = reviewerSessionID
	candidate.UpdatedAt = now
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return candidate, nil
}

// ListWorkflowReviewCandidatesForSession returns candidates visible to one
// authenticated session without exposing other tasks.
func (r *Repository) ListWorkflowReviewCandidatesForSession(
	ctx context.Context,
	taskID, sessionID string,
) ([]*models.WorkflowReviewCandidate, error) {
	if strings.TrimSpace(taskID) == "" || strings.TrimSpace(sessionID) == "" {
		return nil, nil
	}
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`SELECT `+workflowReviewCandidateColumns+`
		FROM workflow_review_candidates
		WHERE task_id = ? AND (reviewer_session_id = ? OR source_session_id = ?)
		ORDER BY generation DESC, updated_at DESC LIMIT 32`), taskID, sessionID, sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var candidates []*models.WorkflowReviewCandidate
	for rows.Next() {
		candidate, scanErr := scanWorkflowReviewCandidate(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}

// ListOpenWorkflowReviewFindings reads open findings carried by a lineage.
func (r *Repository) ListOpenWorkflowReviewFindings(
	ctx context.Context,
	taskID, lineageID string,
) ([]*models.WorkflowReviewFinding, error) {
	if strings.TrimSpace(taskID) == "" || strings.TrimSpace(lineageID) == "" {
		return nil, nil
	}
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`SELECT `+workflowReviewFindingColumns+`
		FROM workflow_review_findings
		WHERE task_id = ? AND lineage_id = ? AND status = ?
		ORDER BY created_at, finding_id`), taskID, lineageID, models.WorkflowReviewFindingStateOpen)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var findings []*models.WorkflowReviewFinding
	for rows.Next() {
		finding, scanErr := scanWorkflowReviewFinding(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		findings = append(findings, finding)
	}
	return findings, rows.Err()
}

// MarkWorkflowReviewCandidateStale retires a candidate whose reviewed inputs
// changed. It keeps lineage findings for the successor request.
func (r *Repository) MarkWorkflowReviewCandidateStale(ctx context.Context, candidateRef string) (bool, error) {
	if strings.TrimSpace(candidateRef) == "" {
		return false, nil
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_review_candidates
		SET review_state = ?, disposition = '', updated_at = ?
		WHERE candidate_ref = ? AND review_state != ?`),
		models.WorkflowReviewStateStale, r.nowUTC().UTC(), candidateRef, models.WorkflowReviewStateStale)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}

// RecordWorkflowReviewMessage validates trusted actor and generation identity
// and records one structured review message. It never advances a workflow step.
func (r *Repository) RecordWorkflowReviewMessage(
	ctx context.Context,
	candidateRef, requestID, actorSessionID string,
	message *models.WorkflowReviewMessage,
) (*models.WorkflowReviewMessageResult, error) {
	if err := validateWorkflowReviewMessageInput(actorSessionID, message); err != nil {
		return nil, err
	}
	if err := r.ensureWorkflowReviewInputTriggers(ctx); err != nil {
		return nil, err
	}
	current, err := r.GetWorkflowReviewCandidate(ctx, candidateRef)
	if err != nil {
		return nil, err
	}
	return r.recordWorkflowReviewMessageTx(ctx, candidateRef, requestID, actorSessionID, current.TaskID, message)
}

func validateWorkflowReviewMessageInput(
	actorSessionID string,
	message *models.WorkflowReviewMessage,
) error {
	if message == nil {
		return models.ErrWorkflowReviewMessageInvalid
	}
	if err := message.Validate(); err != nil {
		return err
	}
	if actorSessionID == "" {
		return models.ErrWorkflowReviewForbidden
	}
	return nil
}

func (r *Repository) recordWorkflowReviewMessageTx(
	ctx context.Context,
	candidateRef, requestID, actorSessionID, taskID string,
	message *models.WorkflowReviewMessage,
) (*models.WorkflowReviewMessageResult, error) {
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, taskID); err != nil {
		return nil, err
	}
	current, err := workflowReviewCandidateByRefTx(ctx, tx, r.db, candidateRef)
	if err != nil {
		return nil, err
	}
	if err := validateWorkflowReviewRecordState(current, candidateRef, requestID, message); err != nil {
		return nil, err
	}
	if err := validateWorkflowReviewActor(current, actorSessionID, message.Kind); err != nil {
		return nil, err
	}
	if err := validateWorkflowReviewRelatedFindingsTx(ctx, tx, r.db, current, message.RelatedFindingIDs); err != nil {
		return nil, err
	}
	result, err := r.applyWorkflowReviewMessageTx(ctx, tx, current, actorSessionID, message)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func validateWorkflowReviewRecordState(
	current *models.WorkflowReviewCandidate,
	candidateRef, requestID string,
	message *models.WorkflowReviewMessage,
) error {
	if current.RequestID != requestID || message.CandidateRef != candidateRef ||
		current.ReviewState == models.WorkflowReviewStateStale ||
		current.ReviewState == models.WorkflowReviewStateSkipped {
		return models.ErrWorkflowReviewStale
	}
	return nil
}

func validateWorkflowReviewActor(
	candidate *models.WorkflowReviewCandidate,
	actorSessionID, kind string,
) error {
	switch kind {
	case models.WorkflowReviewKindVerdict, models.WorkflowReviewKindCorrection:
		if candidate.ReviewerSessionID == "" || candidate.ReviewerSessionID != actorSessionID {
			return models.ErrWorkflowReviewForbidden
		}
	case models.WorkflowReviewKindEvidence, models.WorkflowReviewKindReply:
		if actorSessionID != candidate.ReviewerSessionID && actorSessionID != candidate.SourceSessionID {
			return models.ErrWorkflowReviewForbidden
		}
	default:
		return models.ErrWorkflowReviewMessageInvalid
	}
	return nil
}

func validateWorkflowReviewRelatedFindingsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	candidate *models.WorkflowReviewCandidate,
	ids []string,
) error {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		var exists bool
		if err := tx.GetContext(ctx, &exists, db.Rebind(`SELECT EXISTS (
			SELECT 1 FROM workflow_review_findings
			WHERE task_id = ? AND lineage_id = ? AND finding_id = ?
		)`), candidate.TaskID, candidate.LineageID, id); err != nil {
			return err
		}
		if !exists {
			return models.ErrWorkflowReviewStale
		}
	}
	return nil
}

func (r *Repository) applyWorkflowReviewMessageTx(
	ctx context.Context,
	tx *sqlx.Tx,
	current *models.WorkflowReviewCandidate,
	actorSessionID string,
	message *models.WorkflowReviewMessage,
) (*models.WorkflowReviewMessageResult, error) {
	now := r.nowUTC()
	state, disposition := current.ReviewState, current.Disposition
	evidenceVersion := current.EvidenceVersion
	findingID := ""
	switch message.Kind {
	case models.WorkflowReviewKindCorrection:
		id, err := insertWorkflowReviewCorrectionTx(ctx, tx, r.db, current, actorSessionID, now)
		if err != nil {
			return nil, err
		}
		findingID = id
		state = models.WorkflowReviewStateChangesRequested
		disposition = models.WorkflowReviewDispositionChangesRequested
	case models.WorkflowReviewKindEvidence:
		version, nextState, nextDisposition, err := applyWorkflowReviewEvidence(current, message)
		if err != nil {
			return nil, err
		}
		evidenceVersion, state, disposition = version, nextState, nextDisposition
	case models.WorkflowReviewKindVerdict:
		if err := validateWorkflowReviewVerdictTx(ctx, tx, r.db, current, message, now); err != nil {
			return nil, err
		}
		state = workflowReviewStateForDisposition(message.Disposition)
		disposition = message.Disposition
	case models.WorkflowReviewKindReply:
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_review_candidates
		SET review_state = ?, disposition = ?, evidence_version = ?, updated_at = ?
		WHERE candidate_ref = ? AND request_id = ?`),
		state, disposition, evidenceVersion, now.UTC(), current.CandidateRef, current.RequestID); err != nil {
		return nil, err
	}
	openIDs, err := workflowReviewOpenFindingIDsTx(ctx, tx, r.db, current.TaskID, current.LineageID)
	if err != nil {
		return nil, err
	}
	return &models.WorkflowReviewMessageResult{
		CandidateRef: current.CandidateRef, RequestID: current.RequestID,
		Generation: current.Generation, EvidenceVersion: evidenceVersion,
		ReviewState: state, Disposition: disposition, FindingID: findingID,
		OpenFindingIDs: openIDs,
	}, nil
}

func insertWorkflowReviewCorrectionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	current *models.WorkflowReviewCandidate,
	actorSessionID string,
	now time.Time,
) (string, error) {
	findingID := models.NewWorkflowReviewID("revfind_")
	if _, err := tx.ExecContext(ctx, db.Rebind(`INSERT INTO workflow_review_findings (`+workflowReviewFindingColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`), findingID, current.TaskID, current.LineageID,
		current.CandidateRef, current.RequestID, actorSessionID,
		models.WorkflowReviewFindingStateOpen, now.UTC(), now.UTC()); err != nil {
		return "", err
	}
	return findingID, nil
}

func applyWorkflowReviewEvidence(
	current *models.WorkflowReviewCandidate,
	message *models.WorkflowReviewMessage,
) (int64, string, string, error) {
	if message.EvidenceVersion < current.EvidenceVersion {
		return 0, "", "", models.ErrWorkflowReviewStale
	}
	if message.EvidenceVersion > current.EvidenceVersion {
		return message.EvidenceVersion, models.WorkflowReviewStateRequested, "", nil
	}
	return current.EvidenceVersion, current.ReviewState, current.Disposition, nil
}

func validateWorkflowReviewVerdictTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	current *models.WorkflowReviewCandidate,
	message *models.WorkflowReviewMessage,
	now time.Time,
) error {
	if message.EvidenceVersion != 0 && message.EvidenceVersion != current.EvidenceVersion {
		return models.ErrWorkflowReviewStale
	}
	generation, err := workflowReviewInputGenerationQuery(
		ctx, tx, db.Rebind, db.DriverName(), current.TaskID, true,
	)
	if err != nil {
		return err
	}
	if generation != current.InputGeneration {
		return models.ErrWorkflowReviewStale
	}
	if message.Disposition != models.WorkflowReviewDispositionPass {
		return nil
	}
	for _, id := range message.RelatedFindingIDs {
		if err := resolveWorkflowReviewFindingTx(ctx, tx, db, current.TaskID, id, now); err != nil {
			return err
		}
	}
	open, err := openWorkflowReviewFindingsTx(ctx, tx, db, current.TaskID, current.LineageID)
	if err != nil {
		return err
	}
	if len(open) > 0 {
		return models.ErrWorkflowReviewStale
	}
	return nil
}

func workflowReviewOpenFindingIDsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	taskID, lineageID string,
) ([]string, error) {
	open, err := openWorkflowReviewFindingsTx(ctx, tx, db, taskID, lineageID)
	if err != nil {
		return nil, err
	}
	openIDs := make([]string, 0, len(open))
	for _, finding := range open {
		openIDs = append(openIDs, finding.FindingID)
	}
	return openIDs, nil
}

func workflowReviewStateForDisposition(disposition string) string {
	switch disposition {
	case models.WorkflowReviewDispositionPass:
		return models.WorkflowReviewStateApproved
	case models.WorkflowReviewDispositionBlocked:
		return models.WorkflowReviewStateBlocked
	default:
		return models.WorkflowReviewStateChangesRequested
	}
}

func openWorkflowReviewFindingsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	taskID, lineageID string,
) ([]*models.WorkflowReviewFinding, error) {
	rows, err := tx.QueryxContext(ctx, db.Rebind(`SELECT `+workflowReviewFindingColumns+`
		FROM workflow_review_findings WHERE task_id = ? AND lineage_id = ? AND status = ?
		ORDER BY created_at, finding_id`), taskID, lineageID, models.WorkflowReviewFindingStateOpen)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var findings []*models.WorkflowReviewFinding
	for rows.Next() {
		finding, scanErr := scanWorkflowReviewFinding(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		findings = append(findings, finding)
	}
	return findings, rows.Err()
}

func resolveWorkflowReviewFindingTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	taskID, findingID string,
	now time.Time,
) error {
	_, err := tx.ExecContext(ctx, db.Rebind(`UPDATE workflow_review_findings
		SET status = ?, updated_at = ? WHERE task_id = ? AND finding_id = ?`),
		models.WorkflowReviewFindingStateResolved, now.UTC(), taskID, findingID)
	return err
}

func workflowReviewCandidateByRefTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	candidateRef string,
) (*models.WorkflowReviewCandidate, error) {
	row := tx.QueryRowxContext(ctx, db.Rebind(`SELECT `+workflowReviewCandidateColumns+`
		FROM workflow_review_candidates WHERE candidate_ref = ?`), candidateRef)
	candidate, err := scanWorkflowReviewCandidate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, models.ErrWorkflowReviewNotFound
	}
	return candidate, err
}
