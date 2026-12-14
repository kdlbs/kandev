package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	agentexecutor "github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

// TestRetainedTurnFailureDelegatedContinuationReleasesSettlementFence proves a
// saved-history continuation that delegates to the general failure owner still
// acknowledges the exact retained generation, so successor prompts are admitted
// once the failure is durably settled.
func TestRetainedTurnFailureDelegatedContinuationReleasesSettlementFence(t *testing.T) {
	ctx := context.Background()
	svc, _, data := continuationFailureFixture(t)
	t.Cleanup(svc.cancelAllTransientRetries)
	data.PromptFailureDisposition = streams.PromptFailureDispositionRetainRuntime
	require.True(t, svc.handleTransientFailure(ctx, data), "fixture must own a saved-history continuation")
	require.True(t, svc.activeContinuationFailureOwns(data.SessionID))

	ackManager := installRetainedPromptAckManager(svc, data.AgentExecutionID, data.PromptGeneration)
	svc.handleAgentTurnFailed(ctx, data)

	ackManager.mu.Lock()
	defer ackManager.mu.Unlock()
	require.False(t, ackManager.pending, "the delegated continuation must release the settlement fence")
	require.Equal(t, []retainedPromptAck{{
		executionID: data.AgentExecutionID,
		generation:  data.PromptGeneration,
	}}, ackManager.acks)
}

// TestRetainedTurnFailureDelegatedOfficeFailureReleasesSettlementFence proves
// the Office delegation also acknowledges the retained generation after the
// terminal failure owner settles it.
func TestRetainedTurnFailureDelegatedOfficeFailureReleasesSettlementFence(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t-office-ack", "s-office-ack", "step1")
	task, err := repo.GetTask(ctx, "t-office-ack")
	require.NoError(t, err)
	task.ProjectID = "office-project"
	require.NoError(t, repo.UpdateTask(ctx, task))

	agentManager := &mockAgentManager{repoForExecutionLookup: repo, isAgentRunning: true}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	svc.messageCreator = &mockMessageCreator{}
	svc.beginPromptAttempt("s-office-ack", "execution-office-ack", 7, false)
	ackManager := installRetainedPromptAckManager(svc, "execution-office-ack", 7)

	data := retainedTurnFailureData()
	data.TaskID = "t-office-ack"
	data.SessionID = "s-office-ack"
	data.AgentExecutionID = "execution-office-ack"
	svc.handleAgentTurnFailed(ctx, data)
	waitForDynamicSuccessorWorkers(t, svc)

	ackManager.mu.Lock()
	defer ackManager.mu.Unlock()
	require.False(t, ackManager.pending, "the delegated Office failure must release the settlement fence")
	require.Equal(t, []retainedPromptAck{{
		executionID: "execution-office-ack",
		generation:  7,
	}}, ackManager.acks)
}

// TestRetainedTurnFailureDelegatedAutomationReleasesSettlementFence proves an
// automation-origin failure that delegates to the general failure owner also
// releases the fence before a retained-runtime retry can run.
func TestRetainedTurnFailureDelegatedAutomationReleasesSettlementFence(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedAutomationTask(t, repo, "t-auto-ack", models.TaskOriginAutomationRun, false)
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "s-auto-ack", TaskID: "t-auto-ack", State: models.TaskSessionStateRunning,
		StartedAt: now, UpdatedAt: now,
	}))
	seedExecutorRunning(t, repo, "s-auto-ack", "t-auto-ack", "exec-auto-ack")

	agentManager := &mockAgentManager{isAgentRunning: true}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	t.Cleanup(svc.cancelAllTransientRetries)
	svc.executor = withTestCapabilities(agentexecutor.NewExecutor(
		agentManager, repo, testLogger(), agentexecutor.ExecutorConfig{},
	))
	svc.SetAutomationService(&mockAutomationRunService{})
	svc.beginPromptAttempt("s-auto-ack", "exec-auto-ack", 9, false)
	ackManager := installRetainedPromptAckManager(svc, "exec-auto-ack", 9)

	data := retainedTurnFailureData()
	data.TaskID = "t-auto-ack"
	data.SessionID = "s-auto-ack"
	data.AgentExecutionID = "exec-auto-ack"
	data.PromptGeneration = 9
	data.OutputObserved = false
	data.EffectObserved = false
	data.CapacityContinuation = nil
	svc.handleAgentTurnFailed(ctx, data)

	ackManager.mu.Lock()
	defer ackManager.mu.Unlock()
	require.False(t, ackManager.pending, "the delegated automation failure must release the settlement fence")
	require.Equal(t, []retainedPromptAck{{
		executionID: "exec-auto-ack",
		generation:  9,
	}}, ackManager.acks)
}

// TestRetainedTurnFailureSettlementFailureKeepsFence proves a delegated owner
// that cannot persist its failure does not open successor admission.
func TestRetainedTurnFailureSettlementFailureKeepsFence(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t-office-fail", "s-office-fail", "step1")
	task, err := repo.GetTask(ctx, "t-office-fail")
	require.NoError(t, err)
	task.ProjectID = "office-project"
	require.NoError(t, repo.UpdateTask(ctx, task))

	agentManager := &mockAgentManager{repoForExecutionLookup: repo, isAgentRunning: true}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	svc.messageCreator = &mockMessageCreator{sessionMessageErr: errors.New("message store unavailable")}
	svc.beginPromptAttempt("s-office-fail", "execution-office-fail", 7, false)
	ackManager := installRetainedPromptAckManager(svc, "execution-office-fail", 7)

	data := retainedTurnFailureData()
	data.TaskID = "t-office-fail"
	data.SessionID = "s-office-fail"
	data.AgentExecutionID = "execution-office-fail"
	svc.handleAgentTurnFailed(ctx, data)
	waitForDynamicSuccessorWorkers(t, svc)

	ackManager.mu.Lock()
	defer ackManager.mu.Unlock()
	require.True(t, ackManager.pending,
		"an incomplete delegated settlement must keep the settlement fence closed")
	require.Empty(t, ackManager.acks)
}

func installRetainedPromptAckManager(
	svc *Service,
	executionID string,
	generation uint64,
) *retainedPromptAckAgentManager {
	mock := svc.agentManager.(*mockAgentManager)
	ackManager := &retainedPromptAckAgentManager{
		mockAgentManager:  mock,
		promptLifecycleMu: &sync.Mutex{},
		pending:           true,
	}
	ackManager.currentPromptExecutionID = executionID
	ackManager.currentPromptGeneration.Store(generation)
	svc.agentManager = ackManager
	return ackManager
}
