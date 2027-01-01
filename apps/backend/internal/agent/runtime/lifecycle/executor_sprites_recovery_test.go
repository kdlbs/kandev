package lifecycle

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

type spritesClientFactorySetter interface {
	setSpritesClientFactory(func(string) *sprites.Client)
}

func TestSpritesExecutorClosesHostProxyWithoutDestroyingSprites(t *testing.T) {
	exec := newTestSpritesExecutor(nil)
	cancelled := false
	exec.proxies["execution-sprites"] = &SpritesProxySession{cancel: func() { cancelled = true }}

	closer, ok := interface{}(exec).(Closeable)
	if !ok {
		t.Fatal("SpritesExecutor must close its host-side proxy sessions during backend shutdown")
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !cancelled {
		t.Fatal("Close did not cancel the host-side Sprite proxy")
	}
	if len(exec.proxies) != 0 {
		t.Fatalf("tracked proxies after Close = %d, want none", len(exec.proxies))
	}
}

func TestSpritesRecoverySupportsDetailedUnknownClassification(t *testing.T) {
	exec := newTestSpritesExecutor(nil)
	recovery, ok := interface{}(exec).(DetailedRecoveryBackend)
	if !ok {
		t.Fatal("SpritesExecutor must classify unknown versus absent remote recovery candidates")
	}
	instances, outcomes, err := recovery.RecoverInstancesDetailed(context.Background(), []*models.ExecutorRunning{{
		ID: "session-sprites", SessionID: "session-sprites", TaskID: "task-sprites",
		AgentExecutionID: "execution-sprites", Runtime: agentruntime.RuntimeSprites,
		Metadata: map[string]interface{}{MetadataKeySpriteName: "kandev-abc", "env_secret_id_SPRITES_API_TOKEN": "missing"},
	}})
	if err != nil {
		t.Fatalf("RecoverInstancesDetailed: %v", err)
	}
	if len(instances) != 0 || outcomes["session-sprites"] != RecoveryOutcomeUnknown {
		t.Fatalf("missing control-plane credential result = instances %d, outcome %q; want retryable unknown", len(instances), outcomes["session-sprites"])
	}
}

func TestSpritesRecoveryAttachesSavedSpriteWithoutProvisioning(t *testing.T) {
	for _, status := range []string{"running", "warm"} {
		t.Run(status, func(t *testing.T) {
			checkSavedSpriteRecovery(t, status)
		})
	}
}

func checkSavedSpriteRecovery(t *testing.T, status string) {
	t.Helper()
	var mu sync.Mutex
	var requests []string
	var instanceLookups []string
	const savedInstancePort = 49271
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	instanceAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		instanceLookups = append(instanceLookups, req.Method+" "+req.URL.Path)
		mu.Unlock()
		if req.Method != http.MethodGet || req.URL.Path != "/api/v1/instances/execution-sprites" {
			http.Error(w, "unexpected agentctl request", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"execution-sprites","port":49271,"status":"running","workspace_path":"/workspace","session_id":"session-sprites","task_id":"task-sprites","env":{"RECOVERED":"sprites-live"},"workspace_source_roots":["/workspace/src"]}`))
	}))
	defer instanceAPI.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		requests = append(requests, req.Method+" "+req.URL.Path+"?"+req.URL.RawQuery)
		mu.Unlock()
		if req.Method == http.MethodGet && req.URL.Path == "/v1/sprites/kandev-saved/proxy" {
			if req.Header.Get("Authorization") != "Bearer api-token" {
				http.Error(w, "missing Sprite API authentication", http.StatusUnauthorized)
				return
			}
			proxyAgentctlWebSocket(w, req, upgrader, instanceAPI.Listener.Addr().String(), spritesAgentctlPort, savedInstancePort)
			return
		}
		if req.Method != http.MethodGet || req.URL.Path != "/v1/sprites/kandev-saved" {
			http.Error(w, "unexpected mutation or resource", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"kandev-saved","id":"sprite-saved","status":"` + status + `","backend":"sprites_1"}`))
	}))
	defer api.Close()

	exec := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{"sprite-token": "api-token"}})
	exec.agentctlPort = spritesAgentctlPort
	exec.spriteAPIBaseURL = api.URL
	recovery, ok := interface{}(exec).(DetailedRecoveryBackend)
	if !ok {
		t.Fatal("SpritesExecutor must classify unknown versus absent remote recovery candidates")
	}
	recoveryCtx, cancelRecovery := context.WithCancel(context.Background())
	instances, outcomes, err := recovery.RecoverInstancesDetailed(recoveryCtx, []*models.ExecutorRunning{{
		ID: "session-sprites", SessionID: "session-sprites", TaskID: "task-sprites",
		AgentExecutionID: "execution-sprites", Runtime: agentruntime.RuntimeSprites, AgentctlPort: 45123,
		Metadata: map[string]interface{}{
			MetadataKeySpriteName:             "kandev-saved",
			"env_secret_id_SPRITES_API_TOKEN": "sprite-token",
		},
	}})
	if err != nil {
		t.Fatalf("RecoverInstancesDetailed: %v", err)
	}
	cancelRecovery()
	if len(instances) != 1 {
		t.Fatalf("recovered instances = %d, outcomes %#v, want one attached saved Sprite", len(instances), outcomes)
	}
	instance := instances[0]
	if instance.InstanceID != "execution-sprites" || instance.SessionID != "session-sprites" || instance.TaskID != "task-sprites" {
		t.Fatalf("recovered identity = instance=%q session=%q task=%q", instance.InstanceID, instance.SessionID, instance.TaskID)
	}
	if instance.Client == nil || instance.Client.AuthToken() != "" {
		t.Fatal("Sprites agentctl transport must remain unauthenticated behind its authenticated local proxy")
	}
	if instance.WorkspacePath != spritesWorkspacePath || getMetadataString(instance.Metadata, MetadataKeySpriteName) != "kandev-saved" {
		t.Fatalf("recovered workspace/resource = %q / %q", instance.WorkspacePath, getMetadataString(instance.Metadata, MetadataKeySpriteName))
	}
	if getMetadataString(instance.Metadata, MetadataKeySpriteBackend) != string(spriteBackendV1) {
		t.Fatalf("recovered Sprite backend = %q, want %q", getMetadataString(instance.Metadata, MetadataKeySpriteBackend), spriteBackendV1)
	}
	if instance.Env["RECOVERED"] != "sprites-live" || len(instance.WorkspaceSourceRoots) != 1 || instance.WorkspaceSourceRoots[0] != "/workspace/src" {
		t.Fatalf("recovered live environment/source roots = %#v / %#v", instance.Env, instance.WorkspaceSourceRoots)
	}
	if _, classified := outcomes["session-sprites"]; classified {
		t.Fatalf("successful recovery should be represented by its returned instance, got outcome %q", outcomes["session-sprites"])
	}
	proxy := exec.proxies["execution-sprites"]
	if proxy == nil || proxy.localPort <= 0 || proxy.proxySession == nil || proxy.proxySession.RemotePort != savedInstancePort {
		t.Fatalf("recovery proxy = %#v, want the saved instance port %d", proxy, savedInstancePort)
	}
	if instance.DiscardRecovery == nil {
		t.Fatal("recovered Sprites instance lacks exact-attempt cleanup")
	}
	instance.DiscardRecovery()
	instance.Client.Close()
	exec.mu.RLock()
	removedCandidate := exec.proxies["execution-sprites"] == nil
	exec.mu.RUnlock()
	if !removedCandidate {
		t.Fatal("discarding a rejected recovery left its proxy registered")
	}
	retried, retryOutcomes, err := recovery.RecoverInstancesDetailed(context.Background(), []*models.ExecutorRunning{{
		ID: "session-sprites", SessionID: "session-sprites", TaskID: "task-sprites",
		AgentExecutionID: "execution-sprites", Runtime: agentruntime.RuntimeSprites,
		Metadata: map[string]interface{}{
			MetadataKeySpriteName:             "kandev-saved",
			"env_secret_id_SPRITES_API_TOKEN": "sprite-token",
		},
	}})
	if err != nil {
		t.Fatalf("retry RecoverInstancesDetailed: %v", err)
	}
	if len(retried) != 1 || retryOutcomes["session-sprites"] != "" || retried[0].Client == nil {
		t.Fatalf("retry after exact discard returned %d instances, outcome %q; want a new attached proxy", len(retried), retryOutcomes["session-sprites"])
	}
	if retried[0].DiscardRecovery == nil {
		t.Fatal("retried Sprites instance lacks exact-attempt cleanup")
	}
	exec.mu.RLock()
	retriedProxy := exec.proxies["execution-sprites"]
	exec.mu.RUnlock()
	if retriedProxy == nil || retriedProxy == proxy || retriedProxy.proxySession.RemotePort != savedInstancePort {
		t.Fatal("retry did not register a new proxy to the exact saved instance port")
	}
	successor := &SpritesProxySession{spriteName: "successor"}
	exec.mu.Lock()
	exec.proxies["execution-sprites"] = successor
	exec.mu.Unlock()
	retried[0].DiscardRecovery()
	exec.mu.RLock()
	stillCurrent := exec.proxies["execution-sprites"] == successor
	exec.mu.RUnlock()
	if !stillCurrent {
		t.Fatal("discarding a rejected recovery removed a successor proxy")
	}
	closer, ok := interface{}(exec).(Closeable)
	if !ok {
		t.Fatal("SpritesExecutor must close its host-side proxy sessions")
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	mu.Lock()
	gotRequests := append([]string(nil), requests...)
	mu.Unlock()
	if len(gotRequests) != 6 {
		t.Fatalf("Sprites API requests = %q, want provider identity, resource lookup, and read-only proxy for each attempt", gotRequests)
	}
	counts := map[string]int{}
	for _, request := range gotRequests {
		path := strings.SplitN(request, "?", 2)[0]
		counts[path]++
	}
	if counts["GET /v1/sprites/kandev-saved"] != 4 || counts["GET /v1/sprites/kandev-saved/proxy"] != 2 {
		t.Fatalf("Sprites recovery requests = %q, want two provider/resource GETs and one readonly proxy per attempt", gotRequests)
	}
	for _, request := range gotRequests {
		if !strings.HasPrefix(request, "GET /v1/sprites/kandev-saved") {
			t.Fatalf("Sprites recovery issued unexpected request %q", request)
		}
	}
	mu.Lock()
	gotInstanceLookups := append([]string(nil), instanceLookups...)
	mu.Unlock()
	if len(gotInstanceLookups) != 2 {
		t.Fatalf("agentctl instance lookups = %q, want one readonly GET per recovery attempt", gotInstanceLookups)
	}
	for _, lookup := range gotInstanceLookups {
		if lookup != "GET /api/v1/instances/execution-sprites" {
			t.Fatalf("agentctl instance lookup = %q, want exact readonly GET", lookup)
		}
	}
}

func TestSpritesRecoveryClassifiesMissingSavedSprite(t *testing.T) {
	api := newSpritesAPIServer(t)
	api.mu.Lock()
	api.getStatus = http.StatusNotFound
	api.mu.Unlock()
	exec := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{"sprite-token": "api-token"}})
	setter, ok := interface{}(exec).(spritesClientFactorySetter)
	if !ok {
		t.Fatal("SpritesExecutor does not expose the recovery client factory seam")
	}
	setter.setSpritesClientFactory(func(token string) *sprites.Client {
		return sprites.New(token, sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
	})
	recovery, ok := interface{}(exec).(DetailedRecoveryBackend)
	if !ok {
		t.Fatal("SpritesExecutor must classify unknown versus absent remote recovery candidates")
	}
	instances, outcomes, err := recovery.RecoverInstancesDetailed(context.Background(), []*models.ExecutorRunning{{
		ID: "session-sprites", SessionID: "session-sprites", TaskID: "task-sprites",
		AgentExecutionID: "execution-sprites", Runtime: agentruntime.RuntimeSprites,
		Metadata: map[string]interface{}{
			MetadataKeySpriteName:             "kandev-gone",
			"env_secret_id_SPRITES_API_TOKEN": "sprite-token",
		},
	}})
	if err != nil {
		t.Fatalf("RecoverInstancesDetailed: %v", err)
	}
	if len(instances) != 0 || outcomes["session-sprites"] != RecoveryOutcomeNoMatchingInstance {
		t.Fatalf("missing saved Sprite = instances %d, outcome %q; want no matching instance", len(instances), outcomes["session-sprites"])
	}
	if len(exec.proxies) != 0 {
		t.Fatalf("missing saved Sprite opened %d host proxies", len(exec.proxies))
	}
	api.mu.Lock()
	created := append([]string(nil), api.created...)
	api.mu.Unlock()
	if len(created) != 0 {
		t.Fatalf("recovery provisioned replacement Sprites %q", created)
	}
}

func TestRemoteContinuitySpritesController(t *testing.T) {
	const (
		sessionID     = "session-sprites-controller"
		taskID        = "task-sprites-controller"
		executionID   = "execution-sprites-controller"
		incarnationID = "incarnation-sprites-controller"
		streamID      = "incarnation-sprites-controller:g2"
	)
	ctx := context.Background()
	home := t.TempDir()
	workspace, fileHashes := writeSpriteDirtyFixture(t)
	request := spriteJournalRequest(home, sessionID, false)
	request.TaskID, request.TaskEnvironmentID = taskID, "environment-"+taskID
	journalPath, err := resolveSpriteDeliveryJournal(ctx, request, localSpriteJournalRunner{}, false)
	require.NoError(t, err)
	stream := continuityReplayStream(sessionID, incarnationID, streamID, "native-sprites-controller", 2, 3, true)
	events := continuityReplayEvents(t, stream, 3, true)
	retained, err := journal.Open(journal.Config{Path: journalPath})
	require.NoError(t, err)
	_, err = retained.AppendBatch(ctx, events)
	require.NoError(t, err)
	require.NoError(t, retained.Close())
	journalBefore, err := os.ReadFile(journalPath)
	require.NoError(t, err)

	repo := newContinuityReplayRepository()
	repo.addStream(stream, 2, "native-sprites-controller")
	server := newContinuityReplayServer(t)
	server.addPeer(executionID, &continuityReplayPeer{
		association: agentctl.AgentSessionAssociation{
			InstanceID: executionID, SessionID: sessionID,
			IncarnationID: incarnationID, HarnessGeneration: 2,
			NativeSessionID: "native-sprites-controller", AgentStatus: agentProcessStatusRunning,
		},
		stream: stream, events: events, pageSize: 2, dropAtRequest: 2,
		projected: repo.projectedCount,
	})
	metadata := map[string]interface{}{
		MetadataKeyOriginalWorkspacePath: workspace,
		MetadataKeyTaskEnvironmentID:     "environment-" + taskID,
	}
	for key, value := range request.Metadata {
		metadata[key] = value
	}
	row := &models.ExecutorRunning{
		ID: sessionID, SessionID: sessionID, TaskID: taskID,
		AgentExecutionID: executionID, Runtime: agentruntime.RuntimeSprites,
		ExecutionProfileID: "profile-sprites-controller", Status: models.ExecutorRunningStatusReady,
		Metadata: metadata,
	}
	buildManager := func() (*Manager, *remoteRecoveryRetry) {
		backend := &task08DetailedRecoveryBackend{MockExecutor: &MockExecutor{name: executor.NameSprites}}
		backend.recoveryResult = func(records []*models.ExecutorRunning) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
			require.Len(t, records, 1)
			record := records[0]
			return []*ExecutorInstance{{
				InstanceID: record.AgentExecutionID, TaskID: record.TaskID, SessionID: record.SessionID,
				RuntimeName: record.Runtime, WorkspacePath: workspace,
				AgentProfileID: record.ExecutionProfileID,
				Client:         server.client(executionID, sessionID),
				Metadata:       cloneRemoteRecoveryRecord(record).Metadata,
			}}, nil, nil
		}
		mgr, _ := task08ManagerWithBackend(t, backend)
		writer := &task08ExecutorInventoryWriter{
			invariantWriter: invariantWriter{prior: cloneRemoteRecoveryRecord(row)},
			rows:            []*models.ExecutorRunning{row},
		}
		mgr.SetExecutorRunningWriter(writer)
		provider := &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
			sessionID: task08RemoteSnapshot(row),
		}}
		mgr.workspaceInfoProvider = provider
		mgr.streamManager.setAgentDeliveryRepository(repo)
		entry := mgr.queueRemoteRecovery(row, provider.snapshots[sessionID])
		require.NotNil(t, entry)
		return mgr, entry
	}

	first, firstEntry := buildManager()
	first.retryRemoteRecovery(ctx, firstEntry)
	require.Same(t, firstEntry, first.pendingRemoteRecoveryForSession(sessionID))
	require.ErrorIs(t, first.recoveryGuard.CheckLaunchAllowed(sessionID), ErrSessionRecoveryGuarded)
	require.Equal(t, int64(2), repo.projectedCount(streamID))
	require.Equal(t, fileHashes, spriteFileHashes(t, workspace),
		"controller shutdown before replay completion must preserve dirty files")
	require.NoError(t, first.Stop())

	// Reconstruct the controller manager with the same database while the helper and files stay live.
	second, secondEntry := buildManager()
	t.Cleanup(func() { require.NoError(t, second.Stop()) })
	second.retryRemoteRecovery(ctx, secondEntry)
	require.Nil(t, second.pendingRemoteRecoveryForSession(sessionID))
	require.Equal(t, int64(3), repo.projectedCount(streamID))
	sequences := repo.projectedSequences(streamID)
	require.Equal(t, []int64{1, 2, 3}, sequences, "recovered output must be committed once and in order")
	terminal := repo.projectedEvent(streamID, 3)
	require.NotNil(t, terminal)
	require.True(t, terminal.Terminal)
	current, tracked := second.executionStore.GetBySessionID(sessionID)
	require.True(t, tracked)
	require.Equal(t, executionID, current.ID, "the reconstructed controller must reattach the exact execution")
	require.Eventually(t, func() bool {
		return server.peerSnapshot(executionID).ackHighWater == 3
	}, 3*time.Second, 10*time.Millisecond)
	require.Equal(t, fileHashes, spriteFileHashes(t, workspace),
		"dirty tracked and untracked files must keep their hashes across controller recovery")
	journalAfter, err := os.ReadFile(journalPath)
	require.NoError(t, err)
	require.Equal(t, journalBefore, journalAfter,
		"controller recovery must preserve the retained journal bytes")
}

func TestSpriteFocusRecovery(t *testing.T) {
	for _, backend := range []string{"sprites_1", "sprites_2"} {
		for _, state := range []string{"warm", "cold", "running"} {
			t.Run(backend+"/"+state, func(t *testing.T) {
				api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method != "GET" || r.URL.Path != "/v1/sprites/fixture" || r.Header.Get("Sprites-Api-Version") != spritesAPIVersion {
						http.Error(w, "unexpected probe", 400)
						return
					}
					body := `{"name":"fixture","backend":"` + backend + `","status":"` + state + `"}`
					if backend == "sprites_2" {
						body = `{"data":` + body + `}`
					}
					_, _ = w.Write([]byte(body))
				}))
				defer api.Close()
				rt := newTestSpritesExecutor(nil)
				rt.spriteAPIBaseURL = api.URL
				rt.tokens["old"] = "fixture"
				instance := &ExecutorInstance{InstanceID: "old", Metadata: map[string]interface{}{MetadataKeySpriteName: "fixture", MetadataKeySpriteBackend: backend}}
				status, err := rt.GetRemoteStatus(t.Context(), instance)
				require.NoError(t, err)
				require.Equal(t, state, status.State)
				instance.Metadata[MetadataKeySpriteBackend] = "foreign"
				_, err = rt.GetRemoteStatus(t.Context(), instance)
				require.Error(t, err)
			})
		}
	}
}

func TestSpriteFocusRollback(t *testing.T) {
	req := &ExecutorCreateRequest{SessionID: "session", PreviousExecutionID: "retained"}
	err := spriteRecoveryError(req, true, errReconnectOwnerBlocked)
	require.ErrorIs(t, err, errReconnectOwnerBlocked)
	require.True(t, agentruntime.IsRetryableSessionRecoveryGuardError(err))
	require.False(t, agentruntime.IsRetryableSessionRecoveryGuardError(spriteRecoveryError(req, false, errReconnectOwnerBlocked)))
}

func TestSpriteFocusPassiveAccess(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  int
		state string
		want  error
	}{
		{"standby", 200, "warm", ErrSandboxPaused},
		{"sleep", 200, "cold", ErrSandboxPaused},
		{"unknown", 200, "", ErrSandboxPaused},
		{"denied", 403, "", ErrSandboxPaused},
		{"missing", 404, "", ErrSandboxPaused},
		{"protected owner", 200, "running", ErrSessionRecoveryRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/sprites/fixture" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(`{"name":"fixture","backend":"sprites_2","status":"` + tc.state + `"}`))
			}))
			defer api.Close()
			rt := newTestSpritesExecutor(nil)
			rt.spriteAPIBaseURL = api.URL
			req := &ExecutorCreateRequest{
				PreviousExecutionID: "retained", InstanceID: "reader", WorkspaceReuseRequired: true,
				Env:                      map[string]string{"SPRITES_API_TOKEN": "fixture"},
				Metadata:                 map[string]interface{}{MetadataKeySpriteName: "fixture"},
				DurableJournalInitialize: new(bool),
			}
			instance, err := rt.CreateInstance(agentruntime.WithPassiveSandboxAccess(t.Context()), req)
			require.ErrorIs(t, err, tc.want)
			require.Nil(t, instance)
			require.Empty(t, rt.tokens)
		})
	}
}

func TestSpriteFocusCachedWorkspaceRejectsColdSprite(t *testing.T) {
	provider := &statusProviderExecutor{
		MockExecutor: MockExecutor{name: executor.NameSprites},
		status:       &RemoteStatus{State: "cold"},
	}
	mgr := newRemoteStatusManager(t, provider)
	require.NoError(t, mgr.executionStore.Add(&AgentExecution{
		ID: "exec-1", SessionID: "session-1", RuntimeName: agentruntime.RuntimeSprites,
	}))
	execution, err := mgr.GetOrEnsureExecution(t.Context(), "session-1")
	require.Nil(t, execution)
	require.ErrorIs(t, err, ErrSandboxPaused)
	require.Len(t, provider.observed, 1)
}
