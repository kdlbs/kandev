// Package dataretention is the archived data retention policy: opt-in reduction
// of data that belongs to finished work. Each target has its own switch and
// window. The lifecycle (backup-or-skip preparation, maintenance admission,
// bounded batches, revision fencing) follows the tool payload retention policy
// in internal/system/toolretention and uses the same backup and maintenance
// services.
package dataretention

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
)

type Options struct {
	CreateBackup func(context.Context) (string, error)
	VerifyBackup func(context.Context, string) error
	// Changed is called with the message ids a committed batch rewrote.
	Changed         func(context.Context, []string)
	Report          func(context.Context, *Operation)
	Log             func(context.Context, string, error)
	Now             func() time.Time
	AdoptionProbe   func(context.Context) bool
	AdoptionProbeTx func(context.Context, *sqlx.Tx) bool
}

type Service struct {
	pool           *db.Pool
	opts           Options
	wake           chan struct{}
	mu             sync.Mutex
	lifecycleMu    sync.Mutex
	cancel         context.CancelFunc
	activeCancel   context.CancelFunc
	activeID       string
	activeRevision int64
	wg             sync.WaitGroup
}

const changedNotificationTimeout = 30 * time.Second

func New(pool *db.Pool, options ...Options) *Service {
	o := Options{Now: time.Now}
	if len(options) > 0 {
		o = options[0]
		if o.Now == nil {
			o.Now = time.Now
		}
	}
	return &Service{pool: pool, opts: o, wake: make(chan struct{}, 1)}
}

func (s *Service) supported() bool {
	return s.pool != nil && s.pool.Writer() != nil && s.pool.Writer().DriverName() == "sqlite3"
}

// SetAdoptionProbe wires the scheduler ownership check owned by cleanup.
func (s *Service) SetAdoptionProbe(probe func(context.Context) bool) {
	s.opts.AdoptionProbe = probe
}

// SetAdoptionProbeTx wires the transactional ownership check used by mutations.
func (s *Service) SetAdoptionProbeTx(probe func(context.Context, *sqlx.Tx) bool) {
	s.opts.AdoptionProbeTx = probe
}

// Adopted reports whether legacy cleanup policy ownership has been transferred.
func (s *Service) Adopted(ctx context.Context) bool {
	return s != nil && s.opts.AdoptionProbe != nil && s.opts.AdoptionProbe(ctx)
}

func (s *Service) adopted(ctx context.Context) bool { return s.Adopted(ctx) }

var errCleanupPolicyAdopted = errors.New("cleanup_policy_adopted")

func (s *Service) driverName() string {
	if s.pool == nil || s.pool.Writer() == nil {
		return ""
	}
	return s.pool.Writer().DriverName()
}

func (s *Service) Get(ctx context.Context) (Status, error) {
	if !s.supported() {
		r := defaultRecord()
		r.Supported = false
		return r.Status, nil
	}
	r, err := readRecord(ctx, s.pool.Reader())
	return r.Status, err
}

// Save validates a draft against the current revision. A change that enables a
// target, or moves an enabled target's cutoff later, needs an explicit backup
// choice and arms nothing until that preparation succeeds.
func (s *Service) Save(ctx context.Context, u Update) (Status, error) {
	if s.adopted(ctx) {
		return Status{}, errCleanupPolicyAdopted
	}
	if err := u.validate(); err != nil {
		return Status{}, err
	}
	if u.BackupChoice != "" && u.BackupChoice != choiceBackup && u.BackupChoice != choiceSkip {
		return Status{}, errors.New("invalid_backup_choice")
	}
	if _, err := s.interruptValidated(ctx, func(r *record) error {
		_, err := validatePolicyUpdate(r, u, s.opts.Now())
		return err
	}); err != nil {
		return Status{}, err
	}
	r, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		needsReview, err := validatePolicyUpdate(r, u, s.opts.Now())
		if err != nil {
			return err
		}
		if r.Operation != nil && r.Operation.State == stateRunning {
			finishOperation(r, stateCancelled, "", s.opts.Now())
		}
		r.Policy = u.Policy
		r.Policy.Revision = u.Revision + 1
		r.Progress = progress{}
		applyPolicyState(r, needsReview, u.BackupChoice, s.opts.Now())
		return nil
	})
	if err == nil {
		s.cancelOlder(r.Policy.Revision)
		s.notify()
	}
	return r.Status, err
}

func applyPolicyState(r *record, needsReview bool, choice string, now time.Time) {
	switch {
	case !r.Policy.anyEnabled():
		clearApproval(r)
		r.Preparation = Preparation{State: stateNone}
	case needsReview:
		// A pending choice arms nothing: the first mutation still requires a
		// verified backup or an explicit skip.
		clearApproval(r)
		r.Preparation = Preparation{State: statePending, Choice: choice}
		r.FirstMutation = false
	default:
		r.ApprovedRevision = r.Policy.Revision
		if r.NextDueAt == nil {
			next := now.Add(24 * time.Hour)
			r.NextDueAt = &next
		}
	}
}

func clearApproval(r *record) {
	r.PreparationDetail = ""
	r.ApprovedRevision = 0
	r.Receipt = ""
	r.NextDueAt = nil
}

// validatePolicyUpdate reports whether the change needs a backup review. Only an
// armed policy can be changed without one, and only when the change removes no
// data sooner than the armed policy already does.
func validatePolicyUpdate(r *record, u Update, now time.Time) (bool, error) {
	if r.Policy.Revision != u.Revision {
		return false, errors.New("conflict")
	}
	if !u.anyEnabled() {
		return false, nil
	}
	review := !approved(r) || widens(r.Policy, u.Policy, now)
	if review && u.BackupChoice == "" {
		return false, errors.New("backup_choice_required")
	}
	return review, nil
}

func (s *Service) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) logFailure(ctx context.Context, message string, err error) {
	if s.opts.Log != nil {
		s.opts.Log(ctx, message, err)
	}
}

// notifyChanged publishes committed reductions even if cancellation arrives
// after the database transaction commits. The timeout bounds detached work.
func (s *Service) notifyChanged(ctx context.Context, ids []string) {
	if s.opts.Changed == nil || len(ids) == 0 {
		return
	}
	changedCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), changedNotificationTimeout)
	defer cancel()
	s.opts.Changed(changedCtx, ids)
}

func (s *Service) cancelOlder(revision int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeCancel != nil && s.activeRevision < revision {
		s.activeCancel()
	}
}

// interruptValidated validates through the reader before interrupting work that
// may hold the writer. Callers must repeat their durable-state checks inside the
// write transaction.
func (s *Service) interruptValidated(ctx context.Context, validate func(*record) error) (record, error) {
	if !s.supported() {
		return record{}, errors.New("unsupported")
	}
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return r, err
	}
	if err := validate(&r); err != nil {
		return r, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if s.activeCancel == nil || s.activeRevision != r.Policy.Revision {
		return r, nil
	}
	if r.Preparation.State == statePending {
		return r, s.interruptPreparationHandoff(ctx, r)
	}
	if r.Operation == nil || r.Operation.State != stateRunning {
		return r, nil
	}
	if s.activeID == r.Operation.ID {
		s.activeCancel()
		return r, nil
	}
	return r, s.interruptPreparationHandoff(ctx, r)
}

// The backup operation is committed before its id reaches the worker, so the
// handoff re-reads durable identity while holding mu before cancelling.
func (s *Service) interruptPreparationHandoff(ctx context.Context, observed record) error {
	pending := observed.Preparation.State == statePending
	if !pending && (observed.Preparation.State != stateRunning || observed.Operation.Kind != choiceBackup) {
		return nil
	}
	current, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if current.Policy.Revision != observed.Policy.Revision {
		return errors.New("conflict")
	}
	if pending && current.Preparation.State == statePending {
		s.activeCancel()
		return nil
	}
	if current.Operation == nil || current.Operation.State != stateRunning ||
		current.Preparation.State != stateRunning || current.Operation.Kind != choiceBackup ||
		(!pending && current.Operation.ID != observed.Operation.ID) {
		return errors.New("conflict")
	}
	s.activeCancel()
	return nil
}

// approved reports whether cleanup may mutate rows for the saved revision.
func approved(r *record) bool {
	return r.Policy.anyEnabled() && r.Preparation.State == stateReady && r.ApprovedRevision == r.Policy.Revision &&
		(r.Preparation.Choice == choiceSkip || r.Receipt != "")
}

func operationBusy(r *record) bool {
	return (r.Operation != nil && r.Operation.State == stateRunning) ||
		r.Preparation.State == statePending || r.Preparation.State == stateRunning
}

// activeOperation reports whether id still names the running operation. A cancel
// that committed between the tick's read and this check must still stop a batch.
func activeOperation(r *record, id string) bool {
	return r.Operation != nil && r.Operation.ID == id && r.Operation.State == stateRunning
}

// currentID identifies the operation the durable record still carries, so a
// missing one compares as empty rather than as a mismatch.
func currentID(r *record) string {
	if r.Operation == nil {
		return ""
	}
	return r.Operation.ID
}

func finishOperation(r *record, state, code string, now time.Time) {
	if r.Operation == nil {
		return
	}
	r.Operation.State = state
	r.Operation.Error = code
	r.Operation.FinishedAt = &now
	if r.Operation.Kind == kindAnalysis {
		r.LastAnalysis = r.Operation
	}
	if r.Operation.Kind == kindCleanup {
		r.LastRun = r.Operation
	}
}

// scheduleNextPass keeps an armed policy checking daily after any cleanup pass
// ends, including a cancelled or failed one.
func scheduleNextPass(r *record, now time.Time) {
	if r.Operation == nil || r.Operation.Kind != kindCleanup || !approved(r) {
		return
	}
	next := now.Add(24 * time.Hour)
	r.NextDueAt = &next
}
