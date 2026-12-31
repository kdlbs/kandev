package executor

import (
	"context"
	"sync"
	"testing"
)

func TestSubscribeAgentProcessLifecycleRunsWithPrimaryAndUnsubscribes(t *testing.T) {
	exec := &Executor{}
	var mu sync.Mutex
	var primary []string
	var subscriber []string
	exec.SetOnAgentProcessStarted(func(_ context.Context, _, sessionID, executionID string) {
		mu.Lock()
		primary = append(primary, sessionID+":"+executionID)
		mu.Unlock()
	})
	cancel := exec.SubscribeAgentProcessLifecycle(func(_ context.Context, event AgentProcessLifecycleEvent) {
		mu.Lock()
		subscriber = append(subscriber, event.Kind+":"+event.SessionID+":"+event.ExecutionID)
		mu.Unlock()
	})
	exec.notifyAgentProcessStarted(context.Background(), "task", "session-1", "exec-1")
	cancel()
	cancel()
	exec.notifyAgentProcessStarted(context.Background(), "task", "session-2", "exec-2")
	mu.Lock()
	defer mu.Unlock()
	if len(primary) != 2 || primary[0] != "session-1:exec-1" || primary[1] != "session-2:exec-2" {
		t.Fatalf("primary callback calls = %v", primary)
	}
	if len(subscriber) != 1 || subscriber[0] != AgentProcessStarted+":session-1:exec-1" {
		t.Fatalf("subscriber calls = %v, want only first event before cancel", subscriber)
	}
}
