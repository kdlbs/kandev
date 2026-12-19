package lifecycle

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/server/api"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/clarification/protocol"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/opencode"
	mcpserver "github.com/kandev/kandev/internal/mcp/server"
	"github.com/kandev/kandev/pkg/agent"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

const wakeReconnectSession = "wake-reconnect-session"

// TestWakeReconnect exercises surviving pending provider interactions across a
// backend stream recovery and rejects stale replies after an ACP replacement.
func TestWakeReconnect(t *testing.T) {
	t.Run("surviving stream keeps pending actions and deadlines", func(t *testing.T) {
		fixture := newWakeReconnectFixture(t, "wake-stream")
		snapshot, formPendingID := fixture.waitForPending(t)

		require.Len(t, snapshot, 1)
		original := snapshot[0]
		require.Equal(t, wakeReconnectSession, original.SessionID)
		require.Equal(t, streams.PermissionStatusPending, original.Status)
		require.NotEmpty(t, original.RequestID)
		require.NotEmpty(t, original.PendingID)
		require.False(t, original.CreatedAt.IsZero())
		require.NotNil(t, fixture.backend.entry(formPendingID))
		require.Equal(t, 1, fixture.backend.distinctEntries())

		// Rollback policy fences new prompts while pending replies stay live.
		fixture.manager.sessionManager.acpV2Enabled = false
		err := fixture.manager.sessionManager.callAgentctlPrompt(
			t.Context(), fixture.execution, "blocked by rollback policy", nil, 1, false, "",
		)
		require.ErrorIs(t, err, errACPV2ReconnectRequired)
		require.Zero(t, fixture.traceCount("prompt"))

		// Drop the backend stream and let the lifecycle stream manager reattach
		// to the same agentctl process and ACP session.
		fixture.client.CloseUpdatesStream()
		fixture.waitForReattach(t)
		require.Eventually(t, func() bool {
			return fixture.backend.dispatchCount() >= 2
		}, 5*time.Second, 10*time.Millisecond, "form callback was not retried over the reattached stream")

		recovered, err := fixture.manager.ListPendingPermissionsBySessionID(t.Context(), fixture.execution.SessionID)
		require.NoError(t, err)
		require.Len(t, recovered, 1)
		require.Equal(t, original.RequestID, recovered[0].RequestID)
		require.Equal(t, original.PendingID, recovered[0].PendingID)
		require.Equal(t, original.CreatedAt, recovered[0].CreatedAt)
		require.Equal(t, original.Options, recovered[0].Options)
		require.Equal(t, 1, fixture.backend.distinctEntries())
		require.Equal(t, 1, fixture.traceCount("wake_permission_request"))
		require.Equal(t, 1, fixture.traceCount("wake_form_request"))

		resolved, err := fixture.manager.ResolvePermissionBySessionID(
			t.Context(), fixture.execution.SessionID,
			original.RequestID, original.PendingID, "allow",
		)
		require.NoError(t, err)
		require.Equal(t, "resolved", resolved.Status)
		require.Equal(t, "allow", resolved.OptionID)
		_, err = fixture.manager.ResolvePermissionBySessionID(
			t.Context(), fixture.execution.SessionID,
			original.RequestID, original.PendingID, "allow",
		)
		require.Error(t, err, "a surviving permission must be answerable once")
		fixture.waitForTrace("permission_response", "selected:allow")
		require.Equal(t, 1, fixture.traceCount("permission_response"))

		answer := protocol.Response{Answers: []protocol.Answer{{
			QuestionID: "choice", SelectedOptions: []string{"yes"},
		}}}
		require.True(t, fixture.backend.answer(formPendingID, answer))
		require.False(t, fixture.backend.answer(formPendingID, answer), "a surviving form must be answerable once")
		fixture.waitForTrace("wake_form_response", "accept:yes")
		require.Equal(t, 1, fixture.traceCount("wake_form_response"))
		require.Equal(t, 1, fixture.traceCount("wake_form_request"))
	})

	t.Run("surviving stream keeps original permission deadline", func(t *testing.T) {
		const permissionTimeout = 3 * time.Second
		fixture := newWakeReconnectFixture(t, "wake-deadline", func(cfg *config.InstanceConfig) {
			cfg.PermissionTimeout = permissionTimeout
		})
		snapshot, formPendingID := fixture.waitForPending(t)
		require.Len(t, snapshot, 1)
		original := snapshot[0]
		require.WithinDuration(t, time.Now(), original.CreatedAt, 2*time.Second)

		// Reattach about halfway through the permission deadline. A reconnect
		// must preserve the original request and its remaining lifetime rather
		// than issuing a fresh deadline.
		remaining := time.Until(original.CreatedAt.Add(permissionTimeout))
		if remaining > permissionTimeout/2 {
			time.Sleep(remaining - permissionTimeout/2)
		}
		fixture.client.CloseUpdatesStream()
		fixture.waitForReattach(t)
		reattachedAt := time.Now()
		require.Less(t, reattachedAt.Sub(original.CreatedAt), permissionTimeout*3/4,
			"stream did not reattach within the permission deadline window")
		require.Eventually(t, func() bool {
			return fixture.backend.dispatchCount() >= 2
		}, 5*time.Second, 10*time.Millisecond, "form callback was not retried over the reattached stream")

		recovered, err := fixture.manager.ListPendingPermissionsBySessionID(t.Context(), fixture.execution.SessionID)
		require.NoError(t, err)
		require.Len(t, recovered, 1, "permission must survive the stream reattach with its original deadline")
		require.Equal(t, original.RequestID, recovered[0].RequestID)
		require.Equal(t, original.PendingID, recovered[0].PendingID)
		require.Equal(t, original.CreatedAt, recovered[0].CreatedAt)

		require.Eventually(t, func() bool {
			pending, listErr := fixture.manager.ListPendingPermissionsBySessionID(
				t.Context(), fixture.execution.SessionID,
			)
			return listErr == nil && len(pending) == 0
		}, permissionTimeout, 25*time.Millisecond, "original permission deadline did not expire after reattach")
		fixture.waitForTrace("permission_response", "cancelled")
		require.Less(t, time.Since(reattachedAt), permissionTimeout*3/4,
			"permission deadline appears to have been reset by the stream reattach")
		require.Zero(t, fixture.traceCountValue("permission_response", "selected:allow"))
		require.Zero(t, fixture.traceCountValue("permission_response", "selected:reject"))

		// The unrelated form surviving the same reattach remains answerable.
		require.True(t, fixture.backend.answer(formPendingID, protocol.Response{
			Answers: []protocol.Answer{{QuestionID: "choice", SelectedOptions: []string{"yes"}}},
		}))
		fixture.waitForTrace("wake_form_response", "accept:yes")
	})

	t.Run("ACP replacement rejects obsolete replies", func(t *testing.T) {
		fixture := newWakeReconnectFixture(t, "wake-replacement")
		before, oldFormPendingID := fixture.waitForPending(t)
		require.Len(t, before, 1)
		oldPermission := before[0]

		fixture.stopProcess()
		require.Eventually(t, func() bool {
			return fixture.backend.wasCancelled(oldFormPendingID)
		}, 5*time.Second, 10*time.Millisecond, "shutdown must retire the old form waiter")
		require.False(t, fixture.backend.answer(oldFormPendingID, protocol.Response{
			Answers: []protocol.Answer{{QuestionID: "choice", SelectedOptions: []string{"no"}}},
		}), "shutdown must retire the old form waiter")
		require.Eventually(t, func() bool {
			pending, err := fixture.manager.ListPendingPermissionsBySessionID(
				t.Context(), fixture.execution.SessionID,
			)
			return err == nil && len(pending) == 0
		}, 5*time.Second, 10*time.Millisecond, "shutdown must retire the old permission")
		require.Zero(t, fixture.traceCountValue("permission_response", "selected:allow"))
		require.Zero(t, fixture.traceCountValue("permission_response", "selected:reject"))
		require.Zero(t, fixture.traceCountValue("wake_form_response", "accept:yes"))
		require.Zero(t, fixture.traceCountValue("wake_form_response", "accept:no"))

		// Start a replacement ACP process and session in the same agentctl
		// instance, then verify the old identities cannot touch it.
		fixture.initializeSession(t, fixture.startProcess(t))
		current, newFormPendingID := fixture.waitForPending(t)
		require.Len(t, current, 1)
		newPermission := current[0]
		require.NotEqual(t, oldPermission.RequestID, newPermission.RequestID)
		require.NotEqual(t, oldPermission.PendingID, newPermission.PendingID)
		require.NotEqual(t, oldFormPendingID, newFormPendingID)

		_, err := fixture.manager.ResolvePermissionBySessionID(
			t.Context(), fixture.execution.SessionID,
			oldPermission.RequestID, oldPermission.PendingID, "allow",
		)
		require.Error(t, err, "old permission identity must not resolve a replacement connection")
		stillPending, err := fixture.manager.ListPendingPermissionsBySessionID(
			t.Context(), fixture.execution.SessionID,
		)
		require.NoError(t, err)
		require.Len(t, stillPending, 1)
		require.Equal(t, newPermission.PendingID, stillPending[0].PendingID)
		require.False(t, fixture.backend.answer(oldFormPendingID, protocol.Response{
			Answers: []protocol.Answer{{QuestionID: "choice", SelectedOptions: []string{"no"}}},
		}))
		require.NotNil(t, fixture.backend.entry(newFormPendingID))
		require.Zero(t, fixture.traceCountValue("permission_response", "selected:allow"))
		require.Zero(t, fixture.traceCountValue("wake_form_response", "accept:yes"))

		_, err = fixture.manager.ResolvePermissionBySessionID(
			t.Context(), fixture.execution.SessionID,
			newPermission.RequestID, newPermission.PendingID, "allow",
		)
		require.NoError(t, err)
		require.True(t, fixture.backend.answer(newFormPendingID, protocol.Response{
			Answers: []protocol.Answer{{QuestionID: "choice", SelectedOptions: []string{"yes"}}},
		}))
		fixture.waitForTrace("permission_response", "selected:allow")
		fixture.waitForTrace("wake_form_response", "accept:yes")
		require.Equal(t, 2, fixture.traceCount("wake_permission_request"))
		require.Equal(t, 2, fixture.traceCount("wake_form_request"))
		require.Equal(t, 1, fixture.traceCountValue("permission_response", "selected:allow"))
		require.Zero(t, fixture.traceCountValue("permission_response", "selected:reject"))
		require.Equal(t, 1, fixture.traceCountValue("wake_form_response", "accept:yes"))
		require.Zero(t, fixture.traceCountValue("wake_form_response", "accept:no"))
	})
}

type wakeReconnectFixture struct {
	t             *testing.T
	tracePath     string
	readyPath     string
	procMgr       *process.Manager
	client        *agentctl.Client
	server        *httptest.Server
	backend       *wakeQuestionBackend
	streamManager *StreamManager
	execution     *AgentExecution
	manager       *Manager
	stopped       sync.Once
}

func newWakeReconnectFixture(t *testing.T, prefix string, configure ...func(*config.InstanceConfig)) *wakeReconnectFixture {
	t.Helper()
	tracePath := filepath.Join(t.TempDir(), prefix+".jsonl")
	readyPath := filepath.Join(t.TempDir(), prefix+".ready")
	workspace := t.TempDir()
	cfg := &config.InstanceConfig{
		WorkDir: workspace, SessionID: wakeReconnectSession, TaskID: "task-wake",
		InstanceID: prefix + "-instance", Protocol: agent.ProtocolACP, AgentType: "claude-acp",
		DeliveryIncarnationID: "incarnation-wake", DeliveryHarnessGeneration: 1,
		DeliveryStreamID: "stream-wake", DurableJournalPath: filepath.Join(t.TempDir(), "delivery.bbolt"),
		AutoApprovePermissions: false,
		AgentEnv: append(os.Environ(),
			"KANDEV_WAKE_RECONNECT_HELPER=1",
			"KANDEV_WAKE_RECONNECT_TRACE="+tracePath,
			"KANDEV_WAKE_RECONNECT_READY="+readyPath,
		),
	}
	for _, apply := range configure {
		apply(cfg)
	}
	procMgr := process.NewManager(cfg, newTestLogger())
	backendClient := mcpserver.NewChannelBackendClient(newTestLogger())
	backendClient.SetAttachmentSnapshotter(func() mcpserver.AttachmentSnapshot {
		snap := procMgr.AttachmentSnapshot()
		return mcpserver.AttachmentSnapshot{
			Attached: snap.Attached, Ready: snap.Ready, Exhausted: snap.Exhausted,
			Epoch: snap.Epoch, ChangeCh: snap.ChangeCh,
		}
	})
	server := httptest.NewServer(api.NewServer(cfg, procMgr, nil, backendClient, newTestLogger()).Router())
	host, portText, err := net.SplitHostPort(server.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)

	executable, err := os.Executable()
	require.NoError(t, err)
	args := []string{executable, "-test.run=^TestWakeReconnectACPHelper$"}
	require.NoError(t, procMgr.ConfigureRuntime("", args, true, nil, "", nil, false, false, true,
		nil, nil, opencode.Runtime{}, launchwrapper.Spec{}))

	client := agentctl.NewClient(host, port, newTestLogger())
	client.SetACPProtocolVersion(2)
	backend := newWakeQuestionBackend()
	cm := NewStreamManager(newTestLogger(), StreamCallbacks{}, backend, nil)
	cm.reattachBackoff = []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 40 * time.Millisecond}
	execution := &AgentExecution{
		ID: "exec-" + prefix, TaskID: "task-wake", SessionID: wakeReconnectSession,
		Status:       v1.AgentStatusRunning,
		DeliveryMode: DurableDeliveryV1, DeliveryIncarnationID: "incarnation-wake",
		DeliveryHarnessGeneration: 1, DeliveryStreamID: "stream-wake",
	}
	execution.setACPSessionID(wakeReconnectSession)
	execution.SetAgentCtlClientForTesting(client)
	manager := newTestManager(t)
	manager.sessionManager.acpV2Enabled = true
	require.NoError(t, manager.executionStore.Add(execution))

	fixture := &wakeReconnectFixture{
		t: t, tracePath: tracePath, readyPath: readyPath, procMgr: procMgr,
		client: client, server: server, backend: backend, streamManager: cm,
		execution: execution, manager: manager,
	}
	generation := fixture.startProcess(t)
	require.NoError(t, cm.dialUpdatesStream(execution, nil, updatesStreamDialOptions{}))
	require.Eventually(t, func() bool { return client.HasAgentStream() }, 5*time.Second, 10*time.Millisecond)
	fixture.initializeSession(t, generation)
	t.Cleanup(fixture.close)
	return fixture
}

func (f *wakeReconnectFixture) startProcess(t *testing.T) uint64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	generation, err := f.procMgr.StartWithGeneration(ctx)
	require.NoError(t, err)
	return generation
}

func (f *wakeReconnectFixture) initializeSession(t *testing.T, generation uint64) {
	t.Helper()
	_ = os.Remove(f.readyPath)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	adapter, _, err := f.procMgr.InitializeAdapter(ctx, f.procMgr.GetAdapter(), generation)
	require.NoError(t, err)
	sessionID, err := adapter.NewSession(ctx, nil)
	require.NoError(t, err)
	require.Equal(t, wakeReconnectSession, sessionID)
	require.NoError(t, os.WriteFile(f.readyPath, []byte("ready"), 0o600))
}

func (f *wakeReconnectFixture) close() {
	f.stopped.Do(func() {
		f.streamManager.Wait()
		f.client.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = f.procMgr.StopForTeardown(ctx)
		cancel()
		f.server.Close()
	})
}

func (f *wakeReconnectFixture) stopProcess() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(f.t, f.procMgr.StopAgentProcess(ctx))
}

func (f *wakeReconnectFixture) waitForPending(t *testing.T) ([]streams.PendingAgentPermission, string) {
	t.Helper()
	var permissions []streams.PendingAgentPermission
	require.Eventually(t, func() bool {
		found, err := f.manager.ListPendingPermissionsBySessionID(t.Context(), f.execution.SessionID)
		if err != nil {
			return false
		}
		permissions = found
		return len(permissions) == 1
	}, 10*time.Second, 25*time.Millisecond, "permission request did not reach the backend")
	var formPendingID string
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		formPendingID = f.backend.activePendingID()
		if formPendingID != "" {
			return permissions, formPendingID
		}
		time.Sleep(25 * time.Millisecond)
	}
	entries := f.backend.snapshotEntries()
	t.Logf("form pending timeout: trace=%v dispatches=%d entries=%+v",
		f.traceRecords(), f.backend.dispatchCount(), entries)
	require.FailNow(t, "form request did not reach the backend")
	return permissions, formPendingID
}

func (f *wakeReconnectFixture) waitForReattach(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool {
		return f.client.HasAgentStream()
	}, 10*time.Second, 20*time.Millisecond, "backend stream did not reattach")
}

func (f *wakeReconnectFixture) traceRecords() []map[string]string {
	return readWakeTrace(f.tracePath)
}

func (f *wakeReconnectFixture) traceCount(event string) int {
	return traceCountAt(f.tracePath, event)
}

func (f *wakeReconnectFixture) traceCountValue(event, value string) int {
	count := 0
	for _, record := range f.traceRecords() {
		if record["event"] == event && record["value"] == value {
			count++
		}
	}
	return count
}

func (f *wakeReconnectFixture) waitForTrace(event, value string) {
	f.t.Helper()
	require.Eventually(f.t, func() bool {
		for _, record := range f.traceRecords() {
			if record["event"] == event && record["value"] == value {
				return true
			}
		}
		return false
	}, 5*time.Second, 20*time.Millisecond, "missing wake trace %s=%s", event, value)
}

func readWakeTrace(path string) []map[string]string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var records []map[string]string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var record map[string]string
		if json.Unmarshal([]byte(line), &record) == nil {
			records = append(records, record)
		}
	}
	return records
}

func traceCountAt(path, event string) int {
	count := 0
	for _, record := range readWakeTrace(path) {
		if record["event"] == event {
			count++
		}
	}
	return count
}

type wakeQuestionEntry struct {
	pendingID string
	mu        sync.Mutex
	done      chan struct{}
	response  *protocol.Response
	cancelled bool
}

type wakeQuestionBackend struct {
	mu          sync.Mutex
	entries     map[string]*wakeQuestionEntry
	dispatches  atomic.Int64
	cancelCalls atomic.Int64
}

func newWakeQuestionBackend() *wakeQuestionBackend {
	return &wakeQuestionBackend{entries: make(map[string]*wakeQuestionEntry)}
}

func (b *wakeQuestionBackend) Dispatch(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	switch msg.Action {
	case ws.ActionMCPCancelNativeClarification:
		var scope protocol.NativeQuestionScope
		if json.Unmarshal(msg.Payload, &scope) != nil {
			return ws.NewResponse(msg.ID, msg.Action, map[string]any{"ok": true})
		}
		b.cancelCalls.Add(1)
		entry := b.entry(scope.PendingID())
		if entry != nil {
			entry.mu.Lock()
			if entry.response == nil && !entry.cancelled {
				entry.cancelled = true
				close(entry.done)
			}
			entry.mu.Unlock()
		}
		return ws.NewResponse(msg.ID, msg.Action, map[string]any{"ok": true})
	case ws.ActionMCPAskUserQuestion:
		var payload struct {
			protocol.NativeQuestionScope
			Questions []protocol.Question `json:"questions"`
		}
		if json.Unmarshal(msg.Payload, &payload) != nil {
			return nil, errors.New("invalid native question payload")
		}
		pendingID := payload.PendingID()
		if pendingID == "" {
			return nil, errors.New("invalid native question scope")
		}
		b.dispatches.Add(1)
		b.mu.Lock()
		entry := b.entries[pendingID]
		if entry == nil {
			entry = &wakeQuestionEntry{pendingID: pendingID, done: make(chan struct{})}
			b.entries[pendingID] = entry
		}
		b.mu.Unlock()
		select {
		case <-entry.done:
			entry.mu.Lock()
			defer entry.mu.Unlock()
			if entry.cancelled {
				return nil, errors.New("native question cancelled")
			}
			if entry.response == nil {
				return nil, errors.New("native question ended without response")
			}
			return ws.NewResponse(msg.ID, msg.Action, entry.response)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	default:
		return nil, errors.New("unexpected MCP action")
	}
}

func (b *wakeQuestionBackend) entry(pendingID string) *wakeQuestionEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.entries[pendingID]
}

func (b *wakeQuestionBackend) activePendingID() string {
	b.mu.Lock()
	entries := make([]*wakeQuestionEntry, 0, len(b.entries))
	for _, entry := range b.entries {
		entries = append(entries, entry)
	}
	b.mu.Unlock()
	for _, entry := range entries {
		entry.mu.Lock()
		live := entry.response == nil && !entry.cancelled
		entry.mu.Unlock()
		if live {
			return entry.pendingID
		}
	}
	return ""
}

func (b *wakeQuestionBackend) distinctEntries() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.entries)
}

func (b *wakeQuestionBackend) snapshotEntries() map[string]string {
	b.mu.Lock()
	entries := make(map[string]*wakeQuestionEntry, len(b.entries))
	for id, entry := range b.entries {
		entries[id] = entry
	}
	b.mu.Unlock()
	result := make(map[string]string, len(entries))
	for id, entry := range entries {
		entry.mu.Lock()
		result[id] = fmt.Sprintf("response=%v cancelled=%v", entry.response != nil, entry.cancelled)
		entry.mu.Unlock()
	}
	return result
}

func (b *wakeQuestionBackend) dispatchCount() int64 {
	return b.dispatches.Load()
}

func (b *wakeQuestionBackend) answer(pendingID string, response protocol.Response) bool {
	entry := b.entry(pendingID)
	if entry == nil {
		return false
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.response != nil || entry.cancelled {
		return false
	}
	entry.response = &response
	close(entry.done)
	return true
}

func (b *wakeQuestionBackend) wasCancelled(pendingID string) bool {
	entry := b.entry(pendingID)
	if entry == nil {
		return false
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	return entry.cancelled
}

func TestWakeReconnectACPHelper(t *testing.T) {
	if os.Getenv("KANDEV_WAKE_RECONNECT_HELPER") != "1" {
		return
	}
	tracePath := os.Getenv("KANDEV_WAKE_RECONNECT_TRACE")
	trace := func(event, value string) {
		record, _ := json.Marshal(map[string]string{"event": event, "value": value})
		file, err := os.OpenFile(tracePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = file.Write(append(record, '\n'))
			_ = file.Close()
		}
	}
	writer := bufio.NewWriter(os.Stdout)
	encoder := json.NewEncoder(writer)
	write := func(frame any) {
		_ = encoder.Encode(frame)
		_ = writer.Flush()
	}
	writeNotification := func(method string, params any) {
		write(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	}
	sessionID := wakeReconnectSession
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var frame struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if json.Unmarshal(scanner.Bytes(), &frame) != nil {
			continue
		}
		if frame.Method != "" && len(frame.ID) > 0 {
			switch frame.Method {
			case "initialize":
				write(map[string]any{"jsonrpc": "2.0", "id": frame.ID, "result": map[string]any{
					"protocolVersion": 2, "info": map[string]any{"name": "fixture", "version": "1"},
					"capabilities": map[string]any{"session": map[string]any{"mcp": map[string]any{"http": map[string]any{}}}},
				}})
			case "session/new":
				write(map[string]any{"jsonrpc": "2.0", "id": frame.ID, "result": map[string]any{
					"sessionId": sessionID,
				}})
				waitHelperReady()
				writeNotification("session/update", map[string]any{
					"sessionId": sessionID,
					"update":    map[string]any{"sessionUpdate": "state_update", "state": "requires_action"},
				})
				trace("wake_permission_request", "1")
				write(map[string]any{"jsonrpc": "2.0", "id": 9001, "method": "session/request_permission",
					"params": map[string]any{
						"sessionId": sessionID, "title": "Read log",
						"subject": map[string]any{"type": "tool_call", "toolCall": map[string]any{"toolCallId": "wake-tool", "name": "Read"}},
						"options": []map[string]any{
							{"optionId": "allow", "name": "Approve", "kind": "allow_once"},
							{"optionId": "reject", "name": "Reject", "kind": "reject_once"},
						},
					}})
				trace("wake_form_request", "1")
				write(map[string]any{"jsonrpc": "2.0", "id": 9002, "method": "elicitation/create",
					"params": map[string]any{
						"sessionId": sessionID, "mode": "form", "message": "Continue?",
						"requestedSchema": json.RawMessage(`{"type":"object","properties":{"choice":{"type":"string","title":"Choice","description":"Continue?","enum":["yes","no"]}},"required":["choice"]}`),
					}})
			case "session/close":
				write(map[string]any{"jsonrpc": "2.0", "id": frame.ID, "result": map[string]any{}})
			case "session/prompt":
				trace("prompt", "1")
				write(map[string]any{"jsonrpc": "2.0", "id": frame.ID, "result": map[string]any{"messageId": "unexpected"}})
			default:
				write(map[string]any{"jsonrpc": "2.0", "id": frame.ID, "error": map[string]any{"code": -32601, "message": "method not found"}})
			}
			continue
		}
		if len(frame.ID) > 0 {
			traceWakeHelperResponse(string(frame.ID), frame.Result, frame.Error, trace)
			continue
		}
		if frame.Method == "session/cancel" {
			trace("session_cancel", "1")
		}
	}
	os.Exit(0)
}

func traceWakeHelperResponse(
	id string, result, errRaw json.RawMessage, trace func(string, string),
) {
	switch id {
	case "9001":
		var response struct {
			Outcome struct {
				Outcome  string `json:"outcome"`
				OptionID string `json:"optionId"`
			} `json:"outcome"`
		}
		if json.Unmarshal(result, &response) != nil {
			if len(errRaw) > 0 {
				trace("permission_response", "error")
			}
			return
		}
		value := response.Outcome.Outcome
		if value == "selected" {
			value += ":" + response.Outcome.OptionID
		}
		trace("permission_response", value)
	case "9002":
		var response struct {
			Action  string                     `json:"action"`
			Content map[string]json.RawMessage `json:"content"`
		}
		if json.Unmarshal(result, &response) != nil {
			if len(errRaw) > 0 {
				trace("wake_form_response", "error")
			}
			return
		}
		value := response.Action
		if raw, ok := response.Content["choice"]; ok {
			var choice string
			if json.Unmarshal(raw, &choice) == nil && choice != "" {
				value += ":" + choice
			}
		}
		trace("wake_form_response", value)
	}
}

func waitHelperReady() {
	readyPath := os.Getenv("KANDEV_WAKE_RECONNECT_READY")
	if readyPath == "" {
		return
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(readyPath); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}
