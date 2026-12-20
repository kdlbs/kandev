package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/office/models"
)

var usageDeliveryReceiptNamespace = uuid.MustParse("b8e34c17-3dc9-4b2a-9f22-7f2a4f6d1e10")

// UsageObligationStoreInstalled reports whether the task-ledger obligation
// table exists. Standalone Office-only schemas keep the legacy direct prompt
// path; deployments with the task ledger route all task-backed usage through
// durable obligations.
func (r *Repository) UsageObligationStoreInstalled(ctx context.Context) (bool, error) {
	var count int
	if err := r.ro.GetContext(ctx, &count, `SELECT COUNT(*) FROM task_usage_office_obligations WHERE 1=0`); err != nil {
		return false, err
	}
	return true, nil
}

// ListPendingUsageObligations returns bounded pending task usage obligations
// in occurrence order. Empty workspaceID drains all workspaces.
func (r *Repository) ListPendingUsageObligations(ctx context.Context, workspaceID string, limit int) ([]*models.UsageObligation, error) {
	return r.ListPendingUsageObligationsPage(ctx, workspaceID, time.Time{}, "", limit)
}

// ListPendingUsageObligationsPage returns bounded pending task usage
// obligations in occurrence order after the supplied keyset cursor.
func (r *Repository) ListPendingUsageObligationsPage(
	ctx context.Context, workspaceID string, afterOccurred time.Time, afterID string, limit int,
) ([]*models.UsageObligation, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query := `
		SELECT obligation_id, receipt_id, usage_event_id, task_id, session_id, turn_id,
		       workspace_id, occurred_at, payload, status, attempts, last_error,
		       delivery_receipt_id, created_at, delivered_at
		  FROM task_usage_office_obligations
		 WHERE status = 'pending'`
	args := []any{}
	if workspaceID != "" {
		query += ` AND workspace_id = ?`
		args = append(args, workspaceID)
	}
	if afterID != "" {
		query += ` AND (occurred_at > ? OR (occurred_at = ? AND obligation_id > ?))`
		args = append(args, afterOccurred.UTC(), afterOccurred.UTC(), afterID)
	}
	query += ` ORDER BY occurred_at ASC, obligation_id ASC LIMIT ?`
	args = append(args, limit)
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*models.UsageObligation, 0)
	for rows.Next() {
		var item models.UsageObligation
		if err := rows.StructScan(&item); err != nil {
			return nil, err
		}
		out = append(out, &item)
	}
	return out, rows.Err()
}

// GetUsageObligation returns one obligation by ID.
func (r *Repository) GetUsageObligation(ctx context.Context, obligationID string) (*models.UsageObligation, error) {
	var item models.UsageObligation
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT obligation_id, receipt_id, usage_event_id, task_id, session_id, turn_id,
		       workspace_id, occurred_at, payload, status, attempts, last_error,
		       delivery_receipt_id, created_at, delivered_at
		  FROM task_usage_office_obligations WHERE obligation_id = ?
	`), obligationID).StructScan(&item)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// GetUsageDeliveryReceiptByObligation returns an existing receipt or nil.
func (r *Repository) GetUsageDeliveryReceiptByObligation(ctx context.Context, obligationID string) (*models.UsageDeliveryReceipt, error) {
	var receipt models.UsageDeliveryReceipt
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT receipt_id, obligation_id, workspace_id, task_id, cost_event_id,
		       usage_event_id, occurred_at, created_at
		  FROM office_usage_delivery_receipts WHERE obligation_id = ?
	`), obligationID).StructScan(&receipt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &receipt, nil
}

// ListUsageDeliveryReceipts returns bounded delivery receipts for a workspace.
func (r *Repository) ListUsageDeliveryReceipts(ctx context.Context, workspaceID string, limit int) ([]*models.UsageDeliveryReceipt, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var receipts []*models.UsageDeliveryReceipt
	err := r.ro.SelectContext(ctx, &receipts, r.ro.Rebind(`
		SELECT receipt_id, obligation_id, workspace_id, task_id, cost_event_id,
		       usage_event_id, occurred_at, created_at
		  FROM office_usage_delivery_receipts
		 WHERE (? = '' OR workspace_id = ?)
		 ORDER BY occurred_at ASC, receipt_id ASC LIMIT ?
	`), workspaceID, workspaceID, limit)
	if receipts == nil {
		receipts = []*models.UsageDeliveryReceipt{}
	}
	return receipts, err
}

// MarkUsageObligationFailure records a sanitized retry diagnostic without
// consuming the obligation. Pending delivery remains visible.
func (r *Repository) MarkUsageObligationFailure(ctx context.Context, obligationID string, failure error) error {
	summary := ""
	if failure != nil {
		summary = failure.Error()
		if len(summary) > 240 {
			summary = summary[:240]
		}
	}
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_usage_office_obligations
		   SET attempts = attempts + 1, last_error = ?
		 WHERE obligation_id = ? AND status = 'pending'
	`), summary, obligationID)
	return err
}

// DeliverUsageObligation atomically inserts the Office cost event and the
// deduplication delivery receipt while leaving the obligation pending until
// the service settles it after budget evaluation. Replaying the same
// obligation returns the prior receipt without adding another event.
func (r *Repository) DeliverUsageObligation(ctx context.Context, event *models.CostEvent) (string, bool, error) {
	if event == nil || event.UsageEventID == nil || *event.UsageEventID == "" {
		return "", false, errors.New("usage delivery requires accepted usage event id")
	}
	usageEventID := *event.UsageEventID
	if event.ID == "" {
		event.ID = uuid.NewString()
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback() }()

	var obligation models.UsageObligation
	err = tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT obligation_id, receipt_id, usage_event_id, task_id, session_id, turn_id,
		       workspace_id, occurred_at, payload, status, attempts, last_error,
		       delivery_receipt_id, created_at, delivered_at
		  FROM task_usage_office_obligations
		 WHERE usage_event_id = ? LIMIT 1
	`), usageEventID).StructScan(&obligation)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, fmt.Errorf("usage obligation not found for event")
	}
	if err != nil {
		return "", false, err
	}
	receiptID, receiptCreated, err := r.deliverObligationTx(ctx, tx, &obligation, event)
	if err != nil {
		return "", false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	return receiptID, receiptCreated, nil
}

func (r *Repository) deliverObligationTx(
	ctx context.Context, tx *sqlx.Tx, obligation *models.UsageObligation, event *models.CostEvent,
) (string, bool, error) {
	var existingReceipt string
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT receipt_id FROM office_usage_delivery_receipts WHERE obligation_id = ?
	`), obligation.ObligationID).Scan(&existingReceipt)
	if err == nil {
		return existingReceipt, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}
	costEventID, _, err := r.ensureCostEventTx(ctx, tx, event)
	if err != nil {
		return "", false, err
	}
	receiptID := uuid.NewSHA1(usageDeliveryReceiptNamespace, []byte("receipt:"+obligation.ObligationID)).String()
	workspaceID := obligation.WorkspaceID
	if workspaceID == "" {
		workspaceID = event.ProjectID
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO office_usage_delivery_receipts (
			receipt_id, obligation_id, workspace_id, task_id, cost_event_id,
			usage_event_id, occurred_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`), receiptID, obligation.ObligationID, workspaceID, event.TaskID, costEventID,
		*event.UsageEventID, event.OccurredAt, time.Now().UTC())
	if err != nil && isUsageDeliveryObligationUniqueViolation(err) {
		_ = tx.QueryRowxContext(ctx, r.db.Rebind(`
			SELECT receipt_id FROM office_usage_delivery_receipts WHERE obligation_id = ?
		`), obligation.ObligationID).Scan(&receiptID)
		return receiptID, false, nil
	}
	if err != nil {
		return "", false, err
	}
	return receiptID, true, nil
}

// SettleUsageObligation marks a projected obligation delivered only after its
// budget evaluation succeeds. A retry after a prior projection remains
// idempotent through the delivery receipt.
func (r *Repository) SettleUsageObligation(ctx context.Context, obligationID, receiptID string) (bool, error) {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_usage_office_obligations
		   SET status = 'delivered', delivery_receipt_id = ?, delivered_at = ?,
		       attempts = attempts + 1, last_error = ''
		 WHERE obligation_id = ? AND status = 'pending'
		   AND (delivery_receipt_id = '' OR delivery_receipt_id = ?)
	`), receiptID, time.Now().UTC(), obligationID, receiptID)
	if err != nil {
		return false, err
	}
	affected, _ := result.RowsAffected()
	return affected > 0, nil
}

func (r *Repository) ensureCostEventTx(ctx context.Context, tx *sqlx.Tx, event *models.CostEvent) (string, bool, error) {
	var existingID string
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id FROM office_cost_events WHERE usage_event_id = ?
	`), *event.UsageEventID).Scan(&existingID)
	if err == nil {
		return existingID, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO office_cost_events (
			id, session_id, task_id, agent_profile_id, project_id,
			model, provider, tokens_in, tokens_cached_in,
			tokens_cached_read, tokens_cached_write, tokens_out,
			cost_subcents, estimated, turn_id, usage_event_id, cost_source,
			rate_input_per_million, rate_cached_read_per_million,
			rate_cached_write_per_million, rate_output_per_million,
			pricing_catalog_version, cost_contract_version,
			occurred_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), event.ID, event.SessionID, event.TaskID, event.AgentProfileID,
		event.ProjectID, event.Model, event.Provider, event.TokensIn,
		event.TokensCachedIn, event.TokensCachedRead, event.TokensCachedWrite,
		event.TokensOut, event.CostSubcents, dialect.BoolToInt(event.Estimated),
		event.TurnID, event.UsageEventID, event.CostSource,
		event.RateInputPerMillion, event.RateCachedReadPerMillion,
		event.RateCachedWritePerMillion, event.RateOutputPerMillion,
		event.PricingCatalogVersion, event.CostContractVersion,
		event.OccurredAt, event.CreatedAt)
	if err != nil {
		if isUsageEventUniqueViolation(err) {
			if lookupErr := tx.QueryRowxContext(ctx, r.db.Rebind(`
				SELECT id FROM office_cost_events WHERE usage_event_id = ?
			`), *event.UsageEventID).Scan(&existingID); lookupErr == nil {
				return existingID, true, nil
			}
		}
		return "", false, err
	}
	return event.ID, false, nil
}

func isUsageDeliveryObligationUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	if internaldb.IsDuplicateColumnError(err) {
		return false
	}
	return containsAny(err.Error(), []string{
		"UNIQUE constraint failed: office_usage_delivery_receipts.obligation_id",
		"uniq_office_usage_delivery_obligation",
	})
}

func containsAny(value string, needles []string) bool {
	for _, needle := range needles {
		if len(needle) > 0 && len(value) >= len(needle) {
			for i := 0; i+len(needle) <= len(value); i++ {
				if value[i:i+len(needle)] == needle {
					return true
				}
			}
		}
	}
	return false
}
