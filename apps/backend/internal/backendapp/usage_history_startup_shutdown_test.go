package backendapp

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	analyticsrepository "github.com/kandev/kandev/internal/analytics/repository"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/usagehistory"
)

type startupUsageWorkerStore struct {
	started   chan struct{}
	joined    chan struct{}
	startOnce sync.Once
	joinOnce  sync.Once
	mu        sync.Mutex
	runs      int
}

func newStartupUsageWorkerStore() *startupUsageWorkerStore {
	return &startupUsageWorkerStore{started: make(chan struct{}), joined: make(chan struct{})}
}

func (s *startupUsageWorkerStore) RunUsageHistoryProjectionBatch(ctx context.Context, _ int) (bool, error) {
	s.mu.Lock()
	s.runs++
	s.mu.Unlock()
	s.startOnce.Do(func() { close(s.started) })
	defer s.joinOnce.Do(func() { close(s.joined) })
	<-ctx.Done()
	return false, ctx.Err()
}

func (s *startupUsageWorkerStore) runCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runs
}

type startupUsageFakeRepo struct {
	analyticsrepository.Repository
	store           *startupUsageWorkerStore
	mu              sync.Mutex
	toggleCalls     int
	lastEnabled     *bool
	reconcileCalls  int
	resumeErr       error
	reconcileHook   func()
	supportsToggle  bool
	supportsReconc  bool
	supportsProject bool
}

func newStartupUsageFakeRepo() *startupUsageFakeRepo {
	return &startupUsageFakeRepo{
		store:           newStartupUsageWorkerStore(),
		supportsToggle:  true,
		supportsReconc:  true,
		supportsProject: true,
	}
}

func (r *startupUsageFakeRepo) AdmitBindingTx(context.Context, *sqlx.Tx, usagehistory.Binding) error {
	return nil
}
func (r *startupUsageFakeRepo) RetainNativeUsageTx(context.Context, *sqlx.Tx, usagehistory.NativeUsage) error {
	return nil
}
func (r *startupUsageFakeRepo) SetUsageHistoryEnabled(enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.toggleCalls++
	copy := enabled
	r.lastEnabled = &copy
}
func (r *startupUsageFakeRepo) ResumeUsageHistoryAfterDisabledPeriod(context.Context) error {
	r.mu.Lock()
	r.reconcileCalls++
	hook, err := r.reconcileHook, r.resumeErr
	r.mu.Unlock()
	if hook != nil {
		hook()
	}
	return err
}
func (r *startupUsageFakeRepo) ReopenUsageHistoryAfterDisabledPeriod(context.Context) error {
	r.mu.Lock()
	r.reconcileCalls++
	hook, err := r.reconcileHook, r.resumeErr
	r.mu.Unlock()
	if hook != nil {
		hook()
	}
	return err
}
func (r *startupUsageFakeRepo) RunUsageHistoryProjectionBatch(ctx context.Context, limit int) (bool, error) {
	return r.store.RunUsageHistoryProjectionBatch(ctx, limit)
}
func (r *startupUsageFakeRepo) counts() (toggles, reconciles int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.toggleCalls, r.reconcileCalls
}

// Capability-specific wrappers expose only selected optional interfaces.
type startupUsageBaseRepo struct {
	analyticsrepository.Repository
	store   *startupUsageWorkerStore
	mu      sync.Mutex
	toggles int
}

func (r *startupUsageBaseRepo) AdmitBindingTx(context.Context, *sqlx.Tx, usagehistory.Binding) error {
	return nil
}
func (r *startupUsageBaseRepo) RetainNativeUsageTx(context.Context, *sqlx.Tx, usagehistory.NativeUsage) error {
	return nil
}

type startupUsageNoToggleRepo struct{ *startupUsageBaseRepo }

type startupUsageNoReconcileRepo struct{ *startupUsageBaseRepo }

func (r *startupUsageNoReconcileRepo) SetUsageHistoryEnabled(bool) {
	r.mu.Lock()
	r.toggles++
	r.mu.Unlock()
}

type startupUsageNoProjectionRepo struct{ *startupUsageBaseRepo }

func (r *startupUsageNoProjectionRepo) SetUsageHistoryEnabled(bool) {
	r.mu.Lock()
	r.toggles++
	r.mu.Unlock()
}
func (r *startupUsageNoProjectionRepo) ResumeUsageHistoryAfterDisabledPeriod(context.Context) error {
	return nil
}
func (r *startupUsageNoProjectionRepo) ReopenUsageHistoryAfterDisabledPeriod(context.Context) error {
	return nil
}

type startupUsageAnalyticsSeam struct {
	repo         analyticsrepository.Repository
	cleanupCalls int
}

func injectStartupAnalytics(t *testing.T) (*startupUsageAnalyticsSeam, func()) {
	t.Helper()
	original := provideAnalyticsRepository
	seam := &startupUsageAnalyticsSeam{}
	provideAnalyticsRepository = func(_ *sqlx.DB, _ *sqlx.DB) (analyticsrepository.Repository, func() error, error) {
		return seam.repo, func() error {
			seam.cleanupCalls++
			return nil
		}, nil
	}
	restored := false
	restore := func() {
		if !restored {
			restored = true
			provideAnalyticsRepository = original
		}
	}
	t.Cleanup(restore)
	return seam, restore
}

func requireStartupClosed(t *testing.T, channel <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-channel:
	default:
		t.Fatal(message)
	}
}

func requireStartupChannelOpen(t *testing.T, channel <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-channel:
		t.Fatal(message)
	default:
	}
}

// @covers AC-COSTS-USAGE-STARTUP-001.3 AC-COSTS-USAGE-STARTUP-002.1
func TestUsageHistoryStartupShutdown(t *testing.T) {
	ctx := context.Background()
	newEngine := func(t *testing.T) *usageStartupEngine {
		t.Helper()
		scrubUsageStartupEnvironment(t)
		return newUsageStartupEngine(t, false)
	}
	reopenReal := func(t *testing.T, engine *usageStartupEngine, cfg *config.Config) {
		t.Helper()
		pool, repos, closeRepos := bootUsageStartupRepositories(t, ctx, cfg)
		require.NotNil(t, pool)
		require.NotNil(t, repos.Task)
		if cfg.Features.UsageHistory {
			require.NotNil(t, repos.usageHistoryControl)
		}
		closeRepos()
	}

	t.Run("flag_read_failure_cleans_up_and_reopens", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		originalApply := applyStartupRuntimeFlagsForStorage
		applyStartupRuntimeFlagsForStorage = func(context.Context, *config.Config, *Repositories, *logger.Logger) bool { return false }
		t.Cleanup(func() { applyStartupRuntimeFlagsForStorage = originalApply })

		cfg := engine.freshConfig(startupBoolPtr(true))
		_, _, _, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
		require.Error(t, err)
		toggles, reconciles := fake.counts()
		require.Zero(t, toggles, "unresolved flags must not activate either store")
		require.Zero(t, reconciles, "unresolved flags must not reconcile the toggle")
		require.Equal(t, 1, seam.cleanupCalls, "analytics cleanup must run on unresolved boot")
		requireStartupChannelOpen(t, fake.store.started, "no projection worker may start on unresolved boot")

		applyStartupRuntimeFlagsForStorage = originalApply
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	t.Run("reconciliation_failure_prevents_worker_and_cleans_up", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		fake.resumeErr = errors.New("injected reconciliation failure")
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cfg := engine.freshConfig(startupBoolPtr(true))
		_, _, _, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
		require.ErrorContains(t, err, "injected reconciliation failure")
		toggles, reconciles := fake.counts()
		require.Equal(t, 1, toggles)
		require.Equal(t, 1, reconciles)
		require.Equal(t, 1, seam.cleanupCalls)
		requireStartupChannelOpen(t, fake.store.started, "reconciliation failure must not start a worker")
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	t.Run("later_validation_failure_happens_before_usage_activation", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cfg := engine.freshConfig(startupBoolPtr(true))
		cfg.Features.MultiTenancy = true
		cfg.Features.Auth = false
		_, _, _, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
		require.ErrorContains(t, err, "validate resolved feature configuration")
		toggles, reconciles := fake.counts()
		require.Zero(t, toggles, "usage activation must run after resolved flag validation")
		require.Zero(t, reconciles)
		require.Equal(t, 1, seam.cleanupCalls)
		requireStartupChannelOpen(t, fake.store.started, "later validation failure must not start a worker")
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	t.Run("cancellation_before_worker_start_cleans_up", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		cancelCtx, cancel := context.WithCancel(ctx)
		fake.reconcileHook = cancel
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cfg := engine.freshConfig(startupBoolPtr(true))
		_, _, _, err := provideRepositories(cancelCtx, cfg, nil, "startup-shutdown")
		require.Error(t, err)
		toggles, reconciles := fake.counts()
		require.Equal(t, 1, toggles)
		require.Equal(t, 1, reconciles)
		require.Equal(t, 1, seam.cleanupCalls)
		requireStartupChannelOpen(t, fake.store.started, "canceled startup must not start a worker")
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	t.Run("canceled_construction_opens_no_store", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cancelCtx, cancel := context.WithCancel(ctx)
		cancel()
		_, _, _, err := provideRepositories(cancelCtx, engine.freshConfig(startupBoolPtr(true)), nil, "startup-shutdown")
		require.ErrorIs(t, err, context.Canceled)
		require.Zero(t, seam.cleanupCalls, "nothing was constructed for a canceled startup")
		toggles, reconciles := fake.counts()
		require.Zero(t, toggles)
		require.Zero(t, reconciles)
		requireStartupChannelOpen(t, fake.store.started, "canceled construction must not start a worker")
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	for _, missing := range []struct {
		name   string
		repo   func(*startupUsageFakeRepo) analyticsrepository.Repository
		errMsg string
	}{
		{name: "analytics_toggle_support_required", repo: func(f *startupUsageFakeRepo) analyticsrepository.Repository {
			return &startupUsageNoToggleRepo{&startupUsageBaseRepo{store: f.store}}
		}, errMsg: "does not support usage history toggle"},
		{name: "analytics_reconciliation_support_required", repo: func(f *startupUsageFakeRepo) analyticsrepository.Repository {
			return &startupUsageNoReconcileRepo{&startupUsageBaseRepo{store: f.store}}
		}, errMsg: "does not support usage history resume"},
		{name: "analytics_projection_support_required", repo: func(f *startupUsageFakeRepo) analyticsrepository.Repository {
			return &startupUsageNoProjectionRepo{&startupUsageBaseRepo{store: f.store}}
		}, errMsg: "does not support usage history projection"},
	} {
		t.Run(missing.name, func(t *testing.T) {
			engine := newEngine(t)
			fake := newStartupUsageFakeRepo()
			seam, restoreAnalytics := injectStartupAnalytics(t)
			seam.repo = missing.repo(fake)
			cfg := engine.freshConfig(startupBoolPtr(true))
			_, _, _, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
			require.ErrorContains(t, err, missing.errMsg)
			require.Equal(t, 1, seam.cleanupCalls)
			requireStartupChannelOpen(t, fake.store.started, "missing capability must not start a worker")
			restoreAnalytics()
			reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
		})
	}

	t.Run("restore_joins_worker_before_pool_close", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cfg := engine.freshConfig(startupBoolPtr(true))
		pool, repos, cleanups, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
		require.NoError(t, err)
		cleanup := registerRepositoryCleanups(t, cleanups)
		require.NotNil(t, repos.usageHistoryControl)
		<-fake.store.started
		require.Greater(t, len(cleanups), 1)
		// The worker stop is appended last so the reverse cleanup order joins it first.
		require.NoError(t, cleanup.run(len(cleanups)-1))
		requireStartupClosed(t, fake.store.joined, "restore must join the active projection worker")
		var one int
		require.NoError(t, pool.Writer().GetContext(ctx, &one, `SELECT 1`), "pool must remain open until after the worker joins")
		for i := len(cleanups) - 2; i >= 0; i-- {
			require.NoError(t, cleanup.run(i))
		}
		require.Equal(t, 1, seam.cleanupCalls)
		require.Error(t, pool.Writer().GetContext(ctx, &one, `SELECT 1`), "pool must close after cleanup")
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	t.Run("restore_permanently_closes_while_paused", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cfg := engine.freshConfig(startupBoolPtr(true))
		_, repos, cleanups, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
		require.NoError(t, err)
		cleanup := registerRepositoryCleanups(t, cleanups)
		control := repos.usageHistoryControl
		require.NotNil(t, control)
		<-fake.store.started
		require.NoError(t, control.pause())
		requireStartupClosed(t, fake.store.joined, "pause must join the active worker")
		holdClosed := false
		control.mu.Lock()
		control.beforeStop = func() error { holdClosed = true; return nil }
		control.mu.Unlock()
		require.NoError(t, repos.UsageHistoryStop())
		require.True(t, holdClosed, "restore must release the held reader before closing")
		require.ErrorIs(t, control.resume(), context.Canceled)
		require.Equal(t, 1, fake.store.runCount(), "a late E2E resume cannot resurrect a closed projection")
		for i := len(cleanups) - 1; i >= 0; i-- {
			require.NoError(t, cleanup.run(i))
		}
		require.Equal(t, 1, seam.cleanupCalls)
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})
}

func (r *startupUsageFakeRepo) NotifyUsageProjection() {}

func (r *startupUsageBaseRepo) NotifyUsageProjection() {}
