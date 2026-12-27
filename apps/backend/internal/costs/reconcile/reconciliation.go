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
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/common/costs"
	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/db/dialect"
)

const (
	defaultLimit                        = 100
	defaultMaxBytes                     = 1 << 20
	maxLimit                            = 500
	maxEvidenceLine                     = 64 * 1024
	cursorVersion                       = 4
	entryKindAdd                        = "add"
	entryKindAdjust                     = "adjust"
	entryKindMove                       = "move"
	statusMatch                         = "match"
	statusMismatch                      = "mismatch"
	coverageComplete                    = "complete"
	lookupFailed                        = "lookup_failed"
	missingOwner                        = "missing_owner"
	unverifiedProviderProof             = "unverified_provider_proof"
	unprovedTokenChange                 = "unproved_token_change"
	measurementSourceResponse           = "response"
	measurementSourceFallback           = "turn_fallback"
	reasonInaccessibleErased            = "inaccessible_or_erased"
	reasonIncompleteEvidence            = "incomplete_evidence"
	measurementSourceHistoricalBoundary = "historical_boundary"
	unverifiedLegacyBinding             = "unverified_legacy_binding"
	unverifiedDestinationBinding        = "unverified_destination_binding"
	driverPostgres                      = "pgx"
	taskIDClause                        = " AND task_id = ?"
	eventTaskID                         = " AND e.task_id = ?"
)

// Options is the explicit operator scope. Nothing defaults to a running
// instance path or ambient database.
type Options struct {
	DBPath             string
	WorkspaceID        string
	TaskID             string
	EvidencePath       string
	Cursor             string
	Limit              int
	MaxBytes           int
	DryRun             bool
	ApplyDigest        string
	BackupPath         string
	ReceiptID          string
	Now                func() time.Time
	RetainedCorrection func(context.Context, *sqlx.DB, *sqlx.Tx, string, usagecorrection.Entry, bool) error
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
	ProviderAccountID     string `json:"provider_account_id,omitempty"`
	ProviderEpoch         string `json:"provider_epoch,omitempty"`
	UsageBindingID        string `json:"usage_binding_id,omitempty"`
	CostCurrency          string `json:"cost_currency,omitempty"`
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
	SourceTaskID          string `json:"source_task_id,omitempty"`
	SourceSessionID       string `json:"source_session_id,omitempty"`
	SourceTurnID          string `json:"source_turn_id,omitempty"`

	// Derivation proof binds amounts to validated provider source evidence.
	// A caller-supplied final value without one of these derivations is
	// rejected before any proposal is created.
	Derivation                       string `json:"derivation,omitempty"`
	ProviderCumulativeBeforeSubcents *int64 `json:"provider_cumulative_before_subcents,omitempty"`
	ProviderCumulativeAfterSubcents  *int64 `json:"provider_cumulative_after_subcents,omitempty"`
	RateInputPerMillion              *int64 `json:"rate_input_per_million,omitempty"`
	RateCachedReadPerMillion         *int64 `json:"rate_cached_read_per_million,omitempty"`
	RateCachedWritePerMillion        *int64 `json:"rate_cached_write_per_million,omitempty"`
	RateOutputPerMillion             *int64 `json:"rate_output_per_million,omitempty"`

	// Independent token component derivation. A monetary derivation proves
	// only the cost dimension; changing token components needs this separate
	// provider cumulative before/after token evidence.
	TokenDerivation      string           `json:"token_derivation,omitempty"`
	ProviderTokensBefore *TokenComponents `json:"provider_tokens_before,omitempty"`
	ProviderTokensAfter  *TokenComponents `json:"provider_tokens_after,omitempty"`
}

// TokenComponents is the allow-listed provider cumulative token breakdown used
// by independent token-dimension derivation proofs.
type TokenComponents struct {
	TokensIn          int64 `json:"tokens_in"`
	TokensCachedRead  int64 `json:"tokens_cached_read"`
	TokensCachedWrite int64 `json:"tokens_cached_write"`
	TokensOut         int64 `json:"tokens_out"`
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
	Action          string       `json:"action"`
	Scope           string       `json:"scope"`
	WorkspaceRef    string       `json:"workspace_ref"`
	TaskRef         string       `json:"task_ref,omitempty"`
	RowsVisited     int          `json:"rows_visited"`
	BytesVisited    int64        `json:"bytes_visited"`
	ElapsedMS       int64        `json:"elapsed_ms"`
	Cursor          string       `json:"cursor,omitempty"`
	Incomplete      bool         `json:"incomplete"`
	Proposals       []Proposal   `json:"proposals"`
	Rejected        []Rejected   `json:"rejected"`
	Comparisons     []Comparison `json:"comparisons,omitempty"`
	Digest          string       `json:"digest,omitempty"`
	InverseDigest   string       `json:"inverse_digest,omitempty"`
	ReceiptID       string       `json:"receipt_id,omitempty"`
	AppliedCount    int          `json:"applied_count"`
	Idempotent      bool         `json:"idempotent,omitempty"`
	BackupVerified  bool         `json:"backup_verified,omitempty"`
	ReadOnly        bool         `json:"read_only"`
	TaskRows        int          `json:"task_rows"`
	TaskCostSum     int64        `json:"task_cost_sum_subcents"`
	OfficeCostSum   int64        `json:"office_cost_sum_subcents,omitempty"`
	blocked         bool
	blockReasons    []string
	ComparisonBlock string `json:"blocking_comparison,omitempty"`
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
	filter       evidenceFilter
	stubs        []cursorProposal
	targeted     map[int64]bool
	claims       []cumulativeClaim
}

const evidenceBloomBytes = 512

// evidenceFilter is a fixed-size, keyed-hash Bloom filter bound into the
// cursor. It detects duplicate and conflicting evidence groups across pages
// without serializing raw identity keys.
type evidenceFilter struct {
	Keys  [evidenceBloomBytes]byte
	Pairs [evidenceBloomBytes]byte
}

// cumulativeClaim records one opaque provider cumulative-money interval so
// overlapping or duplicate intervals for the same account/thread/epoch/currency
// can be rejected without retaining raw provider identifiers.
type cumulativeClaim struct {
	ScopeHash string `json:"s"`
	Before    int64  `json:"b"`
	After     int64  `json:"a"`
	KeyHash   string `json:"k"`
	Ref       string `json:"r"`
}

func bloomIndices(hash [32]byte) [3]uint32 {
	return [3]uint32{
		uint32(binary.BigEndian.Uint16(hash[0:2])) % (evidenceBloomBytes * 8),
		uint32(binary.BigEndian.Uint16(hash[2:4])) % (evidenceBloomBytes * 8),
		uint32(binary.BigEndian.Uint16(hash[4:6])) % (evidenceBloomBytes * 8),
	}
}

func bloomHas(table *[evidenceBloomBytes]byte, hash [32]byte) bool {
	for _, bit := range bloomIndices(hash) {
		if table[bit/8]&(1<<(bit%8)) == 0 {
			return false
		}
	}
	return true
}

func bloomAdd(table *[evidenceBloomBytes]byte, hash [32]byte) {
	for _, bit := range bloomIndices(hash) {
		table[bit/8] |= 1 << (bit % 8)
	}
}

type cursorProposal struct {
	Offset      int64  `json:"o"`
	RowID       int64  `json:"r,omitempty"`
	KeyHash     string `json:"k"`
	Kind        string `json:"t"`
	Reason      string `json:"why"`
	Coverage    string `json:"c"`
	Before      Values `json:"b"`
	After       Values `json:"a"`
	OccurredAt  int64  `json:"at,omitempty"`
	EvidenceRef string `json:"e"`
	TurnHash    string `json:"th,omitempty"`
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

// isPostgresDSN recognizes URLs and the keyword/value format used by the backend.
func isPostgresDSN(source string) bool {
	source = strings.TrimSpace(source)
	if strings.HasPrefix(source, "postgres://") || strings.HasPrefix(source, "postgresql://") {
		return true
	}
	key, _, ok := strings.Cut(source, "=")
	if !ok {
		return false
	}
	switch strings.TrimSpace(key) {
	case "host", "hostaddr", "port", "user", "password", "dbname", "database", "sslmode", "service":
		return true
	default:
		return false
	}
}

func openScoped(ctx context.Context, dbPath string, readOnly bool) (*sqlx.DB, *sqlx.Tx, func(), error) {
	driver := "sqlite3"
	dsn := dbPath
	if isPostgresDSN(dbPath) {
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
		limit: limit, maxBytes: maxBytes, prior: map[string]bool{}, targeted: map[int64]bool{}}
	if err := loadPriorCorrections(ctx, tx, state); err != nil {
		return err
	}
	cursor, err := decodeAuditCursor(opts)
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
	rowsAfter := int64(0)
	evidenceOffset := int64(0)
	evidenceDone := false
	rowDone := false
	if cursor != nil {
		rowsAfter = cursor.RowAfterID
		evidenceOffset = cursor.EvidenceOffset
		evidenceDone = cursor.EvidenceDone
		rowDone = cursor.RowDone
		state.filter = cursor.Filter()
		state.stubs = append(state.stubs, cursor.Proposals...)
		for _, stub := range state.stubs {
			if stub.RowID != 0 {
				state.targeted[stub.RowID] = true
			}
		}
		state.rejected = append(state.rejected, cursor.Rejected...)
		state.blocked = cursor.Blocked
		state.blockReasons = append(state.blockReasons, cursor.BlockReasons...)
		state.claims = append(state.claims, cursor.Claims...)
	}

	if !evidenceDone {
		next, done, err := streamEvidence(ctx, tx, opts, state, evidenceOffset, maxBytes)
		if err != nil {
			return err
		}
		evidenceOffset = next
		evidenceDone = done
	}
	rows, lastRowID, rowsExhausted, err := loadScopedTaskRows(ctx, tx, opts.WorkspaceID, opts.TaskID, rowsAfter, limit, maxBytes, state)
	if err != nil {
		return err
	}
	if !rowDone && rowsExhausted {
		rowDone = true
	}

	report.TaskRows = len(rows)
	for i := range rows {
		report.TaskCostSum += rows[i].CostSubcents
	}
	proposals, err := materializeProposalStubs(ctx, tx, opts, state.stubs)
	if err != nil {
		return err
	}
	report.Proposals = proposals
	report.Rejected = append([]Rejected{}, state.rejected...)
	report.RowsVisited = state.rowsVisited
	report.BytesVisited = state.bytesVisited
	report.Incomplete = state.incomplete
	report.blocked = state.blocked
	report.blockReasons = state.blockReasons
	report.Incomplete = report.Incomplete || !evidenceDone || !rowDone
	var comparisons comparisonCursor
	if cursor != nil {
		comparisons = cursor.Comparisons
	}
	if !report.Incomplete {
		if err := compareMaterializedState(ctx, tx, opts, state, report, &comparisons); err != nil {
			return err
		}
	}
	report.ComparisonBlock = comparisons.Block
	if report.Incomplete {
		cursorOut, err := encodeAuditCursor(opts, auditCursor{
			Version: cursorVersion, Scope: cursorScopeHash(opts), Revision: evidenceRevision,
			RowAfterID: lastRowID, RowDone: rowDone, EvidenceOffset: evidenceOffset,
			EvidenceDone: evidenceDone, SeenKeys: state.filter.Keys, SeenPairs: state.filter.Pairs,
			Proposals: state.stubs, Rejected: state.rejected,
			Blocked: state.blocked, BlockReasons: state.blockReasons, Claims: state.claims,
			Comparisons: comparisons,
		})
		if err != nil {
			return err
		}
		report.Cursor = cursorOut
	}
	return nil
}

//nolint:gocognit,cyclop,funlen // Streaming evidence tracks offset, conflicts, and byte/item caps in one bounded loop.
func streamEvidence(
	ctx context.Context, tx queryExecutor, opts Options, state *auditState, offset int64, maxBytes int,
) (int64, bool, error) {
	abs, err := filepath.Abs(opts.EvidencePath)
	if err != nil {
		return offset, false, err
	}
	file, err := os.Open(abs)
	if err != nil {
		return offset, false, fmt.Errorf("stat evidence: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return offset, false, err
	}
	if !info.Mode().IsRegular() {
		return offset, false, errors.New("evidence must be a regular manifest file")
	}
	if offset > info.Size() {
		return offset, false, errors.New("evidence cursor exceeds manifest size")
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return offset, false, err
	}
	reader := bufio.NewReaderSize(file, 32*1024)
	pos := offset
	processed := 0
	for {
		if err := ctx.Err(); err != nil {
			return pos, false, err
		}
		if processed >= state.limit {
			// There may be more manifest bytes; force continuation.
			state.incomplete = true
			return pos, false, nil
		}
		line, rawLen, tooLong, done, err := readEvidenceLine(reader)
		if err != nil {
			return pos, false, err
		}
		if done {
			return pos, true, nil
		}
		if state.bytesVisited+int64(rawLen) > int64(maxBytes) {
			state.incomplete = true
			return pos, false, nil
		}
		lineOffset := pos
		nextPos := pos + int64(rawLen)
		state.bytesVisited += int64(rawLen)
		if tooLong {
			ref := opaqueRef("evidence", fmt.Sprintf("offset:%d", lineOffset))
			state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: "malformed_evidence"})
			state.blocked = true
			state.blockReasons = append(state.blockReasons, "malformed_evidence")
			pos = nextPos
			processed++
			continue
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			pos = nextPos
			continue
		}
		processed++
		item, parseErr := parseEvidenceItem(trimmed)
		pos = nextPos
		if parseErr != nil {
			ref := opaqueRef("evidence", fmt.Sprintf("offset:%d", lineOffset))
			state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: parseErr.Error()})
			state.blocked = true
			state.blockReasons = append(state.blockReasons, parseErr.Error())
			continue
		}
		if item.WorkspaceID != "" && item.WorkspaceID != opts.WorkspaceID {
			continue
		}
		if item.TaskID != "" && opts.TaskID != "" && item.TaskID != opts.TaskID {
			// Explicit task scope still permits a move source inside this scope;
			// destination must stay inside opts.TaskID, so reject cross-scope moves.
			if item.SourceTaskID == "" || item.SourceTaskID != opts.TaskID {
				continue
			}
		}
		key, keyErr := evidenceGroupKey(item)
		if keyErr != nil {
			ref := opaqueRef("evidence", fmt.Sprintf("offset:%d:%s", lineOffset, item.ID))
			state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: keyErr.Error()})
			state.blocked = true
			state.blockReasons = append(state.blockReasons, keyErr.Error())
			continue
		}
		digest := evidenceDigest(item)
		keyHash := sha256.Sum256([]byte(key))
		pairHash := sha256.Sum256(append(append([]byte{}, keyHash[:]...), []byte(digest)...))
		if bloomHas(&state.filter.Pairs, pairHash) {
			continue
		}
		if bloomHas(&state.filter.Keys, keyHash) {
			keyRef := hex.EncodeToString(keyHash[:8])
			filtered := state.stubs[:0]
			for _, stub := range state.stubs {
				if stub.KeyHash != keyRef {
					filtered = append(filtered, stub)
				}
			}
			state.stubs = filtered
			ref := opaqueRef("evidence", key)
			state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: "conflicting_evidence"})
			state.blocked = true
			state.blockReasons = append(state.blockReasons, "conflicting_evidence")
			bloomAdd(&state.filter.Keys, keyHash)
			bloomAdd(&state.filter.Pairs, pairHash)
			continue
		}
		bloomAdd(&state.filter.Keys, keyHash)
		bloomAdd(&state.filter.Pairs, pairHash)
		if err := processEvidenceItem(ctx, tx, opts, state, item, lineOffset, hex.EncodeToString(keyHash[:8])); err != nil {
			return pos, false, err
		}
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

func cumulativeClaimFor(item EvidenceItem, keyHash, ref string) (cumulativeClaim, bool) {
	if item.Derivation != "cumulative" || item.CostSource != "provider_reported" ||
		item.Provider == "" ||
		item.ProviderCumulativeBeforeSubcents == nil || item.ProviderCumulativeAfterSubcents == nil {
		return cumulativeClaim{}, false
	}
	before, after := *item.ProviderCumulativeBeforeSubcents, *item.ProviderCumulativeAfterSubcents
	if before < 0 || after < before {
		return cumulativeClaim{}, false
	}
	currency := strings.TrimSpace(item.CostCurrency)
	if currency == "" {
		currency = "USD"
	}
	material := strings.Join([]string{
		item.Provider, item.ProviderAccountID, item.ProviderEpoch, item.ProviderThreadID, currency,
	}, "\x00")
	sum := sha256.Sum256([]byte(material))
	return cumulativeClaim{
		ScopeHash: hex.EncodeToString(sum[:12]), Before: before, After: after,
		KeyHash: keyHash, Ref: ref,
	}, true
}

func appendRejectedOnce(state *auditState, ref, reason string) {
	for _, existing := range state.rejected {
		if existing.Ref == ref && existing.Reason == reason {
			return
		}
	}
	state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: reason})
}

func registerCumulativeClaim(state *auditState, item EvidenceItem, keyHash, ref string) bool {
	claim, ok := cumulativeClaimFor(item, keyHash, ref)
	if !ok {
		return true
	}
	for _, previous := range state.claims {
		if previous.ScopeHash != claim.ScopeHash {
			continue
		}
		if claim.Before < previous.After && previous.Before < claim.After {
			appendRejectedOnce(state, ref, "overlapping_cumulative_evidence")
			appendRejectedOnce(state, previous.Ref, "overlapping_cumulative_evidence")
			filtered := state.stubs[:0]
			for _, stub := range state.stubs {
				if stub.KeyHash != previous.KeyHash {
					filtered = append(filtered, stub)
				}
			}
			state.stubs = filtered
			state.blocked = true
			if !slices.Contains(state.blockReasons, "overlapping_cumulative_evidence") {
				state.blockReasons = append(state.blockReasons, "overlapping_cumulative_evidence")
			}
			state.claims = append(state.claims, claim)
			return false
		}
	}
	state.claims = append(state.claims, claim)
	return true
}

// processEvidenceItem validates one manifest record against current ledger
// state and appends an opaque proposal stub (never raw identifiers) to state.
//
//nolint:gocognit,cyclop,funlen,nestif // One evidence group validates ownership, proof, binding, and amounts in order.
func processEvidenceItem(
	ctx context.Context, tx queryExecutor, opts Options, state *auditState, item EvidenceItem,
	lineOffset int64, keyHash string,
) error {
	ref := opaqueRef("evidence", fmt.Sprintf("%s:%s:%s", item.ID, item.TargetEventID, keyHash))
	if item.Coverage != "" && item.Coverage != coverageComplete {
		state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: "incomplete_coverage"})
		return nil
	}
	values, ok := evidenceValues(item)
	if !ok {
		state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: reasonIncompleteEvidence})
		return nil
	}
	row, matchErr := lookupEvidenceTarget(ctx, tx, state, item)
	if matchErr != "" {
		state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: matchErr})
		if isBlockingEvidenceReason(matchErr) {
			state.blocked = true
			state.blockReasons = append(state.blockReasons, matchErr)
		}
		return nil
	}
	if row != nil {
		if state.targeted[row.rowID] {
			appendRejectedOnce(state, ref, "conflicting_evidence")
			state.blocked = true
			state.blockReasons = append(state.blockReasons, "conflicting_evidence")
			return nil
		}
		for _, entry := range state.entries {
			if entry.TargetEventID == row.UsageEventID {
				return nil
			}
		}
		moving := item.TaskID != row.TaskID || item.SessionID != row.SessionID
		if reason := validateAdjustEvidence(ctx, tx, state, item, row, values); reason != "" {
			state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: reason})
			if isBlockingEvidenceReason(reason) {
				state.blocked = true
				state.blockReasons = append(state.blockReasons, reason)
			}
			return nil
		}
		effective := effectiveValues(state, row)
		stub := cursorProposal{Offset: lineOffset, RowID: row.rowID, KeyHash: keyHash,
			Coverage: coverageComplete, Before: effective, EvidenceRef: ref}
		if moving {
			if effective != values {
				state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: "unproved_move_amount"})
				state.blocked = true
				state.blockReasons = append(state.blockReasons, "unproved_move_amount")
				return nil
			}
			stub.Kind = entryKindMove
			stub.Reason = "proved_attribution_move"
			stub.After = effective
		} else {
			if effective == values {
				return nil
			}
			stub.Kind = entryKindAdjust
			stub.Reason = "proved_evidence_difference"
			stub.After = values
		}
		if !registerCumulativeClaim(state, item, keyHash, ref) {
			return nil
		}
		state.stubs = append(state.stubs, stub)
		state.targeted[row.rowID] = true
		return nil
	}
	if reason := validateAddEvidence(ctx, tx, state, item); reason != "" {
		state.rejected = append(state.rejected, Rejected{Ref: ref, Reason: reason})
		if isBlockingEvidenceReason(reason) {
			state.blocked = true
			state.blockReasons = append(state.blockReasons, reason)
		}
		return nil
	}
	target := item.TargetEventID
	if target == "" {
		target = stableEvidenceEventID(item)
	}
	proposed := buildEntry(item, entryKindAdd, target, Values{}, values)
	turnKey := proposed.AdditionTurnKey()
	turnHash := opaqueRef("turn", turnKey)
	for _, stub := range state.stubs {
		if stub.TurnHash == turnHash {
			appendRejectedOnce(state, ref, "overlapping_contribution")
			state.blocked = true
			state.blockReasons = append(state.blockReasons, "overlapping_contribution")
			return nil
		}
	}
	for _, entry := range state.entries {
		if entry.TargetEventID == target {
			return nil
		}
		if entry.Kind == entryKindAdd && entry.AdditionTurnKey() == turnKey {
			appendRejectedOnce(state, ref, "overlapping_contribution")
			state.blocked = true
			state.blockReasons = append(state.blockReasons, "overlapping_contribution")
			return nil
		}
	}
	if !registerCumulativeClaim(state, item, keyHash, ref) {
		return nil
	}
	occurred := parseEvidenceTime(item.OccurredAt)
	state.stubs = append(state.stubs, cursorProposal{
		Offset: lineOffset, KeyHash: keyHash, Kind: entryKindAdd,
		Reason: "missing_proved_contribution", Coverage: coverageComplete, After: values,
		OccurredAt: occurred.UnixNano(), EvidenceRef: ref, TurnHash: turnHash,
	})
	return nil
}

func materializeProposalStubs(ctx context.Context, tx queryExecutor, opts Options, stubs []cursorProposal) ([]Proposal, error) {
	proposals := make([]Proposal, 0, len(stubs))
	for _, stub := range stubs {
		item, err := readEvidenceItemAt(opts.EvidencePath, stub.Offset)
		if err != nil {
			return nil, errors.New("evidence manifest changed while paging audit")
		}
		var entry usagecorrection.Entry
		var ref string
		switch stub.Kind {
		case entryKindAdd:
			target := item.TargetEventID
			if target == "" {
				target = stableEvidenceEventID(item)
			}
			entry = buildEntry(item, entryKindAdd, target, Values{}, stub.After)
			entry.OccurredAt = time.Unix(0, stub.OccurredAt).UTC()
			entry.EvidenceRef = stub.EvidenceRef
			ref = opaqueRef("event", target)
		case entryKindAdjust:
			row, err := loadRowByID(ctx, tx, opts.WorkspaceID, stub.RowID)
			if err != nil {
				return nil, err
			}
			if row == nil {
				return nil, errors.New("reviewed target row changed while paging audit")
			}
			entry = buildEntry(item, entryKindAdjust, row.UsageEventID, stub.Before, stub.After)
			entry.OccurredAt = row.OccurredAt
			entry.EvidenceRef = stub.EvidenceRef
			ref = opaqueRef("event", row.UsageEventID)
		case entryKindMove:
			row, err := loadRowByID(ctx, tx, opts.WorkspaceID, stub.RowID)
			if err != nil {
				return nil, err
			}
			if row == nil {
				return nil, errors.New("reviewed move target changed while paging audit")
			}
			entry = buildEntry(item, entryKindMove, row.UsageEventID, stub.Before, stub.After)
			entry.SourceTaskID, entry.SourceSessionID = row.TaskID, row.SessionID
			entry.SourceTurnID = row.TurnID
			if entry.TurnID == "" {
				entry.TurnID = row.TurnID
			}
			if entry.AgentProfileID == "" {
				entry.AgentProfileID = row.AgentProfileID
			}
			entry.OccurredAt = row.OccurredAt
			entry.EvidenceRef = stub.EvidenceRef
			ref = opaqueRef("event", row.UsageEventID)
		default:
			continue
		}
		proposals = append(proposals, Proposal{Ref: ref, Kind: stub.Kind, Reason: stub.Reason,
			Coverage: stub.Coverage, Before: stub.Before, After: stub.After,
			OccurredAt: entry.OccurredAt, Entry: entry})
	}
	sort.Slice(proposals, func(i, j int) bool { return proposals[i].Ref < proposals[j].Ref })
	return proposals, nil
}

func readEvidenceItemAt(path string, offset int64) (EvidenceItem, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return EvidenceItem{}, err
	}
	file, err := os.Open(abs)
	if err != nil {
		return EvidenceItem{}, err
	}
	defer func() { _ = file.Close() }()
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return EvidenceItem{}, err
	}
	line, _, tooLong, done, err := readEvidenceLine(bufio.NewReaderSize(file, 32*1024))
	if err != nil || tooLong || done {
		return EvidenceItem{}, errors.New("invalid evidence offset")
	}
	return parseEvidenceItem(bytes.TrimSpace(line))
}

func isBlockingEvidenceReason(reason string) bool {
	switch reason {
	case "conflicting_evidence", "malformed_evidence", "ownership_mismatch", "ambiguous_identity",
		"overlapping_contribution", "conflicting_existing_contribution", "identity_conflict",
		unverifiedProviderProof, reasonInaccessibleErased, "erased_scope", missingOwner,
		"invalid_occurred_at", "missing_occurrence", "unproved_move_amount", "missing_pricing_evidence",
		unprovedTokenChange, "overlapping_cumulative_evidence", "unverified_destination_binding", unverifiedLegacyBinding:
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

//nolint:cyclop,gocognit,nestif // Adjustment validation compares owner, attribution, provider proof, and occurrence fields.
func validateAdjustEvidence(ctx context.Context, tx queryExecutor, state *auditState, item EvidenceItem, row *rawUsageRow, values Values) string {
	if item.TaskID == "" || item.SessionID == "" {
		return missingOwner
	}
	if state.taskID != "" && item.TaskID != state.taskID {
		return "ownership_mismatch"
	}
	if item.TaskID != row.TaskID || item.SessionID != row.SessionID {
		if reason := validateEvidenceMove(ctx, tx, state, item, row); reason != "" {
			return reason
		}
	}
	owned, err := sessionOwnedByTask(ctx, tx, state.workspace, row.TaskID, row.SessionID)
	if err != nil {
		return lookupFailed
	}
	if !owned {
		return "ownership_mismatch"
	}
	if item.TurnID != "" && item.TurnID != row.TurnID || item.AgentProfileID != "" && item.AgentProfileID != row.AgentProfileID ||
		item.AgentType != "" && item.AgentType != row.AgentType || item.Provider != "" && item.Provider != row.Provider ||
		item.Model != "" && item.Model != row.Model {
		return "ownership_mismatch"
	}
	if reason := validateAdjustProviderIdentity(item, row); reason != "" {
		return reason
	}
	if item.PricingCatalogVersion != "" && item.PricingCatalogVersion != row.PricingCatalogVersion {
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
	if item.UsageBindingID != "" && item.UsageBindingID != row.UsageBindingID {
		return "ownership_mismatch"
	}
	if values == (Values{}) {
		return reasonIncompleteEvidence
	}
	effective := effectiveValues(state, row)
	if !tokenValuesEqual(effective, values) || item.TokenDerivation != "" {
		if reason := validateTokenDerivation(item, values); reason != "" {
			return reason
		}
	}
	return validateEvidenceProof(ctx, tx, state.workspace, item, row.TaskID, row.SessionID, row.TurnID, values)
}

func validateAdjustProviderIdentity(item EvidenceItem, row *rawUsageRow) string {
	if item.MeasurementSource == measurementSourceHistoricalBoundary {
		// Historical boundaries use the existing execution binding.
		if item.ProviderThreadID != "" || item.ProviderTurnID != "" || item.ProviderResponseID != "" || item.NativeScope != "" {
			return unverifiedProviderProof
		}
		if row.ProviderResponseID != "" {
			return "ownership_mismatch"
		}
		return ""
	}
	if !optionalEvidenceMatches(item.ProviderThreadID, row.ProviderThreadID) ||
		!optionalEvidenceMatches(item.ProviderTurnID, row.ProviderTurnID) ||
		!optionalEvidenceMatches(item.ProviderResponseID, row.ProviderResponseID) ||
		!optionalEvidenceMatches(item.NativeScope, row.NativeScope) ||
		!optionalEvidenceMatches(item.MeasurementSource, row.MeasurementSource) ||
		!optionalEvidenceMatches(item.UsageCompleteness, row.UsageCompleteness) {
		return "ownership_mismatch"
	}
	return ""
}

func optionalEvidenceMatches(reported, stored string) bool {
	return reported == "" || reported == stored
}

func validateEvidenceMove(ctx context.Context, tx queryExecutor, state *auditState, item EvidenceItem, row *rawUsageRow) string {
	// Attribution move: source is the existing row, destination must be a
	// verified task/session in the same workspace.
	if item.SourceTaskID != "" && item.SourceTaskID != row.TaskID {
		return "ownership_mismatch"
	}
	if item.SourceSessionID != "" && item.SourceSessionID != row.SessionID {
		return "ownership_mismatch"
	}
	destTaskExists, err := taskExistsInWorkspace(ctx, tx, state.workspace, item.TaskID)
	if err != nil {
		return lookupFailed
	}
	if !destTaskExists {
		return reasonInaccessibleErased
	}
	destOwned, err := sessionOwnedByTask(ctx, tx, state.workspace, item.TaskID, item.SessionID)
	if err != nil {
		return lookupFailed
	}
	if !destOwned {
		return "ownership_mismatch"
	}
	if state.taskID != "" && row.TaskID != state.taskID {
		return "ownership_mismatch"
	}
	if reason := validateDestinationTurnBinding(ctx, tx, state.workspace, item, item.TaskID, item.SessionID, item.TurnID); reason != "" {
		return reason
	}
	return ""
}

// validateAddEvidence enforces ownership, provider proof, coverage, and pricing evidence.
//
//nolint:cyclop,gocognit // Addition validation keeps independent ownership, binding, and derivation gates explicit.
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
		return reasonInaccessibleErased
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
		item.CostSource == "" {
		return unverifiedProviderProof
	}
	if reason := validateAddProviderIdentity(item); reason != "" {
		return reason
	}
	if item.UsageCompleteness != coverageComplete && item.UsageCompleteness != "exact" && item.UsageCompleteness != "estimated" {
		return reasonIncompleteEvidence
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
	values, ok := evidenceValues(item)
	if !ok || values == (Values{}) {
		return reasonIncompleteEvidence
	}
	if item.TokenDerivation != "" || values.TokensIn != 0 || values.TokensCachedRead != 0 ||
		values.TokensCachedWrite != 0 || values.TokensOut != 0 {
		if reason := validateTokenDerivation(item, values); reason != "" {
			return reason
		}
	}
	return validateEvidenceProof(ctx, tx, state.workspace, item, item.TaskID, item.SessionID, item.TurnID, values)
}

func validateAddProviderIdentity(item EvidenceItem) string {
	if item.MeasurementSource == measurementSourceHistoricalBoundary {
		if item.UsageBindingID == "" {
			return unverifiedLegacyBinding
		}
		if item.ProviderThreadID != "" || item.ProviderTurnID != "" || item.ProviderResponseID != "" || item.NativeScope != "" {
			return unverifiedProviderProof
		}
		return ""
	}
	if item.ProviderThreadID == "" || item.ProviderTurnID == "" {
		return unverifiedProviderProof
	}
	switch item.MeasurementSource {
	case measurementSourceResponse:
		if item.ProviderResponseID != "" {
			return ""
		}
	case measurementSourceFallback:
		if item.ProviderResponseID == "" {
			return ""
		}
	}
	return unverifiedProviderProof
}

//nolint:cyclop // Provider proof validation checks identity, binding, and derivation in fixed ordered rules.
func validateEvidenceProof(
	ctx context.Context, tx queryExecutor, workspaceID string, item EvidenceItem,
	bindTaskID, bindSessionID, bindTurnID string, values Values,
) string {
	if item.Provider == "" || item.Model == "" || item.AgentType == "" {
		return unverifiedProviderProof
	}
	if item.MeasurementSource == measurementSourceResponse && item.ProviderResponseID == "" {
		return unverifiedProviderProof
	}
	if item.MeasurementSource == measurementSourceFallback && item.ProviderResponseID != "" {
		return unverifiedProviderProof
	}
	if item.MeasurementSource != measurementSourceResponse && item.MeasurementSource != measurementSourceFallback &&
		item.MeasurementSource != measurementSourceHistoricalBoundary {
		return unverifiedProviderProof
	}
	if bindTaskID == "" || bindSessionID == "" || bindTurnID == "" {
		return unverifiedProviderProof
	}
	if reason := verifyEvidenceBinding(ctx, tx, workspaceID, item, bindTaskID, bindSessionID, bindTurnID); reason != "" {
		return reason
	}
	if reason := validateEvidenceDerivation(item, values); reason != "" {
		return reason
	}
	return ""
}

func verifyEvidenceBinding(ctx context.Context, tx queryExecutor, workspaceID string, item EvidenceItem, taskID, sessionID, turnID string) string {
	if item.MeasurementSource == measurementSourceHistoricalBoundary {
		if item.ProviderThreadID != "" || item.ProviderTurnID != "" || item.ProviderResponseID != "" || item.NativeScope != "" {
			return unverifiedProviderProof
		}
		return verifyLegacyEvidenceBinding(ctx, tx, workspaceID, item, taskID, sessionID, turnID, unverifiedLegacyBinding)
	}
	if item.ProviderThreadID == "" || item.ProviderTurnID == "" {
		return unverifiedProviderProof
	}
	return verifyNativeEvidenceBinding(ctx, tx, item, taskID, sessionID, turnID)
}

func verifyLegacyEvidenceBinding(ctx context.Context, tx queryExecutor, workspaceID string, item EvidenceItem, taskID, sessionID, turnID, missingReason string) string {
	if item.UsageBindingID == "" {
		return missingReason
	}
	ok, err := legacyUsageBindingMatches(ctx, tx, workspaceID, taskID, sessionID, turnID, item.UsageBindingID)
	if err != nil {
		return lookupFailed
	}
	if !ok {
		return missingReason
	}
	return ""
}

func legacyUsageBindingMatches(ctx context.Context, tx queryExecutor, workspaceID, taskID, sessionID, turnID, usageBindingID string) (bool, error) {
	if workspaceID == "" || taskID == "" || sessionID == "" || turnID == "" || usageBindingID == "" {
		return false, nil
	}
	var stored string
	err := tx.GetContext(ctx, &stored, tx.Rebind(`
		SELECT COALESCE(ts.usage_binding_id, '')
		  FROM task_session_turns ts
		  JOIN tasks t ON t.id = ts.task_id
		 WHERE ts.id = ? AND ts.task_id = ? AND ts.task_session_id = ? AND t.workspace_id = ?`),
		turnID, taskID, sessionID, workspaceID)
	if errors.Is(err, sql.ErrNoRows) || isMissingRelation(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	stored = strings.TrimSpace(stored)
	if stored != "" {
		return stored == usageBindingID, nil
	}
	// Some legacy turns retain only the execution binding row rather than the
	// turn-side copy. Accept that existing authorized binding when it proves
	// the same workspace/task/session/turn; never accept a guessed id alone.
	exists, relErr := relationExists(ctx, tx, "usage_execution_bindings")
	if relErr != nil || !exists {
		return false, relErr
	}
	var count int
	if err := tx.GetContext(ctx, &count, tx.Rebind(`
		SELECT COUNT(*) FROM usage_execution_bindings
		 WHERE binding_id = ? AND workspace_id = ? AND task_id = ? AND session_id = ? AND turn_id = ?`),
		usageBindingID, workspaceID, taskID, sessionID, turnID); err != nil {
		if isMissingRelation(err) {
			return false, nil
		}
		return false, err
	}
	return count == 1, nil
}

func validateDestinationTurnBinding(ctx context.Context, tx queryExecutor, workspaceID string, item EvidenceItem, taskID, sessionID, turnID string) string {
	reason := verifyNativeEvidenceBinding(ctx, tx, item, taskID, sessionID, turnID)
	if reason != unverifiedProviderProof {
		return reason
	}
	return verifyLegacyEvidenceBinding(ctx, tx, workspaceID, item, taskID, sessionID, turnID, unverifiedDestinationBinding)
}

func verifyNativeEvidenceBinding(ctx context.Context, tx queryExecutor, item EvidenceItem, taskID, sessionID, turnID string) string {
	var bindingModel, bindingScope, bindingProfile, bindingResponse string
	err := tx.QueryRowxContext(ctx, tx.Rebind(`
		SELECT model, scope, agent_profile_id, provider_response_id
		  FROM task_usage_turn_bindings
		 WHERE task_id = ? AND session_id = ? AND turn_id = ?
		   AND provider_thread_id = ? AND provider_turn_id = ?
		 ORDER BY created_at ASC, binding_key ASC LIMIT 1`),
		taskID, sessionID, turnID, item.ProviderThreadID, item.ProviderTurnID).
		Scan(&bindingModel, &bindingScope, &bindingProfile, &bindingResponse)
	if isMissingRelation(err) || errors.Is(err, sql.ErrNoRows) {
		return unverifiedProviderProof
	}
	if err != nil {
		return lookupFailed
	}
	if !compatibleEvidence(bindingModel, item.Model) ||
		!compatibleEvidence(bindingScope, item.NativeScope) ||
		!compatibleEvidence(bindingProfile, item.AgentProfileID) ||
		!optionalEvidenceMatches(bindingResponse, item.ProviderResponseID) {
		return "ownership_mismatch"
	}
	return ""
}

func compatibleEvidence(stored, reported string) bool {
	return stored == "" || optionalEvidenceMatches(reported, stored)
}

func tokenValuesEqual(left, right Values) bool {
	return left.TokensIn == right.TokensIn && left.TokensCachedRead == right.TokensCachedRead &&
		left.TokensCachedWrite == right.TokensCachedWrite && left.TokensOut == right.TokensOut
}

func validateTokenDerivation(item EvidenceItem, values Values) string {
	if item.TokenDerivation != "cumulative" || item.ProviderTokensBefore == nil || item.ProviderTokensAfter == nil {
		return unprovedTokenChange
	}
	before, after := *item.ProviderTokensBefore, *item.ProviderTokensAfter
	components := [][2]int64{
		{before.TokensIn, after.TokensIn}, {before.TokensCachedRead, after.TokensCachedRead},
		{before.TokensCachedWrite, after.TokensCachedWrite}, {before.TokensOut, after.TokensOut},
	}
	var deltas [4]int64
	for index, pair := range components {
		if pair[0] < 0 || pair[1] < pair[0] {
			return unprovedTokenChange
		}
		deltas[index] = pair[1] - pair[0]
	}
	if deltas[0] != values.TokensIn || deltas[1] != values.TokensCachedRead ||
		deltas[2] != values.TokensCachedWrite || deltas[3] != values.TokensOut {
		return unprovedTokenChange
	}
	return ""
}

//nolint:cyclop // Derivation validates cumulative or catalog-rate evidence with checked arithmetic.
func validateEvidenceDerivation(item EvidenceItem, values Values) string {
	switch item.CostSource {
	case "unpriced":
		if values.CostSubcents != 0 {
			return unverifiedProviderProof
		}
		return ""
	case "provider_reported":
		if item.ProviderCumulativeBeforeSubcents == nil || item.ProviderCumulativeAfterSubcents == nil {
			return unverifiedProviderProof
		}
		before, after := *item.ProviderCumulativeBeforeSubcents, *item.ProviderCumulativeAfterSubcents
		if before < 0 || after < before || after-before != values.CostSubcents {
			return unverifiedProviderProof
		}
		return ""
	case "models_dev_list":
		if item.PricingCatalogVersion == "" || item.RateInputPerMillion == nil ||
			item.RateCachedReadPerMillion == nil || item.RateCachedWritePerMillion == nil ||
			item.RateOutputPerMillion == nil {
			return unverifiedProviderProof
		}
		rates := []int64{*item.RateInputPerMillion, *item.RateCachedReadPerMillion,
			*item.RateCachedWritePerMillion, *item.RateOutputPerMillion}
		for _, rate := range rates {
			if rate < 0 {
				return unverifiedProviderProof
			}
		}
		derived, ok := costs.CalculateCostSubcentsChecked(values.TokensIn, values.TokensCachedRead,
			values.TokensCachedWrite, values.TokensOut, costs.ModelPricing{
				InputPerMillion: rates[0], CachedReadPerMillion: rates[1],
				CachedWritePerMillion: rates[2], OutputPerMillion: rates[3],
			})
		if !ok || derived != values.CostSubcents {
			return unverifiedProviderProof
		}
		return ""
	default:
		return unverifiedProviderProof
	}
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
		COALESCE(e.usage_binding_id, ''), e.agent_profile_id, e.agent_type, e.model, e.provider,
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
			&row.UsageBindingID, &row.AgentProfileID, &row.AgentType, &row.Model, &row.Provider,
			&row.ProviderThreadID, &row.ProviderTurnID, &row.ProviderResponseID,
			&row.NativeScope, &row.MeasurementSource, &row.UsageCompleteness,
			&row.CostSource, &row.PricingCatalogVersion, &row.TokensIn, &row.TokensCachedRead,
			&row.TokensCachedWrite, &row.TokensOut, &row.TokensOutPresent, &row.TokensTotal,
			&row.CostSubcents, &row.OccurredAt); err != nil {
			return nil, afterID, false, err
		}
		row.rowID = id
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
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`
		SELECT payload FROM task_usage_corrections WHERE workspace_id = ? AND undone_at IS NULL
		 ORDER BY applied_at ASC, correction_id ASC`), state.workspace)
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
		if err := json.Unmarshal([]byte(payload), &entries); err != nil {
			return err
		}
		state.entries = append(state.entries, entries...)
	}
	return rows.Err()
}

type rawUsageRow struct {
	rowID                 int64
	UsageEventID          string
	UsageBindingID        string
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

const scopedRowSelect = `SELECT e.id, e.usage_event_id, e.task_id, COALESCE(e.session_id, ''), COALESCE(e.turn_id, ''),
	COALESCE(e.usage_binding_id, ''), e.agent_profile_id, e.agent_type, e.model, e.provider,
	e.provider_thread_id, e.provider_turn_id, e.provider_response_id,
	e.native_scope, e.measurement_source, e.usage_completeness,
	COALESCE(e.cost_source, ''), COALESCE(e.pricing_catalog_version, ''),
	e.tokens_in, COALESCE(e.tokens_cached_read, 0), COALESCE(e.tokens_cached_write, 0),
	COALESCE(e.tokens_out, 0), CASE WHEN e.tokens_out IS NULL THEN 0 ELSE 1 END,
	e.tokens_total, e.cost_subcents, e.occurred_at
	FROM task_usage_events e JOIN tasks t ON t.id = e.task_id `

func scanRawUsageRow(scanner interface{ Scan(...interface{}) error }) (rawUsageRow, error) {
	var row rawUsageRow
	err := scanner.Scan(&row.rowID, &row.UsageEventID, &row.TaskID, &row.SessionID, &row.TurnID,
		&row.UsageBindingID, &row.AgentProfileID, &row.AgentType, &row.Model, &row.Provider,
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

func loadRowByID(ctx context.Context, tx queryExecutor, workspaceID string, rowID int64) (*rawUsageRow, error) {
	query := scopedRowSelect + ` WHERE t.workspace_id = ? AND e.id = ?`
	row, err := scanRawUsageRow(tx.QueryRowxContext(ctx, tx.Rebind(query), workspaceID, rowID))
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
	query := scopedRowSelect + ` WHERE t.workspace_id = ? AND (? = '' OR e.task_id = ?) AND e.provider_thread_id = ? AND e.provider_turn_id = ? AND e.provider_response_id = ? ORDER BY e.id ASC LIMIT 3`
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), workspaceID, taskID, taskID, threadID, turnID, responseID)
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
	query := scopedRowSelect + ` WHERE t.workspace_id = ? AND (? = '' OR e.task_id = ?) AND e.provider_thread_id = ? AND e.provider_turn_id = ? ORDER BY e.id ASC LIMIT 3`
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), workspaceID, taskID, taskID, threadID, turnID)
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
	exists, err := relationExists(ctx, tx, "usage_scope_fences")
	if err != nil || !exists {
		return false, err
	}
	var count int
	err = tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM usage_scope_fences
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
	exists, existsErr := relationExists(ctx, tx, "office_cost_events")
	if existsErr != nil || !exists {
		return 0, false, existsErr
	}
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

type sessionRollup struct {
	ID     string
	Values Values
}

type comparisonCursor struct {
	Phase  int    `json:"p,omitempty"`
	Offset int    `json:"n,omitempty"`
	Day    string `json:"d,omitempty"`
	Block  string `json:"b,omitempty"`
}

func compareMaterializedState(ctx context.Context, tx queryExecutor, opts Options, state *auditState, report *Report, cursor *comparisonCursor) error {
	for cursor.Phase < 4 {
		page, more, err := compareProjectionPage(ctx, tx, opts, state, report, cursor)
		if err != nil {
			return err
		}
		report.Comparisons = append(report.Comparisons, page...)
		if cursor.Block == "" {
			cursor.Block = firstBlockedComparison(page)
		}
		if more {
			report.Incomplete = true
			return nil
		}
		cursor.Phase++
		cursor.Offset = 0
	}
	return nil
}

func compareProjectionPage(ctx context.Context, tx queryExecutor, opts Options, state *auditState, report *Report, cursor *comparisonCursor) ([]Comparison, bool, error) {
	switch cursor.Phase {
	case 0:
		page, more, err := compareSessionRollups(ctx, tx, opts, state, cursor.Offset)
		cursor.Offset += len(page)
		return page, more, err
	case 1:
		return compareOfficeDays(ctx, tx, opts, state, cursor)
	case 2:
		page, more, err := compareWorkflowStepProjection(ctx, tx, opts, state.limit, cursor.Offset)
		cursor.Offset += state.limit
		return page, more, err
	default:
		page, err := compareProjectionTotals(ctx, tx, opts, state, report)
		return page, false, err
	}
}

func compareSessionRollups(ctx context.Context, tx queryExecutor, opts Options, state *auditState, offset int) ([]Comparison, bool, error) {
	sessionRows, more, err := loadScopedSessionRollups(ctx, tx, opts.WorkspaceID, opts.TaskID, state.limit, offset)
	if err != nil {
		return nil, false, err
	}
	comparisons := make([]Comparison, 0, len(sessionRows))
	for _, session := range sessionRows {
		expected, err := effectiveSessionTotals(ctx, tx, state, session.ID)
		if err != nil {
			return nil, false, err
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
	return comparisons, more, nil
}

func compareOfficeDays(ctx context.Context, tx queryExecutor, opts Options, state *auditState, cursor *comparisonCursor) ([]Comparison, bool, error) {
	installed, err := relationExists(ctx, tx, "office_cost_events")
	if err != nil || !installed {
		return nil, false, err
	}
	expected, err := effectiveLedgerCostByDay(ctx, tx, state, opts, cursor.Day)
	if err != nil {
		return nil, false, err
	}
	observed, err := loadOfficeCostByDay(ctx, tx, opts, state.driver, cursor.Day, state.limit+1)
	if err != nil {
		return nil, false, err
	}
	for day := range observed {
		if _, ok := expected[day]; !ok {
			expected[day] = 0
		}
	}
	days := make([]string, 0, len(expected))
	for day := range expected {
		days = append(days, day)
	}
	sort.Strings(days)
	more := len(days) > state.limit
	if more {
		days = days[:state.limit]
	}
	page := make([]Comparison, 0, len(days))
	for _, day := range days {
		status := statusMatch
		if expected[day] != observed[day] {
			status = statusMismatch
		}
		page = append(page, Comparison{Kind: "office_budget_period",
			Ref:    opaqueRef("office-period", opts.WorkspaceID+"|"+opts.TaskID+"|"+day),
			Status: status, ExpectedCost: expected[day], ObservedCost: observed[day]})
		cursor.Day = day
	}
	return page, more, nil
}

func compareProjectionTotals(ctx context.Context, tx queryExecutor, opts Options, state *auditState, report *Report) ([]Comparison, error) {
	rawCost, err := scopedTaskTotalsRaw(ctx, tx, opts.WorkspaceID, opts.TaskID)
	if err != nil {
		return nil, err
	}
	report.OfficeCostSum, _, err = loadOfficeCostSum(ctx, tx, opts.WorkspaceID, opts.TaskID)
	if err != nil {
		return nil, err
	}
	expected := effectiveLedgerCost(state, rawCost)
	comparisons, err := compareTaskRollupProjection(ctx, tx, opts, state, expected)
	if err != nil {
		return nil, err
	}
	retained, ok, err := retainedProjectionComparison(ctx, tx, opts.WorkspaceID, opts.TaskID, expected)
	if ok {
		comparisons = append(comparisons, retained)
	}
	return comparisons, err
}

func compareTaskRollupProjection(
	ctx context.Context, tx queryExecutor, opts Options, state *auditState, expected int64,
) ([]Comparison, error) {
	if opts.TaskID == "" {
		return nil, nil
	}
	var observed int64
	if err := tx.GetContext(ctx, &observed, tx.Rebind(`
		SELECT COALESCE(SUM(ts.cost_subcents), 0)
		  FROM task_sessions ts JOIN tasks t ON t.id = ts.task_id
		 WHERE t.workspace_id = ? AND ts.task_id = ?`), opts.WorkspaceID, opts.TaskID); err != nil {
		if isMissingRelation(err) {
			return nil, nil
		}
		return nil, err
	}
	status := statusMatch
	if observed != expected {
		status = statusMismatch
	}
	_ = state
	return []Comparison{{Kind: "workflow_task_read",
		Ref:    opaqueRef("task", opts.WorkspaceID+"|"+opts.TaskID),
		Status: status, ExpectedCost: expected, ObservedCost: observed}}, nil
}

func compareWorkflowStepProjection(
	ctx context.Context, tx queryExecutor, opts Options, limit, offset int,
) ([]Comparison, bool, error) {
	for _, table := range []string{"task_usage_turn_bindings", "task_session_turns"} {
		exists, err := relationExists(ctx, tx, table)
		if err != nil || !exists {
			return nil, false, err
		}
	}
	query := `SELECT e.session_id, e.turn_id, b.workflow_step_id, COALESCE(turn.metadata, '')
		FROM task_usage_events e
		JOIN tasks t ON t.id = e.task_id
		JOIN task_usage_turn_bindings b
		  ON b.task_id = e.task_id AND b.session_id = COALESCE(e.session_id, '') AND b.turn_id = COALESCE(e.turn_id, '')
		 AND b.provider_thread_id = e.provider_thread_id AND b.provider_turn_id = e.provider_turn_id
		LEFT JOIN task_session_turns turn
		  ON turn.id = e.turn_id AND turn.task_id = e.task_id AND turn.task_session_id = e.session_id
		WHERE t.workspace_id = ? AND b.workflow_step_id <> ''`
	args := []interface{}{opts.WorkspaceID}
	if opts.TaskID != "" {
		query += eventTaskID
		args = append(args, opts.TaskID)
	}
	query += ` GROUP BY e.session_id, e.turn_id, b.workflow_step_id, turn.metadata ORDER BY e.session_id, e.turn_id, b.workflow_step_id, turn.metadata LIMIT ? OFFSET ?`
	args = append(args, limit+1, offset)
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		if isMissingRelation(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer func() { _ = rows.Close() }()
	var out []Comparison
	seen := 0
	truncated := false
	for rows.Next() {
		if seen >= limit {
			truncated = true
			break
		}
		var sessionID, turnID, expectedStep, metadata string
		if err := rows.Scan(&sessionID, &turnID, &expectedStep, &metadata); err != nil {
			return nil, false, err
		}
		seen++
		var meta map[string]any
		if json.Unmarshal([]byte(metadata), &meta) != nil {
			continue
		}
		observedStep, _ := meta["workflow_step_id_at_start"].(string)
		if observedStep == "" {
			continue
		}
		status := statusMatch
		if observedStep != expectedStep {
			status = statusMismatch
		}
		out = append(out, Comparison{Kind: "workflow_step_read",
			Ref:    opaqueRef("workflow-step", opts.WorkspaceID+"|"+sessionID+"|"+turnID),
			Status: status, ExpectedCost: 0, ObservedCost: 0})
	}
	return out, truncated, rows.Err()
}

func loadScopedSessionRollups(ctx context.Context, tx queryExecutor, workspaceID, taskID string, limit, offset int) ([]sessionRollup, bool, error) {
	query := `SELECT ts.id, ts.tokens_in, ts.tokens_cached_in, ts.tokens_out, ts.cost_subcents
		FROM task_sessions ts JOIN tasks t ON t.id = ts.task_id WHERE t.workspace_id = ?`
	args := []interface{}{workspaceID}
	if taskID != "" {
		query += ` AND ts.task_id = ?`
		args = append(args, taskID)
	}
	query += ` ORDER BY ts.id ASC LIMIT ? OFFSET ?`
	args = append(args, limit+1, offset)
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		if isMissingRelation(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer func() { _ = rows.Close() }()
	var out []sessionRollup
	for rows.Next() {
		var row sessionRollup
		var cachedIn int64
		if err := rows.Scan(&row.ID, &row.Values.TokensIn, &cachedIn, &row.Values.TokensOut, &row.Values.CostSubcents); err != nil {
			return nil, false, err
		}
		row.Values.TokensCachedRead = cachedIn
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(out) > limit {
		return out[:limit], true, nil
	}
	return out, false, nil
}

//nolint:gocognit,cyclop // Effective daily cost overlays adds, adjustments, and moves under bounded state.
func effectiveLedgerCostByDay(ctx context.Context, tx queryExecutor, state *auditState, opts Options, after string) (map[string]int64, error) {
	day := occurrenceDaySQL(state.driver)
	query := `SELECT ` + day + `, COALESCE(SUM(e.cost_subcents), 0)
		FROM task_usage_events e JOIN tasks t ON t.id = e.task_id WHERE t.workspace_id = ? AND ` + day + ` > ?`
	args := []interface{}{opts.WorkspaceID, after}
	if opts.TaskID != "" {
		query += eventTaskID
		args = append(args, opts.TaskID)
	}
	query += ` GROUP BY 1 ORDER BY 1 LIMIT ?`
	args = append(args, state.limit+1)
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		if isMissingRelation(err) {
			return map[string]int64{}, nil
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	days := map[string]int64{}
	for rows.Next() {
		var day string
		var cost int64
		if err := rows.Scan(&day, &cost); err != nil {
			return nil, err
		}
		days[day] += cost
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, entry := range state.entries {
		day := entry.OccurredAt.UTC().Format("2006-01-02")
		if day <= after {
			continue
		}
		switch entry.Kind {
		case entryKindAdd:
			if opts.TaskID == "" || entry.TaskID == opts.TaskID {
				days[day] += entry.After.CostSubcents
			}
		case entryKindAdjust:
			if opts.TaskID == "" || entry.TaskID == opts.TaskID {
				days[day] += entry.Delta().CostSubcents
			}
		case entryKindMove:
			if opts.TaskID != "" {
				if entry.SourceTaskID == opts.TaskID {
					days[day] -= entry.Before.CostSubcents
				}
				if entry.TaskID == opts.TaskID {
					days[day] += entry.After.CostSubcents
				}
			}
		}
	}
	return days, nil
}

func occurrenceDaySQL(driver string) string {
	if dialect.IsPostgres(driver) {
		return `TO_CHAR(e.occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD')`
	}
	return `DATE(e.occurred_at)`
}

func loadOfficeCostByDay(ctx context.Context, tx queryExecutor, opts Options, driver, after string, limit int) (map[string]int64, error) {
	day := occurrenceDaySQL(driver)
	query := `SELECT ` + day + `, COALESCE(SUM(e.cost_subcents), 0)
		FROM office_cost_events e JOIN tasks t ON t.id = e.task_id
		WHERE t.workspace_id = ? AND ` + day + ` > ?`
	args := []interface{}{opts.WorkspaceID, after}
	if opts.TaskID != "" {
		query += eventTaskID
		args = append(args, opts.TaskID)
	}
	query += ` GROUP BY 1 ORDER BY 1 LIMIT ?`
	args = append(args, limit)
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int64{}
	for rows.Next() {
		var day string
		var amount int64
		if err := rows.Scan(&day, &amount); err != nil {
			return nil, err
		}
		out[day] = amount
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
		switch entry.Kind {
		case entryKindAdd:
			if entry.SessionID == sessionID {
				values = addValues(values, entry.After)
			}
		case entryKindAdjust:
			if entry.SessionID == sessionID {
				values = addValues(values, entry.Delta())
			}
		case entryKindMove:
			if entry.SourceSessionID == sessionID {
				values = addValues(values, negateValues(entry.Before))
			}
			if entry.SessionID == sessionID {
				values = addValues(values, entry.After)
			}
		}
	}
	return values, nil
}

func negateValues(v Values) Values {
	return Values{TokensIn: -v.TokensIn, TokensCachedRead: -v.TokensCachedRead,
		TokensCachedWrite: -v.TokensCachedWrite, TokensOut: -v.TokensOut,
		TokensTotal: -v.TokensTotal, CostSubcents: -v.CostSubcents}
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
		if state.taskID != "" {
			switch entry.Kind {
			case entryKindAdd:
				if entry.TaskID == state.taskID {
					total += entry.After.CostSubcents
				}
			case entryKindAdjust:
				if entry.TaskID == state.taskID {
					total += entry.Delta().CostSubcents
				}
			case entryKindMove:
				if entry.SourceTaskID == state.taskID {
					total -= entry.Before.CostSubcents
				}
				if entry.TaskID == state.taskID {
					total += entry.After.CostSubcents
				}
			}
			continue
		}
		if entry.TaskID == "" && entry.SourceTaskID == "" {
			continue
		}
		switch entry.Kind {
		case entryKindAdd:
			total += entry.After.CostSubcents
		case entryKindAdjust:
			total += entry.Delta().CostSubcents
		}
	}
	return total
}

func retainedProjectionComparison(ctx context.Context, tx queryExecutor, workspaceID, taskID string, expected int64) (Comparison, bool, error) {
	bucketsExist, err := relationExists(ctx, tx, "session_usage_buckets")
	if err != nil || !bucketsExist {
		return Comparison{}, false, err
	}
	scopesExist, err := relationExists(ctx, tx, "usage_scopes")
	if err != nil || !scopesExist {
		return Comparison{}, false, err
	}
	query := `SELECT COALESCE(SUM(b.cost_subcents), 0) FROM session_usage_buckets b JOIN usage_scopes s ON s.scope_id = b.scope_id
		WHERE s.workspace_id = ? AND b.source = 'native' AND b.retired = 0`
	args := []interface{}{workspaceID}
	if taskID != "" {
		query += ` AND b.task_id = ?`
		args = append(args, taskID)
	}
	var sum int64
	if err := tx.GetContext(ctx, &sum, tx.Rebind(query), args...); err != nil {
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
		SourceTaskID: item.SourceTaskID, SourceSessionID: item.SourceSessionID, SourceTurnID: item.SourceTurnID,
		TurnID: item.TurnID, AgentProfileID: item.AgentProfileID, AgentType: item.AgentType,
		Provider: item.Provider, UsageBindingID: item.UsageBindingID, Model: item.Model, ProviderThreadID: item.ProviderThreadID,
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
		Workspace string                  `json:"workspace"`
		Task      string                  `json:"task"`
		Proposals []Proposal              `json:"proposals"`
		Entries   []usagecorrection.Entry `json:"entries"`
	}{opts.WorkspaceID, opts.TaskID, report.Proposals, proposalEntries(report.Proposals)}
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
	Version        int                      `json:"v"`
	Scope          string                   `json:"s"`
	Revision       string                   `json:"r"`
	RowAfterID     int64                    `json:"row"`
	RowDone        bool                     `json:"rd,omitempty"`
	EvidenceOffset int64                    `json:"off"`
	EvidenceDone   bool                     `json:"ed,omitempty"`
	SeenKeys       [evidenceBloomBytes]byte `json:"sk"`
	SeenPairs      [evidenceBloomBytes]byte `json:"sp"`
	Proposals      []cursorProposal         `json:"p,omitempty"`
	Rejected       []Rejected               `json:"x,omitempty"`
	Blocked        bool                     `json:"bl,omitempty"`
	BlockReasons   []string                 `json:"br,omitempty"`
	Claims         []cumulativeClaim        `json:"cl,omitempty"`
	Comparisons    comparisonCursor         `json:"cmp,omitempty"`
}

func (c auditCursor) Filter() evidenceFilter {
	return evidenceFilter{Keys: c.SeenKeys, Pairs: c.SeenPairs}
}

func cursorScopeHash(opts Options) string {
	abs, _ := filepath.Abs(opts.EvidencePath)
	info, _ := os.Stat(abs)
	size, mod := int64(0), int64(0)
	if info != nil {
		size, mod = info.Size(), info.ModTime().UnixNano()
	}
	prefix := make([]byte, 4096)
	read := 0
	if file, err := os.Open(abs); err == nil {
		read, _ = io.ReadFull(file, prefix)
		_ = file.Close()
	}
	value := fmt.Sprintf("%s|%s|%s|%d|%d|%x", opts.WorkspaceID, opts.TaskID, abs, size, mod, prefix[:read])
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

func decodeAuditCursor(opts Options) (*auditCursor, error) {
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
	if cursor.Version != cursorVersion || cursor.Scope != cursorScopeHash(opts) ||
		cursor.Comparisons.Offset < 0 || cursor.Comparisons.Phase < 0 || cursor.Comparisons.Phase > 4 {
		return nil, errors.New("audit cursor does not match this scope or evidence manifest")
	}
	return &cursor, nil
}

func scopeRevision(ctx context.Context, tx queryExecutor, workspaceID, taskID string) (string, error) {
	var revisions []string
	var maxID int64
	query := `SELECT COALESCE(MAX(id), 0) FROM task_usage_events`
	args := []interface{}{}
	if taskID != "" {
		query += ` WHERE task_id = ?`
		args = append(args, taskID)
	}
	if err := tx.QueryRowxContext(ctx, tx.Rebind(query), args...).Scan(&maxID); err == nil {
		revisions = append(revisions, fmt.Sprintf("ev:%d", maxID))
	}
	var correctionMax, appliedMax, undoneMax string
	cquery := `SELECT COALESCE(MAX(correction_id), ''), COALESCE(MAX(CAST(applied_at AS TEXT)), ''),
		COALESCE(MAX(CAST(undone_at AS TEXT)), '')
		FROM task_usage_corrections WHERE workspace_id = ?`
	cargs := []interface{}{workspaceID}
	if err := tx.QueryRowxContext(ctx, tx.Rebind(cquery), cargs...).Scan(&correctionMax, &appliedMax, &undoneMax); err == nil {
		revisions = append(revisions, fmt.Sprintf("corr:%s:%s:%s", correctionMax, appliedMax, undoneMax))
	}
	// Include the workspace scope so a same-revision cursor from another
	// workspace cannot be replayed.
	revisions = append(revisions, opaqueRef("scope", workspaceID+"|"+taskID))
	sum := sha256.Sum256([]byte(strings.Join(revisions, "|")))
	return hex.EncodeToString(sum[:12]), nil
}

func relationExists(ctx context.Context, tx queryExecutor, table string) (bool, error) {
	var count int
	if tx.Rebind("?") == "$1" {
		if err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = ?`), table); err != nil {
			return false, err
		}
		return count > 0, nil
	}
	if err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`), table); err != nil {
		return false, err
	}
	return count > 0, nil
}

func isMissingRelation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") || strings.Contains(msg, "does not exist") ||
		strings.Contains(msg, "no such column")
}
