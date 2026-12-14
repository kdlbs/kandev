package orchestrator

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/watcher"
	"github.com/stretchr/testify/require"
)

func TestRetainedCopilotAuthFailureRejectsGrantAndRetiresProcess(t *testing.T) {
	manager := &mockAgentManager{hasCopilotGrant: true}
	svc := createTestServiceWithScheduler(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo(), manager)
	data := watcher.AgentEventData{
		TaskID: "task-1", SessionID: "session-1", AgentExecutionID: "execution-1",
		FailureCode:  string(routingerr.CodeAuthRequired),
		ErrorMessage: "Agent authentication is required.",
	}
	if !svc.prepareCopilotGrantRecovery(context.Background(), data) {
		t.Fatal("managed Copilot auth failure did not start grant recovery")
	}
	require.Equal(t, []string{"execution-1"}, manager.rejectCopilotGrantCalls)
	svc.retireCopilotGrantProcess(data.AgentExecutionID)
	require.Len(t, manager.stopAgentWithReasonArgs, 1)
	require.Equal(t, data.AgentExecutionID, manager.stopAgentWithReasonArgs[0].ExecutionID)
}

func TestRetainedLegacyAuthFailureDoesNotRetireProcess(t *testing.T) {
	manager := &mockAgentManager{}
	svc := createTestServiceWithScheduler(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo(), manager)
	data := watcher.AgentEventData{
		TaskID: "task-1", SessionID: "session-1", AgentExecutionID: "execution-1",
		FailureCode: string(routingerr.CodeAuthRequired),
	}
	if svc.prepareCopilotGrantRecovery(context.Background(), data) {
		t.Fatal("legacy auth failure was treated as a managed Copilot grant")
	}
	require.Empty(t, manager.rejectCopilotGrantCalls)
}
