package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	eventbus "github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

func newOpenCodeChildDeliveryService(t *testing.T, repo *sqliterepo.Repository) (*Service, *taskservice.Service) {
	t.Helper()
	taskSvc := taskservice.NewService(taskservice.Repos{
		Workspaces:       repo,
		Tasks:            repo,
		TaskRepos:        repo,
		Workflows:        repo,
		Messages:         repo,
		Turns:            repo,
		Sessions:         repo,
		GitSnapshots:     repo,
		RepoEntities:     repo,
		Executors:        repo,
		Environments:     repo,
		TaskEnvironments: repo,
		Reviews:          repo,
		SubagentContexts: repo,
		BackgroundWork:   repo,
	}, eventbus.NewMemoryEventBus(testLogger()), testLogger(), taskservice.RepositoryDiscoveryConfig{})
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.turnService = &repoTurnService{repo: repo}
	svc.messageCreator = &lateDeliveryMessageCreator{serviceBackedMessageCreator: newServiceBackedMessageCreator(repo)}
	svc.subagentContexts = &serviceBackedSubagentContextRecorder{svc: taskSvc}
	svc.backgroundWorkObserver = taskSvc
	svc.eventBus = &recordingEventBus{}
	return svc, taskSvc
}

func findSubagentContextByCall(t *testing.T, repo *sqliterepo.Repository, sessionID, toolCallID string) *models.SubagentContext {
	t.Helper()
	contexts, err := repo.ListSubagentContextsBySession(context.Background(), sessionID)
	require.NoError(t, err)
	for _, subagentContext := range contexts {
		if subagentContext.ToolCallID == toolCallID {
			return subagentContext
		}
	}
	return nil
}

func openCodeTestCardPayload(description, prompt, agent, childID, workID, status string) *streams.NormalizedPayload {
	payload := streams.NewSubagentTask(description, prompt, agent)
	payload.SubagentTask().ChildSessionID = childID
	payload.SubagentTask().Status = status
	payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindSubagent, workID, true,
		status == "completed" || status == "failed" || status == "interrupted")
	payload.SetBackgroundWorkRunID(workID)
	payload.SetBackgroundWorkCapabilities(streams.InspectionOnlyWorkloadCapabilities())
	return payload
}

func openCodeTestObservation(description, sourceCallID, workID string, state streams.RunState) *streams.WorkloadRunObservation {
	obs := &streams.WorkloadRunObservation{
		SessionID: "session1", WorkID: workID, RunID: workID,
		Kind: streams.WorkloadKindSubagent, Title: description, State: state,
		SourceCallID: sourceCallID, Capabilities: streams.InspectionOnlyWorkloadCapabilities(),
	}
	if state.IsTerminal() {
		finished := time.Now().UTC()
		obs.FinishedAt = &finished
	}
	return obs
}

func feedOpenCodeChildEvent(
	svc *Service, eventType, toolCallID, parentToolCallID, toolStatus, title string,
	payload *streams.NormalizedPayload, obs *streams.WorkloadRunObservation,
) {
	svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
		Data: &lifecycle.AgentStreamEventData{
			Type: eventType, ToolCallID: toolCallID, ParentToolCallID: parentToolCallID,
			ToolStatus: toolStatus, ToolTitle: title, Normalized: payload, BackgroundWork: obs,
		},
	})
}

func findMessageByToolCall(t *testing.T, repo *sqliterepo.Repository, toolCallID string) *models.Message {
	t.Helper()
	messages, err := repo.ListMessages(context.Background(), "session1")
	require.NoError(t, err)
	for _, message := range messages {
		if message.Metadata["tool_call_id"] == toolCallID {
			return message
		}
	}
	return nil
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.1
// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.2
// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.3
// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-006.4
func TestOpenCodeChildDelivery(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-a", TaskSessionID: "session1", TaskID: "task1",
		StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}))
	svc, taskSvc := newOpenCodeChildDeliveryService(t, repo)

	// Root-level child card during the original prompt turn.
	feedOpenCodeChildEvent(svc, "tool_call", "child-a", "", "running", "Explore",
		openCodeTestCardPayload("Explore", "Inspect", "explore", "child-a", "work-a", "running"),
		openCodeTestObservation("Explore", "child-a", "work-a", streams.RunStateRunning))

	contexts, err := repo.ListSubagentContextsBySession(ctx, "session1")
	require.NoError(t, err)
	require.Len(t, contexts, 1)
	require.Equal(t, "turn-a", *contexts[0].TurnID)
	require.Equal(t, "child-a", *contexts[0].ChildSessionID)
	require.Equal(t, "running", *contexts[0].AgentStatus)
	outerCard := findMessageByToolCall(t, repo, "child-a")
	require.NotNil(t, outerCard)
	require.Equal(t, "turn-a", outerCard.TurnID)
	outerWork, err := repo.GetBackgroundWorkload(ctx, "session1", "work-a")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateRunning), outerWork.State)
	require.Equal(t, "turn-a", outerWork.OriginTurnID)
	require.Equal(t, "child-a", outerWork.SourceCallID)

	// The original turn ends through the task service safety net; the active
	// child card and job stay running instead of being force-completed.
	require.NoError(t, taskSvc.CompleteTurn(ctx, "turn-a"))
	outerCard = findMessageByToolCall(t, repo, "child-a")
	require.NotNil(t, outerCard)
	require.Equal(t, "running", outerCard.Metadata["status"])
	require.Equal(t, "running", outerCard.Metadata["normalized"].(map[string]any)["subagent_task"].(map[string]any)["status"])
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-b", TaskSessionID: "session1", TaskID: "task1",
		StartedAt: now.Add(time.Minute), CreatedAt: now.Add(time.Minute), UpdatedAt: now.Add(time.Minute),
	}))
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "successor-message", TaskSessionID: "session1", TaskID: "task1",
		TurnID: "turn-b", AuthorType: models.MessageAuthorAgent,
		Type: models.MessageTypeMessage, Content: "successor turn",
	}))
	svc.activeTurns.Store("session1", "turn-b")
	session, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	// A nested child card is attributed to the parent card and original turn.
	feedOpenCodeChildEvent(svc, "tool_call", "child-b", "child-a", "running", "Check",
		openCodeTestCardPayload("Check", "Verify", "check", "child-b", "work-b", "running"),
		openCodeTestObservation("Check", "child-b", "work-b", streams.RunStateRunning))

	grandchild := findMessageByToolCall(t, repo, "child-b")
	require.NotNil(t, grandchild)
	require.Equal(t, "turn-a", grandchild.TurnID)
	require.Equal(t, "child-a", grandchild.Metadata["parent_tool_call_id"])
	innerWork, err := repo.GetBackgroundWorkload(ctx, "session1", "work-b")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateRunning), innerWork.State)
	require.Equal(t, "turn-a", innerWork.OriginTurnID)
	contexts, err = repo.ListSubagentContextsBySession(ctx, "session1")
	require.NoError(t, err)
	require.Len(t, contexts, 2)
	innerContext := findSubagentContextByCall(t, repo, "session1", "child-b")
	require.NotNil(t, innerContext)
	require.Equal(t, "turn-a", *innerContext.TurnID)
	require.Equal(t, "child-a", *innerContext.ParentToolCallID)
	require.Equal(t, "child-b", *innerContext.ChildSessionID)

	// Finish the outer child; the nested child still owns active background work.
	feedOpenCodeChildEvent(svc, "tool_update", "child-a", "", "complete", "Explore",
		openCodeTestCardPayload("Explore", "Inspect", "explore", "child-a", "work-a", "completed"),
		openCodeTestObservation("Explore", "child-a", "work-a", streams.RunStateCompleted))

	outerCard = findMessageByToolCall(t, repo, "child-a")
	require.NotNil(t, outerCard)
	require.Equal(t, "complete", outerCard.Metadata["status"])
	outerWork, err = repo.GetBackgroundWorkload(ctx, "session1", "work-a")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateCompleted), outerWork.State)
	require.NotNil(t, outerWork.FinishedAt)
	innerWork, err = repo.GetBackgroundWorkload(ctx, "session1", "work-b")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateRunning), innerWork.State)
	require.Equal(t, 1, svc.ActiveSubagentCount("session1"))

	// Late tool activity from the remaining child stays under its card and turn.
	feedOpenCodeChildEvent(svc, "tool_call", "inner-late-tool", "child-b", "running", "Read file",
		streams.NewReadFile("/workspace/child.txt", 0, 0), nil)
	lateMessage := findMessageByToolCall(t, repo, "inner-late-tool")
	require.NotNil(t, lateMessage)
	require.Equal(t, "turn-a", lateMessage.TurnID)
	require.Equal(t, "child-b", lateMessage.Metadata["parent_tool_call_id"])

	// Interrupting the remaining child settles only its own job and card.
	feedOpenCodeChildEvent(svc, "tool_update", "child-b", "child-a", "cancelled", "Check",
		openCodeTestCardPayload("Check", "Verify", "check", "child-b", "work-b", "interrupted"),
		openCodeTestObservation("Check", "child-b", "work-b", streams.RunStateInterrupted))

	innerCard := findMessageByToolCall(t, repo, "child-b")
	require.NotNil(t, innerCard)
	require.Equal(t, "cancelled", innerCard.Metadata["status"])
	innerWork, err = repo.GetBackgroundWorkload(ctx, "session1", "work-b")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateInterrupted), innerWork.State)
	require.NotNil(t, innerWork.FinishedAt)
	require.Equal(t, 0, svc.ActiveSubagentCount("session1"))
	successor, err := repo.GetMessage(ctx, "successor-message")
	require.NoError(t, err)
	require.Equal(t, "successor turn", successor.Content)
	require.Equal(t, "turn-b", successor.TurnID)

	// A fresh service reads the same persisted card outcomes and jobs.
	freshSvc, _ := newOpenCodeChildDeliveryService(t, repo)
	reloadedOuter := findMessageByToolCall(t, repo, "child-a")
	require.NotNil(t, reloadedOuter)
	require.Equal(t, "complete", reloadedOuter.Metadata["status"])
	reloadedInner := findMessageByToolCall(t, repo, "child-b")
	require.NotNil(t, reloadedInner)
	require.Equal(t, "cancelled", reloadedInner.Metadata["status"])
	require.Equal(t, "turn-a", reloadedInner.TurnID)
	reloadedLate := findMessageByToolCall(t, repo, "inner-late-tool")
	require.NotNil(t, reloadedLate)
	require.Equal(t, "child-b", reloadedLate.Metadata["parent_tool_call_id"])
	require.Equal(t, 0, freshSvc.ActiveSubagentCount("session1"))
	// Duplicate terminal reports cannot revive or create additional records.
	beforeMessages := lateDeliverySessionMessageCount(t, repo, "session1")
	feedOpenCodeChildEvent(freshSvc, "tool_update", "child-b", "child-a", "cancelled", "Check",
		openCodeTestCardPayload("Check", "Verify", "check", "child-b", "work-b", "interrupted"),
		openCodeTestObservation("Check", "child-b", "work-b", streams.RunStateInterrupted))
	require.Equal(t, beforeMessages, lateDeliverySessionMessageCount(t, repo, "session1"))
	stillInner, err := repo.GetBackgroundWorkload(ctx, "session1", "work-b")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateInterrupted), stillInner.State)

	// Failure settles a separate child with the failed outcome.
	failed := openCodeTestCardPayload("Fail", "Fail work", "check", "child-c", "work-c", "failed")
	feedOpenCodeChildEvent(freshSvc, "tool_call", "child-c", "child-a", "error", "Fail",
		failed, openCodeTestObservation("Fail", "child-c", "work-c", streams.RunStateFailed))
	failedWork, err := repo.GetBackgroundWorkload(ctx, "session1", "work-c")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateFailed), failedWork.State)
	require.NotNil(t, failedWork.FinishedAt)
	require.Equal(t, "turn-a", failedWork.OriginTurnID)
	failedMessage := findMessageByToolCall(t, repo, "child-c")
	require.NotNil(t, failedMessage)
	require.Equal(t, "turn-a", failedMessage.TurnID)
	failedContext := findSubagentContextByCall(t, repo, "session1", "child-c")
	require.NotNil(t, failedContext)
	require.Equal(t, "turn-a", *failedContext.TurnID)
	require.Equal(t, "child-a", *failedContext.ParentToolCallID)
}

func feedOpenCodeChildEventWithTurn(
	svc *Service, eventType, toolCallID, parentToolCallID, toolStatus, title, turnID string,
	payload *streams.NormalizedPayload, obs *streams.WorkloadRunObservation,
) {
	svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
		Data: &lifecycle.AgentStreamEventData{
			Type: eventType, ToolCallID: toolCallID, ParentToolCallID: parentToolCallID,
			ToolStatus: toolStatus, ToolTitle: title, TurnID: turnID,
			Normalized: payload, BackgroundWork: obs,
		},
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.4
func TestOpenCodeChildAmbiguousOriginStaysUnset(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-a", TaskSessionID: "session1", TaskID: "task1",
		StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}))
	svc, taskSvc := newOpenCodeChildDeliveryService(t, repo)

	feedOpenCodeChildEvent(svc, "tool_call", "child-a", "", "running", "Explore",
		openCodeTestCardPayload("Explore", "Inspect", "explore", "child-a", "work-a", "running"),
		openCodeTestObservation("Explore", "child-a", "work-a", streams.RunStateRunning))
	require.NoError(t, taskSvc.CompleteTurn(ctx, "turn-a"))
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-b", TaskSessionID: "session1", TaskID: "task1",
		StartedAt: now.Add(time.Minute), CreatedAt: now.Add(time.Minute), UpdatedAt: now.Add(time.Minute),
	}))
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "successor-message", TaskSessionID: "session1", TaskID: "task1",
		TurnID: "turn-b", AuthorType: models.MessageAuthorAgent,
		Type: models.MessageTypeMessage, Content: "successor turn",
	}))
	svc.activeTurns.Store("session1", "turn-b")
	session, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	// An ambiguous call with a missing parent records work without borrowing
	// the active successor turn.
	feedOpenCodeChildEventWithTurn(svc, "tool_call", "child-late", "missing-parent", "running", "Late", "",
		openCodeTestCardPayload("Late", "Review", "explore", "child-late", "work-late", "running"),
		openCodeTestObservation("Late", "child-late", "work-late", streams.RunStateRunning))
	lateWork, err := repo.GetBackgroundWorkload(ctx, "session1", "work-late")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateRunning), lateWork.State)
	require.Empty(t, lateWork.OriginTurnID, "missing parent must not attach to successor")

	// An ambiguous first-seen update also stays unset while remaining inspectable.
	feedOpenCodeChildEventWithTurn(svc, "tool_update", "child-late-update", "missing-parent", "cancelled", "Late update", "",
		openCodeTestCardPayload("Late update", "Review", "explore", "child-late-update", "work-late-update", "interrupted"),
		openCodeTestObservation("Late update", "child-late-update", "work-late-update", streams.RunStateInterrupted))
	lateUpdate, err := repo.GetBackgroundWorkload(ctx, "session1", "work-late-update")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateInterrupted), lateUpdate.State)
	require.NotNil(t, lateUpdate.FinishedAt)
	require.Empty(t, lateUpdate.OriginTurnID, "missing parent update must not attach to successor")

	// A child with a durable parent keeps turn A even when a conflicting frame
	// names successor turn B; its existing row retains its original origin.
	feedOpenCodeChildEvent(svc, "tool_call", "child-b", "child-a", "running", "Check",
		openCodeTestCardPayload("Check", "Verify", "check", "child-b", "work-b", "running"),
		openCodeTestObservation("Check", "child-b", "work-b", streams.RunStateRunning))
	feedOpenCodeChildEventWithTurn(svc, "tool_update", "child-b", "child-a", "cancelled", "Check", "turn-b",
		openCodeTestCardPayload("Check", "Verify", "check", "child-b", "work-b", "interrupted"),
		openCodeTestObservation("Check", "child-b", "work-b", streams.RunStateInterrupted))
	existingWork, err := repo.GetBackgroundWorkload(ctx, "session1", "work-b")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateInterrupted), existingWork.State)
	require.Equal(t, "turn-a", existingWork.OriginTurnID)

	// A first-seen resolved call whose frame conflicts with its durable parent
	// still records the terminal outcome without borrowing turn B.
	feedOpenCodeChildEventWithTurn(svc, "tool_call", "child-new", "child-a", "cancelled", "Check new", "turn-b",
		openCodeTestCardPayload("Check new", "Verify", "check", "child-new", "work-new", "interrupted"),
		openCodeTestObservation("Check new", "child-new", "work-new", streams.RunStateInterrupted))
	newWork, err := repo.GetBackgroundWorkload(ctx, "session1", "work-new")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateInterrupted), newWork.State)
	require.NotNil(t, newWork.FinishedAt)
	require.Empty(t, newWork.OriginTurnID, "conflicting durable parent must not attach to successor")
}

func TestOpenCodeRetiredChildCardAndJobBecomeUnknown(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-a", TaskSessionID: "session1", TaskID: "task1",
		StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}))
	svc, _ := newOpenCodeChildDeliveryService(t, repo)

	feedOpenCodeChildEvent(svc, "tool_call", "child-a", "", "running", "Explore",
		openCodeTestCardPayload("Explore", "Inspect", "explore", "child-a", "work-a", "running"),
		openCodeTestObservation("Explore", "child-a", "work-a", streams.RunStateRunning))
	feedOpenCodeChildEvent(svc, "tool_update", "child-a", "", "unknown", "Explore",
		openCodeTestCardPayload("Explore", "Inspect", "explore", "child-a", "work-a", "unknown"),
		openCodeTestObservation("Explore", "child-a", "work-a", streams.RunStateUnknown))

	card := findMessageByToolCall(t, repo, "child-a")
	require.NotNil(t, card)
	require.Equal(t, "unknown", card.Metadata["status"])
	require.False(t, svc.hasBackgroundTask("session1", "child-a"),
		"retiring a card into Unknown must clear its background hold")
	work, err := repo.GetBackgroundWorkload(ctx, "session1", "work-a")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateUnknown), work.State)
	require.Equal(t, "turn-a", work.OriginTurnID)
	require.Nil(t, work.FinishedAt)
}
