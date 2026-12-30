package acp

import (
	"context"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3
func TestCancelWaitsForPromptStart(t *testing.T) {
	a, peer := newTestAdapter(), &cancelPeer{}
	peer.prompt = func(p *cancelPeer, _ acpsdk.PromptRequest) (acpsdk.PromptResponse, error) {
		<-p.canceled
		return acpsdk.PromptResponse{StopReason: acpsdk.StopReasonCancelled}, nil
	}
	connectCancelPeer(t, a, peer)
	_, holder := newPromptTurnState(context.Background(), 1, false)
	require.NoError(t, a.acquirePromptTurn(context.Background(), holder, false))

	started, returned := make(chan struct{}), make(chan error, 1)
	ctx := streams.WithPromptStarted(context.Background(), func() { close(started) })
	go func() { returned <- a.Prompt(ctx, `"method":"session/prompt"`, nil, 2) }()
	require.Never(t, func() bool {
		select {
		case <-started:
			return true
		default:
			return false
		}
	}, cancelPeerWait/20, cancelPeerWait/200, "a held prompt was reported as received")

	a.finishPromptTurn(holder)
	require.True(t, arrives(started), "the written prompt was not reported")
	require.NoError(t, a.Cancel(context.Background()), "the cancel did not reach the started prompt")
	require.NoError(t, <-returned)
	require.Len(t, peer.prompts, 1)
}

func TestPromptFrameWriterReportsOnlyPromptFrames(t *testing.T) {
	var frames []string
	writer := &promptFrameWriter{Writer: writerFunc(func(p []byte) (int, error) {
		frames = append(frames, string(p))
		return len(p), nil
	})}
	reported := 0
	writer.notifyNextPrompt(func() {
		reported++
		require.Len(t, frames, 2, "the callback ran before the write")
	})
	for _, frame := range []string{
		`{"jsonrpc":"2.0","method":"session/cancel","params":{"note":"\"method\":\"session/prompt\""}}`,
		`{"jsonrpc":"2.0","id":1,"method":"session/prompt","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"session/prompt","params":{}}`,
	} {
		_, err := writer.Write([]byte(frame))
		require.NoError(t, err)
	}
	require.Equal(t, 1, reported)
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
