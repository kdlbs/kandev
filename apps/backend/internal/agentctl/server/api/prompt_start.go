package api

import (
	"context"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
)

// promptStartGrace is how long a cancel waits for an accepted prompt to reach
// the agent before it ends the turn that holds the prompt back.
const promptStartGrace = 2 * time.Second

// promptStart is the interval between the reply that accepts a prompt and the
// moment a cancel can reach it. The adapter call runs after that reply.
type promptStart struct {
	once sync.Once
	done chan struct{}
}

func newPromptStart() *promptStart {
	return &promptStart{done: make(chan struct{})}
}

// finish ends the interval, because the agent received the prompt or the
// adapter call returned.
func (p *promptStart) finish() {
	if p != nil {
		p.once.Do(func() { close(p.done) })
	}
}

func (p *promptStart) wait(ctx context.Context) bool {
	select {
	case <-p.done:
		return true
	case <-ctx.Done():
		return false
	}
}

// cancelAcceptedTurn cancels the agent's turn after the accepted prompt can
// receive the cancel. An earlier turn, such as a scheduled wakeup, can hold that
// prompt back. It is cancelled first, and the prompt after it.
func (s *Server) cancelAcceptedTurn(ctx context.Context, agent adapter.AgentAdapter) (bool, error) {
	start := s.promptStart.Load()
	if start == nil {
		return cancelAdapterTurn(ctx, agent)
	}
	graceCtx, cancelGrace := context.WithTimeout(ctx, promptStartGrace)
	defer cancelGrace()
	if start.wait(graceCtx) {
		return cancelAdapterTurn(ctx, agent)
	}
	s.logger.Info("cancelling the turn that holds back an accepted prompt")
	if confirmed, err := cancelAdapterTurn(ctx, agent); err != nil {
		return confirmed, err
	}
	if !start.wait(ctx) {
		return false, ctx.Err()
	}
	return cancelAdapterTurn(ctx, agent)
}

func cancelAdapterTurn(ctx context.Context, agent adapter.AgentAdapter) (bool, error) {
	if confirmer, ok := agent.(adapter.NativeInterruptConfirmer); ok {
		confirmed, err := confirmer.CancelWithEvidence(ctx)
		return confirmed && err == nil, err
	}
	return false, agent.Cancel(ctx)
}
