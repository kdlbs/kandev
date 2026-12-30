package lifecycle

import (
	"context"
	"sync"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func refusePrompt(fixture *dispatchCompletionFixture, beforeReply func(), details map[string]interface{}) {
	fixture.mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action != "agent.prompt" {
			return fixture.mock.defaultHandler(msg)
		}
		if beforeReply != nil {
			beforeReply()
		}
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "refused", details)
		return response
	}
}

func deferredDetails() map[string]interface{} {
	return map[string]interface{}{"kind": streams.PromptRefusalAdmissionDeferred}
}

func agentReadyCount(t *testing.T, fixture *dispatchCompletionFixture) int {
	t.Helper()
	bus, ok := fixture.manager.eventPublisher.eventBus.(*MockEventBus)
	require.True(t, ok)
	bus.mu.Lock()
	defer bus.mu.Unlock()
	count := 0
	for _, event := range bus.PublishedEvents {
		if event.Type == events.AgentReady {
			count++
		}
	}
	return count
}

func promptOnce(fixture *dispatchCompletionFixture) error {
	_, err := fixture.manager.PromptAgent(context.Background(), fixture.execution.ID, "queued", nil, true)
	return err
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.1
func TestRefusedPromptReleasesOwnershipForAgentStartedCompletion(t *testing.T) {
	for name, maintenance := range map[string]bool{"acp v1 idle": false, "acp v2 idle": true} {
		t.Run(name, func(t *testing.T) {
			fixture := setupDispatchCompletionFixture(t, nil, nil)
			fixture.execution.Status = v1.AgentStatusReady
			refusePrompt(fixture, nil, deferredDetails())
			require.ErrorIs(t, promptOnce(fixture), streams.ErrPromptAdmissionDeferred)
			require.Equal(t, v1.AgentStatusReady, fixture.execution.Status)

			idle := syntheticAsyncIdleEvent("session", "stream", 7)
			if maintenance {
				idle.Data[streams.AgentEventDataMaintenanceOnly] = true
			}
			fixture.manager.handleAgentEvent(fixture.execution, idle)
			require.Equal(t, 1, agentReadyCount(t, fixture))

			fixture.mock.handler = fixture.mock.defaultHandler
			require.NoError(t, promptOnce(fixture))
		})
	}
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.2
func TestRefusedPromptAppliesIdleReportedDuringHandoff(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, nil, nil)
	refusePrompt(fixture, func() {
		fixture.manager.handleAgentEvent(fixture.execution, syntheticAsyncIdleEvent("session", "stream", 7))
	}, deferredDetails())

	require.ErrorIs(t, promptOnce(fixture), streams.ErrPromptAdmissionDeferred)
	require.Eventually(t, func() bool { return agentReadyCount(t, fixture) == 1 },
		time.Second, 5*time.Millisecond)
	require.Never(t, func() bool { return agentReadyCount(t, fixture) > 1 },
		100*time.Millisecond, 10*time.Millisecond)
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.2
func TestRefusedPromptIdleDoesNotCompleteAcceptedPrompt(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, nil, func(f *dispatchCompletionFixture, _ uint64) {
		f.manager.handleAgentEvent(f.execution, syntheticAsyncIdleEvent("session", "stream", 7))
	})

	require.NoError(t, promptOnce(fixture))
	require.Never(t, func() bool { return agentReadyCount(t, fixture) > 0 },
		100*time.Millisecond, 10*time.Millisecond)
	require.True(t, fixture.execution.dispatchedPromptPending.Load())
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.4
func TestRefusedPromptUncertainDeliveryYieldsToProviderIdle(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, nil, nil)
	refusePrompt(fixture, nil, nil)
	require.Error(t, promptOnce(fixture))
	generation := fixture.execution.promptGenerationSnapshot()

	fixture.manager.handleAgentEvent(fixture.execution, syntheticAsyncIdleEvent("session", "stream", 7))

	require.Equal(t, 1, agentReadyCount(t, fixture))
	require.Zero(t, fixture.execution.promptCompletionGeneration,
		"the uncertain prompt keeps its own later completion")
	_, claimed := fixture.manager.claimNumberedPromptCompletion(fixture.execution, &agentctl.AgentEvent{Type: streams.EventTypeComplete, PromptGeneration: generation}, false)
	require.True(t, claimed)
	fixture.execution.promptLifecycleMu.Unlock()
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.5
func TestRefusedPromptLogsUnappliedIdle(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, nil, nil)
	core, logs := observer.New(zapcore.InfoLevel)
	observed, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	// Replace the logger before a prompt starts goroutines that read it.
	fixture.manager.logger = observed
	require.NoError(t, promptOnce(fixture))

	fixture.manager.handleAgentEvent(fixture.execution, syntheticAsyncIdleEvent("session", "stream", 7))

	require.Zero(t, agentReadyCount(t, fixture))
	entries := logs.FilterMessage("provider idle report not applied").All()
	require.Len(t, entries, 1)
	require.Equal(t, uint64(1), entries[0].ContextMap()["dispatched_generation"])
}

// @covers AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.2
func TestRefusedPromptReplayDoesNotReachSuccessor(t *testing.T) {
	for name, completeFirst := range map[string]bool{"during successor handoff": false, "after successor completed": true} {
		t.Run(name, func(t *testing.T) {
			fixture := setupDispatchCompletionFixture(t, nil, nil)
			entered, release := make(chan struct{}), make(chan struct{})
			replayed := func() {
				close(release)
				fixture.manager.wg.Wait()
			}
			fixture.manager.beforeIdleReplay = func() {
				close(entered)
				<-release
			}
			refusePrompt(fixture, func() {
				fixture.manager.handleAgentEvent(fixture.execution, syntheticAsyncIdleEvent("session", "stream", 7))
			}, deferredDetails())
			require.Error(t, promptOnce(fixture))
			<-entered

			fixture.mock.handler = func(msg ws.Message) *ws.Message {
				if msg.Action == "agent.prompt" && !completeFirst {
					replayed()
				}
				return fixture.mock.defaultHandler(msg)
			}
			require.NoError(t, promptOnce(fixture))
			generation := fixture.execution.promptGenerationSnapshot()
			if completeFirst {
				fixture.manager.handleAgentEvent(fixture.execution, agentctl.AgentEvent{
					Type: streams.EventTypeComplete, SessionID: "session", PromptGeneration: generation,
				})
				require.Equal(t, 1, agentReadyCount(t, fixture))
				replayed()
				require.Equal(t, 1, agentReadyCount(t, fixture), "no extra ready")
			} else {
				require.Zero(t, agentReadyCount(t, fixture))
				require.True(t, fixture.execution.dispatchedPromptPending.Load())
			}
			require.Nil(t, fixture.execution.deferredIdle, "the old report must not transfer")
		})
	}
}

// Run with -race: acknowledgement and a fenced idle report share prompt fields.
func TestRefusedPromptInitialAcknowledgementRacesIdle(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, nil, nil)
	for sequence := uint64(1); sequence <= 50; sequence++ {
		generation, err := fixture.manager.executionStore.BeginPrompt(fixture.execution.ID)
		require.NoError(t, err)
		fixture.execution.promptLifecycleMu.Lock()
		fixture.execution.initialPromptPending = true
		fixture.execution.initialPromptReservation = sequence
		fixture.execution.promptLifecycleMu.Unlock()

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			fixture.manager.executionStore.MarkPromptDispatched(fixture.execution.ID, generation)
		}()
		go func() {
			defer wg.Done()
			fixture.manager.handleAgentEvent(fixture.execution, syntheticAsyncIdleEvent("session", "stream", sequence))
		}()
		wg.Wait()
	}
	require.Zero(t, agentReadyCount(t, fixture))
}
