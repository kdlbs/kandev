package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type sessionMCPStateFake struct {
	mu    sync.Mutex
	state map[string]mcpconfig.SessionMCPSelectionState
}

func newSessionMCPStateFake() *sessionMCPStateFake {
	return &sessionMCPStateFake{state: make(map[string]mcpconfig.SessionMCPSelectionState)}
}

func (r *sessionMCPStateFake) GetMCPSelectionState(_ context.Context, sessionID string) (mcpconfig.SessionMCPSelectionState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.state[sessionID]
	if !ok {
		return mcpconfig.SessionMCPSelectionState{}, mcpconfig.ErrMCPSelectionStateNotFound
	}
	return state, nil
}

func (r *sessionMCPStateFake) SaveMCPSelectionState(_ context.Context, sessionID string, state mcpconfig.SessionMCPSelectionState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.state[sessionID] = state
	return nil
}

type sessionMCPResolverFake struct{}

func (r *sessionMCPResolverFake) Resolve(context.Context, mcpconfig.ResolutionContext, mcpconfig.Policy) (*mcpconfig.EffectiveMCPResolution, error) {
	return &mcpconfig.EffectiveMCPResolution{Servers: []mcpconfig.ResolvedServer{}}, nil
}

// blockingSessionMCPResolver blocks the first resolution (the background MCP
// operation) until release closes. Later resolutions return a distinct setup so
// a reset replacement's own acceptance is distinguishable from stale work.
type blockingSessionMCPResolver struct {
	entered     chan struct{}
	release     chan struct{}
	enteredOnce sync.Once
	mu          sync.Mutex
	calls       int
}

func (r *blockingSessionMCPResolver) Resolve(ctx context.Context, _ mcpconfig.ResolutionContext, _ mcpconfig.Policy) (*mcpconfig.EffectiveMCPResolution, error) {
	r.mu.Lock()
	call := r.calls
	r.calls++
	r.mu.Unlock()
	if call == 0 {
		r.enteredOnce.Do(func() { close(r.entered) })
		select {
		case <-r.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	definitionID := "fresh"
	if call == 0 {
		definitionID = "stale"
	}
	return &mcpconfig.EffectiveMCPResolution{
		DesiredRevision: 2,
		Setup: &mcpconfig.MCPSetupSnapshot{Version: 1, Servers: []mcpconfig.MCPSetupServer{{
			DefinitionID: definitionID, Revision: 1, Enabled: true, DisplayName: definitionID, RuntimeName: definitionID,
		}}},
		Servers: []mcpconfig.ResolvedServer{{
			Name: definitionID, DefinitionID: definitionID, DefinitionRevision: 1,
		}},
	}, nil
}

func newSessionMCPExecution(client *agentctl.Client) *AgentExecution {
	execution := &AgentExecution{
		ID: "execution-1", TaskID: "task-1", SessionID: "session-1",
		WorkspaceID: "workspace-1", AgentProfileID: "profile-1",
		WorkspacePath: "/workspace",
		Status:        v1.AgentStatusReady, agentctl: client,
	}
	execution.setACPSessionID("acp-session-1")
	return execution
}

func TestFailedSessionMCPCredentialStoresOnlySafeInputContext(t *testing.T) {
	mgr := newTestManager(t)
	repo := newSessionMCPStateFake()
	repo.state["session-1"] = mcpconfig.SessionMCPSelectionState{DesiredRevision: 2, AppliedRevision: 1}
	mgr.SetMCPSelectionStateRepository(repo)
	err := mgr.saveFailedSessionMCP(context.Background(), "session-1", 2, &mcpconfig.MCPSecretResolutionError{RuntimeName: "portal", InputName: "Authorization"})
	if err != nil {
		t.Fatal(err)
	}
	state, _ := repo.GetMCPSelectionState(context.Background(), "session-1")
	if state.FailureCode != "secret_resolution_failed" || state.FailureSummary != `{"runtime_name":"portal","input_name":"Authorization"}` || state.AppliedRevision != 1 {
		t.Fatalf("unexpected credential failure state: %#v", state)
	}
}

func TestApplyPendingSessionMCPDefersWhileTurnIsActive(t *testing.T) {
	mgr := newTestManager(t)
	stateRepo := newSessionMCPStateFake()
	stateRepo.state["session-1"] = mcpconfig.SessionMCPSelectionState{
		DesiredRevision: 2, AppliedRevision: 1, ApplyState: mcpconfig.SessionMCPApplyStatePendingIdle,
	}
	mgr.SetMCPSelectionStateRepository(stateRepo)
	client := agentctl.NewClient("127.0.0.1", 1, newTestLogger())
	execution := newSessionMCPExecution(client)
	execution.Status = v1.AgentStatusRunning
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	if err := mgr.applyPendingSessionMCP(context.Background(), execution.SessionID); err != nil {
		t.Fatalf("applyPendingSessionMCP: %v", err)
	}
	state, _ := stateRepo.GetMCPSelectionState(context.Background(), execution.SessionID)
	if state.ApplyState != mcpconfig.SessionMCPApplyStatePendingIdle || state.AppliedRevision != 1 {
		t.Fatalf("state = %#v, want pending idle with prior revision", state)
	}
}

func TestCompletedTurnReappliesPendingSessionMCP(t *testing.T) {
	client, actions, cleanup := newSessionMCPClient(t, false, false, true)
	defer cleanup()
	mgr := newTestManager(t)
	mgr.mcpResolver = &sessionMCPResolverFake{}
	stateRepo := newSessionMCPStateFake()
	stateRepo.state["session-1"] = mcpconfig.SessionMCPSelectionState{
		DesiredRevision: 1, AppliedRevision: 0, ApplyState: mcpconfig.SessionMCPApplyStatePendingIdle,
	}
	mgr.SetMCPSelectionStateRepository(stateRepo)
	execution := newSessionMCPExecution(client)
	execution.Status = v1.AgentStatusRunning
	execution.promptDoneCh = make(chan PromptCompletionSignal, 1)
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}
	generation, err := mgr.executionStore.BeginPrompt(execution.ID)
	if err != nil {
		t.Fatalf("begin prompt: %v", err)
	}

	if !mgr.handleCompleteEvent(execution, &agentctl.AgentEvent{
		Type:             "complete",
		SessionID:        execution.SessionID,
		PromptGeneration: generation,
		Data:             map[string]any{"stop_reason": "end_turn"},
	}) {
		t.Fatal("completed turn was not accepted")
	}
	if got := <-actions; got != "agent.initialize" {
		t.Fatalf("first action = %q, want initialize", got)
	}
	select {
	case got := <-actions:
		if got != "agent.session.load" {
			t.Fatalf("second action = %q, want session.load", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("completed turn did not retry pending session MCP configuration")
	}

	deadline := time.After(2 * time.Second)
	for {
		state, _ := stateRepo.GetMCPSelectionState(context.Background(), execution.SessionID)
		if state.ApplyState == mcpconfig.SessionMCPApplyStateApplied && state.AppliedRevision == 1 {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("state = %#v, want applied revision 1", state)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestApplyPendingSessionMCPUsesResumeAndRecordsAppliedAttempt(t *testing.T) {
	client, actions, cleanup := newSessionMCPClient(t, false, true, false)
	defer cleanup()
	mgr := newTestManager(t)
	mgr.mcpResolver = &sessionMCPResolverFake{}
	stateRepo := newSessionMCPStateFake()
	stateRepo.state["session-1"] = mcpconfig.SessionMCPSelectionState{
		DesiredRevision: 2, AppliedRevision: 1, ApplyState: mcpconfig.SessionMCPApplyStatePendingIdle,
	}
	mgr.SetMCPSelectionStateRepository(stateRepo)
	execution := newSessionMCPExecution(client)
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	if err := mgr.applyPendingSessionMCP(context.Background(), execution.SessionID); err != nil {
		t.Fatalf("applyPendingSessionMCP: %v", err)
	}
	if got := <-actions; got != "agent.initialize" {
		t.Fatalf("first action = %q", got)
	}
	if got := <-actions; got != "agent.session.resume" {
		t.Fatalf("second action = %q, want resume", got)
	}
	state, _ := stateRepo.GetMCPSelectionState(context.Background(), execution.SessionID)
	if state.ApplyState != mcpconfig.SessionMCPApplyStateApplied || state.AppliedRevision != 2 || state.AttachmentAttemptID != "attempt-resume" {
		t.Fatalf("state = %#v", state)
	}
}

func TestApplyPendingSessionMCPFallsBackToLoad(t *testing.T) {
	client, actions, cleanup := newSessionMCPClient(t, true, true, true)
	defer cleanup()
	mgr := newTestManager(t)
	mgr.mcpResolver = &sessionMCPResolverFake{}
	stateRepo := newSessionMCPStateFake()
	stateRepo.state["session-1"] = mcpconfig.SessionMCPSelectionState{
		DesiredRevision: 1, AppliedRevision: 0, ApplyState: mcpconfig.SessionMCPApplyStatePendingIdle,
	}
	mgr.SetMCPSelectionStateRepository(stateRepo)
	if err := mgr.executionStore.Add(newSessionMCPExecution(client)); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	if err := mgr.applyPendingSessionMCP(context.Background(), "session-1"); err != nil {
		t.Fatalf("applyPendingSessionMCP: %v", err)
	}
	if got := <-actions; got != "agent.initialize" {
		t.Fatalf("first action = %q", got)
	}
	if got := <-actions; got != "agent.session.resume" {
		t.Fatalf("second action = %q", got)
	}
	if got := <-actions; got != "agent.session.load" {
		t.Fatalf("third action = %q, want load", got)
	}
	state, _ := stateRepo.GetMCPSelectionState(context.Background(), "session-1")
	if state.ApplyState != mcpconfig.SessionMCPApplyStateApplied || state.AttachmentAttemptID != "attempt-load" {
		t.Fatalf("state = %#v", state)
	}
}

func TestApplyPendingSessionMCPRestoresRuntimeConfigAfterLoad(t *testing.T) {
	client, actions, cleanup := newSessionMCPClient(t, false, false, true)
	defer cleanup()
	mgr := newTestManager(t)
	mgr.mcpResolver = &sessionMCPResolverFake{}
	stateRepo := newSessionMCPStateFake()
	stateRepo.state["session-1"] = mcpconfig.SessionMCPSelectionState{
		DesiredRevision: 1, AppliedRevision: 0, ApplyState: mcpconfig.SessionMCPApplyStatePendingIdle,
	}
	mgr.SetMCPSelectionStateRepository(stateRepo)
	execution := newSessionMCPExecution(client)
	execution.SetModelState(&CachedModelState{
		CurrentModelID: "mock-smart",
		Models:         []streams.SessionModelInfo{{ModelID: "mock-smart"}},
		ConfigOptions: []streams.ConfigOption{{
			ID: "effort", Category: "thought_level", CurrentValue: "max",
		}},
		ConfigOptionsSettled: true,
	})
	execution.SetModeState(&CachedModeState{CurrentModeID: "plan-mock"})
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}
	runtimeConfig := mgr.captureSessionRuntimeConfigForReset(context.Background(), execution, nil)
	if got := runtimeConfig.ConfigOptions["effort"]; got != "max" {
		t.Fatalf("captured runtime config options = %#v, want effort=max", runtimeConfig.ConfigOptions)
	}

	if got := <-actions; got != "agent.initialize" {
		t.Fatalf("first action = %q, want initialize", got)
	}
	if err := mgr.applyPendingSessionMCP(context.Background(), execution.SessionID); err != nil {
		t.Fatalf("applyPendingSessionMCP: %v", err)
	}
	got := make([]string, 0, 4)
	for {
		select {
		case action := <-actions:
			got = append(got, action)
		default:
			want := []string{
				"agent.session.load",
				"agent.session.set_model",
				"agent.session.set_mode",
				"agent.session.set_config_option",
			}
			if !slices.Equal(got, want) {
				t.Fatalf("actions = %v, want %v", got, want)
			}
			return
		}
	}
}

// @covers AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4
func TestApplyPendingSessionMCPUsesReattachedModelCatalog(t *testing.T) {
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.supportsSessionResume = true
	mock.resumeModelState = workflowModelState("acp-session-1", "default", 3)
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	_, err := client.Initialize(ctx, "kandev", "1")
	require.NoError(t, err)

	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
		ProfileID: "profile-1", AgentName: "auggie", Model: "opus",
	}}
	mgr.mcpResolver = &sessionMCPResolverFake{}
	stateRepo := newSessionMCPStateFake()
	stateRepo.state["session-1"] = mcpconfig.SessionMCPSelectionState{
		DesiredRevision: 1, ApplyState: mcpconfig.SessionMCPApplyStatePendingIdle,
	}
	mgr.SetMCPSelectionStateRepository(stateRepo)
	execution := newSessionMCPExecution(client)
	execution.setSessionInitialized(true)
	require.NoError(t, mgr.executionStore.Add(execution))

	eventBus := trackSessionWarnings(mgr)
	require.NoError(t, mgr.applyPendingSessionMCP(ctx, execution.SessionID))
	require.Equal(t, []string{"opus"}, mock.getSetModelIDs())
	requireNoModelSelectionWarning(t, eventBus)
}

func TestApplyPendingSessionMCPFailurePreservesAppliedRevision(t *testing.T) {
	client, actions, cleanup := newSessionMCPClient(t, true, true, false)
	defer cleanup()
	mgr := newTestManager(t)
	mgr.mcpResolver = &sessionMCPResolverFake{}
	stateRepo := newSessionMCPStateFake()
	stateRepo.state["session-1"] = mcpconfig.SessionMCPSelectionState{
		DesiredRevision: 2, AppliedRevision: 1, ApplyState: mcpconfig.SessionMCPApplyStatePendingIdle,
	}
	mgr.SetMCPSelectionStateRepository(stateRepo)
	if err := mgr.executionStore.Add(newSessionMCPExecution(client)); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	if err := mgr.applyPendingSessionMCP(context.Background(), "session-1"); err != nil {
		t.Fatalf("applyPendingSessionMCP: %v", err)
	}
	<-actions
	<-actions
	state, _ := stateRepo.GetMCPSelectionState(context.Background(), "session-1")
	if state.ApplyState != mcpconfig.SessionMCPApplyStateFailed || state.AppliedRevision != 1 || state.FailureCode != "session_resume_failed" {
		t.Fatalf("state = %#v", state)
	}
	if state.FailureSummary == "provider rejected update" {
		t.Fatal("raw provider error leaked into durable failure summary")
	}
}

type observedSessionMCPAction struct {
	action, sessionID string
}

type sessionMCPActionRecorder struct {
	mu      sync.Mutex
	actions []observedSessionMCPAction
}

func (r *sessionMCPActionRecorder) observe(msg ws.Message) {
	switch msg.Action {
	case "agent.session.reset":
		r.append(observedSessionMCPAction{action: msg.Action})
	case "agent.session.resume", "agent.session.load":
		var request struct {
			SessionID string `json:"session_id"`
		}
		if json.Unmarshal(msg.Payload, &request) != nil {
			return
		}
		r.append(observedSessionMCPAction{action: msg.Action, sessionID: request.SessionID})
	}
}

func (r *sessionMCPActionRecorder) append(action observedSessionMCPAction) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.actions = append(r.actions, action)
}

func (r *sessionMCPActionRecorder) snapshot() []observedSessionMCPAction {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]observedSessionMCPAction(nil), r.actions...)
}

func newBlockedSessionMCPResetFixture(t *testing.T, client *agentctl.Client) (*Manager, *blockingSessionMCPResolver, *sessionMCPStateFake, *AgentExecution) {
	t.Helper()
	mgr := newTestManager(t)
	resolver := &blockingSessionMCPResolver{entered: make(chan struct{}), release: make(chan struct{})}
	mgr.mcpResolver = resolver
	// Keep the reset runtime configuration empty so the test stays focused on
	// the MCP session identity and acceptance path.
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{ProfileID: "profile-1", AgentName: "auggie"}}
	stateRepo := newSessionMCPStateFake()
	stateRepo.state["session-1"] = mcpconfig.SessionMCPSelectionState{
		DesiredRevision: 2, AppliedRevision: 1, ApplyState: mcpconfig.SessionMCPApplyStatePendingIdle,
	}
	mgr.SetMCPSelectionStateRepository(stateRepo)
	execution := newSessionMCPExecution(client)
	execution.promptDoneCh = make(chan PromptCompletionSignal, 1)
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	return mgr, resolver, stateRepo, execution
}

func TestApplyPendingSessionMCPDoesNotPublishStaleIdentityAcrossReset(t *testing.T) {
	recorder := &sessionMCPActionRecorder{}
	client, _, cleanup := newSessionMCPClientWithHooks(t, true, true, true, nil, recorder.observe)
	defer cleanup()
	mgr, resolver, stateRepo, execution := newBlockedSessionMCPResetFixture(t, client)

	backgroundDone := make(chan error, 1)
	go func() { backgroundDone <- mgr.applyPendingSessionMCP(context.Background(), execution.SessionID) }()
	select {
	case <-resolver.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("background MCP reconfiguration did not reach resolution")
	}
	resetCtx, cancelReset := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelReset()
	resetDone := make(chan error, 1)
	go func() { resetDone <- mgr.ResetAgentContext(resetCtx, execution.ID) }()

	reset := awaitBlockedSessionMCPReset(t, execution, resetDone)
	close(resolver.release)
	backgroundErr := awaitSessionMCPOperation(t, backgroundDone, "background MCP reconfiguration")
	if !reset.finished {
		reset.err = awaitSessionMCPOperation(t, resetDone, "queued in-place reset")
	}
	if backgroundErr != nil {
		t.Fatalf("applyPendingSessionMCP: %v", backgroundErr)
	}
	if reset.err != nil {
		t.Fatalf("ResetAgentContext: %v", reset.err)
	}
	assertNoStaleSessionMCPAfterReset(
		t, recorder.snapshot(), execution, stateRepo, reset.replacementPublishedWhileBlocked,
	)
}

type blockedSessionMCPResetResult struct {
	err                              error
	finished                         bool
	replacementPublishedWhileBlocked bool
}

func awaitBlockedSessionMCPReset(
	t *testing.T,
	execution *AgentExecution,
	resetDone <-chan error,
) blockedSessionMCPResetResult {
	t.Helper()
	var result blockedSessionMCPResetResult
	deadline := time.NewTimer(time.Second)
	poll := time.NewTicker(5 * time.Millisecond)
	defer deadline.Stop()
	defer poll.Stop()
	for waiting := true; waiting; {
		select {
		case result.err = <-resetDone:
			result.finished = true
			waiting = false
		case <-poll.C:
			if execution.ACPSessionID() == "acp-session-2" {
				result.replacementPublishedWhileBlocked = true
				waiting = false
			}
		case <-deadline.C:
			waiting = false
		}
	}
	return result
}

func awaitSessionMCPOperation(t *testing.T, done <-chan error, label string) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not complete", label)
		return nil
	}
}

func assertNoStaleSessionMCPAfterReset(
	t *testing.T,
	actions []observedSessionMCPAction,
	execution *AgentExecution,
	stateRepo *sessionMCPStateFake,
	replacementPublishedWhileBlocked bool,
) {
	t.Helper()
	resetSeen := false
	staleUseSeen := false
	for _, action := range actions {
		if action.action == "agent.session.reset" {
			resetSeen = true
			continue
		}
		if action.action != "agent.session.resume" && action.action != "agent.session.load" {
			continue
		}
		if action.sessionID != "acp-session-1" {
			continue
		}
		staleUseSeen = true
		if resetSeen {
			t.Errorf("stale ACP session %q used by %s after reset", action.sessionID, action.action)
		}
	}
	if !staleUseSeen {
		t.Error("background MCP reconfiguration did not use the original session")
	}
	if !resetSeen {
		t.Error("test did not observe an in-place reset")
	}
	if replacementPublishedWhileBlocked {
		t.Error("in-place reset published a replacement while background MCP reconfiguration held the old identity")
	}
	if got := execution.ACPSessionID(); got != "acp-session-2" {
		t.Errorf("live ACP session = %q, want acp-session-2", got)
	}
	state, err := stateRepo.GetMCPSelectionState(context.Background(), execution.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if state.AcceptedSetup == nil || len(state.AcceptedSetup.Servers) != 1 ||
		state.AcceptedSetup.Servers[0].DefinitionID != "fresh" || state.AttachmentAttemptID != "attempt-reset" {
		t.Errorf("stale setup was accepted after reset: %#v", state)
	}
}

func newSessionMCPClient(t *testing.T, failResume, supportsResume, supportsLoad bool, beforeSession ...func()) (*agentctl.Client, <-chan string, func()) {
	var beforeRequest func(string)
	if len(beforeSession) > 0 {
		beforeRequest = func(action string) {
			if action == "agent.session.load" {
				beforeSession[0]()
			}
		}
	}
	return newSessionMCPClientWithHooks(t, failResume, supportsResume, supportsLoad, beforeRequest)
}

func newSessionMCPClientWithHooks(t *testing.T, failResume, supportsResume, supportsLoad bool, beforeRequest func(string), observe ...func(ws.Message)) (*agentctl.Client, <-chan string, func()) {
	t.Helper()
	actions := make(chan string, 8)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var msg ws.Message
			if json.Unmarshal(data, &msg) != nil {
				continue
			}
			actions <- msg.Action
			for _, observer := range observe {
				observer(msg)
			}
			if beforeRequest != nil {
				beforeRequest(msg.Action)
			}
			var response *ws.Message
			switch msg.Action {
			case "agent.initialize":
				response, _ = ws.NewResponse(msg.ID, msg.Action, map[string]any{
					"success": true, "agent_info": map[string]any{
						"name": "test", "version": "1",
						"supports_session_resume": supportsResume,
						"supports_session_load":   supportsLoad,
					},
				})
			case "agent.session.resume":
				if failResume {
					response, _ = ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "resume rejected", nil)
				} else {
					response, _ = ws.NewResponse(msg.ID, msg.Action, map[string]any{
						"success": true, "attachment_attempt_id": "attempt-resume",
					})
				}
			case "agent.session.load":
				response, _ = ws.NewResponse(msg.ID, msg.Action, map[string]any{
					"success": true, "attachment_attempt_id": "attempt-load",
				})
			case "agent.session.reset":
				response, _ = ws.NewResponse(msg.ID, msg.Action, map[string]any{
					"success": true, "session_id": "acp-session-2", "attachment_attempt_id": "attempt-reset",
				})
			case "agent.session.set_mode":
				var request struct {
					ModeID string `json:"mode_id"`
				}
				_ = json.Unmarshal(msg.Payload, &request)
				result := agentctl.ModeResult{
					Requested: request.ModeID,
					Effective: request.ModeID,
					Confirmed: request.ModeID != "",
				}
				response, _ = ws.NewResponse(msg.ID, msg.Action, result)
			case "agent.session.set_model", "agent.session.set_config_option":
				response, _ = ws.NewResponse(msg.ID, msg.Action, map[string]any{"success": true})
			}
			if response != nil {
				encoded, _ := json.Marshal(response)
				if conn.WriteMessage(websocket.TextMessage, encoded) != nil {
					return
				}
			}
		}
	}))
	parsed, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(parsed.Port())
	client := agentctl.NewClient(parsed.Hostname(), port, newTestLogger())
	if err := client.StreamUpdates(context.Background(), func(agentctl.AgentEvent) {}, nil, nil); err != nil {
		server.Close()
		t.Fatalf("StreamUpdates: %v", err)
	}
	if _, err := client.Initialize(context.Background(), "kandev", "1"); err != nil {
		client.Close()
		server.Close()
		t.Fatalf("Initialize: %v", err)
	}
	cleanup := func() {
		client.Close()
		server.Close()
	}
	return client, actions, cleanup
}

func TestSetWorkflowInvocationIDKeepsUnsupportedConversationUsable(t *testing.T) {
	for _, tc := range []struct {
		name              string
		agentName         string
		passthrough, load bool
	}{
		{name: "no reattachment capability"},
		{name: "load without native restore", agentName: "droid-acp", load: true},
		{name: "passthrough", passthrough: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr := newTestManager(t)
			agentName := tc.agentName
			if agentName == "" {
				agentName = "auggie"
			}
			mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
				ProfileID: "profile-1", AgentName: agentName,
			}}
			client, _, cleanup := newSessionMCPClient(t, false, false, tc.load)
			t.Cleanup(cleanup)
			execution := newSessionMCPExecution(client)
			execution.IsPassthrough = tc.passthrough
			execution.setSessionInitialized(true)
			execution.setWorkflowInvocationID("previous")
			execution.markWorkflowInvocationAttached("previous")
			require.NoError(t, mgr.executionStore.Add(execution))

			err := mgr.SetWorkflowInvocationID(t.Context(), execution.ID, "next")
			var unattached *WorkflowEndpointUnattachedError
			require.ErrorAs(t, err, &unattached)
			require.Equal(t, models.WorkflowEndpointReasonUnsupported, unattached.Reason)
			require.Equal(t, "previous", execution.workflowInvocationAttachedID())
			require.Empty(t, execution.workflowInvocationIDValue())
			require.Equal(t, "acp-session-1", execution.ACPSessionID())
		})
	}
}

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestWorkflowInvocationBindingModeForLoadOnlyAgent(t *testing.T) {
	for _, tc := range []struct {
		name, agentName string
		freshTransport  bool
	}{
		{name: "cached MCP endpoint needs a new process", agentName: "auggie", freshTransport: true},
		{name: "live load keeps the process", agentName: "opencode-acp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr := newTestManager(t)
			mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
				ProfileID: "profile-1", AgentName: tc.agentName,
			}}
			client, _, cleanup := newSessionMCPClient(t, false, false, true)
			t.Cleanup(cleanup)
			agentConfig, err := mgr.getAgentConfigForExecution(newSessionMCPExecution(client))
			require.NoError(t, err)

			freshTransport, liveLoad, err := workflowInvocationBindingMode(client, agentConfig)

			require.NoError(t, err)
			require.Equal(t, tc.freshTransport, freshTransport)
			require.Equal(t, !tc.freshTransport, liveLoad)
		})
	}
}

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestSetWorkflowInvocationIDRestoresLoadOnlyAgent(t *testing.T) {
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
		ProfileID: "profile-1", AgentName: "auggie",
	}}
	mgr.SetMCPSelectionStateRepository(newSessionMCPStateFake())
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.supportsSessionLoad = true
	mock.workflowEndpointConnected = true
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	_, err := client.Initialize(ctx, "kandev", "1")
	require.NoError(t, err)
	require.False(t, client.SupportsSessionResume())
	require.True(t, client.SupportsSessionLoad())

	execution := newSessionMCPExecution(client)
	execution.AgentCommand = "auggie"
	execution.AgentArgs = []string{"--model", "test"}
	execution.setSessionInitialized(true)
	require.NoError(t, mgr.executionStore.Add(execution))

	require.NoError(t, mgr.SetWorkflowInvocationID(ctx, execution.ID, "turn-load-only"))
	require.Equal(t, "acp-session-1", execution.ACPSessionID())
	require.Equal(t, "turn-load-only", execution.workflowInvocationAttachedID())
	require.Equal(t, []string{"agent-stop", "configure", "start"}, mock.getHTTPActions())
	loads := mock.getSessionLoadRequests()
	require.Len(t, loads, 1)
	require.Equal(t, "acp-session-1", loads[0].SessionID)
	require.Equal(t, "turn-load-only", loads[0].WorkflowInvocationID)
	require.True(t, loads[0].RequireWorkflowEndpointConnected)
	wsActions := mock.getWSActions()
	probeIndex := slices.Index(wsActions, "agent.replacement.probe")
	loadIndex := slices.Index(wsActions, "agent.session.load")
	require.NotEqual(t, -1, probeIndex, "load-only replacement must check earlier-turn work")
	require.NotEqual(t, -1, loadIndex)
	require.Less(t, probeIndex, loadIndex)
	require.Zero(t, countWSSessionNew(wsActions))
}

func TestSetWorkflowInvocationIDKeepsBackgroundWork(t *testing.T) {
	for _, tc := range []struct {
		name       string
		liveLoad   bool
		result     string
		probeError string
		wantReason string
	}{
		{name: "live", result: "live", wantReason: models.WorkflowEndpointReasonBackgroundWork},
		{name: "live child on in-place load", liveLoad: true, result: "live", wantReason: models.WorkflowEndpointReasonBackgroundWork},
		{name: "unknown", result: "unknown", wantReason: models.WorkflowEndpointReasonUnverified},
		{name: "probe error", probeError: "probe failed", wantReason: models.WorkflowEndpointReasonUnverified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr, execution, mock, client := newLoadOnlyWorkflowBindingFixture(t, true, false)
			defer client.Close()
			if tc.liveLoad {
				mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
					ProfileID: "profile-1", AgentName: "opencode-acp",
				}}
			}
			mock.replacementProbeResult = tc.result
			mock.replacementProbeError = tc.probeError
			execution.setWorkflowInvocationID("previous")
			execution.markWorkflowInvocationAttached("previous")

			err := mgr.SetWorkflowInvocationID(t.Context(), execution.ID, "next")
			var unattached *WorkflowEndpointUnattachedError
			require.ErrorAs(t, err, &unattached)
			require.Equal(t, tc.wantReason, unattached.Reason)
			require.Empty(t, mock.getHTTPActions(), "probe refusal must happen before stopping or configuring the process")
			require.Equal(t, []string{"agent.initialize", "agent.replacement.probe"}, mock.getWSActions())
			require.Equal(t, "previous", execution.workflowInvocationAttachedID())
			require.Empty(t, execution.workflowInvocationIDValue())
			require.Equal(t, "acp-session-1", execution.ACPSessionID())
		})
	}
}

func TestSetWorkflowInvocationIDKeepsProviderRestoredSettings(t *testing.T) {
	mgr, execution, mock, client := newLoadOnlyWorkflowBindingFixture(t, true, false)
	defer client.Close()
	execution.SessionSettingsProjectionPolicy = SessionSettingsPolicyProviderRestored
	execution.markWorkflowInvocationAttached("previous")
	err := mgr.SetWorkflowInvocationID(t.Context(), execution.ID, "next")
	var unattached *WorkflowEndpointUnattachedError
	require.ErrorAs(t, err, &unattached)
	require.Equal(t, models.WorkflowEndpointReasonUnsupported, unattached.Reason)
	require.Empty(t, mock.getHTTPActions())
	require.Equal(t, []string{"agent.initialize"}, mock.getWSActions())
	require.Equal(t, "previous", execution.workflowInvocationAttachedID())
	require.Empty(t, execution.workflowInvocationIDValue())
}

func TestSetWorkflowInvocationIDFailedRestore(t *testing.T) {
	mgr, execution, mock, client := newLoadOnlyWorkflowBindingFixture(t, false, true)
	defer client.Close()
	execution.setWorkflowInvocationID("previous")
	execution.markWorkflowInvocationAttached("previous")

	err := mgr.SetWorkflowInvocationID(t.Context(), execution.ID, "turn-load-fails")
	require.Error(t, err)
	require.ErrorContains(t, err, "session restore blocked")
	require.Equal(t, "previous", execution.workflowInvocationAttachedID())
	require.Equal(t, "previous", execution.workflowInvocationIDValue())
	require.Equal(t, "acp-session-1", execution.ACPSessionID())
	require.Equal(t, []string{"agent-stop", "configure", "start"}, mock.getHTTPActions())
	require.Len(t, mock.getSessionLoadRequests(), 1)
	require.Zero(t, countWSSessionNew(mock.getWSActions()))
}

func newLoadOnlyWorkflowBindingFixture(t *testing.T, endpointConnected, failLoad bool) (*Manager, *AgentExecution, *restartMockAgentctlServer, *agentctl.Client) {
	t.Helper()
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
		ProfileID: "profile-1", AgentName: "auggie",
	}}
	mgr.SetMCPSelectionStateRepository(newSessionMCPStateFake())
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.supportsSessionLoad = true
	mock.workflowEndpointConnected = endpointConnected
	if failLoad {
		mock.sessionLoadError = "native session unavailable"
	}
	client := createTestClient(t, mock.server.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	_, err := client.Initialize(ctx, "kandev", "1")
	require.NoError(t, err)
	require.False(t, client.SupportsSessionResume())
	require.True(t, client.SupportsSessionLoad())
	execution := newSessionMCPExecution(client)
	execution.AgentCommand = "auggie"
	execution.AgentArgs = []string{"--model", "test"}
	execution.setSessionInitialized(true)
	require.NoError(t, mgr.executionStore.Add(execution))
	return mgr, execution, mock, client
}

func TestSetWorkflowInvocationIDResumesCodexOnFreshTransport(t *testing.T) {
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
		ProfileID: "profile-1", AgentName: "codex-acp",
	}}
	stateRepo := newSessionMCPStateFake()
	mgr.SetMCPSelectionStateRepository(stateRepo)
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.supportsSessionResume = true
	mock.supportsSessionLoad = true
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	_, err := client.Initialize(ctx, "kandev", "1")
	require.NoError(t, err)
	require.True(t, client.SupportsSessionResume())

	execution := newSessionMCPExecution(client)
	execution.AgentCommand = "codex-acp"
	execution.AgentArgs = []string{"acp"}
	execution.Status = v1.AgentStatusReady
	execution.setSessionInitialized(true)
	require.NoError(t, mgr.executionStore.Add(execution))

	require.NoError(t, mgr.SetWorkflowInvocationID(ctx, execution.ID, "turn-resumed"))
	require.Equal(t, "acp-session-1", execution.ACPSessionID(), "fresh transport resume must preserve the native conversation ID")
	require.Equal(t, "turn-resumed", execution.workflowInvocationIDValue())
	require.Equal(t, "turn-resumed", execution.workflowInvocationAttachedID())
	require.Equal(t, v1.AgentStatusReady, execution.Status)

	require.Equal(t, []string{"agent-stop", "configure", "start"}, mock.getHTTPActions())
	loads := mock.getSessionLoadRequests()
	require.Len(t, loads, 1)
	require.Equal(t, "acp-session-1", loads[0].SessionID)
	require.Equal(t, "turn-resumed", loads[0].WorkflowInvocationID)

	timeline := mock.getTimeline()
	stopIndex := slices.Index(timeline, "http:agent-stop")
	startIndex := slices.Index(timeline, "http:start")
	loadIndex := slices.Index(timeline, "ws:agent.session.load")
	resumeInitializeIndex := -1
	for i := startIndex + 1; i < len(timeline); i++ {
		if timeline[i] == "ws:agent.initialize" {
			resumeInitializeIndex = i
			break
		}
	}
	require.NotEqual(t, -1, stopIndex, "timeline=%v", timeline)
	require.NotEqual(t, -1, startIndex, "timeline=%v", timeline)
	require.NotEqual(t, -1, loadIndex, "timeline=%v", timeline)
	require.Less(t, stopIndex, startIndex, "timeline=%v", timeline)
	require.NotEqual(t, -1, resumeInitializeIndex, "fresh transport did not initialize after start: %v", timeline)
	require.Less(t, startIndex, resumeInitializeIndex, "timeline=%v", timeline)
	require.Less(t, resumeInitializeIndex, loadIndex, "timeline=%v", timeline)
	require.Zero(t, countWSSessionNew(mock.getWSActions()), "fresh transport must resume rather than create a new conversation")
}

func countWSSessionNew(actions []string) int {
	count := 0
	for _, action := range actions {
		if action == "agent.session.new" {
			count++
		}
	}
	return count
}
