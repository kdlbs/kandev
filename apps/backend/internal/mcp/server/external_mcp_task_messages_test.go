package mcp

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	backendmcp "github.com/kdlbs/kandev/apps/backend/internal/mcp/handlers"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
)

type fakeExternalSessionControl struct {
	mu          sync.Mutex
	sendRequest orchestrator.ExternalUserFollowUpRequest
	sendResult  orchestrator.ExternalUserFollowUpResult
	sendErr     error
	sendCalls   int

	lookupStatus   *orchestrator.ExternalFollowUpStatus
	lookupErr      error
	lookupIdentity messagequeue.QueueSessionIdentity
	lookupQueueID  string

	cancelCalls   int
	cancelSession string
	cancelTurn    string
	cancelErr     error
}

func (f *fakeExternalSessionControl) SendExternalUserFollowUp(
	_ context.Context,
	req orchestrator.ExternalUserFollowUpRequest,
) (*orchestrator.ExternalUserFollowUpResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sendCalls++
	f.sendRequest = req
	result := f.sendResult
	return &result, f.sendErr
}

func (f *fakeExternalSessionControl) LookupExternalFollowUp(
	_ context.Context,
	identity messagequeue.QueueSessionIdentity,
	queueID string,
) (*orchestrator.ExternalFollowUpStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookupIdentity = identity
	f.lookupQueueID = queueID
	status := f.lookupStatus
	return status, f.lookupErr
}

func (f *fakeExternalSessionControl) CancelAuthorizedTurn(_ context.Context, sessionID, turnID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancelCalls++
	f.cancelSession = sessionID
	f.cancelTurn = turnID
	return f.cancelErr
}

type externalTaskMessageFixture struct {
	*externalTaskPriorityFixture
	taskID     string
	sessionID  string
	control    *fakeExternalSessionControl
	dispatcher *ws.Dispatcher
	client     *externalTaskPriorityHTTPClient
}

func newExternalTaskMessageFixture(t *testing.T, identity authn.Identity) *externalTaskMessageFixture {
	t.Helper()
	base := newExternalTaskPriorityFixture(t)
	workspace, workflowID := base.createWorkspace(t, "external-message-workspace", "External messages", identity.UserID)
	ctx := context.Background()
	task := &models.Task{
		ID: "external-message-task", WorkspaceID: workspace.ID, WorkflowID: workflowID,
		WorkflowStepID: "step-1", Title: "External message task", State: "IN_PROGRESS",
	}
	require.NoError(t, base.repository.CreateTask(ctx, task))
	session := &models.TaskSession{
		ID: "external-message-session", TaskID: task.ID, QueueIncarnationID: "external-message-incarnation",
		AgentProfileID: "profile-1", State: models.TaskSessionStateWaitingForInput,
		IsPrimary: true, StartedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	require.NoError(t, base.repository.CreateTaskSession(ctx, session))

	control := &fakeExternalSessionControl{
		sendResult: orchestrator.ExternalUserFollowUpResult{
			QueueEntryID: messagequeue.ExternalQueueAdmissionIDPrefix + "accepted", DispatchRequested: true,
		},
		lookupStatus: &orchestrator.ExternalFollowUpStatus{
			Found: true, QueueEntryID: messagequeue.ExternalQueueAdmissionIDPrefix + "accepted",
		},
	}
	dispatcher := ws.NewDispatcher()
	handlers := backendmcp.NewHandlers(
		base.taskService, nil, nil, nil, nil, base.repository, base.repository, base.eventBus,
		nil, nil, nil, nil, base.logger,
	)
	handlers.SetExternalSessionControl(control)
	handlers.RegisterHandlers(dispatcher)

	fixture := &externalTaskMessageFixture{
		externalTaskPriorityFixture: base, taskID: task.ID, sessionID: session.ID,
		control: control, dispatcher: dispatcher,
	}
	fixture.client = fixture.clientFor(t, identity)
	return fixture
}

func (f *externalTaskMessageFixture) clientFor(t *testing.T, identity authn.Identity) *externalTaskPriorityHTTPClient {
	t.Helper()
	server := NewExternal(NewExternalDispatcherBackendClient(f.dispatcher, f.logger), f.logger, "")
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, identity)
		c.Next()
	})
	server.RegisterBackendRoutes(router)
	transport := httptest.NewServer(router)
	t.Cleanup(transport.Close)
	return newExternalTaskPriorityHTTPClient(t, transport.URL+"/mcp")
}

func (f *externalTaskMessageFixture) call(t *testing.T, name string, args map[string]interface{}) externalTaskPriorityToolResult {
	t.Helper()
	return f.client.callTool(t, name, args)
}

func TestExternalMCPTaskMessages_Continuation(t *testing.T) {
	f := newExternalTaskMessageFixture(t, authn.Identity{UserID: "external-message-user", Role: authn.RoleMember})
	ctx := context.Background()
	require.NoError(t, f.repository.CreateTurn(ctx, &models.Turn{
		ID: "active-turn", TaskID: f.taskID, TaskSessionID: f.sessionID, StartedAt: time.Now().UTC(),
	}))
	base := time.Now().UTC()
	require.NoError(t, f.repository.CreateMessage(ctx, &models.Message{
		ID: "message-1", TaskID: f.taskID, TaskSessionID: f.sessionID, TurnID: "active-turn",
		AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
		Content: "first message", CreatedAt: base,
	}))
	require.NoError(t, f.repository.CreateMessage(ctx, &models.Message{
		ID: "message-2", TaskID: f.taskID, TaskSessionID: f.sessionID, TurnID: "active-turn",
		AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage,
		Content: "second message", CreatedAt: base.Add(time.Second),
	}))

	sessions := f.call(t, "list_task_sessions_kandev", map[string]interface{}{"task_id": f.taskID})
	require.False(t, sessions.isError, sessions.text)
	var sessionList struct {
		Sessions []struct {
			SessionID            string `json:"session_id"`
			SessionIncarnationID string `json:"session_incarnation_id"`
		} `json:"sessions"`
	}
	require.NoError(t, json.Unmarshal([]byte(sessions.text), &sessionList))
	require.Len(t, sessionList.Sessions, 1)
	assert.Equal(t, f.sessionID, sessionList.Sessions[0].SessionID)
	assert.Equal(t, "external-message-incarnation", sessionList.Sessions[0].SessionIncarnationID)

	conversation := f.call(t, "get_task_conversation_kandev", map[string]interface{}{
		"task_id": f.taskID, "session_id": f.sessionID, "include_active_turn": true,
	})
	require.False(t, conversation.isError, conversation.text)
	var history struct {
		ActiveTurnID string `json:"active_turn_id"`
	}
	require.NoError(t, json.Unmarshal([]byte(conversation.text), &history))
	assert.Equal(t, "active-turn", history.ActiveTurnID)

	page := f.call(t, "get_task_conversation_kandev", map[string]interface{}{
		"task_id": f.taskID, "session_id": f.sessionID, "after": "message-1",
	})
	require.False(t, page.isError, page.text)
	var pageResult struct {
		Messages []struct {
			ID         string `json:"id"`
			Content    string `json:"content"`
			AuthorType string `json:"author_type"`
		} `json:"messages"`
		Cursor string `json:"cursor"`
	}
	require.NoError(t, json.Unmarshal([]byte(page.text), &pageResult))
	require.Len(t, pageResult.Messages, 1)
	assert.Equal(t, "message-2", pageResult.Messages[0].ID)
	assert.Equal(t, "second message", pageResult.Messages[0].Content)
	assert.Equal(t, "agent", pageResult.Messages[0].AuthorType)
	assert.Equal(t, "message-2", pageResult.Cursor)

	clientMessageID := "11111111-2222-4333-8444-555555555555"
	sent := f.call(t, "send_task_message_kandev", map[string]interface{}{
		"task_id": f.taskID, "session_id": f.sessionID,
		"session_incarnation_id": "external-message-incarnation",
		"content":                "please continue",
		"client_message_id":      clientMessageID,
	})
	require.False(t, sent.isError, sent.text)
	var sendResult struct {
		Status            string `json:"status"`
		QueueEntryID      string `json:"queue_entry_id"`
		Replayed          bool   `json:"replayed"`
		DispatchRequested bool   `json:"dispatch_requested"`
	}
	require.NoError(t, json.Unmarshal([]byte(sent.text), &sendResult))
	assert.Equal(t, "accepted", sendResult.Status)
	assert.Equal(t, messagequeue.ExternalQueueAdmissionIDPrefix+"accepted", sendResult.QueueEntryID)
	assert.False(t, sendResult.Replayed)
	assert.True(t, sendResult.DispatchRequested)

	f.control.mu.Lock()
	sendRequest := f.control.sendRequest
	f.control.mu.Unlock()
	assert.Equal(t, f.taskID, sendRequest.Identity.TaskID)
	assert.Equal(t, f.sessionID, sendRequest.Identity.SessionID)
	assert.Equal(t, "external-message-incarnation", sendRequest.Identity.SessionIncarnationID)
	assert.Equal(t, "please continue", sendRequest.Content)
	assert.Equal(t, "external-message-user", sendRequest.UserID)
	assert.Equal(t, orchestrator.ExternalFollowUpDeliveryQueued, sendRequest.DeliveryMode)

	status := f.call(t, "get_task_message_status_kandev", map[string]interface{}{
		"task_id": f.taskID, "session_id": f.sessionID,
		"session_incarnation_id": "external-message-incarnation",
		"client_message_id":      clientMessageID,
	})
	require.False(t, status.isError, status.text)
	var statusResult struct {
		Status       string `json:"status"`
		QueueEntryID string `json:"queue_entry_id"`
	}
	require.NoError(t, json.Unmarshal([]byte(status.text), &statusResult))
	assert.Equal(t, "accepted", statusResult.Status)
	assert.Equal(t, messagequeue.ExternalQueueAdmissionIDPrefix+"accepted", statusResult.QueueEntryID)

	f.control.mu.Lock()
	lookupIdentity := f.control.lookupIdentity
	lookupQueueID := f.control.lookupQueueID
	f.control.mu.Unlock()
	assert.Equal(t, sendRequest.Identity, lookupIdentity)
	assert.Equal(t, sendRequest.QueueID, lookupQueueID)
}

func TestExternalMCPTaskMessages_Authorization(t *testing.T) {
	f := newExternalTaskMessageFixture(t, authn.Identity{UserID: "external-message-user", Role: authn.RoleMember})
	id := messagequeue.ExternalQueueAdmissionIDPrefix + "accepted"

	mismatched := f.call(t, "send_task_message_kandev", map[string]interface{}{
		"task_id": "another-task", "session_id": f.sessionID,
		"session_incarnation_id": "external-message-incarnation",
		"content":                "wrong pair",
		"client_message_id":      "11111111-2222-4333-8444-555555555555",
	})
	assert.True(t, mismatched.isError)

	replaced := f.call(t, "send_task_message_kandev", map[string]interface{}{
		"task_id": f.taskID, "session_id": f.sessionID,
		"session_incarnation_id": "old-incarnation",
		"content":                "stale session",
		"client_message_id":      "22222222-2222-4333-8444-555555555555",
	})
	assert.True(t, replaced.isError)

	f.control.mu.Lock()
	assert.Zero(t, f.control.sendCalls, "authorization failures must not reach queue admission")
	f.control.mu.Unlock()

	foreign := f.clientFor(t, authn.Identity{UserID: "foreign-user", Role: authn.RoleGuest})
	denied := foreign.callTool(t, "get_task_message_status_kandev", map[string]interface{}{
		"task_id": f.taskID, "session_id": f.sessionID,
		"session_incarnation_id": "external-message-incarnation",
		"client_message_id":      "11111111-2222-4333-8444-555555555555",
	})
	assert.True(t, denied.isError)
	assert.NotContains(t, denied.text, id)
}

func TestExternalMCPTaskControl_ObservedTurn(t *testing.T) {
	f := newExternalTaskMessageFixture(t, authn.Identity{UserID: "external-message-user", Role: authn.RoleMember})
	result := f.call(t, "stop_task_session_kandev", map[string]interface{}{
		"task_id": f.taskID, "session_id": f.sessionID,
		"session_incarnation_id": "external-message-incarnation",
		"expected_turn_id":       "observed-turn",
	})
	require.False(t, result.isError, result.text)
	var stopped struct {
		Success bool   `json:"success"`
		TurnID  string `json:"turn_id"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.text), &stopped))
	assert.True(t, stopped.Success)
	assert.Equal(t, "observed-turn", stopped.TurnID)
	f.control.mu.Lock()
	assert.Equal(t, 1, f.control.cancelCalls)
	assert.Equal(t, f.sessionID, f.control.cancelSession)
	assert.Equal(t, "observed-turn", f.control.cancelTurn)
	f.control.mu.Unlock()
}

func TestExternalMCPTaskControl_Authorization(t *testing.T) {
	f := newExternalTaskMessageFixture(t, authn.Identity{UserID: "external-message-user", Role: authn.RoleMember})
	mismatched := f.call(t, "stop_task_session_kandev", map[string]interface{}{
		"task_id": "another-task", "session_id": f.sessionID,
		"session_incarnation_id": "external-message-incarnation",
		"expected_turn_id":       "observed-turn",
	})
	assert.True(t, mismatched.isError)

	replaced := f.call(t, "stop_task_session_kandev", map[string]interface{}{
		"task_id": f.taskID, "session_id": f.sessionID,
		"session_incarnation_id": "old-incarnation",
		"expected_turn_id":       "observed-turn",
	})
	assert.True(t, replaced.isError)

	f.control.mu.Lock()
	assert.Zero(t, f.control.cancelCalls, "rejected stops must not reach the orchestrator")
	f.control.mu.Unlock()
}

func TestExternalMCPConversationToolRequiresExternalTransport(t *testing.T) {
	log := newTestLogger(t)
	dispatcher := ws.NewDispatcher()
	handlers := backendmcp.NewHandlers(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, log)
	handlers.SetExternalSessionControl(&fakeExternalSessionControl{})
	handlers.RegisterHandlers(dispatcher)
	resp, err := dispatcher.Dispatch(context.Background(), mustRequest(t, ws.ActionMCPSendTaskMessage, map[string]interface{}{
		"task_id": "task-1", "session_id": "session-1", "session_incarnation_id": "incarnation-1",
		"content": "hello", "client_message_id": "11111111-2222-4333-8444-555555555555",
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	assert.Equal(t, ws.ErrorCodeForbidden, payload.Code)
	assert.Contains(t, payload.Message, "External MCP")
}

func mustRequest(t *testing.T, action string, body map[string]interface{}) *ws.Message {
	t.Helper()
	msg, err := ws.NewRequest("test", action, body)
	require.NoError(t, err)
	return msg
}
