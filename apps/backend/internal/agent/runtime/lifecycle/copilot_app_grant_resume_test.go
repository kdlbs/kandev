package lifecycle

import (
	"context"
	"sync"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
)

type resumableCopilotGrantFixture struct {
	mu               sync.Mutex
	token            CopilotAppGrantToken
	rejectedRevision int64
	resolves         int
}

func (f *resumableCopilotGrantFixture) ResolveCopilotAppGrant(
	context.Context,
	CopilotAppGrantRequest,
) (CopilotAppGrantToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resolves++
	return f.token, nil
}

func (f *resumableCopilotGrantFixture) RejectCopilotAppGrant(
	_ context.Context,
	req CopilotAppGrantRequest,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rejectedRevision = req.RejectedRevision
	return nil
}

func (f *resumableCopilotGrantFixture) setToken(token CopilotAppGrantToken) {
	f.mu.Lock()
	f.token = token
	f.mu.Unlock()
}

func (f *resumableCopilotGrantFixture) state() (int64, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.rejectedRevision, f.resolves
}

func TestCopilotAppAuthExpiryResumesNativeConversation(t *testing.T) {
	const storedNativeSessionID = "copilot-native-session-7f31"
	mgr := newTestManager(t)
	grant := &resumableCopilotGrantFixture{
		token: CopilotAppGrantToken{AccessToken: "ghu_expired", Revision: 1},
	}
	mgr.copilotAppGrants = grant
	execution := &AgentExecution{
		ID: "execution-copilot-resume", TaskID: "task-1", SessionID: "session-1",
		WorkspaceID: "ws-1", AgentID: agents.CopilotACPAgentID,
		AgentCommand: "copilot", AgentArgs: []string{"copilot", "acp"},
		AgentProfileID: "profile-copilot", LaunchActorUserID: "user-1",
		CopilotAppGrantID: "cpg_selector", WorkspacePath: t.TempDir(),
	}
	execution.setCopilotGrantRevision(1)
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	if !mgr.HasCopilotAppGrant(execution.ID) {
		t.Fatal("managed grant binding was not recorded")
	}

	// The provider rejects the frozen access token. Recovery records the exact
	// rejected revision so the next launch or Resume must rotate the grant.
	if err := mgr.RejectCopilotAppGrant(context.Background(), execution.ID); err != nil {
		t.Fatal(err)
	}
	if rejected, _ := grant.state(); rejected != 1 {
		t.Fatalf("rejected revision = %d, want 1", rejected)
	}

	grant.setToken(CopilotAppGrantToken{AccessToken: "ghu_refreshed", Revision: 2})
	token, revision, err := mgr.resolveCopilotAppGrantToken(context.Background(), execution)
	if err != nil || token != "ghu_refreshed" || revision != 2 {
		t.Fatalf("resumed grant = %q revision %d, %v", token, revision, err)
	}

	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	var loadedIDs []string
	var mu sync.Mutex
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action != "agent.session.load" {
			return mock.defaultHandler(msg)
		}
		var req struct {
			SessionID string `json:"session_id"`
		}
		if err := msg.ParsePayload(&req); err != nil {
			t.Errorf("parse session/load payload: %v", err)
			return wsErrorReply(t, msg, ws.ErrorCodeBadRequest, "unparseable session/load payload")
		}
		mu.Lock()
		loadedIDs = append(loadedIDs, req.SessionID)
		mu.Unlock()
		return mock.defaultHandler(msg)
	}
	sessionManager := NewSessionManager(newSessionTestLogger(), newTestStopCh(t))
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	if err := client.StreamUpdates(context.Background(), func(agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("connect agent stream: %v", err)
	}
	waitForWSConnected(t, mock)

	result, err := sessionManager.InitializeSession(
		context.Background(), nil, client, agents.NewCopilotACP(),
		storedNativeSessionID, "/workspace", nil,
	)
	if err != nil {
		t.Fatalf("resume Copilot session: %v", err)
	}
	if result.SessionID != storedNativeSessionID {
		t.Fatalf("resumed session ID = %q, want %q", result.SessionID, storedNativeSessionID)
	}
	mu.Lock()
	loaded := append([]string(nil), loadedIDs...)
	mu.Unlock()
	if len(loaded) != 1 || loaded[0] != storedNativeSessionID {
		t.Fatalf("session/load IDs = %v, want [%s]", loaded, storedNativeSessionID)
	}
	if resolves := func() int { _, count := grant.state(); return count }(); resolves != 1 {
		t.Fatalf("grant resolutions = %d, want one refreshed resolution", resolves)
	}
}
