package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestLateStreamDisconnectNilExecution(t *testing.T) {
	manager, _ := disconnectTestManager(t)
	err := errors.New("stream closed")
	require.NotPanics(t, func() {
		manager.handleStreamDisconnectWithAttempt(nil, err, 0, "", nil)
		manager.handleStreamDisconnectWithStartupGeneration(nil, err, 0, 1)
	})
}

func TestLateStreamDisconnect(t *testing.T) {
	manager, logs := disconnectTestManager(t)
	eventBus := &MockEventBusWithTracking{}
	manager.eventPublisher = NewEventPublisher(eventBus, manager.logger)
	manager.runningWriter = lateDisconnectFailureWriter{err: errors.New("database unavailable")}
	warnCount := func() int {
		count := 0
		for _, entry := range logs.All() {
			if entry.Level == zapcore.WarnLevel {
				count++
			}
		}
		return count
	}

	retired := &AgentExecution{ID: "execution-retired", SessionID: "session-1", Status: v1.AgentStatusRunning}
	retiredStartup := retired.beginStartupAttempt()
	retired.setSessionInitialized(true)
	require.NoError(t, manager.executionStore.Add(retired))
	manager.executionStore.Remove(retired.ID)

	successor := &AgentExecution{ID: "execution-successor", SessionID: "session-1", Status: v1.AgentStatusReady}
	successor.beginStartupAttempt()
	successor.setSessionInitialized(true)
	require.NoError(t, manager.executionStore.Add(successor))

	for range 2 {
		manager.handleStreamDisconnectWithStartupGeneration(
			retired, errors.New("retired stream closed"), 0, retiredStartup,
		)
	}
	require.Empty(t, eventBus.PublishedEvents, "retired disconnects must not publish failure notifications")
	require.Equal(t, v1.AgentStatusReady, successor.Status, "the successor remains live")
	require.Empty(t, warnCount(), "confirmed removal is benign")

	manager.handleStreamDisconnectWithStartupGeneration(
		successor, errors.New("live stream failed"), 0, successor.startupAttemptSnapshot(),
	)

	require.Equal(t, v1.AgentStatusFailed, successor.Status, "a live disconnect remains actionable")
	require.Len(t, eventBus.PublishedEvents, 1)
	require.Equal(t, events.AgentctlError, eventBus.PublishedEvents[0].Subject)
	persistFailures := logs.FilterMessage("failed to persist executors_running row in lockstep with store").All()
	require.Len(t, persistFailures, 1, "the independent database failure remains visible")
	require.Equal(t, "database unavailable", persistFailures[0].ContextMap()["error"])
	require.Equal(t, 1, warnCount(), "only the live disconnect is a warning")
}

type lateDisconnectFailureWriter struct {
	err error
}

func (w lateDisconnectFailureWriter) UpsertExecutorRunning(context.Context, *models.ExecutorRunning) error {
	return w.err
}

func (lateDisconnectFailureWriter) DeleteExecutorRunningBySessionID(context.Context, string) error {
	return nil
}

func (lateDisconnectFailureWriter) RepairExecutorRunningDead(context.Context, string) error {
	return nil
}
