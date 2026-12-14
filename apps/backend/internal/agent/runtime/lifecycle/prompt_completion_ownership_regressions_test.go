package lifecycle

import (
	"errors"
	"testing"
	"time"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestUnownedCompletionAfterLocalCancelRelease(t *testing.T) {
	for _, durableSubmission := range []bool{false, true} {
		name := "legacy execution"
		if durableSubmission {
			name = "unresolved durable submission"
		}
		t.Run(name, func(t *testing.T) {
			manager, eventBus := createTestManagerWithTracking()
			execution := createTestExecution("execution", "task", "session")
			execution.Status = v1.AgentStatusRunning
			execution.setSessionInitialized(true)
			require.NoError(t, manager.executionStore.Add(execution))
			generation, err := manager.BeginPrompt(execution.ID)
			require.NoError(t, err)
			execution.Status = v1.AgentStatusReady
			execution.cancelEscalatedPromptGeneration.Store(generation)
			if durableSubmission {
				execution.setDeliverySubmissionID("unresolved-submission")
			}

			accepted := manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
				Type:      streams.EventTypeComplete,
				SessionID: execution.SessionID,
				Data: map[string]any{
					streams.AgentEventDataSyntheticReason: streams.SyntheticReasonAsyncTurnIdle,
				},
			})
			if durableSubmission {
				require.False(t, accepted, "unresolved durable delivery must keep its terminal fence")
				require.Equal(t, v1.AgentStatusReady, execution.Status)
				for _, published := range eventBus.PublishedEvents {
					require.NotEqual(t, events.AgentReady, published.Subject)
				}
				return
			}

			require.True(t, accepted, "the exact locally released generation permits later autonomous work")
			require.Equal(t, v1.AgentStatusReady, execution.Status)
			readyPublished := false
			for _, published := range eventBus.PublishedEvents {
				readyPublished = readyPublished || published.Subject == events.AgentReady
			}
			require.True(t, readyPublished, "the later autonomous completion publishes readiness")
		})
	}
}

func TestInitialPromptFailureRequiresCurrentReservation(t *testing.T) {
	manager, _ := createTestManagerWithTracking()
	execution := createTestExecution("execution", "task", "session")
	execution.Status = v1.AgentStatusRunning
	execution.setSessionInitialized(true)
	require.NoError(t, manager.executionStore.Add(execution))
	oldReservation := execution.reserveInitialPrompt()
	currentReservation := execution.reserveInitialPrompt()

	manager.handleInitialPromptFailure(InitialPromptFailure{
		ExecutionID:              execution.ID,
		SessionID:                execution.SessionID,
		InitialPromptReservation: oldReservation,
		Err:                      errors.New("stale initial failure"),
	})
	require.Equal(t, v1.AgentStatusRunning, execution.Status,
		"a failure from a superseded initial reservation must not fail the execution")

	manager.handleInitialPromptFailure(InitialPromptFailure{
		ExecutionID:              execution.ID,
		SessionID:                execution.SessionID,
		InitialPromptReservation: currentReservation,
		Err:                      errors.New("initial prompt preparation failed"),
	})
	require.Equal(t, v1.AgentStatusFailed, execution.Status,
		"the current pre-admission failure must still settle the initial prompt")
	require.Equal(t, "initial prompt preparation failed", execution.ErrorMessage)
	select {
	case signal := <-execution.promptDoneCh:
		require.True(t, signal.IsError)
	case <-time.After(time.Second):
		t.Fatal("initial prompt failure did not signal startup waiters")
	}
}

func TestUnnumberedCompletionChecksGenerationUnderStoreLock(t *testing.T) {
	manager, _ := createTestManagerWithTracking()
	execution := createTestExecution("execution", "task", "session")
	execution.setSessionInitialized(true)
	require.NoError(t, manager.executionStore.Add(execution))
	generation, err := manager.BeginPrompt(execution.ID)
	require.NoError(t, err)
	execution.promptCompletionGeneration = generation
	execution.Status = v1.AgentStatusReady

	atStoreBoundary := make(chan struct{})
	releaseClaim := make(chan struct{})
	manager.beforeUnnumberedCompletionStoreLock = func() {
		close(atStoreBoundary)
		<-releaseClaim
	}
	completion := make(chan bool, 1)
	go func() {
		completion <- manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
			Type:      streams.EventTypeComplete,
			SessionID: execution.SessionID,
			TurnID:    "native-turn",
		})
	}()
	select {
	case <-atStoreBoundary:
	case <-time.After(time.Second):
		t.Fatal("completion did not reach the store-lock boundary")
	}

	require.NoError(t, manager.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		// Recovery advances the generation under the store lock without taking
		// promptLifecycleMu. This models its ordering against the live callback.
		current.promptGeneration = generation + 1
		current.Status = v1.AgentStatusRunning
	}))
	close(releaseClaim)
	select {
	case accepted := <-completion:
		require.False(t, accepted, "the old generation must not publish readiness")
	case <-time.After(time.Second):
		t.Fatal("completion did not finish after recovery advanced the generation")
	}
	require.Equal(t, v1.AgentStatusRunning, execution.Status,
		"the unowned completion must not set the recovered prompt Ready")
}
