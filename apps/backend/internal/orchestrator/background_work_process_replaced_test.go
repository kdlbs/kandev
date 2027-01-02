package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
)

type replacementSettlingObserver struct {
	settlingBackgroundWorkObserver
	cutoffs []time.Time
}

func (o *replacementSettlingObserver) SettleBackgroundWorkloadsCreatedBefore(
	_ context.Context, sessionID string, cutoff time.Time,
) ([]streams.WorkloadRunObservation, error) {
	o.cutoffs = append(o.cutoffs, cutoff)
	return []streams.WorkloadRunObservation{{
		SessionID: sessionID,
		WorkID:    "old-subagent",
		Kind:      streams.WorkloadKindSubagent,
		State:     streams.RunStateEnded,
	}}, nil
}

// @covers AC-AGENTS-BACKGROUND-WORK-010.1
func TestAgentProcessReplacedSettlesOnlyEarlierBackgroundWork(t *testing.T) {
	repo := setupTestRepo(t)
	agentManager := &mockAgentManager{
		isAgentRunningFn: func(context.Context, string) bool { return true },
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	observer := &replacementSettlingObserver{}
	svc.SetBackgroundWorkObserver(observer)
	recorded := &recordingEventBus{}
	svc.eventBus = recorded
	release, acquired := svc.tryAcquireSessionLifecycleLock("s1")
	require.True(t, acquired)
	defer release()
	stoppedAt := time.Now().UTC()

	svc.handleAgentProcessReplaced(context.Background(), watcher.AgentEventData{SessionID: "s1", EventTime: stoppedAt})
	svc.handleAgentProcessReplaced(context.Background(), watcher.AgentEventData{SessionID: "s1"})

	require.Equal(t, []time.Time{stoppedAt}, observer.cutoffs)
	require.Empty(t, observer.settledSessions())
	updates := backgroundWorkUpdates(recorded)
	require.Len(t, updates, 1)
	require.Equal(t, "old-subagent", updates[0].WorkID)
}
