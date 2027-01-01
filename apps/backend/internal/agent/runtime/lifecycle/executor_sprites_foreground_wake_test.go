package lifecycle

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"

	"github.com/kandev/kandev/internal/agent/executor"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/task/models"
)

type foregroundWakeTestBackend struct {
	*task08DetailedRecoveryBackend
	mu            sync.Mutex
	probes        map[string]foregroundRecoveryProbe
	recoveryCalls map[string]int
}

func (b *foregroundWakeTestBackend) ProbeForegroundRecovery(
	_ context.Context,
	record *models.ExecutorRunning,
) (foregroundRecoveryProbe, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if probe, ok := b.probes[record.SessionID]; ok {
		return probe, nil
	}
	return foregroundRecoveryProbe{State: foregroundRecoveryCold}, nil
}

func (b *foregroundWakeTestBackend) recoveryCount(sessionID string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.recoveryCalls[sessionID]
}

type foregroundWakeFixture struct {
	mgr      *Manager
	backend  *foregroundWakeTestBackend
	rows     []*models.ExecutorRunning
	provider *task08RemoteSnapshotProvider
}

func newForegroundWakeFixture(t *testing.T, backendName string, sessions ...string) *foregroundWakeFixture {
	t.Helper()
	if len(sessions) == 0 {
		sessions = []string{"session-wake-a", "session-wake-b"}
	}
	rows := make([]*models.ExecutorRunning, 0, len(sessions))
	snapshots := make(map[string]*RemoteRecoverySnapshot, len(sessions))
	for _, sessionID := range sessions {
		row := &models.ExecutorRunning{
			ID: sessionID, SessionID: sessionID, TaskID: "task-wake-shared",
			ExecutorID: "executor-sprites", AgentExecutionID: "execution-" + sessionID,
			Runtime: agentruntime.RuntimeSprites, Status: models.ExecutorRunningStatusRunning,
			Metadata: map[string]interface{}{
				MetadataKeySpriteName:             "kandev-shared",
				MetadataKeySpriteBackend:          backendName,
				"env_secret_id_SPRITES_API_TOKEN": "sprite-token",
				MetadataKeyTaskEnvironmentID:      "environment-task-wake-shared",
			},
		}
		rows = append(rows, row)
		snapshot := task08RemoteSnapshot(row)
		snapshot.EnvironmentOwnershipGen = 2
		snapshots[sessionID] = snapshot
	}
	backend := &foregroundWakeTestBackend{
		task08DetailedRecoveryBackend: &task08DetailedRecoveryBackend{
			MockExecutor: &MockExecutor{name: executor.NameSprites},
		},
		probes:        make(map[string]foregroundRecoveryProbe),
		recoveryCalls: make(map[string]int),
	}
	backend.recoveryResult = func(records []*models.ExecutorRunning) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
		outcomes := make(map[string]RecoveryCandidateOutcome, len(records))
		backend.mu.Lock()
		for _, record := range records {
			if record != nil {
				backend.recoveryCalls[record.SessionID]++
				outcomes[record.SessionID] = RecoveryOutcomeUnknown
			}
		}
		backend.mu.Unlock()
		return nil, outcomes, nil
	}
	mgr, _ := task08ManagerWithBackend(t, backend)
	provider := &task08RemoteSnapshotProvider{snapshots: snapshots}
	mgr.workspaceInfoProvider = provider
	mgr.SetPassthroughLookup(alwaysNotPassthrough)
	mgr.SetRecoveryDeadline(time.Second)
	t.Cleanup(func() { require.NoError(t, mgr.Stop()) })
	for _, row := range rows {
		entry := mgr.queueRemoteRecovery(row, snapshots[row.SessionID])
		require.NotNil(t, entry)
	}
	return &foregroundWakeFixture{mgr: mgr, backend: backend, rows: rows, provider: provider}
}

func coldWakeProbe(
	wakeEntered chan struct{}, wakeRelease chan struct{}, wakeCalls, wakeCanceled *atomic.Int32,
) foregroundRecoveryProbe {
	var enteredOnce sync.Once
	return foregroundRecoveryProbe{
		State: foregroundRecoveryCold,
		Wake: func(ctx context.Context) error {
			wakeCalls.Add(1)
			enteredOnce.Do(func() { close(wakeEntered) })
			select {
			case <-wakeRelease:
				return nil
			case <-ctx.Done():
				wakeCanceled.Add(1)
				return ctx.Err()
			}
		},
	}
}

func TestSpritesForegroundWake(t *testing.T) {
	for _, backendName := range []string{"sprites_1", "sprites_2"} {
		t.Run(backendName+" coalesces concurrent cold wake and keeps the remaining viewer", func(t *testing.T) {
			fixture := newForegroundWakeFixture(t, backendName)
			wakeEntered, wakeRelease := make(chan struct{}), make(chan struct{})
			var wakeCalls, wakeCanceled atomic.Int32
			probe := coldWakeProbe(wakeEntered, wakeRelease, &wakeCalls, &wakeCanceled)
			for _, row := range fixture.rows {
				fixture.backend.probes[row.SessionID] = probe
			}
			ctx1, cancel1 := context.WithCancel(context.Background())
			ctx2, cancel2 := context.WithCancel(context.Background())
			defer cancel2()
			firstDone := make(chan error, 1)
			secondDone := make(chan RemoteRecoveryForegroundResult, 1)
			go func() {
				_, err := fixture.mgr.RequestForegroundRemoteRecovery(ctx1, fixture.rows[0].SessionID)
				firstDone <- err
			}()
			go func() {
				result, err := fixture.mgr.RequestForegroundRemoteRecovery(ctx2, fixture.rows[1].SessionID)
				if err != nil {
					secondDone <- RemoteRecoveryForegroundResult{Reason: err.Error()}
					return
				}
				secondDone <- result
			}()
			<-wakeEntered
			require.Eventually(t, func() bool {
				fixture.mgr.remoteWakeMu.Lock()
				defer fixture.mgr.remoteWakeMu.Unlock()
				for _, op := range fixture.mgr.remoteWakes {
					if len(op.waiters) == 2 {
						return true
					}
				}
				return false
			}, time.Second, time.Millisecond, "both viewers must join the shared wake")
			cancel1()
			select {
			case err := <-firstDone:
				require.ErrorIs(t, err, context.Canceled)
			case <-time.After(time.Second):
				t.Fatal("cancelled waiter did not stop waiting")
			}
			require.Zero(t, wakeCanceled.Load(), "one cancelled viewer must not cancel another viewer's wake")
			require.EqualValues(t, 1, wakeCalls.Load())
			close(wakeRelease)
			select {
			case result := <-secondDone:
				require.True(t, result.Checked)
			case <-time.After(2 * time.Second):
				t.Fatal("remaining viewer did not finish after shared wake")
			}
			require.EqualValues(t, 1, wakeCalls.Load(), "concurrent cold sessions must share one wake")
			for _, row := range fixture.rows {
				require.Equal(t, 1, fixture.backend.recoveryCount(row.SessionID),
					"wake must schedule an independent check for %s", row.SessionID)
			}
		})
	}

	t.Run("cancelling all viewers cancels the wake and schedules no checks", func(t *testing.T) {
		fixture := newForegroundWakeFixture(t, "sprites_1")
		wakeEntered, wakeRelease := make(chan struct{}), make(chan struct{})
		defer close(wakeRelease)
		var wakeCalls, wakeCanceled atomic.Int32
		probe := coldWakeProbe(wakeEntered, wakeRelease, &wakeCalls, &wakeCanceled)
		for _, row := range fixture.rows {
			fixture.backend.probes[row.SessionID] = probe
		}
		cancelers := make([]context.CancelFunc, 0, len(fixture.rows))
		done := make(chan struct{}, len(fixture.rows))
		for _, row := range fixture.rows {
			ctx, cancel := context.WithCancel(context.Background())
			cancelers = append(cancelers, cancel)
			go func(sessionID string) {
				_, _ = fixture.mgr.RequestForegroundRemoteRecovery(ctx, sessionID)
				done <- struct{}{}
			}(row.SessionID)
		}
		<-wakeEntered
		require.Eventually(t, func() bool {
			fixture.mgr.remoteWakeMu.Lock()
			defer fixture.mgr.remoteWakeMu.Unlock()
			for _, op := range fixture.mgr.remoteWakes {
				if len(op.waiters) == len(fixture.rows) {
					return true
				}
			}
			return false
		}, time.Second, time.Millisecond, "both viewers must join the shared wake")
		for _, cancel := range cancelers {
			cancel()
		}
		for range fixture.rows {
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("cancelled waiter did not return")
			}
		}
		require.Eventually(t, func() bool { return wakeCanceled.Load() == 1 }, time.Second, 5*time.Millisecond)
		require.EqualValues(t, 1, wakeCalls.Load())
		time.Sleep(20 * time.Millisecond)
		for _, row := range fixture.rows {
			require.Zero(t, fixture.backend.recoveryCount(row.SessionID),
				"cancelled viewers must not attach or dispatch checks")
		}
	})

	t.Run("environment replacement makes late wake results stale", func(t *testing.T) {
		fixture := newForegroundWakeFixture(t, "sprites_1", "session-wake-replaced")
		row := fixture.rows[0]
		wakeEntered, wakeRelease := make(chan struct{}), make(chan struct{})
		var wakeCalls, wakeCanceled atomic.Int32
		fixture.backend.probes[row.SessionID] = coldWakeProbe(wakeEntered, wakeRelease, &wakeCalls, &wakeCanceled)
		done := make(chan RemoteRecoveryForegroundResult, 1)
		go func() {
			result, _ := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), row.SessionID)
			done <- result
		}()
		<-wakeEntered
		replaced := *fixture.provider.snapshots[row.SessionID]
		replaced.EnvironmentOwnershipGen++
		fixture.provider.snapshots[row.SessionID] = &replaced
		close(wakeRelease)
		<-done
		require.Zero(t, fixture.backend.recoveryCount(row.SessionID),
			"a stale wake result must not register a replaced environment owner")
		require.Nil(t, fixture.mgr.pendingRemoteRecoveryForSession(row.SessionID))
	})

	t.Run("passive reads and distinct resource states do not wake", func(t *testing.T) {
		fixture := newForegroundWakeFixture(t, "sprites_1", "session-warm", "session-missing", "session-unknown")
		var wakeCalls atomic.Int32
		for index, row := range fixture.rows {
			switch index {
			case 0:
				fixture.backend.probes[row.SessionID] = foregroundRecoveryProbe{State: foregroundRecoveryActive}
			case 1:
				fixture.backend.probes[row.SessionID] = foregroundRecoveryProbe{
					State: foregroundRecoveryMissing, Reason: RemoteRecoveryReasonProviderMissing,
				}
			case 2:
				fixture.backend.probes[row.SessionID] = foregroundRecoveryProbe{
					State: foregroundRecoveryUnknown, Reason: RemoteRecoveryReasonControllerUnavailable,
				}
			}
			_ = fixture.mgr.HasPendingRemoteRecovery(row.SessionID, row.AgentExecutionID)
			_ = fixture.mgr.RemoteRecoveryProgress(row.SessionID, row.AgentExecutionID)
		}
		require.Zero(t, wakeCalls.Load())

		warm, err := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), fixture.rows[0].SessionID)
		require.NoError(t, err)
		require.True(t, warm.Checked)
		require.Equal(t, 1, fixture.backend.recoveryCount(fixture.rows[0].SessionID))

		missing, err := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), fixture.rows[1].SessionID)
		require.NoError(t, err)
		require.Equal(t, RemoteRecoveryReasonProviderMissing, missing.Reason)
		require.Zero(t, fixture.backend.recoveryCount(fixture.rows[1].SessionID))
		missingProgress := fixture.mgr.RemoteRecoveryProgress(fixture.rows[1].SessionID, fixture.rows[1].AgentExecutionID)
		require.NotNil(t, missingProgress)
		require.Equal(t, RemoteRecoveryReasonProviderMissing, missingProgress.Reason)

		unknown, err := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), fixture.rows[2].SessionID)
		require.NoError(t, err)
		require.Equal(t, RemoteRecoveryReasonControllerUnavailable, unknown.Reason)
		require.Zero(t, fixture.backend.recoveryCount(fixture.rows[2].SessionID))
	})
}

func TestSpritesForegroundProbeClassifiesProviderState(t *testing.T) {
	for _, test := range []struct {
		name       string
		getStatus  int
		body       string
		wantState  foregroundRecoveryProbeState
		wantReason string
	}{
		{
			name: "warm sprite is active without wake", getStatus: http.StatusOK,
			body: `{"name":"kandev-probe","status":"warm","backend":"sprites_1"}`, wantState: foregroundRecoveryActive,
		},
		{
			name: "cold sprite is wakeable", getStatus: http.StatusOK,
			body: `{"name":"kandev-probe","status":"cold","backend":"sprites_1"}`, wantState: foregroundRecoveryCold,
		},
		{
			name: "missing sprite", getStatus: http.StatusNotFound, wantState: foregroundRecoveryMissing,
			wantReason: RemoteRecoveryReasonProviderMissing,
		},
		{
			name: "backend mismatch stays guarded", getStatus: http.StatusOK,
			body: `{"name":"kandev-probe","status":"warm","backend":"sprites_2"}`, wantState: foregroundRecoveryUnknown,
			wantReason: RemoteRecoveryReasonOwnerMismatch,
		},
		{
			name: "unknown status is not woken", getStatus: http.StatusOK,
			body: `{"name":"kandev-probe","status":"starting","backend":"sprites_1"}`, wantState: foregroundRecoveryUnknown,
			wantReason: RemoteRecoveryReasonProviderUnavailable,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := newSpritesAPIServer(t)
			api.mu.Lock()
			api.getStatus, api.getBody = test.getStatus, test.body
			api.mu.Unlock()
			exec := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{"sprite-token": "api-token"}})
			exec.spriteAPIBaseURL = api.server.URL
			exec.setSpritesClientFactory(func(token string) *sprites.Client {
				return sprites.New(token, sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
			})
			probe, err := exec.ProbeForegroundRecovery(context.Background(), &models.ExecutorRunning{
				SessionID: "session-probe", TaskID: "task-probe", AgentExecutionID: "execution-probe",
				Runtime: agentruntime.RuntimeSprites,
				Metadata: map[string]interface{}{
					MetadataKeySpriteName:             "kandev-probe",
					MetadataKeySpriteBackend:          "sprites_1",
					"env_secret_id_SPRITES_API_TOKEN": "sprite-token",
				},
			})
			require.NoError(t, err)
			require.Equal(t, test.wantState, probe.State)
			if test.wantReason != "" {
				require.Equal(t, test.wantReason, probe.Reason)
			}
			if test.wantState == foregroundRecoveryCold {
				require.NotNil(t, probe.Wake)
			} else {
				require.Nil(t, probe.Wake)
			}
		})
	}
}

func TestSpritesForegroundWakeRetriesAfterCompletedFailure(t *testing.T) {
	fixture := newForegroundWakeFixture(t, "sprites_1", "session-wake-retry")
	row := fixture.rows[0]
	wakeEntered, wakeRelease := make(chan struct{}), make(chan struct{})
	var wakeCalls atomic.Int32
	var attempts atomic.Int32
	fixture.backend.probes[row.SessionID] = foregroundRecoveryProbe{
		State: foregroundRecoveryCold,
		Wake: func(ctx context.Context) error {
			wakeCalls.Add(1)
			if attempts.Add(1) == 1 {
				close(wakeEntered)
				return context.DeadlineExceeded
			}
			<-wakeRelease
			return nil
		},
	}
	_ = wakeEntered
	first, err := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), row.SessionID)
	require.NoError(t, err)
	require.True(t, first.Checked)
	require.False(t, first.Attached)
	require.NotEmpty(t, first.Reason)

	// The failed operation must leave the map so a second attempt starts a
	// fresh wake and clears its completed waiters.
	result := make(chan RemoteRecoveryForegroundResult, 1)
	errs := make(chan error, 1)
	go func() {
		second, requestErr := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), row.SessionID)
		if requestErr != nil {
			errs <- requestErr
			return
		}
		result <- second
	}()
	require.Eventually(t, func() bool { return wakeCalls.Load() == 2 }, time.Second, time.Millisecond)
	close(wakeRelease)
	select {
	case requestErr := <-errs:
		require.NoError(t, requestErr)
	case second := <-result:
		require.True(t, second.Checked)
		require.EqualValues(t, 2, wakeCalls.Load())
		require.Equal(t, 1, fixture.backend.recoveryCount(row.SessionID))
	case <-time.After(2 * time.Second):
		t.Fatal("second wake did not finish")
	}
	fixture.mgr.remoteWakeMu.Lock()
	require.Empty(t, fixture.mgr.remoteWakes)
	fixture.mgr.remoteWakeMu.Unlock()
}

func TestSpritesForegroundWakeTimeoutAndViewerCancellationSeparate(t *testing.T) {
	previousTimeout := constants.AgentLaunchTimeout
	t.Cleanup(func() { constants.AgentLaunchTimeout = previousTimeout })

	t.Run("manager deadline publishes timeout and safe recheck", func(t *testing.T) {
		constants.AgentLaunchTimeout = 80 * time.Millisecond
		fixture := newForegroundWakeFixture(t, "sprites_1", "session-wake-deadline")
		row := fixture.rows[0]
		fixture.backend.probes[row.SessionID] = foregroundRecoveryProbe{
			State: foregroundRecoveryCold,
			Wake: func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			},
		}
		result, err := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), row.SessionID)
		require.NoError(t, err)
		require.True(t, result.Checked)
		require.False(t, result.Attached)
		require.Equal(t, RemoteRecoveryReasonProviderTimeout, result.Reason)
		progress := fixture.mgr.RemoteRecoveryProgress(row.SessionID, row.AgentExecutionID)
		require.NotNil(t, progress)
		require.Equal(t, RemoteRecoveryReasonProviderTimeout, progress.Reason)
		require.True(t, progress.RecheckAllowed)
		fixture.mgr.remoteWakeMu.Lock()
		require.Empty(t, fixture.mgr.remoteWakes)
		fixture.mgr.remoteWakeMu.Unlock()
	})

	t.Run("viewer cancellation publishes no manager timeout", func(t *testing.T) {
		constants.AgentLaunchTimeout = 2 * time.Second
		fixture := newForegroundWakeFixture(t, "sprites_1", "session-wake-cancel")
		row := fixture.rows[0]
		entered, release := make(chan struct{}), make(chan struct{})
		var wakeCanceled atomic.Int32
		fixture.backend.probes[row.SessionID] = foregroundRecoveryProbe{
			State: foregroundRecoveryCold,
			Wake: func(ctx context.Context) error {
				close(entered)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					wakeCanceled.Add(1)
					return ctx.Err()
				}
			},
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			_, err := fixture.mgr.RequestForegroundRemoteRecovery(ctx, row.SessionID)
			done <- err
		}()
		<-entered
		cancel()
		select {
		case err := <-done:
			require.ErrorIs(t, err, context.Canceled)
		case <-time.After(time.Second):
			t.Fatal("cancelled viewer did not return")
		}
		require.Eventually(t, func() bool { return wakeCanceled.Load() == 1 }, time.Second, 5*time.Millisecond)
		progress := fixture.mgr.RemoteRecoveryProgress(row.SessionID, row.AgentExecutionID)
		if progress != nil {
			require.NotEqual(t, RemoteRecoveryReasonProviderTimeout, progress.Reason,
				"viewer cancellation must not publish a manager deadline timeout")
		}
		progressDone := make(chan struct{})
		go func() {
			defer close(progressDone)
			fixture.mgr.remoteWakeMu.Lock()
			defer fixture.mgr.remoteWakeMu.Unlock()
			for len(fixture.mgr.remoteWakes) > 0 {
				fixture.mgr.remoteWakeMu.Unlock()
				time.Sleep(time.Millisecond)
				fixture.mgr.remoteWakeMu.Lock()
			}
		}()
		select {
		case <-progressDone:
		case <-time.After(time.Second):
			t.Fatal("cancelled wake operation was not cleaned up")
		}
		close(release)
	})
}

func TestSpritesForegroundWakeStopAndReplacementRace(t *testing.T) {
	fixture := newForegroundWakeFixture(t, "sprites_1", "session-wake-race")
	row := fixture.rows[0]
	entry := fixture.mgr.pendingRemoteRecoveryForSession(row.SessionID)
	require.NotNil(t, entry)

	stopToggling := make(chan struct{})
	go func() {
		defer close(stopToggling)
		for index := 0; index < 200; index++ {
			fixture.mgr.remoteRecoveryMu.Lock()
			entry.stopRequested = index%2 == 0
			fixture.mgr.remoteRecoveryMu.Unlock()
		}
	}()
	var progressWG sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		progressWG.Add(1)
		go func() {
			defer progressWG.Done()
			for index := 0; index < 100; index++ {
				fixture.mgr.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking, "")
				fixture.mgr.advanceRemoteRecoveryProgress(entry, RemoteRecoveryStageWaking)
			}
		}()
	}
	progressWG.Wait()
	<-stopToggling
	fixture.mgr.requestPendingRemoteRecoveryStop(row.AgentExecutionID, StopReasonTaskDeleted, false)

	successor := cloneRemoteRecoveryRecord(row)
	successor.AgentExecutionID = "execution-wake-successor"
	replacementWG := sync.WaitGroup{}
	replacementWG.Add(1)
	go func() {
		defer replacementWG.Done()
		fixture.mgr.queueRemoteRecovery(successor, fixture.provider.snapshots[row.SessionID])
	}()
	for worker := 0; worker < 8; worker++ {
		replacementWG.Add(1)
		go func() {
			defer replacementWG.Done()
			for index := 0; index < 100; index++ {
				fixture.mgr.recordRemoteRecoveryProgress(entry, RemoteRecoveryStageChecking,
					RemoteRecoveryReasonProviderUnavailable)
				fixture.mgr.advanceRemoteRecoveryProgress(entry, RemoteRecoveryStageWaking)
			}
		}()
	}
	replacementWG.Wait()
	successorEntry := fixture.mgr.pendingRemoteRecoveryForSession(row.SessionID)
	require.NotNil(t, successorEntry)
	require.NotSame(t, entry, successorEntry)
	require.Equal(t, successor.AgentExecutionID, successorEntry.record.AgentExecutionID)
	fixture.mgr.removeRemoteRecovery(entry, true)
	require.Same(t, successorEntry, fixture.mgr.pendingRemoteRecoveryForSession(row.SessionID),
		"stale removal must not release the replacement owner")
	require.ErrorIs(t, fixture.mgr.recoveryGuard.CheckLaunchAllowed(row.SessionID), ErrSessionRecoveryGuarded)
}
