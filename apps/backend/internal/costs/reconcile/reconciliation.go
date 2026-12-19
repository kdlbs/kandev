// Package reconcile implements the bounded, read-only audit and explicitly
// approved reversible repair coordinator for historical usage.
package reconcile

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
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
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/common/usagecorrection"
)

const (
	defaultLimit    = 100
	defaultMaxBytes = 1 << 20
	maxLimit        = 500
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

// Report is the opaque-reference operational result.
type Report struct {
	Action         string     `json:"action"`
	Scope          string     `json:"scope"`
	WorkspaceRef   string     `json:"workspace_ref"`
	TaskRef        string     `json:"task_ref,omitempty"`
	RowsVisited    int        `json:"rows_visited"`
	BytesVisited   int64      `json:"bytes_visited"`
	ElapsedMS      int64      `json:"elapsed_ms"`
	Cursor         string     `json:"cursor,omitempty"`
	Incomplete     bool       `json:"incomplete"`
	Proposals      []Proposal `json:"proposals"`
	Rejected       []Rejected `json:"rejected"`
	Digest         string     `json:"digest,omitempty"`
	InverseDigest  string     `json:"inverse_digest,omitempty"`
	ReceiptID      string     `json:"receipt_id,omitempty"`
	AppliedCount   int        `json:"applied_count"`
	Idempotent     bool       `json:"idempotent,omitempty"`
	BackupVerified bool       `json:"backup_verified,omitempty"`
	ReadOnly       bool       `json:"read_only"`
	TaskRows       int        `json:"task_rows"`
	TaskCostSum    int64      `json:"task_cost_sum_subcents"`
	OfficeCostSum  int64      `json:"office_cost_sum_subcents,omitempty"`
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
	cursor       string
	incomplete   bool
	rejected     []Rejected
}

// RunAudit executes the bounded read-only audit and dry-run report.
func RunAudit(ctx context.Context, opts Options, write bool) (*Report, error) {
	if err := validateBaseOptions(opts, write); err != nil {
		return nil, err
	}
	start := time.Now()
	if opts.Now != nil {
		start = opts.Now()
	}
	db, tx, closeFn, err := openScoped(ctx, opts.DBPath, !write)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	report := &Report{Action: "audit", Scope: opaqueRef("scope", opts.WorkspaceID+"|"+opts.TaskID),
		WorkspaceRef: opaqueRef("ws", opts.WorkspaceID), TaskRef: opaqueRef("task", opts.TaskID),
		Proposals: []Proposal{}, Rejected: []Rejected{}, ReadOnly: true}
	if opts.TaskID == "" {
		report.TaskRef = ""
	}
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
		if err := verifyBackup(opts.BackupPath); err != nil {
			return err
		}
	}
	return nil
}

func verifyBackup(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("backup not verified: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("backup must be a non-empty regular file copied before apply")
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
	return "file:" + abs + "?_fk=1&_busy_timeout=5000", nil
}

func openScoped(ctx context.Context, dbPath string, readOnly bool) (*sqlx.DB, *sqlx.Tx, func(), error) {
	driver := "sqlite3"
	dsn := dbPath
	if strings.HasPrefix(dbPath, "postgres://") || strings.HasPrefix(dbPath, "postgresql://") {
		driver = "pgx"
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
	if driver == "pgx" && readOnly {
		if _, err := raw.ExecContext(ctx, "SET default_transaction_read_only = on"); err != nil {
			_ = raw.Close()
			return nil, nil, nil, err
		}
	}
	db := sqlx.NewDb(raw, driver)
	tx, err := db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: readOnly && driver != "sqlite3"})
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

func runAuditOn(ctx context.Context, tx queryExecutor, driver string, opts Options, report *Report) error {
	limit := opts.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}
	state := &auditState{driver: driver, workspace: opts.WorkspaceID, taskID: opts.TaskID,
		limit: limit, maxBytes: maxBytes, cursor: opts.Cursor}
	if err := loadPriorCorrections(ctx, tx, state); err != nil {
		return err
	}
	items, evidenceBytes, evidenceIncomplete, err := readEvidence(opts.EvidencePath, maxBytes, opts.WorkspaceID, opts.TaskID)
	if err != nil {
		return err
	}
	state.bytesVisited += evidenceBytes
	if evidenceIncomplete {
		state.incomplete = true
		state.rejected = append(state.rejected, Rejected{Ref: opaqueRef("evidence", opts.EvidencePath), Reason: "evidence_byte_limit"})
	}
	rows, totalRows, taskCost, err := loadScopedTaskRows(ctx, tx, opts.WorkspaceID, opts.TaskID, limit, maxBytes, state)
	if err != nil {
		return err
	}
	accessible, err := loadAccessibleTaskIDs(ctx, tx, opts.WorkspaceID)
	if err != nil {
		return err
	}
	report.TaskRows = totalRows
	report.TaskCostSum = taskCost
	if officeCost, ok, err := loadOfficeCostSum(ctx, tx, opts.WorkspaceID, opts.TaskID); err == nil && ok {
		report.OfficeCostSum = officeCost
	}
	proposals, rejected, err := compareEvidence(state, items, rows, accessible, limit)
	if err != nil {
		return err
	}
	report.Proposals = proposals
	report.Rejected = append(report.Rejected, state.rejected...)
	report.Rejected = append(report.Rejected, rejected...)
	report.RowsVisited = state.rowsVisited
	report.BytesVisited = state.bytesVisited
	report.Cursor = state.cursor
	report.Incomplete = state.incomplete
	return nil
}

func loadPriorCorrections(ctx context.Context, tx queryExecutor, state *auditState) error {
	query := `SELECT payload FROM task_usage_corrections WHERE workspace_id = ? AND undone_at IS NULL`
	args := []interface{}{state.workspace}
	if state.taskID != "" {
		query += ` AND task_id = ?`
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

func loadScopedTaskRows(ctx context.Context, tx queryExecutor, workspaceID, taskID string, limit, maxBytes int, state *auditState) ([]rawUsageRow, int, int64, error) {
	query := `SELECT e.usage_event_id, e.task_id, COALESCE(e.session_id, ''), COALESCE(e.turn_id, ''),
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
		query += ` AND e.task_id = ?`
		args = append(args, taskID)
	}
	query += ` ORDER BY e.id ASC`
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		if isMissingRelation(err) {
			return nil, 0, 0, nil
		}
		return nil, 0, 0, err
	}
	defer func() { _ = rows.Close() }()
	offset := decodeCursor(state.cursor)
	out := make([]rawUsageRow, 0)
	total := 0
	var sum int64
	for rows.Next() {
		var row rawUsageRow
		if err := rows.Scan(&row.UsageEventID, &row.TaskID, &row.SessionID, &row.TurnID,
			&row.AgentProfileID, &row.AgentType, &row.Model, &row.Provider,
			&row.ProviderThreadID, &row.ProviderTurnID, &row.ProviderResponseID,
			&row.NativeScope, &row.MeasurementSource, &row.UsageCompleteness,
			&row.CostSource, &row.PricingCatalogVersion, &row.TokensIn, &row.TokensCachedRead,
			&row.TokensCachedWrite, &row.TokensOut, &row.TokensOutPresent, &row.TokensTotal,
			&row.CostSubcents, &row.OccurredAt); err != nil {
			return nil, 0, 0, err
		}
		total++
		sum += row.CostSubcents
		if total <= offset {
			continue
		}
		rowBytes := int64(len(row.UsageEventID) + len(row.TaskID) + len(row.SessionID) + len(row.TurnID) + 256)
		if len(out) >= limit || state.bytesVisited+rowBytes > int64(maxBytes) {
			state.incomplete = true
			state.cursor = encodeCursor(offset + len(out))
			continue
		}
		state.rowsVisited++
		state.bytesVisited += rowBytes
		out = append(out, row)
	}
	return out, total, sum, rows.Err()
}

func loadOfficeCostSum(ctx context.Context, tx queryExecutor, workspaceID, taskID string) (int64, bool, error) {
	query := `SELECT COALESCE(SUM(e.cost_subcents), 0) FROM office_cost_events e JOIN tasks t ON t.id = e.task_id WHERE t.workspace_id = ?`
	args := []interface{}{workspaceID}
	if taskID != "" {
		query += ` AND e.task_id = ?`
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

func readEvidence(path string, maxBytes int, workspaceID, taskID string) ([]EvidenceItem, int64, bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, false, fmt.Errorf("stat evidence: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, 0, false, errors.New("evidence must be a regular manifest file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, false, err
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 64*1024)
	var items []EvidenceItem
	var bytesRead int64
	incomplete := false
	for scanner.Scan() {
		line := scanner.Bytes()
		bytesRead += int64(len(line)) + 1
		if bytesRead > int64(maxBytes) {
			incomplete = true
			break
		}
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		var item EvidenceItem
		if err := json.Unmarshal(line, &item); err != nil {
			continue
		}
		if item.WorkspaceID != "" && item.WorkspaceID != workspaceID {
			continue
		}
		if item.TaskID != "" && taskID != "" && item.TaskID != taskID {
			continue
		}
		items = append(items, item)
	}
	if err := scanner.Err(); err != nil {
		return nil, bytesRead, incomplete, err
	}
	return items, bytesRead, incomplete, nil
}

func effectiveValues(state *auditState, row *rawUsageRow) Values {
	values := Values{
		TokensIn: row.TokensIn, TokensCachedRead: row.TokensCachedRead,
		TokensCachedWrite: row.TokensCachedWrite, TokensOut: row.TokensOut,
		TokensTotal: row.TokensTotal, CostSubcents: row.CostSubcents,
	}
	for _, entry := range state.entries {
		if entry.TargetEventID != row.UsageEventID || entry.Kind != "adjust" {
			continue
		}
		delta := entry.Delta()
		values.TokensIn += delta.TokensIn
		values.TokensCachedRead += delta.TokensCachedRead
		values.TokensCachedWrite += delta.TokensCachedWrite
		values.TokensOut += delta.TokensOut
		values.TokensTotal += delta.TokensTotal
		values.CostSubcents += delta.CostSubcents
	}
	return values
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

//nolint:gocognit,cyclop,funlen // Evidence comparison keeps scope, binding, completeness, and idempotency checks explicit.
func compareEvidence(state *auditState, items []EvidenceItem, rows []rawUsageRow, accessible map[string]bool, limit int) ([]Proposal, []Rejected, error) {
	proposals := make([]Proposal, 0)
	rejected := make([]Rejected, 0)
	byID := make(map[string]*rawUsageRow, len(rows))
	byProvider := make(map[string][]*rawUsageRow)
	for i := range rows {
		row := &rows[i]
		byID[row.UsageEventID] = row
		if row.ProviderThreadID != "" && row.ProviderTurnID != "" {
			key := row.ProviderThreadID + "\x00" + row.ProviderTurnID + "\x00" + row.ProviderResponseID
			byProvider[key] = append(byProvider[key], row)
		}
	}
	existingTargets := make(map[string]bool)
	for _, entry := range state.entries {
		existingTargets[entry.TargetEventID] = true
	}
	for index, item := range items {
		if len(proposals) >= limit {
			state.incomplete = true
			break
		}
		ref := opaqueRef("evidence", fmt.Sprintf("%d:%s:%s", index, item.ID, item.TargetEventID))
		if item.Coverage != "" && item.Coverage != "complete" {
			rejected = append(rejected, Rejected{Ref: ref, Reason: "incomplete_coverage"})
			continue
		}
		values, ok := evidenceValues(item)
		if !ok {
			rejected = append(rejected, Rejected{Ref: ref, Reason: "incomplete_evidence"})
			continue
		}
		row, matchCount := matchEvidenceRow(item, byID, byProvider)
		if matchCount > 1 {
			rejected = append(rejected, Rejected{Ref: ref, Reason: "ambiguous_identity"})
			continue
		}
		if row != nil {
			target := row.UsageEventID
			if existingTargets[target] {
				continue
			}
			effective := effectiveValues(state, row)
			if effective == values {
				continue
			}
			after := values
			entry := buildEntry(item, "adjust", target, effective, after)
			entry.EvidenceRef = ref
			entry.OccurredAt = row.OccurredAt
			proposals = append(proposals, Proposal{Ref: opaqueRef("event", target), Kind: "adjust",
				Reason: "proved_evidence_difference", Coverage: "complete", Before: effective, After: after,
				OccurredAt: row.OccurredAt, Entry: entry})
			existingTargets[target] = true
			continue
		}
		if err := validateMissingEvidence(item); err != nil {
			rejected = append(rejected, Rejected{Ref: ref, Reason: err.Error()})
			continue
		}
		if !accessible[item.TaskID] {
			rejected = append(rejected, Rejected{Ref: ref, Reason: "inaccessible_or_erased"})
			continue
		}
		target := item.TargetEventID
		if target == "" {
			target = stableEvidenceEventID(item)
		}
		if existingTargets[target] {
			continue
		}
		entry := buildEntry(item, "add", target, Values{}, values)
		entry.EvidenceRef = ref
		entry.OccurredAt = parseEvidenceTime(item.OccurredAt)
		proposals = append(proposals, Proposal{Ref: opaqueRef("event", target), Kind: "add",
			Reason: "missing_proved_contribution", Coverage: "complete", Before: Values{}, After: values,
			OccurredAt: entry.OccurredAt, Entry: entry})
		existingTargets[target] = true
	}
	sort.Slice(proposals, func(i, j int) bool { return proposals[i].Ref < proposals[j].Ref })
	return proposals, rejected, nil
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

func matchEvidenceRow(item EvidenceItem, byID map[string]*rawUsageRow, byProvider map[string][]*rawUsageRow) (*rawUsageRow, int) {
	if item.TargetEventID != "" {
		if row, ok := byID[item.TargetEventID]; ok {
			return row, 1
		}
	}
	if item.ProviderThreadID != "" && item.ProviderTurnID != "" && item.ProviderResponseID != "" {
		list := byProvider[item.ProviderThreadID+"\x00"+item.ProviderTurnID+"\x00"+item.ProviderResponseID]
		if len(list) == 1 {
			return list[0], 1
		}
		return nil, len(list)
	}
	return nil, 0
}

func validateMissingEvidence(item EvidenceItem) error {
	if item.ID == "" && item.ProviderResponseID == "" {
		return errors.New("unbound_identity")
	}
	if item.TaskID == "" || item.SessionID == "" {
		return errors.New("missing_owner")
	}
	if item.CostSource == "" {
		return errors.New("missing_pricing_evidence")
	}
	if parseEvidenceTime(item.OccurredAt).IsZero() {
		return errors.New("missing_occurrence")
	}
	return nil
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
		return uuid.NewSHA1(uuid.NameSpaceOID, []byte("evidence:"+item.ProviderThreadID+":"+item.ProviderTurnID+":"+item.ProviderResponseID)).String()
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

func encodeCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("offset:%d", offset)))
}

func decodeCursor(cursor string) int {
	if cursor == "" {
		return 0
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0
	}
	var offset int
	if _, err := fmt.Sscanf(string(raw), "offset:%d", &offset); err != nil || offset < 0 {
		return 0
	}
	return offset
}

func isMissingRelation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") || strings.Contains(msg, "does not exist") ||
		strings.Contains(msg, "no such column")
}
