package cleanup

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/system/database"
)

const (
	defaultPageRows           = 200
	defaultPageBytes          = 4 << 20
	defaultStorageCachePeriod = 15 * time.Second
	previewLifetime           = 24 * time.Hour
)

// DatabaseProvider is the measurement surface supplied by the database page.
type DatabaseProvider interface {
	StatsContext(context.Context) (database.Stats, error)
	RetryLogicalStats() bool
	Generation() uint64
}

// Options configures the cleanup coordinator.
type Options struct {
	Now          func() time.Time
	Candidates   CleanupCandidates
	Database     DatabaseProvider
	DatabasePath string
	HomeDir      string
	// MaxAnalysisRows and MaxAnalysisDuration are retained for callers that
	// still set the old analysis caps. Analysis now continues across bounded
	// pages until complete instead of stopping at a total cap.
	MaxAnalysisRows     int64
	MaxAnalysisDuration time.Duration
	PageRows            int
	PageBytes           int64
	StorageCacheTTL     time.Duration
	Log                 func(context.Context, string, error)
	CreateBackup        func(context.Context) (string, error)
	VerifyBackup        func(context.Context, string) error
	Changed             func(context.Context, []string)
	HistoryCleanup      func(context.Context) error
	Vacuum              func(context.Context, func(context.Context) error) (VacuumResult, error)
	FreeSpace           func(string) (int64, error)
	BackupRequirement   func(context.Context) (int64, error)
	ShrinkReserve       int64
	// BackupContentBytes measures content a backup copies besides the database.
	// It may run Git, so only backup preparation calls it.
	BackupContentBytes func(context.Context) (int64, error)
	MeasureVolumes     func(context.Context) (VolumeMeasurement, error)
	RunStepDelay       time.Duration
}

// VacuumResult is the measured database rewrite result supplied by the
// database owner.
type VacuumResult struct {
	SizeBefore     int64
	SizeAfter      int64
	ReclaimedBytes int64
}

// VolumeMeasurement is a fresh on-disk measurement of the cleanup volumes.
type VolumeMeasurement struct {
	Database *int64
	WAL      *int64
	Backups  *int64
	Recovery *int64
	DiskFree *int64
	Measured bool
	Reason   string
}

// Service coordinates storage measurement, bounded analysis, review and runs.
type Service struct {
	pool *db.Pool
	opts Options
	wake chan struct{}

	mu           sync.Mutex
	lifecycleMu  sync.Mutex
	admissionMu  sync.RWMutex
	closed       bool
	cancel       context.CancelFunc
	activeCancel context.CancelFunc
	activeID     string
	wg           sync.WaitGroup

	storageMu    sync.Mutex
	storageCache *storageCacheEntry

	tickMu      sync.Mutex
	previewMu   sync.Mutex
	previewSeen map[string]map[string]struct{}

	generationMu         sync.Mutex
	persistentGeneration uint64
	generationPath       string
	generationErr        error
}

func New(pool *db.Pool, options ...Options) *Service {
	opts := Options{}
	if len(options) > 0 {
		opts = options[0]
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.PageRows <= 0 || opts.PageRows > 200 {
		opts.PageRows = defaultPageRows
	}
	if opts.PageBytes <= 0 || opts.PageBytes > defaultPageBytes {
		opts.PageBytes = defaultPageBytes
	}
	if opts.StorageCacheTTL <= 0 {
		opts.StorageCacheTTL = defaultStorageCachePeriod
	}
	if opts.RunStepDelay <= 0 {
		opts.RunStepDelay = 5 * time.Millisecond
	}
	generationPath := cleanupGenerationPath(opts)
	svc := &Service{
		pool: pool, opts: opts, wake: make(chan struct{}, 1),
		previewSeen:    map[string]map[string]struct{}{},
		generationPath: generationPath,
	}
	svc.initGeneration()
	return svc
}

func (s *Service) supported() bool {
	return s.pool != nil && s.pool.Writer() != nil && s.pool.Writer().DriverName() == "sqlite3"
}

// Supported reports whether this build can use the SQLite cleanup owner.
func (s *Service) Supported() bool { return s.supported() }

func (s *Service) currentGeneration() uint64 {
	s.generationMu.Lock()
	stored := s.persistentGeneration
	s.generationMu.Unlock()
	var live uint64
	if s.opts.Database != nil {
		live = s.opts.Database.Generation()
	}
	return stored + live
}

var errServiceQuiesced = errors.New("quiesced")

func (s *Service) enterAdmission() (func(), error) {
	s.admissionMu.RLock()
	if s.closed {
		s.admissionMu.RUnlock()
		return nil, errServiceQuiesced
	}
	return s.admissionMu.RUnlock, nil
}

func (s *Service) serviceClosed() bool {
	s.admissionMu.RLock()
	defer s.admissionMu.RUnlock()
	return s.closed
}

func (s *Service) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) changeAndInvalidateStorage(ctx context.Context, fn func(*record, *sqlx.Tx) error) (record, error) {
	r, err := s.change(ctx, fn)
	if err == nil {
		s.invalidateStorageCache()
	}
	return r, err
}

func (s *Service) logFailure(ctx context.Context, message string, err error) {
	if s.opts.Log != nil {
		s.opts.Log(ctx, message, err)
	}
}

// StartBackground starts the cleanup worker. It is safe to call once.
func (s *Service) StartBackground(ctx context.Context) { s.Start(ctx) }

// StopBackground joins the worker and its active step.
func (s *Service) StopBackground() { s.Stop() }

// Start launches the background coordinator once. A quiesced service cannot be
// reopened; create a new service after restore or reset.
func (s *Service) Start(ctx context.Context) {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if !s.supported() || s.closed {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return
	}
	worker, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.wg.Add(1)
	go s.loop(worker)
}

// Stop fences new admission, cancels pending work and joins the worker.
func (s *Service) Stop() {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.admissionMu.Lock()
	s.closed = true
	s.admissionMu.Unlock()
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	active := s.activeCancel
	s.mu.Unlock()
	if active != nil {
		active()
	}
	if cancel != nil {
		cancel()
		s.wg.Wait()
	}
	s.clearPreviewSeen()
}

func (s *Service) loop(ctx context.Context) {
	defer s.wg.Done()
	if err := s.reconcileRuns(ctx); err != nil {
		s.logFailure(ctx, "database cleanup run reconciliation failed", err)
	}
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for ctx.Err() == nil {
		if err := s.tick(ctx); err != nil {
			s.logFailure(ctx, "database cleanup tick failed", err)
		}
		if s.hasRunningWork(ctx) {
			if !waitContext(ctx, s.opts.RunStepDelay) {
				return
			}
			continue
		}
		if !s.waitForTick(ctx, timer) {
			return
		}
	}
}

func (s *Service) hasRunningWork(ctx context.Context) bool {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return false
	}
	return operationRunning(r.Operation) || runRunning(r.ActiveRun)
}

func operationRunning(op *Operation) bool {
	return op != nil && op.State == stateRunning
}

func runRunning(run *Run) bool {
	return run != nil && run.State == stateRunning
}

func waitContext(ctx context.Context, delay time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(delay):
		return true
	}
}

func (s *Service) waitForTick(ctx context.Context, timer *time.Timer) bool {
	timer.Reset(time.Minute)
	select {
	case <-ctx.Done():
		return false
	case <-s.wake:
		return true
	case <-timer.C:
		return true
	}
}

func (s *Service) tick(ctx context.Context) error {
	s.tickMu.Lock()
	defer s.tickMu.Unlock()
	if s.serviceClosed() {
		return errServiceQuiesced
	}
	if err := s.generationGuard(); err != nil {
		return err
	}
	if err := s.retryManifestDisposals(ctx); err != nil {
		return err
	}
	if err := s.cleanupExpiredManifests(ctx); err != nil {
		return err
	}
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if r.Adoption != nil && r.Adoption.Status == "blocked" && !runRunning(r.ActiveRun) && !operationRunning(r.Operation) {
		if adoptErr := s.AdoptLegacy(ctx); adoptErr != nil {
			if !errors.Is(adoptErr, ErrAdoptionBlocked) {
				return adoptErr
			}
			return nil
		}
		r, err = readRecord(ctx, s.pool.Reader())
		if err != nil {
			return err
		}
	}
	return s.runTickWork(ctx, r)
}

func (s *Service) runTickWork(ctx context.Context, r record) error {
	work, cancel := context.WithCancel(ctx)
	activeID := activeOperationID(r)
	s.mu.Lock()
	s.activeCancel = cancel
	s.activeID = activeID
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		s.activeCancel = nil
		s.activeID = ""
		s.mu.Unlock()
	}()
	if runRunning(r.ActiveRun) {
		return s.stepRun(work, r.ActiveRun.ID)
	}
	if !operationRunning(r.Operation) {
		if s.opts.HistoryCleanup != nil {
			if cleanupErr := s.opts.HistoryCleanup(ctx); cleanupErr != nil {
				s.logFailure(ctx, "database cleanup history archive cleanup failed", cleanupErr)
			}
		}
		return s.stepSchedule(work)
	}
	if r.Operation.Kind == operationKindAnalysis {
		return s.stepAnalysis(work, r.Operation.ID)
	}
	return nil
}

func activeOperationID(r record) string {
	if runRunning(r.ActiveRun) {
		return r.ActiveRun.ID
	}
	if operationRunning(r.Operation) {
		return r.Operation.ID
	}
	return ""
}

// Analyze starts one bounded analysis and returns its operation/preview ID.
func (s *Service) Analyze(ctx context.Context, selection Selection) (string, error) {
	if !s.supported() || s.opts.Candidates == nil {
		return "", errors.New(errorCodeUnsupported)
	}
	release, err := s.enterAdmission()
	if err != nil {
		return "", err
	}
	defer release()
	if err := s.generationGuard(); err != nil {
		return "", err
	}
	now := s.now()
	normalized, err := NormalizeSelection(selection, now)
	if err != nil {
		return "", err
	}
	id := newOperationID()
	operation := buildAnalysisOperation(id, normalized, s.capabilities(ctx), now, s.currentGeneration())
	replacedPreviewID, err := s.activateAnalysis(ctx, operation)
	if err != nil {
		return "", err
	}
	if replacedPreviewID != "" {
		s.forgetPreview(replacedPreviewID)
	}
	s.notify()
	return id, nil
}

func (s *Service) activateAnalysis(ctx context.Context, operation *Operation) (string, error) {
	replacedPreviewID := ""
	_, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if operationRunning(r.Operation) || runRunning(r.ActiveRun) {
			return errors.New("busy")
		}
		if r.Operation != nil && r.Operation.Kind == operationKindAnalysis && r.Operation.ID != "" {
			replacedPreviewID = r.Operation.ID
			if err := deleteManifestTx(ctx, tx, r.Operation.ID); err != nil {
				return err
			}
		}
		r.Operation = operation
		return nil
	})
	return replacedPreviewID, err
}

// Cancel stops the named running operation. Only cancellation between bounded
// pages is possible; committed work stays reported.
func (s *Service) Cancel(ctx context.Context, id string) (Status, error) {
	release, admitErr := s.enterAdmission()
	if admitErr != nil {
		return Status{}, admitErr
	}
	defer release()
	now := s.now()
	cancelledRun := false
	_, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if r.ActiveRun != nil && r.ActiveRun.ID == id {
			if r.ActiveRun.State != stateRunning {
				return errors.New("conflict")
			}
			if r.ActiveRun.Phase == phaseShrinking {
				return errors.New("shrink_in_progress")
			}
			r.ActiveRun.CancelRequested = true
			r.ActiveRun.UpdatedAt = now
			cancelledRun = true
			return nil
		}
		if r.Operation == nil || r.Operation.ID != id {
			return errors.New("conflict")
		}
		if r.Operation.State != stateRunning {
			return errors.New("conflict")
		}
		r.Operation.State = stateCancelled
		r.Operation.Phase = stateCancelled
		r.Operation.FinishedAt = &now
		r.Operation.UpdatedAt = now
		r.Operation.Partial = true
		r.Operation.LimitReached = false
		r.Operation.Coverage.Complete = false
		r.Operation.Coverage.Partial = true
		r.Operation.Coverage.Reason = stateCancelled
		return deleteManifestTx(ctx, tx, r.Operation.ID)
	})
	if err != nil {
		return Status{}, err
	}
	s.forgetPreview(id)
	if !cancelledRun {
		s.mu.Lock()
		if s.activeCancel != nil && s.activeID == id {
			s.activeCancel()
		}
		s.mu.Unlock()
	}
	s.notify()
	return s.Get(ctx, true)
}

// Get returns the status view for the requested audience.
func (s *Service) Get(ctx context.Context, admin bool) (Status, error) {
	return s.getStatus(ctx, admin, "")
}

// GetRun looks up a retained administrator run receipt by run ID.
func (s *Service) GetRun(ctx context.Context, runID string) (Status, error) {
	return s.getStatus(ctx, true, runID)
}

func (s *Service) getStatus(ctx context.Context, admin bool, requestedRunID string) (Status, error) {
	now := s.now()
	status := Status{
		Supported:    s.supported(),
		Generation:   s.currentGeneration(),
		Phase:        "idle",
		Capabilities: s.capabilities(ctx),
	}
	if err := s.generationGuard(); err != nil {
		status.Phase = "error"
		return status, err
	}
	status.Storage = s.storageStatus(ctx, admin)
	if !s.supported() {
		return status, nil
	}
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		status.Phase = "error"
		return status, err
	}
	if admin {
		status.Schedule = scheduleView(r.Schedule)
		status.Adoption = adoptionView(r.Adoption)
	}
	if requestedRunID != "" && admin {
		status.RunLookup = &RunLookupView{RunID: requestedRunID}
		view := lookupRunView(&status, &r, requestedRunID)
		if view == nil {
			return status, nil
		}
		status.RunLookup.Retained = true
		status.Run = view
		status.OperationID = view.ID
		if view.State == stateRunning {
			status.Active = &OperationView{
				ID: view.ID, Kind: "cleanup", State: view.State, Phase: view.Phase,
				StartedAt: view.StartedAt, UpdatedAt: view.UpdatedAt,
				FinishedAt: view.FinishedAt, Error: view.Error,
			}
			status.Phase = view.Phase
		}
		return status, nil
	}
	if applyActiveRunStatus(&status, r.ActiveRun, admin) {
		return status, nil
	}
	if r.LastRun != nil && admin {
		setAdminRunView(&status, r.LastRun)
	}
	if r.Operation == nil {
		return status, nil
	}
	applyOperationStatus(&status, r.Operation, admin, now)
	return status, nil
}

func lookupRunView(status *Status, r *record, runID string) *RunView {
	for _, run := range []*Run{r.ActiveRun, r.LastRun} {
		if run == nil || run.ID != runID {
			continue
		}
		copy := *run
		view := runView(&copy)
		view.Stale = copy.Generation != status.Generation
		return &view
	}
	for index := range r.RunHistory {
		if r.RunHistory[index].ID == runID {
			view := r.RunHistory[index]
			view.Stale = view.Generation != 0 && view.Generation != status.Generation
			return &view
		}
	}
	return nil
}

// cleanupExpiredManifests removes candidate pages after an analysis preview
// expires, while retaining the terminal estimate and any run-owned manifest.
func (s *Service) cleanupExpiredManifests(ctx context.Context) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	op := expiredAnalysisManifest(&r, s.now())
	if op == nil {
		return nil
	}
	var exists bool
	if err := sqlx.GetContext(ctx, s.pool.Reader(), &exists, s.pool.Reader().Rebind(
		`SELECT EXISTS(SELECT 1 FROM settings WHERE key=? OR key LIKE ?)`,
	), previewManifestKey(op.ID), previewManifestPageKeyPrefix(op.ID)+"%"); err != nil || !exists {
		return err
	}
	_, err = s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		current := expiredAnalysisManifest(r, s.now())
		if current == nil {
			return nil
		}
		disposeManifestTx(ctx, r, tx, current.ID)
		return nil
	})
	if err == nil {
		s.forgetPreview(op.ID)
	}
	return err
}

func expiredAnalysisManifest(r *record, now time.Time) *Operation {
	op := r.Operation
	if op == nil || op.Kind != operationKindAnalysis || op.State == stateRunning ||
		op.ExpiresAt == nil || now.Before(*op.ExpiresAt) {
		return nil
	}
	if r.ActiveRun != nil && (r.ActiveRun.PreviewID == op.ID || r.ActiveRun.ID == op.ID) {
		return nil
	}
	return op
}

func buildOperationView(op *Operation, admin, stale, expired bool) OperationView {
	if !admin {
		return OperationView{
			State:     op.State,
			Phase:     op.Phase,
			UpdatedAt: op.UpdatedAt,
		}
	}
	view := OperationView{
		ID: op.ID, Kind: op.Kind, State: op.State, Phase: op.Phase,
		Scope: op.Scope, SelectionDigest: op.SelectionDigest,
		Categories:    append([]CategoryEstimate(nil), op.Categories...),
		SelectedBytes: op.SelectedBytes, Coverage: op.Coverage,
		Checked: op.Checked, Skipped: op.Skipped,
		StartedAt: op.StartedAt, FinishedAt: op.FinishedAt, UpdatedAt: op.UpdatedAt,
		ExpiresAt: op.ExpiresAt, Expired: expired, Stale: stale,
		Error: op.Error, ManifestDigest: op.ManifestDigest,
	}
	if op.Kind == operationKindAnalysis {
		view.PreviewID = op.PreviewID
	}
	return view
}

func (s *Service) capabilities(ctx context.Context) []CategoryCapability {
	reason := ""
	if !s.supported() {
		reason = "unsupported_engine"
	} else if s.opts.Candidates == nil {
		reason = errorCodeUnsupported
	}
	if reason != "" {
		out := make([]CategoryCapability, 0, len(categoryOrder))
		for _, definition := range categoryOrder {
			out = append(out, CategoryCapability{ID: definition.ID, Group: definition.Group, Available: false, Reason: reason})
		}
		return out
	}
	var provided map[string]CategoryCapability
	if reporter, ok := s.opts.Candidates.(CleanupCapabilities); ok {
		provided = map[string]CategoryCapability{}
		for _, capability := range reporter.Capabilities(ctx) {
			provided[capability.ID] = capability
		}
	}
	out := make([]CategoryCapability, 0, len(categoryOrder))
	for _, definition := range categoryOrder {
		capability := CategoryCapability{ID: definition.ID, Group: definition.Group, Available: true}
		if provided != nil {
			if given, ok := provided[definition.ID]; ok {
				capability = given
				capability.ID = definition.ID
				capability.Group = definition.Group
			} else {
				capability.Available = false
				capability.Reason = errorCodeUnsupported
			}
		}
		out = append(out, capability)
	}
	return out
}

// InvalidateDatabase drops cached measurements and cancels work tied to a
// replaced database generation. It returns an error when the persistent
// generation cannot be advanced, so quiesce callers abort before replacing data.
func (s *Service) InvalidateDatabase() error {
	err := s.bumpPersistentGeneration()
	s.invalidateStorageCache()
	s.mu.Lock()
	if s.activeCancel != nil {
		s.activeCancel()
	}
	s.mu.Unlock()
	s.clearPreviewSeen()
	return err
}

func (s *Service) clearPreviewSeen() {
	s.previewMu.Lock()
	s.previewSeen = map[string]map[string]struct{}{}
	s.previewMu.Unlock()
}
