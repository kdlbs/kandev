package acp

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/semaphore"
)

const cancelPeerWait = 2 * time.Second

// cancelPeer lets a test decide how the agent ends each prompt.
type cancelPeer struct {
	concurrencyFakeAgent
	conn     *acpsdk.AgentSideConnection
	prompts  chan struct{}
	canceled chan struct{}
	stop     chan struct{}
	prompt   func(*cancelPeer, acpsdk.PromptRequest) (acpsdk.PromptResponse, error)
}

func (p *cancelPeer) Cancel(context.Context, acpsdk.CancelNotification) error {
	p.canceled <- struct{}{}
	return nil
}

func (p *cancelPeer) Prompt(_ context.Context, request acpsdk.PromptRequest) (acpsdk.PromptResponse, error) {
	p.prompts <- struct{}{}
	if p.prompt != nil {
		return p.prompt(p, request)
	}
	<-p.stop
	return acpsdk.PromptResponse{StopReason: acpsdk.StopReasonCancelled}, nil
}

func (p *cancelPeer) open(request acpsdk.PromptRequest, id string, kind acpsdk.ToolKind) error {
	return p.conn.SessionUpdate(context.Background(), openToolCall(string(request.SessionId), id, kind))
}

func openToolCall(sessionID, id string, kind acpsdk.ToolKind) acpsdk.SessionNotification {
	return makeNotification(sessionID, acpsdk.SessionUpdate{ToolCall: &acpsdk.SessionUpdateToolCall{
		SessionUpdate: "tool_call", ToolCallId: acpsdk.ToolCallId(id), Title: id,
		Kind: kind, Status: acpsdk.ToolCallStatusInProgress,
	}})
}

func finishToolCall(sessionID, id string, status acpsdk.ToolCallStatus, output any) acpsdk.SessionNotification {
	return makeNotification(sessionID, acpsdk.SessionUpdate{ToolCallUpdate: &acpsdk.SessionToolCallUpdate{
		SessionUpdate: "tool_call_update", ToolCallId: acpsdk.ToolCallId(id), Status: &status, RawOutput: output,
	}})
}

func connectCancelPeer(t *testing.T, a *Adapter, peer *cancelPeer) {
	t.Helper()
	toAgent, fromClient := io.Pipe()
	toClient, fromAgent := io.Pipe()
	peer.prompts = make(chan struct{}, 4)
	peer.canceled = make(chan struct{}, 4)
	peer.stop = make(chan struct{})
	t.Cleanup(func() {
		close(peer.stop)
		_ = a.Close()
		_ = fromClient.Close()
		_ = fromAgent.Close()
	})
	a.cancelJoinTimeout = 200 * time.Millisecond
	require.NoError(t, a.Connect(fromClient, toClient))
	peer.conn = acpsdk.NewAgentSideConnection(peer, fromAgent, toAgent)
	require.NoError(t, a.Initialize(t.Context()))
	_, err := a.NewSession(t.Context(), nil)
	require.NoError(t, err)
	a.syncNotifQueue()
	drainEvents(a)
}

func arrives(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	case <-time.After(cancelPeerWait):
		return false
	}
}

func toolStatuses(events []AgentEvent, id string) []string {
	var statuses []string
	for _, event := range events {
		if event.ToolCallID == id {
			statuses = append(statuses, event.ToolStatus)
		}
	}
	return statuses
}

func isActiveToolCall(a *Adapter, id string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	_, active := a.activeToolCalls[id]
	return active
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-001.1
func TestConcurrentCancelSignalsOnce(t *testing.T) {
	const callers = 16
	a := newTestAdapter()
	t.Cleanup(func() { _ = a.Close() })
	toAgent, fromClient := io.Pipe()
	toClient, fromAgent := io.Pipe()
	go func() { _, _ = io.Copy(io.Discard, toAgent) }()
	t.Cleanup(func() { _ = fromClient.Close(); _ = fromAgent.Close() })
	a.acpConn = acpsdk.NewClientSideConnection(a.acpClient, fromClient, toClient)
	a.sessionID = "s1"

	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
		_, turn := a.registerPromptTurn(t.Context(), 1)
		close(turn.rpcDone)
		start := make(chan struct{})
		var callersDone sync.WaitGroup
		for range callers {
			callersDone.Go(func() {
				<-start
				if err := a.Cancel(t.Context()); err != nil {
					t.Errorf("Cancel: %v", err)
				}
			})
		}
		close(start)
		callersDone.Wait()
		a.clearPromptTurn(turn)
	}
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-001.2
// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-001.3
func TestCancelWithBlockedOutputReleasesPrompt(t *testing.T) {
	for name, openCall := range map[string]bool{"open tool call": true, "one message waits": false} {
		t.Run(name, func(t *testing.T) {
			a, peer := newTestAdapter(), &cancelPeer{}
			connectCancelPeer(t, a, peer)
			go func() { _ = a.Prompt(context.Background(), "first", nil, 1) }()
			require.True(t, arrives(peer.prompts))
			session := a.GetSessionID()
			if openCall {
				a.enqueueACPUpdate(openToolCall(session, "call-1", acpsdk.ToolKindRead), 0)
			}
			a.syncNotifQueue()
			drainEvents(a)
			for len(a.updatesCh) < cap(a.updatesCh) {
				a.updatesCh <- AgentEvent{Type: "filler"}
			}
			if !openCall {
				a.enqueueACPUpdate(makeNotification(session, acpsdk.UpdateAgentMessageText("last words")), 0)
				require.Eventually(t, func() bool { return len(a.notifQueue) == 0 }, cancelPeerWait, time.Millisecond)
			}

			go func() { _ = a.Cancel(context.Background()) }()
			require.True(t, arrives(peer.canceled), "session/cancel waits for the output reader")
			go func() { _ = a.Prompt(context.Background(), "second", nil, 2) }()
			require.True(t, arrives(peer.prompts), "the next prompt waits for the output reader")

			var order []string
			require.Eventually(t, func() bool {
				for _, event := range drainEvents(a) {
					switch {
					case event.ToolStatus == toolStatusCancelled, event.Text != "":
						order = append(order, "earlier output")
					case event.Type == streams.EventTypeTurnStarted:
						order = append(order, "next turn")
					}
				}
				return len(order) == 2
			}, cancelPeerWait, time.Millisecond)
			require.Equal(t, []string{"earlier output", "next turn"}, order)
		})
	}
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-001.4
func TestCancelKeepsResultWaitingForBytes(t *testing.T) {
	a := claudeTerminalAdapter(t)
	newClaudeCancelTestConnection(t, a, "s1")
	a.notifBudgetBytes, a.notifBytes = 100, semaphore.NewWeighted(100)
	paused := make(chan struct{}, 1)
	a.onNotificationBytePause = func() { paused <- struct{}{} }
	a.enqueueACPUpdate(openToolCall("s1", "call-1", acpsdk.ToolKindRead), 0)
	a.syncNotifQueue()
	drainEvents(a)

	// Hold the worker so one update keeps the whole byte budget.
	a.openCodeChildDispatchMu.Lock()
	release := sync.OnceFunc(a.openCodeChildDispatchMu.Unlock)
	defer release()
	a.enqueueACPUpdate(makeNotification("s1", acpsdk.UpdateAgentMessageText("busy")), 100)
	admitted := make(chan struct{})
	go func() {
		defer close(admitted)
		a.enqueueACPUpdate(finishToolCall("s1", "call-1", acpsdk.ToolCallStatusCompleted, "file text"), 100)
	}()
	require.True(t, arrives(paused))
	err := a.Cancel(t.Context())
	release()
	require.NoError(t, err)
	<-admitted
	a.syncNotifQueue()

	events := drainEvents(a)
	require.Equal(t, []string{toolStatusComplete}, toolStatuses(events, "call-1"))
	require.NotNil(t, events[len(events)-1].NormalizedPayload)
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-001.5
func TestSessionLoadKeepsQueuedToolResult(t *testing.T) {
	a, _ := newSessionResumeAdapter(t, true, false)
	a.sessionID = "s1"
	a.enqueueACPUpdate(openToolCall("s1", "call-1", acpsdk.ToolKindRead), 0)
	a.syncNotifQueue()
	drainEvents(a)

	a.openCodeChildDispatchMu.Lock()
	a.enqueueACPUpdate(finishToolCall("s1", "call-1", acpsdk.ToolCallStatusCompleted, nil), 0)
	taken := func() bool { return len(a.notifQueue) == 0 }
	workerHeld := waitUntil(taken)
	loaded := make(chan error, 1)
	go func() { loaded <- a.LoadSession(context.Background(), "s1", nil) }()
	started := waitUntil(func() bool {
		a.mu.RLock()
		defer a.mu.RUnlock()
		return a.isLoadingSession || !taken()
	})
	a.openCodeChildDispatchMu.Unlock()
	require.True(t, workerHeld)
	require.True(t, started)
	require.NoError(t, <-loaded)
	a.syncNotifQueue()

	require.Equal(t, []string{toolStatusComplete}, toolStatuses(drainEvents(a), "call-1"))
	require.False(t, isActiveToolCall(a, "call-1"))
}

func waitUntil(condition func() bool) bool {
	for deadline := time.Now().Add(cancelPeerWait); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if condition() {
			return true
		}
	}
	return false
}
