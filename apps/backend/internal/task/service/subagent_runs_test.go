package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type subagentRunsFixture struct {
	svc       *Service
	eventBus  *MockEventBus
	repo      *sqliterepo.Repository
	taskID    string
	sessionID string
	turnID    string
}

func newSubagentRunsFixture(t *testing.T) *subagentRunsFixture {
	t.Helper()
	svc, eventBus, repo := createTestService(t)
	svc.subagentContexts = repo
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID: "ws-runs", Name: "Runs", OwnerID: "owner-a",
	}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "wf-runs", WorkspaceID: "ws-runs", Name: "Runs",
	}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: "task-runs", WorkspaceID: "ws-runs", WorkflowID: "wf-runs",
		WorkflowStepID: "step-runs", Title: "Runs", State: v1.TaskStateCreated, Priority: "medium",
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-runs", TaskID: "task-runs", State: models.TaskSessionStateRunning,
	}))
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-runs", TaskSessionID: "session-runs", TaskID: "task-runs",
		StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}))
	return &subagentRunsFixture{
		svc: svc, eventBus: eventBus, repo: repo,
		taskID: "task-runs", sessionID: "session-runs", turnID: "turn-runs",
	}
}

func (f *subagentRunsFixture) createCard(t *testing.T, id, toolCallID, title, description, prompt, resultText string) {
	t.Helper()
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	message := &models.Message{
		ID:            id,
		TaskSessionID: f.sessionID,
		TaskID:        f.taskID,
		TurnID:        f.turnID,
		AuthorType:    models.MessageAuthorAgent,
		Type:          models.MessageTypeToolCall,
		Content:       title,
		Metadata: map[string]any{
			"tool_call_id": toolCallID,
			"title":        title,
			"status":       "in_progress",
			"normalized": map[string]any{
				"kind": "subagent_task",
				"subagent_task": map[string]any{
					"description":   description,
					"prompt":        prompt,
					"result_text":   resultText,
					"subagent_type": "task",
					"status":        "running",
				},
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	require.NoError(t, f.repo.CreateMessage(context.Background(), message))
}

func (f *subagentRunsFixture) upsertContext(t *testing.T, sc *models.SubagentContext) {
	t.Helper()
	require.NoError(t, f.repo.UpsertSubagentContext(context.Background(), sc))
}

func subagentStringPtr(value string) *string     { return &value }
func subagentInt64Ptr(value int64) *int64        { return &value }
func subagentTimePtr(value time.Time) *time.Time { return &value }

func TestSubagentRuns(t *testing.T) {
	t.Run("roster returns every unsettled launch and newest settled rows with card enrichment", func(t *testing.T) {
		f := newSubagentRunsFixture(t)
		ctx := context.Background()
		base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

		for index := 0; index <= 100; index++ {
			timestamp := base.Add(time.Duration(index) * time.Minute)
			row := &models.SubagentContext{
				TaskSessionID:    f.sessionID,
				TaskID:           f.taskID,
				TurnID:           subagentStringPtr(f.turnID),
				ToolCallID:       fmt.Sprintf("settled-%03d", index),
				AgentExecutionID: "exec-settled",
				ToolStatus:       subagentStringPtr("completed"),
				Source:           "live",
				ObservedAt:       timestamp,
				SettledAt:        subagentTimePtr(timestamp),
				UpdatedAt:        timestamp,
			}
			if index == 50 {
				row.Model = subagentStringPtr("claude-opus")
				row.TotalTokens = subagentInt64Ptr(1000)
				row.ToolUseCount = subagentInt64Ptr(3)
				row.DurationMs = subagentInt64Ptr(2500)
			}
			f.upsertContext(t, row)
		}

		oldObserved := base.Add(-time.Hour)
		f.createCard(t, "card-running", "tc-running", "Task", "Review auth changes", "Check the token expiry path", "LINE ONE\nLINE TWO")
		f.upsertContext(t, &models.SubagentContext{
			TaskSessionID:    f.sessionID,
			TaskID:           f.taskID,
			TurnID:           subagentStringPtr(f.turnID),
			ToolCallID:       "tc-running",
			AgentExecutionID: "exec-running",
			ToolStatus:       subagentStringPtr("running"),
			Source:           "live",
			ObservedAt:       oldObserved,
			UpdatedAt:        oldObserved,
		})
		f.upsertContext(t, &models.SubagentContext{
			TaskSessionID:    f.sessionID,
			TaskID:           f.taskID,
			TurnID:           subagentStringPtr(f.turnID),
			ToolCallID:       "tc-nested",
			AgentExecutionID: "exec-running",
			ParentToolCallID: subagentStringPtr("tc-running"),
			ToolStatus:       subagentStringPtr("running"),
			Source:           "live",
			ObservedAt:       oldObserved.Add(30 * time.Minute),
			UpdatedAt:        oldObserved.Add(30 * time.Minute),
		})

		oldReuseObserved := base.Add(-2 * time.Hour)
		f.upsertContext(t, &models.SubagentContext{
			TaskSessionID:    f.sessionID,
			TaskID:           f.taskID,
			TurnID:           subagentStringPtr(f.turnID),
			ToolCallID:       "tc-reused",
			AgentExecutionID: "exec-old",
			Model:            subagentStringPtr("old-model"),
			ToolStatus:       subagentStringPtr("completed"),
			Source:           "live",
			ObservedAt:       oldReuseObserved,
			SettledAt:        subagentTimePtr(oldReuseObserved),
			UpdatedAt:        oldReuseObserved,
		})
		newReuseObserved := base.Add(2 * time.Hour)
		f.upsertContext(t, &models.SubagentContext{
			TaskSessionID:    f.sessionID,
			TaskID:           f.taskID,
			TurnID:           subagentStringPtr(f.turnID),
			ToolCallID:       "tc-reused",
			AgentExecutionID: "exec-new",
			Model:            subagentStringPtr("new-model"),
			SubagentType:     subagentStringPtr("new-type"),
			ToolStatus:       subagentStringPtr("running"),
			Source:           "live",
			ObservedAt:       newReuseObserved,
			UpdatedAt:        newReuseObserved,
		})

		bareObserved := base.Add(3 * time.Hour)
		f.upsertContext(t, &models.SubagentContext{
			TaskSessionID:    f.sessionID,
			TaskID:           f.taskID,
			ToolCallID:       "tc-bare",
			AgentExecutionID: "exec-bare",
			Source:           "live",
			ObservedAt:       bareObserved,
			UpdatedAt:        bareObserved,
		})

		require.NoError(t, f.repo.CreateMessage(ctx, &models.Message{
			ID: "nested-child", TaskSessionID: f.sessionID, TaskID: f.taskID, TurnID: f.turnID,
			AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage, Content: "Reading auth.go",
			Metadata: map[string]any{"parent_tool_call_id": "tc-nested"},
		}))

		runs, err := f.svc.ListSubagentRuns(ctx, f.sessionID)
		require.NoError(t, err)
		require.Len(t, runs, 104)

		byCall := make(map[string]SubagentRunDTO, len(runs))
		for _, run := range runs {
			require.NotContains(t, byCall, run.ToolCallID, "duplicate tool_call_id %s", run.ToolCallID)
			byCall[run.ToolCallID] = run
		}
		require.NotContains(t, byCall, "settled-000")
		for index := 1; index <= 100; index++ {
			require.Contains(t, byCall, fmt.Sprintf("settled-%03d", index))
		}
		require.Contains(t, byCall, "tc-running")
		require.Contains(t, byCall, "tc-nested")
		require.Contains(t, byCall, "tc-reused")
		require.Contains(t, byCall, "tc-bare")

		running := byCall["tc-running"]
		require.Equal(t, "Review auth changes", running.Title)
		require.Equal(t, "card-running", running.SourceMessageID)
		require.Equal(t, f.turnID, running.TurnID)
		require.Equal(t, "LINE ONE", running.ResultPreview)
		require.True(t, running.HasDetails)
		require.Nil(t, running.SettledAt)
		require.Nil(t, running.TotalTokens)
		require.Nil(t, running.ToolUseCount)
		require.Nil(t, running.DurationMs)

		nested := byCall["tc-nested"]
		require.Equal(t, "tc-running", nested.ParentToolCallID)
		require.True(t, nested.HasDetails, "child messages alone must make details available")

		reused := byCall["tc-reused"]
		require.Equal(t, "new-model", reused.Model)
		require.Equal(t, "new-type", reused.SubagentType)
		require.Nil(t, reused.SettledAt)

		reported := byCall["settled-050"]
		require.Equal(t, "claude-opus", reported.Model)
		require.NotNil(t, reported.TotalTokens)
		require.Equal(t, int64(1000), *reported.TotalTokens)
		require.NotNil(t, reported.ToolUseCount)
		require.Equal(t, int64(3), *reported.ToolUseCount)
		require.NotNil(t, reported.DurationMs)
		require.Equal(t, int64(2500), *reported.DurationMs)

		bareJSON, err := json.Marshal(byCall["tc-bare"])
		require.NoError(t, err)
		var bare map[string]any
		require.NoError(t, json.Unmarshal(bareJSON, &bare))
		for _, absent := range []string{
			"parent_tool_call_id", "source_message_id", "title", "subagent_type", "model",
			"total_tokens", "tool_use_count", "duration_ms", "agent_id", "child_session_id",
			"tool_status", "agent_status", "settled_at", "result_preview",
		} {
			require.NotContains(t, bare, absent, "absent field %s must stay absent", absent)
		}
		require.Equal(t, false, bare["has_details"])
		require.Equal(t, false, bare["is_async"])
	})

	t.Run("result preview is the first nonempty line limited to 200 characters", func(t *testing.T) {
		f := newSubagentRunsFixture(t)
		longLine := strings.Repeat("好", 205)
		f.createCard(t, "card-long", "tc-long", "Title", "Description", "Prompt", "\n   \n"+longLine+"\nsecond line")
		now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		f.upsertContext(t, &models.SubagentContext{
			TaskSessionID:    f.sessionID,
			TaskID:           f.taskID,
			ToolCallID:       "tc-long",
			AgentExecutionID: "exec-long",
			ToolStatus:       subagentStringPtr("completed"),
			Source:           "live",
			ObservedAt:       now,
			SettledAt:        subagentTimePtr(now),
			UpdatedAt:        now,
		})

		runs, err := f.svc.ListSubagentRuns(context.Background(), f.sessionID)
		require.NoError(t, err)
		require.Len(t, runs, 1)
		require.Len(t, []rune(runs[0].ResultPreview), 200)
		require.Equal(t, string([]rune(longLine)[:200]), runs[0].ResultPreview)
		require.True(t, runs[0].HasDetails)
	})

	t.Run("recording a launch publishes one session event carrying the stored row", func(t *testing.T) {
		f := newSubagentRunsFixture(t)
		f.createCard(t, "card-event", "tc-event", "Task", "Event agent", "Check event", "Found issue\nmore detail")
		f.eventBus.ClearEvents()
		observedAt := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
		toolUseCount := 2
		f.svc.RecordSubagentContext(context.Background(), RecordSubagentContextRequest{
			TaskSessionID: f.sessionID,
			TaskID:        f.taskID,
			TurnID:        f.turnID,
			ToolCallID:    "tc-event",
			ExecutionID:   "exec-event",
			ToolStatus:    "completed",
			Payload: &streams.SubagentTaskPayload{
				Description:    "Event agent",
				Prompt:         "Check event",
				SubagentType:   "explorer",
				AgentID:        "agent-event",
				ChildSessionID: "child-event",
				Model:          "claude-opus",
				Status:         "completed",
				TotalTokens:    321,
				ToolUseCount:   &toolUseCount,
				DurationMs:     77,
				ResultText:     "Found issue\nmore detail",
			},
			ObservedAt: observedAt,
		})

		published := f.eventBus.GetPublishedEvents()
		require.Len(t, published, 1)
		event := published[0]
		require.Equal(t, events.SessionSubagentUpdated, event.Type)
		payload, ok := event.Data.(SubagentRunUpdate)
		require.True(t, ok, "event payload type = %T", event.Data)
		require.Equal(t, f.sessionID, payload.SessionID)
		require.Equal(t, "tc-event", payload.ToolCallID)
		require.Equal(t, "Event agent", payload.Title)
		require.Equal(t, "card-event", payload.SourceMessageID)
		require.Equal(t, "Found issue", payload.ResultPreview)
		require.True(t, payload.HasDetails)
		require.Equal(t, "claude-opus", payload.Model)
		require.Equal(t, "explorer", payload.SubagentType)
		require.Equal(t, "agent-event", payload.AgentID)
		require.Equal(t, "child-event", payload.ChildSessionID)
		require.NotNil(t, payload.TotalTokens)
		require.Equal(t, int64(321), *payload.TotalTokens)
		require.NotNil(t, payload.ToolUseCount)
		require.Equal(t, int64(2), *payload.ToolUseCount)
		require.NotNil(t, payload.DurationMs)
		require.Equal(t, int64(77), *payload.DurationMs)
		require.NotNil(t, payload.SettledAt)
		require.Equal(t, "completed", payload.ToolStatus)

		runs, err := f.svc.ListSubagentRuns(context.Background(), f.sessionID)
		require.NoError(t, err)
		require.Len(t, runs, 1)
		require.Equal(t, payload.SubagentRunDTO, runs[0])
	})

	t.Run("a permission request publishes its agent as waiting until it settles", func(t *testing.T) {
		f := newSubagentRunsFixture(t)
		ctx := context.Background()
		now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
		for _, callID := range []string{"tc-asks", "tc-other"} {
			f.upsertContext(t, &models.SubagentContext{
				TaskSessionID: f.sessionID, TaskID: f.taskID, ToolCallID: callID,
				AgentExecutionID: "exec", ToolStatus: subagentStringPtr("running"),
				Source: "live", ObservedAt: now, UpdatedAt: now,
			})
		}
		published := func() []SubagentRunUpdate {
			var updates []SubagentRunUpdate
			for _, event := range f.eventBus.GetPublishedEvents() {
				if update, ok := event.Data.(SubagentRunUpdate); ok {
					updates = append(updates, update)
				}
			}
			f.eventBus.ClearEvents()
			return updates
		}
		f.eventBus.ClearEvents()

		_, err := f.svc.CreateMessage(ctx, &CreateMessageRequest{
			TaskSessionID: f.sessionID, TaskID: f.taskID, TurnID: f.turnID,
			AuthorType: "agent", Type: string(models.MessageTypePermissionRequest), Content: "Run make test",
			Metadata: map[string]any{
				"parent_tool_call_id": "tc-asks", "request_id": "request-1", "pending_id": "pending-1",
				"permission_presentation": "interactive",
			},
		})
		require.NoError(t, err)
		updates := published()
		require.Len(t, updates, 1)
		require.Equal(t, "tc-asks", updates[0].ToolCallID)
		require.True(t, updates[0].Waiting)
		runs, err := f.svc.ListSubagentRuns(ctx, f.sessionID)
		require.NoError(t, err)
		require.Len(t, runs, 2)
		for _, run := range runs {
			require.Equal(t, run.ToolCallID == "tc-asks", run.Waiting)
		}

		require.NoError(t, f.svc.UpdatePermissionMessage(
			ctx, f.taskID, f.sessionID, "request-1", "pending-1", models.PermissionStatusApproved,
		))
		updates = published()
		require.Len(t, updates, 1)
		require.Equal(t, "tc-asks", updates[0].ToolCallID)
		require.False(t, updates[0].Waiting)

		// A launch approval names the launch itself and has no owning agent.
		_, err = f.svc.CreateMessage(ctx, &CreateMessageRequest{
			TaskSessionID: f.sessionID, TaskID: f.taskID, TurnID: f.turnID,
			AuthorType: "agent", Type: string(models.MessageTypePermissionRequest), Content: "Run subagent",
			Metadata: map[string]any{
				"tool_call_id": "tc-other", "request_id": "request-2", "pending_id": "pending-2",
				"permission_presentation": "interactive",
			},
		})
		require.NoError(t, err)
		updates = published()
		require.Len(t, updates, 1)
		require.Equal(t, "tc-other", updates[0].ToolCallID)
		require.True(t, updates[0].Waiting)
	})

	t.Run("a replayed launch without a status keeps the earlier outcome", func(t *testing.T) {
		f := newSubagentRunsFixture(t)
		now := time.Date(2026, 12, 2, 12, 30, 0, 0, time.UTC)
		settled := now.Add(time.Second)
		f.upsertContext(t, &models.SubagentContext{
			TaskSessionID: f.sessionID, TaskID: f.taskID, ToolCallID: "tc-replayed",
			AgentExecutionID: "exec-first", ToolStatus: subagentStringPtr("completed"),
			Source: "live", ObservedAt: now, UpdatedAt: settled, SettledAt: &settled,
		})
		f.eventBus.ClearEvents()

		f.svc.RecordSubagentContext(context.Background(), RecordSubagentContextRequest{
			TaskSessionID: f.sessionID, TaskID: f.taskID, ToolCallID: "tc-replayed",
			ExecutionID: "exec-resumed",
			Payload:     &streams.SubagentTaskPayload{Description: "Replayed"},
			ObservedAt:  now.Add(time.Minute),
		})

		runs, err := f.svc.ListSubagentRuns(context.Background(), f.sessionID)
		require.NoError(t, err)
		require.Len(t, runs, 1)
		require.Equal(t, "completed", runs[0].ToolStatus)
		published := f.eventBus.GetPublishedEvents()
		require.Len(t, published, 1)
		update, ok := published[0].Data.(SubagentRunUpdate)
		require.True(t, ok, "event payload type = %T", published[0].Data)
		require.Equal(t, "completed", update.ToolStatus)
	})

	t.Run("publish failure leaves the stored row intact", func(t *testing.T) {
		f := newSubagentRunsFixture(t)
		subject := events.BuildSessionSubagentUpdatedSubject(f.sessionID)
		f.eventBus.publishErrors = map[string]error{subject: errors.New("bus down")}
		observedAt := time.Date(2026, 12, 2, 13, 0, 0, 0, time.UTC)
		f.svc.RecordSubagentContext(context.Background(), RecordSubagentContextRequest{
			TaskSessionID: f.sessionID,
			TaskID:        f.taskID,
			ToolCallID:    "tc-bus-fail",
			ExecutionID:   "exec-bus-fail",
			ToolStatus:    "running",
			Payload: &streams.SubagentTaskPayload{
				Description: "Bus fail agent",
				Prompt:      "Still store this",
				Status:      "running",
			},
			ObservedAt: observedAt,
		})
		stored, err := f.repo.GetSubagentContextByCall(context.Background(), f.sessionID, "exec-bus-fail", "tc-bus-fail")
		require.NoError(t, err)
		require.NotNil(t, stored)
		require.Equal(t, "tc-bus-fail", stored.ToolCallID)
		require.Empty(t, f.eventBus.GetPublishedEvents())
	})

	t.Run("both reads refuse a workspace the caller cannot reach", func(t *testing.T) {
		f := newSubagentRunsFixture(t)
		now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		f.upsertContext(t, &models.SubagentContext{
			TaskSessionID:    f.sessionID,
			TaskID:           f.taskID,
			ToolCallID:       "tc-private",
			AgentExecutionID: "exec-private",
			ToolStatus:       subagentStringPtr("running"),
			Source:           "live",
			ObservedAt:       now,
			UpdatedAt:        now,
		})
		f.createCard(t, "card-private", "tc-private", "Task", "Private agent", "Private prompt", "")

		_, err := f.svc.ListSubagentRuns(ctxAs("intruder"), f.sessionID)
		require.ErrorIs(t, err, repoerrors.ErrTaskNotFound)

		_, err = f.svc.ListSubagentMessages(ctxAs("intruder"), SubagentMessagesRequest{
			SessionID: f.sessionID,
			CallID:    "tc-private",
		})
		require.ErrorIs(t, err, repoerrors.ErrTaskNotFound)

		runs, err := f.svc.ListSubagentRuns(ctxAs("owner-a"), f.sessionID)
		require.NoError(t, err)
		require.Len(t, runs, 1)
		page, err := f.svc.ListSubagentMessages(ctxAs("owner-a"), SubagentMessagesRequest{
			SessionID: f.sessionID,
			CallID:    "tc-private",
		})
		require.NoError(t, err)
		require.NotNil(t, page.Card)
		require.Equal(t, "card-private", page.Card.ID)
	})
}
