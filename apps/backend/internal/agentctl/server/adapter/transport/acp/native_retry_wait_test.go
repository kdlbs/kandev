package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	sdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestNativeRetryBudgetDoesNotRestartAndHonorsProviderWindow(t *testing.T) {
	now := time.Now().UTC()
	var s nativeRetryState
	s.observe(nativeRetryNotice{status: 503, at: now}, 20*time.Minute)
	s.observe(nativeRetryNotice{status: 429, at: now.Add(time.Minute)}, 20*time.Minute)
	require.Equal(t, now.Add(20*time.Minute), s.deadline)
	hint := now.Add(7 * time.Hour)
	s.observe(nativeRetryNotice{status: 429, at: now.Add(2 * time.Minute), notBefore: hint}, 20*time.Minute)
	require.Equal(t, now.Add(2*time.Minute), s.deadline)
	s.observe(nativeRetryNotice{status: 429, at: now.Add(3 * time.Minute)}, 20*time.Minute)
	require.Equal(t, hint, s.latest.notBefore)
	require.Equal(t, 20*time.Minute, nativeRetryWait(""))
	require.Equal(t, time.Duration(0), nativeRetryWait("0s"))
	require.Equal(t, 45*time.Second, nativeRetryWait("45s"))
}

func TestNativeRetryProgressPausesWaitWithoutResettingEpisodeBudget(t *testing.T) {
	a := newTestAdapterForAgent(openCodeAgentID)
	_, turn := newPromptTurnState(context.Background(), 41, false)
	turn.nativeRetryWait = 20 * time.Minute
	a.promptTurn = turn

	notice := AgentEvent{Type: streams.EventTypeSessionInfo, SessionMeta: map[string]any{
		"opencode/retry": map[string]any{
			"error": map[string]any{
				"status": 429, "type": "provider.rate-limit", "message": "Rate limit exceeded.",
			},
		},
	}}
	a.observeNativeRetry(&notice, 41, true)
	deadline := turn.retrySnapshot().deadline
	require.False(t, deadline.IsZero())

	progress := AgentEvent{Type: streams.EventTypeReasoning, ReasoningText: "The retry started."}
	a.observeNativeRetry(&progress, 41, true)

	state := turn.retrySnapshot()
	require.Equal(t, deadline, state.deadline,
		"progress must pause the current wait without granting a new budget to later retry notices")
	require.False(t, state.waiting)

	nextNotice := AgentEvent{Type: streams.EventTypeSessionInfo, SessionMeta: map[string]any{
		"opencode/retry": map[string]any{
			"error": map[string]any{
				"status": 503, "type": "provider.internal", "message": "Provider unavailable.",
			},
		},
	}}
	a.observeNativeRetry(&nextNotice, 41, true)
	state = turn.retrySnapshot()
	require.True(t, state.waiting)
	require.Equal(t, deadline, state.deadline)
	require.Equal(t, 503, state.latest.status)
}

type nativeRetryAgent struct {
	burstAgent
	conn              *sdk.AgentSideConnection
	cancels           atomic.Int32
	prompts           atomic.Int32
	done              chan struct{}
	status            int
	kind              string
	recover           bool
	successAfterFirst bool
	observedTools     bool
	onCancel          func()
}

func (f *nativeRetryAgent) Initialize(_ context.Context, req sdk.InitializeRequest) (sdk.InitializeResponse, error) {
	return sdk.InitializeResponse{
		ProtocolVersion:   req.ProtocolVersion,
		AgentCapabilities: sdk.AgentCapabilities{LoadSession: true},
	}, nil
}

func (f *nativeRetryAgent) NewSession(context.Context, sdk.NewSessionRequest) (sdk.NewSessionResponse, error) {
	return sdk.NewSessionResponse{SessionId: openCodeCapacitySessionID}, nil
}

func (f *nativeRetryAgent) Prompt(ctx context.Context, _ sdk.PromptRequest) (sdk.PromptResponse, error) {
	run := f.prompts.Add(1)
	if f.successAfterFirst && run > 1 {
		return sdk.PromptResponse{StopReason: sdk.StopReasonEndTurn}, nil
	}
	if f.observedTools {
		for _, raw := range []string{
			fmt.Sprintf(`{"sessionId":"%s","update":{"sessionUpdate":"tool_call","toolCallId":"native-read-1","title":"Read fixture","kind":"read","status":"completed","rawInput":{"path":"fixture.txt"}}}`, openCodeCapacitySessionID),
			fmt.Sprintf(`{"sessionId":"%s","update":{"sessionUpdate":"tool_call","toolCallId":"native-failed-1","title":"Run tests","kind":"execute","status":"failed"}}`, openCodeCapacitySessionID),
		} {
			var toolNotice sdk.SessionNotification
			if err := json.Unmarshal([]byte(raw), &toolNotice); err != nil {
				return sdk.PromptResponse{}, err
			}
			if err := f.conn.SessionUpdate(ctx, toolNotice); err != nil {
				return sdk.PromptResponse{}, err
			}
		}
	}
	payload := fmt.Sprintf(`{"sessionId":"%s","update":{"sessionUpdate":"session_info_update","_meta":{"opencode/retry":{"attempt":2,"error":{"status":%d,"type":"%s","message":"Native provider temporarily unavailable"}}}}}`, openCodeCapacitySessionID, f.status, f.kind)
	var n sdk.SessionNotification
	if err := json.Unmarshal([]byte(payload), &n); err != nil {
		return sdk.PromptResponse{}, err
	}
	if err := f.conn.SessionUpdate(ctx, n); err != nil {
		return sdk.PromptResponse{}, err
	}
	if f.recover {
		return sdk.PromptResponse{StopReason: sdk.StopReasonEndTurn}, nil
	}
	select {
	case <-f.done:
		return sdk.PromptResponse{StopReason: sdk.StopReasonCancelled}, nil
	case <-ctx.Done():
		return sdk.PromptResponse{}, ctx.Err()
	}
}

func (f *nativeRetryAgent) Cancel(context.Context, sdk.CancelNotification) error {
	if f.cancels.Add(1) == 1 {
		if f.onCancel != nil {
			f.onCancel()
		} else {
			close(f.done)
		}
	}
	return nil
}

func TestNativeRetryWaitACP(t *testing.T) {
	for _, tc := range []struct {
		name, wait, kind string
		status           int
		recover          bool
	}{
		{"rate-limit", "0s", "provider.rate-limit", 429, false},
		{"overload", "35ms", "provider.internal", 503, false},
		{"natural-completion", "2s", "provider.internal", 503, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(nativeRetryWaitEnv, tc.wait)
			a := newTestAdapterForAgent(openCodeAgentID)
			r1, w1 := io.Pipe()
			r2, w2 := io.Pipe()
			f := &nativeRetryAgent{done: make(chan struct{}), status: tc.status, kind: tc.kind, recover: tc.recover}
			require.NoError(t, a.Connect(w1, r2))
			f.conn = sdk.NewAgentSideConnection(f, w2, r1)
			t.Cleanup(func() { _ = a.Close(); _ = w1.Close(); _ = w2.Close() })
			ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
			defer stop()
			require.NoError(t, a.Initialize(ctx))
			_, err := a.NewSession(ctx, nil)
			require.NoError(t, err)
			require.NoError(t, a.Prompt(ctx, "prompt", nil, 41))
			require.Equal(t, int32(1), f.prompts.Load())
			if tc.recover {
				require.Equal(t, int32(0), f.cancels.Load())
				require.Equal(t, uint64(41), waitForEventType(t, a, streams.EventTypeComplete).PromptGeneration)
			} else {
				e := waitForEventType(t, a, streams.EventTypeError)
				require.Eventually(t, func() bool {
					return f.cancels.Load() == 1
				}, time.Second, 10*time.Millisecond,
					"native retry settlement must cancel the in-flight prompt")
				require.Equal(t, uint64(41), e.PromptGeneration)
				require.NotNil(t, e.ProviderError)
				require.Equal(t, tc.status, e.ProviderError.HTTPStatus, "source=%s message=%s", e.ProviderError.Source, e.ProviderError.Message)
				require.Equal(t, streams.PromptFailureDispositionRetainRuntime, e.PromptFailureDisposition)
			}
		})
	}
}

func TestNativeRetryFailureRetainsSessionForFollowUpPrompt(t *testing.T) {
	t.Setenv(nativeRetryWaitEnv, "0s")
	a := newTestAdapterForAgent(openCodeAgentID)
	r1, w1 := io.Pipe()
	r2, w2 := io.Pipe()
	f := &nativeRetryAgent{
		done: make(chan struct{}), status: 429, kind: "provider.rate-limit", successAfterFirst: true,
	}
	require.NoError(t, a.Connect(w1, r2))
	f.conn = sdk.NewAgentSideConnection(f, w2, r1)
	t.Cleanup(func() { _ = a.Close(); _ = w1.Close(); _ = w2.Close() })
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	require.NoError(t, a.Initialize(ctx))
	_, err := a.NewSession(ctx, nil)
	require.NoError(t, err)
	connection := a.acpConn
	sessionID := a.sessionID

	require.NoError(t, a.Prompt(ctx, "first prompt", nil, 45))
	failure := waitForEventType(t, a, streams.EventTypeError)
	require.Equal(t, streams.PromptFailureDispositionRetainRuntime, failure.PromptFailureDisposition)
	require.Equal(t, streams.ProviderErrorSourceNativeRetryExhausted, failure.ProviderError.Source)

	require.NoError(t, a.Prompt(ctx, "follow-up prompt", nil, 46))
	complete := waitForEventType(t, a, streams.EventTypeComplete)
	require.Equal(t, uint64(46), complete.PromptGeneration)
	require.Same(t, connection, a.acpConn)
	require.Equal(t, sessionID, a.sessionID)
	require.Equal(t, int32(2), f.prompts.Load())
}

func TestNativeRetryRejectsUnacknowledgedCancellation(t *testing.T) {
	require.False(t, nativeRetryCancellationAcknowledged(sdk.NewRequestCancelled(nil), ""))
	require.False(t, nativeRetryCancellationAcknowledged(context.Canceled, ""))
	require.False(t, nativeRetryCancellationAcknowledged(nil, string(sdk.StopReasonEndTurn)))
	require.True(t, nativeRetryCancellationAcknowledged(nil, string(sdk.StopReasonCancelled)))
}

func TestNativeRetryUsesProviderHintInsteadOfAgentScheduledAttempt(t *testing.T) {
	now := time.Now().UTC()
	event := AgentEvent{Type: streams.EventTypeSessionInfo, SessionMeta: map[string]any{
		"opencode/retry": map[string]any{
			"nextRetryAt": now.Add(15 * time.Minute).Format(time.RFC3339),
			"error":       map[string]any{"status": 429, "type": "provider.rate-limit", "message": "Rate limit exceeded. Please try again later.", "retryAfterMs": int((7 * time.Hour) / time.Millisecond)},
		},
	}}
	observation := openCodeNativeRetry(event, now)
	require.NotNil(t, observation.notice)
	n := *observation.notice
	require.Equal(t, now.Add(7*time.Hour), n.notBefore)
	var s nativeRetryState
	s.observe(n, 20*time.Minute)
	require.Equal(t, now, s.deadline)
	event.SessionMeta["opencode/retry"] = nil
	observation = openCodeNativeRetry(event, now)
	require.True(t, observation.resumed)
	require.Nil(t, observation.notice)
}

func TestNativeRetryRecognizesConvertedAssistantProgress(t *testing.T) {
	a := newTestAdapterForAgent(openCodeAgentID)
	content := sdk.ContentBlock{Text: &sdk.ContentBlockText{Text: "The request resumed."}}
	assistant := a.convertMessageChunkWithProtocolID(openCodeCapacitySessionID, content, acpAssistantRole, "")
	require.NotNil(t, assistant)
	require.Empty(t, assistant.Role)
	require.True(t, nativeRetryProgress(*assistant))
	user := a.convertMessageChunkWithProtocolID(openCodeCapacitySessionID, content, acpUserRole, "")
	require.False(t, nativeRetryProgress(*user))
	assistant.ProviderDiagnosticCandidate = true
	require.False(t, nativeRetryProgress(*assistant))
}

func TestNativeRetryPrefersUserCancellationWhenRPCHasSettled(t *testing.T) {
	testCtx, stop := context.WithCancel(context.Background())
	defer stop()
	_, turn := newPromptTurnState(testCtx, 41, false)
	close(turn.abortCh)
	close(turn.rpcDone)
	a := newTestAdapterForAgent(openCodeAgentID)
	seen, err := a.settleNativeRetry(testCtx, nil, openCodeCapacitySessionID, turn, nativeRetryNotice{status: 429})
	require.NoError(t, err)
	require.Nil(t, seen)
	require.True(t, turn.nativeRetryUserCancelled())
}

func TestNativeRetryPreservesQuotaAndCooldownForRecovery(t *testing.T) {
	a := newTestAdapterForAgent(openCodeAgentID)
	now := time.Now().UTC()
	reset := now.Add(2 * time.Hour)
	for _, tc := range []struct {
		status int
		quota  bool
		code   routingerr.Code
	}{
		{429, true, routingerr.CodeQuotaLimited},
		{429, false, routingerr.CodeRateLimited},
		{503, false, routingerr.CodeProviderUnavailable},
	} {
		n := nativeRetryNotice{status: tc.status, message: "Provider retry wait expired", confirmedQuota: tc.quota, at: now, notBefore: reset}
		var state nativeRetryState
		state.observe(n, 20*time.Minute)
		n.notBefore = time.Time{}
		state.observe(n, 20*time.Minute)
		e := a.newNativeRetryFailure(state.latest)
		got := routingerr.Classify(e.RoutingInput(routingerr.PhasePromptSend, openCodeAgentID, ""))
		require.Equal(t, tc.code, got.Code)
		require.NotNil(t, got.ResetHint)
		require.Equal(t, reset, *got.ResetHint)
	}
}

type blockingNativeRetryWriter struct {
	entered     chan struct{}
	release     chan struct{}
	enteredOnce sync.Once
	releaseOnce sync.Once
}

func (w *blockingNativeRetryWriter) Write(p []byte) (int, error) {
	w.enteredOnce.Do(func() { close(w.entered) })
	<-w.release
	return len(p), nil
}

func (w *blockingNativeRetryWriter) unblock() {
	w.releaseOnce.Do(func() { close(w.release) })
}

func TestSettleNativeRetryBoundsBlockedCancelDispatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestAdapterForAgent(openCodeAgentID)
		a.cancelJoinTimeout = 40 * time.Millisecond
		writer := &blockingNativeRetryWriter{entered: make(chan struct{}), release: make(chan struct{})}
		stdoutReader, stdoutWriter := io.Pipe()
		conn := sdk.NewClientSideConnection(&burstClient{}, writer, stdoutReader)
		turnCtx, turn := newPromptTurnState(context.Background(), 43, false)
		sessionID := "blocked-cancel-session"
		a.promptTurnMu.Lock()
		a.promptTurn = turn
		a.promptTurnMu.Unlock()
		a.acpConn = conn
		a.sessionID = sessionID
		a.agentInfo = &AgentInfo{Name: "test", Version: "test"}
		t.Cleanup(func() {
			writer.unblock()
			_ = a.Close()
			_ = stdoutReader.Close()
			_ = stdoutWriter.Close()
		})

		notice := nativeRetryNotice{status: 429, message: "Rate limit exceeded.", at: time.Now().UTC()}
		turn.nativeRetry = nativeRetryState{
			first: time.Now().Add(-time.Minute), deadline: time.Now(), latest: notice, waiting: true,
		}
		result := make(chan error, 1)
		go func() {
			_, err := a.settleNativeRetry(turnCtx, conn, sessionID, turn, notice)
			result <- err
		}()
		<-writer.entered
		synctest.Wait()

		select {
		case err := <-result:
			require.ErrorIs(t, err, ErrTurnCancelNotAcknowledged)
		case <-time.After(a.cancelJoinTimeout * 2):
			writer.unblock()
			<-result
			t.Fatal("native retry settlement waited for the blocked SDK write")
		}
		writer.unblock()
		synctest.Wait()
	})
}

func TestSettleNativeRetryDrainsQueuedProgressBeforeCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestAdapterForAgent(openCodeAgentID)
		a.cancelJoinTimeout = time.Second
		sessionID := "queued-progress-session"
		turnCtx, turn := newPromptTurnState(context.Background(), 44, false)
		turn.nativeRetryWait = 0
		a.promptTurnMu.Lock()
		a.promptTurn = turn
		a.promptTurnMu.Unlock()
		a.sessionID = sessionID
		a.agentInfo = &AgentInfo{Name: "test", Version: "test"}

		clientToAgentReader, clientToAgentWriter := io.Pipe()
		agentToClientReader, agentToClientWriter := io.Pipe()
		client := sdk.NewClientSideConnection(&burstClient{onUpdate: func(n sdk.SessionNotification) {
			a.enqueueACPUpdate(n, 1)
		}}, clientToAgentWriter, agentToClientReader)
		fake := &nativeRetryAgent{done: make(chan struct{}), status: 429, kind: "provider.rate-limit"}
		sdk.NewAgentSideConnection(fake, agentToClientWriter, clientToAgentReader)
		a.acpConn = client
		t.Cleanup(func() {
			_ = a.Close()
			_ = clientToAgentReader.Close()
			_ = clientToAgentWriter.Close()
			_ = agentToClientReader.Close()
			_ = agentToClientWriter.Close()
		})

		noticeEvent := AgentEvent{Type: streams.EventTypeSessionInfo, SessionMeta: map[string]any{
			"opencode/retry": map[string]any{"error": map[string]any{
				"status": 429, "type": "provider.rate-limit", "message": "Rate limit exceeded.",
			}},
		}}
		a.observeNativeRetry(&noticeEvent, 44, true)
		deadline := turn.retrySnapshot().deadline
		require.False(t, deadline.IsZero())

		blockEntered := make(chan struct{})
		releaseBlock := make(chan struct{})
		var releaseOnce sync.Once
		release := func() { releaseOnce.Do(func() { close(releaseBlock) }) }
		blockDone := make(chan struct{})
		a.notifQueue <- notifWork{sync: blockDone, afterBarrier: func() {
			close(blockEntered)
			<-releaseBlock
		}}
		t.Cleanup(release)
		<-blockEntered
		a.enqueueACPUpdate(sdk.SessionNotification{
			SessionId: sdk.SessionId(sessionID),
			Update: sdk.SessionUpdate{AgentThoughtChunk: &sdk.SessionUpdateAgentThoughtChunk{
				Content: sdk.TextBlock("The retry started."),
			}},
		}, 1)

		ctx, cancel := context.WithCancel(turnCtx)
		defer cancel()
		result := make(chan error, 1)
		go func() {
			_, err := a.settleNativeRetry(ctx, client, sessionID, turn, turn.retrySnapshot().latest)
			result <- err
		}()
		synctest.Wait()
		release()
		synctest.Wait()

		require.NoError(t, <-result)
		require.Zero(t, fake.cancels.Load(), "queued progress must prevent session/cancel")
		state := turn.retrySnapshot()
		require.Equal(t, deadline, state.deadline, "progress must not reset the fixed episode budget")
		require.False(t, state.waiting)
	})
}

func TestSettleNativeRetryPrefersUserCancelWhenRPCAndAbortSettleTogether(t *testing.T) {
	a := newTestAdapterForAgent(openCodeAgentID)
	a.cancelJoinTimeout = time.Second
	sessionID := "cancel-race-session"
	_, turn := newPromptTurnState(context.Background(), 45, false)
	a.promptTurnMu.Lock()
	a.promptTurn = turn
	a.promptTurnMu.Unlock()
	a.sessionID = sessionID
	a.agentInfo = &AgentInfo{Name: "test", Version: "test"}
	turn.nativeRetryWait = 0

	c2aR, c2aW := io.Pipe()
	a2cR, a2cW := io.Pipe()
	client := sdk.NewClientSideConnection(&burstClient{}, c2aW, a2cR)
	a.acpConn = client
	fake := &nativeRetryAgent{
		done: make(chan struct{}), status: 429, kind: "provider.rate-limit",
		onCancel: func() {
			close(turn.abortCh)
			close(turn.rpcDone)
		},
	}
	sdk.NewAgentSideConnection(fake, a2cW, c2aR)
	t.Cleanup(func() {
		_ = a.Close()
		_ = c2aR.Close()
		_ = c2aW.Close()
		_ = a2cR.Close()
		_ = a2cW.Close()
	})

	notice := nativeRetryNotice{status: 429, message: "Rate limit exceeded.", at: time.Now().UTC()}
	turn.nativeRetry.observe(notice, 0)
	seen, err := a.settleNativeRetry(context.Background(), client, sessionID, turn, notice)
	require.NoError(t, err)
	require.Nil(t, seen)
	require.Equal(t, int32(1), fake.cancels.Load())
}

func TestNativeRetryUnconfirmedCancelFencesOnlyItsSession(t *testing.T) {
	a := newTestAdapterForAgent(openCodeAgentID)
	r1, w1 := io.Pipe()
	r2, w2 := io.Pipe()
	f := &nativeRetryAgent{done: make(chan struct{}), status: 503, kind: "provider.internal", recover: true}
	require.NoError(t, a.Connect(w1, r2))
	f.conn = sdk.NewAgentSideConnection(f, w2, r1)
	t.Cleanup(func() { _ = a.Close(); _ = w1.Close(); _ = w2.Close() })
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	require.NoError(t, a.Initialize(ctx))
	_, err := a.NewSession(ctx, nil)
	require.NoError(t, err)
	a.fenceNativeRetrySession(a.acpConn, openCodeCapacitySessionID)
	require.ErrorIs(t, a.Prompt(ctx, "do not send", nil, 42), errNativeRetrySessionFenced)
	require.Zero(t, f.prompts.Load())
}
