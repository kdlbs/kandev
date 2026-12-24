package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"

	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

type providerBoundarySpritesAPI struct {
	mu            sync.Mutex
	spriteName    string
	status        string
	failWake      bool
	execAttempts  int
	spriteGets    int
	server        *httptest.Server
	wakeSucceeded chan struct{}
	wakeOnce      sync.Once
}

func newProviderBoundarySpritesAPI(t *testing.T, spriteName string) *providerBoundarySpritesAPI {
	t.Helper()
	api := &providerBoundarySpritesAPI{
		spriteName: spriteName, status: "cold", wakeSucceeded: make(chan struct{}),
	}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	api.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "Bearer provider-token" {
			http.Error(w, "missing provider authentication", http.StatusUnauthorized)
			return
		}
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/v1/sprites/"+spriteName:
			api.mu.Lock()
			status := api.status
			api.spriteGets++
			api.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"name": spriteName, "id": "sprite-provider-boundary",
				"status": status, "backend": "sprites_1",
			})
		case (req.Method == http.MethodGet || req.Method == http.MethodPost) && req.URL.Path == "/v1/sprites/"+spriteName+"/exec":
			command := strings.Join(req.URL.Query()["cmd"], " ")
			api.mu.Lock()
			api.execAttempts++
			fail := api.failWake
			api.mu.Unlock()
			if !strings.Contains(command, "true") {
				t.Errorf("unexpected Sprite wake command %q", command)
				http.Error(w, "unexpected command", http.StatusBadRequest)
				return
			}
			if fail {
				http.Error(w, "provider wake failed", http.StatusInternalServerError)
				return
			}
			connection, upgradeErr := upgrader.Upgrade(w, req, nil)
			if upgradeErr != nil {
				return
			}
			defer func() { _ = connection.Close() }()
			if err := connection.WriteJSON(map[string]any{"type": "session_info", "session_id": "fixture", "tty": false}); err != nil {
				return
			}
			for {
				frameType, frame, readErr := connection.ReadMessage()
				if readErr != nil || frameType != websocket.BinaryMessage || len(frame) == 0 {
					return
				}
				if frame[0] == 4 {
					break
				}
			}
			api.mu.Lock()
			api.status = "unknown"
			api.mu.Unlock()
			if writeErr := connection.WriteMessage(websocket.BinaryMessage, []byte{3, 0}); writeErr != nil {
				return
			}
			api.wakeOnce.Do(func() { close(api.wakeSucceeded) })
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(api.server.Close)
	return api
}

func (a *providerBoundarySpritesAPI) setFailWake(fail bool) {
	a.mu.Lock()
	a.failWake = fail
	a.mu.Unlock()
}

func (a *providerBoundarySpritesAPI) counts() (execAttempts, spriteGets int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.execAttempts, a.spriteGets
}

type providerBoundarySnapshotProvider struct {
	snapshot   *RemoteRecoverySnapshot
	mu         sync.Mutex
	calls      int
	blockAt    int
	entered    chan struct{}
	enteredOne sync.Once
	release    chan struct{}
	releaseOne sync.Once
}

func newProviderBoundarySnapshotProvider(snapshot *RemoteRecoverySnapshot, blockAt int) *providerBoundarySnapshotProvider {
	return &providerBoundarySnapshotProvider{
		snapshot: snapshot, blockAt: blockAt,
		entered: make(chan struct{}), release: make(chan struct{}),
	}
}

func (*providerBoundarySnapshotProvider) GetWorkspaceInfoForSession(context.Context, string, string) (*WorkspaceInfo, error) {
	return nil, nil
}

func (*providerBoundarySnapshotProvider) GetWorkspaceInfoForEnvironment(context.Context, string) (*WorkspaceInfo, error) {
	return nil, nil
}

func (p *providerBoundarySnapshotProvider) unblock() {
	p.releaseOne.Do(func() { close(p.release) })
}

func (p *providerBoundarySnapshotProvider) GetRemoteRecoverySnapshot(
	ctx context.Context,
	_ string,
) (*RemoteRecoverySnapshot, error) {
	p.mu.Lock()
	p.calls++
	block := p.blockAt > 0 && p.calls == p.blockAt
	p.mu.Unlock()
	if block {
		p.enteredOne.Do(func() { close(p.entered) })
		select {
		case <-p.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	copySnapshot := *p.snapshot
	return &copySnapshot, nil
}

func (p *providerBoundarySnapshotProvider) GetRemoteRecoveryAbsenceSnapshot(
	ctx context.Context,
	record *models.ExecutorRunning,
) (*RemoteRecoverySnapshot, error) {
	if record == nil {
		return nil, context.Canceled
	}
	return p.GetRemoteRecoverySnapshot(ctx, record.SessionID)
}

func (p *providerBoundarySnapshotProvider) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

type providerBoundaryRecoveryFixture struct {
	mgr      *Manager
	backend  *SpritesExecutor
	api      *providerBoundarySpritesAPI
	provider *providerBoundarySnapshotProvider
	row      *models.ExecutorRunning
	entry    *remoteRecoveryRetry
}

func newProviderBoundaryRecoveryFixture(t *testing.T, blockAt int) *providerBoundaryRecoveryFixture {
	t.Helper()
	const (
		sessionID     = "session-provider-recovery"
		taskID        = "task-provider-recovery"
		executionID   = "execution-provider-recovery"
		spriteName    = "kandev-provider-recovery"
		spriteSecret  = "provider-secret"
		spriteBackend = "sprites_1"
	)
	api := newProviderBoundarySpritesAPI(t, spriteName)
	backend := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{
		spriteSecret: "provider-token",
	}})
	backend.spriteAPIBaseURL = api.server.URL
	backend.setSpritesClientFactory(func(token string) *sprites.Client {
		return sprites.New(token, sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
	})
	registry := NewExecutorRegistry(newTestLogger())
	registry.Register(backend)
	mgr := NewManager(newTestRegistry(), &MockEventBus{}, registry, &MockCredentialsManager{}, &MockProfileResolver{}, nil,
		ExecutorFallbackWarn, "", newTestLogger())
	cleanupManagerStopCh(t, mgr)
	mgr.SetPassthroughLookup(alwaysNotPassthrough)
	mgr.SetRecoveryDeadline(time.Second)
	row := &models.ExecutorRunning{
		ID: sessionID, SessionID: sessionID, TaskID: taskID,
		ExecutorID: "executor-sprites", AgentExecutionID: executionID,
		Runtime: agentruntime.RuntimeSprites, Status: models.ExecutorRunningStatusReady,
		Metadata: map[string]interface{}{
			MetadataKeySpriteName:             spriteName,
			MetadataKeySpriteBackend:          spriteBackend,
			"env_secret_id_SPRITES_API_TOKEN": spriteSecret,
			MetadataKeyTaskEnvironmentID:      "environment-" + taskID,
		},
	}
	snapshot := task08RemoteSnapshot(row)
	snapshot.EnvironmentOwnershipGen = 2
	provider := newProviderBoundarySnapshotProvider(snapshot, blockAt)
	mgr.workspaceInfoProvider = provider
	entry := mgr.queueRemoteRecovery(row, snapshot)
	require.NotNil(t, entry)
	fixture := &providerBoundaryRecoveryFixture{
		mgr: mgr, backend: backend, api: api, provider: provider, row: row, entry: entry,
	}
	t.Cleanup(func() {
		require.NoError(t, mgr.Stop())
		require.NoError(t, backend.Close())
	})
	t.Cleanup(provider.unblock)
	return fixture
}

type recordedProgressTransition struct {
	stage   string
	reason  string
	recheck bool
}

func recordProviderRecoveryProgress(
	t *testing.T,
	fixture *providerBoundaryRecoveryFixture,
) func() []recordedProgressTransition {
	t.Helper()
	var mu sync.Mutex
	var transitions []recordedProgressTransition
	fixture.mgr.SetRemoteRecoveryProgressListener(func(sessionID string) {
		progress := fixture.mgr.RemoteRecoveryProgress(sessionID, fixture.row.AgentExecutionID)
		if progress == nil {
			return
		}
		mu.Lock()
		transitions = append(transitions, recordedProgressTransition{
			stage: progress.Stage, reason: progress.Reason, recheck: progress.RecheckAllowed,
		})
		mu.Unlock()
	})
	return func() []recordedProgressTransition {
		mu.Lock()
		defer mu.Unlock()
		return append([]recordedProgressTransition(nil), transitions...)
	}
}

func findProgressTransition(
	transitions []recordedProgressTransition,
	stage, reason string,
) bool {
	for _, transition := range transitions {
		if transition.stage == stage && transition.reason == reason {
			return true
		}
	}
	return false
}

func TestSpritesProviderBoundaryRecoveryRetryAndProgress(t *testing.T) {
	fixture := newProviderBoundaryRecoveryFixture(t, 0)
	transitions := recordProviderRecoveryProgress(t, fixture)
	fixture.api.setFailWake(true)

	first, err := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), fixture.row.SessionID)
	require.NoError(t, err)
	require.True(t, first.Checked)
	require.False(t, first.Attached)
	require.NotEmpty(t, first.Reason)
	execAttempts, _ := fixture.api.counts()
	require.Equal(t, 1, execAttempts)
	firstProgress := fixture.mgr.RemoteRecoveryProgress(fixture.row.SessionID, fixture.row.AgentExecutionID)
	require.NotNil(t, firstProgress)
	require.NotEmpty(t, firstProgress.Reason)

	fixture.api.setFailWake(false)
	second, err := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), fixture.row.SessionID)
	require.NoError(t, err)
	require.True(t, second.Checked)
	require.False(t, second.Attached)
	execAttempts, spriteGets := fixture.api.counts()
	require.Equal(t, 2, execAttempts, "Check again must issue a real second provider wake")
	require.GreaterOrEqual(t, spriteGets, 4, "post-wake recovery must probe the provider again")

	history := transitions()
	require.True(t, findProgressTransition(history, RemoteRecoveryStageWaking, ""),
		"foreground wake progress must supersede an old transient blocker: %+v", history)
	finalProgress := fixture.mgr.RemoteRecoveryProgress(fixture.row.SessionID, fixture.row.AgentExecutionID)
	require.NotNil(t, finalProgress)
	require.Equal(t, RemoteRecoveryStageAttaching, finalProgress.Stage,
		"post-wake retry must advance into attach even when the provider still withholds an instance")
	require.Equal(t, RemoteRecoveryReasonControllerUnavailable, finalProgress.Reason)
	fixture.mgr.remoteWakeMu.Lock()
	require.Empty(t, fixture.mgr.remoteWakes)
	fixture.mgr.remoteWakeMu.Unlock()
}

func TestSpritesProviderBoundaryRecoveryOverlapAndProgress(t *testing.T) {
	fixture := newProviderBoundaryRecoveryFixture(t, 1)
	transitions := recordProviderRecoveryProgress(t, fixture)

	sweepDone := make(chan bool, 1)
	go func() {
		sweepDone <- fixture.mgr.retryRemoteRecovery(context.Background(), fixture.entry)
	}()
	select {
	case <-fixture.provider.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("pre-wake recovery sweep did not reach its snapshot")
	}

	type foregroundResult struct {
		result RemoteRecoveryForegroundResult
		err    error
	}
	requestDone := make(chan foregroundResult, 1)
	go func() {
		result, requestErr := fixture.mgr.RequestForegroundRemoteRecovery(context.Background(), fixture.row.SessionID)
		requestDone <- foregroundResult{result: result, err: requestErr}
	}()
	select {
	case <-fixture.api.wakeSucceeded:
	case <-time.After(2 * time.Second):
		t.Fatal("foreground activation did not issue the provider wake")
	}
	require.Equal(t, 2, fixture.provider.callCount(),
		"foreground owner pin must not block on the pre-wake sweep")

	fixture.provider.unblock()
	select {
	case ran := <-sweepDone:
		require.True(t, ran)
	case <-time.After(2 * time.Second):
		t.Fatal("pre-wake sweep did not finish after unblock")
	}
	select {
	case outcome := <-requestDone:
		require.NoError(t, outcome.err)
		require.True(t, outcome.result.Checked)
	case <-time.After(2 * time.Second):
		t.Fatal("foreground request did not finish its post-wake probe")
	}
	require.Equal(t, 3, fixture.provider.callCount(),
		"post-wake probe must run after the overlapping pre-wake sweep instead of being dropped")
	history := transitions()
	require.True(t, findProgressTransition(history, RemoteRecoveryStageWaking, ""), "wake progress missing: %+v", history)
	require.True(t, findProgressTransition(history, RemoteRecoveryStageAttaching, ""), "attach progress missing: %+v", history)
	finalProgress := fixture.mgr.RemoteRecoveryProgress(fixture.row.SessionID, fixture.row.AgentExecutionID)
	require.NotNil(t, finalProgress)
	require.Equal(t, RemoteRecoveryStageAttaching, finalProgress.Stage)
	require.Equal(t, RemoteRecoveryReasonControllerUnavailable, finalProgress.Reason)
}
