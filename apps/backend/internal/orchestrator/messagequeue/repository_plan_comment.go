package messagequeue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/plancomments"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/plancommenttx"
)

// InsertWithPlanComments admits one caller-identified queue row and consumes
// its exact task-owned plan comments in the same transaction. Comment-bearing
// entries deliberately bypass queue auto-merge so their durable replay ID is
// never discarded.
func (r *sqliteRepository) InsertWithPlanComments(
	ctx context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
	refs []models.TaskPlanCommentRef,
	requirePrimary bool,
	claim *QueueAttachmentClaim,
	maxPerSession int,
) (*models.TaskPlanCommentSnapshot, bool, error) {
	if msg == nil || msg.ID == "" {
		return nil, false, errors.New("client queue id is required")
	}
	if msg.TaskID != identity.TaskID || msg.SessionID != identity.SessionID {
		return nil, false, ErrSessionIdentityMismatch
	}
	release, err := plancommenttx.AcquireLocalAdmission(ctx, msg.TaskID)
	if err != nil {
		return nil, false, err
	}
	defer release()
	candidate := *msg
	tx, err := r.beginPlanCommentQueueAdmission(ctx, identity, &candidate)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	existing, replay, err := r.commitPlanCommentQueueReplay(ctx, tx, identity, &candidate, refs)
	if err != nil {
		return nil, false, err
	}
	if replay {
		*msg = *existing
		return nil, true, nil
	}
	if err := r.ensureQueueCapacity(ctx, tx, candidate.SessionID, maxPerSession); err != nil {
		return nil, false, err
	}
	if err := claimOptionalMessageAttachmentsTx(
		ctx, tx, &identity, claim, candidate.TaskID, candidate.SessionID,
	); err != nil {
		return nil, false, err
	}
	resolved, err := plancommenttx.ResolveQueue(
		ctx, tx, r.db, candidate.TaskID, candidate.SessionID, candidate.Content, refs, requirePrimary,
	)
	if err != nil {
		return nil, false, err
	}
	candidate.Content = resolved.Content
	if err := applyQueuedPlanCommentFiles(ctx, tx, &candidate, resolved, claim); err != nil {
		return nil, false, err
	}
	if err := r.insertCoalesced(ctx, tx, &candidate, 0); err != nil {
		return nil, false, err
	}
	snapshot, err := plancommenttx.Consume(ctx, tx, r.db, resolved)
	if err != nil {
		return nil, false, err
	}
	if resolved.HasFiles() {
		if err := r.recordPlanCommentFileQueueReceipt(ctx, tx, identity, &candidate); err != nil {
			return nil, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("commit plan-comment queue admission: %w", err)
	}
	*msg = candidate
	return snapshot, false, nil
}

func (r *sqliteRepository) recordPlanCommentFileQueueReceipt(
	ctx context.Context, tx *sqlx.Tx, identity QueueSessionIdentity, candidate *QueuedMessage,
) error {
	fingerprint, _ := candidate.Metadata[plancomments.MetadataRequestFingerprint].(string)
	if fingerprint == "" {
		return errors.New("plan comment queue fingerprint is required")
	}
	return r.insertQueueAdmissionReceiptTx(ctx, tx, identity, candidate.ID, fingerprint, candidate)
}

func (r *sqliteRepository) beginPlanCommentQueueAdmission(
	ctx context.Context,
	identity QueueSessionIdentity,
	candidate *QueuedMessage,
) (*sqlx.Tx, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin plan-comment queue admission: %w", err)
	}
	if err := plancommenttx.LockAdmissionTransaction(ctx, tx, r.db, candidate.TaskID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if err := r.guardActiveTaskTx(ctx, tx, candidate.TaskID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if err := r.lockSessionTx(ctx, tx, candidate.SessionID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if err := r.validateSessionIdentityTx(ctx, tx, identity); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}

func (r *sqliteRepository) commitPlanCommentQueueReplay(
	ctx context.Context,
	tx *sqlx.Tx,
	identity QueueSessionIdentity,
	candidate *QueuedMessage,
	refs []models.TaskPlanCommentRef,
) (*QueuedMessage, bool, error) {
	receipt, err := r.readQueueAdmissionReceiptTx(ctx, tx, identity, candidate.ID)
	if err != nil {
		return nil, false, err
	}
	if receipt != nil {
		return commitPlanCommentQueueReplay(tx, receipt.Message, candidate, refs)
	}
	existing, err := r.findQueuedMessageByIDTx(ctx, tx, candidate.ID)
	if err != nil {
		return nil, false, err
	}
	if existing == nil {
		return nil, false, nil
	}
	return commitPlanCommentQueueReplay(tx, existing, candidate, refs)
}

func commitPlanCommentQueueReplay(
	tx *sqlx.Tx, existing, candidate *QueuedMessage, refs []models.TaskPlanCommentRef,
) (*QueuedMessage, bool, error) {
	if !samePlanCommentQueueRequest(existing, candidate, refs) {
		return nil, false, ErrQueueIDConflict
	}
	if err := tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("commit plan-comment queue replay: %w", err)
	}
	return existing, true, nil
}

func (r *sqliteRepository) findQueuedMessageByIDTx(
	ctx context.Context,
	tx *sqlx.Tx,
	id string,
) (*QueuedMessage, error) {
	row := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages WHERE id = ?
	`), id)
	msg, err := scanQueuedRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read plan-comment queue replay: %w", err)
	}
	return msg, nil
}

func samePlanCommentQueueRequest(
	existing, candidate *QueuedMessage,
	refs []models.TaskPlanCommentRef,
) bool {
	want, _ := candidate.Metadata[plancomments.MetadataRequestFingerprint].(string)
	got, _ := existing.Metadata[plancomments.MetadataRequestFingerprint].(string)
	return want != "" && got == want && plancomments.MetadataRefsMatch(existing.Metadata, refs)
}
