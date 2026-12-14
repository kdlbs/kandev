package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	"github.com/kdlbs/kandev/apps/backend/internal/clarification"
	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/sessions"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest/observer"
)

const externalManagementTestSessionID = "external-management-session"

func TestExternalManagementSessionsRoutesAuthorizeAndProjectSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	task := createExternalManagementTask(t, f, f.workspace, f.workflow, "Session route fixture")
	session := &taskmodels.TaskSession{
		ID: externalManagementTestSessionID, TaskID: task.ID, State: taskmodels.TaskSessionStateRunning,
		Name: "Public session label", IsPrimary: true, AgentExecutionID: "private-execution",
		WorkspacePath: "/private/worktree", ExecutorSnapshot: map[string]any{"api_key": "private-secret"},
		StartedAt: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC),
	}
	require.NoError(t, f.harness.taskRepo.CreateTaskSession(context.Background(), session))

	launcher := &externalSessionLaunchCapture{taskID: task.ID, sessionID: session.ID}
	control := &externalSessionControlCapture{}
	f.handler.SetExternalManagementSessionService(sessions.NewService(
		f.harness.taskSvc, launcher, control, f.harness.taskRepo, nil,
	))
	token, tokenRecord := f.tokenWithGrant(t, selectedSessionManagementGrant(f.workspace))
	base := externalManagementTaskPath(f.workspace, task.ID)

	response := f.do(http.MethodGet, base+"/sessions", token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var listed struct {
		Sessions []map[string]any `json:"sessions"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &listed))
	require.Len(t, listed.Sessions, 1)
	require.Equal(t, session.ID, listed.Sessions[0]["id"])
	require.Equal(t, f.workspace, listed.Sessions[0]["workspace_id"])
	require.NotEmpty(t, listed.Sessions[0]["session_incarnation_id"])
	require.NotContains(t, response.Body.String(), "private-execution")
	require.NotContains(t, response.Body.String(), "/private/worktree")
	require.NotContains(t, response.Body.String(), "private-secret")

	readToken, _ := f.token(t, store.ExternalAgentAccessRead)
	response = f.do(http.MethodGet, base+"/sessions", readToken, "")
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())

	response = f.do(http.MethodPost, base+"/sessions", token, `{"prompt":"start through external API"}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.NotNil(t, launcher.request)
	require.Equal(t, orchestrator.IntentStart, launcher.request.Intent)
	require.Equal(t, task.ID, launcher.request.TaskID)
	require.Equal(t, "start through external API", launcher.request.Prompt)

	incarnationID := session.QueueIncarnationID
	response = f.do(http.MethodPost, base+"/sessions/"+session.ID+"/resume", token,
		`{"session_incarnation_id":"`+incarnationID+`"}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, orchestrator.IntentResume, launcher.request.Intent)
	require.Equal(t, session.ID, launcher.request.SessionID)

	clientMessageID := "b74148ab-8f66-435d-b926-38a6200f964d"
	messageBody := `{"session_incarnation_id":"` + incarnationID + `","client_message_id":"` +
		clientMessageID + `","content":"follow-up","delivery_mode":"queued"}`
	response = f.do(http.MethodPost, base+"/sessions/"+session.ID+"/messages", token, messageBody)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, task.ID, control.followUp.Identity.TaskID)
	require.Equal(t, session.ID, control.followUp.Identity.SessionID)
	require.Equal(t, incarnationID, control.followUp.Identity.SessionIncarnationID)
	require.Equal(t, "follow-up", control.followUp.Content)
	require.Equal(t, "default-user", control.followUp.UserID)
	require.NotContains(t, response.Body.String(), "follow-up")

	response = f.do(http.MethodPost, base+"/sessions/"+session.ID+"/messages", token, messageBody)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"replayed":true`)

	changedMessage := strings.Replace(messageBody, `"content":"follow-up"`, `"content":"changed"`, 1)
	response = f.do(http.MethodPost, base+"/sessions/"+session.ID+"/messages", token, changedMessage)
	require.Equal(t, http.StatusConflict, response.Code, response.Body.String())
	require.NotContains(t, response.Body.String(), "follow-up")

	response = f.do(http.MethodGet, base+"/sessions/"+session.ID+"/messages/"+clientMessageID+
		"?session_incarnation_id="+incarnationID, token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"status":"accepted"`)
	require.NotContains(t, response.Body.String(), "follow-up")

	response = f.do(http.MethodPost, base+"/sessions/"+session.ID+"/stop", token,
		`{"session_incarnation_id":"`+incarnationID+`","expected_turn_id":"turn-1"}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

	_, err := f.harness.db.Exec(`UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?`,
		"successor-incarnation", session.ID)
	require.NoError(t, err)
	response = f.do(http.MethodPost, base+"/sessions/"+session.ID+"/messages", token, messageBody)
	require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
	require.Len(t, control.entries, 1, "stale session identity must fail before queue admission")

	entries := f.logs.FilterMessage("external_agent.session_management").All()
	require.Len(t, entries, 4, "follow-up replay, conflicts, and stale mutations are not admission events")
	assertExternalSessionAudit(t, entries, "startTaskSession", tokenRecord.ID, f.workspace, task.ID,
		session.ID, "", "accepted")
	assertExternalSessionAudit(t, entries, "resumeTaskSession", tokenRecord.ID, f.workspace, task.ID,
		session.ID, "", "accepted")
	assertExternalSessionAudit(t, entries, "sendTaskMessage", tokenRecord.ID, f.workspace, task.ID,
		session.ID, clientMessageID, "accepted")
	assertExternalSessionAudit(t, entries, "stopTaskSession", tokenRecord.ID, f.workspace, task.ID,
		session.ID, "", "accepted")
	for _, entry := range entries {
		encoded, err := json.Marshal(entry.ContextMap())
		require.NoError(t, err)
		require.NotContains(t, string(encoded), "start through external API")
		require.NotContains(t, string(encoded), "follow-up")
	}

	response = f.do(http.MethodGet, "/api/v1/external/capabilities", token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var capabilities externalManagementCapabilities
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &capabilities))
	require.Contains(t, capabilities.Operations.Read, "listTaskSessions")
	require.Contains(t, capabilities.Operations.Read, "listQuestions")
	require.Contains(t, capabilities.Operations.Read, "getTaskMessageReceipt")
	require.Contains(t, capabilities.Operations.Write, "startTaskSession")
	require.Contains(t, capabilities.Operations.Write, "resumeTaskSession")
	require.Contains(t, capabilities.Operations.Write, "sendTaskMessage")
	require.Contains(t, capabilities.Operations.Write, "respondQuestion")

	response = f.do(http.MethodGet, "/api/v1/external/questions", token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"bundles":[]`)
}

func TestExternalManagementSessionsRejectInvalidDeliveryMode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	task := createExternalManagementTask(t, f, f.workspace, f.workflow, "Session delivery mode fixture")
	session := &taskmodels.TaskSession{
		ID: externalManagementTestSessionID, TaskID: task.ID, State: taskmodels.TaskSessionStateRunning,
	}
	require.NoError(t, f.harness.taskRepo.CreateTaskSession(context.Background(), session))
	control := &externalSessionControlCapture{}
	f.handler.SetExternalManagementSessionService(sessions.NewService(
		f.harness.taskSvc, nil, control, f.harness.taskRepo, nil,
	))
	token, _ := f.tokenWithGrant(t, selectedSessionManagementGrant(f.workspace))
	path := externalManagementTaskPath(f.workspace, task.ID) + "/sessions/" + session.ID + "/messages"

	for _, mode := range []string{" " + orchestrator.ExternalFollowUpDeliveryInterrupt + " ", "unsupported"} {
		body := externalManagementJSON(t, map[string]string{
			"session_incarnation_id": session.QueueIncarnationID,
			"client_message_id":      "b74148ab-8f66-435d-b926-38a6200f964d",
			"content":                "Follow-up",
			"delivery_mode":          mode,
			"expected_turn_id":       "turn-1",
		})
		response := f.do(http.MethodPost, path, token, body)
		require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), "invalid delivery_mode")
		require.Empty(t, control.entries)
	}
}

func TestExternalManagementQuestionsUseScopedResolverAndPathFreeResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	task := createExternalManagementTask(t, f, f.workspace, f.workflow, "Question route fixture")
	session := &taskmodels.TaskSession{
		ID: externalManagementTestSessionID, TaskID: task.ID, State: taskmodels.TaskSessionStateWaitingForInput,
		IsPrimary: true,
	}
	require.NoError(t, f.harness.taskRepo.CreateTaskSession(context.Background(), session))
	resolver := &externalSessionResolverCapture{
		taskID: task.ID, sessionID: session.ID, claimed: true,
		resolution: &clarification.Resolution{
			PendingID: "pending-external", TaskID: task.ID, SessionID: session.ID, Status: "answered",
			Response: &clarification.Response{
				PendingID: "pending-external", RespondedAt: time.Date(2026, 12, 6, 10, 30, 0, 0, time.UTC),
				Answers: []clarification.Answer{{QuestionID: "question-1", Attachments: []clarification.AnswerAttachment{{
					AttachmentID: "answer-file", Path: "/private/runtime/path",
				}}}},
			},
		},
	}
	f.handler.SetExternalManagementSessionService(sessions.NewService(
		f.harness.taskSvc, nil, nil, f.harness.taskRepo, resolver,
	))
	token, tokenRecord := f.tokenWithGrant(t, selectedSessionManagementGrant(f.workspace))
	body := `{"answers":[{"question_id":"question-1","selected_options":["option-a"],` +
		`"custom_text":"details","attachments":[{"attachment_id":"answer-file","type":"image"}],` +
		`"annotations":[{"image_id":"diagram","x":1,"y":2,"width":3,"height":4,` +
		`"image_width":100,"image_height":200,"comment":"see this area"}]}]}`
	response := f.do(http.MethodPost,
		"/api/v1/external/workspaces/"+f.workspace+"/questions/pending-external/respond", token, body)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, "pending-external", resolver.pendingID)
	require.Equal(t, "question-1", resolver.outcome.Answers[0].QuestionID)
	require.Equal(t, "details", resolver.outcome.Answers[0].CustomText)
	require.Equal(t, "", resolver.outcome.Answers[0].Attachments[0].Path)
	require.Equal(t, "image", resolver.outcome.Answers[0].Attachments[0].Type)
	require.Equal(t, 1, resolver.outcome.Answers[0].Annotations[0].X)
	require.True(t, resolver.authorized)
	require.Contains(t, response.Body.String(), `"claimed":true`)
	require.NotContains(t, response.Body.String(), "/private/runtime/path")
	require.NotContains(t, response.Body.String(), `"path"`)
	entries := f.logs.FilterMessage("external_agent.session_management").All()
	require.Len(t, entries, 1)
	assertExternalSessionAudit(t, entries, "respondQuestion", tokenRecord.ID, f.workspace, task.ID,
		session.ID, "pending-external", "answered")
	encoded, err := json.Marshal(entries[0].ContextMap())
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "details")
	require.NotContains(t, string(encoded), "see this area")

	resolver.claimed = false
	response = f.do(http.MethodPost,
		"/api/v1/external/workspaces/"+f.workspace+"/questions/pending-external/respond", token, body)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"claimed":false`)
	require.Len(t, f.logs.FilterMessage("external_agent.session_management").All(), 1,
		"a repeated question response is not a new mutation event")

	response = f.do(http.MethodPost,
		"/api/v1/external/workspaces/"+f.other+"/questions/pending-external/respond", token, body)
	require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
	require.NotContains(t, response.Body.String(), "private")
	require.Equal(t, 2, resolver.calls, "a token-excluded workspace must not reach resolution")
}

func assertExternalSessionAudit(
	t *testing.T,
	entries []observer.LoggedEntry,
	operation, tokenID, workspaceID, taskID, sessionID, resourceID, result string,
) {
	t.Helper()
	var matches []map[string]any
	for _, entry := range entries {
		fields := entry.ContextMap()
		if fields["operation"] == operation {
			matches = append(matches, fields)
		}
	}
	require.Len(t, matches, 1, "one audit event for %s", operation)
	fields := matches[0]
	require.Equal(t, "default-user", fields["user_id"])
	require.Equal(t, tokenID, fields["token_id"])
	require.Equal(t, operation, fields["operation"])
	require.Equal(t, result, fields["result"])
	require.Equal(t, workspaceID, fields["workspace_id"])
	require.Equal(t, taskID, fields["task_id"])
	require.Equal(t, sessionID, fields["session_id"])
	if resourceID != "" {
		require.Equal(t, resourceID, fields["resource_id"])
	}
}

func selectedSessionManagementGrant(workspaceIDs ...string) store.ExternalAgentGrant {
	return store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: workspaceIDs},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantSessions},
	}
}

type externalSessionLaunchCapture struct {
	taskID    string
	sessionID string
	request   *orchestrator.LaunchSessionRequest
}

func (l *externalSessionLaunchCapture) LaunchSession(
	_ context.Context, request *orchestrator.LaunchSessionRequest,
) (*orchestrator.LaunchSessionResponse, error) {
	copy := *request
	l.request = &copy
	return &orchestrator.LaunchSessionResponse{
		Success: true, TaskID: l.taskID, SessionID: l.sessionID, State: "running",
	}, nil
}

type externalSessionControlCapture struct {
	followUp orchestrator.ExternalUserFollowUpRequest
	entries  map[string]orchestrator.ExternalUserFollowUpRequest
}

func (c *externalSessionControlCapture) SendExternalUserFollowUp(
	_ context.Context, request orchestrator.ExternalUserFollowUpRequest,
) (*orchestrator.ExternalUserFollowUpResult, error) {
	c.followUp = request
	if c.entries == nil {
		c.entries = make(map[string]orchestrator.ExternalUserFollowUpRequest)
	}
	if prior, ok := c.entries[request.QueueID]; ok {
		if prior.Content != request.Content || prior.DeliveryMode != request.DeliveryMode ||
			prior.ExpectedTurnID != request.ExpectedTurnID {
			return nil, messagequeue.ErrQueueIDConflict
		}
		return &orchestrator.ExternalUserFollowUpResult{QueueEntryID: "queue-entry", Replayed: true}, nil
	}
	c.entries[request.QueueID] = request
	return &orchestrator.ExternalUserFollowUpResult{
		QueueEntryID: "queue-entry", DispatchRequested: true,
	}, nil
}

func (c *externalSessionControlCapture) LookupExternalFollowUp(
	_ context.Context, _ messagequeue.QueueSessionIdentity, queueID string,
) (*orchestrator.ExternalFollowUpStatus, error) {
	_, found := c.entries[queueID]
	return &orchestrator.ExternalFollowUpStatus{Found: found, QueueEntryID: "queue-entry"}, nil
}

func (*externalSessionControlCapture) CancelAuthorizedTurn(context.Context, string, string) error {
	return nil
}

type externalSessionResolverCapture struct {
	taskID     string
	sessionID  string
	resolution *clarification.Resolution
	claimed    bool
	pendingID  string
	outcome    clarification.Outcome
	authorized bool
	calls      int
}

func (r *externalSessionResolverCapture) ResolveBundleWithAuthorizer(
	ctx context.Context,
	pendingID string,
	outcome clarification.Outcome,
	authorizer clarification.BundleResolutionAuthorizer,
) (*clarification.Resolution, bool, error) {
	r.calls++
	r.pendingID = pendingID
	r.outcome = outcome
	if err := authorizer(ctx, r.taskID, r.sessionID); err != nil {
		return nil, false, err
	}
	r.authorized = true
	return r.resolution, r.claimed, nil
}
