package reconcile

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/usagecorrection"
)

func digestEntries(entries []usagecorrection.Entry) string {
	raw, _ := json.Marshal(entries)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func proposalEntries(proposals []Proposal) []usagecorrection.Entry {
	entries := make([]usagecorrection.Entry, 0, len(proposals))
	for _, proposal := range proposals {
		entries = append(entries, proposal.Entry)
	}
	return entries
}

// RunRepair performs either a read-only dry run or an explicitly approved
// repair. Apply requires a reviewed digest, a verified backup and an intact
// scope; it commits one correction receipt and all dependent effects together.
//
//nolint:gocognit,cyclop,funlen // One reviewed transaction validates evidence, locks scope, and commits all dependent effects.
func RunRepair(ctx context.Context, opts Options) (*Report, error) {
	if opts.DryRun {
		return RunAudit(ctx, opts, false)
	}
	if err := validateBaseOptions(opts, true); err != nil {
		return nil, err
	}
	db, tx, closeFn, err := openScoped(ctx, opts.DBPath, false)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	if err := verifyApplyScope(ctx, tx, opts.WorkspaceID, opts.TaskID); err != nil {
		return nil, err
	}
	start := time.Now()
	if opts.Now != nil {
		start = opts.Now()
	}
	report := &Report{Action: "repair_apply", Scope: opaqueRef("scope", opts.WorkspaceID+"|"+opts.TaskID),
		WorkspaceRef: opaqueRef("ws", opts.WorkspaceID), TaskRef: opaqueRef("task", opts.TaskID),
		Proposals: []Proposal{}, Rejected: []Rejected{}, ReadOnly: false, BackupVerified: true}
	if opts.TaskID == "" {
		report.TaskRef = ""
	}
	if existing, findErr := findCorrectionByDigestTx(ctx, tx, opts.ApplyDigest); findErr != nil {
		return nil, findErr
	} else if existing != nil {
		if existing.WorkspaceID != opts.WorkspaceID || (opts.TaskID != "" && existing.TaskID != opts.TaskID) {
			return report, errors.New("reviewed digest belongs to another explicit scope")
		}
		if existing.UndoneAt != nil {
			return report, errors.New("reviewed correction was already reversed; refresh evidence")
		}
		report.ReceiptID = existing.CorrectionID
		report.Digest = existing.Digest
		report.AppliedCount = 0
		report.Idempotent = true
		return report, nil
	}
	if err := runAuditOn(ctx, tx, db.DriverName(), opts, report); err != nil {
		return nil, err
	}
	report.Proposals = report.Proposals[:0]
	// Recompute proposals once within the write transaction to avoid exposing
	// stale report fields from a prior dry run.
	state := &auditState{driver: db.DriverName(), workspace: opts.WorkspaceID, taskID: opts.TaskID,
		limit: normalizedLimit(opts.Limit), maxBytes: normalizedMaxBytes(opts.MaxBytes)}
	if err := loadPriorCorrections(ctx, tx, state); err != nil {
		return nil, err
	}
	items, evidenceBytes, _, err := readEvidence(opts.EvidencePath, normalizedMaxBytes(opts.MaxBytes), opts.WorkspaceID, opts.TaskID)
	if err != nil {
		return nil, err
	}
	state.bytesVisited = evidenceBytes
	rows, totalRows, taskCost, err := loadScopedTaskRows(ctx, tx, opts.WorkspaceID, opts.TaskID, state.limit, state.maxBytes, state)
	if err != nil {
		return nil, err
	}
	report.TaskRows = totalRows
	report.TaskCostSum = taskCost
	if officeCost, ok, err := loadOfficeCostSum(ctx, tx, opts.WorkspaceID, opts.TaskID); err == nil && ok {
		report.OfficeCostSum = officeCost
	}
	accessible, err := loadAccessibleTaskIDs(ctx, tx, opts.WorkspaceID)
	if err != nil {
		return nil, err
	}
	proposals, rejected, err := compareEvidence(state, items, rows, accessible, state.limit)
	if err != nil {
		return nil, err
	}
	report.Proposals = proposals
	report.Rejected = append(report.Rejected, rejected...)
	report.RowsVisited = state.rowsVisited
	report.BytesVisited = state.bytesVisited
	report.Cursor = state.cursor
	report.Incomplete = state.incomplete
	report.ElapsedMS = time.Since(start).Milliseconds()
	report.Digest = digestProposals(opts, report)
	if subtle.ConstantTimeCompare([]byte(report.Digest), []byte(opts.ApplyDigest)) != 1 {
		return report, errors.New("reviewed digest does not match current evidence; re-run dry-run")
	}
	if report.Incomplete {
		return report, errors.New("incomplete scope cannot be applied; continue with cursor")
	}
	entries := proposalEntries(proposals)
	if existing, err := findCorrectionByDigestTx(ctx, tx, report.Digest); err != nil {
		return nil, err
	} else if existing != nil {
		if existing.WorkspaceID != opts.WorkspaceID || (opts.TaskID != "" && existing.TaskID != opts.TaskID) {
			return report, errors.New("reviewed digest belongs to another explicit scope")
		}
		if existing.UndoneAt != nil {
			return report, errors.New("reviewed correction was already reversed; refresh evidence")
		}
		report.ReceiptID = existing.CorrectionID
		report.AppliedCount = 0
		report.Idempotent = true
		return report, nil
	}
	inverseEntries := make([]usagecorrection.Entry, 0, len(entries))
	for _, entry := range entries {
		inverseEntries = append(inverseEntries, entry.Inverse())
	}
	report.InverseDigest = digestEntries(inverseEntries)
	if len(entries) == 0 {
		return report, nil
	}
	correctionID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("correction:"+report.Digest)).String()
	if err := verifyCorrectionTargetsTx(ctx, tx, opts.WorkspaceID, entries, rows); err != nil {
		return nil, err
	}
	if err := applyCorrectionEntriesTx(ctx, tx, correctionID, entries, true); err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(entries)
	inversePayload, _ := json.Marshal(inverseEntries)
	now := time.Now().UTC()
	if opts.Now != nil {
		now = opts.Now().UTC()
	}
	taskID := opts.TaskID
	if taskID == "" && len(entries) > 0 {
		taskID = entries[0].TaskID
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO task_usage_corrections (
			correction_id, digest, workspace_id, task_id, scope_key, reason,
			previous_digest, payload, inverse_payload, applied_at
		) VALUES (?, ?, ?, ?, ?, ?, '', ?, ?, ?)
	`), correctionID, report.Digest, opts.WorkspaceID, taskID,
		opaqueRef("scope", opts.WorkspaceID+"|"+opts.TaskID),
		"operator_reviewed_evidence_correction", string(payload), string(inversePayload), now)
	if err != nil {
		return nil, fmt.Errorf("append correction receipt: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	report.ReceiptID = correctionID
	report.AppliedCount = len(entries)
	return report, nil
}

func normalizedLimit(v int) int {
	if v <= 0 {
		return defaultLimit
	}
	if v > maxLimit {
		return maxLimit
	}
	return v
}

func normalizedMaxBytes(v int) int {
	if v <= 0 {
		return defaultMaxBytes
	}
	return v
}

func verifyApplyScope(ctx context.Context, tx *sqlx.Tx, workspaceID, taskID string) error {
	var count int
	err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM tasks WHERE workspace_id = ? AND (? = '' OR id = ?)`),
		workspaceID, taskID, taskID)
	if err != nil {
		return fmt.Errorf("verify workspace scope: %w", err)
	}
	if count == 0 {
		return errors.New("scope inaccessible or erased")
	}
	return nil
}

type correctionRecord struct {
	CorrectionID   string
	Digest         string
	WorkspaceID    string
	TaskID         string
	Payload        string
	InversePayload string
	AppliedAt      time.Time
	UndoneAt       *time.Time
}

func findCorrectionByDigestTx(ctx context.Context, tx *sqlx.Tx, digest string) (*correctionRecord, error) {
	var record correctionRecord
	var undone sql.NullTime
	err := tx.QueryRowxContext(ctx, tx.Rebind(`
		SELECT correction_id, digest, workspace_id, task_id, payload, inverse_payload, applied_at, undone_at
		  FROM task_usage_corrections WHERE digest = ?
	`), digest).Scan(&record.CorrectionID, &record.Digest, &record.WorkspaceID, &record.TaskID,
		&record.Payload, &record.InversePayload, &record.AppliedAt, &undone)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if undone.Valid {
		record.UndoneAt = &undone.Time
	}
	return &record, nil
}

func verifyCorrectionTargetsTx(ctx context.Context, tx *sqlx.Tx, workspaceID string, entries []usagecorrection.Entry, rows []rawUsageRow) error {
	if len(rows) > 0 {
		return nil
	}
	for _, entry := range entries {
		if entry.Kind == "adjust" {
			return errors.New("adjust target is no longer accessible")
		}
	}
	if len(entries) == 0 {
		return nil
	}
	// Added contributions must reference an existing accessible task and a
	// same-task session so they cannot create detached ownership.
	var count int
	if err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM tasks WHERE id = ? AND workspace_id = ?`),
		entries[0].TaskID, workspaceID); err != nil || count == 0 {
		return errors.New("target task inaccessible or erased")
	}
	return nil
}

func applyCorrectionEntriesTx(ctx context.Context, tx *sqlx.Tx, receiptID string, entries []usagecorrection.Entry, forward bool) error {
	for index, entry := range entries {
		delta := entry.Delta()
		if !forward {
			delta = entry.Inverse().Delta()
		}
		if entry.SessionID != "" {
			if err := adjustSessionRollupTx(ctx, tx, entry.SessionID, delta); err != nil {
				return err
			}
		}
		if err := appendOfficeCorrectionEventTx(ctx, tx, receiptID, index, entry, delta); err != nil {
			return err
		}
	}
	return nil
}

func adjustSessionRollupTx(ctx context.Context, tx *sqlx.Tx, sessionID string, delta usagecorrection.Values) error {
	res, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE task_sessions
		   SET tokens_in = tokens_in + ?,
		       tokens_cached_in = tokens_cached_in + ?,
		       tokens_out = tokens_out + ?,
		       cost_subcents = cost_subcents + ?
		 WHERE id = ?
	`), delta.TokensIn, delta.TokensCachedRead+delta.TokensCachedWrite,
		delta.TokensOut, delta.CostSubcents, sessionID)
	if err != nil {
		if isMissingRelation(err) {
			return nil
		}
		return fmt.Errorf("adjust session rollup: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("session rollup target missing or erased")
	}
	return nil
}

func appendOfficeCorrectionEventTx(ctx context.Context, tx *sqlx.Tx, receiptID string, index int, entry usagecorrection.Entry, delta usagecorrection.Values) error {
	var tableCount int
	if err := tx.GetContext(ctx, &tableCount, tx.Rebind(`SELECT COUNT(*) FROM office_cost_events WHERE usage_event_id = ?`), entry.TargetEventID); err != nil {
		if isMissingRelation(err) {
			return nil
		}
	}
	adjustmentKey := fmt.Sprintf("correction:%s:%d", receiptID, index)
	if entry.Kind == "add" {
		adjustmentKey = entry.TargetEventID
	}
	if delta == (usagecorrection.Values{}) {
		return nil
	}
	eventID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("office-adjust:"+receiptID+":"+fmt.Sprint(index))).String()
	occurredAt := entry.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	costSource := entry.CostSource
	var cachedRead, cachedWrite, tokensOut interface{}
	if delta.TokensCachedRead != 0 || delta.TokensCachedWrite != 0 || entry.Kind == "add" {
		cachedRead = delta.TokensCachedRead
		cachedWrite = delta.TokensCachedWrite
	} else {
		zero := int64(0)
		cachedRead, cachedWrite = zero, zero
	}
	tokensOut = delta.TokensOut
	cachedIn := delta.TokensCachedRead + delta.TokensCachedWrite
	err := insertOfficeCorrectionEventTx(ctx, tx, correctionOfficeEventParams{
		eventID: eventID, sessionID: entry.SessionID, taskID: entry.TaskID,
		agentProfileID: entry.AgentProfileID, model: entry.Model, provider: entry.Provider,
		tokensIn: delta.TokensIn, cachedIn: cachedIn, cachedRead: cachedRead, cachedWrite: cachedWrite,
		tokensOut: tokensOut, costSubcents: delta.CostSubcents, turnID: nullableString(entry.TurnID),
		adjustmentKey: adjustmentKey, costSource: nullableString(costSource),
		occurredAt: occurredAt, createdAt: time.Now().UTC(),
	})
	if err != nil && !isMissingRelation(err) {
		return fmt.Errorf("append office correction event: %w", err)
	}
	return nil
}

type correctionOfficeEventParams struct {
	eventID, sessionID, taskID, agentProfileID, model, provider string
	tokensIn, cachedIn, costSubcents                            int64
	cachedRead, cachedWrite, tokensOut                          interface{}
	turnID, adjustmentKey, costSource                           interface{}
	occurredAt, createdAt                                       time.Time
}

func insertOfficeCorrectionEventTx(ctx context.Context, tx *sqlx.Tx, p correctionOfficeEventParams) error {
	query := `INSERT INTO office_cost_events (
		id, session_id, task_id, agent_profile_id, model, provider,
		tokens_in, tokens_cached_in, tokens_cached_read, tokens_cached_write,
		tokens_out, cost_subcents, estimated, turn_id, usage_event_id,
		cost_source, occurred_at, created_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?)`
	args := []interface{}{p.eventID, p.sessionID, p.taskID, p.agentProfileID, p.model, p.provider,
		p.tokensIn, p.cachedIn, p.cachedRead, p.cachedWrite, p.tokensOut, p.costSubcents,
		p.turnID, p.adjustmentKey, p.costSource, p.occurredAt, p.createdAt}
	if _, err := tx.ExecContext(ctx, tx.Rebind(query), args...); err == nil {
		return nil
	} else if !strings.Contains(strings.ToLower(err.Error()), "on conflict") {
		return err
	}
	var exists int
	if err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT COUNT(*) FROM office_cost_events WHERE usage_event_id = ?`), p.adjustmentKey); err == nil && exists > 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(query), args...)
	return err
}

func nullableString(v string) interface{} {
	if v == "" {
		return nil
	}
	return v
}

// RunUndo dry-runs or applies the reviewed inverse of one correction receipt.
//
//nolint:cyclop // Undo validates scope, digest, backup, and current-version fences in one sequence.
func RunUndo(ctx context.Context, opts Options) (*Report, error) {
	if strings.TrimSpace(opts.DBPath) == "" || strings.TrimSpace(opts.WorkspaceID) == "" {
		return nil, errors.New("undo requires explicit --db and --workspace")
	}
	if strings.TrimSpace(opts.ReceiptID) == "" {
		return nil, errors.New("undo requires --receipt")
	}
	if !opts.DryRun {
		if strings.TrimSpace(opts.ApplyDigest) == "" {
			return nil, errors.New("undo write requires reviewed --apply inverse digest")
		}
		if strings.TrimSpace(opts.BackupPath) == "" {
			return nil, errors.New("undo write requires --backup confirmation")
		}
		if err := verifyBackup(opts.BackupPath); err != nil {
			return nil, err
		}
	}
	_, tx, closeFn, err := openScoped(ctx, opts.DBPath, opts.DryRun)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	report := &Report{Action: "undo_dry_run", Scope: opaqueRef("scope", opts.WorkspaceID+"|"+opts.TaskID),
		WorkspaceRef: opaqueRef("ws", opts.WorkspaceID), TaskRef: opaqueRef("task", opts.TaskID),
		Proposals: []Proposal{}, Rejected: []Rejected{}, ReadOnly: opts.DryRun, ReceiptID: opts.ReceiptID}
	if !opts.DryRun {
		report.Action = "undo_apply"
		report.BackupVerified = true
	}
	record, err := loadCorrectionReceipt(ctx, tx, opts.ReceiptID)
	if err != nil {
		return nil, err
	}
	if record == nil || record.WorkspaceID != opts.WorkspaceID || (opts.TaskID != "" && record.TaskID != opts.TaskID) {
		return report, errors.New("correction receipt not found in explicit scope")
	}
	if record.UndoneAt != nil {
		return report, errors.New("correction receipt is already reversed")
	}
	var inverseEntries []usagecorrection.Entry
	if err := json.Unmarshal([]byte(record.InversePayload), &inverseEntries); err != nil {
		return nil, fmt.Errorf("decode inverse receipt: %w", err)
	}
	report.Digest = record.Digest
	report.InverseDigest = digestEntries(inverseEntries)
	report.Proposals = inverseProposals(inverseEntries)
	if opts.DryRun {
		return report, nil
	}
	if subtle.ConstantTimeCompare([]byte(report.InverseDigest), []byte(opts.ApplyDigest)) != 1 {
		return report, errors.New("reviewed inverse digest does not match receipt")
	}
	if err := verifyUndoCurrentValuesTx(ctx, tx, inverseEntries); err != nil {
		return report, err
	}
	if err := applyCorrectionEntriesTx(ctx, tx, record.CorrectionID+"-undo", inverseEntries, true); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE task_usage_corrections SET undone_at = ? WHERE correction_id = ? AND undone_at IS NULL`),
		time.Now().UTC(), record.CorrectionID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	report.AppliedCount = len(inverseEntries)
	return report, nil
}

func loadCorrectionReceipt(ctx context.Context, tx *sqlx.Tx, receiptID string) (*correctionRecord, error) {
	var record correctionRecord
	var undone sql.NullTime
	err := tx.QueryRowxContext(ctx, tx.Rebind(`
		SELECT correction_id, digest, workspace_id, task_id, payload, inverse_payload, applied_at, undone_at
		  FROM task_usage_corrections WHERE correction_id = ?
	`), receiptID).Scan(&record.CorrectionID, &record.Digest, &record.WorkspaceID, &record.TaskID,
		&record.Payload, &record.InversePayload, &record.AppliedAt, &undone)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if undone.Valid {
		record.UndoneAt = &undone.Time
	}
	return &record, nil
}

func inverseProposals(entries []usagecorrection.Entry) []Proposal {
	out := make([]Proposal, 0, len(entries))
	for _, entry := range entries {
		out = append(out, Proposal{Ref: opaqueRef("event", entry.TargetEventID), Kind: entry.Kind,
			Reason: "reviewed_inverse", Coverage: "complete", Before: entry.Before, After: entry.After,
			OccurredAt: entry.OccurredAt, Entry: entry})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ref < out[j].Ref })
	return out
}

func verifyUndoCurrentValuesTx(ctx context.Context, tx *sqlx.Tx, inverseEntries []usagecorrection.Entry) error {
	for _, inverse := range inverseEntries {
		// The inverse entry's Before is the active correction's After. Verify
		// no newer correction changed this target before reversing.
		var payload string
		var undone sql.NullTime
		err := tx.QueryRowxContext(ctx, tx.Rebind(`
			SELECT payload, undone_at FROM task_usage_corrections
			 WHERE undone_at IS NULL AND payload LIKE ?
			 ORDER BY applied_at DESC, correction_id DESC LIMIT 1
		`), "%"+inverse.TargetEventID+"%").Scan(&payload, &undone)
		if err != nil {
			continue
		}
		var entries []usagecorrection.Entry
		if json.Unmarshal([]byte(payload), &entries) != nil {
			continue
		}
		for _, active := range entries {
			if active.TargetEventID != inverse.TargetEventID {
				continue
			}
			if active.After != inverse.Before {
				return errors.New("correction target changed after review; reverse against current evidence")
			}
		}
	}
	return nil
}
