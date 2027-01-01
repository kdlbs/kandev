package github

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const lockTestBound = 5 * time.Second

// lockTestClient answers branch-protection reads so required-review lookups are
// observable and can be gated.
type lockTestClient struct {
	*MockClient
	onProtection func()
}

func (c *lockTestClient) FetchBranchProtection(context.Context, string, string, string) (BranchProtection, error) {
	if c.onProtection != nil {
		c.onProtection()
	}
	return BranchProtection{HasRule: true, RequiredApprovingReviewCount: 2}, nil
}

type lockTestFixture struct {
	poller *Poller
	svc    *Service
	store  *Store
	client *lockTestClient
}

// newWorkspaceLockService keeps the PAT read-lock callback installed by
// NewService. configureTestWorkspaceAuth replaces the resolver and drops it.
func newWorkspaceLockService(
	t *testing.T, source ConnectionSource, client Client, base *Service, store *Store,
) *Service {
	t.Helper()
	svc := NewService(client, AuthMethodPAT, nil, store, base.eventBus, base.logger)
	t.Cleanup(svc.Stop)
	connections := base.resolver.connections.(testConnectionReader)
	connections.workspaces[testWorkspaceID].Source = source
	svc.resolver.connections = connections
	svc.resolver.SetAutomationProvider(testAutomationCredentialProvider{client: client})
	return svc
}

func newLockTestFixture(t *testing.T) *lockTestFixture {
	t.Helper()
	poller, base, mock, store := setupPollerTest(t)
	client := &lockTestClient{MockClient: mock}
	poller.service = newWorkspaceLockService(t, ConnectionSourcePAT, client, base, store)
	seedTask(t, store, "task-1", false)
	return &lockTestFixture{poller: poller, svc: poller.service, store: store, client: client}
}

func (f *lockTestFixture) numberedWatch(t *testing.T) *PRWatch {
	t.Helper()
	watch, err := f.svc.CreatePRWatchForWorkspace(context.Background(), testWorkspaceID,
		"session-1", "task-1", "repo-1", "acme", "widget", 7, "feature")
	require.NoError(t, err)
	return watch
}

func (f *lockTestFixture) associate(t *testing.T, taskID string, pr *PR) {
	t.Helper()
	_, err := f.svc.AssociatePRWithTaskForWorkspace(context.Background(), testWorkspaceID, taskID, "repo-1", pr)
	require.NoError(t, err)
}

func (f *lockTestFixture) taskPR(t *testing.T, taskID string) *TaskPR {
	t.Helper()
	row, err := f.store.GetTaskPRByRepoAndNumber(context.Background(), taskID, "repo-1", 7)
	require.NoError(t, err)
	require.NotNil(t, row)
	return row
}

func (f *lockTestFixture) resolvePAT(ctx context.Context) error {
	_, err := f.svc.resolveAutomationClient(ctx, testWorkspaceID, "acme", "widget")
	return err
}

func (f *lockTestFixture) requireWorkspaceLockHeld(t *testing.T) {
	t.Helper()
	lock := f.svc.workspaceConnectionMutationLock(testWorkspaceID)
	if lock.TryRLock() {
		lock.RUnlock()
		t.Error("workspace mutation lock is not held before the watch lifecycle lock")
	}
}

func lockTestStatus(title, checks string) *PRStatus {
	now := time.Now().UTC()
	return &PRStatus{
		ChecksState: checks,
		PR: &PR{
			Number: 7, Title: title, State: prStateOpen, RepoOwner: "acme", RepoName: "widget",
			HTMLURL: "https://github.com/acme/widget/pull/7", HeadBranch: "feature", BaseBranch: "main",
			HeadSHA: "head", CreatedAt: now.Add(-time.Hour), UpdatedAt: now,
		},
	}
}

func runBounded(t *testing.T, fn func()) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	return done
}

func awaitBounded(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(lockTestBound):
		t.Fatalf("blocked: %s", what)
	}
}

// @covers AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.1
func TestPRStatusApplyReleasesPATWorkspaceConnection(t *testing.T) {
	apply := map[string]func(*testing.T, *lockTestFixture, *PRWatch, *PRStatus){
		"batched polling": func(_ *testing.T, f *lockTestFixture, w *PRWatch, st *PRStatus) {
			key := prStatusCacheKey(w.Owner, w.Repo, w.PRNumber)
			f.svc.applyBatchedNumberedWatch(context.Background(), "scope", w,
				map[string]*PRStatus{key: st}, time.Now().UTC(), false)
		},
		"REST polling": func(t *testing.T, f *lockTestFixture, w *PRWatch, st *PRStatus) {
			_, err := f.poller.applyPRStatusForWatch(context.Background(), w, st)
			assert.NoError(t, err)
		},
		"task sync": func(t *testing.T, f *lockTestFixture, _ *PRWatch, st *PRStatus) {
			assert.NoError(t, f.svc.SyncTaskPR(context.Background(), "task-1", st))
		},
	}
	for name, run := range apply {
		t.Run(name, func(t *testing.T) {
			f := newLockTestFixture(t)
			status := lockTestStatus("title", "success")
			if name == "task sync" {
				f.associate(t, "task-1", status.PR)
			}
			watch := f.numberedWatch(t)

			awaitBounded(t, name, runBounded(t, func() { run(t, f, watch, status) }))

			row := f.taskPR(t, "task-1")
			require.NotNil(t, row.RequiredReviews)
			require.Equal(t, 2, *row.RequiredReviews)
			awaitBounded(t, "later PAT resolution", runBounded(t, func() {
				assert.NoError(t, f.resolvePAT(context.Background()))
			}))
		})
	}

	t.Run("subscriber resolves the PAT", func(t *testing.T) {
		f := newLockTestFixture(t)
		watch := f.numberedWatch(t)
		status := lockTestStatus("title", "success")
		required := 1
		status.RequiredReviews = &required
		var resolved atomic.Int32
		_, err := f.svc.eventBus.Subscribe(events.GitHubTaskPRUpdated, func(ctx context.Context, _ *bus.Event) error {
			if err := f.resolvePAT(ctx); err != nil {
				return err
			}
			resolved.Add(1)
			return nil
		})
		require.NoError(t, err)

		awaitBounded(t, "apply with subscriber", runBounded(t, func() {
			_, applyErr := f.poller.applyPRStatusForWatch(context.Background(), watch, status)
			assert.NoError(t, applyErr)
		}))

		require.Positive(t, resolved.Load())
	})
}

// gateFirstEvent blocks the first task PR update inside its publisher, so the
// test can inspect and contend for the locks that publisher holds.
func (f *lockTestFixture) gateFirstEvent(
	t *testing.T, after func(context.Context),
) (entered <-chan struct{}, release func()) {
	t.Helper()
	enteredCh, releaseCh := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	_, err := f.svc.eventBus.Subscribe(events.GitHubTaskPRUpdated, func(ctx context.Context, _ *bus.Event) error {
		if first.CompareAndSwap(false, true) {
			close(enteredCh)
			<-releaseCh
			if after != nil {
				after(ctx)
			}
		}
		return nil
	})
	require.NoError(t, err)
	var once sync.Once
	release = func() { once.Do(func() { close(releaseCh) }) }
	t.Cleanup(release)
	return enteredCh, release
}

// @covers AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.2
func TestConcurrentPRWatchApplyDoesNotDeadlock(t *testing.T) {
	t.Run("status", func(t *testing.T) {
		f := newLockTestFixture(t)
		seedTask(t, f.store, "task-2", false)
		f.associate(t, "task-1", lockTestStatus("old", "").PR)
		f.associate(t, "task-2", lockTestStatus("old", "").PR)
		watch := f.numberedWatch(t)
		status := lockTestStatus("new", "success")
		required := 1
		status.RequiredReviews = &required
		entered, release := f.gateFirstEvent(t, nil)
		onDemandWatch, pollerWatch := *watch, *watch

		onDemand := runBounded(t, func() {
			_, _, err := f.svc.applyPRWatchStatusResult(context.Background(), &onDemandWatch, status, time.Now().UTC(), false)
			assert.NoError(t, err)
		})
		awaitBounded(t, "on-demand publication", entered)
		f.requireWorkspaceLockHeld(t)
		poll := runBounded(t, func() {
			_, err := f.poller.applyPRStatusForWatch(context.Background(), &pollerWatch, status)
			assert.NoError(t, err)
		})
		release()

		awaitBounded(t, "on-demand apply", onDemand)
		awaitBounded(t, "poller apply", poll)
		require.Equal(t, "new", f.taskPR(t, "task-2").PRTitle, "second consumer was not synced")
	})

	t.Run("discovery", func(t *testing.T) {
		f := newLockTestFixture(t)
		watch, err := f.svc.EnsurePRWatchForWorkspace(context.Background(), testWorkspaceID,
			"session-1", "task-1", "repo-1", "acme", "widget", "feature")
		require.NoError(t, err)
		pr := lockTestStatus("title", "").PR
		var resolved atomic.Bool
		entered, release := f.gateFirstEvent(t, func(ctx context.Context) {
			resolved.Store(f.resolvePAT(ctx) == nil)
		})
		onDemandWatch, pollerWatch := *watch, *watch

		onDemand := runBounded(t, func() {
			_, applyErr := f.svc.ApplyPRWatchDiscoveryResult(context.Background(), &onDemandWatch, pr)
			assert.NoError(t, applyErr)
		})
		awaitBounded(t, "on-demand publication", entered)
		f.requireWorkspaceLockHeld(t)
		poll := runBounded(t, func() {
			f.poller.applyDetectedPR(context.Background(), &pollerWatch, pr)
		})
		release()

		awaitBounded(t, "on-demand discovery", onDemand)
		awaitBounded(t, "poller discovery", poll)
		require.True(t, resolved.Load(), "subscriber did not resolve the PAT")
	})
}

// @covers AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.2
func TestSlowRequiredReviewLookupDoesNotOverwriteNewerStatus(t *testing.T) {
	f := newLockTestFixture(t)
	f.associate(t, "task-1", lockTestStatus("title", "").PR)
	watch := f.numberedWatch(t)
	older := lockTestStatus("title", checkConclusionFail)
	newer := lockTestStatus("title", checkStatusSuccess)
	required := 1
	newer.RequiredReviews = &required

	var mu sync.Mutex
	var published []string
	var publishedReviews []int
	_, err := f.svc.eventBus.Subscribe(events.GitHubTaskPRUpdated, func(_ context.Context, event *bus.Event) error {
		mu.Lock()
		defer mu.Unlock()
		row := event.Data.(*TaskPR)
		published = append(published, row.ChecksState)
		if row.RequiredReviews != nil {
			publishedReviews = append(publishedReviews, *row.RequiredReviews)
		}
		return nil
	})
	require.NoError(t, err)

	entered, gate := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	t.Cleanup(open)
	f.client.onProtection = func() {
		if first.CompareAndSwap(false, true) {
			close(entered)
			<-gate
		}
	}
	olderWatch, newerWatch := *watch, *watch

	slow := runBounded(t, func() {
		_, _, applyErr := f.svc.applyPRWatchStatusResult(context.Background(), &olderWatch, older, time.Now().UTC(), false)
		assert.NoError(t, applyErr)
	})
	awaitBounded(t, "required-review lookup", entered)
	f.requireWorkspaceLockHeld(t)
	fast := runBounded(t, func() {
		_, applyErr := f.poller.applyPRStatusForWatch(context.Background(), &newerWatch, newer)
		assert.NoError(t, applyErr)
	})
	// Only affects detection: a correct implementation keeps the newer apply
	// blocked, while a regression gets time to commit ahead of the older one.
	select {
	case <-fast:
	case <-time.After(200 * time.Millisecond):
	}
	open()
	awaitBounded(t, "older apply", slow)
	awaitBounded(t, "newer apply", fast)

	stored, err := f.store.GetPRWatch(context.Background(), watch.ID)
	require.NoError(t, err)
	require.Equal(t, checkStatusSuccess, stored.LastCheckStatus)
	row := f.taskPR(t, "task-1")
	require.Equal(t, checkStatusSuccess, row.ChecksState)
	require.NotNil(t, row.RequiredReviews)
	require.Equal(t, required, *row.RequiredReviews)
	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, published)
	require.Equal(t, checkStatusSuccess, published[len(published)-1])
	require.NotEmpty(t, publishedReviews)
	require.Equal(t, required, publishedReviews[len(publishedReviews)-1])
}

// @covers AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.3
func TestWorkspaceMutationReentersSharedStripe(t *testing.T) {
	f := newLockTestFixture(t)
	other := ""
	for i := 0; other == ""; i++ {
		id := fmt.Sprintf("other-%d", i)
		if f.svc.workspaceConnectionMutationIndex(id) == f.svc.workspaceConnectionMutationIndex(testWorkspaceID) {
			other = id
		}
	}
	ctx, unlock, err := f.svc.lockResourceMutation(context.Background(), testWorkspaceID)
	require.NoError(t, err)
	defer unlock()

	awaitBounded(t, "nested mutation on the same stripe", runBounded(t, func() {
		_, nestedUnlock, nestedErr := f.svc.lockResourceMutation(ctx, other)
		assert.NoError(t, nestedErr)
		nestedUnlock()
	}))

	f.requireWorkspaceLockHeld(t)
}

// @covers AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.3
func TestReleasedWorkspaceMutationDoesNotBypassPATReadLock(t *testing.T) {
	f := newLockTestFixture(t)
	marked, unlock, err := f.svc.lockResourceMutation(context.Background(), testWorkspaceID)
	require.NoError(t, err)
	unlock()

	writer := f.svc.workspaceConnectionMutationLock(testWorkspaceID)
	writer.Lock()
	var once sync.Once
	release := func() { once.Do(writer.Unlock) }
	defer release()
	resolved := runBounded(t, func() {
		assert.NoError(t, f.resolvePAT(context.WithoutCancel(marked)))
	})
	select {
	case <-resolved:
		t.Fatal("released mutation context bypassed an active connection writer")
	case <-time.After(200 * time.Millisecond):
	}
	release()
	awaitBounded(t, "resolution after the writer", resolved)
}
