package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	defaultDetailPackRows    = 50
	defaultDetailPackBytes   = 4 << 20
	defaultDetailPackTimeout = 250 * time.Millisecond
	defaultDetailPackQuiet   = 7 * 24 * time.Hour
	// The full check reads every message timestamp of a task. It runs on the
	// read pool only, so a large task can take longer than a write batch.
	detailPackEligibilityBudget = 5 * time.Second
	detailPackRowPage           = 200
)

type detailPackSession struct {
	ID     string `db:"id"`
	TaskID string `db:"task_id"`
}

type detailPackRow struct {
	ID    string `db:"id"`
	Bytes int64  `db:"bytes"`
}

type detailPackPhase int

const (
	detailPackPhaseDiffs detailPackPhase = iota
	detailPackPhaseMessages
)

// detailPackFence identifies the task state that passed the full check. Each
// write transaction compares it, so a resumed task ends the session's packing.
type detailPackFence struct {
	activity time.Time
	state    string
}

type detailPackActiveSession struct {
	session           detailPackSession
	fence             detailPackFence
	phase             detailPackPhase
	afterDiffID       string
	afterMessageRowID int64
}

type detailPackScanOutcome int

const (
	detailPackScanEnd detailPackScanOutcome = iota
	detailPackScanFound
	detailPackScanExhausted
)

type detailPackAction int

const (
	detailPackActionStop detailPackAction = iota
	detailPackActionPack
	detailPackActionSkip
	detailPackActionOversized
)

type detailPackBatchState struct {
	options    models.DetailPackingBatchOptions
	started    time.Time
	result     models.DetailPackingBatchResult
	bytes      int64
	processed  int
	stop       bool
	batchFull  bool
	progressed bool
	planErr    error
}

func (s *detailPackBatchState) timedOut() bool {
	return s.options.WorkTimeout > 0 && time.Since(s.started) >= s.options.WorkTimeout
}

func (s *detailPackBatchState) budgetExhausted() bool {
	return s.processed >= s.options.MaxRows ||
		(s.options.MaxBytes > 0 && s.bytes >= s.options.MaxBytes) ||
		s.timedOut()
}

// admitRow decides whether one measured row fits in the current batch. A single
// row above the byte budget runs alone, up to the read limit.
func (s *detailPackBatchState) admitRow(rowBytes, maxReadBytes int64) detailPackAction {
	if s.processed >= s.options.MaxRows || (s.timedOut() && s.processed > 0) {
		return detailPackActionStop
	}
	if rowBytes > maxReadBytes {
		return detailPackActionSkip
	}
	if rowBytes > s.options.MaxBytes {
		if s.processed > 0 || s.bytes > 0 {
			return detailPackActionStop
		}
		return detailPackActionOversized
	}
	if s.processed > 0 && s.bytes+rowBytes > s.options.MaxBytes {
		return detailPackActionStop
	}
	return detailPackActionPack
}

type detailPackQueryer interface {
	sqlx.QueryerContext
	QueryRowContext(context.Context, string, ...any) *sql.Row
	Rebind(string) string
	DriverName() string
}

func (r *Repository) migrateDetailPackingSchema() error {
	if err := r.migrate.Apply("task_session_detail_packs.table", `
		CREATE TABLE IF NOT EXISTS task_session_detail_packs (
			session_id TEXT PRIMARY KEY,
			task_activity_at TIMESTAMP NOT NULL,
			completed_at TIMESTAMP NOT NULL,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		)`); err != nil {
		return fmt.Errorf("migrate task_session_detail_packs: %w", err)
	}
	return nil
}

// RunDetailPackingBatch compresses retained detail for due sessions. Discovery
// uses the read pool and a persistent session cursor; each write transaction
// confirms that the task did not change and commits complete rows only.
func (r *Repository) RunDetailPackingBatch(
	ctx context.Context,
	options models.DetailPackingBatchOptions,
) (models.DetailPackingBatchResult, error) {
	if err := ctx.Err(); err != nil {
		return models.DetailPackingBatchResult{}, err
	}
	if r.db == nil || r.db.DriverName() != dialect.SQLite3 {
		return models.DetailPackingBatchResult{}, errors.New("detail packing requires SQLite")
	}
	options = normalizeDetailPackingOptions(options, r.nowUTC())
	r.detailPackMu.Lock()
	defer r.detailPackMu.Unlock()
	state := &detailPackBatchState{options: options, started: time.Now()}
	if err := r.runDetailPackLoop(ctx, state); err != nil {
		return models.DetailPackingBatchResult{}, err
	}
	return state.result, nil
}

func normalizeDetailPackingOptions(
	options models.DetailPackingBatchOptions,
	fallbackNow time.Time,
) models.DetailPackingBatchOptions {
	if options.Now.IsZero() {
		options.Now = fallbackNow
	}
	options.Now = options.Now.UTC()
	if options.Cutoff.IsZero() {
		options.Cutoff = options.Now.Add(-defaultDetailPackQuiet)
	} else {
		options.Cutoff = options.Cutoff.UTC()
	}
	if options.MaxRows <= 0 || options.MaxRows > defaultDetailPackRows {
		options.MaxRows = defaultDetailPackRows
	}
	if options.MaxBytes <= 0 || options.MaxBytes > defaultDetailPackBytes {
		options.MaxBytes = defaultDetailPackBytes
	}
	if options.WorkTimeout <= 0 {
		options.WorkTimeout = defaultDetailPackTimeout
	}
	return options
}

func (r *Repository) runDetailPackLoop(ctx context.Context, state *detailPackBatchState) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if detailPackBatchEnded(state) {
			state.result.Continuation = state.progressed || state.result.RowsPacked > 0
			return nil
		}
		if r.detailPackActive == nil {
			done, err := r.discoverNextDetailPackSession(ctx, state)
			if err != nil || done {
				return err
			}
		}
		if err := r.processDetailPackActive(ctx, state); err != nil {
			return err
		}
	}
}

func detailPackBatchEnded(state *detailPackBatchState) bool {
	return state.stop || state.batchFull || (state.progressed && state.budgetExhausted())
}

func (r *Repository) discoverNextDetailPackSession(ctx context.Context, state *detailPackBatchState) (bool, error) {
	active, nextCursor, outcome, err := r.scanDueDetailPackSession(ctx, state, r.detailPackCursor)
	if err != nil {
		return false, err
	}
	switch outcome {
	case detailPackScanEnd:
		r.detailPackCursor = ""
		r.detailPackActive = nil
		state.result.Continuation = false
		return true, nil
	case detailPackScanExhausted:
		if nextCursor != r.detailPackCursor {
			r.detailPackCursor = nextCursor
			state.progressed = true
		}
		state.result.Continuation = state.progressed || state.result.RowsPacked > 0
		return true, nil
	default:
		if nextCursor != r.detailPackCursor {
			r.detailPackCursor = nextCursor
			state.progressed = true
		}
		r.detailPackActive = active
		state.result.Candidates++
		return false, nil
	}
}

func (r *Repository) scanDueDetailPackSession(
	ctx context.Context,
	state *detailPackBatchState,
	after string,
) (*detailPackActiveSession, string, detailPackScanOutcome, error) {
	cursor := after
	for {
		if err := ctx.Err(); err != nil {
			return nil, cursor, detailPackScanEnd, err
		}
		if cursor != after && state.timedOut() {
			return nil, cursor, detailPackScanExhausted, nil
		}
		session, found, err := nextDetailPackSession(ctx, r.ro, cursor)
		if err != nil {
			return nil, cursor, detailPackScanEnd, err
		}
		if !found {
			return nil, "", detailPackScanEnd, nil
		}
		cursor = session.ID
		due, fence, err := r.detailPackSessionDue(ctx, r.ro, session, state.options)
		if err != nil {
			if isDetailPackEligibilitySkip(err) {
				continue
			}
			return nil, cursor, detailPackScanEnd, err
		}
		if due {
			return &detailPackActiveSession{session: session, fence: fence}, cursor, detailPackScanFound, nil
		}
	}
}

func (r *Repository) processDetailPackActive(ctx context.Context, state *detailPackBatchState) error {
	active := r.detailPackActive
	if active == nil {
		return nil
	}
	if active.phase == detailPackPhaseDiffs {
		return r.processDetailPackDiffs(ctx, active, state)
	}
	return r.processDetailPackMessages(ctx, active, state)
}

type detailPackDiffPlan struct {
	row       detailPackRow
	filesJSON string
	summary   string
	packed    []byte
}

func (r *Repository) processDetailPackDiffs(
	ctx context.Context,
	active *detailPackActiveSession,
	state *detailPackBatchState,
) error {
	rows, err := listDetailPackRowsAfter(ctx, r.ro, active.session.ID, active.afterDiffID, detailPackRowPage)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		active.phase = detailPackPhaseMessages
		active.afterMessageRowID = 0
		return nil
	}
	local := *active
	plans := make([]detailPackDiffPlan, 0, len(rows))
	r.collectDetailPackDiffPlans(ctx, rows, &local, state, &plans)
	if state.planErr != nil {
		err := state.planErr
		state.planErr = nil
		return err
	}
	if len(plans) == 0 {
		*active = local
		return nil
	}
	if r.detailPackAfterDiffPlan != nil {
		r.detailPackAfterDiffPlan()
	}
	if err := r.commitDetailPackDiffPlans(ctx, active, &local, plans, state); err != nil {
		return err
	}
	if r.detailPackActive == active {
		*active = local
	}
	return nil
}

func (r *Repository) collectDetailPackDiffPlans(
	ctx context.Context,
	rows []detailPackRow,
	local *detailPackActiveSession,
	state *detailPackBatchState,
	plans *[]detailPackDiffPlan,
) {
	for index, row := range rows {
		if err := ctx.Err(); err != nil {
			state.planErr = err
			return
		}
		action := state.admitRow(row.Bytes, maxPackedGitSnapshotBytes)
		if action == detailPackActionStop {
			state.stop = true
			return
		}
		if action == detailPackActionSkip {
			r.skipDetailPackDiffRow(row.ID, local, state)
			if state.budgetExhausted() && index < len(rows)-1 {
				state.stop = true
				return
			}
			continue
		}
		plan, packable, err := r.planDetailPackDiffRow(ctx, row)
		if err != nil {
			state.planErr = err
			return
		}
		if !packable {
			r.skipDetailPackDiffRow(row.ID, local, state)
			if state.budgetExhausted() && index < len(rows)-1 {
				state.stop = true
				return
			}
			continue
		}
		*plans = append(*plans, plan)
		state.processed++
		state.bytes += row.Bytes
		local.afterDiffID = row.ID
		state.progressed = true
		if action == detailPackActionOversized {
			state.batchFull = true
			state.stop = true
			return
		}
		if state.budgetExhausted() && index < len(rows)-1 {
			state.stop = true
			return
		}
	}
}

func (r *Repository) skipDetailPackDiffRow(rowID string, local *detailPackActiveSession, state *detailPackBatchState) {
	state.result.RowsSkipped++
	state.processed++
	local.afterDiffID = rowID
	state.progressed = true
}

func (r *Repository) planDetailPackDiffRow(
	ctx context.Context,
	row detailPackRow,
) (detailPackDiffPlan, bool, error) {
	var raw sql.NullString
	err := r.ro.GetContext(ctx, &raw, r.ro.Rebind(`
		SELECT files FROM task_session_git_snapshots
		WHERE id = ? AND snapshot_type = 'archive' AND files_packed IS NULL`), row.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return detailPackDiffPlan{}, false, nil
	}
	if err != nil {
		return detailPackDiffPlan{}, false, fmt.Errorf("read detail packing row: %w", err)
	}
	filesJSON := raw.String
	if !raw.Valid || filesJSON == "" {
		filesJSON = "{}"
	}
	if int64(len(filesJSON)) > maxPackedGitSnapshotBytes {
		return detailPackDiffPlan{}, false, nil
	}
	pack := packGitSnapshotFiles
	if r.detailPackSnapshotEncoder != nil {
		pack = func(input string) (string, []byte, error) {
			return packGitSnapshotFilesWithEncoder(input, r.detailPackSnapshotEncoder)
		}
	}
	summary, packed, err := pack(filesJSON)
	if err != nil {
		return detailPackDiffPlan{}, false, nil
	}
	if int64(len(summary)+len(packed)) >= int64(len(filesJSON)) {
		return detailPackDiffPlan{}, false, nil
	}
	return detailPackDiffPlan{row: row, filesJSON: filesJSON, summary: summary, packed: packed}, true, nil
}

func (r *Repository) commitDetailPackDiffPlans(
	ctx context.Context,
	active *detailPackActiveSession,
	local *detailPackActiveSession,
	plans []detailPackDiffPlan,
	state *detailPackBatchState,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	unchanged, err := detailPackFenceHolds(ctx, tx, active)
	if err != nil {
		return err
	}
	if !unchanged {
		r.markDetailPackSessionVisited(active.session.ID, state)
		return nil
	}
	updatedAny := false
	for _, plan := range plans {
		affected, updateErr := updatePackedGitSnapshotTx(ctx, tx, plan)
		if updateErr != nil {
			return updateErr
		}
		if affected != 1 {
			state.result.RowsSkipped++
			continue
		}
		updatedAny = true
		state.result.RowsPacked++
		state.result.OriginalBytes += int64(len(plan.filesJSON))
		state.result.SummaryBytes += int64(len(plan.summary))
		state.result.PackedBytes += int64(len(plan.packed))
	}
	if !updatedAny {
		return nil
	}
	if err := r.maybeFailDetailPacking("before_commit"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := r.maybeFailDetailPacking("after_commit"); err != nil {
		return err
	}
	return nil
}

func updatePackedGitSnapshotTx(ctx context.Context, tx *sqlx.Tx, plan detailPackDiffPlan) (int64, error) {
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE task_session_git_snapshots
		SET files = ?, files_packed = ?
		WHERE id = ? AND snapshot_type = 'archive' AND files_packed IS NULL AND files = ?`),
		plan.summary, plan.packed, plan.row.ID, plan.filesJSON)
	if err != nil {
		return 0, fmt.Errorf("update packed git snapshot: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return affected, nil
}

func (r *Repository) markDetailPackSessionVisited(sessionID string, state *detailPackBatchState) {
	r.detailPackCursor = sessionID
	r.detailPackActive = nil
	state.progressed = true
}

func (r *Repository) completeDetailPackSession(
	ctx context.Context,
	active *detailPackActiveSession,
	state *detailPackBatchState,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	unchanged, err := detailPackFenceHolds(ctx, tx, active)
	if err != nil {
		return err
	}
	if !unchanged {
		r.markDetailPackSessionVisited(active.session.ID, state)
		return nil
	}
	if err := writeDetailPackRecord(ctx, tx, active.session.ID, active.fence.activity, state.options.Now); err != nil {
		return err
	}
	if err := r.maybeFailDetailPacking("before_commit"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	r.detailPackCursor = active.session.ID
	r.detailPackActive = nil
	state.result.SessionsCompleted++
	state.progressed = true
	if err := r.maybeFailDetailPacking("after_commit"); err != nil {
		return err
	}
	return nil
}

func nextDetailPackSession(
	ctx context.Context,
	q detailPackQueryer,
	after string,
) (detailPackSession, bool, error) {
	var session detailPackSession
	err := sqlx.GetContext(ctx, q, &session, q.Rebind(`
		SELECT s.id, s.task_id
		FROM task_sessions s
		JOIN tasks t ON t.id = s.task_id
		WHERE s.id > ?
		  AND (t.archived_at IS NOT NULL OR t.state IN ('COMPLETED','FAILED','CANCELLED'))
		  AND COALESCE(t.queued_for_step_id, '') = '' AND t.queued_at IS NULL
		ORDER BY s.id LIMIT 1`), after)
	if errors.Is(err, sql.ErrNoRows) {
		return detailPackSession{}, false, nil
	}
	if err != nil {
		return detailPackSession{}, false, fmt.Errorf("find detail packing session: %w", err)
	}
	return session, true, nil
}

func (r *Repository) detailPackSessionDue(
	ctx context.Context,
	q detailPackQueryer,
	session detailPackSession,
	options models.DetailPackingBatchOptions,
) (bool, detailPackFence, error) {
	fence, found, err := readDetailPackFence(ctx, q, session.TaskID)
	if err != nil || !found {
		return false, detailPackFence{}, err
	}
	recorded, hasRecord, err := readDetailPackRecord(ctx, q, session.ID)
	if err != nil {
		return false, detailPackFence{}, err
	}
	if hasRecord && recorded.UTC().Equal(fence.activity.UTC()) {
		return false, detailPackFence{}, nil
	}
	eligible, err := historyTaskEligibleWithin(
		ctx, q, q.DriverName(), session.TaskID, options.Cutoff, detailPackEligibilityBudget,
	)
	if err != nil {
		return false, detailPackFence{}, fmt.Errorf("detail packing eligibility: %w", err)
	}
	return eligible, fence, nil
}

func detailPackFenceHolds(ctx context.Context, q detailPackQueryer, active *detailPackActiveSession) (bool, error) {
	current, found, err := readDetailPackFence(ctx, q, active.session.TaskID)
	if err != nil || !found {
		return false, err
	}
	return current.state == active.fence.state && current.activity.Equal(active.fence.activity), nil
}

func readDetailPackFence(ctx context.Context, q detailPackQueryer, taskID string) (detailPackFence, bool, error) {
	activities, err := loadTaskLastActivity(ctx, q, []string{taskID})
	if err != nil {
		return detailPackFence{}, false, err
	}
	activity, ok := activities[taskID]
	if !ok {
		return detailPackFence{}, false, nil
	}
	var state string
	err = sqlx.GetContext(ctx, q, &state, q.Rebind(`
		SELECT json_array(t.state, t.archived_at, t.updated_at, t.queued_for_step_id, t.queued_at,
			(SELECT json_group_array(json_array(s.id, s.state, s.updated_at))
			 FROM (SELECT id, state, updated_at FROM task_sessions WHERE task_id = t.id ORDER BY id) s))
		FROM tasks t WHERE t.id = ?`), taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return detailPackFence{}, false, nil
	}
	if err != nil {
		return detailPackFence{}, false, fmt.Errorf("read detail packing task state: %w", err)
	}
	return detailPackFence{activity: activity, state: state}, true, nil
}

func isDetailPackEligibilitySkip(err error) bool {
	return errors.Is(err, ErrArchivedTaskEligibilityBudget) || errors.Is(err, ErrPayloadEligibilityBudget)
}

func readDetailPackRecord(ctx context.Context, q detailPackQueryer, sessionID string) (time.Time, bool, error) {
	var activity time.Time
	err := sqlx.GetContext(ctx, q, &activity, q.Rebind(`
		SELECT task_activity_at FROM task_session_detail_packs WHERE session_id = ?`), sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("read detail pack record: %w", err)
	}
	return activity, true, nil
}

func listDetailPackRowsAfter(
	ctx context.Context,
	q detailPackQueryer,
	sessionID, afterID string,
	limit int,
) ([]detailPackRow, error) {
	var rows []detailPackRow
	if err := sqlx.SelectContext(ctx, q, &rows, q.Rebind(`
		SELECT id, COALESCE(LENGTH(CAST(files AS BLOB)), 0) AS bytes
		FROM task_session_git_snapshots
		WHERE session_id = ? AND snapshot_type = 'archive' AND files_packed IS NULL AND id > ?
		ORDER BY id LIMIT ?`), sessionID, afterID, limit); err != nil {
		return nil, fmt.Errorf("list detail packing rows: %w", err)
	}
	return rows, nil
}

func writeDetailPackRecord(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
	activity time.Time,
	completedAt time.Time,
) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO task_session_detail_packs (session_id, task_activity_at, completed_at)
		VALUES (?, ?, ?)
		ON CONFLICT(session_id) DO UPDATE SET
			task_activity_at = excluded.task_activity_at,
			completed_at = excluded.completed_at`),
		sessionID, activity, completedAt)
	if err != nil {
		return fmt.Errorf("write detail pack record: %w", err)
	}
	return nil
}

func (r *Repository) maybeFailDetailPacking(step string) error {
	if r.detailPackingFailpoint == nil {
		return nil
	}
	return r.detailPackingFailpoint(step)
}
