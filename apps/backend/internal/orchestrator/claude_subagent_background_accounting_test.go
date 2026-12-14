package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-003.6
func TestClaudePresentationUpdatesDoNotReopenCompletedBackgroundWork(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
	}{
		{name: "settlement", status: "completed"},
		{name: "resume", status: "running"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const taskID, sessionID, executionID, toolCallID, agentID = "task-claude", "session-claude", "execution-claude", "tool-claude", "agent-claude"
			svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
			launch := attestedSubagentPayload("Review changes", "Review the change", "general-purpose")
			launch.SubagentTask().IsAsync = true
			launch.SubagentTask().AgentID = agentID
			launch.SubagentTask().Status = subagentStatusAsyncLaunched
			launch.SetBackgroundWorkIdentity(streams.BackgroundWorkKindSubagent, agentID, true, false)
			svc.handleAgentStreamEvent(t.Context(), &lifecycle.AgentStreamEventPayload{
				TaskID: taskID, SessionID: sessionID, ExecutionID: executionID,
				Data: &lifecycle.AgentStreamEventData{
					Type: "tool_call", ToolCallID: toolCallID, ToolStatus: "pending", Normalized: launch,
				},
			})
			if got := svc.ActiveSubagentCount(sessionID); got != 1 {
				t.Fatalf("active subagent count after launch = %d, want 1", got)
			}

			svc.handleAgentStreamEvent(t.Context(), &lifecycle.AgentStreamEventPayload{
				TaskID: taskID, SessionID: sessionID, ExecutionID: executionID,
				Data: &lifecycle.AgentStreamEventData{
					Type: streams.EventTypeBackgroundComplete, ToolCallID: agentID,
				},
			})
			if got := svc.ActiveSubagentCount(sessionID); got != 0 {
				t.Fatalf("active subagent count after background completion = %d, want 0", got)
			}

			presentation := launch.Snapshot()
			presentation.SubagentTask().Status = tc.status
			if tc.status == "running" {
				presentation.SubagentTask().ResumeCount = 1
			}
			svc.handleAgentStreamEvent(t.Context(), &lifecycle.AgentStreamEventPayload{
				TaskID: taskID, SessionID: sessionID, ExecutionID: executionID,
				Data: &lifecycle.AgentStreamEventData{
					Type: "tool_update", ToolCallID: toolCallID, ToolStatus: "complete", Normalized: presentation,
				},
			})

			if got := svc.ActiveSubagentCount(sessionID); got != 0 {
				t.Fatalf("active subagent count after %s presentation update = %d, want 0", tc.name, got)
			}
			activity, ok := turnActivityRecord(t, svc, sessionID)
			if !ok {
				t.Fatal("expected the turn activity record to remain available for inspection")
			}
			activity.mu.Lock()
			backgroundCount := len(activity.background)
			activity.mu.Unlock()
			if backgroundCount != 0 {
				t.Fatalf("background entries after %s presentation update = %d, want 0", tc.name, backgroundCount)
			}
		})
	}
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-003.6
func TestClaudePresentationUpdatesRecordNoBackgroundObservation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
	}{
		{name: "settlement", status: "completed"},
		{name: "resume", status: "running"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const taskID, sessionID, executionID, toolCallID, agentID = "task-claude", "session-claude", "execution-claude", "tool-claude", "agent-claude"
			observer := &mockBackgroundWorkObserver{}
			svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
			svc.backgroundWorkObserver = observer
			launch := attestedSubagentPayload("Review changes", "Review the change", "general-purpose")
			launch.SubagentTask().IsAsync = true
			launch.SubagentTask().AgentID = agentID
			launch.SubagentTask().Status = subagentStatusAsyncLaunched
			launch.SetBackgroundWorkIdentity(streams.BackgroundWorkKindSubagent, agentID, true, false)
			svc.handleAgentStreamEvent(t.Context(), &lifecycle.AgentStreamEventPayload{
				TaskID: taskID, SessionID: sessionID, ExecutionID: executionID,
				Data: &lifecycle.AgentStreamEventData{
					Type: "tool_call", ToolCallID: toolCallID, ToolStatus: "pending", Normalized: launch,
				},
			})
			launched := observer.allObservations()
			if len(launched) != 1 {
				t.Fatalf("observations after async launch = %d, want 1", len(launched))
			}
			if launched[0].State != streams.RunStateRunning {
				t.Fatalf("async launch observation state = %q, want %q", launched[0].State, streams.RunStateRunning)
			}

			svc.handleAgentStreamEvent(t.Context(), &lifecycle.AgentStreamEventPayload{
				TaskID: taskID, SessionID: sessionID, ExecutionID: executionID,
				Data: &lifecycle.AgentStreamEventData{
					Type: streams.EventTypeBackgroundComplete, ToolCallID: agentID,
				},
			})
			before := len(observer.allObservations())

			presentation := launch.Snapshot()
			presentation.SubagentTask().Status = tc.status
			if tc.status == "running" {
				presentation.SubagentTask().ResumeCount = 1
			}
			svc.handleAgentStreamEvent(t.Context(), &lifecycle.AgentStreamEventPayload{
				TaskID: taskID, SessionID: sessionID, ExecutionID: executionID,
				Data: &lifecycle.AgentStreamEventData{
					Type: "tool_update", ToolCallID: toolCallID, ToolStatus: "complete", Normalized: presentation,
				},
			})

			if got := len(observer.allObservations()); got != before {
				t.Fatalf("observations after %s presentation update = %d, want %d (no new observation)", tc.name, got, before)
			}
		})
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.2, AC-AGENTS-BACKGROUND-WORK-002.5, AC-AGENTS-SUBAGENT-LIFECYCLE-003.1, AC-AGENTS-SUBAGENT-LIFECYCLE-003.7
func TestClaudeSubagentDurableProjectionSingleRowAndSettlement(t *testing.T) {
	t.Run("async settlement and resume stay on one completed row", func(t *testing.T) {
		const taskID, sessionID, toolCallID, agentID = "task-async", "session-async", "toolu_async", "agent-async"
		svc, repo := newClaudeSubagentDurableService(t, taskID, sessionID)

		feedClaudeSubagentFrame(svc, taskID, sessionID, "tool_call", toolCallID, "pending",
			claudeAsyncSubagentProjectionPayload(toolCallID, "", "", false), nil)
		require.Equal(t, 1, svc.ActiveSubagentCount(sessionID))

		feedClaudeSubagentFrame(svc, taskID, sessionID, "tool_update", toolCallID, "complete",
			claudeAsyncSubagentProjectionPayload(toolCallID, agentID, subagentStatusAsyncLaunched, false), nil)
		running := requireClaudeSubagentRow(t, repo, sessionID, toolCallID)
		require.Equal(t, string(streams.RunStateRunning), running.State)
		require.Equal(t, toolCallID, running.SourceCallID)

		feedClaudeSubagentFrame(svc, taskID, sessionID, "tool_update", toolCallID, "complete",
			claudeAsyncSubagentProjectionPayload(toolCallID, agentID, "completed", false),
			claudeSubagentProjectionObservation(sessionID, toolCallID))
		settled := requireClaudeSubagentRow(t, repo, sessionID, toolCallID)
		require.Equal(t, string(streams.RunStateCompleted), settled.State)
		require.NotNil(t, settled.FinishedAt)
		require.Greater(t, settled.Revision, running.Revision)
		require.Equal(t, 1, svc.ActiveSubagentCount(sessionID),
			"settlement must not mutate in-memory turn activity")

		resumed := claudeAsyncSubagentProjectionPayload(toolCallID, agentID, "running", true)
		feedClaudeSubagentFrame(svc, taskID, sessionID, "tool_update", toolCallID, "complete", resumed, nil)
		feedClaudeSubagentFrame(svc, taskID, sessionID, "tool_update", toolCallID, "complete",
			claudeAsyncSubagentProjectionPayload(toolCallID, agentID, "completed", true), nil)

		resent := requireClaudeSubagentRow(t, repo, sessionID, toolCallID)
		require.Equal(t, settled.Revision, resent.Revision, "resume and re-settlement must not rewrite the row")
		require.Equal(t, settled.FinishedAt, resent.FinishedAt)
		rows, err := repo.ListBackgroundWorkloadsBySession(context.Background(), sessionID)
		require.NoError(t, err)
		require.Len(t, rows, 1, "the async lifecycle must keep exactly one durable row")
	})

	t.Run("foreground completion settles the launch row", func(t *testing.T) {
		const taskID, sessionID, toolCallID, agentID = "task-foreground", "session-foreground", "toolu_foreground", "agent-foreground"
		svc, repo := newClaudeSubagentDurableService(t, taskID, sessionID)

		feedClaudeSubagentFrame(svc, taskID, sessionID, "tool_call", toolCallID, "pending",
			claudeForegroundSubagentProjectionPayload(toolCallID, ""), nil)
		feedClaudeSubagentFrame(svc, taskID, sessionID, "tool_update", toolCallID, "complete",
			claudeForegroundSubagentProjectionPayload(toolCallID, agentID), nil)

		settled := requireClaudeSubagentRow(t, repo, sessionID, toolCallID)
		require.Equal(t, string(streams.RunStateCompleted), settled.State)
		require.NotNil(t, settled.FinishedAt)
		require.Equal(t, toolCallID, settled.SourceCallID)
		require.Equal(t, "Review changes", settled.Title)
	})

	t.Run("settling one sibling leaves the other running", func(t *testing.T) {
		const taskID, sessionID = "task-siblings", "session-siblings"
		svc, repo := newClaudeSubagentDurableService(t, taskID, sessionID)

		for _, toolCallID := range []string{"toolu_first", "toolu_second"} {
			feedClaudeSubagentFrame(svc, taskID, sessionID, "tool_call", toolCallID, "pending",
				claudeAsyncSubagentProjectionPayload(toolCallID, "", "", false), nil)
			feedClaudeSubagentFrame(svc, taskID, sessionID, "tool_update", toolCallID, "complete",
				claudeAsyncSubagentProjectionPayload(toolCallID, toolCallID+"_agent", subagentStatusAsyncLaunched, false), nil)
		}

		feedClaudeSubagentFrame(svc, taskID, sessionID, "tool_update", "toolu_first", "complete",
			claudeAsyncSubagentProjectionPayload("toolu_first", "toolu_first_agent", "completed", false),
			claudeSubagentProjectionObservation(sessionID, "toolu_first"))

		first := requireClaudeSubagentRow(t, repo, sessionID, "toolu_first")
		second := requireClaudeSubagentRow(t, repo, sessionID, "toolu_second")
		require.Equal(t, string(streams.RunStateCompleted), first.State)
		require.NotNil(t, first.FinishedAt)
		require.Equal(t, string(streams.RunStateRunning), second.State)
		require.Nil(t, second.FinishedAt)
	})
}

func newClaudeSubagentDurableService(t *testing.T, taskID, sessionID string) (*Service, *sqliterepo.Repository) {
	t.Helper()
	repo := setupTestRepo(t)
	seedSession(t, repo, taskID, sessionID, "step1")
	taskService := taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.backgroundWorkObserver = taskService
	return svc, repo
}

func feedClaudeSubagentFrame(
	svc *Service,
	taskID, sessionID, eventType, toolCallID, status string,
	payload *streams.NormalizedPayload,
	observation *streams.WorkloadRunObservation,
) {
	svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID,
		Data: &lifecycle.AgentStreamEventData{
			Type:           eventType,
			ToolCallID:     toolCallID,
			ToolStatus:     status,
			Normalized:     payload,
			BackgroundWork: observation,
		},
	})
}

func claudeAsyncSubagentProjectionPayload(
	toolCallID, agentID, status string,
	resumed bool,
) *streams.NormalizedPayload {
	payload := streams.NewSubagentTask("Review changes", "Review the change", "general-purpose")
	subagent := payload.SubagentTask()
	subagent.IsAsync = true
	subagent.AgentID = agentID
	subagent.Status = status
	if resumed {
		subagent.ResumeCount = 1
	}
	payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindSubagent, toolCallID, true, false)
	payload.SetBackgroundWorkCapabilities(streams.InspectionOnlyWorkloadCapabilities())
	return payload
}

func claudeForegroundSubagentProjectionPayload(toolCallID, agentID string) *streams.NormalizedPayload {
	payload := streams.NewSubagentTask("Review changes", "Review the change", "general-purpose")
	payload.SubagentTask().AgentID = agentID
	payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindSubagent, toolCallID, false, false)
	payload.SetBackgroundWorkCapabilities(streams.InspectionOnlyWorkloadCapabilities())
	return payload
}

func claudeSubagentProjectionObservation(sessionID, toolCallID string) *streams.WorkloadRunObservation {
	finishedAt := time.Now().UTC()
	return &streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       toolCallID,
		Kind:         streams.WorkloadKindSubagent,
		Title:        "Review changes",
		State:        streams.RunStateCompleted,
		SourceCallID: toolCallID,
		FinishedAt:   &finishedAt,
		Capabilities: streams.InspectionOnlyWorkloadCapabilities(),
	}
}

func requireClaudeSubagentRow(
	t *testing.T,
	repo *sqliterepo.Repository,
	sessionID, workID string,
) *models.BackgroundWorkload {
	t.Helper()
	row, err := repo.GetBackgroundWorkload(context.Background(), sessionID, workID)
	require.NoError(t, err)
	require.NotNil(t, row)
	return row
}
