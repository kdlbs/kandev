package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	acpsdk "github.com/coder/acp-go-sdk"
	acpclient "github.com/kandev/kandev/internal/agentctl/server/acp"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type sessionRequestCaptureAgent struct {
	newRequest    acpsdk.NewSessionRequest
	loadRequest   acpsdk.LoadSessionRequest
	newResponse   *acpsdk.NewSessionResponse
	loadResponse  *acpsdk.LoadSessionResponse
	newErr        error
	resumeRequest acpsdk.ResumeSessionRequest
	newStarted    chan struct{}
	releaseNew    chan struct{}
	newCalls      chan struct{}
	closeStarted  chan struct{}
	releaseClose  chan struct{}
	closeCalls    chan struct{}
	loadStarted   chan struct{}
	resumeStarted chan struct{}

	conn               *acpsdk.AgentSideConnection
	rawWriter          io.Writer
	notifyBeforeLoad   func() error
	notifyBeforeResume func() error
	rawMu              sync.Mutex

	mu                      sync.Mutex
	closeStartedOnce        sync.Once
	sessionCounter          int
	failNewSessionOnAttempt int
	loadErr                 error
	resumeErr               error
	closeRequests           []acpsdk.CloseSessionRequest
	closeErr                error
}

// recordedCloseRequests returns a snapshot of every session/close request the
// fake received, in call order.
func (a *sessionRequestCaptureAgent) recordedCloseRequests() []acpsdk.CloseSessionRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]acpsdk.CloseSessionRequest, len(a.closeRequests))
	copy(out, a.closeRequests)
	return out
}

var (
	_ acpsdk.Agent       = (*sessionRequestCaptureAgent)(nil)
	_ acpsdk.AgentLoader = (*sessionRequestCaptureAgent)(nil)
)

func (*sessionRequestCaptureAgent) Authenticate(context.Context, acpsdk.AuthenticateRequest) (acpsdk.AuthenticateResponse, error) {
	return acpsdk.AuthenticateResponse{}, nil
}

func (*sessionRequestCaptureAgent) Initialize(_ context.Context, req acpsdk.InitializeRequest) (acpsdk.InitializeResponse, error) {
	return acpsdk.InitializeResponse{ProtocolVersion: req.ProtocolVersion}, nil
}

func (*sessionRequestCaptureAgent) Logout(context.Context, acpsdk.LogoutRequest) (acpsdk.LogoutResponse, error) {
	return acpsdk.LogoutResponse{}, nil
}

func (*sessionRequestCaptureAgent) Cancel(context.Context, acpsdk.CancelNotification) error {
	return nil
}

func (a *sessionRequestCaptureAgent) CloseSession(_ context.Context, req acpsdk.CloseSessionRequest) (acpsdk.CloseSessionResponse, error) {
	if a.closeStarted != nil {
		a.closeStartedOnce.Do(func() { close(a.closeStarted) })
	}
	if a.closeCalls != nil {
		a.closeCalls <- struct{}{}
	}
	if a.releaseClose != nil {
		<-a.releaseClose
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closeRequests = append(a.closeRequests, req)
	return acpsdk.CloseSessionResponse{}, a.closeErr
}

func (*sessionRequestCaptureAgent) DeleteSession(context.Context, acpsdk.DeleteSessionRequest) (acpsdk.DeleteSessionResponse, error) {
	return acpsdk.DeleteSessionResponse{}, nil
}

func (*sessionRequestCaptureAgent) ListSessions(context.Context, acpsdk.ListSessionsRequest) (acpsdk.ListSessionsResponse, error) {
	return acpsdk.ListSessionsResponse{}, nil
}

func (a *sessionRequestCaptureAgent) NewSession(_ context.Context, request acpsdk.NewSessionRequest) (acpsdk.NewSessionResponse, error) {
	a.newRequest = request
	if a.newCalls != nil {
		a.newCalls <- struct{}{}
	}
	if a.newStarted != nil {
		close(a.newStarted)
		<-a.releaseNew
	}
	if a.newErr != nil {
		return acpsdk.NewSessionResponse{}, a.newErr
	}
	a.mu.Lock()
	attempt := a.sessionCounter + 1
	if a.failNewSessionOnAttempt == attempt {
		a.mu.Unlock()
		return acpsdk.NewSessionResponse{}, errors.New("session/new failed")
	}
	a.sessionCounter = attempt
	sessionID := fmt.Sprintf("session-%d", attempt)
	a.mu.Unlock()
	if a.newResponse != nil {
		response := *a.newResponse
		if response.SessionId == "" {
			response.SessionId = acpsdk.SessionId(sessionID)
		}
		return response, nil
	}
	return acpsdk.NewSessionResponse{SessionId: acpsdk.SessionId(sessionID)}, nil
}

func TestNewSessionAuthenticationFailureDoesNotMarkMCPServersFailed(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{Http: true})
	capture.newErr = acpsdk.NewAuthRequired(nil)
	adapter.mu.Lock()
	adapter.availableAuthMethods = []streams.AuthMethodInfo{{ID: "cursor_login", Name: "Cursor login"}}
	adapter.mu.Unlock()

	ctx := streams.WithMCPAttachmentContext(context.Background(), streams.MCPAttachmentAttempt{AttemptID: "auth-attempt"})
	_, err := adapter.NewSession(ctx, []types.McpServer{{
		Name: "external", Type: "http", URL: "https://mcp.example.test",
	}})
	if err == nil {
		t.Fatal("NewSession succeeded, want authentication error")
	}

	events := drainEvents(adapter)
	var sawAuthRequired bool
	for _, event := range events {
		if event.Type == streams.EventTypeAuthRequired {
			sawAuthRequired = true
		}
		if event.Type == streams.EventTypeMCPAttachment {
			t.Fatalf("authentication rejection published MCP attachment evidence: %+v", event.MCPAttachment)
		}
	}
	if !sawAuthRequired {
		t.Fatal("session/new authentication rejection did not preserve its supplementary auth event")
	}
}

func TestLoadSessionAuthenticationFailureDoesNotMarkMCPServersFailed(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{Http: true})
	capture.loadErr = acpsdk.NewAuthRequired(nil)
	adapter.mu.Lock()
	adapter.sessionID = "native-session"
	adapter.availableAuthMethods = []streams.AuthMethodInfo{{ID: "cursor_login", Name: "Cursor login"}}
	adapter.mu.Unlock()

	ctx := streams.WithMCPAttachmentContext(context.Background(), streams.MCPAttachmentAttempt{AttemptID: "auth-attempt"})
	err := adapter.LoadSession(ctx, "native-session", []types.McpServer{{
		Name: "external", Type: "http", URL: "https://mcp.example.test",
	}})
	if err == nil {
		t.Fatal("LoadSession succeeded, want authentication error")
	}

	for _, event := range drainEvents(adapter) {
		if event.Type == streams.EventTypeMCPAttachment {
			t.Fatalf("authentication rejection published MCP attachment evidence: %+v", event.MCPAttachment)
		}
	}
}

func TestResumeSessionAuthenticationFailureDoesNotMarkMCPServersFailed(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{Http: true})
	capture.resumeErr = acpsdk.NewAuthRequired(nil)
	adapter.mu.Lock()
	adapter.sessionID = "native-session"
	adapter.capabilities.SessionCapabilities.Resume = &acpsdk.SessionResumeCapabilities{}
	adapter.availableAuthMethods = []streams.AuthMethodInfo{{ID: "cursor_login", Name: "Cursor login"}}
	adapter.mu.Unlock()

	ctx := streams.WithMCPAttachmentContext(context.Background(), streams.MCPAttachmentAttempt{AttemptID: "auth-attempt"})
	err := adapter.ResumeSession(ctx, "native-session", []types.McpServer{{
		Name: "external", Type: "http", URL: "https://mcp.example.test",
	}})
	if err == nil {
		t.Fatal("ResumeSession succeeded, want authentication error")
	}

	for _, event := range drainEvents(adapter) {
		if event.Type == streams.EventTypeMCPAttachment {
			t.Fatalf("authentication rejection published MCP attachment evidence: %+v", event.MCPAttachment)
		}
	}
}

func TestMCPAttachmentEventsCommitInAdapterQueueOrder(t *testing.T) {
	adapter, _ := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	var committed []AgentEvent
	persist := func(event AgentEvent) (AgentEvent, error) {
		event.DeliverySequence = uint64(len(committed) + 1)
		committed = append(committed, event)
		return event, nil
	}
	adapter.SetMCPAttachmentEventPersister(persist)

	attempt := streams.MCPAttachmentAttempt{AttemptID: "ordered-attempt"}
	configured := streams.MCPAttachmentEvidence{
		AttemptID:  attempt.AttemptID,
		ServerName: "kandev",
		Kind:       streams.MCPAttachmentEvidenceConfigured,
	}
	ctx := streams.WithMCPAttachmentContextAndEvidence(context.Background(), attempt, []streams.MCPAttachmentEvidence{configured})
	adapter.emitMCPAttachmentStart(ctx)
	adapter.emitMCPAttachmentEvidence(ctx, types.McpServer{Name: "kandev", Type: "sse"}, streams.MCPAttachmentEvidenceSessionAccepted, "", "")

	observed := AgentEvent{
		Type: streams.EventTypeMCPAttachment,
		MCPAttachment: &streams.MCPAttachmentEvidence{
			AttemptID:  attempt.AttemptID,
			ServerName: "kandev",
			Kind:       streams.MCPAttachmentEvidenceToolsListObserved,
		},
	}
	queued, err := adapter.TryPublishMCPAttachmentEvent(observed, persist)
	if err != nil || !queued {
		t.Fatalf("publish tool observation = queued %t, err %v", queued, err)
	}

	if len(committed) != 4 {
		t.Fatalf("committed events = %d, want attempt, configuration, accepted, and tool observation", len(committed))
	}
	if committed[0].MCPAttachmentAttempt == nil || committed[0].MCPAttachmentAttempt.AttemptID != attempt.AttemptID {
		t.Fatalf("first committed event = %+v, want attempt preamble", committed[0])
	}
	wantKinds := []streams.MCPAttachmentEvidenceKind{
		streams.MCPAttachmentEvidenceConfigured,
		streams.MCPAttachmentEvidenceSessionAccepted,
		streams.MCPAttachmentEvidenceToolsListObserved,
	}
	for index, kind := range wantKinds {
		event := committed[index+1]
		if event.MCPAttachment == nil || event.MCPAttachment.Kind != kind {
			t.Fatalf("committed event %d = %+v, want evidence kind %q", index+1, event, kind)
		}
		if event.DeliverySequence != uint64(index+2) {
			t.Fatalf("committed event %d sequence = %d, want %d", index+1, event.DeliverySequence, index+2)
		}
	}
}

func (*sessionRequestCaptureAgent) Prompt(context.Context, acpsdk.PromptRequest) (acpsdk.PromptResponse, error) {
	return acpsdk.PromptResponse{StopReason: acpsdk.StopReasonEndTurn}, nil
}

func (a *sessionRequestCaptureAgent) ResumeSession(_ context.Context, request acpsdk.ResumeSessionRequest) (acpsdk.ResumeSessionResponse, error) {
	a.resumeRequest = request
	if a.resumeStarted != nil {
		close(a.resumeStarted)
	}
	if a.notifyBeforeResume != nil {
		if err := a.notifyBeforeResume(); err != nil {
			return acpsdk.ResumeSessionResponse{}, err
		}
	}
	return acpsdk.ResumeSessionResponse{}, a.resumeErr
}

func (*sessionRequestCaptureAgent) SetSessionConfigOption(context.Context, acpsdk.SetSessionConfigOptionRequest) (acpsdk.SetSessionConfigOptionResponse, error) {
	return acpsdk.SetSessionConfigOptionResponse{}, nil
}

func (*sessionRequestCaptureAgent) SetSessionMode(context.Context, acpsdk.SetSessionModeRequest) (acpsdk.SetSessionModeResponse, error) {
	return acpsdk.SetSessionModeResponse{}, nil
}

func (a *sessionRequestCaptureAgent) LoadSession(_ context.Context, request acpsdk.LoadSessionRequest) (acpsdk.LoadSessionResponse, error) {
	a.loadRequest = request
	if a.loadStarted != nil {
		close(a.loadStarted)
	}
	if a.notifyBeforeLoad != nil {
		if err := a.notifyBeforeLoad(); err != nil {
			return acpsdk.LoadSessionResponse{}, err
		}
	}
	if a.loadErr != nil {
		return acpsdk.LoadSessionResponse{}, a.loadErr
	}
	if a.loadResponse != nil {
		return *a.loadResponse, nil
	}
	return acpsdk.LoadSessionResponse{}, nil
}

func TestMCPSessionNewAndLoadUseHTTPWithSSEFallback(t *testing.T) {
	tests := []struct {
		name         string
		capabilities acpsdk.McpCapabilities
		wantType     string
	}{
		{name: "HTTP preferred", capabilities: acpsdk.McpCapabilities{Http: true, Sse: true}, wantType: "http"},
		{name: "SSE fallback", capabilities: acpsdk.McpCapabilities{Sse: true}, wantType: "sse"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adapter, capture := newSessionRequestCaptureAdapter(t, tt.capabilities)
			servers := []types.McpServer{
				{Name: "kandev", Type: "http", URL: "http://localhost:10005/mcp"},
				{Name: "kandev", Type: "sse", URL: "http://localhost:10005/sse"},
			}

			if _, err := adapter.NewSession(context.Background(), servers); err != nil {
				t.Fatalf("NewSession: %v", err)
			}
			assertCapturedKandevTransport(t, capture.newRequest.McpServers, tt.wantType)

			if err := adapter.LoadSession(context.Background(), "session-1", servers); err != nil {
				t.Fatalf("LoadSession: %v", err)
			}
			assertCapturedKandevTransport(t, capture.loadRequest.McpServers, tt.wantType)
		})
	}
}

func TestMCPSessionResumeUsesAdvertisedCapabilityAndMCPList(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{Http: true})
	adapter.capabilities.SessionCapabilities.Resume = &acpsdk.SessionResumeCapabilities{}
	servers := []types.McpServer{{Name: "tools", Type: "http", URL: "https://mcp.example.test"}}

	if err := adapter.ResumeSession(context.Background(), "acp-session", servers); err != nil {
		t.Fatalf("ResumeSession: %v", err)
	}
	if string(capture.resumeRequest.SessionId) != "acp-session" {
		t.Fatalf("session ID = %q, want acp-session", capture.resumeRequest.SessionId)
	}
	if capture.resumeRequest.Cwd != "/tmp/test" {
		t.Fatalf("cwd = %q, want /tmp/test", capture.resumeRequest.Cwd)
	}
	if len(capture.resumeRequest.McpServers) != 1 || capture.resumeRequest.McpServers[0].Http == nil {
		t.Fatalf("resume MCP servers = %+v", capture.resumeRequest.McpServers)
	}
}

func TestProjectWorkspaceDirectoriesReachACPSessionTransitions(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	adapter.capabilities.SessionCapabilities.AdditionalDirectories = &acpsdk.SessionAdditionalDirectoriesCapabilities{}
	directories := []string{"/projects/123/context", "/repos/api", "/repos/web"}

	if _, err := adapter.NewSessionWithAdditionalDirectories(context.Background(), nil, directories); err != nil {
		t.Fatalf("NewSessionWithAdditionalDirectories: %v", err)
	}
	if !reflect.DeepEqual(capture.newRequest.AdditionalDirectories, directories) {
		t.Fatalf("session/new additionalDirectories = %v, want %v", capture.newRequest.AdditionalDirectories, directories)
	}

	if err := adapter.LoadSessionWithAdditionalDirectories(context.Background(), "session-1", nil, directories); err != nil {
		t.Fatalf("LoadSessionWithAdditionalDirectories: %v", err)
	}
	if !reflect.DeepEqual(capture.loadRequest.AdditionalDirectories, directories) {
		t.Fatalf("session/load additionalDirectories = %v, want %v", capture.loadRequest.AdditionalDirectories, directories)
	}

	adapter.capabilities.SessionCapabilities.Resume = &acpsdk.SessionResumeCapabilities{}
	if err := adapter.LoadSessionWithAdditionalDirectories(context.Background(), "session-2", nil, directories); err != nil {
		t.Fatalf("LoadSessionWithAdditionalDirectories using session/resume: %v", err)
	}
	if !reflect.DeepEqual(capture.resumeRequest.AdditionalDirectories, directories) {
		t.Fatalf("session/resume additionalDirectories = %v, want %v", capture.resumeRequest.AdditionalDirectories, directories)
	}
}

func TestProjectWorkspaceDirectoriesRequireAdvertisedCapability(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	directories := []string{"/projects/123/context"}
	if _, err := adapter.NewSessionWithAdditionalDirectories(context.Background(), nil, directories); err == nil || !strings.Contains(err.Error(), "does not advertise additionalDirectories") {
		t.Fatalf("NewSessionWithAdditionalDirectories error = %v, want missing capability error", err)
	}
	capture.mu.Lock()
	calls := capture.sessionCounter
	capture.mu.Unlock()
	if calls != 0 {
		t.Fatalf("session/new reached agent without advertised capability (%d sessions)", calls)
	}
}

func TestResetSessionInvalidatesPromptOwnership(t *testing.T) {
	adapter, _ := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})

	_, owner := newPromptTurnState(context.Background(), 1, false)
	if err := adapter.acquirePromptTurn(context.Background(), owner, true); err != nil {
		t.Fatalf("acquire original prompt: %v", err)
	}
	adapter.toolCallParents["child-1"] = "parent-1"
	adapter.handoffProtectedToolCalls["parent-1"] = struct{}{}

	type acquireResult struct {
		turn *promptTurnState
		err  error
	}
	waiterDone := make(chan acquireResult, 1)
	go func() {
		_, waiter := newPromptTurnState(context.Background(), 0, false)
		err := adapter.acquirePromptTurn(context.Background(), waiter, false)
		waiterDone <- acquireResult{turn: waiter, err: err}
	}()

	if _, err := adapter.ResetSession(context.Background(), nil); err != nil {
		t.Fatalf("ResetSession: %v", err)
	}

	var successor *promptTurnState
	select {
	case result := <-waiterDone:
		if result.err != nil {
			t.Fatalf("queued prompt did not acquire after reset: %v", result.err)
		}
		successor = result.turn
	case <-time.After(time.Second):
		t.Fatal("reset leaked the queued prompt ownership waiter")
	}
	defer adapter.finishPromptTurn(successor)

	if adapter.claimPromptTurnCompletion(owner) {
		t.Fatal("stale pre-reset prompt retained response ownership")
	}
	adapter.finishPromptTurn(owner)
	if len(adapter.toolCallParents) != 0 || len(adapter.handoffProtectedToolCalls) != 0 {
		t.Fatal("reset retained stale prompt handoff tool ownership")
	}
}

func TestResetSessionCannotInvalidateInheritedPromptOwnership(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	capture.newStarted = make(chan struct{})
	capture.releaseNew = make(chan struct{})

	_, owner := newPromptTurnState(context.Background(), 1, true)
	if err := adapter.acquirePromptTurn(context.Background(), owner, true); err != nil {
		t.Fatalf("acquire original prompt: %v", err)
	}
	if !adapter.markPromptHandoff("session-1", 1) {
		t.Fatal("original prompt did not accept handoff")
	}

	resetDone := make(chan error, 1)
	go func() {
		_, err := adapter.ResetSession(context.Background(), nil)
		resetDone <- err
	}()
	select {
	case <-capture.newStarted:
	case <-time.After(time.Second):
		t.Fatal("reset did not reach provider session creation")
	}

	_, successor := newPromptTurnState(context.Background(), 2, true)
	if err := adapter.acquirePromptTurn(context.Background(), successor, true); err != nil {
		t.Fatalf("successor did not inherit prompt ownership: %v", err)
	}
	close(capture.releaseNew)
	select {
	case err := <-resetDone:
		if err != nil {
			t.Fatalf("ResetSession: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("reset did not complete")
	}

	if !adapter.claimPromptTurnCompletion(successor) {
		t.Fatal("reset invalidated the inherited successor prompt")
	}
	if adapter.claimPromptTurnCompletion(owner) {
		t.Fatal("transferred predecessor reclaimed completion ownership")
	}
	adapter.finishPromptTurn(owner)
	adapter.finishPromptTurn(successor)
}

func TestResetSessionClosesSupersededSessionWhenAdvertised(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	adapter.capabilities.SessionCapabilities.Close = &acpsdk.SessionCloseCapabilities{}

	firstID, err := adapter.NewSession(context.Background(), nil)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}

	capture.closeStarted = make(chan struct{})
	secondID, err := adapter.ResetSession(context.Background(), nil)
	if err != nil {
		t.Fatalf("ResetSession: %v", err)
	}
	select {
	case <-capture.closeStarted:
	case <-time.After(time.Second):
		t.Fatal("reset cleanup did not reach session/close")
	}
	if secondID == firstID {
		t.Fatalf("ResetSession returned the same session id %q twice", secondID)
	}

	closes := waitForCloseRequests(t, capture, 1)
	if len(closes) != 1 {
		t.Fatalf("CloseSession called %d times, want 1", len(closes))
	}
	if string(closes[0].SessionId) != firstID {
		t.Fatalf("closed session id = %q, want the superseded id %q", closes[0].SessionId, firstID)
	}
}

// TestResetSessionSkipsCloseWhenSessionChangedConcurrently pins the guard
// against the interleaving where agentctl's per-request WS dispatch (each
// request runs in its own unserialized goroutine) lets a concurrent
// LoadSession make the superseded session live again before the reset's
// close check runs. It replays that exact sequence of adapter-visible state
// transitions deterministically instead of racing goroutines against an
// unobservable two-statement gap in ResetSession, then invokes
// closeSupersededSession with the stale (previous, newID) pair a real reset
// would have captured.
func TestResetSessionSkipsCloseWhenSessionChangedConcurrently(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	adapter.capabilities.SessionCapabilities.Close = &acpsdk.SessionCloseCapabilities{}

	firstID, err := adapter.NewSession(context.Background(), nil)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}

	// Reset's session/new succeeds, producing the new session that should
	// become current.
	secondID, err := adapter.NewSession(context.Background(), nil)
	if err != nil {
		t.Fatalf("NewSession (reset): %v", err)
	}

	// A concurrent request on another goroutine loads the superseded session
	// back in, making it current again before the reset's close check runs.
	if err := adapter.LoadSession(context.Background(), firstID, nil); err != nil {
		t.Fatalf("LoadSession (concurrent): %v", err)
	}

	// The reset now runs its close check against the (previous, newID) pair
	// it captured before either of the above happened.
	adapter.closeSupersededSession(context.Background(), adapter.acpConn, firstID, secondID)

	if closes := capture.recordedCloseRequests(); len(closes) != 0 {
		t.Fatalf("closeSupersededSession closed %v even though session %q is current again, would have killed a live session", closes, firstID)
	}
}

func TestResetSessionSkipsCloseWithoutCapability(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	// newSessionRequestCaptureAdapter does not set SessionCapabilities.Close.

	if _, err := adapter.NewSession(context.Background(), nil); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if _, err := adapter.ResetSession(context.Background(), nil); err != nil {
		t.Fatalf("ResetSession: %v", err)
	}

	if closes := capture.recordedCloseRequests(); len(closes) != 0 {
		t.Fatalf("CloseSession called %d times, want 0 when the agent omits the close capability", len(closes))
	}
}

func TestResetSessionSkipsCloseWhenNewSessionFails(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	adapter.capabilities.SessionCapabilities.Close = &acpsdk.SessionCloseCapabilities{}

	if _, err := adapter.NewSession(context.Background(), nil); err != nil {
		t.Fatalf("NewSession: %v", err)
	}

	capture.failNewSessionOnAttempt = 2
	if _, err := adapter.ResetSession(context.Background(), nil); err == nil {
		t.Fatal("ResetSession succeeded despite a failing session/new")
	}

	if closes := capture.recordedCloseRequests(); len(closes) != 0 {
		t.Fatalf("CloseSession called %d times, want 0 after a failed reset (live session must stay intact)", len(closes))
	}
}

func TestResetSessionSucceedsWhenCloseSessionErrors(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	adapter.capabilities.SessionCapabilities.Close = &acpsdk.SessionCloseCapabilities{}
	capture.closeErr = errors.New("close failed")
	capture.closeStarted = make(chan struct{})

	firstID, err := adapter.NewSession(context.Background(), nil)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}

	newID, err := adapter.ResetSession(context.Background(), nil)
	if err != nil {
		t.Fatalf("ResetSession returned an error despite CloseSession failing: %v", err)
	}
	if newID == "" {
		t.Fatal("ResetSession returned an empty session id")
	}
	select {
	case <-capture.closeStarted:
	case <-time.After(time.Second):
		t.Fatal("reset cleanup did not reach session/close")
	}
	closes := waitForCloseRequests(t, capture, 1)
	if len(closes) != 1 {
		t.Fatalf("CloseSession called %d times, want 1", len(closes))
	}
	if string(closes[0].SessionId) != firstID {
		t.Fatalf("closed session id = %q, want the superseded id %q", closes[0].SessionId, firstID)
	}
}

func TestResetSessionSerializesConcurrentLoadDuringClose(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	adapter.capabilities.SessionCapabilities.Close = &acpsdk.SessionCloseCapabilities{}

	firstID, err := adapter.NewSession(context.Background(), nil)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}

	capture.closeStarted = make(chan struct{})
	capture.releaseClose = make(chan struct{})
	capture.loadStarted = make(chan struct{})
	resetDone := make(chan error, 1)
	go func() {
		_, err := adapter.ResetSession(context.Background(), nil)
		resetDone <- err
	}()

	select {
	case <-capture.closeStarted:
	case <-time.After(time.Second):
		t.Fatal("reset did not reach session/close")
	}

	select {
	case err := <-resetDone:
		if err != nil {
			t.Fatalf("ResetSession: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ResetSession remained blocked by superseded-session cleanup")
	}

	loadDone := make(chan error, 1)
	go func() {
		loadDone <- adapter.LoadSession(context.Background(), firstID, nil)
	}()

	select {
	case <-capture.loadStarted:
		t.Fatal("LoadSession reached the provider while reset cleanup was in flight")
	case <-time.After(time.Second):
	}

	close(capture.releaseClose)
	select {
	case <-capture.loadStarted:
	case <-time.After(time.Second):
		t.Fatal("LoadSession did not reach the provider after reset cleanup")
	}
	select {
	case err := <-loadDone:
		if err != nil {
			t.Fatalf("LoadSession: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("LoadSession did not complete after reset cleanup")
	}
}

func TestResetSessionSerializesConsecutiveResetsDuringCleanup(t *testing.T) {
	type resetResult struct {
		id  string
		err error
	}

	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	adapter.capabilities.SessionCapabilities.Close = &acpsdk.SessionCloseCapabilities{}

	firstID, err := adapter.NewSession(context.Background(), nil)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	capture.closeCalls = make(chan struct{}, 2)
	capture.releaseClose = make(chan struct{})

	firstResetResult := make(chan resetResult, 1)
	go func() {
		id, resetErr := adapter.ResetSession(context.Background(), nil)
		firstResetResult <- resetResult{id: id, err: resetErr}
	}()
	select {
	case <-capture.closeCalls:
	case <-time.After(time.Second):
		t.Fatal("first reset did not start superseded-session cleanup")
	}
	select {
	case result := <-firstResetResult:
		if result.err != nil {
			t.Fatalf("first ResetSession: %v", result.err)
		}
		if result.id == firstID {
			t.Fatalf("first reset returned the original session id %q", result.id)
		}
	case <-time.After(time.Second):
		t.Fatal("first reset remained blocked by superseded-session cleanup")
	}

	capture.newCalls = make(chan struct{}, 1)
	secondResetResult := make(chan resetResult, 1)
	go func() {
		id, resetErr := adapter.ResetSession(context.Background(), nil)
		secondResetResult <- resetResult{id: id, err: resetErr}
	}()
	select {
	case <-capture.newCalls:
		t.Fatal("second reset reached session/new while first cleanup was blocked")
	case <-time.After(50 * time.Millisecond):
	}

	close(capture.releaseClose)
	var secondID string
	select {
	case result := <-secondResetResult:
		if result.err != nil {
			t.Fatalf("second ResetSession: %v", result.err)
		}
		secondID = result.id
	case <-time.After(time.Second):
		t.Fatal("second reset did not complete after first cleanup released")
	}
	if secondID == firstID {
		t.Fatalf("second reset returned the original session id %q", secondID)
	}

	closes := waitForCloseRequests(t, capture, 2)
	if len(closes) != 2 {
		t.Fatalf("CloseSession called %d times, want 2", len(closes))
	}
	if string(closes[0].SessionId) != firstID || string(closes[1].SessionId) == string(closes[0].SessionId) {
		t.Fatalf("closed session ids = %v, want the two superseded sessions in order", closes)
	}
}

func TestAdapterCloseWaitsForSupersededSessionCleanup(t *testing.T) {
	adapter, capture := newSessionRequestCaptureAdapter(t, acpsdk.McpCapabilities{})
	adapter.capabilities.SessionCapabilities.Close = &acpsdk.SessionCloseCapabilities{}
	if _, err := adapter.NewSession(context.Background(), nil); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	capture.closeCalls = make(chan struct{}, 1)
	capture.releaseClose = make(chan struct{})

	resetDone := make(chan error, 1)
	go func() {
		_, err := adapter.ResetSession(context.Background(), nil)
		resetDone <- err
	}()
	select {
	case <-capture.closeCalls:
	case <-time.After(time.Second):
		t.Fatal("reset did not start superseded-session cleanup")
	}
	select {
	case err := <-resetDone:
		if err != nil {
			t.Fatalf("ResetSession: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ResetSession remained blocked by superseded-session cleanup")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- adapter.Close() }()
	select {
	case err := <-closeDone:
		t.Fatalf("Adapter.Close returned before session cleanup drained: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(capture.releaseClose)
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Adapter.Close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Adapter.Close did not return after session cleanup released")
	}
}

func waitForCloseRequests(t *testing.T, capture *sessionRequestCaptureAgent, want int) []acpsdk.CloseSessionRequest {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if closes := capture.recordedCloseRequests(); len(closes) >= want {
			return closes
		}
		time.Sleep(time.Millisecond)
	}
	return capture.recordedCloseRequests()
}

func newSessionRequestCaptureAdapter(t *testing.T, capabilities acpsdk.McpCapabilities) (*Adapter, *sessionRequestCaptureAgent) {
	t.Helper()
	clientToAgentReader, clientToAgentWriter := io.Pipe()
	agentToClientReader, agentToClientWriter := io.Pipe()
	capture := &sessionRequestCaptureAgent{rawWriter: agentToClientWriter}
	clientConnection := acpsdk.NewClientSideConnection(acpclient.NewClient(), clientToAgentWriter, agentToClientReader)
	capture.conn = acpsdk.NewAgentSideConnection(capture, agentToClientWriter, clientToAgentReader)

	t.Cleanup(func() {
		_ = clientToAgentWriter.Close()
		_ = clientToAgentReader.Close()
		_ = agentToClientWriter.Close()
		_ = agentToClientReader.Close()
	})

	adapter := newTestAdapter()
	t.Cleanup(func() { _ = adapter.Close() })
	adapter.acpConn = clientConnection
	adapter.capabilities = acpsdk.AgentCapabilities{
		LoadSession:     true,
		McpCapabilities: capabilities,
	}
	return adapter, capture
}

func assertCapturedKandevTransport(t *testing.T, servers []acpsdk.McpServer, wantType string) {
	t.Helper()
	if len(servers) != 1 {
		t.Fatalf("captured MCP servers = %+v, want one deduplicated kandev server", servers)
	}
	switch wantType {
	case "http":
		if servers[0].Http == nil || servers[0].Http.Name != "kandev" || servers[0].Http.Url != "http://localhost:10005/mcp" {
			t.Fatalf("captured MCP server = %+v, want kandev HTTP", servers[0])
		}
	case "sse":
		if servers[0].Sse == nil || servers[0].Sse.Name != "kandev" || servers[0].Sse.Url != "http://localhost:10005/sse" {
			t.Fatalf("captured MCP server = %+v, want kandev SSE", servers[0])
		}
	default:
		t.Fatalf("unknown transport %q", wantType)
	}
}

// sendNativeWarning writes one vendor session.warning frame through the same
// agent-side connection before the pending session RPC response.
func (a *sessionRequestCaptureAgent) sendNativeWarning(sessionID, message string) error {
	encoded, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"method":  copilotSessionEventMethod,
		"params": map[string]any{
			"sessionId": sessionID,
			"type":      copilotNativeTypeWarning,
			"data": map[string]any{
				"warningType": copilotWarningTypeSkillBudget,
				"message":     message,
			},
		},
	})
	if err != nil {
		return err
	}
	a.rawMu.Lock()
	defer a.rawMu.Unlock()
	_, err = a.rawWriter.Write(append(encoded, '\n'))
	return err
}

func (a *sessionRequestCaptureAgent) sendWarningPair(sessionID, message string) error {
	if err := a.sendNativeWarning(sessionID, message); err != nil {
		return err
	}
	return a.conn.SessionUpdate(context.Background(), acpsdk.SessionNotification{
		SessionId: acpsdk.SessionId(sessionID),
		Update:    acpsdk.UpdateAgentMessageText("Warning: " + message),
	})
}
