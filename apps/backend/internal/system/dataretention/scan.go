package dataretention

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	batchRows       = 100
	batchBytes      = 8 * 1024 * 1024
	statementBudget = 200 * time.Millisecond
)

// Skip reasons shared by every target. A reducer's own reasons are recorded
// verbatim next to these.
const (
	// skipProtected shares the tool payload retention reason for rows whose task
	// is still protected.
	skipProtected              = "protected_tasks"
	skipEligibilityBudget      = "eligibility_budget"
	skipMessageBoundaryChanged = "message_boundary_changed"
	skipOversize               = "oversize"
	// skipChanged is a row whose stored size moved between the length read and
	// the body read; it is left for a later pass instead of being loaded.
	skipChanged = "changed"
)

var (
	errDatabaseChanged = errors.New("database_changed")
	errWriterRequired  = errors.New("writer_required")
)

func scanGet(ctx context.Context, q sqlx.QueryerContext, dest any, query string, args ...any) error {
	stmt, cancel := context.WithTimeout(ctx, statementBudget)
	defer cancel()
	return sqlx.GetContext(stmt, q, dest, query, args...)
}

// batch is the budget one scan step shares across every target, so a pass
// cannot spend a whole batch on one target and starve the next.
type batch struct {
	mutate  bool
	rows    int64
	bytes   int64
	started time.Time
	// changed lists the message ids a cleanup batch rewrote, so open
	// conversations can refresh once the batch commits.
	changed []string
}

// full reports whether the batch has spent its row, byte, or time budget. The
// time budget only applies once the batch handled a row, so an expired budget
// never stops a batch before it makes progress.
func (b *batch) full() bool {
	return b.rows >= batchRows || b.bytes >= batchBytes || (b.rows > 0 && time.Since(b.started) >= statementBudget)
}

// admits reports whether a row of size bytes fits the remaining byte budget. A
// row larger than the whole budget is admitted alone.
func (b *batch) admits(size int64) bool {
	return b.bytes == 0 || size <= batchBytes-b.bytes
}

// nextPhase returns the target after current in the operation's pass order, or
// "" once every target is done.
func nextPhase(targets []string, current string) string {
	if current == "" {
		if len(targets) == 0 {
			return ""
		}
		return targets[0]
	}
	i := slices.Index(targets, current)
	if i < 0 || i+1 >= len(targets) {
		return ""
	}
	return targets[i+1]
}

// captureUpper records a target's upper cursor when an operation starts.
func captureUpper(ctx context.Context, q queryerContextWithRebind, p *progress, target string) error {
	switch target {
	case TargetCleanupSnapshots:
		return captureJobUpper(ctx, q, p)
	case TargetMessages:
		return captureMessageUpper(ctx, q, p)
	}
	return nil
}

func (s *Service) stepScan(ctx context.Context, r record) error {
	if r.Operation == nil || r.Operation.State != stateRunning || r.Operation.Kind == choiceBackup {
		return nil
	}
	var err error
	if r.Operation.Kind == kindCleanup {
		err = s.stepCleanup(ctx, r.Operation.ID)
	} else {
		err = s.stepAnalysis(ctx, r)
	}
	if errors.Is(err, errDatabaseChanged) {
		return s.stopChangedScan(ctx, r.Operation.ID)
	}
	return err
}

// stepAnalysis measures the same candidates a cleanup pass would touch without
// writing anything, so the settings surface can show the effect before it runs.
func (s *Service) stepAnalysis(ctx context.Context, r record) error {
	current, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if !activeOperation(&current, r.Operation.ID) {
		// A cancel committed after the tick read; do not start a new batch.
		return nil
	}
	if _, err := s.scanBatch(ctx, s.pool.Reader(), &r, false); err != nil {
		return err
	}
	return s.storeScanProgress(ctx, r)
}

func (s *Service) storeScanProgress(ctx context.Context, r record) error {
	_, err := s.change(ctx, func(current *record, tx *sqlx.Tx) error {
		if !activeOperation(current, r.Operation.ID) {
			// A cancel or another writer settled this operation after the read.
			return nil
		}
		if r.Operation.Kind == kindCleanup && (!approved(current) || current.Policy.Revision != r.Progress.Revision) {
			return errors.New("conflict")
		}
		if err := checkScanSchema(ctx, tx, current); err != nil {
			return err
		}
		current.Operation = r.Operation
		current.Progress = r.Progress
		if r.Operation.State != stateRunning {
			finishOperation(current, r.Operation.State, r.Operation.Error, s.opts.Now())
			scheduleNextPass(current, s.opts.Now())
		}
		return nil
	})
	return err
}

// scanBatch runs one bounded unit of work over the operation's targets in pass
// order, all sharing one batch budget.
func (s *Service) scanBatch(ctx context.Context, q queryerContextWithRebind, r *record, mutate bool) ([]string, error) {
	if err := checkScanSchema(ctx, q, r); err != nil {
		return nil, err
	}
	b := &batch{mutate: mutate, started: time.Now()}
	for r.Progress.Phase != "" && !b.full() {
		done, complete, err := s.scanTarget(ctx, q, r, b)
		if err != nil {
			return nil, err
		}
		if !done {
			break
		}
		r.Operation.result(r.Progress.Phase).Complete = complete
		r.Progress.Phase = nextPhase(r.Operation.Targets, r.Progress.Phase)
	}
	if r.Progress.Phase == "" {
		completeOperation(r, s.opts.Now())
	}
	return b.changed, checkScanSchema(ctx, q, r)
}

// scanTarget advances the current target and reports whether it reached its
// upper cursor.
func (s *Service) scanTarget(ctx context.Context, q queryerContextWithRebind, r *record, b *batch) (done, complete bool, err error) {
	switch r.Progress.Phase {
	case TargetCleanupSnapshots:
		return s.scanJobBatch(ctx, q, r, b)
	case TargetMessages:
		return s.scanMessageBatch(ctx, q, r, b)
	}
	return true, true, nil
}

// checkScanSchema ends the pass when the schema changed under it: the captured
// upper cursors and row identities no longer describe the same database.
func checkScanSchema(ctx context.Context, q sqlx.QueryerContext, r *record) error {
	var version int
	if err := scanGet(ctx, q, &version, `PRAGMA schema_version`); err != nil {
		return err
	}
	if version != r.Progress.SchemaVersion {
		return errDatabaseChanged
	}
	return nil
}

func (s *Service) stopChangedScan(ctx context.Context, id string) error {
	_, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if !activeOperation(r, id) {
			return nil
		}
		finishOperation(r, statePartial, errDatabaseChanged.Error(), s.opts.Now())
		scheduleNextPass(r, s.opts.Now())
		return nil
	})
	return err
}

// completeOperation closes the pass. A skipped eligibility decision is reported
// as partial, so an undecided row is never presented as a complete removal.
func completeOperation(r *record, now time.Time) {
	state, code := stateSucceeded, ""
	for _, result := range r.Operation.Results {
		if result.Skipped[skipEligibilityBudget] > 0 {
			state, code = statePartial, skipEligibilityBudget
		}
		if result.Skipped[skipMessageBoundaryChanged] > 0 {
			state, code = statePartial, skipMessageBoundaryChanged
		}
	}
	finishOperation(r, state, code, now)
}
