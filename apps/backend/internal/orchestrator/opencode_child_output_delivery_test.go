package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func openCodeStreamCapabilities() streams.WorkloadCapabilities {
	return streams.WorkloadCapabilities{
		Discovery: "events_only",
		Output:    "stream",
	}
}

func feedOpenCodeChildOutputChunk(
	svc *Service, parentToolCallID, workID, chunk string, offset int64,
) {
	svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
		Data: &lifecycle.AgentStreamEventData{
			Type:             streams.EventTypeBackgroundWorkOutput,
			ParentToolCallID: parentToolCallID,
			BackgroundWorkOutput: &streams.WorkloadOutputChunk{
				SessionID: "session1",
				WorkID:    workID,
				RunID:     workID,
				Chunk:     chunk,
				Offset:    offset,
				Stream:    "stdout",
			},
		},
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-004.1
// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.2
func TestOpenCodeChildOutputDelivery(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-a", TaskSessionID: "session1", TaskID: "task1",
		StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}))
	svc, taskSvc := newOpenCodeChildDeliveryService(t, repo)

	card := openCodeTestCardPayload("Check", "Verify", "explore", "child-a", "work-a", "running")
	card.SetBackgroundWorkCapabilities(openCodeStreamCapabilities())
	runningObs := openCodeTestObservation("Check", "child-a", "work-a", streams.RunStateRunning)
	runningObs.Capabilities = openCodeStreamCapabilities()
	feedOpenCodeChildEvent(svc, "tool_call", "child-a", "", "running", "Check", card, runningObs)

	require.NoError(t, taskSvc.CompleteTurn(ctx, "turn-a"))
	turnsBefore, err := repo.ListTurnsBySession(ctx, "session1")
	require.NoError(t, err)
	messagesBefore := lateDeliverySessionMessageCount(t, repo, "session1")

	feedOpenCodeChildOutputChunk(svc, "child-a", "work-a", "The parser accepts empty input.\n", 0)
	feedOpenCodeChildOutputChunk(svc, "child-a", "work-a", "Checking callers next.", 32)

	doneCard := openCodeTestCardPayload("Check", "Verify", "explore", "child-a", "work-a", "completed")
	doneCard.SetBackgroundWorkCapabilities(openCodeStreamCapabilities())
	doneObs := openCodeTestObservation("Check", "child-a", "work-a", streams.RunStateCompleted)
	doneObs.Capabilities = openCodeStreamCapabilities()
	feedOpenCodeChildEvent(svc, "tool_update", "child-a", "", "complete", "Check", doneCard, doneObs)

	stored, err := repo.GetBackgroundWorkload(ctx, "session1", "work-a")
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, string(streams.RunStateCompleted), stored.State)
	require.Equal(t, "The parser accepts empty input.\nChecking callers next.", stored.Output)
	require.Equal(t, int64(54), stored.OutputOffset)
	require.NotNil(t, stored.FinishedAt)
	require.Equal(t, "turn-a", stored.OriginTurnID)

	caps, ok := streams.DecodeWorkloadCapabilities(stored.Capabilities)
	require.True(t, ok)
	require.Equal(t, "stream", caps.Output)
	require.Equal(t, "events_only", caps.Discovery)

	turnsAfter, err := repo.ListTurnsBySession(ctx, "session1")
	require.NoError(t, err)
	require.Len(t, turnsAfter, len(turnsBefore), "child output must not open a turn")
	require.Equal(t, messagesBefore, lateDeliverySessionMessageCount(t, repo, "session1"),
		"child output must not create a root message")
}
