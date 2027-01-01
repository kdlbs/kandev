// Package detailpacking compresses retained detail of quiet tasks in the
// background.
package detailpacking

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/system/maintenance"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const (
	defaultInterval      = time.Hour
	defaultPauseInterval = time.Minute
	defaultYield         = 25 * time.Millisecond
	defaultMaxRows       = 50
	defaultMaxBytes      = 4 << 20
	defaultWorkTimeout   = 250 * time.Millisecond
	defaultQuietPeriod   = 7 * 24 * time.Hour
	maxRetryBackoff      = 5 * time.Minute
)

// Repository runs one bounded and atomic batch of detail packing.
type Repository interface {
	RunDetailPackingBatch(context.Context, models.DetailPackingBatchOptions) (models.DetailPackingBatchResult, error)
}

type Options struct {
	Interval      time.Duration
	PauseInterval time.Duration
	Yield         time.Duration
	MaxRows       int
	MaxBytes      int64
	WorkTimeout   time.Duration
	QuietPeriod   time.Duration
	RetryDelay    func(int) time.Duration
	After         func(time.Duration) <-chan time.Time
	Now           func() time.Time
	Logger        *logger.Logger
	Paused        func(context.Context) (bool, error)
	OnSnapshot    func(Snapshot)
}

// Snapshot contains only aggregate counts and bytes.
type Snapshot struct {
	Duration          time.Duration
	Candidates        int
	SessionsCompleted int
	RowsPacked        int
	RowsSkipped       int
	OriginalBytes     int64
	SummaryBytes      int64
	PackedBytes       int64
	Failed            bool
	FailureReason     string
}

type Worker struct {
	repo Repository
	pool *db.Pool
	opts Options

	lifecycleMu sync.Mutex
	mu          sync.Mutex
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

func New(repo Repository, pool *db.Pool, options Options) *Worker {
	options = normalizeOptions(options)
	return &Worker{repo: repo, pool: pool, opts: options}
}

func normalizeOptions(options Options) Options {
	if options.Interval <= 0 {
		options.Interval = defaultInterval
	}
	if options.PauseInterval <= 0 {
		options.PauseInterval = defaultPauseInterval
	}
	if options.Yield <= 0 {
		options.Yield = defaultYield
	}
	if options.MaxRows <= 0 || options.MaxRows > defaultMaxRows {
		options.MaxRows = defaultMaxRows
	}
	if options.MaxBytes <= 0 || options.MaxBytes > defaultMaxBytes {
		options.MaxBytes = defaultMaxBytes
	}
	if options.WorkTimeout <= 0 {
		options.WorkTimeout = defaultWorkTimeout
	}
	if options.QuietPeriod <= 0 {
		options.QuietPeriod = defaultQuietPeriod
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.After == nil {
		options.After = time.After
	}
	if options.RetryDelay == nil {
		options.RetryDelay = jitteredRetryDelay
	}
	return options
}

func (w *Worker) Start(ctx context.Context) error {
	if w == nil || w.repo == nil || w.pool == nil {
		return errors.New("detail packing worker requires a repository and database pool")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if writer := w.pool.Writer(); writer != nil && writer.DriverName() != dialect.SQLite3 {
		return nil
	}
	w.lifecycleMu.Lock()
	defer w.lifecycleMu.Unlock()
	w.mu.Lock()
	if w.cancel != nil {
		w.mu.Unlock()
		return nil
	}
	workerCtx, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.wg.Add(1)
	w.mu.Unlock()
	go w.loop(workerCtx)
	return nil
}

func (w *Worker) Stop() {
	if w == nil {
		return
	}
	w.lifecycleMu.Lock()
	defer w.lifecycleMu.Unlock()
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.mu.Unlock()
	if cancel != nil {
		cancel()
		w.wg.Wait()
	}
}

func (w *Worker) loop(ctx context.Context) {
	defer w.wg.Done()
	attempt := 0
	for ctx.Err() == nil {
		delay, ok := w.loopIteration(ctx, &attempt)
		if !ok || !w.wait(ctx, delay) {
			return
		}
	}
}

func (w *Worker) loopIteration(ctx context.Context, attempt *int) (time.Duration, bool) {
	paused, err := w.paused(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return 0, false
		}
		*attempt++
		w.report(Snapshot{Failed: true, FailureReason: classifyError(err)})
		return w.opts.RetryDelay(*attempt), true
	}
	if paused {
		*attempt = 0
		return w.opts.PauseInterval, true
	}
	release, acquired := maintenance.ForPool(w.pool).TryAcquire()
	if !acquired {
		return w.opts.PauseInterval, true
	}
	started := time.Now()
	result, batchErr := w.runBatch(ctx)
	duration := time.Since(started)
	release()
	if batchErr != nil {
		if ctx.Err() != nil {
			return 0, false
		}
		*attempt++
		w.report(Snapshot{Duration: duration, Failed: true, FailureReason: classifyError(batchErr)})
		return w.opts.RetryDelay(*attempt), true
	}
	*attempt = 0
	snapshot := snapshotFromBatch(result)
	snapshot.Duration = duration
	w.report(snapshot)
	if result.Continuation {
		return w.opts.Yield, true
	}
	return w.opts.Interval, true
}

func (w *Worker) paused(ctx context.Context) (bool, error) {
	if w.opts.Paused == nil {
		return false, nil
	}
	return w.opts.Paused(ctx)
}

func (w *Worker) runBatch(ctx context.Context) (models.DetailPackingBatchResult, error) {
	now := w.opts.Now()
	return w.repo.RunDetailPackingBatch(ctx, models.DetailPackingBatchOptions{
		Now:         now,
		Cutoff:      now.Add(-w.opts.QuietPeriod),
		MaxRows:     w.opts.MaxRows,
		MaxBytes:    w.opts.MaxBytes,
		WorkTimeout: w.opts.WorkTimeout,
	})
}

func snapshotFromBatch(result models.DetailPackingBatchResult) Snapshot {
	return Snapshot{
		Candidates:        result.Candidates,
		SessionsCompleted: result.SessionsCompleted,
		RowsPacked:        result.RowsPacked,
		RowsSkipped:       result.RowsSkipped,
		OriginalBytes:     result.OriginalBytes,
		SummaryBytes:      result.SummaryBytes,
		PackedBytes:       result.PackedBytes,
	}
}

func (w *Worker) report(snapshot Snapshot) {
	if w.opts.OnSnapshot != nil {
		w.opts.OnSnapshot(snapshot)
	}
	if w.opts.Logger == nil {
		return
	}
	fields := []zap.Field{
		zap.Bool("failed", snapshot.Failed),
		zap.Int("candidates", snapshot.Candidates),
		zap.Int("sessions_completed", snapshot.SessionsCompleted),
		zap.Int("rows_packed", snapshot.RowsPacked),
		zap.Int("rows_skipped", snapshot.RowsSkipped),
		zap.Int64("original_bytes", snapshot.OriginalBytes),
		zap.Int64("summary_bytes", snapshot.SummaryBytes),
		zap.Int64("packed_bytes", snapshot.PackedBytes),
	}
	if snapshot.Failed {
		fields = append(fields, zap.String("failure_reason", snapshot.FailureReason))
		w.opts.Logger.Warn("task_detail_packing.batch", fields...)
		return
	}
	w.opts.Logger.Info("task_detail_packing.batch", fields...)
}

func (w *Worker) wait(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	select {
	case <-ctx.Done():
		return false
	case <-w.opts.After(delay):
		return ctx.Err() == nil
	}
}

func classifyError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "deadline"
	}
	return "storage"
}

func jitteredRetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	bound := time.Second
	for i := 1; i < attempt && bound < maxRetryBackoff; i++ {
		bound *= 2
	}
	if bound > maxRetryBackoff {
		bound = maxRetryBackoff
	}
	minimum := bound / 2
	return minimum + time.Duration(rand.Int64N(int64(bound-minimum)+1))
}
