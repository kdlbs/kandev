package handlers

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type preparingExecutionLookup struct{ mockExecutionLookup }

func (*preparingExecutionLookup) GetOrEnsureExecution(ctx context.Context, _ string) (*lifecycle.AgentExecution, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestWsGitReads_NotReadyAtReadLimit(t *testing.T) {
	for _, action := range []string{ws.ActionSessionGitCommits, ws.ActionSessionCumulativeDiff} {
		t.Run(action, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				handlers := NewGitHandlers(&preparingExecutionLookup{}, &mockSessionReader{}, newTestLogger())
				msg, err := historyReadRequest(t, action, "session-1")
				if err != nil {
					t.Fatal(err)
				}
				started := time.Now()
				response, err := invokeHistoryRead(handlers, context.Background(), action, msg)
				requireReadyFalse(t, response, err)
				if waited := time.Since(started); waited >= 30*time.Second {
					t.Fatalf("answered after %s, past the web client's 30s timeout", waited)
				}
			})
		})
	}
}
