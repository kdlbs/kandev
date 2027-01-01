package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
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

type shutdownCompletionWriter struct {
	captureExecutorRunningWriter
	onUpsert func() error
}

func (w *shutdownCompletionWriter) UpsertExecutorRunning(context.Context, *models.ExecutorRunning) error {
	return w.onUpsert()
}

func TestShutdownCompletionPublishesCapturedStopTime(t *testing.T) {
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("shutdown-completion", "task", "session")
	require.NoError(t, manager.executionStore.Add(execution))
	var completionTime time.Time
	manager.SetExecutorRunningWriter(&shutdownCompletionWriter{onUpsert: func() error {
		return manager.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
			completionTime = *current.FinishedAt
			now := completionTime.Add(time.Second)
			current.FinishedAt = &now
		})
	}})
	terminal := &agentctl.AgentEvent{TurnID: "turn", DeliveryStreamID: "stream", DeliverySequence: 4}
	require.NoError(t, manager.markStoppedDuringShutdownForEvent(execution, 1, "interrupted", terminal))
	require.Len(t, eventBus.PublishedEvents, 1)
	require.Equal(t, events.AgentStopped, eventBus.PublishedEvents[0].Subject)
	payload, ok := eventBus.PublishedEvents[0].Event.Data.(AgentEventPayload)
	require.True(t, ok)
	require.NotNil(t, payload.FinishedAt)
	require.Equal(t, completionTime, *payload.FinishedAt)
	require.Equal(t, string(v1.AgentStatusStopped), payload.Status)
	require.Equal(t, terminal.TurnID, payload.TurnID)
	require.Equal(t, terminal.DeliveryStreamID, payload.DeliveryStreamID)
	require.Equal(t, terminal.DeliverySequence, payload.DeliverySequence)
}
