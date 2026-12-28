package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
)

// ErrStepCompletionStale means the calling turn no longer owns the current entry.
var ErrStepCompletionStale = errors.New("workflow entry changed before signal was recorded")

var (
	ErrStepCompletionOwnerRequired    = errors.New("only the committed workflow session may complete this entry")
	ErrStepCompletionOwnerUnavailable = errors.New("workflow session owner is not committed for this entry")
	ErrStepCompletionWaitConflict     = errors.New("workflow wait already owns this turn")
)

// ClaimStepCompletionSignal serializes entry validation and source-specific
// deduplication against task moves. A nil entry is reserved for the no-turn
// compatibility path.
//
// The idempotency key is (session, source turn, workflow entry). The first
// accepted payload wins within one source turn; a later current turn in the
// same entry replaces an unconsumed earlier source. A receipt is written with
// the signal so a retry can distinguish acceptance from a committed move.
func (r *Repository) ClaimStepCompletionSignal(ctx context.Context, taskID, sessionID string, signal models.PendingStepCompletionSignal) (models.PendingStepCompletionSignal, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return signal, false, err
	}
	defer func() { _ = tx.Rollback() }()
	entry, err := r.lockStepCompletionEntryTx(ctx, tx, taskID, signal)
	if err != nil {
		return signal, false, err
	}
	signal.WorkflowStepTransitionID = &entry
	metadata, err := r.lockStepCompletionSessionTx(ctx, tx, taskID, sessionID)
	if err != nil {
		return signal, false, err
	}
	if err := r.checkWorkflowSessionRouteOwnerTx(
		ctx, tx, taskID, signal.StepID, entry, sessionID, signal.WorkflowSessionOwnerEpoch,
	); err != nil {
		return signal, false, err
	}
	if err := r.validateStepCompletionSourceTurnTx(ctx, tx, taskID, sessionID, signal); err != nil {
		return signal, false, err
	}
	bag, err := decodeStepCompletionMetadata(metadata)
	if err != nil {
		return signal, false, err
	}
	pending, hasPending := models.LoadPendingStepSignal(bag)
	receipt, hasReceipt := models.LoadStepCompletionReceipt(bag)

	if hasPending && pending.MatchesWorkflowEntry(signal.StepID, entry) {
		if pending.SourceTurnID == signal.SourceTurnID {
			return pending, false, tx.Commit()
		}
		// A no-turn compatibility claim is entry-wide first-wins and can never
		// replace a signal that already has source identity.
		if signal.SourceTurnID == "" {
			return pending, false, tx.Commit()
		}
	}
	if hasReceipt && receipt.MatchesSource(signal) {
		// A different bag entry means this receipt was already consumed or the
		// bag was replaced; never let the receipt mask a fresh pending source.
		if !hasPending || pending.SignalID == receipt.SignalID {
			return models.SignalFromReceipt(receipt), false, tx.Commit()
		}
	}
	if signal.SourceTurnID != "" {
		current, found, err := r.latestTurnIDForClaimTx(ctx, tx, sessionID)
		if err != nil {
			return signal, false, err
		}
		if !found || current != signal.SourceTurnID {
			return signal, false, ErrStepCompletionStale
		}
	}

	signal.SignalID = models.NewStepCompletionSignalID()
	acceptedReceipt := models.NewStepCompletionReceipt(taskID, sessionID, signal, signal.SignaledAt)
	if err := r.writeStepCompletionClaimTx(ctx, tx, sessionID, signal, acceptedReceipt); err != nil {
		return signal, false, err
	}
	return signal, true, tx.Commit()
}

func (r *Repository) validateStepCompletionSourceTurnTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID, sessionID string,
	signal models.PendingStepCompletionSignal,
) error {
	if signal.SourceTurnID == "" {
		return nil
	}
	matches, err := r.workflowTurnMatchesSignalTx(ctx, tx, taskID, sessionID, signal)
	if err != nil {
		return err
	}
	if !matches {
		return ErrStepCompletionStale
	}
	var turnOpen bool
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT EXISTS (
		SELECT 1 FROM task_session_turns WHERE id = ? AND task_id = ? AND task_session_id = ? AND completed_at IS NULL
	)`), signal.SourceTurnID, taskID, sessionID).Scan(&turnOpen); err != nil {
		return err
	}
	if !turnOpen {
		return ErrStepCompletionStale
	}
	var yielded bool
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT EXISTS (
		SELECT 1 FROM workflow_waits
		WHERE task_id = ? AND session_id = ? AND yield_turn_id = ?
	)`), taskID, sessionID, signal.SourceTurnID).Scan(&yielded); err != nil {
		return err
	}
	if yielded {
		return ErrStepCompletionWaitConflict
	}
	return nil
}

// lockStepCompletionSessionTx validates ownership and returns the current
// metadata snapshot under the task lock already held by the claim.
func (r *Repository) lockStepCompletionSessionTx(ctx context.Context, tx *sql.Tx, taskID, sessionID string) (string, error) {
	var owner, metadata string
	err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_id,COALESCE(NULLIF(metadata,''),'{}') FROM task_sessions WHERE id=?`), sessionID).Scan(&owner, &metadata)
	if err != nil {
		return "", err
	}
	if owner != taskID {
		return "", ErrStepCompletionStale
	}
	return metadata, nil
}

func decodeStepCompletionMetadata(metadata string) (map[string]interface{}, error) {
	var bag map[string]interface{}
	if err := json.Unmarshal([]byte(metadata), &bag); err != nil {
		return nil, fmt.Errorf("decode completion metadata: %w", err)
	}
	if bag == nil {
		bag = map[string]interface{}{}
	}
	return bag, nil
}

// latestTurnIDForClaimTx rechecks the captured source against the session's
// current persisted turn. Lifecycle-only turns never supersede a source. It
// reads under the already-held task lock and never takes the session-turn
// advisory lock, preserving the task-first order used by stamped turn creation.
func (r *Repository) latestTurnIDForClaimTx(ctx context.Context, tx *sql.Tx, sessionID string) (string, bool, error) {
	query := fmt.Sprintf(`
		SELECT id FROM task_session_turns turn_row
		WHERE turn_row.task_session_id = ? AND %s AND NOT (%s)
		ORDER BY turn_row.started_at DESC, turn_row.created_at DESC, turn_row.id DESC
		LIMIT 1
	`, turnHistoryPredicate(r.db.DriverName(), "turn_row"),
		turnLifecycleOnlyPredicate(r.db.DriverName(), "turn_row"))
	var turnID string
	err := tx.QueryRowContext(ctx, r.db.Rebind(query), sessionID).Scan(&turnID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return turnID, true, nil
}

func (r *Repository) workflowTurnMatchesSignalTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID, sessionID string,
	signal models.PendingStepCompletionSignal,
) (bool, error) {
	var turnTaskID, metadataRaw string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT task_id, COALESCE(metadata, '{}') FROM task_session_turns WHERE id = ? AND task_session_id = ?`),
		signal.SourceTurnID, sessionID,
	).Scan(&turnTaskID, &metadataRaw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if turnTaskID != taskID {
		return false, nil
	}
	metadata, err := decodeStepCompletionMetadata(metadataRaw)
	if err != nil {
		return false, err
	}
	turnStepID := models.StringFromAny(metadata[models.TurnMetaKeyWorkflowStepIDAtStart])
	if turnStepID == "" {
		return signal.WorkflowSessionOwnerEpoch == 0 && signal.WorkflowStepTransitionID == nil, nil
	}
	if turnStepID != signal.StepID {
		return false, nil
	}
	entryID := int64(0)
	if raw, present := metadata[models.TurnMetaKeyWorkflowStepTransitionIDAtStart]; present {
		var valid bool
		entryID, valid = models.WorkflowEntryIDFromAny(raw)
		if !valid {
			return false, nil
		}
	}
	if !signal.MatchesWorkflowEntry(turnStepID, entryID) {
		return false, nil
	}
	rawOwnerEpoch, hasOwnerEpoch := metadata[models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart]
	if signal.WorkflowSessionOwnerEpoch == 0 {
		return !hasOwnerEpoch, nil
	}
	ownerEpoch, valid := models.WorkflowSessionOwnerEpochFromAny(rawOwnerEpoch)
	return hasOwnerEpoch && valid && ownerEpoch == signal.WorkflowSessionOwnerEpoch, nil
}

func (r *Repository) checkWorkflowSessionRouteOwnerTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID, stepID string,
	entryID int64,
	sessionID string,
	ownerEpoch uint64,
) error {
	currentStep, metadata, err := r.workflowSessionRouteMetadataTx(ctx, tx, taskID)
	if err != nil {
		return err
	}
	return checkWorkflowSessionRouteOwner(currentStep, metadata, stepID, entryID, sessionID, ownerEpoch)
}

func (r *Repository) workflowSessionRouteMetadataTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID string,
) (string, map[string]interface{}, error) {
	var currentStep, metadataRaw string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COALESCE(workflow_step_id, ''), COALESCE(metadata, '{}')
		FROM tasks WHERE id = ?
	`), taskID).Scan(&currentStep, &metadataRaw); err != nil {
		return "", nil, err
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal([]byte(metadataRaw), &metadata); err != nil {
		return "", nil, fmt.Errorf("decode workflow session owner: %w", err)
	}
	return currentStep, metadata, nil
}

func checkWorkflowSessionRouteOwner(
	currentStep string,
	metadata map[string]interface{},
	stepID string,
	entryID int64,
	sessionID string,
	ownerEpoch uint64,
) error {
	_, routePresent := metadata[models.MetaKeyWorkflowSessionRoute]
	if !routePresent {
		if ownerEpoch != 0 {
			return ErrStepCompletionOwnerUnavailable
		}
		return nil
	}
	route, valid := models.LoadWorkflowSessionRoute(metadata)
	if !valid {
		return ErrStepCompletionOwnerUnavailable
	}
	if route.DestinationStepID != stepID || currentStep != stepID {
		if ownerEpoch != 0 {
			return ErrStepCompletionStale
		}
		return nil
	}
	if route.Phase != workflowSessionRoutePhaseCommitted || route.OwnerEpoch == 0 || route.DestinationID == "" ||
		!route.OwnerEntryIDSet || route.OwnerEntryID != entryID {
		return ErrStepCompletionOwnerUnavailable
	}
	if route.DestinationID != sessionID {
		return ErrStepCompletionOwnerRequired
	}
	if ownerEpoch == 0 {
		return ErrStepCompletionOwnerUnavailable
	}
	if route.OwnerEpoch != ownerEpoch {
		return ErrStepCompletionStale
	}
	return nil
}

func (r *Repository) workflowSessionOwnerGuardMatchesTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID, stepID string,
) (bool, error) {
	guard, guarded := models.WorkflowSessionOwnerGuardFromContext(ctx, taskID, stepID)
	if !guarded {
		return true, nil
	}
	if guard.EntryID < 0 || guard.OwnerEpoch == 0 || guard.SessionID == "" || guard.TurnID == "" {
		return false, nil
	}
	return r.workflowSessionOwnerGuardMatchesClaimTx(ctx, tx, taskID, stepID, guard)
}

func (r *Repository) workflowSessionOwnerGuardMatchesClaimTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID, stepID string,
	guard models.WorkflowSessionOwnerGuard,
) (bool, error) {
	owned, err := r.workflowOwnerGuardSessionBelongsToTaskTx(ctx, tx, guard.SessionID, taskID)
	if err != nil || !owned {
		return owned, err
	}
	_, valid, err := r.workflowOwnerGuardRouteTx(ctx, tx, taskID, stepID, guard)
	if err != nil || !valid {
		return valid, err
	}
	return r.workflowOwnerGuardTurnMatchesTx(ctx, tx, guard)
}

func (r *Repository) workflowOwnerGuardSessionBelongsToTaskTx(
	ctx context.Context,
	tx *sql.Tx,
	sessionID, taskID string,
) (bool, error) {
	var sessionTaskID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT task_id FROM task_sessions WHERE id = ?`), sessionID).Scan(&sessionTaskID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return sessionTaskID == taskID, nil
}

func (r *Repository) workflowOwnerGuardRouteTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID, stepID string,
	guard models.WorkflowSessionOwnerGuard,
) (models.WorkflowSessionRoute, bool, error) {
	var metadataRaw string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT COALESCE(metadata, '{}') FROM tasks WHERE id = ?`), taskID).Scan(&metadataRaw); err != nil {
		return models.WorkflowSessionRoute{}, false, err
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal([]byte(metadataRaw), &metadata); err != nil {
		return models.WorkflowSessionRoute{}, false, fmt.Errorf("decode workflow session owner: %w", err)
	}
	route, valid := models.LoadWorkflowSessionRoute(metadata)
	if !valid || route.Phase != workflowSessionRoutePhaseCommitted || route.DestinationStepID != stepID ||
		route.DestinationID != guard.SessionID || route.OwnerEpoch != guard.OwnerEpoch ||
		!route.OwnerEntryIDSet || route.OwnerEntryID != guard.EntryID {
		return models.WorkflowSessionRoute{}, false, nil
	}
	return route, true, nil
}

func (r *Repository) workflowOwnerGuardTurnMatchesTx(
	ctx context.Context,
	tx *sql.Tx,
	guard models.WorkflowSessionOwnerGuard,
) (bool, error) {
	latestTurnID, found, err := r.latestTurnIDForClaimTx(ctx, tx, guard.SessionID)
	if err != nil {
		return false, err
	}
	if !found || latestTurnID != guard.TurnID {
		return false, nil
	}
	var turnMetadataRaw string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT COALESCE(metadata, '{}') FROM task_session_turns WHERE id = ? AND task_session_id = ?`),
		guard.TurnID, guard.SessionID,
	).Scan(&turnMetadataRaw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	turnMetadata, err := decodeStepCompletionMetadata(turnMetadataRaw)
	if err != nil {
		return false, err
	}
	ownerEpoch, valid := models.WorkflowSessionOwnerEpochFromAny(
		turnMetadata[models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart],
	)
	return valid && ownerEpoch == guard.OwnerEpoch, nil
}

// writeStepCompletionClaimTx writes the winning signal and its pending receipt
// together. Both writes share the claim transaction.
func (r *Repository) writeStepCompletionClaimTx(ctx context.Context, tx *sql.Tx, sessionID string, signal models.PendingStepCompletionSignal, receipt models.StepCompletionReceipt) error {
	if err := r.updateStepCompletionMetadataKeyTx(ctx, tx, sessionID, models.SessionMetaKeyPendingStepCompletion, signal); err != nil {
		return err
	}
	return r.updateStepCompletionMetadataKeyTx(ctx, tx, sessionID, models.SessionMetaKeyLastStepCompletionReceipt, receipt)
}

func (r *Repository) updateStepCompletionMetadataKeyTx(ctx context.Context, tx *sql.Tx, sessionID, key string, value interface{}) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(metadataKeyUpdateQuery("task_sessions", r.db.DriverName())), metadataKeyUpdateArgs(r.db.DriverName(), key, string(raw), r.nowUTC(), sessionID)...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return sql.ErrNoRows
	}
	return nil
}

// SetStepCompletionReceiptOutcome updates a receipt's outcome only while the
// exact accepted signal still owns the bounded slot. A delayed writer therefore
// cannot mark a replacement as blocked or unconfigured.
func (r *Repository) SetStepCompletionReceiptOutcome(ctx context.Context, sessionID, signalID, outcome, reason string) (bool, error) {
	if sessionID == "" || signalID == "" || outcome == "" {
		return false, nil
	}
	session, err := r.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, err
	}
	receipt, ok := models.LoadStepCompletionReceipt(session.Metadata)
	if !ok || receipt.SignalID != signalID {
		return false, nil
	}
	if receipt.IsCommitted() {
		// A delayed not_configured or blocked writer must never downgrade
		// committed transition proof.
		return false, nil
	}
	receipt.Outcome = outcome
	receipt.Reason = reason
	expected, present := session.Metadata[models.SessionMetaKeyLastStepCompletionReceipt]
	if !present {
		return false, nil
	}
	return r.SetSessionMetadataKeyIfJSONValue(ctx, sessionID, models.SessionMetaKeyLastStepCompletionReceipt, expected, receipt)
}

// GetStepCompletionReceipt returns the retained receipt when it matches the
// requested signal identity.
func (r *Repository) GetStepCompletionReceipt(ctx context.Context, sessionID, signalID string) (models.StepCompletionReceipt, bool, error) {
	session, err := r.GetTaskSession(ctx, sessionID)
	if err != nil {
		return models.StepCompletionReceipt{}, false, err
	}
	receipt, ok := models.LoadStepCompletionReceipt(session.Metadata)
	if !ok || (signalID != "" && receipt.SignalID != signalID) {
		return models.StepCompletionReceipt{}, false, nil
	}
	return receipt, true, nil
}

func (r *Repository) lockStepCompletionEntryTx(ctx context.Context, tx *sql.Tx, taskID string, signal models.PendingStepCompletionSignal) (int64, error) {
	_, stepID, found, err := r.readTaskStepInTx(ctx, tx, taskID)
	if err != nil {
		return 0, err
	}
	if !found || stepID != signal.StepID {
		return 0, ErrStepCompletionStale
	}
	entry, err := r.getLatestTaskStepTransitionIDTx(ctx, tx, taskID)
	if err != nil {
		return 0, err
	}
	if signal.WorkflowStepTransitionID != nil && *signal.WorkflowStepTransitionID != entry {
		return 0, ErrStepCompletionStale
	}
	return entry, nil
}

// ErrStepCompletionReceiptMissing means a guarded completion committed without
// its matching accepted receipt. The move must roll back so the signal remains
// retryable.
var ErrStepCompletionReceiptMissing = errors.New("step completion receipt is missing")

// stepCompletionSignalMatchesGuardTx re-reads the persisted pending signal
// under the move transaction. A removed or replaced source cannot authorize a
// prepared transition. A legacy guard without signal identity keeps its
// entry-only fence.
func (r *Repository) stepCompletionSignalMatchesGuardTx(ctx context.Context, tx *sql.Tx, taskID, stepID string) (bool, error) {
	guard, ok := models.WorkflowStepCompletionGuardFromContext(ctx, taskID, stepID)
	if !ok || guard.SignalID == "" || guard.SessionID == "" {
		return true, nil
	}
	if guard.ExpectedTurnID != "" {
		latest, found, err := r.latestTurnIDForClaimTx(ctx, tx, guard.SessionID)
		if err != nil {
			return false, err
		}
		if !found || latest != guard.ExpectedTurnID {
			return false, nil
		}
	}
	metadata, err := r.readStepCompletionSessionMetadataTx(ctx, tx, taskID, guard.SessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	bag, err := decodeStepCompletionMetadata(metadata)
	if err != nil {
		return false, err
	}
	pending, ok := models.LoadPendingStepSignal(bag)
	if !ok {
		return false, nil
	}
	if pending.SignalID != guard.SignalID {
		return false, nil
	}
	if pending.SourceTurnID != "" {
		matches, err := r.workflowTurnMatchesSignalTx(ctx, tx, taskID, guard.SessionID, pending)
		if err != nil {
			return false, err
		}
		if !matches {
			return false, nil
		}
	}
	entryID, err := r.getLatestTaskStepTransitionIDTx(ctx, tx, taskID)
	if err != nil {
		return false, err
	}
	if err := r.checkWorkflowSessionRouteOwnerTx(
		ctx, tx, taskID, stepID, entryID, guard.SessionID, pending.WorkflowSessionOwnerEpoch,
	); err != nil {
		return false, nil
	}
	return true, nil
}

// recordStepCompletionProofTx persists the committed ledger identity on the
// matching receipt in the same transaction as the move.
func (r *Repository) recordStepCompletionProofTx(ctx context.Context, tx *sql.Tx, taskID, stepID string, task *models.Task, admitted bool) error {
	guard, ok := models.WorkflowStepCompletionGuardFromContext(ctx, taskID, stepID)
	if !ok || guard.SignalID == "" || guard.SessionID == "" {
		return nil
	}
	metadata, err := r.readStepCompletionSessionMetadataTx(ctx, tx, taskID, guard.SessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %s", ErrStepCompletionReceiptMissing, guard.SignalID)
		}
		return err
	}
	bag, err := decodeStepCompletionMetadata(metadata)
	if err != nil {
		return err
	}
	receipt, ok := models.LoadStepCompletionReceipt(bag)
	if !ok || receipt.SignalID != guard.SignalID {
		return fmt.Errorf("%w: %s", ErrStepCompletionReceiptMissing, guard.SignalID)
	}
	committed := receipt.WithTransition(models.StepCompletionTransition{
		LedgerID:   task.WorkflowStepTransitionID,
		WorkflowID: task.WorkflowID,
		StepID:     task.WorkflowStepID,
		Queued:     !admitted,
	})
	return r.updateStepCompletionMetadataKeyTx(ctx, tx, guard.SessionID, models.SessionMetaKeyLastStepCompletionReceipt, committed)
}

func (r *Repository) readStepCompletionSessionMetadataTx(ctx context.Context, tx *sql.Tx, taskID, sessionID string) (string, error) {
	var owner, metadata string
	err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT task_id,COALESCE(NULLIF(metadata,''),'{}') FROM task_sessions WHERE id=?`,
	), sessionID).Scan(&owner, &metadata)
	if err != nil {
		return "", err
	}
	if owner != taskID {
		return "", sql.ErrNoRows
	}
	return metadata, nil
}

// rebaseCompletionHandoff overlays only the carry slot owned by this completion.
// All unrelated task metadata comes from the locked current row.
func rebaseCompletionHandoff(ctx context.Context, requested, current *models.Task, stepID string) {
	if !models.WorkflowStepCompletionOwnsHandoff(ctx, requested.ID, stepID) {
		return
	}
	if current.Metadata == nil {
		current.Metadata = make(map[string]interface{})
	}
	if carry, present := requested.Metadata[models.MetaKeyStepHandoffCarry]; present {
		current.Metadata[models.MetaKeyStepHandoffCarry] = carry
	} else {
		delete(current.Metadata, models.MetaKeyStepHandoffCarry)
	}
}
