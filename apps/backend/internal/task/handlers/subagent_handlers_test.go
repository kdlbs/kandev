package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type subagentHandlerFixture struct {
	handler     *TaskHandlers
	router      *gin.Engine
	repo        *sqliterepo.Repository
	workspaceID string
	taskID      string
	sessionID   string
	turnID      string
}

func newSubagentHandlerFixture(t *testing.T) *subagentHandlerFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	database, _ := workflowHandlerTemplate.Open(t)
	repo := sqliterepo.NewWithInitializedDB(database, database, nil)
	log := newTestLogger(t)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, WorkspaceFolders: repo, Workflows: repo,
		Messages: repo, Turns: repo, Sessions: repo, SubagentContexts: repo,
		GitSnapshots: repo, RepoEntities: repo, RepositorySets: repo, BranchPolicies: repo,
		RepositoryCleanup: repo, Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo, ResourceCleanups: repo, Usage: repo, BackgroundWork: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	router := gin.New()
	handler := NewTaskHandlers(svc, nil, repo, nil, log)
	handler.registerHTTP(router)
	f := &subagentHandlerFixture{
		handler:     handler,
		router:      router,
		repo:        repo,
		workspaceID: "ws-subagent-handler",
		taskID:      "task-subagent-handler",
		sessionID:   "session-subagent-handler",
		turnID:      "turn-subagent-handler",
	}
	ctx := context.Background()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID: f.workspaceID, Name: "Subagent handler", OwnerID: "owner-a",
	}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "wf-subagent-handler", WorkspaceID: f.workspaceID, Name: "Flow",
	}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: f.taskID, WorkspaceID: f.workspaceID, WorkflowID: "wf-subagent-handler",
		WorkflowStepID: "step-subagent-handler", Title: "Subagent handler",
		State: v1.TaskStateCreated, Priority: "medium",
	}))
	f.addSession(t, f.sessionID, f.turnID)
	return f
}

func (f *subagentHandlerFixture) addSession(t *testing.T, sessionID, turnID string) {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	require.NoError(t, f.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: f.taskID, State: models.TaskSessionStateRunning,
	}))
	require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
		ID: turnID, TaskSessionID: sessionID, TaskID: f.taskID,
		StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}))
}

func (f *subagentHandlerFixture) createMessage(t *testing.T, message *models.Message) {
	t.Helper()
	require.NoError(t, f.repo.CreateMessage(context.Background(), message))
}

func (f *subagentHandlerFixture) createCard(t *testing.T, id, sessionID, turnID, toolCallID, description, prompt, resultText string, createdAt time.Time) {
	t.Helper()
	f.createMessage(t, &models.Message{
		ID:            id,
		TaskSessionID: sessionID,
		TaskID:        f.taskID,
		TurnID:        turnID,
		AuthorType:    models.MessageAuthorAgent,
		Type:          models.MessageTypeToolCall,
		Content:       toolCallID,
		Metadata: map[string]any{
			"tool_call_id": toolCallID,
			"title":        toolCallID,
			"status":       "in_progress",
			"normalized": map[string]any{
				"kind": "subagent_task",
				"subagent_task": map[string]any{
					"description":   description,
					"prompt":        prompt,
					"result_text":   resultText,
					"subagent_type": "task",
				},
			},
		},
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	})
}

func (f *subagentHandlerFixture) serve(t *testing.T, path string, ctx context.Context) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if ctx != nil {
		req = req.WithContext(ctx)
	}
	recorder := httptest.NewRecorder()
	f.router.ServeHTTP(recorder, req)
	return recorder
}

func TestSubagentRuns(t *testing.T) {
	f := newSubagentHandlerFixture(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	turnID := f.turnID

	for index := 0; index <= 100; index++ {
		timestamp := base.Add(time.Duration(index) * time.Minute)
		settled := timestamp
		require.NoError(t, f.repo.UpsertSubagentContext(ctx, &models.SubagentContext{
			TaskSessionID:    f.sessionID,
			TaskID:           f.taskID,
			TurnID:           &turnID,
			ToolCallID:       fmt.Sprintf("settled-%03d", index),
			AgentExecutionID: "exec-settled",
			ToolStatus:       stringPtrForHandler("completed"),
			Source:           "live",
			ObservedAt:       timestamp,
			SettledAt:        &settled,
			UpdatedAt:        timestamp,
		}))
	}
	oldObserved := base.Add(-time.Hour)
	f.createCard(t, "card-running", f.sessionID, turnID, "tc-running", "Review auth changes", "Check expiry", "LINE ONE\nLINE TWO", base.Add(-2*time.Hour))
	require.NoError(t, f.repo.UpsertSubagentContext(ctx, &models.SubagentContext{
		TaskSessionID:    f.sessionID,
		TaskID:           f.taskID,
		TurnID:           &turnID,
		ToolCallID:       "tc-running",
		AgentExecutionID: "exec-running",
		ToolStatus:       stringPtrForHandler("running"),
		Source:           "live",
		ObservedAt:       oldObserved,
		UpdatedAt:        oldObserved,
	}))
	require.NoError(t, f.repo.UpsertSubagentContext(ctx, &models.SubagentContext{
		TaskSessionID:    f.sessionID,
		TaskID:           f.taskID,
		TurnID:           &turnID,
		ToolCallID:       "tc-nested",
		AgentExecutionID: "exec-running",
		ParentToolCallID: stringPtrForHandler("tc-running"),
		ToolStatus:       stringPtrForHandler("running"),
		Source:           "live",
		ObservedAt:       oldObserved.Add(10 * time.Minute),
		UpdatedAt:        oldObserved.Add(10 * time.Minute),
	}))
	oldReuse := base.Add(-2 * time.Hour)
	require.NoError(t, f.repo.UpsertSubagentContext(ctx, &models.SubagentContext{
		TaskSessionID:    f.sessionID,
		TaskID:           f.taskID,
		TurnID:           &turnID,
		ToolCallID:       "tc-reused",
		AgentExecutionID: "exec-old",
		Model:            stringPtrForHandler("old-model"),
		ToolStatus:       stringPtrForHandler("completed"),
		Source:           "live",
		ObservedAt:       oldReuse,
		SettledAt:        &oldReuse,
		UpdatedAt:        oldReuse,
	}))
	newReuse := base.Add(2 * time.Hour)
	require.NoError(t, f.repo.UpsertSubagentContext(ctx, &models.SubagentContext{
		TaskSessionID:    f.sessionID,
		TaskID:           f.taskID,
		TurnID:           &turnID,
		ToolCallID:       "tc-reused",
		AgentExecutionID: "exec-new",
		Model:            stringPtrForHandler("new-model"),
		ToolStatus:       stringPtrForHandler("running"),
		Source:           "live",
		ObservedAt:       newReuse,
		UpdatedAt:        newReuse,
	}))
	bareObserved := base.Add(3 * time.Hour)
	require.NoError(t, f.repo.UpsertSubagentContext(ctx, &models.SubagentContext{
		TaskSessionID:    f.sessionID,
		TaskID:           f.taskID,
		ToolCallID:       "tc-bare",
		AgentExecutionID: "exec-bare",
		Source:           "live",
		ObservedAt:       bareObserved,
		UpdatedAt:        bareObserved,
	}))

	recorder := f.serve(t, "/api/v1/task-sessions/"+f.sessionID+"/subagents", nil)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var envelope struct {
		Subagents []map[string]any `json:"subagents"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
	require.Len(t, envelope.Subagents, 104)
	byCall := make(map[string]map[string]any, len(envelope.Subagents))
	for _, row := range envelope.Subagents {
		toolCallID, _ := row["tool_call_id"].(string)
		require.NotEmpty(t, toolCallID)
		require.NotContains(t, byCall, toolCallID)
		byCall[toolCallID] = row
	}
	require.NotContains(t, byCall, "settled-000")
	require.Contains(t, byCall, "settled-100")
	require.Contains(t, byCall, "tc-running")
	require.Contains(t, byCall, "tc-nested")
	require.Contains(t, byCall, "tc-reused")
	require.Contains(t, byCall, "tc-bare")

	running := byCall["tc-running"]
	require.Equal(t, "Review auth changes", running["title"])
	require.Equal(t, "card-running", running["source_message_id"])
	require.Equal(t, "LINE ONE", running["result_preview"])
	require.Equal(t, true, running["has_details"])
	reused := byCall["tc-reused"]
	require.Equal(t, "new-model", reused["model"])
	require.NotContains(t, reused, "settled_at")
	bare := byCall["tc-bare"]
	for _, absent := range []string{
		"parent_tool_call_id", "source_message_id", "title", "subagent_type", "model",
		"total_tokens", "tool_use_count", "duration_ms", "agent_id", "child_session_id",
		"tool_status", "agent_status", "settled_at", "result_preview",
	} {
		require.NotContains(t, bare, absent, "absent field %s must stay absent", absent)
	}
	require.Equal(t, false, bare["has_details"])

	ownerCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "owner-a", Role: authn.RoleMember})
	ownerRecorder := f.serve(t, "/api/v1/task-sessions/"+f.sessionID+"/subagents", ownerCtx)
	require.Equal(t, http.StatusOK, ownerRecorder.Code)

	intruderCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "intruder", Role: authn.RoleMember})
	intruderRecorder := f.serve(t, "/api/v1/task-sessions/"+f.sessionID+"/subagents", intruderCtx)
	require.Equal(t, http.StatusNotFound, intruderRecorder.Code)
}

func stringPtrForHandler(value string) *string { return &value }

type subagentMessagesTestResponse struct {
	Card     *v1.Message   `json:"card"`
	Messages []*v1.Message `json:"messages"`
	Total    int           `json:"total"`
	HasMore  bool          `json:"has_more"`
	Cursor   string        `json:"cursor"`
}

func TestSubagentMessages(t *testing.T) {
	f := newSubagentHandlerFixture(t)
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	const (
		callID      = "call-messages"
		otherCallID = "call-other-session"
	)
	otherSession := "session-subagent-other"
	otherTurn := "turn-subagent-other"
	f.addSession(t, otherSession, otherTurn)

	f.createCard(t, "card-messages", f.sessionID, f.turnID, callID, "Review auth", "Check token expiry", "APPROVED", base)
	f.createCard(t, "card-other-session", otherSession, otherTurn, otherCallID, "Foreign agent", "Private prompt", "", base)

	// Unrelated messages and another launch's child in this session.
	f.createMessage(t, &models.Message{
		ID: "unrelated", TaskSessionID: f.sessionID, TaskID: f.taskID, TurnID: f.turnID,
		AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage, Content: "unrelated",
		Metadata: map[string]any{"tool_call_id": "unrelated-call"}, CreatedAt: base.Add(90 * time.Second), UpdatedAt: base.Add(90 * time.Second),
	})
	f.createMessage(t, &models.Message{
		ID: "other-launch-child", TaskSessionID: f.sessionID, TaskID: f.taskID, TurnID: f.turnID,
		AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage, Content: "other launch",
		Metadata: map[string]any{"tool_call_id": "other-launch-child", "parent_tool_call_id": "call-sibling"}, CreatedAt: base.Add(91 * time.Second), UpdatedAt: base.Add(91 * time.Second),
	})

	largeStdout := strings.Repeat("z", 5000)
	for index := 1; index <= 25; index++ {
		id := fmt.Sprintf("child-%02d", index)
		metadata := map[string]any{
			"tool_call_id":        id,
			"parent_tool_call_id": callID,
		}
		messageType := models.MessageTypeToolCall
		if index == 20 {
			messageType = models.MessageTypeToolExecute
			metadata["normalized"] = map[string]any{
				"shell_exec": map[string]any{
					"command": "printf big",
					"output": map[string]any{
						"stdout":    largeStdout,
						"stderr":    "",
						"truncated": false,
					},
				},
			}
		}
		f.createMessage(t, &models.Message{
			ID: id, TaskSessionID: f.sessionID, TaskID: f.taskID, TurnID: f.turnID,
			AuthorType: models.MessageAuthorAgent, Type: messageType, Content: id,
			Metadata: metadata, CreatedAt: base.Add(time.Duration(index) * time.Second), UpdatedAt: base.Add(time.Duration(index) * time.Second),
		})
	}
	f.createMessage(t, &models.Message{
		ID: "foreign-secret-child", TaskSessionID: otherSession, TaskID: f.taskID, TurnID: otherTurn,
		AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolCall, Content: "SECRET-OTHER-SESSION",
		Metadata:  map[string]any{"tool_call_id": "foreign-secret-child", "parent_tool_call_id": otherCallID},
		CreatedAt: base.Add(time.Second), UpdatedAt: base.Add(time.Second),
	})

	basePath := "/api/v1/task-sessions/" + f.sessionID + "/subagents/" + callID + "/messages"
	firstRecorder := f.serve(t, basePath+"?limit=10", nil)
	require.Equal(t, http.StatusOK, firstRecorder.Code, firstRecorder.Body.String())
	var first subagentMessagesTestResponse
	require.NoError(t, json.Unmarshal(firstRecorder.Body.Bytes(), &first))
	require.NotNil(t, first.Card)
	require.Equal(t, "card-messages", first.Card.ID)
	require.Len(t, first.Messages, 10)
	require.Equal(t, 10, first.Total)
	require.True(t, first.HasMore)
	require.Equal(t, "child-16", first.Cursor)
	require.Equal(t, "child-25", first.Messages[0].ID)
	require.Equal(t, "child-16", first.Messages[9].ID)
	for _, message := range first.Messages {
		require.Equal(t, callID, message.Metadata["parent_tool_call_id"])
	}
	var external *v1.Message
	for _, message := range first.Messages {
		if message.ID == "child-20" {
			external = message
		}
	}
	require.NotNil(t, external)
	require.Equal(t, largeStdout, shellStdoutFromDTO(t, external))

	secondRecorder := f.serve(t, basePath+"?limit=10&before=child-16", nil)
	require.Equal(t, http.StatusOK, secondRecorder.Code, secondRecorder.Body.String())
	var second subagentMessagesTestResponse
	require.NoError(t, json.Unmarshal(secondRecorder.Body.Bytes(), &second))
	require.Len(t, second.Messages, 10)
	require.True(t, second.HasMore)
	require.Equal(t, "child-06", second.Cursor)
	require.Equal(t, "child-15", second.Messages[0].ID)
	require.Equal(t, "child-06", second.Messages[9].ID)

	thirdRecorder := f.serve(t, basePath+"?limit=10&before=child-06", nil)
	require.Equal(t, http.StatusOK, thirdRecorder.Code, thirdRecorder.Body.String())
	var third subagentMessagesTestResponse
	require.NoError(t, json.Unmarshal(thirdRecorder.Body.Bytes(), &third))
	require.Len(t, third.Messages, 5)
	require.False(t, third.HasMore)
	require.Equal(t, "child-01", third.Cursor)
	require.Equal(t, "child-05", third.Messages[0].ID)
	require.Equal(t, "child-01", third.Messages[4].ID)

	seen := make(map[string]bool)
	for _, page := range [][]*v1.Message{first.Messages, second.Messages, third.Messages} {
		for _, message := range page {
			require.False(t, seen[message.ID], "duplicate message %s", message.ID)
			seen[message.ID] = true
			require.Equal(t, callID, message.Metadata["parent_tool_call_id"])
		}
	}
	require.Len(t, seen, 25)
	require.NotContains(t, seen, "unrelated")
	require.NotContains(t, seen, "other-launch-child")
	require.NotContains(t, seen, "foreign-secret-child")

	crossSessionPath := "/api/v1/task-sessions/" + f.sessionID + "/subagents/" + otherCallID + "/messages"
	crossSession := f.serve(t, crossSessionPath, nil)
	require.Equal(t, http.StatusNotFound, crossSession.Code)
	require.NotContains(t, crossSession.Body.String(), "SECRET-OTHER-SESSION")

	reverseCrossSession := f.serve(t, "/api/v1/task-sessions/"+otherSession+"/subagents/"+callID+"/messages", nil)
	require.Equal(t, http.StatusNotFound, reverseCrossSession.Code)
	require.NotContains(t, reverseCrossSession.Body.String(), "child-25")

	intruderCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "intruder", Role: authn.RoleMember})
	crossWorkspace := f.serve(t, basePath, intruderCtx)
	require.Equal(t, http.StatusNotFound, crossWorkspace.Code)
	require.NotContains(t, crossWorkspace.Body.String(), "child-25")

	invalidLimit := f.serve(t, basePath+"?limit=0", nil)
	require.Equal(t, http.StatusBadRequest, invalidLimit.Code)
}

func shellStdoutFromDTO(t *testing.T, message *v1.Message) string {
	t.Helper()
	normalized, ok := message.Metadata["normalized"].(map[string]any)
	require.True(t, ok, "normalized metadata missing: %#v", message.Metadata)
	shell, ok := normalized["shell_exec"].(map[string]any)
	require.True(t, ok, "shell_exec metadata missing: %#v", normalized)
	output, ok := shell["output"].(map[string]any)
	require.True(t, ok, "shell_exec output missing: %#v", shell)
	stdout, _ := output["stdout"].(string)
	return stdout
}
