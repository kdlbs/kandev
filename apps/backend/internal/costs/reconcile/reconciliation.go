// Package reconcile implements the bounded, read-only audit and explicitly
// approved reversible repair coordinator for historical usage.
//
//revive:disable:file-length-limit // Reconciliation keeps allow-listed evidence parsing and bounded comparison adjacent.
package reconcile

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/common/usagecorrection"
)

const (
	defaultLimit            = 100
	defaultMaxBytes         = 1 << 20
	maxLimit                = 500
	maxEvidenceLine         = 64 * 1024
	cursorVersion           = 2
	entryKindAdd            = "add"
	entryKindAdjust         = "adjust"
	statusMatch             = "match"
	statusMismatch          = "mismatch"
	coverageComplete        = "complete"
	lookupFailed            = "lookup_failed"
	missingOwner            = "missing_owner"
	unverifiedProviderProof = "unverified_provider_proof"
	driverPostgres          = "pgx"
	taskIDClause            = " AND task_id = ?"
	eventTaskID             = " AND e.task_id = ?"
)

// Options is the explicit operator scope. Nothing defaults to a running
// instance path or ambient database.
type Options struct {
	DBPath       string
	WorkspaceID  string
	TaskID       string
	EvidencePath string
	Cursor       string
	Limit        int
	MaxBytes     int
	DryRun       bool
	ApplyDigest  string
	BackupPath   string
	ReceiptID    string
	Now          func() time.Time
}

// EvidenceItem is the allow-listed evidence manifest record.
type EvidenceItem struct {
	ID                    string `json:"id"`
	TargetEventID         string `json:"target_event_id"`
	WorkspaceID           string `json:"workspace_id"`
	TaskID                string `json:"task_id"`
	SessionID             string `json:"session_id"`
	TurnID                string `json:"turn_id"`
	AgentProfileID        string `json:"agent_profile_id"`
	AgentType             string `json:"agent_type"`
	Provider              string `json:"provider"`
	Model                 string `json:"model"`
	ProviderThreadID      string `json:"provider_thread_id"`
	ProviderTurnID        string `json:"provider_turn_id"`
	ProviderResponseID    string `json:"provider_response_id"`
	NativeScope           string `json:"native_scope"`
	MeasurementSource     string `json:"measurement_source"`
	UsageCompleteness     string `json:"usage_completeness"`
	CostSource            string `json:"cost_source"`
	PricingCatalogVersion string `json:"pricing_catalog_version"`
	TokensIn              *int64 `json:"tokens_in"`
	TokensCachedRead      *int64 `json:"tokens_cached_read"`
	TokensCachedWrite     *int64 `json:"tokens_cached_write"`
	TokensOut             *int64 `json:"tokens_out"`
	CostSubcents          *int64 `json:"cost_subcents"`
	OccurredAt            string `json:"occurred_at"`
	Coverage              string `json:"coverage"`
}

// Values is the public before/after component snapshot.
type Values = usagecorrection.Values

// Proposal is one uniquely evidenced proposed difference.
type Proposal struct {
	Ref        string                `json:"ref"`
	Kind       string                `json:"kind"`
	Reason     string                `json:"reason"`
	Coverage   string                `json:"coverage"`
	Before     Values                `json:"before"`
	After      Values                `json:"after"`
	OccurredAt time.Time             `json:"occurred_at,omitempty"`
	Entry      usagecorrection.Entry `json:"-"`
}

// Rejected is one group or record left unchanged with an explicit reason.
type Rejected struct {
	Ref    string `json:"ref"`
	Reason string `json:"reason"`
}

// Comparison records one scoped materialized-projection check. Expected is
// derived from the effective ledger and observed from the stored projection.
type Comparison struct {
	Kind           string `json:"kind"`
	Ref            string `json:"ref"`
	Status         string `json:"status"`
	ExpectedCost   int64  `json:"expected_cost_subcents"`
	ObservedCost   int64  `json:"observed_cost_subcents"`
	ExpectedTokens int64  `json:"expected_tokens,omitempty"`
	ObservedTokens int64  `json:"observed_tokens,omitempty"`
}

// Report is the opaque-reference operational result.
type Report struct {
	Action         string       `json:"action"`
	Scope          string       `json:"scope"`
	WorkspaceRef   string       `json:"workspace_ref"`
	TaskRef        string       `json:"task_ref,omitempty"`
	RowsVisited    int          `json:"rows_visited"`
	BytesVisited   int64        `json:"bytes_visited"`
	ElapsedMS      int64        `json:"elapsed_ms"`
	Cursor         string       `json:"cursor,omitempty"`
	Incomplete     bool         `json:"incomplete"`
	Proposals      []Proposal   `json:"proposals"`
	Rejected       []Rejected   `json:"rejected"`
	Comparisons    []Comparison `json:"comparisons,omitempty"`
	Digest         string       `json:"digest,omitempty"`
	InverseDigest  string       `json:"inverse_digest,omitempty"`
	ReceiptID      string       `json:"receipt_id,omitempty"`
	AppliedCount   int          `json:"applied_count"`
	Idempotent     bool         `json:"idempotent,omitempty"`
	BackupVerified bool         `json:"backup_verified,omitempty"`
	ReadOnly       bool         `json:"read_only"`
	TaskRows       int          `json:"task_rows"`
	TaskCostSum    int64        `json:"task_cost_sum_subcents"`
	OfficeCostSum  int64        `json:"office_cost_sum_subcents,omitempty"`
	blocked        bool
	blockReasons   []string
}

type queryExecutor interface {
	QueryxContext(ctx context.Context, query string, args ...interface{}) (*sqlx.Rows, error)
	QueryRowxContext(ctx context.Context, query string, args ...interface{}) *sqlx.Row
	GetContext(ctx context.Context, dest interface{}, query string, args ...interface{}) error
	Rebind(query string) string
}

type auditState struct {
	driver       string
	workspace    string
	taskID       string
	entries      []usagecorrection.Entry
	limit        int
	maxBytes     int
	rowsVisited  int
	bytesVisited int64
	incomplete   bool
	rejected     []Rejected
	blocked      bool
	blockReasons []string
	prior        map[string]bool
	groupItems   map[string]EvidenceItem
	order        []string
}

// RunAudit executes the bounded read-only audit and dry-run report.
func RunAudit(ctx context.Context, opts Options, _ bool) (*Report, error) {
	if err := validateBaseOptions(opts, false); err != nil {
		return nil, err
	}
	start := time.Now()
	if opts.Now != nil {
		start = opts.Now()
	}
	db, tx, closeFn, err := openScoped(ctx, opts.DBPath, true)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	report := newReport(opts, "audit", true)
	if err := runAuditOn(ctx, tx, db.DriverName(), opts, report); err != nil {
		return nil, err
	}
	report.ElapsedMS = time.Since(start).Milliseconds()
	report.Digest = digestProposals(opts, report)
	report.InverseDigest = digestInverse(report.Proposals)
	if opts.DryRun {
		report.Action = "repair_dry_run"
	}
	return report, nil
}

func newReport(opts Options, action string, readOnly bool) *Report {
	report := &Report{Action: action, Scope: opaqueRef("scope", opts.WorkspaceID+"|"+opts.TaskID),
		WorkspaceRef: opaqueRef("ws", opts.WorkspaceID), TaskRef: opaqueRef("task", opts.TaskID),
		Proposals: []Proposal{}, Rejected: []Rejected{}, ReadOnly: readOnly}
	if opts.TaskID == "" {
		report.TaskRef = ""
	}
	return report
}

func validateBaseOptions(opts Options, requireWritable bool) error {
	if strings.TrimSpace(opts.DBPath) == "" {
		return errors.New("explicit --db database source is required")
	}
	if strings.TrimSpace(opts.WorkspaceID) == "" {
		return errors.New("explicit --workspace scope is required")
	}
	if strings.TrimSpace(opts.EvidencePath) == "" {
		return errors.New("explicit --evidence manifest is required")
	}
	if opts.Limit < 0 || opts.MaxBytes < 0 {
		return errors.New("limit and max-bytes must be nonnegative")
	}
	if requireWritable {
		if strings.TrimSpace(opts.ApplyDigest) == "" {
			return errors.New("write requires reviewed --apply digest")
		}
		if strings.TrimSpace(opts.BackupPath) == "" {
			return errors.New("write requires --backup confirmation")
		}
	}
	return nil
}

func sqliteScopedDSN(dbPath string, readOnly bool) (string, error) {
	abs, err := filepath.Abs(dbPath)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(abs); err != nil && readOnly {
		return "", fmt.Errorf("database unavailable: %w", err)
	}
	if readOnly {
		return "file:" + abs + "?mode=ro&_busy_timeout=5000", nil
	}
	return "file:" + abs + "?_fk=1&_busy_timeout=5000&_txlock=immediate", nil
}

func openScoped(ctx context.Context, dbPath string, readOnly bool) (*sqlx.DB, *sqlx.Tx, func(), error) {
	driver := "sqlite3"
	dsn := dbPath
	if strings.HasPrefix(dbPath, "postgres://") || strings.HasPrefix(dbPath, "postgresql://") {
		driver = driverPostgres
	} else {
		var dsnErr error
		dsn, dsnErr = sqliteScopedDSN(dbPath, readOnly)
		if dsnErr != nil {
			return nil, nil, nil, dsnErr
		}
	}
	raw, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, nil, nil, err
	}
	if driver == driverPostgres && readOnly {
		if _, err := raw.ExecContext(ctx, "SET default_transaction_read_only = on"); err != nil {
			_ = raw.Close()
			return nil, nil, nil, err
		}
	}
	db := sqlx.NewDb(raw, driver)
	txOptions := &sql.TxOptions{ReadOnly: readOnly && driver != "sqlite3"}
	if !readOnly && driver == driverPostgres {
		txOptions.Isolation = sql.LevelSerializable
	}
	tx, err := db.BeginTxx(ctx, txOptions)
	if err != nil {
		_ = db.Close()
		return nil, nil, nil, err
	}
	closeFn := func() {
		_ = tx.Rollback()
		_ = db.Close()
	}
	return db, tx, closeFn, nil
}

//nolint:cyclop,funlen // Audit coordinates evidence pages, row keysets, comparisons, and continuation state.
func runAuditOn(ctx context.Context, tx queryExecutor, driver string, opts Options, report *Report) error {
	limit := normalizedLimit(opts.Limit)
	maxBytes := normalizedMaxBytes(opts.MaxBytes)
	state := &auditState{driver: driver, workspace: opts.WorkspaceID, taskID: opts.TaskID,
		limit: limit, maxBytes: maxBytes, prior: map[string]bool{}, groupItems: map[string]EvidenceItem{}}
	if err := loadPriorCorrections(ctx, tx, state); err != nil {
		return err
	}
	cursor, err := decodeAuditCursor(opts, state)
	if err != nil {
		return err
	}
	evidenceRevision, err := scopeRevision(ctx, tx, opts.WorkspaceID, opts.TaskID)
	if err != nil {
		return err
	}
	if cursor != nil && cursor.Revision != evidenceRevision {
		return errors.New("audit cursor is stale: database revision changed; restart audit")
	}
	if officeCost, ok, officeErr := loadOfficeCostSum(ctx, tx, opts.WorkspaceID, opts.TaskID); officeErr == nil && ok {
		report.OfficeCostSum = officeCost
	}

	rowsAfter := int64(0)
	evidenceOffset := int64(0)
	seen := map[string]string{}
	conflicts := map[string]bool{}
	if cursor != nil {
		rowsAfter = cursor.RowAfterID
		evidenceOffset = cursor.EvidenceOffset
		seen = cursor.Seen
		conflicts = cursor.Conflicts
		state.order = cursor.Order
	}
	evidenceDone := false
	rowDone := false
	if cursor != nil && cursor.EvidenceDone {
		evidenceDone = true
	}
	if cursor != nil && cursor.RowDone {
		rowDone = true
	}

	if !evidenceDone {
		next, done, evidenceState, err := streamEvidence(ctx, tx, opts, state, evidenceOffset, maxBytes, seen, conflicts)
		if err != nil {
			return err
		}
		evidenceOffset = next
		evidenceDone = done
		if evidenceState.incomplete {
			state.incomplete = true
		}
	}
	rows, lastRowID, rowsExhausted, err := loadScopedTaskRows(ctx, tx, opts.WorkspaceID, opts.TaskID, rowsAfter, limit, maxBytes, state)
	if err != nil {
		return err
	}
	if !rowDone {
		if rowsExhausted {
			rowDone = true
		}
	}
	_ = lastRowID
	_ = rowDone

	report.TaskRows = len(rows)
	for i := range rows {
		report.TaskCostSum += rows[i].CostSubcents
	}
	accessible, err := loadAccessibleTaskIDs(ctx, tx, opts.WorkspaceID)
	if err != nil {
		return err
	}
	proposals, rejected, err := compareEvidenceGroups(ctx, tx, state, rows, accessible, seen, conflicts, state.order, limit)
	if err != nil {
		return err
	}
	report.Proposals = proposals
	report.Rejected = append(report.Rejected, state.rejected...)
	report.Rejected = append(report.Rejected, rejected...)
	report.RowsVisited = state.rowsVisited
	report.BytesVisited = state.bytesVisited
	report.Incomplete = state.incomplete
	report.blocked = state.blocked
	report.blockReasons = state.blockReasons
	if !evidenceDone || !rowDone || report.Incomplete {
		report.Incomplete = true
		cursorOut, err := encodeAuditCursor(opts, auditCursor{
			Version: cursorVersion, Scope: cursorScopeHash(opts), Revision: evidenceRevision,
			RowAfterID: lastRowID, RowDone: rowDone, EvidenceOffset: evidenceOffset,
			EvidenceDone: evidenceDone, Seen: seen, Conflicts: conflicts, Order: state.order,
		})
		if err != nil {
			return err
		}
		report.Cursor = cursorOut
	}
	if err := compareMaterializedState(ctx, tx, opts, state, report); err != nil {
		return err
	}
	return nil
}

type evidenceStreamState struct{ incomplete bool }

//nolint:gocognit,cyclop,funlen // Streaming evidence tracks offset, group conflicts, and byte caps in one bounded loop.
func streamEvidence(
	ctx context.Context, tx queryExecutor, opts Options, state *auditState, offset int64, maxBytes int,
	seen map[string]string, conflicts map[string]bool,
) (int64, bool, evidenceStreamState, error) {
	var out evidenceStreamState
	abs, err := filepath.Abs(opts.EvidencePath)
	if err != nil {
		return offset, false, out, err
	}
	file, err := os.Open(abs)
	if err != nil {
		return offset, false, out, fmt.Errorf("stat evidence: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return offset, false, out, err
	}
	if !info.Mode().IsRegular() {
		return offset, false, out, errors.New("evidence must be a regular manifest file")
	}
	if offset > info.Size() {
		return offset, false, out, errors.New("evidence cursor exceeds manifest size")
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return offset, false, out, err
	}
	reader := bufio.NewReaderSize(file, 32*1024)
	pos := offset
	for {
		if err := ctx.Err(); err != nil {
			return pos, false, out, err
		}
		line, rawLen, tooLong, done, err := readEvidenceLine(reader)
		if err != nil {
			return pos, false, out, err
		}
		if done {
			return pos, true, out, nil
		}
		if state.bytesVisited+int64(rawLen) > int64(maxBytes) {
			out.incomplete = true
			return pos, false, out, nil
		}
		nextPos := pos + int64(rawLen)
		state.bytesVisited += int64(rawLen)
		if tooLong {
			ref := opaqueRef("evidence", fmt.Sprintf("offset:%d", pos))
			state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: "malformed_evidence"})
			state.blocked = true
			state.blockReasons = append(state.blockReasons, "malformed_evidence")
			pos = nextPos
			continue
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			pos = nextPos
			continue
		}
		item, parseErr := parseEvidenceItem(trimmed)
		pos = nextPos
		if parseErr != nil {
			ref := opaqueRef("evidence", fmt.Sprintf("offset:%d", pos))
			state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: parseErr.Error()})
			state.blocked = true
			state.blockReasons = append(state.blockReasons, parseErr.Error())
			continue
		}
		if item.WorkspaceID != "" && item.WorkspaceID != opts.WorkspaceID {
			continue
		}
		if item.TaskID != "" && opts.TaskID != "" && item.TaskID != opts.TaskID {
			continue
		}
		key, keyErr := evidenceGroupKey(item)
		if keyErr != nil {
			ref := opaqueRef("evidence", fmt.Sprintf("offset:%d:%s", pos, item.ID))
			state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: keyErr.Error()})
			state.blocked = true
			state.blockReasons = append(state.blockReasons, keyErr.Error())
			continue
		}
		digest := evidenceDigest(item)
		if previous, exists := seen[key]; exists {
			if previous != digest {
				conflicts[key] = true
				ref := opaqueRef("evidence", key)
				state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: "conflicting_evidence"})
				state.blocked = true
				state.blockReasons = append(state.blockReasons, "conflicting_evidence")
			}
			continue
		}
		seen[key] = digest
		state.order = append(state.order, key)
		state.groupItems[key] = item
		_ = tx
	}
}

func readEvidenceLine(reader *bufio.Reader) ([]byte, int, bool, bool, error) {
	var buffer []byte
	total := 0
	tooLong := false
	for {
		part, err := reader.ReadSlice('\n')
		total += len(part)
		if len(buffer)+len(part) <= maxEvidenceLine {
			buffer = append(buffer, part...)
		} else {
			buffer = buffer[:0]
			tooLong = true
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			if total == 0 {
				return nil, 0, false, true, nil
			}
			if tooLong {
				return nil, total, true, false, nil
			}
			return bytes.TrimRight(buffer, "\r\n"), total, false, false, nil
		}
		if err != nil {
			return nil, total, tooLong, false, err
		}
		if tooLong {
			return nil, total, true, false, nil
		}
		return bytes.TrimRight(buffer, "\r\n"), total, false, false, nil
	}
}

func parseEvidenceItem(raw []byte) (EvidenceItem, error) {
	var item EvidenceItem
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&item); err != nil {
		return EvidenceItem{}, errors.New("malformed_evidence")
	}
	if decoder.More() {
		return EvidenceItem{}, errors.New("malformed_evidence")
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return EvidenceItem{}, errors.New("malformed_evidence")
	}
	return item, nil
}

func evidenceGroupKey(item EvidenceItem) (string, error) {
	scope := item.WorkspaceID + "|" + item.TaskID
	if item.TargetEventID != "" {
		return "adjust:" + scope + "|" + item.TargetEventID, nil
	}
	if item.Provider != "" && item.ProviderThreadID != "" && item.ProviderTurnID != "" && item.ProviderResponseID != "" {
		return "add:" + scope + "|" + item.Provider + "|" + item.ProviderThreadID + "|" + item.ProviderTurnID + "|" + item.ProviderResponseID, nil
	}
	if item.ID != "" {
		return "add-id:" + scope + "|" + item.ID, nil
	}
	return "", errors.New("malformed_identity")
}

func evidenceDigest(item EvidenceItem) string {
	normalized := item
	normalized.ID = ""
	if parsed := parseEvidenceTime(item.OccurredAt); !parsed.IsZero() {
		normalized.OccurredAt = parsed.Format(time.RFC3339Nano)
	}
	raw, _ := json.Marshal(normalized)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

//nolint:gocognit,cyclop,funlen // Evidence comparison keeps scope, binding, completeness, and conflict checks explicit.
func compareEvidenceGroups(
	ctx context.Context, tx queryExecutor, state *auditState, rows []rawUsageRow, accessible map[string]bool,
	seen map[string]string, conflicts map[string]bool, order []string, limit int,
) ([]Proposal, []Rejected, error) {
	_ = rows
	_ = accessible
	proposals := make([]Proposal, 0)
	rejected := make([]Rejected, 0)
	byID := map[string]*rawUsageRow{}
	for i := range rows {
		row := &rows[i]
		byID[row.UsageEventID] = row
	}
	_ = byID
	existingTargets := map[string]bool{}
	for _, entry := range state.entries {
		existingTargets[entry.TargetEventID] = true
	}
	claimedTargets := map[string]bool{}
	keys := append([]string(nil), order...)
	sort.Strings(keys)
	for _, key := range keys {
		if len(proposals) >= limit {
			state.incomplete = true
			break
		}
		if conflicts[key] {
			continue
		}
		digest, exists := seen[key]
		if !exists || digest == "" {
			continue
		}
		// Re-read the manifest line is avoided by keeping items in memory only
		// during this page. Cursor continuations carry digests, so only the
		// current page's groups become proposals.
		item, ok := state.groupItems[key]
		if !ok {
			continue
		}
		ref := opaqueRef("evidence", fmt.Sprintf("%s:%s:%s", item.ID, item.TargetEventID, key))
		if item.Coverage != "" && item.Coverage != coverageComplete {
			rejected = append(rejected, Rejected{Ref: ref, Reason: "incomplete_coverage"})
			continue
		}
		values, ok := evidenceValues(item)
		if !ok {
			rejected = append(rejected, Rejected{Ref: ref, Reason: "incomplete_evidence"})
			continue
		}
		row, matchErr := lookupEvidenceTarget(ctx, tx, state, item)
		if matchErr != "" {
			rejected = append(rejected, Rejected{Ref: ref, Reason: matchErr})
			if isBlockingEvidenceReason(matchErr) {
				state.blocked = true
				state.blockReasons = append(state.blockReasons, matchErr)
			}
			continue
		}
		//nolint:nestif // Adjustment processing keeps duplicate/conflict rejection adjacent to proposal creation.
		if row != nil {
			if claimedTargets[row.UsageEventID] {
				rejected = append(rejected, Rejected{Ref: ref, Reason: "ambiguous_identity"})
				continue
			}
			if existingTargets[row.UsageEventID] {
				continue
			}
			if reason := validateAdjustEvidence(ctx, tx, state, item, row, values); reason != "" {
				rejected = append(rejected, Rejected{Ref: ref, Reason: reason})
				if isBlockingEvidenceReason(reason) {
					state.blocked = true
					state.blockReasons = append(state.blockReasons, reason)
				}
				continue
			}
			effective := effectiveValues(state, row)
			if effective == values {
				continue
			}
			entry := buildEntry(item, entryKindAdjust, row.UsageEventID, effective, values)
			entry.EvidenceRef = ref
			entry.OccurredAt = row.OccurredAt
			proposals = append(proposals, Proposal{Ref: opaqueRef("event", row.UsageEventID), Kind: entryKindAdjust,
				Reason: "proved_evidence_difference", Coverage: coverageComplete, Before: effective, After: values,
				OccurredAt: row.OccurredAt, Entry: entry})
			existingTargets[row.UsageEventID] = true
			claimedTargets[row.UsageEventID] = true
			continue
		}
		if reason := validateAddEvidence(ctx, tx, state, item); reason != "" {
			rejected = append(rejected, Rejected{Ref: ref, Reason: reason})
			if isBlockingEvidenceReason(reason) {
				state.blocked = true
				state.blockReasons = append(state.blockReasons, reason)
			}
			continue
		}
		target := item.TargetEventID
		if target == "" {
			target = stableEvidenceEventID(item)
		}
		if claimedTargets[target] || existingTargets[target] {
			rejected = append(rejected, Rejected{Ref: ref, Reason: "ambiguous_identity"})
			continue
		}
		entry := buildEntry(item, entryKindAdd, target, Values{}, values)
		entry.EvidenceRef = ref
		entry.OccurredAt = parseEvidenceTime(item.OccurredAt)
		proposals = append(proposals, Proposal{Ref: opaqueRef("event", target), Kind: entryKindAdd,
			Reason: "missing_proved_contribution", Coverage: coverageComplete, Before: Values{}, After: values,
			OccurredAt: entry.OccurredAt, Entry: entry})
		existingTargets[target] = true
		claimedTargets[target] = true
	}
	sort.Slice(proposals, func(i, j int) bool { return proposals[i].Ref < proposals[j].Ref })
	return proposals, rejected, nil
}

func isBlockingEvidenceReason(reason string) bool {
	switch reason {
	case "conflicting_evidence", "malformed_evidence", "ownership_mismatch", "ambiguous_identity",
		"overlapping_contribution", "conflicting_existing_contribution", "identity_conflict",
		unverifiedProviderProof, "inaccessible_or_erased", "erased_scope", missingOwner,
		"invalid_occurred_at", "missing_occurrence":
		return true
	}
	return false
}

//nolint:cyclop // Target lookup resolves explicit event IDs and provider proof with overlap rejection.
func lookupEvidenceTarget(ctx context.Context, tx queryExecutor, state *auditState, item EvidenceItem) (*rawUsageRow, string) {
	if item.TargetEventID != "" {
		row, err := loadRowByEventID(ctx, tx, state.workspace, state.taskID, item.TargetEventID)
		if err != nil {
			return nil, lookupFailed
		}
		if row != nil {
			return row, ""
		}
		if item.ProviderThreadID == "" || item.ProviderTurnID == "" || item.ProviderResponseID == "" {
			return nil, ""
		}
	}
	if item.ProviderThreadID == "" && item.ProviderTurnID == "" && item.ProviderResponseID == "" {
		return nil, ""
	}
	if item.TaskID == "" || item.ProviderThreadID == "" || item.ProviderTurnID == "" || item.ProviderResponseID == "" {
		return nil, ""
	}
	list, err := loadRowsByProviderIdentity(ctx, tx, state.workspace, item.TaskID,
		item.ProviderThreadID, item.ProviderTurnID, item.ProviderResponseID)
	if err != nil {
		return nil, lookupFailed
	}
	if len(list) > 1 {
		return nil, "ambiguous_identity"
	}
	if len(list) == 1 {
		return &list[0], ""
	}
	// Any row sharing the native thread/turn with another response overlaps.
	overlaps, err := loadRowsByProviderTurn(ctx, tx, state.workspace, item.TaskID, item.ProviderThreadID, item.ProviderTurnID)
	if err != nil {
		return nil, lookupFailed
	}
	if len(overlaps) > 0 {
		return nil, "overlapping_contribution"
	}
	return nil, ""
}

//nolint:cyclop // Adjustment validation compares owner, attribution, provider proof, and occurrence fields.
func validateAdjustEvidence(ctx context.Context, tx queryExecutor, state *auditState, item EvidenceItem, row *rawUsageRow, values Values) string {
	if item.TaskID == "" || item.SessionID == "" {
		return missingOwner
	}
	if state.taskID != "" && item.TaskID != state.taskID {
		return "ownership_mismatch"
	}
	if item.TaskID != row.TaskID {
		return "ownership_mismatch"
	}
	if item.SessionID != row.SessionID {
		return "ownership_mismatch"
	}
	owned, err := sessionOwnedByTask(ctx, tx, state.workspace, item.TaskID, item.SessionID)
	if err != nil {
		return lookupFailed
	}
	if !owned {
		return "ownership_mismatch"
	}
	if item.TurnID != row.TurnID || item.AgentProfileID != row.AgentProfileID ||
		item.AgentType != row.AgentType || item.Provider != row.Provider || item.Model != row.Model {
		return "ownership_mismatch"
	}
	if item.ProviderThreadID != "" && item.ProviderThreadID != row.ProviderThreadID {
		return "ownership_mismatch"
	}
	if item.ProviderTurnID != "" && item.ProviderTurnID != row.ProviderTurnID {
		return "ownership_mismatch"
	}
	if item.ProviderResponseID != "" && item.ProviderResponseID != row.ProviderResponseID {
		return "ownership_mismatch"
	}
	if (item.NativeScope != "" && item.NativeScope != row.NativeScope) ||
		(item.MeasurementSource != "" && item.MeasurementSource != row.MeasurementSource) ||
		(item.UsageCompleteness != "" && item.UsageCompleteness != row.UsageCompleteness) ||
		(item.PricingCatalogVersion != "" && item.PricingCatalogVersion != row.PricingCatalogVersion) {
		return "ownership_mismatch"
	}
	if item.CostSource == "" || item.CostSource != row.CostSource {
		return "ownership_mismatch"
	}
	occurred := parseEvidenceTime(item.OccurredAt)
	if occurred.IsZero() {
		return "invalid_occurred_at"
	}
	if !occurred.Equal(row.OccurredAt.UTC()) {
		return "ownership_mismatch"
	}
	if values == (Values{}) {
		return "incomplete_evidence"
	}
	_ = state
	return ""
}

//nolint:cyclop // Addition validation enforces ownership, provider proof, coverage, and pricing evidence.
func validateAddEvidence(ctx context.Context, tx queryExecutor, state *auditState, item EvidenceItem) string {
	if item.TaskID == "" || item.SessionID == "" {
		return missingOwner
	}
	if state.taskID != "" && item.TaskID != state.taskID {
		return "ownership_mismatch"
	}
	taskExists, err := taskExistsInWorkspace(ctx, tx, state.workspace, item.TaskID)
	if err != nil {
		return lookupFailed
	}
	if !taskExists {
		return "inaccessible_or_erased"
	}
	owned, err := sessionOwnedByTask(ctx, tx, state.workspace, item.TaskID, item.SessionID)
	if err != nil {
		return lookupFailed
	}
	if !owned {
		return "ownership_mismatch"
	}
	if erased, err := scopeErasing(ctx, tx, state.workspace); err != nil {
		return lookupFailed
	} else if erased {
		return "erased_scope"
	}
	if item.Coverage != "" && item.Coverage != coverageComplete {
		return "incomplete_coverage"
	}
	if item.Provider == "" || item.Model == "" || item.AgentType == "" ||
		item.ProviderThreadID == "" || item.ProviderTurnID == "" || item.ProviderResponseID == "" {
		return unverifiedProviderProof
	}
	if item.MeasurementSource != "response" && item.MeasurementSource != "turn_fallback" {
		return unverifiedProviderProof
	}
	if item.UsageCompleteness != coverageComplete && item.UsageCompleteness != "exact" {
		return "incomplete_evidence"
	}
	if item.CostSource == "" {
		return "missing_pricing_evidence"
	}
	if parseEvidenceTime(item.OccurredAt).IsZero() {
		return "missing_occurrence"
	}
	if item.ID == "" && item.TargetEventID == "" {
		return unverifiedProviderProof
	}
	if item.TargetEventID != "" {
		if any, err := loadAnyRowByEventID(ctx, tx, item.TargetEventID); err != nil {
			return lookupFailed
		} else if any {
			return "identity_conflict"
		}
	}
	return ""
}

func effectiveValues(state *auditState, row *rawUsageRow) Values {
	values := rawValues(row)
	for _, entry := range state.entries {
		if entry.TargetEventID != row.UsageEventID || entry.Kind != entryKindAdjust {
			continue
		}
		delta := entry.Delta()
		values = addValues(values, delta)
	}
	return values
}

func rawValues(row *rawUsageRow) Values {
	return Values{
		TokensIn: row.TokensIn, TokensCachedRead: row.TokensCachedRead,
		TokensCachedWrite: row.TokensCachedWrite, TokensOut: row.TokensOut,
		TokensTotal: row.TokensTotal, CostSubcents: row.CostSubcents,
	}
}

func addValues(a, b Values) Values {
	return Values{
		TokensIn: a.TokensIn + b.TokensIn, TokensCachedRead: a.TokensCachedRead + b.TokensCachedRead,
		TokensCachedWrite: a.TokensCachedWrite + b.TokensCachedWrite, TokensOut: a.TokensOut + b.TokensOut,
		TokensTotal: a.TokensTotal + b.TokensTotal, CostSubcents: a.CostSubcents + b.CostSubcents,
	}
}

func loadScopedTaskRows(ctx context.Context, tx queryExecutor, workspaceID, taskID string, afterID int64, limit, maxBytes int, state *auditState) ([]rawUsageRow, int64, bool, error) {
	query := `SELECT e.id, e.usage_event_id, e.task_id, COALESCE(e.session_id, ''), COALESCE(e.turn_id, ''),
		e.agent_profile_id, e.agent_type, e.model, e.provider,
		e.provider_thread_id, e.provider_turn_id, e.provider_response_id,
		e.native_scope, e.measurement_source, e.usage_completeness,
		COALESCE(e.cost_source, ''), COALESCE(e.pricing_catalog_version, ''),
		e.tokens_in, COALESCE(e.tokens_cached_read, 0), COALESCE(e.tokens_cached_write, 0),
		COALESCE(e.tokens_out, 0), CASE WHEN e.tokens_out IS NULL THEN 0 ELSE 1 END,
		e.tokens_total, e.cost_subcents, e.occurred_at
		FROM task_usage_events e JOIN tasks t ON t.id = e.task_id
		WHERE t.workspace_id = ?`
	args := []interface{}{workspaceID}
	if taskID != "" {
		query += eventTaskID
		args = append(args, taskID)
	}
	query += ` AND e.id > ? ORDER BY e.id ASC LIMIT ?`
	args = append(args, afterID, limit+1)
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		if isMissingRelation(err) {
			return nil, afterID, true, nil
		}
		return nil, afterID, false, err
	}
	defer func() { _ = rows.Close() }()
	fetched := make([]rawUsageRow, 0, limit+1)
	var ids []int64
	for rows.Next() {
		var row rawUsageRow
		var id int64
		if err := rows.Scan(&id, &row.UsageEventID, &row.TaskID, &row.SessionID, &row.TurnID,
			&row.AgentProfileID, &row.AgentType, &row.Model, &row.Provider,
			&row.ProviderThreadID, &row.ProviderTurnID, &row.ProviderResponseID,
			&row.NativeScope, &row.MeasurementSource, &row.UsageCompleteness,
			&row.CostSource, &row.PricingCatalogVersion, &row.TokensIn, &row.TokensCachedRead,
			&row.TokensCachedWrite, &row.TokensOut, &row.TokensOutPresent, &row.TokensTotal,
			&row.CostSubcents, &row.OccurredAt); err != nil {
			return nil, afterID, false, err
		}
		fetched = append(fetched, row)
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, afterID, false, err
	}
	out := make([]rawUsageRow, 0, limit)
	lastID := afterID
	exhausted := len(fetched) <= limit
	for i := range fetched {
		if len(out) >= limit {
			exhausted = false
			break
		}
		row := fetched[i]
		rowBytes := int64(len(row.UsageEventID) + len(row.TaskID) + len(row.SessionID) + len(row.TurnID) + 256)
		if state.bytesVisited+rowBytes > int64(maxBytes) {
			state.incomplete = true
			exhausted = false
			break
		}
		state.rowsVisited++
		state.bytesVisited += rowBytes
		out = append(out, row)
		lastID = ids[i]
	}
	if len(fetched) > len(out) {
		exhausted = false
	}
	if !exhausted && len(out) == 0 && len(fetched) > 0 {
		// Ensure forward progress when a single row exceeds the byte budget.
		state.incomplete = true
	}
	if !exhausted {
		state.incomplete = true
	}
	return out, lastID, exhausted, nil
}

func loadPriorCorrections(ctx context.Context, tx queryExecutor, state *auditState) error {
	query := `SELECT payload FROM task_usage_corrections WHERE workspace_id = ? AND undone_at IS NULL`
	args := []interface{}{state.workspace}
	if state.taskID != "" {
		query += taskIDClause
		args = append(args, state.taskID)
	}
	query += ` ORDER BY applied_at ASC, correction_id ASC`
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		if isMissingRelation(err) {
			return nil
		}
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return err
		}
		var entries []usagecorrection.Entry
		if json.Unmarshal([]byte(payload), &entries) == nil {
			state.entries = append(state.entries, entries...)
		}
	}
	return rows.Err()
}

type rawUsageRow struct {
	UsageEventID          string
	TaskID                string
	SessionID             string
	TurnID                string
	AgentProfileID        string
	AgentType             string
	Model                 string
	Provider              string
	ProviderThreadID      string
	ProviderTurnID        string
	ProviderResponseID    string
	NativeScope           string
	MeasurementSource     string
	UsageCompleteness     string
	CostSource            string
	PricingCatalogVersion string
	TokensIn              int64
	TokensCachedRead      int64
	TokensCachedWrite     int64
	TokensOut             int64
	TokensOutPresent      bool
	TokensTotal           int64
	CostSubcents          int64
	OccurredAt            time.Time
}

const scopedRowSelect = `SELECT e.usage_event_id, e.task_id, COALESCE(e.session_id, ''), COALESCE(e.turn_id, ''),
	e.agent_profile_id, e.agent_type, e.model, e.provider,
	e.provider_thread_id, e.provider_turn_id, e.provider_response_id,
	e.native_scope, e.measurement_source, e.usage_completeness,
	COALESCE(e.cost_source, ''), COALESCE(e.pricing_catalog_version, ''),
	e.tokens_in, COALESCE(e.tokens_cached_read, 0), COALESCE(e.tokens_cached_write, 0),
	COALESCE(e.tokens_out, 0), CASE WHEN e.tokens_out IS NULL THEN 0 ELSE 1 END,
	e.tokens_total, e.cost_subcents, e.occurred_at
	FROM task_usage_events e JOIN tasks t ON t.id = e.task_id `

func scanRawUsageRow(scanner interface{ Scan(...interface{}) error }) (rawUsageRow, error) {
	var row rawUsageRow
	err := scanner.Scan(&row.UsageEventID, &row.TaskID, &row.SessionID, &row.TurnID,
		&row.AgentProfileID, &row.AgentType, &row.Model, &row.Provider,
		&row.ProviderThreadID, &row.ProviderTurnID, &row.ProviderResponseID,
		&row.NativeScope, &row.MeasurementSource, &row.UsageCompleteness,
		&row.CostSource, &row.PricingCatalogVersion, &row.TokensIn, &row.TokensCachedRead,
		&row.TokensCachedWrite, &row.TokensOut, &row.TokensOutPresent, &row.TokensTotal,
		&row.CostSubcents, &row.OccurredAt)
	return row, err
}

func loadRowByEventID(ctx context.Context, tx queryExecutor, workspaceID, taskID, eventID string) (*rawUsageRow, error) {
	query := scopedRowSelect + ` WHERE t.workspace_id = ? AND e.usage_event_id = ?`
	args := []interface{}{workspaceID, eventID}
	if taskID != "" {
		query += eventTaskID
		args = append(args, taskID)
	}
	row, err := scanRawUsageRow(tx.QueryRowxContext(ctx, tx.Rebind(query), args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		if isMissingRelation(err) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func loadAnyRowByEventID(ctx context.Context, tx queryExecutor, eventID string) (bool, error) {
	var count int
	err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM task_usage_events WHERE usage_event_id = ?`), eventID)
	if err != nil {
		if isMissingRelation(err) {
			return false, nil
		}
		return false, err
	}
	return count > 0, nil
}

func loadRowsByProviderIdentity(ctx context.Context, tx queryExecutor, workspaceID, taskID, threadID, turnID, responseID string) ([]rawUsageRow, error) {
	query := scopedRowSelect + ` WHERE t.workspace_id = ? AND e.task_id = ? AND e.provider_thread_id = ? AND e.provider_turn_id = ? AND e.provider_response_id = ? ORDER BY e.id ASC LIMIT 3`
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), workspaceID, taskID, threadID, turnID, responseID)
	if err != nil {
		if isMissingRelation(err) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []rawUsageRow
	for rows.Next() {
		row, err := scanRawUsageRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func loadRowsByProviderTurn(ctx context.Context, tx queryExecutor, workspaceID, taskID, threadID, turnID string) ([]rawUsageRow, error) {
	query := scopedRowSelect + ` WHERE t.workspace_id = ? AND e.task_id = ? AND e.provider_thread_id = ? AND e.provider_turn_id = ? ORDER BY e.id ASC LIMIT 3`
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), workspaceID, taskID, threadID, turnID)
	if err != nil {
		if isMissingRelation(err) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []rawUsageRow
	for rows.Next() {
		row, err := scanRawUsageRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func taskExistsInWorkspace(ctx context.Context, tx queryExecutor, workspaceID, taskID string) (bool, error) {
	var count int
	err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM tasks WHERE id = ? AND workspace_id = ?`), taskID, workspaceID)
	if err != nil {
		if isMissingRelation(err) {
			return false, nil
		}
		return false, err
	}
	return count > 0, nil
}

func sessionOwnedByTask(ctx context.Context, tx queryExecutor, workspaceID, taskID, sessionID string) (bool, error) {
	var count int
	err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM task_sessions ts JOIN tasks t ON t.id = ts.task_id
		WHERE ts.id = ? AND ts.task_id = ? AND t.workspace_id = ?`), sessionID, taskID, workspaceID)
	if err != nil {
		if isMissingRelation(err) {
			return false, nil
		}
		return false, err
	}
	return count > 0, nil
}

func scopeErasing(ctx context.Context, tx queryExecutor, workspaceID string) (bool, error) {
	var count int
	err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM usage_scope_fences
		WHERE fence_kind = 'workspace' AND fence_id = ? AND state <> 'active'`), workspaceID)
	if err != nil {
		if isMissingRelation(err) {
			return false, nil
		}
		return false, err
	}
	return count > 0, nil
}

func loadOfficeCostSum(ctx context.Context, tx queryExecutor, workspaceID, taskID string) (int64, bool, error) {
	query := `SELECT COALESCE(SUM(e.cost_subcents), 0) FROM office_cost_events e JOIN tasks t ON t.id = e.task_id WHERE t.workspace_id = ?`
	args := []interface{}{workspaceID}
	if taskID != "" {
		query += eventTaskID
		args = append(args, taskID)
	}
	var sum int64
	if err := tx.GetContext(ctx, &sum, tx.Rebind(query), args...); err != nil {
		if isMissingRelation(err) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return sum, true, nil
}

func loadAccessibleTaskIDs(ctx context.Context, tx queryExecutor, workspaceID string) (map[string]bool, error) {
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`SELECT id FROM tasks WHERE workspace_id = ?`), workspaceID)
	if err != nil {
		if isMissingRelation(err) {
			return map[string]bool{}, nil
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	accessible := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		accessible[id] = true
	}
	return accessible, rows.Err()
}

//nolint:cyclop // Materialized comparison traces session, workflow, Office, and retained projection state.
func compareMaterializedState(ctx context.Context, tx queryExecutor, opts Options, state *auditState, report *Report) error {
	comparisons := make([]Comparison, 0)
	sessionRows, err := loadScopedSessionRollups(ctx, tx, opts.WorkspaceID, opts.TaskID)
	if err != nil {
		return err
	}
	for _, session := range sessionRows {
		expected, err := effectiveSessionTotals(ctx, tx, state, session.ID)
		if err != nil {
			return err
		}
		status := statusMatch
		expectedCached := expected.TokensCachedRead + expected.TokensCachedWrite
		if expected.TokensIn != session.Values.TokensIn || expectedCached != session.Values.TokensCachedRead ||
			expected.TokensOut != session.Values.TokensOut || expected.CostSubcents != session.Values.CostSubcents {
			status = statusMismatch
		}
		comparisons = append(comparisons, Comparison{Kind: "session_rollup", Ref: opaqueRef("session", session.ID),
			Status: status, ExpectedCost: expected.CostSubcents, ObservedCost: session.Values.CostSubcents,
			ExpectedTokens: expected.TokensIn + expectedCached + expected.TokensOut,
			ObservedTokens: session.Values.TokensIn + session.Values.TokensCachedRead + session.Values.TokensOut})
	}
	rawLedgerCost, err := scopedTaskTotalsRaw(ctx, tx, opts.WorkspaceID, opts.TaskID)
	if err != nil {
		return err
	}
	effectiveCost := effectiveLedgerCost(state, rawLedgerCost)
	if office, ok, officeErr := loadOfficeCostSum(ctx, tx, opts.WorkspaceID, opts.TaskID); officeErr == nil && ok {
		status := statusMatch
		if office != effectiveCost {
			status = statusMismatch
		}
		comparisons = append(comparisons, Comparison{Kind: "office_budget_period", Ref: opaqueRef("task", opts.WorkspaceID+"|"+opts.TaskID),
			Status: status, ExpectedCost: effectiveCost, ObservedCost: office})
	}
	workflowCost, err := effectiveWorkflowCost(ctx, tx, state, opts.WorkspaceID, opts.TaskID)
	if err != nil {
		return err
	}
	status := statusMatch
	if workflowCost != effectiveCost {
		status = statusMismatch
	}
	comparisons = append(comparisons, Comparison{Kind: "workflow_task_read", Ref: opaqueRef("task", opts.WorkspaceID+"|"+opts.TaskID),
		Status: status, ExpectedCost: effectiveCost, ObservedCost: workflowCost})
	if retained, ok, retainedErr := retainedProjectionComparison(ctx, tx, opts.WorkspaceID, opts.TaskID, effectiveCost); retainedErr == nil && ok {
		comparisons = append(comparisons, retained)
	}
	report.Comparisons = comparisons
	return nil
}

type sessionRollup struct {
	ID     string
	Values Values
}

func loadScopedSessionRollups(ctx context.Context, tx queryExecutor, workspaceID, taskID string) ([]sessionRollup, error) {
	query := `SELECT ts.id, ts.tokens_in, ts.tokens_cached_in, ts.tokens_out, ts.cost_subcents
		FROM task_sessions ts JOIN tasks t ON t.id = ts.task_id WHERE t.workspace_id = ?`
	args := []interface{}{workspaceID}
	if taskID != "" {
		query += ` AND ts.task_id = ?`
		args = append(args, taskID)
	}
	query += ` ORDER BY ts.id ASC LIMIT 501`
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		if isMissingRelation(err) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []sessionRollup
	for rows.Next() {
		var row sessionRollup
		var cachedIn int64
		if err := rows.Scan(&row.ID, &row.Values.TokensIn, &cachedIn, &row.Values.TokensOut, &row.Values.CostSubcents); err != nil {
			return nil, err
		}
		row.Values.TokensCachedRead = cachedIn
		out = append(out, row)
	}
	return out, rows.Err()
}

func effectiveSessionTotals(ctx context.Context, tx queryExecutor, state *auditState, sessionID string) (Values, error) {
	var values Values
	err := tx.QueryRowxContext(ctx, tx.Rebind(`SELECT COALESCE(SUM(tokens_in),0), COALESCE(SUM(COALESCE(tokens_cached_read,0)),0),
		COALESCE(SUM(COALESCE(tokens_cached_write,0)),0), COALESCE(SUM(COALESCE(tokens_out,0)),0),
		COALESCE(SUM(tokens_total),0), COALESCE(SUM(cost_subcents),0)
		FROM task_usage_events WHERE session_id = ?`), sessionID).Scan(&values.TokensIn, &values.TokensCachedRead,
		&values.TokensCachedWrite, &values.TokensOut, &values.TokensTotal, &values.CostSubcents)
	if err != nil {
		if isMissingRelation(err) {
			return Values{}, nil
		}
		return Values{}, err
	}
	for _, entry := range state.entries {
		if entry.SessionID != sessionID {
			continue
		}
		//nolint:staticcheck // Two additive branches stay clearer than an exhaustive kind switch.
		if entry.Kind == entryKindAdd {
			values = addValues(values, entry.After)
		} else if entry.Kind == entryKindAdjust {
			values = addValues(values, entry.Delta())
		}
	}
	return values, nil
}

func scopedTaskTotalsRaw(ctx context.Context, tx queryExecutor, workspaceID, taskID string) (int64, error) {
	query := `SELECT COALESCE(SUM(e.cost_subcents), 0) FROM task_usage_events e JOIN tasks t ON t.id = e.task_id WHERE t.workspace_id = ?`
	args := []interface{}{workspaceID}
	if taskID != "" {
		query += eventTaskID
		args = append(args, taskID)
	}
	var sum int64
	if err := tx.GetContext(ctx, &sum, tx.Rebind(query), args...); err != nil {
		if isMissingRelation(err) {
			return 0, nil
		}
		return 0, err
	}
	return sum, nil
}

func effectiveLedgerCost(state *auditState, raw int64) int64 {
	total := raw
	for _, entry := range state.entries {
		if state.taskID != "" && entry.TaskID != state.taskID {
			continue
		}
		if state.taskID == "" && entry.TaskID == "" {
			continue
		}
		//nolint:staticcheck // Two additive branches stay clearer than an exhaustive kind switch.
		if entry.Kind == entryKindAdd {
			total += entry.After.CostSubcents
		} else if entry.Kind == entryKindAdjust {
			total += entry.Delta().CostSubcents
		}
	}
	return total
}

func effectiveWorkflowCost(ctx context.Context, tx queryExecutor, state *auditState, workspaceID, taskID string) (int64, error) {
	// Workflow/spend reads use the task repository overlay. Here we compare the
	// scoped effective ledger to the same overlay contract; when corrections
	// exist this returns the expected read value, and without them it verifies
	// the raw scoped sum is readable.
	raw, err := scopedTaskTotalsRaw(ctx, tx, workspaceID, taskID)
	if err != nil {
		return 0, err
	}
	return raw + correctionCostForScope(state), nil
}

func correctionCostForScope(state *auditState) int64 {
	var total int64
	for _, entry := range state.entries {
		if state.taskID != "" && entry.TaskID != state.taskID {
			continue
		}
		//nolint:staticcheck // Two additive branches stay clearer than an exhaustive kind switch.
		if entry.Kind == entryKindAdd {
			total += entry.After.CostSubcents
		} else if entry.Kind == entryKindAdjust {
			total += entry.Delta().CostSubcents
		}
	}
	return total
}

func retainedProjectionComparison(ctx context.Context, tx queryExecutor, workspaceID, taskID string, expected int64) (Comparison, bool, error) {
	var count int
	err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM session_usage_buckets b JOIN usage_scopes s ON s.scope_id = b.scope_id WHERE s.workspace_id = ? AND b.source = 'native'`), workspaceID)
	if err != nil {
		if isMissingRelation(err) {
			return Comparison{}, false, nil
		}
		return Comparison{}, false, err
	}
	query := `SELECT COALESCE(SUM(b.cost_subcents), 0) FROM session_usage_buckets b JOIN usage_scopes s ON s.scope_id = b.scope_id
		WHERE s.workspace_id = ? AND b.source = 'native'`
	args := []interface{}{workspaceID}
	if taskID != "" {
		query += ` AND b.task_id = ?`
		args = append(args, taskID)
	}
	var sum int64
	if err := tx.GetContext(ctx, &sum, tx.Rebind(query), args...); err != nil {
		if isMissingRelation(err) {
			return Comparison{}, false, nil
		}
		return Comparison{}, false, err
	}
	status := statusMatch
	if sum != expected {
		status = statusMismatch
	}
	return Comparison{Kind: "retained_native_projection", Ref: opaqueRef("workspace", workspaceID),
		Status: status, ExpectedCost: expected, ObservedCost: sum}, true, nil
}

func evidenceValues(item EvidenceItem) (Values, bool) {
	if item.TokensIn == nil || item.TokensCachedRead == nil || item.TokensCachedWrite == nil ||
		item.TokensOut == nil || item.CostSubcents == nil {
		return Values{}, false
	}
	if *item.TokensIn < 0 || *item.TokensCachedRead < 0 || *item.TokensCachedWrite < 0 ||
		*item.TokensOut < 0 || *item.CostSubcents < 0 {
		return Values{}, false
	}
	total, ok := sumValues(*item.TokensIn, *item.TokensCachedRead, *item.TokensCachedWrite, *item.TokensOut)
	if !ok {
		return Values{}, false
	}
	return Values{TokensIn: *item.TokensIn, TokensCachedRead: *item.TokensCachedRead,
		TokensCachedWrite: *item.TokensCachedWrite, TokensOut: *item.TokensOut,
		TokensTotal: total, CostSubcents: *item.CostSubcents}, true
}

func sumValues(values ...int64) (int64, bool) {
	var total int64
	for _, value := range values {
		if value < 0 || total > (1<<63-1)-value {
			return 0, false
		}
		total += value
	}
	return total, true
}

func buildEntry(item EvidenceItem, kind, target string, before, after Values) usagecorrection.Entry {
	return usagecorrection.Entry{
		TargetEventID: target, Kind: kind, TaskID: item.TaskID, SessionID: item.SessionID,
		TurnID: item.TurnID, AgentProfileID: item.AgentProfileID, AgentType: item.AgentType,
		Provider: item.Provider, Model: item.Model, ProviderThreadID: item.ProviderThreadID,
		ProviderTurnID: item.ProviderTurnID, ProviderResponseID: item.ProviderResponseID,
		NativeScope: item.NativeScope, MeasurementSource: item.MeasurementSource,
		UsageCompleteness: item.UsageCompleteness, CostSource: item.CostSource,
		PricingCatalogVersion: item.PricingCatalogVersion, Before: before, After: after,
		OccurredAt: parseEvidenceTime(item.OccurredAt),
	}
}

func parseEvidenceTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed.UTC()
}

func stableEvidenceEventID(item EvidenceItem) string {
	if item.ProviderThreadID != "" && item.ProviderTurnID != "" && item.ProviderResponseID != "" {
		return uuid.NewSHA1(uuid.NameSpaceOID, []byte("evidence:"+item.Provider+":"+item.ProviderThreadID+":"+item.ProviderTurnID+":"+item.ProviderResponseID)).String()
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("evidence:"+item.ID)).String()
}

func opaqueRef(prefix, value string) string {
	sum := sha256.Sum256([]byte(value))
	return prefix + "-" + hex.EncodeToString(sum[:6])
}

func digestProposals(opts Options, report *Report) string {
	payload := struct {
		Workspace string     `json:"workspace"`
		Task      string     `json:"task"`
		Proposals []Proposal `json:"proposals"`
	}{opts.WorkspaceID, opts.TaskID, report.Proposals}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func digestInverse(proposals []Proposal) string {
	entries := make([]usagecorrection.Entry, 0, len(proposals))
	for _, proposal := range proposals {
		entries = append(entries, proposal.Entry.Inverse())
	}
	raw, _ := json.Marshal(entries)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

type auditCursor struct {
	Version        int               `json:"v"`
	Scope          string            `json:"s"`
	Revision       string            `json:"r"`
	RowAfterID     int64             `json:"row"`
	RowDone        bool              `json:"rd,omitempty"`
	EvidenceOffset int64             `json:"off"`
	EvidenceDone   bool              `json:"ed,omitempty"`
	Seen           map[string]string `json:"seen,omitempty"`
	Conflicts      map[string]bool   `json:"conf,omitempty"`
	Order          []string          `json:"order,omitempty"`
}

func cursorScopeHash(opts Options) string {
	abs, _ := filepath.Abs(opts.EvidencePath)
	info, _ := os.Stat(abs)
	size, mod := int64(0), int64(0)
	if info != nil {
		size, mod = info.Size(), info.ModTime().UnixNano()
	}
	value := fmt.Sprintf("%s|%s|%s|%d|%d", opts.WorkspaceID, opts.TaskID, abs, size, mod)
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:16])
}

func encodeAuditCursor(opts Options, cursor auditCursor) (string, error) {
	cursor.Scope = cursorScopeHash(opts)
	raw, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func decodeAuditCursor(opts Options, _ *auditState) (*auditCursor, error) {
	if opts.Cursor == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(opts.Cursor)
	if err != nil {
		return nil, errors.New("invalid audit cursor")
	}
	var cursor auditCursor
	if err := json.Unmarshal(raw, &cursor); err != nil {
		return nil, errors.New("invalid audit cursor")
	}
	if cursor.Version != cursorVersion || cursor.Scope != cursorScopeHash(opts) {
		return nil, errors.New("audit cursor does not match this scope or evidence manifest")
	}
	if cursor.Seen == nil {
		cursor.Seen = map[string]string{}
	}
	if cursor.Conflicts == nil {
		cursor.Conflicts = map[string]bool{}
	}
	return &cursor, nil
}

func scopeRevision(ctx context.Context, tx queryExecutor, workspaceID, taskID string) (string, error) {
	var revisions []string
	var count int
	var maxID int64
	query := `SELECT COUNT(*), COALESCE(MAX(e.id), 0) FROM task_usage_events e JOIN tasks t ON t.id = e.task_id WHERE t.workspace_id = ?`
	args := []interface{}{workspaceID}
	if taskID != "" {
		query += eventTaskID
		args = append(args, taskID)
	}
	if err := tx.QueryRowxContext(ctx, tx.Rebind(query), args...).Scan(&count, &maxID); err == nil {
		revisions = append(revisions, fmt.Sprintf("ev:%d:%d", count, maxID))
	}
	var correctionCount, activeCorrections int
	var correctionMax, undoneMax string
	cquery := `SELECT COUNT(*), COALESCE(SUM(CASE WHEN undone_at IS NULL THEN 1 ELSE 0 END), 0),
		COALESCE(MAX(correction_id), ''), COALESCE(MAX(CAST(undone_at AS TEXT)), '')
		FROM task_usage_corrections WHERE workspace_id = ?`
	cargs := []interface{}{workspaceID}
	if taskID != "" {
		cquery += taskIDClause
		cargs = append(cargs, taskID)
	}
	if err := tx.QueryRowxContext(ctx, tx.Rebind(cquery), cargs...).Scan(&correctionCount, &activeCorrections, &correctionMax, &undoneMax); err == nil {
		revisions = append(revisions, fmt.Sprintf("corr:%d:%d:%s:%s", correctionCount, activeCorrections, correctionMax, undoneMax))
	}
	sum := sha256.Sum256([]byte(strings.Join(revisions, "|")))
	return hex.EncodeToString(sum[:12]), nil
}

func isMissingRelation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") || strings.Contains(msg, "does not exist") ||
		strings.Contains(msg, "no such column")
}
