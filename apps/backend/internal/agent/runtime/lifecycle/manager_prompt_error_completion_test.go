package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestPreparePromptErrorCompletionDuringConcurrentStop(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{ID: "terminal-status", Status: v1.AgentStatusFailed}
	require.NoError(t, manager.executionStore.Add(execution))
	start := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-start
		for range 200 {
			if err := manager.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
				current.Status = v1.AgentStatusStopped
			}); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	defer func() { <-done }()
	close(start)

	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()
	event := &agentctl.AgentEvent{Error: "prompt failed"}
	evidence := &PromptAttemptEvidence{}
	for range 200 {
		publication, err := manager.preparePromptErrorCompletion(execution, event, evidence)
		require.NoError(t, err)
		require.Nil(t, publication)
	}
}
