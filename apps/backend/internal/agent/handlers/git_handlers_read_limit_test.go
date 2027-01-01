package handlers

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type preparingExecutionLookup struct{ mockExecutionLookup }

func (*preparingExecutionLookup) GetOrEnsureExecution(ctx context.Context, _ string) (*lifecycle.AgentExecution, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestWsGitReads_PreparationOutlivesReadLimit(t *testing.T) {
	for _, action := range []string{ws.ActionSessionGitCommits, ws.ActionSessionCumulativeDiff} {
		t.Run(action, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				handlers := NewGitHandlers(&preparingExecutionLookup{}, &mockSessionReader{}, newTestLogger())
				msg, err := historyReadRequest(t, action, "session-1")
				if err != nil {
					t.Fatal(err)
				}
				response, err := invokeHistoryRead(handlers, context.Background(), action, msg)
				requireReadyFalse(t, response, err)
			})
		})
	}
}
