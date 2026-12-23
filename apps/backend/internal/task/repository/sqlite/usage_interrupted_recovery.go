package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

const (
	interruptedUsageGapReason       = "unattributed_counter_interval"
	interruptedUsageCompleteness    = "partial"
	interruptedUsageProviderCost    = "provider_reported"
	interruptedUsageRecoveryVersion = "interrupted-counter-recovery:v1"
)

type interruptedUsageTurnOrder struct {
	id        string
	startedAt time.Time
	createdAt time.Time
}

type interruptedUsageCandidate struct {
	ID             string         `db:"id"`
	TaskID         string         `db:"task_id"`
	SessionID      string         `db:"task_session_id"`
	UsageBindingID string         `db:"usage_binding_id"`
	StartedAt      time.Time      `db:"started_at"`
	CreatedAt      time.Time      `db:"created_at"`
	CompletedAt    time.Time      `db:"completed_at"`
	Metadata       sql.NullString `db:"metadata"`
}

// recoverRestoredUsageIntervalTx attributes the cost between a recorded
// counter high water and a restored baseline to exactly one ended turn. The
// ledger row, rollup, receipt, retention record, and Office obligation share
// the current event's transaction.
func (r *Repository) recoverRestoredUsageIntervalTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.TaskUsageEvent,
	highWater int64,
	baseline int64,
) error {
	if baseline <= highWater {
		return nil
	}
	if event.SessionID == "" || event.TurnID == "" {
		return r.recordUnattributedCounterIntervalGapTx(ctx, tx, event, baseline)
	}
	current, err := r.interruptedUsageTurnOrderTx(ctx, tx, event)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return r.recordUnattributedCounterIntervalGapTx(ctx, tx, event, baseline)
		}
		return err
	}
	predecessor, err := r.interruptedUsagePredecessorTx(ctx, tx, event, current)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return r.recordUnattributedCounterIntervalGapTx(ctx, tx, event, baseline)
		}
		return err
	}
	candidates, err := r.interruptedUsageCandidatesTx(ctx, tx, event, predecessor, current)
	if err != nil {
		return err
	}
	if len(candidates) != 1 {
		return r.recordUnattributedCounterIntervalGapTx(ctx, tx, event, baseline)
	}
	return r.insertInterruptedUsageRecoveryTx(ctx, tx, event, &candidates[0], baseline-highWater, baseline)
}

func (r *Repository) interruptedUsageHasCandidateTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.TaskUsageEvent,
) (bool, error) {
	current, err := r.interruptedUsageTurnOrderTx(ctx, tx, event)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	predecessor, err := r.interruptedUsagePredecessorTx(ctx, tx, event, current)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	candidates, err := r.interruptedUsageCandidatesTx(ctx, tx, event, predecessor, current)
	return len(candidates) > 0, err
}

func (r *Repository) interruptedUsageTurnOrderTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.TaskUsageEvent,
) (interruptedUsageTurnOrder, error) {
	var turn interruptedUsageTurnOrder
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id, started_at, created_at
		  FROM task_session_turns
		 WHERE id = ? AND task_id = ? AND task_session_id = ?
	`), event.TurnID, event.TaskID, event.SessionID).Scan(&turn.id, &turn.startedAt, &turn.createdAt)
	return turn, err
}

func (r *Repository) interruptedUsagePredecessorTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.TaskUsageEvent,
	current interruptedUsageTurnOrder,
) (interruptedUsageTurnOrder, error) {
	var turn interruptedUsageTurnOrder
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT turn_row.id, turn_row.started_at, turn_row.created_at
		  FROM task_usage_receipts receipt
		  JOIN task_session_turns turn_row
		    ON turn_row.id = receipt.turn_id
		   AND turn_row.task_session_id = receipt.session_id
		   AND turn_row.task_id = receipt.task_id
		 WHERE receipt.counter_key = ?
		   AND receipt.session_id = ?
		   AND (receipt.status = ? OR (receipt.status = ? AND receipt.reason IN (?, ?)))
		   AND receipt.counter_high_water > COALESCE((
		       SELECT MAX(previous.counter_high_water)
		         FROM task_usage_receipts previous
		         JOIN task_session_turns previous_turn
		           ON previous_turn.id = previous.turn_id
		          AND previous_turn.task_session_id = previous.session_id
		          AND previous_turn.task_id = previous.task_id
		        WHERE previous.task_id = receipt.task_id
		          AND previous.session_id = receipt.session_id
		          AND previous.counter_key = receipt.counter_key
		          AND (previous_turn.started_at, previous_turn.created_at, previous_turn.id) <
		              (turn_row.started_at, turn_row.created_at, turn_row.id)
		   ), 0)
		   AND turn_row.task_id = ?
		   AND (turn_row.started_at, turn_row.created_at, turn_row.id) < (?, ?, ?)
		 ORDER BY turn_row.started_at DESC, turn_row.created_at DESC, turn_row.id DESC
		 LIMIT 1
	`), event.CounterKey, event.SessionID, models.UsageAcceptanceAccepted, models.UsageAcceptanceGap,
		"unknown_counter_interval", "missing_baseline", event.TaskID,
		current.startedAt, current.createdAt, current.id).Scan(&turn.id, &turn.startedAt, &turn.createdAt)
	return turn, err
}

func (r *Repository) interruptedUsageCandidatesTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.TaskUsageEvent,
	predecessor interruptedUsageTurnOrder,
	current interruptedUsageTurnOrder,
) ([]interruptedUsageCandidate, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT turn_row.id, turn_row.task_id, turn_row.task_session_id,
		       turn_row.usage_binding_id, turn_row.started_at, turn_row.created_at,
	       turn_row.completed_at, turn_row.metadata
		  FROM task_session_turns turn_row
		 WHERE turn_row.task_id = ?
		   AND turn_row.task_session_id = ?
		   AND turn_row.completed_at IS NOT NULL
		   AND (turn_row.started_at, turn_row.created_at, turn_row.id) > (?, ?, ?)
		   AND (turn_row.started_at, turn_row.created_at, turn_row.id) < (?, ?, ?)
		   AND NOT EXISTS (
		       SELECT 1 FROM task_usage_events usage_row
		        WHERE usage_row.task_id = turn_row.task_id AND usage_row.turn_id = turn_row.id
		   )
		 ORDER BY turn_row.started_at ASC, turn_row.created_at ASC, turn_row.id ASC
		 LIMIT 2
	`), event.TaskID, event.SessionID,
		predecessor.startedAt, predecessor.createdAt, predecessor.id,
		current.startedAt, current.createdAt, current.id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	candidates := make([]interruptedUsageCandidate, 0, 2)
	for rows.Next() {
		var candidate interruptedUsageCandidate
		if err := rows.StructScan(&candidate); err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}

func (r *Repository) insertInterruptedUsageRecoveryTx(
	ctx context.Context,
	tx *sqlx.Tx,
	current *models.TaskUsageEvent,
	candidate *interruptedUsageCandidate,
	cost int64,
	baseline int64,
) error {
	metadata := make(map[string]interface{})
	if candidate.Metadata.Valid {
		if err := json.Unmarshal([]byte(candidate.Metadata.String), &metadata); err != nil {
			// Malformed metadata cannot prove the model that priced recovered usage.
			metadata = nil
		}
	}
	model, _ := models.LoadTurnRuntimeConfigSnapshot(metadata)
	occurredAt := candidate.CompletedAt.UTC()
	createdAt := time.Now().UTC()
	dedupeKey := interruptedUsageRecoveryDedupeKey(current.CounterKey, candidate.ID)
	usageEventID := uuid.NewSHA1(usageAcceptanceNamespace, []byte("usage-event:"+dedupeKey)).String()
	recovered := &models.TaskUsageEvent{
		UsageEventID:      usageEventID,
		DedupeKey:         dedupeKey,
		TaskID:            candidate.TaskID,
		SessionID:         candidate.SessionID,
		TurnID:            candidate.ID,
		UsageBindingID:    candidate.UsageBindingID,
		AgentProfileID:    current.AgentProfileID,
		AgentType:         current.AgentType,
		Model:             model.Model,
		Provider:          current.Provider,
		ProviderThreadID:  current.ProviderThreadID,
		ProviderAccountID: current.ProviderAccountID,
		ProviderEpoch:     current.ProviderEpoch,
		UsageCompleteness: interruptedUsageCompleteness,
		TokensIn:          0,
		TokensTotal:       0,
		CostSubcents:      cost,
		CostSource:        interruptedUsageProviderCost,
		ContractVersion:   current.ContractVersion,
		OccurredAt:        occurredAt,
		CreatedAt:         createdAt,
		CounterKey:        current.CounterKey,
		CounterMode:       current.CounterMode,
		CounterCurrency:   current.CounterCurrency,
		CounterEpoch:      current.CounterEpoch,
		CorrelationID:     current.CorrelationID,
		Transport:         current.Transport,
		Lifecycle:         current.Lifecycle,
	}
	if err := r.admitUsageWriteTx(ctx, tx, recovered, false); err != nil {
		return err
	}
	if err := r.insertUsageEventRowTx(ctx, tx, recovered); err != nil {
		return err
	}
	if err := r.applyUsageRollupTx(ctx, tx, recovered); err != nil {
		return err
	}
	if r.usageHistoryRetainer != nil && r.usageHistoryIsEnabled() {
		if err := r.usageHistoryRetainer.RetainNativeUsageTx(ctx, tx, nativeUsageFromTaskEvent(recovered)); err != nil {
			return err
		}
	}
	receiptID, err := r.insertReceiptTxWithCounter(
		ctx, tx, recovered, models.UsageAcceptanceAccepted, "", baseline, cost,
	)
	if err != nil {
		return err
	}
	_, err = r.insertOfficeObligationTx(ctx, tx, recovered, receiptID)
	return err
}

func (r *Repository) recordUnattributedCounterIntervalGapTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.TaskUsageEvent,
	highWater int64,
) error {
	dedupeKey := interruptedUsageGapDedupeKey(event.CounterKey, event.UsageEventID)
	gap := *event
	gap.UsageEventID = uuid.NewSHA1(usageAcceptanceNamespace, []byte("usage-event:"+dedupeKey)).String()
	gap.DedupeKey = dedupeKey
	gap.CounterGapReason = interruptedUsageGapReason
	_, err := r.insertReceiptTxWithCounter(
		ctx, tx, &gap, models.UsageAcceptanceGap, interruptedUsageGapReason, highWater, 0,
	)
	return err
}

func interruptedUsageRecoveryDedupeKey(counterKey, turnID string) string {
	return interruptedUsageDedupeKey(interruptedUsageRecoveryVersion, counterKey, turnID)
}

func interruptedUsageGapDedupeKey(counterKey, usageEventID string) string {
	return interruptedUsageDedupeKey(interruptedUsageGapReason, counterKey, usageEventID)
}

func interruptedUsageDedupeKey(kind, counterKey, identity string) string {
	parts, _ := json.Marshal([]string{kind, counterKey, identity})
	return string(parts)
}
