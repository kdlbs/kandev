package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

var usageAcceptanceNamespace = uuid.MustParse("c3a6f0f2-3f5b-4a0d-9b1d-3f89e0b3c7a1")

const (
	nativeResponseSource = "response"
	counterDecreaseGap   = "counter_decrease"
)

const counterStartResume = "resume"

const costSourceUnpricedRepo = "unpriced"

type usageCounterDecision struct {
	isCounter  bool
	counterKey string
	highWater  int64
	amount     int64
	gapReason  string
}

// AcceptTaskUsageEvent is the single durable acceptance boundary for a
// task usage observation. It atomically commits the counter checkpoint,
// immutable ledger row, session rollup, acceptance receipt, native retention
// and Office delivery obligation, or an explicit gap receipt with none of the
// ledger side effects.
//
//nolint:cyclop // Durable acceptance classifies retry, duplicate, ownership, and gap outcomes atomically.
func (r *Repository) AcceptTaskUsageEvent(ctx context.Context, event *models.TaskUsageEvent) (*models.TaskUsageAcceptance, error) {
	working := *event
	mismatch, err := r.clearMismatchedUsageEventSession(ctx, &working, isScopedUsageEvent(&working))
	if err != nil {
		return nil, err
	}
	if mismatch && isScopedUsageEvent(&working) {
		reason := "ownership_mismatch"
		return r.recordGapReceipt(ctx, &working, reason)
	}

	fkRetried := false
	transientAttempts := 0
	for {
		acceptance, err := r.insertUsageEventAndRollupResult(ctx, &working, mismatch)
		if err == nil {
			if acceptance != nil && acceptance.WasWritten {
				event.CostSubcents = acceptance.AcceptedCost
				event.SessionID = working.SessionID
				// Covers counter gaps and interval recovery, which commit in the same Tx.
				if r.usageHistoryRetainer != nil && r.usageHistoryIsEnabled() {
					r.usageHistoryRetainer.NotifyUsageProjection()
				}
			}
			return acceptance, nil
		}
		switch {
		case isUsageEventUniqueViolation(err) || errors.Is(err, ErrDuplicateUsageEvent):
			return &models.TaskUsageAcceptance{Status: models.UsageAcceptanceDuplicate, Reason: "duplicate", Mode: working.CounterMode, CounterKey: working.CounterKey}, nil
		case isAcceptanceReceiptUniqueViolation(err):
			return &models.TaskUsageAcceptance{Status: models.UsageAcceptanceDuplicate, Reason: "duplicate", Mode: working.CounterMode, CounterKey: working.CounterKey}, nil
		case internaldb.IsForeignKeyViolation(err) && !fkRetried && !isScopedUsageEvent(&working):
			fkRetried = true
			working.SessionID = ""
			continue
		case internaldb.IsTransientError(err):
			transientAttempts++
			if transientAttempts >= maxUsageEventTransientAttempts {
				return nil, err
			}
			if sleepErr := sleepOrDone(ctx, usageEventTransientBackoffs[transientAttempts-1]); sleepErr != nil {
				return nil, sleepErr
			}
			continue
		default:
			return nil, err
		}
	}
}

func isScopedUsageEvent(event *models.TaskUsageEvent) bool {
	if event == nil {
		return false
	}
	return event.CounterMode != "" || event.CounterKey != "" || event.CounterGapReason != "" ||
		event.MeasurementSource != "" || event.ProviderAccountID != "" || event.ProviderEpoch != "" ||
		event.ProviderThreadID != "" || event.ProviderTurnID != "" || event.ProviderResponseID != "" ||
		event.UsageSchemaVersion != 0
}

func (r *Repository) recordGapReceipt(ctx context.Context, event *models.TaskUsageEvent, reason string) (*models.TaskUsageAcceptance, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	receiptID, err := r.insertReceiptTx(ctx, tx, event, models.UsageAcceptanceGap, reason, 0, 0)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &models.TaskUsageAcceptance{
		ReceiptID: receiptID, Status: models.UsageAcceptanceGap, Reason: reason,
		Mode: event.CounterMode, CounterKey: event.CounterKey,
	}, nil
}

// insertUsageEventAndRollupResult performs the complete transaction. The
// caller owns retry classification.
//
//nolint:cyclop,funlen,gocognit // The atomic acceptance transaction commits row, checkpoint, receipt, obligation, and rollup together.
func (r *Repository) insertUsageEventAndRollupResult(
	ctx context.Context, event *models.TaskUsageEvent, mismatch bool,
) (*models.TaskUsageAcceptance, error) {
	if r.failUsageEventAttempts > 0 {
		r.failUsageEventAttempts--
		return nil, r.failUsageEventErr
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	dedupeKey := usageDedupeKey(event)
	if correctionID, err := r.usageCorrectionAdmissionTx(ctx, tx, event); err != nil {
		return nil, err
	} else if correctionID != "" {
		return &models.TaskUsageAcceptance{ReceiptID: correctionID, Status: models.UsageAcceptanceDuplicate, Reason: "repaired_contribution"}, nil
	}
	if existing, duplicate, err := r.findReceiptTx(ctx, tx, dedupeKey); err != nil {
		return nil, err
	} else if duplicate {
		return &models.TaskUsageAcceptance{ReceiptID: existing, Status: models.UsageAcceptanceDuplicate, Reason: "duplicate"}, nil
	}
	if event.DedupeKey != "" && event.DedupeKey != dedupeKey {
		if existing, duplicate, err := r.findReceiptTx(ctx, tx, event.DedupeKey); err != nil {
			return nil, err
		} else if duplicate {
			return &models.TaskUsageAcceptance{ReceiptID: existing, Status: models.UsageAcceptanceDuplicate, Reason: "duplicate"}, nil
		}
	}
	if event.CounterGapReason != "" {
		var highWater int64
		if event.CounterGapReason == "missing_counter_endpoint" || event.CounterGapReason == models.UsageGapAdmissionFailed {
			highWater, err = r.breakUsageCounterContinuityTx(ctx, tx, event)
			if err != nil {
				return nil, err
			}
		}
		return r.acceptCounterGapWithTokensTx(ctx, tx, event, mismatch, highWater)
	}

	if err := r.admitUsageWriteTx(ctx, tx, event, mismatch); err != nil {
		return nil, err
	}
	if conflict, err := r.enforceNativeTurnModeTx(ctx, tx, event); err != nil {
		return nil, err
	} else if conflict {
		receiptID, err := r.insertReceiptTxWithCounter(ctx, tx, event, models.UsageAcceptanceGap, "mode_conflict", 0, 0)
		if err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return &models.TaskUsageAcceptance{ReceiptID: receiptID, Status: models.UsageAcceptanceGap, Reason: "mode_conflict"}, nil
	}

	decision, err := r.applyUsageCounterTx(ctx, tx, event)
	if err != nil {
		return nil, err
	}
	if decision.isCounter && decision.gapReason != "" {
		event.CounterGapReason = decision.gapReason
		return r.acceptCounterGapWithTokensTx(ctx, tx, event, mismatch, decision.highWater)
	}
	if decision.isCounter {
		event.CostSubcents = decision.amount
	}

	if err := r.insertUsageEventRowTx(ctx, tx, event); err != nil {
		return nil, err
	}
	if hasRollupFailure(r) {
		return nil, r.consumeRollupFailure()
	}
	if r.usageEventPreRollupHook != nil {
		r.usageEventPreRollupHook()
	}
	if err := r.applyUsageRollupTx(ctx, tx, event); err != nil {
		return nil, err
	}
	if r.usageHistoryRetainer != nil && r.usageHistoryIsEnabled() {
		if err := r.usageHistoryRetainer.RetainNativeUsageTx(ctx, tx, nativeUsageFromTaskEvent(event)); err != nil {
			return nil, fmt.Errorf("retain native task usage event: %w", err)
		}
	}

	receiptID, err := r.insertReceiptTxWithCounter(ctx, tx, event, models.UsageAcceptanceAccepted, "", decision.highWater, event.CostSubcents)
	if err != nil {
		return nil, err
	}
	obligationID, err := r.insertOfficeObligationTx(ctx, tx, event, receiptID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &models.TaskUsageAcceptance{
		ReceiptID: receiptID, Status: models.UsageAcceptanceAccepted, Mode: event.CounterMode,
		CounterKey: decision.counterKey, AcceptedCost: event.CostSubcents, HighWater: decision.highWater,
		WasWritten: true, ObligationID: obligationID, CorrelationID: event.CorrelationID,
	}, nil
}

// acceptCounterGapWithTokensTx commits a gap receipt for an ambiguous or
// unverified monetary counter sample while retaining independently measured
// typed tokens as an unpriced contribution. When no token contribution exists
// the legacy gap-only behavior is preserved.
func (r *Repository) acceptCounterGapWithTokensTx(
	ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent, mismatch bool, highWater int64,
) (*models.TaskUsageAcceptance, error) {
	if !usageEventHasTokenContribution(event) {
		receiptID, err := r.insertReceiptTxWithCounter(ctx, tx, event, models.UsageAcceptanceGap, event.CounterGapReason, highWater, 0)
		if err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return &models.TaskUsageAcceptance{ReceiptID: receiptID, Status: models.UsageAcceptanceGap,
			Reason: event.CounterGapReason, Mode: event.CounterMode, CounterKey: event.CounterKey, HighWater: highWater}, nil
	}
	gapReason := event.CounterGapReason
	event.CounterGapReason = ""
	event.CumulativeCostCents = nil
	event.CostSubcents = 0
	event.CostSource = costSourceUnpricedRepo
	if err := r.admitUsageWriteTx(ctx, tx, event, mismatch); err != nil {
		return nil, err
	}
	if err := r.insertUsageEventRowTx(ctx, tx, event); err != nil {
		return nil, err
	}
	if hasRollupFailure(r) {
		return nil, r.consumeRollupFailure()
	}
	if err := r.applyUsageRollupTx(ctx, tx, event); err != nil {
		return nil, err
	}
	if r.usageHistoryRetainer != nil && r.usageHistoryIsEnabled() {
		if err := r.usageHistoryRetainer.RetainNativeUsageTx(ctx, tx, nativeUsageFromTaskEvent(event)); err != nil {
			return nil, fmt.Errorf("retain native task usage event: %w", err)
		}
	}
	receiptID, err := r.insertReceiptTxWithCounter(ctx, tx, event, models.UsageAcceptanceGap, gapReason, highWater, 0)
	if err != nil {
		return nil, err
	}
	obligationID, err := r.insertOfficeObligationTx(ctx, tx, event, receiptID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &models.TaskUsageAcceptance{
		ReceiptID: receiptID, Status: models.UsageAcceptanceGap, Reason: gapReason,
		WasWritten: true, ObligationID: obligationID, CorrelationID: event.CorrelationID,
		Mode: event.CounterMode, CounterKey: event.CounterKey, HighWater: highWater,
	}, nil
}

func usageEventHasTokenContribution(event *models.TaskUsageEvent) bool {
	if event == nil {
		return false
	}
	return event.TokensIn > 0 || event.TokensTotal > 0 || event.TokensCachedRead != nil && *event.TokensCachedRead > 0 ||
		event.TokensCachedWrite != nil && *event.TokensCachedWrite > 0 ||
		event.TokensOut != nil && *event.TokensOut > 0 ||
		event.TokensThought != nil && *event.TokensThought > 0 || event.ReasoningOutputTokens != nil && *event.ReasoningOutputTokens > 0
}

func (r *Repository) admitUsageWriteTx(ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent, mismatch bool) error {
	if r.usageHistoryLifecycle == nil || !r.usageHistoryIsEnabled() {
		return nil
	}
	admissionSessionID := ""
	if event.SessionID != "" && !mismatch {
		var ownerTaskID string
		lookupErr := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT task_id FROM task_sessions WHERE id = ?`), event.SessionID).Scan(&ownerTaskID)
		switch {
		case lookupErr == nil && ownerTaskID == event.TaskID:
			admissionSessionID = event.SessionID
		case lookupErr == nil:
			event.SessionID = ""
		case errors.Is(lookupErr, sql.ErrNoRows):
		case lookupErr != nil:
			return fmt.Errorf("verify retained usage session admission: %w", lookupErr)
		}
	}
	return r.usageHistoryLifecycle.AdmitUsageWriteTx(ctx, tx, event.TaskID, "", admissionSessionID)
}

func (r *Repository) applyUsageRollupTx(ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent) error {
	if event.SessionID == "" {
		return nil
	}
	cachedIn := coalesceInt64(event.TokensCachedRead) + coalesceInt64(event.TokensCachedWrite)
	return r.IncrementTaskSessionUsageTx(ctx, tx, event.SessionID,
		event.TokensIn, cachedIn, coalesceInt64(event.TokensOut), event.CostSubcents)
}

func hasRollupFailure(r *Repository) bool {
	return r.failUsageEventRollupAttempts > 0
}

func (r *Repository) consumeRollupFailure() error {
	r.failUsageEventRollupAttempts--
	return r.failUsageEventRollupErr
}

func (r *Repository) findReceiptTx(ctx context.Context, tx *sqlx.Tx, dedupeKey string) (string, bool, error) {
	if dedupeKey == "" {
		return "", false, nil
	}
	var receiptID string
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT receipt_id FROM task_usage_receipts WHERE dedupe_key = ?`), dedupeKey).Scan(&receiptID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return receiptID, true, nil
}

func usageDedupeKey(event *models.TaskUsageEvent) string {
	if event == nil {
		return ""
	}
	if event.MeasurementSource != "" && event.ProviderThreadID != "" && event.ProviderTurnID != "" {
		identity := event.MeasurementSource
		if event.MeasurementSource == nativeResponseSource {
			identity = "response:" + event.ProviderResponseID
		}
		parts := []string{
			"native-contrib:v1", event.ProviderAccountID, event.Provider, event.ProviderThreadID,
			event.ProviderEpoch, event.ProviderTurnID, identity,
		}
		encoded, _ := json.Marshal(parts)
		return string(encoded)
	}
	if event.DedupeKey != "" {
		return event.DedupeKey
	}
	return event.UsageEventID
}

func nativeTurnModeScopeKey(event *models.TaskUsageEvent) string {
	if event == nil || event.MeasurementSource == "" || event.ProviderThreadID == "" || event.ProviderTurnID == "" {
		return ""
	}
	parts := []string{
		"native-turn:v1", event.ProviderAccountID, event.Provider, event.ProviderThreadID,
		event.ProviderEpoch, event.ProviderTurnID,
	}
	encoded, _ := json.Marshal(parts)
	return string(encoded)
}

func (r *Repository) enforceNativeTurnModeTx(ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent) (bool, error) {
	scopeKey := nativeTurnModeScopeKey(event)
	if scopeKey == "" || (event.MeasurementSource != nativeResponseSource && event.MeasurementSource != "turn_fallback") {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_usage_native_turn_modes (
			scope_key, task_id, provider, provider_thread_id, provider_turn_id,
			mode, usage_event_id, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(scope_key) DO NOTHING
	`), scopeKey, event.TaskID, event.Provider, event.ProviderThreadID, event.ProviderTurnID,
		event.MeasurementSource, event.UsageEventID, time.Now().UTC()); err != nil {
		return false, err
	}
	var mode string
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT mode FROM task_usage_native_turn_modes WHERE scope_key = ?`), scopeKey).Scan(&mode); err != nil {
		return false, err
	}
	if mode != event.MeasurementSource {
		return true, nil
	}
	return false, nil
}

func (r *Repository) applyUsageCounterTx(
	ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent,
) (usageCounterDecision, error) {
	if event.CounterMode != "cumulative" || event.CumulativeCostCents == nil {
		return usageCounterDecision{counterKey: event.CounterKey}, nil
	}
	cumulative := *event.CumulativeCostCents
	decision, err := r.advanceExistingUsageCounterTx(ctx, tx, event, cumulative)
	if errors.Is(err, sql.ErrNoRows) {
		return r.insertUsageCounterTx(ctx, tx, event, cumulative)
	}
	return decision, err
}

func (r *Repository) breakUsageCounterContinuityTx(ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent) (int64, error) {
	now := time.Now().UTC()
	endpoint := max(0, coalesceInt64(event.CumulativeCostCents))
	if _, err := r.insertUsageCounterRowTx(ctx, tx, event, endpoint, 1, now); err != nil {
		return 0, err
	}
	// Preserve the greatest known endpoint while fencing the unaccepted interval.
	var highWater int64
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		UPDATE task_usage_counters
		   SET high_water = CASE WHEN high_water < ? THEN ? ELSE high_water END,
		       observed = 0, revision = revision + 1, updated_at = ?
		 WHERE counter_key = ?
		RETURNING high_water`), endpoint, endpoint, now, event.CounterKey).Scan(&highWater)
	return highWater, err
}

func (r *Repository) advanceExistingUsageCounterTx(
	ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent, cumulative int64,
) (usageCounterDecision, error) {
	query := `SELECT high_water, revision, observed FROM task_usage_counters WHERE counter_key = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	decision := usageCounterDecision{isCounter: true, counterKey: event.CounterKey}
	var highWater, revision int64
	var observed int
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(query), event.CounterKey).Scan(&highWater, &revision, &observed); err != nil {
		return decision, err
	}
	effectiveHighWater := highWater
	if event.CounterBaselinePresent && event.CounterBaselineSubcents > effectiveHighWater {
		effectiveHighWater = event.CounterBaselineSubcents
	}
	decision.highWater = effectiveHighWater
	if cumulative < effectiveHighWater {
		decision.gapReason = counterDecreaseGap
		return decision, nil
	}
	if observed == 0 {
		decision.gapReason = "unknown_counter_interval"
	} else if isRestoredCounterStart(event.CounterStartMode) && !event.CounterBaselinePresent {
		hasCandidate, err := r.interruptedUsageHasCandidateTx(ctx, tx, event)
		if err != nil {
			return decision, err
		}
		if hasCandidate {
			decision.gapReason = "unknown_counter_interval"
		} else {
			decision.amount = cumulative - effectiveHighWater
		}
	} else {
		if event.CounterBaselinePresent && event.CounterBaselineSubcents > highWater {
			if err := r.recoverRestoredUsageIntervalTx(
				ctx, tx, event, highWater, event.CounterBaselineSubcents,
			); err != nil {
				return decision, err
			}
		}
		decision.amount = cumulative - effectiveHighWater
	}
	if err := r.updateUsageCounterTx(ctx, tx, event, cumulative, revision, revision+1); err != nil {
		return decision, err
	}
	decision.highWater = cumulative
	return decision, nil
}

func (r *Repository) insertUsageCounterTx(
	ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent, cumulative int64,
) (usageCounterDecision, error) {
	decision := usageCounterDecision{isCounter: true, counterKey: event.CounterKey}
	now := time.Now().UTC()
	initialHighWater := cumulative
	if event.CounterBaselinePresent && event.CounterBaselineSubcents > cumulative {
		initialHighWater = event.CounterBaselineSubcents
	}
	inserted, err := r.insertUsageCounterRowTx(ctx, tx, event, initialHighWater, 1, now)
	if err != nil {
		return decision, err
	}
	if !inserted {
		return r.advanceExistingUsageCounterTx(ctx, tx, event, cumulative)
	}
	if event.CounterBaselinePresent && event.CounterBaselineSubcents > 0 {
		if err := r.recordUnattributedCounterIntervalGapTx(ctx, tx, event, event.CounterBaselineSubcents); err != nil {
			return decision, err
		}
	}
	if event.CounterBaselinePresent {
		if event.CounterBaselineSubcents > cumulative {
			decision.gapReason = counterDecreaseGap
			decision.highWater = event.CounterBaselineSubcents
			return decision, nil
		}
		decision.amount = cumulative - event.CounterBaselineSubcents
		decision.highWater = cumulative
		return decision, nil
	}
	if isRestoredCounterStart(event.CounterStartMode) {
		decision.highWater = cumulative
		decision.gapReason = "missing_baseline"
		return decision, nil
	}
	decision.amount = cumulative
	decision.highWater = cumulative
	return decision, nil
}

func isRestoredCounterStart(mode string) bool {
	switch strings.ToLower(mode) {
	case "restored", counterStartResume, "replay", "baseline", reconstructionUnknownOutcome:
		return true
	default:
		return false
	}
}

func (r *Repository) insertUsageCounterRowTx(
	ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent, highWater, revision int64, now time.Time,
) (bool, error) {
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_usage_counters (
			counter_key, task_id, session_id, provider, provider_thread_id,
			currency, epoch, high_water, observed, revision, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(counter_key) DO NOTHING
	`), event.CounterKey, event.TaskID, event.SessionID, event.Provider, event.ProviderThreadID,
		event.CounterCurrency, event.CounterEpoch, highWater, 1, revision, now)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

func (r *Repository) updateUsageCounterTx(
	ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent, highWater, expectedRevision, nextRevision int64,
) error {
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_usage_counters
		   SET high_water = ?, observed = 1, revision = ?, updated_at = ?
		 WHERE counter_key = ? AND revision = ?
	`), highWater, nextRevision, time.Now().UTC(), event.CounterKey, expectedRevision)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return errors.New("usage counter revision changed concurrently")
	}
	return nil
}

func (r *Repository) insertReceiptTx(
	ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent, status, reason string, highWater, acceptedCost int64,
) (string, error) {
	return r.insertReceiptTxWithCounter(ctx, tx, event, status, reason, highWater, acceptedCost)
}

func (r *Repository) insertReceiptTxWithCounter(
	ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent, status, reason string, highWater, acceptedCost int64,
) (string, error) {
	dedupeKey := usageDedupeKey(event)
	receiptID := uuid.NewSHA1(usageAcceptanceNamespace, []byte("receipt:"+dedupeKey)).String()
	if dedupeKey == "" {
		receiptID = uuid.NewString()
	}
	_, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_usage_receipts (
			receipt_id, dedupe_key, usage_event_id, task_id, session_id, turn_id,
			mode, status, reason, counter_key, counter_high_water, accepted_cost,
			transport, correlation_id, occurred_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), receiptID, dedupeKey, event.UsageEventID, event.TaskID, event.SessionID, event.TurnID,
		event.CounterMode, status, reason, event.CounterKey, highWater, acceptedCost,
		event.Transport, event.CorrelationID, event.OccurredAt, time.Now().UTC())
	if err != nil && isTaskUsageReceiptUniqueViolation(err) {
		return "", ErrDuplicateUsageEvent
	}
	return receiptID, err
}

// insertOfficeObligationTx writes the durable task-to-Office projection
// obligation with the accepted ledger transaction. The payload contains only
// typed cost-event fields, never provider payloads or credentials.
func (r *Repository) insertOfficeObligationTx(
	ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent, receiptID string,
) (string, error) {
	if event.TaskID == "" || event.CostSource == "" {
		return "", nil
	}
	obligationID := uuid.NewSHA1(usageAcceptanceNamespace, []byte("obligation:"+receiptID)).String()
	payload, err := json.Marshal(officeObligationPayloadFromEvent(event))
	if err != nil {
		return "", err
	}
	workspaceID := ""
	if lookupErr := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT workspace_id FROM tasks WHERE id = ?`), event.TaskID).Scan(&workspaceID); lookupErr != nil {
		return "", fmt.Errorf("resolve obligation workspace: %w", lookupErr)
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_usage_office_obligations (
			obligation_id, receipt_id, usage_event_id, task_id, session_id, turn_id,
			workspace_id, occurred_at, payload, status, attempts, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', 0, ?)
	`), obligationID, receiptID, event.UsageEventID, event.TaskID, event.SessionID, event.TurnID,
		workspaceID, event.OccurredAt, string(payload), time.Now().UTC())
	if err != nil && isTaskUsageObligationUniqueViolation(err) {
		return "", ErrDuplicateUsageEvent
	}
	return obligationID, err
}

// OfficeObligationPayload is the stable JSON shape stored with a task usage
// obligation. Office decodes only this allow-listed object.
type OfficeObligationPayload struct {
	UsageEventID              string `json:"usage_event_id"`
	TaskID                    string `json:"task_id"`
	SessionID                 string `json:"session_id"`
	TurnID                    string `json:"turn_id"`
	AgentProfileID            string `json:"agent_profile_id"`
	AgentType                 string `json:"agent_type"`
	Model                     string `json:"model"`
	Provider                  string `json:"provider"`
	TokensIn                  int64  `json:"tokens_in"`
	TokensCachedRead          int64  `json:"tokens_cached_read"`
	TokensCachedWrite         int64  `json:"tokens_cached_write"`
	TokensOut                 int64  `json:"tokens_out"`
	TokensOutPresent          bool   `json:"tokens_out_present,omitempty"`
	TokensCachedReadPresent   bool   `json:"tokens_cached_read_present,omitempty"`
	TokensCachedWritePresent  bool   `json:"tokens_cached_write_present,omitempty"`
	CostSubcents              int64  `json:"cost_subcents"`
	CostSource                string `json:"cost_source"`
	Estimated                 bool   `json:"estimated"`
	OccurredAt                string `json:"occurred_at"`
	ContractVersion           int    `json:"contract_version"`
	NativeScope               string `json:"native_scope,omitempty"`
	ProviderThreadID          string `json:"provider_thread_id,omitempty"`
	ProviderTurnID            string `json:"provider_turn_id,omitempty"`
	ProviderResponseID        string `json:"provider_response_id,omitempty"`
	MeasurementSource         string `json:"measurement_source,omitempty"`
	UsageCompleteness         string `json:"usage_completeness,omitempty"`
	ReasoningOutput           *int64 `json:"reasoning_output_tokens,omitempty"`
	PricingCatalogVersion     string `json:"pricing_catalog_version,omitempty"`
	RateInputPerMillion       *int64 `json:"rate_input_per_million,omitempty"`
	RateCachedReadPerMillion  *int64 `json:"rate_cached_read_per_million,omitempty"`
	RateCachedWritePerMillion *int64 `json:"rate_cached_write_per_million,omitempty"`
	RateOutputPerMillion      *int64 `json:"rate_output_per_million,omitempty"`
}

func officeObligationPayloadFromEvent(event *models.TaskUsageEvent) OfficeObligationPayload {
	return OfficeObligationPayload{
		UsageEventID: event.UsageEventID, TaskID: event.TaskID, SessionID: event.SessionID,
		TurnID: event.TurnID, AgentProfileID: event.AgentProfileID, AgentType: event.AgentType,
		Model: event.Model, Provider: event.Provider, TokensIn: event.TokensIn,
		TokensCachedRead:         coalesceInt64(event.TokensCachedRead),
		TokensCachedWrite:        coalesceInt64(event.TokensCachedWrite),
		TokensOut:                coalesceInt64(event.TokensOut),
		TokensOutPresent:         event.TokensOut != nil,
		TokensCachedReadPresent:  event.TokensCachedRead != nil,
		TokensCachedWritePresent: event.TokensCachedWrite != nil,
		CostSubcents:             event.CostSubcents, CostSource: event.CostSource, Estimated: event.Estimated,
		OccurredAt: event.OccurredAt.UTC().Format(time.RFC3339Nano), ContractVersion: event.ContractVersion,
		NativeScope: event.NativeScope, ProviderThreadID: event.ProviderThreadID,
		ProviderTurnID: event.ProviderTurnID, ProviderResponseID: event.ProviderResponseID,
		MeasurementSource: event.MeasurementSource, UsageCompleteness: event.UsageCompleteness,
		ReasoningOutput: event.ReasoningOutputTokens, PricingCatalogVersion: event.PricingCatalogVersion,
		RateInputPerMillion: event.RateInputPerMillion, RateCachedReadPerMillion: event.RateCachedReadPerMillion,
		RateCachedWritePerMillion: event.RateCachedWritePerMillion, RateOutputPerMillion: event.RateOutputPerMillion,
	}
}
