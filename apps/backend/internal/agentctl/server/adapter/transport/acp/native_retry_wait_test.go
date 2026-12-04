package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync/atomic"
	"testing"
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

type nativeRetryAgent struct {
	burstAgent
	conn    *sdk.AgentSideConnection
	cancels atomic.Int32
	prompts atomic.Int32
	done    chan struct{}
	status  int
	kind    string
	recover bool
}

func (f *nativeRetryAgent) NewSession(context.Context, sdk.NewSessionRequest) (sdk.NewSessionResponse, error) {
	return sdk.NewSessionResponse{SessionId: openCodeCapacitySessionID}, nil
}

func (f *nativeRetryAgent) Prompt(ctx context.Context, _ sdk.PromptRequest) (sdk.PromptResponse, error) {
	f.prompts.Add(1)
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
		close(f.done)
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
				require.Equal(t, int32(1), f.cancels.Load())
				e := waitForEventType(t, a, streams.EventTypeError)
				require.Equal(t, uint64(41), e.PromptGeneration)
				require.NotNil(t, e.ProviderError)
				require.Equal(t, tc.status, e.ProviderError.HTTPStatus, "source=%s message=%s", e.ProviderError.Source, e.ProviderError.Message)
			}
		})
	}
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
	n, ok := openCodeNativeRetry(event, now)
	require.True(t, ok)
	require.Equal(t, now.Add(7*time.Hour), n.notBefore)
	var s nativeRetryState
	s.observe(n, 20*time.Minute)
	require.Equal(t, now, s.deadline)
	event.SessionMeta["opencode/retry"] = nil
	_, ok = openCodeNativeRetry(event, now)
	require.False(t, ok)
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
