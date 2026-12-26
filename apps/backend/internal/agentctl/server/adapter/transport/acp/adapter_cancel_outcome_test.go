package acp

import (
	"encoding/json"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1
func TestPromptFailureClosesOpenToolCalls(t *testing.T) {
	a := newTestAdapter()
	peer := &cancelPeer{prompt: func(p *cancelPeer, request acpsdk.PromptRequest) (acpsdk.PromptResponse, error) {
		if err := p.open(request, "read-1", acpsdk.ToolKindRead); err != nil {
			return acpsdk.PromptResponse{}, err
		}
		return acpsdk.PromptResponse{}, acpsdk.NewInternalError(map[string]any{"message": "provider failed"})
	}}
	connectCancelPeer(t, a, peer)
	a.mu.Lock()
	a.activeToolCalls["subagent-1"] = streams.NewSubagentTask("Explore", "", "")
	a.mu.Unlock()

	require.NoError(t, a.Prompt(t.Context(), "go", nil, 1))

	events := drainEvents(a)
	require.Equal(t, streams.EventTypeError, events[len(events)-1].Type, "cleanup precedes the terminal event")
	statuses := toolStatuses(events, "read-1")
	require.NotEmpty(t, statuses)
	require.Equal(t, toolStatusCancelled, statuses[len(statuses)-1])
	require.False(t, isActiveToolCall(a, "read-1"))
	require.True(t, isActiveToolCall(a, "subagent-1"))
	require.Empty(t, toolStatuses(events, "subagent-1"))
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.3
func TestPromptEndStatusOfUnfinishedCall(t *testing.T) {
	for reason, want := range map[acpsdk.StopReason]string{
		acpsdk.StopReasonEndTurn:   toolStatusComplete,
		acpsdk.StopReasonCancelled: toolStatusCancelled,
		acpsdk.StopReasonRefusal:   toolStatusCancelled,
	} {
		t.Run(string(reason), func(t *testing.T) {
			a := newTestAdapter()
			peer := &cancelPeer{prompt: func(p *cancelPeer, request acpsdk.PromptRequest) (acpsdk.PromptResponse, error) {
				err := p.open(request, "read-1", acpsdk.ToolKindRead)
				return acpsdk.PromptResponse{StopReason: reason}, err
			}}
			connectCancelPeer(t, a, peer)

			require.NoError(t, a.Prompt(t.Context(), "go", nil, 1))

			statuses := toolStatuses(drainEvents(a), "read-1")
			require.NotEmpty(t, statuses)
			require.Equal(t, want, statuses[len(statuses)-1])
			require.False(t, isActiveToolCall(a, "read-1"))
		})
	}
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1
func TestAbandonedPromptClosesLateToolCall(t *testing.T) {
	a := newTestAdapter()
	peer := &cancelPeer{prompt: func(p *cancelPeer, request acpsdk.PromptRequest) (acpsdk.PromptResponse, error) {
		<-p.canceled
		err := p.open(request, "late-call", acpsdk.ToolKindRead)
		<-p.stop
		return acpsdk.PromptResponse{StopReason: acpsdk.StopReasonCancelled}, err
	}}
	connectCancelPeer(t, a, peer)
	prompted := make(chan error, 1)
	go func() { prompted <- a.Prompt(t.Context(), "go", nil, 1) }()
	require.True(t, arrives(peer.prompts))

	require.ErrorIs(t, a.Cancel(t.Context()), ErrTurnCancelNotAcknowledged)
	require.ErrorIs(t, <-prompted, errPromptAbandonedAfterCancel)
	a.syncNotifQueue()

	statuses := toolStatuses(drainEvents(a), "late-call")
	require.NotEmpty(t, statuses)
	require.Equal(t, toolStatusCancelled, statuses[len(statuses)-1])
	require.False(t, isActiveToolCall(a, "late-call"))
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1
func TestPromptFailureKeepsCapacityEvidence(t *testing.T) {
	a := openCodeBackgroundAdapter(t, true)
	peer := &cancelPeer{prompt: func(*cancelPeer, acpsdk.PromptRequest) (acpsdk.PromptResponse, error) {
		return acpsdk.PromptResponse{}, &acpsdk.RequestError{Code: -32603, Message: openCodeCapacityTerminalMessage}
	}}
	connectCancelPeer(t, a, peer)
	// The launch belongs to no prompt, so only the active call proves it runs.
	call, update := openCodeLaunchFrames("launch-1", "shell-1", "sleep 60")
	require.NotNil(t, a.convertToolCallUpdate(a.GetSessionID(), call))
	require.NotNil(t, a.convertToolCallResultUpdate(a.GetSessionID(), update))

	require.NoError(t, a.Prompt(t.Context(), "go", nil, 1))

	events := drainEvents(a)
	failure := events[len(events)-1]
	require.Equal(t, streams.EventTypeError, failure.Type)
	require.NotNil(t, failure.CapacityContinuation)
	require.True(t, failure.CapacityContinuation.UnaccountedBackground)
	require.False(t, isActiveToolCall(a, "launch-1"))
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1
func TestNativeRetryFailureSettlesBackgroundLaunch(t *testing.T) {
	a := openCodeBackgroundAdapter(t, true)
	connectCancelPeer(t, a, &cancelPeer{})
	call, update := openCodeLaunchFrames("launch-1", "shell-1", "sleep 60")
	require.NotNil(t, a.convertToolCallUpdate(a.GetSessionID(), call))
	require.NotNil(t, a.convertToolCallResultUpdate(a.GetSessionID(), update))
	_, turn := a.registerPromptTurn(t.Context(), 1)

	a.emitNativeRetryFailure(a.acpConn, a.GetSessionID(), turn, nativeRetryNotice{status: 429, message: "Rate limited"})

	events := drainEvents(a)
	require.Empty(t, toolStatuses(events, "launch-1"), "a launch with an unknown outcome is not a cancelled call")
	require.Equal(t, streams.EventTypeBackgroundWorkUpdated, events[0].Type)
	require.Equal(t, streams.RunStateUnknown, events[0].BackgroundWork.State)
	require.Equal(t, streams.EventTypeError, events[len(events)-1].Type)
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.2
func TestLateResultAfterCancelKeepsPayload(t *testing.T) {
	const text = "late result text"
	for _, kind := range []acpsdk.ToolKind{acpsdk.ToolKindOther, acpsdk.ToolKindExecute, acpsdk.ToolKindEdit} {
		for _, tc := range []struct {
			status acpsdk.ToolCallStatus
			want   string
		}{
			{acpsdk.ToolCallStatusFailed, toolStatusError},
			{acpsdk.ToolCallStatusCompleted, toolStatusComplete},
		} {
			t.Run(string(kind)+" "+tc.want, func(t *testing.T) {
				a, peer := newTestAdapter(), &cancelPeer{}
				connectCancelPeer(t, a, peer)
				session := a.GetSessionID()
				call := openToolCall(session, "call-1", kind)
				call.Update.ToolCall.RawInput = map[string]any{"command": "make test", "file_path": "/tmp/test/a.go"}
				a.enqueueACPUpdate(call, 0)
				a.syncNotifQueue()
				opened := drainEvents(a)[0].NormalizedPayload
				require.NoError(t, a.Cancel(t.Context()))
				drainEvents(a)

				result := finishToolCall(session, "call-1", tc.status, map[string]any{"error": text, "output": text})
				a.enqueueACPUpdate(result, 0)
				a.enqueueACPUpdate(result, 0)
				a.syncNotifQueue()

				events := drainEvents(a)
				require.Equal(t, tc.want, events[0].ToolStatus)
				require.True(t, events[0].SettledToolUpdate)
				require.NotNil(t, events[0].NormalizedPayload)
				require.Equal(t, opened.Kind(), events[0].NormalizedPayload.Kind())
				if kind != acpsdk.ToolKindEdit || tc.want == toolStatusError {
					payload, err := json.Marshal(events[0].NormalizedPayload)
					require.NoError(t, err)
					require.Contains(t, string(payload), text)
				}
				for _, repeated := range events[1:] {
					require.True(t, repeated.SettledToolUpdate)
					require.Nil(t, repeated.NormalizedPayload)
				}
				require.False(t, isActiveToolCall(a, "call-1"))
			})
		}
	}
}
