package api

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// startWindowAdapter holds its prompt before the agent receives it, and keeps
// the turn open until a cancel ends it.
type startWindowAdapter struct {
	*promptErrorAdapter
	release  chan struct{}
	onCancel func()
	ended    chan struct{}

	mu    sync.Mutex
	order []string
}

func (a *startWindowAdapter) record(step string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.order = append(a.order, step)
}

func (a *startWindowAdapter) steps() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.order...)
}

func (a *startWindowAdapter) Prompt(ctx context.Context, _ string, _ []v1.MessageAttachment, _ uint64) error {
	<-a.release
	a.record("prompt")
	streams.PromptStarted(ctx)()
	<-a.ended
	return nil
}

func (a *startWindowAdapter) Cancel(context.Context) error {
	a.record("cancel")
	if a.onCancel != nil {
		a.onCancel()
	}
	return nil
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3
func TestCancelFollowsAcceptedPrompt(t *testing.T) {
	s := newTestServer(t)
	agent := &startWindowAdapter{
		promptErrorAdapter: &promptErrorAdapter{sessionID: "session-1"},
		release:            make(chan struct{}), ended: make(chan struct{}),
	}
	t.Cleanup(func() { close(agent.ended) })
	s.procMgr.SetAdapterForTest(agent)
	prompt, err := ws.NewRequest("prompt", "agent.prompt", PromptRequest{Text: "hello", PromptGeneration: 1})
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, s.handleWSPrompt(t.Context(), prompt).Type)

	cancelled := make(chan CancelResponse, 1)
	go func() {
		msg, _ := ws.NewRequest("cancel", "agent.cancel", nil)
		var response CancelResponse
		_ = s.handleWSCancel(context.Background(), msg).ParsePayload(&response)
		cancelled <- response
	}()
	require.Never(t, func() bool { return len(agent.steps()) != 0 }, 100*time.Millisecond, 10*time.Millisecond,
		"the cancel overtook the accepted prompt")

	close(agent.release)
	select {
	case response := <-cancelled:
		require.True(t, response.Success)
	case <-time.After(5 * time.Second):
		t.Fatal("the cancel did not return")
	}
	require.Equal(t, []string{"prompt", "cancel"}, agent.steps())
}

func TestCancelAcceptedTurn(t *testing.T) {
	newAgent := func() (*Server, *startWindowAdapter, *promptStart) {
		s := &Server{logger: newTestLogger()}
		start := newPromptStart()
		s.promptStart.Store(start)
		return s, &startWindowAdapter{promptErrorAdapter: &promptErrorAdapter{}}, start
	}
	t.Run("an earlier turn holds the prompt back", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s, agent, start := newAgent()
			agent.onCancel = start.finish
			_, err := s.cancelAcceptedTurn(t.Context(), agent)
			require.NoError(t, err)
			require.Equal(t, []string{"cancel", "cancel"}, agent.steps(), "the holder and then the prompt are cancelled")
		})
	})
	t.Run("the prompt never starts", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s, agent, _ := newAgent()
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			_, err := s.cancelAcceptedTurn(ctx, agent)
			require.ErrorIs(t, err, context.DeadlineExceeded)
		})
	})
	t.Run("the prompt call already returned", func(t *testing.T) {
		s, agent, start := newAgent()
		start.finish()
		_, err := s.cancelAcceptedTurn(t.Context(), agent)
		require.NoError(t, err)
		require.Equal(t, []string{"cancel"}, agent.steps())
	})
}
