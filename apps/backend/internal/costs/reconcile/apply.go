//revive:disable:file-length-limit // Reviewed repair keeps validation, locking, effects, and readback in one transaction module.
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
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/usagecorrection"
	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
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

// RunRepair performs either a read-only dry run or an explicitly approved
// repair. Apply requires a reviewed digest, an independently validated backup
// and an intact scope; it commits one correction receipt and all dependent
// effects together.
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
	start := time.Now()
	if opts.Now != nil {
		start = opts.Now()
	}
	report := newReport(opts, "repair_apply", false)
	report.BackupVerified = true
	if err := verifyApplyScope(ctx, tx, opts.WorkspaceID, opts.TaskID); err != nil {
		return nil, fmt.Errorf("verify scope: %w", err)
	}
	if err := lockScopeTx(ctx, tx, db.DriverName(), opts.WorkspaceID, opts.TaskID); err != nil {
		return nil, fmt.Errorf("lock scope: %w", err)
	}
	if existing, findErr := findCorrectionByDigestTx(ctx, tx, opts.ApplyDigest); findErr != nil {
		return nil, fmt.Errorf("find correction: %w", findErr)
	} else if existing != nil {
		return settledExistingCorrection(opts, existing, report)
	}
	if err := verifyBackup(opts); err != nil {
		return nil, fmt.Errorf("verify backup: %w", err)
	}
	auditOpts := opts
	// Write approval is rederived from the complete evidence, never from
	// caller-supplied read-only continuation state.
	auditOpts.Cursor = ""
	for page := 0; ; page++ {
		if page > 10000 {
			return nil, errors.New("bounded audit pagination exceeded maximum pages")
		}
		pageReport := newReport(auditOpts, "repair_apply", false)
		pageReport.BackupVerified = true
		if err := runAuditOn(ctx, tx, db.DriverName(), auditOpts, pageReport); err != nil {
			return nil, fmt.Errorf("audit page: %w", err)
		}
		report = pageReport
		if !report.Incomplete {
			break
		}
		if report.Cursor == "" {
			return report, errors.New("incomplete scope has no continuation cursor")
		}
		auditOpts.Cursor = report.Cursor
	}
	report.ElapsedMS = time.Since(start).Milliseconds()
	report.Digest = digestProposals(opts, report)
	if subtle.ConstantTimeCompare([]byte(report.Digest), []byte(opts.ApplyDigest)) != 1 {
		return report, errors.New("reviewed digest does not match current evidence; re-run dry-run")
	}
	if report.Incomplete {
		return report, errors.New("incomplete scope cannot be applied; continue with cursor")
	}
	if report.blocked {
		reasons := uniqueStrings(report.blockReasons)
		return report, fmt.Errorf("evidence contains blocked groups: %s", strings.Join(reasons, ","))
	}
	if reason := report.ComparisonBlock; reason != "" {
		return report, fmt.Errorf("materialized state is stale or unsafe for apply: %s", reason)
	}
	if existing, err := findCorrectionByDigestTx(ctx, tx, report.Digest); err != nil {
		return nil, fmt.Errorf("find correction again: %w", err)
	} else if existing != nil {
		return settledExistingCorrection(opts, existing, report)
	}
	entries := proposalEntries(report.Proposals)
	inverseEntries := make([]usagecorrection.Entry, 0, len(entries))
	for _, entry := range entries {
		inverseEntries = append(inverseEntries, entry.Inverse())
	}
	report.InverseDigest = digestEntries(inverseEntries)
	if len(entries) == 0 {
		report.Rejected = append(report.Rejected, report.Rejected...)
		return report, nil
	}
	if err := lockCorrectionTargetsTx(ctx, tx, db.DriverName(), opts.WorkspaceID, entries); err != nil {
		return nil, fmt.Errorf("lock targets: %w", err)
	}
	// Re-read prior corrections after locks so verification uses the exact
	// active state being corrected.
	state := &auditState{driver: db.DriverName(), workspace: opts.WorkspaceID, taskID: opts.TaskID,
		prior: map[string]bool{}}
	if err := loadPriorCorrections(ctx, tx, state); err != nil {
		return nil, fmt.Errorf("load prior: %w", err)
	}
	if err := verifyCorrectionTargetsTx(ctx, tx, opts.WorkspaceID, opts.TaskID, state, entries); err != nil {
		return nil, fmt.Errorf("verify targets: %w", err)
	}
	correctionID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("correction:"+report.Digest)).String()
	rawBeforeApply, rawErr := scopedTaskTotalsRaw(ctx, tx, opts.WorkspaceID, opts.TaskID)
	if rawErr != nil {
		return nil, fmt.Errorf("raw total: %w", rawErr)
	}
	officeBeforeApply, officeBeforeOK, officeBeforeErr := loadOfficeCostSum(ctx, tx, opts.WorkspaceID, opts.TaskID)
	if officeBeforeErr != nil {
		return nil, fmt.Errorf("office total: %w", officeBeforeErr)
	}
	officeBaselineMatched := officeBeforeOK && officeBeforeApply == effectiveLedgerCost(state, rawBeforeApply)
	if err := applyCorrectionEntriesTx(ctx, db, tx, opts, correctionID, entries, nil); err != nil {
		return nil, fmt.Errorf("apply correction entries: %w", err)
	}
	payload, _ := json.Marshal(entries)
	inversePayload, _ := json.Marshal(inverseEntries)
	now := time.Now().UTC()
	if opts.Now != nil {
		now = opts.Now().UTC()
	}
	previousDigest := latestCorrectionDigestTx(ctx, tx, opts.WorkspaceID, opts.TaskID, "")
	_, err = tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO task_usage_corrections (
			correction_id, digest, workspace_id, task_id, scope_key, reason,
			previous_digest, payload, inverse_payload, applied_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), correctionID, report.Digest, opts.WorkspaceID, opts.TaskID,
		opaqueRef("scope", opts.WorkspaceID+"|"+opts.TaskID),
		"operator_reviewed_evidence_correction", previousDigest, string(payload), string(inversePayload), now)
	if err != nil {
		return nil, fmt.Errorf("append correction receipt: %w", err)
	}
	if err := writeCorrectionStepStampsTx(ctx, tx, correctionID, entries); err != nil {
		return nil, fmt.Errorf("record correction step stamps: %w", err)
	}
	if err := verifyPostApplyReadbackTx(ctx, tx, opts, state, entries, officeBaselineMatched); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	report.ReceiptID = correctionID
	report.AppliedCount = len(entries)
	return report, nil
}

func settledExistingCorrection(opts Options, existing *correctionRecord, report *Report) (*Report, error) {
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

func firstBlockedComparison(comparisons []Comparison) string {
	for _, comparison := range comparisons {
		if comparison.Status != statusMatch {
			return comparison.Kind + " mismatch " + comparison.Ref
		}
	}
	return ""
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

//nolint:cyclop // Backup verification checks independent paths, SQLite format, integrity, and ledger presence.
func verifyBackup(opts Options) error {
	backupAbs, err := filepath.Abs(opts.BackupPath)
	if err != nil {
		return fmt.Errorf("backup not verified: %w", err)
	}
	evidenceAbs, _ := filepath.Abs(opts.EvidencePath)
	dbAbs, _ := filepath.Abs(opts.DBPath)
	if backupAbs == evidenceAbs || backupAbs == dbAbs {
		return errors.New("backup must be an independent copy, not the evidence manifest or live database")
	}
	info, err := os.Stat(backupAbs)
	if err != nil {
		return fmt.Errorf("backup not verified: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("backup must be a non-empty regular file copied before apply")
	}
	if evidenceInfo, statErr := os.Stat(evidenceAbs); statErr == nil && os.SameFile(info, evidenceInfo) {
		return errors.New("backup must not be the evidence manifest")
	}
	if dbInfo, statErr := os.Stat(dbAbs); statErr == nil && os.SameFile(info, dbInfo) {
		return errors.New("backup must not be the live database file")
	}
	if isPostgresDSN(opts.DBPath) {
		return nil
	}
	header := make([]byte, 16)
	file, err := os.Open(backupAbs)
	if err != nil {
		return fmt.Errorf("backup not verified: %w", err)
	}
	_, readErr := file.Read(header)
	_ = file.Close()
	if readErr != nil || string(header) != "SQLite format 3\x00" {
		return errors.New("backup must be a readable SQLite database snapshot")
	}
	backupDB, err := sqlx.Open("sqlite3", "file:"+backupAbs+"?mode=ro&_busy_timeout=5000")
	if err != nil {
		return fmt.Errorf("backup not verified: %w", err)
	}
	defer func() { _ = backupDB.Close() }()
	var check string
	if err := backupDB.QueryRowContext(context.Background(), `PRAGMA quick_check`).Scan(&check); err != nil || check != "ok" {
		return errors.New("backup failed SQLite integrity check")
	}
	hasTable, err := internaldb.TableExistsContext(context.Background(), backupDB, "task_usage_events")
	if err != nil || !hasTable {
		return errors.New("backup does not contain the task usage ledger")
	}
	return nil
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
	if erased, err := scopeErasing(ctx, tx, workspaceID); err != nil {
		return err
	} else if erased {
		return errors.New("scope erasure is in progress")
	}
	if taskID != "" {
		exists, err := taskExistsInWorkspace(ctx, tx, workspaceID, taskID)
		if err != nil {
			return err
		}
		if !exists {
			return errors.New("explicit task scope is inaccessible or erased")
		}
	}
	return nil
}

func lockScopeTx(ctx context.Context, tx *sqlx.Tx, driver, workspaceID, taskID string) error {
	if !dialect.IsPostgres(driver) {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, usagecorrection.AdmissionLockKey(workspaceID)); err != nil {
		return err
	}
	query := `SELECT id FROM tasks WHERE workspace_id = ? AND (? = '' OR id = ?) ORDER BY id ASC FOR UPDATE`
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), workspaceID, taskID, taskID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	sessionQuery := `SELECT ts.id FROM task_sessions ts JOIN tasks t ON t.id=ts.task_id
		WHERE t.workspace_id = ? AND (? = '' OR ts.task_id = ?) ORDER BY ts.id ASC FOR UPDATE OF ts`
	rows, err = tx.QueryxContext(ctx, tx.Rebind(sessionQuery), workspaceID, taskID, taskID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	return nil
}

func lockCorrectionTargetsTx(ctx context.Context, tx *sqlx.Tx, driver, workspaceID string, entries []usagecorrection.Entry) error {
	if !dialect.IsPostgres(driver) {
		return nil
	}
	for _, entry := range entries {
		var id string
		err := tx.QueryRowxContext(ctx, tx.Rebind(`SELECT e.usage_event_id FROM task_usage_events e
			JOIN tasks t ON t.id=e.task_id WHERE t.workspace_id=? AND e.usage_event_id=? FOR UPDATE OF e`),
			workspaceID, entry.TargetEventID).Scan(&id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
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

func latestCorrectionDigestTx(ctx context.Context, tx *sqlx.Tx, workspaceID, taskID, excludeID string) string {
	query := `SELECT digest FROM task_usage_corrections WHERE workspace_id = ? AND correction_id <> ?`
	args := []interface{}{workspaceID, excludeID}
	if taskID != "" {
		query += taskIDClause
		args = append(args, taskID)
	}
	query += ` ORDER BY applied_at DESC, correction_id DESC LIMIT 1`
	var digest string
	if err := tx.GetContext(ctx, &digest, tx.Rebind(query), args...); err != nil {
		return ""
	}
	return digest
}

//nolint:gocognit,cyclop,funlen,maintidx // Target verification checks ownership, attribution, erasure, and conflicts in one gate.
func verifyCorrectionTargetsTx(
	ctx context.Context, tx *sqlx.Tx, workspaceID, taskID string, state *auditState, entries []usagecorrection.Entry,
) error {
	seenTargets := map[string]bool{}
	addedTurns := map[string]bool{}
	for _, entry := range entries {
		if entry.TargetEventID == "" || entry.TaskID == "" || entry.SessionID == "" {
			return errors.New("correction entry is missing target ownership")
		}
		if taskID != "" && entry.TaskID != taskID {
			return errors.New("correction target escapes explicit task scope")
		}
		if seenTargets[entry.TargetEventID] {
			return errors.New("correction group contains duplicate targets")
		}
		seenTargets[entry.TargetEventID] = true
		exists, err := taskExistsInWorkspace(ctx, tx, workspaceID, entry.TaskID)
		if err != nil {
			return err
		}
		if !exists {
			return errors.New("target task inaccessible or erased")
		}
		if erased, err := scopeErasing(ctx, tx, workspaceID); err != nil {
			return err
		} else if erased {
			return errors.New("scope erasure is in progress")
		}
		owned, err := sessionOwnedByTask(ctx, tx, workspaceID, entry.TaskID, entry.SessionID)
		if err != nil {
			return err
		}
		if !owned {
			return errors.New("target session does not belong to the correction task and workspace")
		}
		if entry.OccurredAt.IsZero() {
			return errors.New("correction entry is missing its occurrence time")
		}
		switch entry.Kind {
		case entryKindAdjust:
			row, err := loadRowByEventID(ctx, tx, workspaceID, entry.TaskID, entry.TargetEventID)
			if err != nil {
				return err
			}
			if row == nil {
				return errors.New("adjust target is no longer accessible")
			}
			if row.SessionID != entry.SessionID || row.TurnID != entry.TurnID ||
				row.AgentProfileID != entry.AgentProfileID || row.AgentType != entry.AgentType ||
				row.Provider != entry.Provider || row.Model != entry.Model ||
				row.CostSource != entry.CostSource {
				return errors.New("adjust target attribution changed")
			}
			historical := entry.MeasurementSource == measurementSourceHistoricalBoundary
			if err := verifyAdjustmentBindingTx(ctx, tx, workspaceID, entry, row, historical); err != nil {
				return err
			}
			if !entry.OccurredAt.UTC().Equal(row.OccurredAt.UTC()) {
				return errors.New("adjust target occurrence changed")
			}
			current := effectiveValues(state, row)
			if current != entry.Before {
				return errors.New("adjust target effective values changed after review")
			}
		case entryKindMove:
			if entry.SourceTaskID == "" || entry.SourceSessionID == "" {
				return errors.New("move target is missing source ownership")
			}
			if entry.Before != entry.After {
				return errors.New("move target changes amounts without proof")
			}
			row, err := loadRowByEventID(ctx, tx, workspaceID, entry.SourceTaskID, entry.TargetEventID)
			if err != nil {
				return err
			}
			if row == nil || row.TaskID != entry.SourceTaskID || row.SessionID != entry.SourceSessionID {
				return errors.New("move source ownership changed")
			}
			if row.OccurredAt.UTC() != entry.OccurredAt.UTC() {
				return errors.New("move source occurrence changed")
			}
			if effectiveValues(state, row) != entry.Before {
				return errors.New("move source effective values changed after review")
			}
			destExists, err := taskExistsInWorkspace(ctx, tx, workspaceID, entry.TaskID)
			if err != nil {
				return err
			}
			if !destExists {
				return errors.New("move destination task inaccessible or erased")
			}
			destOwned, err := sessionOwnedByTask(ctx, tx, workspaceID, entry.TaskID, entry.SessionID)
			if err != nil {
				return err
			}
			if !destOwned {
				return errors.New("move destination session does not belong to task and workspace")
			}
			if taskID != "" && entry.SourceTaskID != taskID {
				return errors.New("move source escapes explicit task scope")
			}
			if erased, err := scopeErasing(ctx, tx, workspaceID); err != nil {
				return err
			} else if erased {
				return errors.New("scope erasure is in progress")
			}
			destProof := EvidenceItem{
				TaskID: entry.TaskID, SessionID: entry.SessionID, TurnID: entry.TurnID,
				AgentProfileID: entry.AgentProfileID, Model: entry.Model, NativeScope: entry.NativeScope,
				ProviderThreadID: entry.ProviderThreadID, ProviderTurnID: entry.ProviderTurnID,
				ProviderResponseID: entry.ProviderResponseID, UsageBindingID: entry.UsageBindingID,
			}
			if reason := validateDestinationTurnBinding(ctx, tx, workspaceID, destProof,
				entry.TaskID, entry.SessionID, entry.TurnID); reason != "" {
				return errors.New("move destination lacks verified usage binding: " + reason)
			}
		case entryKindAdd:
			if entry.After == (Values{}) {
				return errors.New("added contribution is empty")
			}
			if entry.Provider == "" || entry.Model == "" || entry.AgentType == "" ||
				entry.CostSource == "" || entry.MeasurementSource == "" || entry.UsageCompleteness == "" {
				return errors.New("added contribution lacks provider proof")
			}
			historical := entry.MeasurementSource == measurementSourceHistoricalBoundary
			turnKey := entry.AdditionTurnKey()
			if addedTurns[turnKey] {
				return errors.New("correction group contains overlapping additions for a turn")
			}
			addedTurns[turnKey] = true
			for _, prior := range state.entries {
				if prior.Kind == entryKindAdd && prior.AdditionTurnKey() == turnKey {
					return errors.New("added contribution overlaps an earlier repair for the same turn")
				}
			}
			if err := verifyAddedBindingTx(ctx, tx, workspaceID, entry, historical); err != nil {
				return err
			}
			exists, err := loadAnyRowByEventID(ctx, tx, entry.TargetEventID)
			if err != nil {
				return err
			}
			if exists {
				return errors.New("added contribution target already exists")
			}
			if err := verifyAddedContributionOverlapTx(ctx, tx, workspaceID, entry, historical); err != nil {
				return err
			}
		default:
			return errors.New("unsupported correction kind")
		}
	}
	return nil
}

func verifyAdjustmentBindingTx(ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry, row *rawUsageRow, historical bool) error {
	if historical {
		return verifyHistoricalAdjustmentTx(ctx, tx, workspaceID, entry, row)
	}
	if (entry.ProviderThreadID != "" && entry.ProviderThreadID != row.ProviderThreadID) ||
		(entry.ProviderTurnID != "" && entry.ProviderTurnID != row.ProviderTurnID) ||
		(entry.ProviderResponseID != "" && entry.ProviderResponseID != row.ProviderResponseID) ||
		(entry.NativeScope != "" && entry.NativeScope != row.NativeScope) ||
		(entry.MeasurementSource != "" && entry.MeasurementSource != row.MeasurementSource) ||
		(entry.UsageCompleteness != "" && entry.UsageCompleteness != row.UsageCompleteness) {
		return errors.New("adjust target provider attribution changed")
	}
	return nil
}

func verifyHistoricalAdjustmentTx(ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry, row *rawUsageRow) error {
	if entry.ProviderThreadID != "" || entry.ProviderTurnID != "" ||
		entry.ProviderResponseID != "" || entry.NativeScope != "" {
		return errors.New("historical boundary proof invents native attribution")
	}
	if row.ProviderResponseID != "" || entry.UsageBindingID == "" ||
		entry.UsageBindingID != row.UsageBindingID {
		return errors.New("legacy usage binding changed after review")
	}
	ok, err := legacyUsageBindingMatches(ctx, tx, workspaceID,
		row.TaskID, row.SessionID, row.TurnID, entry.UsageBindingID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("legacy usage binding is no longer verified")
	}
	return nil
}

func verifyAddedBindingTx(ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry, historical bool) error {
	if historical {
		return verifyHistoricalAdditionTx(ctx, tx, workspaceID, entry)
	}
	if entry.ProviderThreadID == "" || entry.ProviderTurnID == "" ||
		(entry.MeasurementSource == measurementSourceResponse && entry.ProviderResponseID == "") ||
		(entry.MeasurementSource == measurementSourceFallback && entry.ProviderResponseID != "") {
		return errors.New("added contribution lacks provider proof")
	}
	if entry.MeasurementSource != measurementSourceResponse && entry.MeasurementSource != measurementSourceFallback {
		return errors.New("added contribution has unsupported measurement source")
	}
	bindingOK, err := correctionBindingExists(ctx, tx, entry)
	if err != nil {
		return err
	}
	if !bindingOK {
		return errors.New("added contribution lacks verified provider turn binding")
	}
	return nil
}

func verifyHistoricalAdditionTx(ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry) error {
	if entry.ProviderThreadID != "" || entry.ProviderTurnID != "" ||
		entry.ProviderResponseID != "" || entry.NativeScope != "" {
		return errors.New("historical boundary add invents native attribution")
	}
	if entry.UsageBindingID == "" {
		return errors.New("historical boundary add lacks usage binding")
	}
	ok, err := legacyUsageBindingMatches(ctx, tx, workspaceID,
		entry.TaskID, entry.SessionID, entry.TurnID, entry.UsageBindingID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("historical boundary add usage binding is unverified")
	}
	return nil
}

func verifyAddedContributionOverlapTx(ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry, historical bool) error {
	if historical {
		return verifyHistoricalAdditionOverlapTx(ctx, tx, entry)
	}
	rows, err := loadRowsByProviderIdentity(ctx, tx, workspaceID, "",
		entry.ProviderThreadID, entry.ProviderTurnID, entry.ProviderResponseID)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		return errors.New("added contribution duplicates an existing provider identity")
	}
	overlaps, err := loadRowsByProviderTurn(ctx, tx, workspaceID, "", entry.ProviderThreadID, entry.ProviderTurnID)
	if err != nil {
		return err
	}
	if len(overlaps) > 0 {
		return errors.New("added contribution overlaps an existing native turn")
	}
	return nil
}

func verifyHistoricalAdditionOverlapTx(ctx context.Context, tx *sqlx.Tx, entry usagecorrection.Entry) error {
	var overlapping int
	if err := tx.GetContext(ctx, &overlapping, tx.Rebind(`
		SELECT COUNT(*) FROM task_usage_events
		 WHERE task_id = ? AND COALESCE(session_id, '') = ? AND COALESCE(turn_id, '') = ?`),
		entry.TaskID, entry.SessionID, entry.TurnID); err != nil {
		if isMissingRelation(err) {
			return errors.New("task usage ledger unavailable")
		}
		return err
	}
	if overlapping > 0 {
		return errors.New("historical boundary add overlaps an existing turn contribution")
	}
	return nil
}

func applyCorrectionEntriesTx(
	ctx context.Context, db *sqlx.DB, tx *sqlx.Tx, opts Options, receiptID string, entries, forward []usagecorrection.Entry,
) error {
	for index, entry := range entries {
		if entry.Kind == entryKindMove {
			if err := applyMoveCorrectionTx(ctx, tx, opts.WorkspaceID, entry); err != nil {
				return err
			}
		} else {
			delta := entry.Delta()
			if err := adjustSessionRollupTx(ctx, tx, opts.WorkspaceID, entry, delta); err != nil {
				return fmt.Errorf("adjust session rollup: %w", err)
			}
			if err := appendOfficeCorrectionEventTx(ctx, tx, receiptID, index, entry, delta); err != nil {
				return fmt.Errorf("append office correction: %w", err)
			}
		}
		remove := len(forward) > 0 && forward[index].Kind == entryKindAdd
		if err := applyRetainedProjectionCorrectionTx(ctx, db, tx, opts, entry, remove); err != nil {
			return fmt.Errorf("apply retained projection: %w", err)
		}
	}
	return nil
}

func applyMoveCorrectionTx(
	ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry,
) error {
	// Move the rollup amount from source session to destination session.
	reverse := entry
	reverse.SessionID = entry.SourceSessionID
	reverse.TaskID = entry.SourceTaskID
	negated := usagecorrection.Values{
		TokensIn: -entry.Before.TokensIn, TokensCachedRead: -entry.Before.TokensCachedRead,
		TokensCachedWrite: -entry.Before.TokensCachedWrite, TokensOut: -entry.Before.TokensOut,
		TokensTotal: -entry.Before.TokensTotal, CostSubcents: -entry.Before.CostSubcents,
	}
	if entry.SourceSessionID != "" {
		if err := adjustSessionRollupTx(ctx, tx, workspaceID, reverse, negated); err != nil {
			return err
		}
	}
	if entry.SessionID != "" {
		if err := adjustSessionRollupTx(ctx, tx, workspaceID, entry, entry.After); err != nil {
			return err
		}
	}
	return moveOfficeCorrectionEventTx(ctx, tx, workspaceID, entry)
}

type pendingMovedObligation struct {
	ObligationID string
	Payload      string
	TaskID       string
	SessionID    string
	TurnID       string
}

func moveOfficeCorrectionEventTx(ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry) error {
	if err := officeCostEventsPresent(ctx, tx); err != nil {
		if errors.Is(err, errOfficeAbsent) {
			return nil
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE office_cost_events
		   SET task_id = ?, session_id = ?, turn_id = ?, agent_profile_id = ?, model = ?, provider = ?
		 WHERE usage_event_id = ? AND task_id = ?
		   AND EXISTS (SELECT 1 FROM tasks t WHERE t.id = ? AND t.workspace_id = ?)`),
		entry.TaskID, entry.SessionID, nullableString(entry.TurnID),
		entry.AgentProfileID, entry.Model, entry.Provider,
		entry.TargetEventID, entry.SourceTaskID,
		entry.TaskID, workspaceID); err != nil && !isMissingRelation(err) {
		return fmt.Errorf("move office cost event: %w", err)
	}
	// Pending obligations must project to the repaired owner as well. Update
	// the row and its typed payload atomically; a conflicting or unreadable
	// payload fences the whole correction transaction rather than delivering
	// stale ownership later.
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`
		SELECT obligation_id, payload, task_id, session_id, turn_id
		  FROM task_usage_office_obligations
		 WHERE usage_event_id = ? AND task_id = ? AND status = 'pending'`),
		entry.TargetEventID, entry.SourceTaskID)
	if err != nil {
		if isMissingRelation(err) {
			return nil
		}
		return fmt.Errorf("read office obligations for move: %w", err)
	}
	var obligations []pendingMovedObligation
	for rows.Next() {
		var item pendingMovedObligation
		if scanErr := rows.Scan(&item.ObligationID, &item.Payload, &item.TaskID, &item.SessionID, &item.TurnID); scanErr != nil {
			_ = rows.Close()
			return fmt.Errorf("scan office obligation for move: %w", scanErr)
		}
		obligations = append(obligations, item)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate office obligations for move: %w", rowsErr)
	}
	_ = rows.Close()
	var destWorkspace string
	if err := tx.GetContext(ctx, &destWorkspace, tx.Rebind(`SELECT workspace_id FROM tasks WHERE id = ?`), entry.TaskID); err != nil {
		if isMissingRelation(err) {
			return nil
		}
		return fmt.Errorf("resolve move destination workspace: %w", err)
	}
	for _, item := range obligations {
		if err := updateMovedOfficeObligationTx(ctx, tx, destWorkspace, entry, item); err != nil {
			return err
		}
	}
	return nil
}

func updateMovedOfficeObligationTx(ctx context.Context, tx *sqlx.Tx, destWorkspace string, entry usagecorrection.Entry, item pendingMovedObligation) error {
	encoded, err := movedOfficePayload(entry, item)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE task_usage_office_obligations
		   SET task_id = ?, session_id = ?, turn_id = ?,
		       workspace_id = COALESCE(NULLIF(?, ''), workspace_id), payload = ?
		 WHERE obligation_id = ? AND status = 'pending'`),
		entry.TaskID, entry.SessionID, entry.TurnID, destWorkspace, string(encoded), item.ObligationID); err != nil {
		if isMissingRelation(err) {
			return nil
		}
		return fmt.Errorf("move office obligation: %w", err)
	}
	return nil
}

func movedOfficePayload(entry usagecorrection.Entry, item pendingMovedObligation) ([]byte, error) {
	payload := map[string]any{}
	if err := json.Unmarshal([]byte(item.Payload), &payload); err != nil || payload == nil {
		return nil, fmt.Errorf("fence office obligation %s: invalid payload", opaqueRef("obligation", item.ObligationID))
	}
	if raw, _ := payload["usage_event_id"].(string); raw != "" && raw != entry.TargetEventID {
		return nil, fmt.Errorf("fence office obligation %s: usage event mismatch", opaqueRef("obligation", item.ObligationID))
	}
	if raw, _ := payload["task_id"].(string); raw != "" && raw != entry.SourceTaskID {
		return nil, fmt.Errorf("fence office obligation %s: source task mismatch", opaqueRef("obligation", item.ObligationID))
	}
	if raw, _ := payload["session_id"].(string); raw != "" && raw != entry.SourceSessionID {
		return nil, fmt.Errorf("fence office obligation %s: source session mismatch", opaqueRef("obligation", item.ObligationID))
	}
	payload["task_id"] = entry.TaskID
	payload["session_id"] = entry.SessionID
	payload["turn_id"] = entry.TurnID
	if entry.AgentProfileID != "" {
		payload["agent_profile_id"] = entry.AgentProfileID
	}
	if entry.Model != "" {
		payload["model"] = entry.Model
	}
	if entry.Provider != "" {
		payload["provider"] = entry.Provider
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode moved office obligation: %w", err)
	}
	return encoded, nil
}

func correctionBindingExists(ctx context.Context, tx *sqlx.Tx, entry usagecorrection.Entry) (bool, error) {
	var count int
	err := tx.GetContext(ctx, &count, tx.Rebind(`
		SELECT COUNT(*) FROM task_usage_turn_bindings
		 WHERE task_id = ? AND session_id = ? AND turn_id = ?
		   AND provider_thread_id = ? AND provider_turn_id = ?`),
		entry.TaskID, entry.SessionID, entry.TurnID, entry.ProviderThreadID, entry.ProviderTurnID)
	if err != nil {
		if isMissingRelation(err) {
			return false, nil
		}
		return false, err
	}
	return count > 0, nil
}

func adjustSessionRollupTx(ctx context.Context, tx *sqlx.Tx, workspaceID string, entry usagecorrection.Entry, delta usagecorrection.Values) error {
	res, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE task_sessions
		   SET tokens_in = tokens_in + ?,
		       tokens_cached_in = tokens_cached_in + ?,
		       tokens_out = tokens_out + ?,
		       cost_subcents = cost_subcents + ?
		 WHERE id = ? AND task_id = ?
		   AND EXISTS (SELECT 1 FROM tasks t WHERE t.id = task_sessions.task_id AND t.workspace_id = ?)
	`), delta.TokensIn, delta.TokensCachedRead+delta.TokensCachedWrite,
		delta.TokensOut, delta.CostSubcents, entry.SessionID, entry.TaskID, workspaceID)
	if err != nil {
		if isMissingRelation(err) {
			return errors.New("session rollup store unavailable")
		}
		return fmt.Errorf("adjust session rollup: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected != 1 {
		return fmt.Errorf("session rollup target missing, moved, or erased")
	}
	return nil
}

//nolint:cyclop // Office applicability checks the event and pending obligation before appending.
func appendOfficeCorrectionEventTx(
	ctx context.Context, tx *sqlx.Tx, receiptID string, index int, entry usagecorrection.Entry, delta usagecorrection.Values,
) error {
	if delta == (usagecorrection.Values{}) {
		return nil
	}
	if err := officeCostEventsPresent(ctx, tx); err != nil {
		if errors.Is(err, errOfficeAbsent) {
			return nil
		}
		return err
	}
	//nolint:nestif // Adjustment applicability checks the Office event then its pending obligation.
	if entry.Kind == entryKindAdjust {
		var targetCount int
		if err := tx.GetContext(ctx, &targetCount, tx.Rebind(`SELECT COUNT(*) FROM office_cost_events
			WHERE usage_event_id = ? AND task_id = ?`), entry.TargetEventID, entry.TaskID); err != nil {
			if isMissingRelation(err) {
				return nil
			}
			return err
		}
		if targetCount == 0 {
			pendingQuery := `SELECT COUNT(*) FROM task_usage_office_obligations
				WHERE usage_event_id = ? AND task_id = ? AND status = 'pending'`
			if err := tx.GetContext(ctx, &targetCount, tx.Rebind(pendingQuery), entry.TargetEventID, entry.TaskID); err != nil {
				if isMissingRelation(err) {
					return nil
				}
				return err
			}
		}
		if targetCount == 0 {
			return nil
		}
	}
	eventID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("office-adjust:"+receiptID+":"+fmt.Sprint(index))).String()
	adjustmentKey := fmt.Sprintf("correction:%s:%d", receiptID, index)
	if entry.Kind == entryKindAdd {
		adjustmentKey = entry.TargetEventID
	}
	occurredAt := entry.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	var cachedRead, cachedWrite interface{}
	if delta.TokensCachedRead != 0 || delta.TokensCachedWrite != 0 || entry.Kind == entryKindAdd {
		cachedRead = delta.TokensCachedRead
		cachedWrite = delta.TokensCachedWrite
	} else {
		zero := int64(0)
		cachedRead, cachedWrite = zero, zero
	}
	params := correctionOfficeEventParams{
		eventID: eventID, sessionID: entry.SessionID, taskID: entry.TaskID,
		agentProfileID: entry.AgentProfileID, model: entry.Model, provider: entry.Provider,
		tokensIn: delta.TokensIn, cachedIn: delta.TokensCachedRead + delta.TokensCachedWrite,
		cachedRead: cachedRead, cachedWrite: cachedWrite, tokensOut: delta.TokensOut,
		costSubcents: delta.CostSubcents, turnID: nullableString(entry.TurnID),
		adjustmentKey: adjustmentKey, costSource: nullableString(entry.CostSource),
		occurredAt: occurredAt, createdAt: time.Now().UTC(),
	}
	if err := insertOfficeCorrectionEventTx(ctx, tx, params); err != nil {
		if isMissingRelation(err) {
			return nil
		}
		return fmt.Errorf("append office correction event: %w", err)
	}
	return nil
}

func officeCostEventsPresent(ctx context.Context, tx *sqlx.Tx) error {
	exists, err := relationExists(ctx, tx, "office_cost_events")
	if err != nil {
		return err
	}
	if !exists {
		return errOfficeAbsent
	}
	return nil
}

var errOfficeAbsent = errors.New("office store absent")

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
	} else if !strings.Contains(strings.ToLower(err.Error()), "unique") &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
		return err
	}
	var exists int
	if err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT COUNT(*) FROM office_cost_events WHERE usage_event_id = ?`), p.adjustmentKey); err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(query), args...)
	return err
}

type correctionOfficeEventParams struct {
	eventID, sessionID, taskID, agentProfileID, model, provider string
	tokensIn, cachedIn, costSubcents                            int64
	cachedRead, cachedWrite, tokensOut                          interface{}
	turnID, adjustmentKey, costSource                           interface{}
	occurredAt, createdAt                                       time.Time
}

func nullableString(v string) interface{} {
	if v == "" {
		return nil
	}
	return v
}

//nolint:cyclop,gocognit // Readback verifies affected session, Office, and budget projections together.
func verifyPostApplyReadbackTx(
	ctx context.Context, tx *sqlx.Tx, opts Options, state *auditState, entries []usagecorrection.Entry,
	officeBaselineMatched bool,
) error {
	// Load the freshly inserted active entries so effective totals include the
	// correction being committed.
	updated := &auditState{driver: state.driver, workspace: opts.WorkspaceID, taskID: opts.TaskID,
		prior: map[string]bool{}}
	if err := loadPriorCorrections(ctx, tx, updated); err != nil {
		return err
	}
	sessions := map[string]string{}
	for _, entry := range entries {
		sessions[entry.SessionID] = entry.TaskID
		if entry.Kind == entryKindMove {
			sessions[entry.SourceSessionID] = entry.SourceTaskID
		}
	}
	for sessionID, taskID := range sessions {
		if sessionID == "" {
			continue
		}
		effective, err := effectiveSessionTotals(ctx, tx, updated, sessionID)
		if err != nil {
			return err
		}
		var observed Values
		err = tx.QueryRowxContext(ctx, tx.Rebind(`SELECT tokens_in, tokens_cached_in, tokens_out, cost_subcents
			FROM task_sessions WHERE id = ? AND task_id = ?`), sessionID, taskID).
			Scan(&observed.TokensIn, &observed.TokensCachedRead, &observed.TokensOut, &observed.CostSubcents)
		if err != nil {
			return fmt.Errorf("readback session rollup: %w", err)
		}
		if observed.TokensIn != effective.TokensIn ||
			observed.TokensCachedRead != effective.TokensCachedRead+effective.TokensCachedWrite ||
			observed.TokensOut != effective.TokensOut || observed.CostSubcents != effective.CostSubcents {
			return errors.New("session rollup readback does not match effective ledger")
		}
	}
	//nolint:nestif // Readback checks the Office baseline only when it matched before the correction.
	if err := officeCostEventsPresent(ctx, tx); err == nil {
		if officeBaselineMatched {
			office, ok, err := loadOfficeCostSum(ctx, tx, opts.WorkspaceID, opts.TaskID)
			if err != nil {
				return err
			}
			if ok {
				raw, err := scopedTaskTotalsRaw(ctx, tx, opts.WorkspaceID, opts.TaskID)
				if err != nil {
					return err
				}
				expected := effectiveLedgerCost(updated, raw)
				if office != expected {
					return fmt.Errorf("office/budget readback mismatch: observed %d expected %d", office, expected)
				}
			}
		}
	} else if !errors.Is(err, errOfficeAbsent) {
		return err
	}
	return nil
}

// RunUndo dry-runs or applies the reviewed inverse of one correction receipt.
//
//nolint:cyclop,gocognit,funlen // Undo validates scope, digest, backup, and current-version fences in one sequence.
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
	}
	verifyOpts := opts
	if verifyOpts.EvidencePath == "" {
		verifyOpts.EvidencePath = opts.BackupPath
	}
	if !opts.DryRun {
		if err := verifyUndoBackup(opts); err != nil {
			return nil, err
		}
	}
	db, tx, closeFn, err := openScoped(ctx, opts.DBPath, opts.DryRun)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	report := newReport(opts, "undo_dry_run", opts.DryRun)
	report.ReceiptID = opts.ReceiptID
	if !opts.DryRun {
		report.Action = "undo_apply"
		report.BackupVerified = true
	}
	if !opts.DryRun {
		if err := verifyApplyScope(ctx, tx, opts.WorkspaceID, opts.TaskID); err != nil {
			return nil, err
		}
		if err := lockScopeTx(ctx, tx, db.DriverName(), opts.WorkspaceID, opts.TaskID); err != nil {
			return nil, err
		}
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
	var forwardEntries, inverseEntries []usagecorrection.Entry
	if err := json.Unmarshal([]byte(record.Payload), &forwardEntries); err != nil {
		return nil, fmt.Errorf("decode correction receipt: %w", err)
	}
	if err := json.Unmarshal([]byte(record.InversePayload), &inverseEntries); err != nil {
		return nil, fmt.Errorf("decode inverse receipt: %w", err)
	}
	if len(inverseEntries) != len(forwardEntries) {
		return nil, errors.New("correction receipt payloads are inconsistent")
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
	if err := lockCorrectionTargetsTx(ctx, tx, db.DriverName(), opts.WorkspaceID, inverseEntries); err != nil {
		return nil, err
	}
	if err := verifyUndoCurrentValuesTx(ctx, tx, opts, record, forwardEntries, inverseEntries); err != nil {
		return report, err
	}
	undoState := &auditState{workspace: opts.WorkspaceID, taskID: opts.TaskID,
		prior: map[string]bool{}}
	if err := loadPriorCorrections(ctx, tx, undoState); err != nil {
		return nil, err
	}
	rawBeforeUndo, rawErr := scopedTaskTotalsRaw(ctx, tx, opts.WorkspaceID, opts.TaskID)
	if rawErr != nil {
		return nil, rawErr
	}
	officeBeforeUndo, officeBeforeOK, officeBeforeErr := loadOfficeCostSum(ctx, tx, opts.WorkspaceID, opts.TaskID)
	if officeBeforeErr != nil {
		return nil, officeBeforeErr
	}
	officeUndoBaselineMatched := officeBeforeOK && officeBeforeUndo == effectiveLedgerCost(undoState, rawBeforeUndo)
	if err := applyCorrectionEntriesTx(ctx, db, tx, opts, record.CorrectionID+"-undo", inverseEntries, forwardEntries); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE task_usage_corrections SET undone_at = ? WHERE correction_id = ? AND undone_at IS NULL`),
		time.Now().UTC(), record.CorrectionID)
	if err != nil {
		return nil, err
	}
	if err := verifyUndoReadbackTx(ctx, tx, opts, forwardEntries, inverseEntries, officeUndoBaselineMatched); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	report.AppliedCount = len(inverseEntries)
	return report, nil
}

func verifyUndoBackup(opts Options) error {
	verifyOpts := opts
	if verifyOpts.EvidencePath == "" {
		verifyOpts.EvidencePath = filepath.Join(filepath.Dir(opts.BackupPath), ".no-evidence")
	}
	return verifyBackup(verifyOpts)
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

//nolint:gocognit,cyclop // Undo checks active receipts, ownership, and effective values together.
func verifyUndoCurrentValuesTx(
	ctx context.Context, tx *sqlx.Tx, opts Options, record *correctionRecord,
	forwardEntries, inverseEntries []usagecorrection.Entry,
) error {
	// Verify scope and ownership of every target again.
	state := &auditState{workspace: opts.WorkspaceID, taskID: opts.TaskID}
	if err := loadPriorCorrections(ctx, tx, state); err != nil {
		return err
	}
	byTarget := map[string][]usagecorrection.Entry{}
	for _, entry := range state.entries {
		byTarget[entry.TargetEventID] = append(byTarget[entry.TargetEventID], entry)
	}
	forwardByTarget := map[string]usagecorrection.Entry{}
	for _, entry := range forwardEntries {
		forwardByTarget[entry.TargetEventID] = entry
	}
	for _, inverse := range inverseEntries {
		forward, ok := forwardByTarget[inverse.TargetEventID]
		if !ok {
			return errors.New("correction receipt target mismatch")
		}
		// No later active correction may touch the same target.
		active := byTarget[inverse.TargetEventID]
		if len(active) == 0 {
			return errors.New("correction target is no longer active")
		}
		latest := active[len(active)-1]
		if latest.EvidenceRef != forward.EvidenceRef || latest.Kind != forward.Kind ||
			latest.After != forward.After || latest.Before != forward.Before {
			return errors.New("correction target changed after review; reverse against current evidence")
		}
		exists, err := taskExistsInWorkspace(ctx, tx, opts.WorkspaceID, inverse.TaskID)
		if err != nil {
			return err
		}
		if !exists {
			return errors.New("undo target task is erased")
		}
		owned, err := sessionOwnedByTask(ctx, tx, opts.WorkspaceID, inverse.TaskID, inverse.SessionID)
		if err != nil {
			return err
		}
		if !owned {
			return errors.New("undo target session was moved or erased")
		}
		if erased, err := scopeErasing(ctx, tx, opts.WorkspaceID); err != nil {
			return err
		} else if erased {
			return errors.New("scope erasure in progress")
		}
		row, err := loadRowByEventID(ctx, tx, opts.WorkspaceID, inverse.TaskID, inverse.TargetEventID)
		if err != nil {
			return err
		}
		var current Values
		if row != nil {
			if row.SessionID != inverse.SessionID || row.TaskID != inverse.TaskID {
				return errors.New("undo target ownership changed")
			}
			current = rawValues(row)
		}
		for _, entry := range active {
			//nolint:staticcheck // Two additive branches stay clearer than an exhaustive kind switch.
			if entry.Kind == entryKindAdd {
				current = addValues(current, entry.After)
			} else if entry.Kind == entryKindAdjust {
				current = addValues(current, entry.Delta())
			}
		}
		if current != inverse.Before {
			return errors.New("correction target effective values changed; reverse against current evidence")
		}
	}
	_ = record
	return nil
}

//nolint:cyclop,gocognit // Undo readback checks affected session, Office, and budget totals together.
func verifyUndoReadbackTx(
	ctx context.Context, tx *sqlx.Tx, opts Options, forwardEntries, inverseEntries []usagecorrection.Entry,
	officeBaselineMatched bool,
) error {
	state := &auditState{workspace: opts.WorkspaceID, taskID: opts.TaskID,
		prior: map[string]bool{}}
	if err := loadPriorCorrections(ctx, tx, state); err != nil {
		return err
	}
	sessions := map[string]string{}
	for _, entry := range forwardEntries {
		sessions[entry.SessionID] = entry.TaskID
		if entry.Kind == entryKindMove {
			sessions[entry.SourceSessionID] = entry.SourceTaskID
		}
	}
	for sessionID, taskID := range sessions {
		if sessionID == "" {
			continue
		}
		effective, err := effectiveSessionTotals(ctx, tx, state, sessionID)
		if err != nil {
			return err
		}
		var observed Values
		if err := tx.QueryRowxContext(ctx, tx.Rebind(`SELECT tokens_in, tokens_cached_in, tokens_out, cost_subcents
			FROM task_sessions WHERE id = ? AND task_id = ?`), sessionID, taskID).
			Scan(&observed.TokensIn, &observed.TokensCachedRead, &observed.TokensOut, &observed.CostSubcents); err != nil {
			return err
		}
		if observed.TokensIn != effective.TokensIn ||
			observed.TokensCachedRead != effective.TokensCachedRead+effective.TokensCachedWrite ||
			observed.TokensOut != effective.TokensOut || observed.CostSubcents != effective.CostSubcents {
			return errors.New("undo session rollup readback does not match effective ledger")
		}
	}
	//nolint:nestif // Readback checks the Office baseline only when it matched before the correction.
	if err := officeCostEventsPresent(ctx, tx); err == nil {
		if officeBaselineMatched {
			office, ok, err := loadOfficeCostSum(ctx, tx, opts.WorkspaceID, opts.TaskID)
			if err != nil {
				return err
			}
			if ok {
				raw, err := scopedTaskTotalsRaw(ctx, tx, opts.WorkspaceID, opts.TaskID)
				if err != nil {
					return err
				}
				expected := effectiveLedgerCost(state, raw)
				if office != expected {
					return fmt.Errorf("undo office/budget readback mismatch: observed %d expected %d", office, expected)
				}
			}
		}
	} else if !errors.Is(err, errOfficeAbsent) {
		return err
	}
	_ = inverseEntries
	return nil
}
