package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

// ErrCleanupDatabaseChanged reports that the captured schema/upper identity no
// longer matches the live database, so the page is not a comparable estimate.
var ErrCleanupDatabaseChanged = errors.New("database_changed")

type CleanupCandidateItem struct {
	Category       string `json:"category"`
	Key            string `json:"key"`
	TaskID         string `json:"task_id,omitempty"`
	Owner          string `json:"owner"`
	Version        string `json:"version,omitempty"`
	Bytes          int64  `json:"bytes,omitempty"`
	AllocatedBytes int64  `json:"allocated_bytes,omitempty"`
	ExternalBytes  int64  `json:"external_bytes,omitempty"`
	RefOID         string `json:"ref_oid,omitempty"`
}

type CleanupPreviewCursor struct {
	Category     string `json:"category,omitempty"`
	TaskAfter    string `json:"task_after,omitempty"`
	TaskID       string `json:"task_id,omitempty"`
	SessionAfter string `json:"session_after,omitempty"`
	SessionID    string `json:"session_id,omitempty"`
	KeyAfter     string `json:"key_after,omitempty"`
	MessageRow   int64  `json:"message_row,omitempty"`
}

type CleanupUpper struct {
	SchemaVersion         int    `json:"schema_version,omitempty"`
	UpperTask             string `json:"upper_task,omitempty"`
	UpperMessageRow       int64  `json:"upper_message_row,omitempty"`
	UpperMessageID        string `json:"upper_message_id,omitempty"`
	UpperJob              string `json:"upper_job,omitempty"`
	UpperHistoryTask      string `json:"upper_history_task,omitempty"`
	UpperHistoryChangeSet string `json:"upper_history_change_set,omitempty"`
	UpperPlanTask         string `json:"upper_plan_task,omitempty"`
	UpperSnapshotID       string `json:"upper_snapshot_id,omitempty"`
	UpperPayloadDigest    string `json:"upper_payload_digest,omitempty"`
}

type CleanupPreviewRequest struct {
	Scope          string
	Categories     []string
	Cutoffs        map[string]time.Time
	Cursor         CleanupPreviewCursor
	Upper          CleanupUpper
	Limit          int
	ByteLimit      int64
	Now            time.Time
	StartedAt      time.Time
	RuleSetVersion int
}

type CleanupPreviewResult struct {
	Items       []CleanupCandidateItem `json:"items"`
	Next        CleanupPreviewCursor   `json:"next"`
	Done        bool                   `json:"done"`
	Partial     bool                   `json:"partial,omitempty"`
	Skipped     map[string]int64       `json:"skipped,omitempty"`
	Upper       CleanupUpper           `json:"upper,omitempty"`
	Unavailable map[string]string      `json:"unavailable,omitempty"`
}

type cleanupPageState struct {
	items          []CleanupCandidateItem
	skipped        map[string]int64
	bytes          int64
	limit          int
	byteLimit      int64
	ruleSetVersion int
	deadline       time.Time
	stopped        bool
}

func (s *cleanupPageState) full() bool {
	return len(s.items) >= s.limit
}

func (s *cleanupPageState) halted() bool {
	return s.full() || s.stopped || s.timedOut()
}

func (s *cleanupPageState) timedOut() bool {
	return !s.deadline.IsZero() && time.Now().After(s.deadline)
}

func (s *cleanupPageState) skip(reason string) { s.skipped[reason]++ }

func (s *cleanupPageState) accept(item CleanupCandidateItem) bool {
	if s.items == nil {
		s.items = []CleanupCandidateItem{}
	}
	s.items = append(s.items, item)
	s.bytes += item.Bytes
	return true
}

func (s *cleanupPageState) budgetStop(itemBytes int64) (stop, oversized bool) {
	if itemBytes > s.byteLimit {
		return false, true
	}
	if s.bytes > 0 && s.bytes+itemBytes > s.byteLimit {
		return true, false
	}
	return false, false
}

var cleanupCategoryOrder = []string{
	cleanupCategoryToolPayloads, cleanupCategoryHistoricalDiffs, cleanupCategoryCleanupJobs, cleanupCategoryPlanRevisions,
	cleanupCategoryDuplicateSnapshots, cleanupCategoryOrphanPayloads, "delivery_data",
}

var cleanupUnavailableCategories = map[string]string{
	"delivery_data": "safe_identity_unavailable",
}

func cleanupRequestedCategories(requested []string) ([]string, error) {
	if len(requested) == 0 {
		return nil, errors.New("invalid_selection")
	}
	wanted := make(map[string]struct{}, len(requested))
	for _, category := range requested {
		known := false
		for _, candidate := range cleanupCategoryOrder {
			if candidate == category {
				known = true
				break
			}
		}
		if !known {
			return nil, errors.New("invalid_selection")
		}
		wanted[category] = struct{}{}
	}
	ordered := make([]string, 0, len(wanted))
	for _, category := range cleanupCategoryOrder {
		if _, ok := wanted[category]; ok {
			ordered = append(ordered, category)
		}
	}
	return ordered, nil
}

// CleanupPreviewUpper captures the pass-start upper bounds once.
func (r *Repository) CleanupPreviewUpper(ctx context.Context) (CleanupUpper, error) {
	var upper CleanupUpper
	if err := r.ro.GetContext(ctx, &upper.SchemaVersion, `PRAGMA schema_version`); err != nil {
		return upper, err
	}
	if err := r.ro.GetContext(ctx, &upper.UpperTask, r.ro.Rebind(`SELECT COALESCE(MAX(id),'') FROM tasks`)); err != nil {
		return upper, err
	}
	row, id, err := HistoryUpperMessageBoundary(ctx, r.ro)
	if err != nil {
		return upper, err
	}
	upper.UpperMessageRow, upper.UpperMessageID = row, id
	if err := r.ro.GetContext(ctx, &upper.UpperJob, r.ro.Rebind(`SELECT COALESCE(MAX(id),'') FROM task_resource_cleanup_jobs WHERE state=?`), models.TaskResourceCleanupStateSucceeded); err != nil {
		return upper, err
	}
	_ = r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT task_id, id FROM turn_change_sets
		WHERE terminal_at IS NOT NULL AND availability <> 'expired'
		ORDER BY task_id DESC, id DESC LIMIT 1`)).Scan(&upper.UpperHistoryTask, &upper.UpperHistoryChangeSet)
	if err := r.ro.GetContext(ctx, &upper.UpperPlanTask, r.ro.Rebind(`SELECT COALESCE(MAX(task_id),'') FROM task_plan_revisions`)); err != nil {
		return upper, err
	}
	if err := r.ro.GetContext(ctx, &upper.UpperSnapshotID, r.ro.Rebind(`SELECT COALESCE(MAX(id),'') FROM task_session_git_snapshots WHERE content_digest <> ''`)); err != nil {
		return upper, err
	}
	if err := r.ro.GetContext(ctx, &upper.UpperPayloadDigest, r.ro.Rebind(`SELECT COALESCE(MAX(digest),'') FROM task_message_payloads`)); err != nil {
		return upper, err
	}
	return upper, nil
}

// PreviewCleanupPage scans one bounded page across the requested categories.
func (r *Repository) PreviewCleanupPage(ctx context.Context, req CleanupPreviewRequest) (CleanupPreviewResult, error) {
	if req.Now.IsZero() {
		req.Now = time.Now().UTC()
	}
	if req.StartedAt.IsZero() {
		req.StartedAt = time.Unix(0, 0).UTC()
	}
	result := CleanupPreviewResult{Skipped: map[string]int64{}, Unavailable: map[string]string{}}
	state := &cleanupPageState{
		skipped: result.Skipped, limit: req.Limit, byteLimit: req.ByteLimit,
		ruleSetVersion: req.RuleSetVersion,
	}
	if state.limit <= 0 || state.limit > 200 {
		state.limit = 200
	}
	if state.byteLimit <= 0 || state.byteLimit > 4<<20 {
		state.byteLimit = 4 << 20
	}
	state.deadline = time.Now().Add(250 * time.Millisecond)
	upper := req.Upper
	if upper.SchemaVersion == 0 {
		captured, err := r.CleanupPreviewUpper(ctx)
		if err != nil {
			return result, err
		}
		upper = captured
	} else {
		var live int
		if err := r.ro.GetContext(ctx, &live, `PRAGMA schema_version`); err != nil {
			return result, err
		}
		if live != upper.SchemaVersion {
			return result, ErrCleanupDatabaseChanged
		}
	}
	result.Upper = upper
	if upper.UpperMessageRow > 0 {
		matches, err := HistoryMessageBoundaryMatches(ctx, r.ro, upper.UpperMessageRow, upper.UpperMessageID)
		if err != nil {
			return result, err
		}
		if !matches {
			return result, ErrCleanupDatabaseChanged
		}
	}
	categories, err := cleanupRequestedCategories(req.Categories)
	if err != nil {
		return result, err
	}
	return r.scanCleanupCategories(ctx, req, upper, categories, state, result)
}

func (r *Repository) scanCleanupCategories(
	ctx context.Context,
	req CleanupPreviewRequest,
	upper CleanupUpper,
	categories []string,
	state *cleanupPageState,
	result CleanupPreviewResult,
) (CleanupPreviewResult, error) {
	cursor := req.Cursor
	start := 0
	if cursor.Category != "" {
		start = -1
		for index, category := range categories {
			if category == cursor.Category {
				start = index
				break
			}
		}
		if start < 0 {
			start = 0
			cursor = CleanupPreviewCursor{}
		}
	}
	for index := start; index < len(categories); index++ {
		category := categories[index]
		if cursor.Category != category {
			cursor = CleanupPreviewCursor{Category: category}
		}
		if reason, unavailable := cleanupUnavailableCategories[category]; unavailable {
			result.Unavailable[category] = reason
			cursor = CleanupPreviewCursor{Category: nextCleanupCategory(categories, index)}
			if index == len(categories)-1 {
				result.Done = true
				cursor = CleanupPreviewCursor{}
			}
			continue
		}
		cursor.Category = category
		scanner, err := r.cleanupScanner(category)
		if err != nil {
			return result, err
		}
		done, err := scanner(ctx, req, upper, &cursor, state)
		if err != nil {
			return result, err
		}
		if !done {
			result.Next = cursor
			result.Items = state.items
			result.Partial = state.timedOut()
			return result, nil
		}
		if len(state.items) >= state.limit || state.timedOut() {
			if index < len(categories)-1 {
				cursor = CleanupPreviewCursor{Category: categories[index+1]}
			} else {
				result.Done = true
				cursor = CleanupPreviewCursor{}
			}
			result.Next = cursor
			result.Items = state.items
			return result, nil
		}
		cursor = CleanupPreviewCursor{}
	}
	result.Done = true
	result.Items = state.items
	result.Next = cursor
	return result, nil
}

func nextCleanupCategory(categories []string, index int) string {
	if index+1 < len(categories) {
		return categories[index+1]
	}
	return ""
}

type cleanupScanner func(context.Context, CleanupPreviewRequest, CleanupUpper, *CleanupPreviewCursor, *cleanupPageState) (bool, error)

func (r *Repository) cleanupScanner(category string) (cleanupScanner, error) {
	switch category {
	case cleanupCategoryToolPayloads:
		return r.scanCleanupToolPayloads, nil
	case cleanupCategoryHistoricalDiffs:
		return r.scanCleanupHistoricalDiffs, nil
	case cleanupCategoryCleanupJobs:
		return r.scanCleanupJobs, nil
	case cleanupCategoryPlanRevisions:
		return r.scanCleanupPlanRevisions, nil
	case cleanupCategoryDuplicateSnapshots:
		return r.scanCleanupDuplicateSnapshots, nil
	case cleanupCategoryOrphanPayloads:
		return r.scanCleanupOrphanPayloads, nil
	default:
		return nil, errors.New("invalid_selection")
	}
}

// cleanupEligibilityBudget leaves room for large tasks whose repeated activity
// and message consistency checks exceed the short retention statement budget.
const (
	cleanupCategoryToolPayloads       = "tool_payloads"
	cleanupCategoryHistoricalDiffs    = "historical_diffs"
	cleanupCategoryCleanupJobs        = "cleanup_jobs"
	cleanupCategoryPlanRevisions      = "plan_revisions"
	cleanupCategoryDuplicateSnapshots = "duplicate_snapshots"
	cleanupCategoryOrphanPayloads     = "orphan_payloads"
	cleanupSkipChanged                = "changed"
)

const cleanupEligibilityBudget = 30 * time.Second

func cleanupPreviewTaskEligible(ctx context.Context, q sqlx.QueryerContext, driverName, scope, taskID string, cutoff time.Time) (bool, error) {
	switch scope {
	case "finished_or_archived":
		return historyTaskEligibleWithin(ctx, q, driverName, taskID, cutoff, cleanupEligibilityBudget)
	case "inactive":
		return payloadTaskEligibleWithin(ctx, q, taskID, cutoff, cleanupEligibilityBudget)
	default:
		return false, errors.New("invalid_scope")
	}
}

func isCleanupEligibilityBudget(err error) bool {
	return errors.Is(err, ErrArchivedTaskEligibilityBudget) ||
		errors.Is(err, ErrPayloadEligibilityBudget) ||
		errors.Is(err, ErrCleanupSnapshotEligibilityBudget)
}

func cleanupSHA(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func cleanupTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func cleanupInt(value int64) string { return fmt.Sprintf("%d", value) }

func (r *Repository) scanCleanupToolPayloads(
	ctx context.Context,
	req CleanupPreviewRequest,
	upper CleanupUpper,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	cutoff := req.Cutoffs[cleanupCategoryToolPayloads]
	startedAt := req.StartedAt
	if startedAt.IsZero() {
		startedAt = req.Now
	}
	for {
		if state.halted() {
			return false, nil
		}
		if cursor.TaskID == "" {
			done, err := r.advanceCleanupToolTask(ctx, upper, cursor, state)
			if err != nil || done {
				return done, err
			}
		}
		if cursor.SessionID == "" {
			done, err := r.openCleanupToolSession(ctx, req.Scope, cutoff, cursor, state)
			if err != nil || done {
				return done, err
			}
		}
		done, err := r.scanCleanupToolSessionRows(ctx, startedAt, upper, cursor, state)
		if err != nil || done {
			return done, err
		}
	}
}

func (r *Repository) advanceCleanupToolTask(
	ctx context.Context,
	upper CleanupUpper,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	var next string
	err := r.ro.GetContext(ctx, &next, r.ro.Rebind(`
		SELECT id FROM tasks WHERE id > ? AND id <= ? ORDER BY id LIMIT 1`),
		cursor.TaskAfter, upper.UpperTask)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	cursor.TaskID = next
	cursor.SessionAfter = ""
	cursor.SessionID = ""
	cursor.MessageRow = 0
	return false, nil
}

func (r *Repository) openCleanupToolSession(
	ctx context.Context,
	scope string,
	cutoff time.Time,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	eligible, err := cleanupPreviewTaskEligible(ctx, r.ro, r.ro.DriverName(), scope, cursor.TaskID, cutoff)
	if isCleanupEligibilityBudget(err) {
		state.skip("eligibility_budget")
		cursor.TaskAfter, cursor.TaskID = cursor.TaskID, ""
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !eligible {
		state.skip("protected_tasks")
		cursor.TaskAfter, cursor.TaskID = cursor.TaskID, ""
		return false, nil
	}
	var sessionID string
	err = r.ro.GetContext(ctx, &sessionID, r.ro.Rebind(`
		SELECT id FROM task_sessions WHERE task_id = ? AND id > ? ORDER BY id LIMIT 1`),
		cursor.TaskID, cursor.SessionAfter)
	if errors.Is(err, sql.ErrNoRows) {
		cursor.TaskAfter, cursor.TaskID = cursor.TaskID, ""
		cursor.SessionAfter = ""
		return false, nil
	}
	if err != nil {
		return false, err
	}
	cursor.SessionID = sessionID
	cursor.MessageRow = 0
	return false, nil
}

const cleanupToolSessionRowsQuery = `
		SELECT m.rowid AS row_id, m.id, m.type,
		       COALESCE(LENGTH(CAST(m.metadata AS BLOB)), 0) AS bytes,
		       COALESCE(m.payload_digest, '') AS payload_digest,
		       COALESCE(p.compressed_size, 0) AS stored_bytes
		FROM task_session_messages m
		LEFT JOIN task_message_payloads p ON p.digest = m.payload_digest
		WHERE m.task_session_id = ? AND m.rowid > ? AND m.rowid <= ?
		ORDER BY m.rowid LIMIT ?`

func (r *Repository) scanCleanupToolSessionRows(
	ctx context.Context,
	startedAt time.Time,
	upper CleanupUpper,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
) (bool, error) {
	limit := min(100, state.limit-len(state.items))
	if limit <= 0 {
		return false, nil
	}
	upperRow := upper.UpperMessageRow
	if upperRow <= 0 {
		upperRow = int64(^uint64(0) >> 1)
	}
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(cleanupToolSessionRowsQuery), cursor.SessionID, cursor.MessageRow, upperRow, limit)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	type toolRow struct {
		RowID         int64
		ID            string
		Type          string
		Bytes         int64
		PayloadDigest string
		StoredBytes   int64
	}
	var pageRows []toolRow
	for rows.Next() {
		var row toolRow
		if err := rows.Scan(&row.RowID, &row.ID, &row.Type, &row.Bytes, &row.PayloadDigest, &row.StoredBytes); err != nil {
			return false, err
		}
		pageRows = append(pageRows, row)
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	for _, row := range pageRows {
		if state.halted() {
			return false, nil
		}
		stop, err := r.processCleanupToolRow(ctx, startedAt, cursor, state, row.ID, row.RowID, row.Type, row.Bytes, row.PayloadDigest, row.StoredBytes)
		if err != nil {
			return false, err
		}
		if stop {
			state.stopped = true
			return false, nil
		}
	}
	if !state.halted() && len(pageRows) < limit {
		cursor.SessionAfter, cursor.SessionID = cursor.SessionID, ""
		cursor.MessageRow = 0
	}
	return false, nil
}

func (r *Repository) processCleanupToolRow(
	ctx context.Context,
	startedAt time.Time,
	cursor *CleanupPreviewCursor,
	state *cleanupPageState,
	id string,
	rowID int64,
	messageType string,
	size int64,
	payloadDigest string,
	storedBytes int64,
) (bool, error) {
	if size > models.ToolPayloadMaxBytes || size > state.byteLimit {
		state.skip("oversize")
		cursor.MessageRow = rowID
		return false, nil
	}
	var raw string
	err := r.ro.GetContext(ctx, &raw, r.ro.Rebind(`
		SELECT COALESCE(metadata,'') FROM task_session_messages WHERE rowid=? AND id=?`), rowID, id)
	if errors.Is(err, sql.ErrNoRows) {
		state.skip(cleanupSkipChanged)
		cursor.MessageRow = rowID
		return false, nil
	}
	if err != nil {
		return false, err
	}
	reduced, err := models.ReduceToolPayloadWithStoredPayload(
		messageType, []byte(raw), startedAt, models.ToolPayloadRuleSet(state.ruleSetVersion),
		models.StoredPayload(payloadDigest, storedBytes),
	)
	if err != nil {
		state.skip("reduce_failed")
		cursor.MessageRow = rowID
		return false, nil
	}
	if reduced.Reason != "" {
		state.skip(reduced.Reason)
		cursor.MessageRow = rowID
		return false, nil
	}
	stop, oversized := state.budgetStop(reduced.RemovedBytes)
	if oversized {
		state.skip("oversize")
		cursor.MessageRow = rowID
		return false, nil
	}
	if stop {
		return true, nil
	}
	state.accept(CleanupCandidateItem{
		Category: cleanupCategoryToolPayloads, Key: id, TaskID: cursor.TaskID, Owner: "messages",
		Version: cleanupSHA(raw), Bytes: reduced.RemovedBytes,
	})
	cursor.MessageRow = rowID
	return false, nil
}
