package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/clarification"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

type taskAccessFixture struct {
	task                  *models.Task
	session               *models.TaskSession
	sessions              []*models.TaskSession
	workspaces            []*models.Workspace
	taskWorkspaceErr      error
	workspaceErr          error
	pairErr               error
	promptErr             error
	controlErr            error
	listCalls             int
	getSessionCalls       int
	promptCalls           int
	pairCalls             int
	lastAuthorizedTaskID  string
	lastAuthorizedSession string
	workspaceScopes       []authz.Scope
}

func (f *taskAccessFixture) GetTask(_ context.Context, taskID string) (*models.Task, error) {
	if f.task == nil || f.task.ID != taskID {
		return nil, repoerrors.ErrTaskNotFound
	}
	return f.task, nil
}

func (f *taskAccessFixture) GetTaskSession(_ context.Context, sessionID string) (*models.TaskSession, error) {
	f.getSessionCalls++
	if f.session == nil || f.session.ID != sessionID {
		return nil, models.ErrTaskSessionNotFound
	}
	return f.session, nil
}

func (f *taskAccessFixture) ListTaskSessions(context.Context, string) ([]*models.TaskSession, error) {
	f.listCalls++
	return f.sessions, nil
}

func (f *taskAccessFixture) ListWorkspacesWithAccessErrors(context.Context) ([]*models.Workspace, error) {
	return f.workspaces, nil
}

func (f *taskAccessFixture) AuthorizeTaskWorkspaceScope(_ context.Context, taskID, _ string, scope authz.Scope) error {
	f.lastAuthorizedTaskID = taskID
	f.workspaceScopes = append(f.workspaceScopes, scope)
	return f.taskWorkspaceErr
}

func (f *taskAccessFixture) AuthorizeWorkspaceScope(context.Context, string, authz.Scope) error {
	return f.workspaceErr
}

func (f *taskAccessFixture) AuthorizeTaskSessionAccess(_ context.Context, taskID, sessionID string) error {
	f.pairCalls++
	f.lastAuthorizedTaskID = taskID
	f.lastAuthorizedSession = sessionID
	return f.pairErr
}

func (f *taskAccessFixture) AuthorizeTaskSessionPromptAccess(_ context.Context, taskID, sessionID string) error {
	f.promptCalls++
	f.lastAuthorizedTaskID = taskID
	f.lastAuthorizedSession = sessionID
	return f.promptErr
}

func (f *taskAccessFixture) AuthorizeSessionScope(context.Context, string, authz.Scope) error {
	return f.controlErr
}

type sessionControlFixture struct {
	followUpRequest orchestrator.ExternalUserFollowUpRequest
	followUpResult  *orchestrator.ExternalUserFollowUpResult
	receipt         *orchestrator.ExternalFollowUpStatus
	receiptIdentity messagequeue.QueueSessionIdentity
	receiptQueueID  string
	cancelCalls     int
}

func (f *sessionControlFixture) SendExternalUserFollowUp(_ context.Context, request orchestrator.ExternalUserFollowUpRequest) (*orchestrator.ExternalUserFollowUpResult, error) {
	f.followUpRequest = request
	return f.followUpResult, nil
}

func (f *sessionControlFixture) LookupExternalFollowUp(_ context.Context, identity messagequeue.QueueSessionIdentity, queueID string) (*orchestrator.ExternalFollowUpStatus, error) {
	f.receiptIdentity = identity
	f.receiptQueueID = queueID
	return f.receipt, nil
}

func (f *sessionControlFixture) CancelAuthorizedTurn(context.Context, string, string) error {
	f.cancelCalls++
	return nil
}

type questionBundlesFixture struct {
	opts      models.ListClarificationBundlesOptions
	page      *models.ClarificationBundlePage
	messages  map[string][]*models.Message
	listCalls int
}

func (f *questionBundlesFixture) ListUnresolvedClarificationBundles(_ context.Context, opts models.ListClarificationBundlesOptions) (*models.ClarificationBundlePage, error) {
	f.listCalls++
	f.opts = opts
	return f.page, nil
}

func (f *questionBundlesFixture) FindMessagesByPendingID(_ context.Context, pendingID string) ([]*models.Message, error) {
	return f.messages[pendingID], nil
}

type bundleResolverFixture struct {
	taskID       string
	sessionID    string
	resolveCalls int
}

func (f *bundleResolverFixture) ResolveBundleWithAuthorizer(
	ctx context.Context,
	_ string,
	_ clarification.Outcome,
	authorizer clarification.BundleResolutionAuthorizer,
) (*clarification.Resolution, bool, error) {
	f.resolveCalls++
	if err := authorizer(ctx, f.taskID, f.sessionID); err != nil {
		return nil, false, err
	}
	return &clarification.Resolution{TaskID: f.taskID, SessionID: f.sessionID}, true, nil
}

type launchFixture struct {
	request  *orchestrator.LaunchSessionRequest
	response *orchestrator.LaunchSessionResponse
}

func (f *launchFixture) LaunchSession(_ context.Context, request *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
	f.request = request
	return f.response, nil
}

func externalCaller(identity authn.Identity, workspaceIDs []string, grants ...string) Caller {
	return Caller{
		Identity: identity,
		Binding: authn.ExternalAgentBinding{
			TokenID: identity.TokenID, WorkspaceMode: authn.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs: workspaceIDs, Access: "manage", ManagementGrants: grants,
		},
	}
}

func externalContext(identity authn.Identity) context.Context {
	return authn.WithIdentity(context.Background(), identity)
}

func externalSessionFixture(incarnation string) *models.TaskSession {
	return &models.TaskSession{
		ID: "session-a", TaskID: "task-a", QueueIncarnationID: incarnation,
		Name: "Build", State: models.TaskSessionStateRunning,
		AgentProfileID: "profile-a", AgentExecutionID: "secret-execution",
		WorkspacePath: "/private/worktree", IsPrimary: true,
		StartedAt: time.Unix(1_700_000_000, 0).UTC(), UpdatedAt: time.Unix(1_700_000_100, 0).UTC(),
	}
}

func TestListSessionsRequiresIssuedSessionGrant(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	ctx := authn.WithIdentity(context.Background(), identity)
	tasks := &taskAccessFixture{}
	api := NewService(tasks, nil, nil, nil, nil)
	caller := Caller{
		Identity: identity,
		Binding: authn.ExternalAgentBinding{
			TokenID: "token-a", WorkspaceMode: authn.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs: []string{"ws-a"}, Access: "manage",
		},
	}

	_, err := api.ListSessions(ctx, caller, "ws-a", "task-a")
	if !errors.Is(err, taskservice.ErrForbidden) {
		t.Fatalf("list sessions error = %v, want missing management grant denial", err)
	}
	if tasks.listCalls != 0 {
		t.Fatalf("session list calls = %d, want no list before grant admission", tasks.listCalls)
	}
}

func TestListSessionsProjectsOnlyPublicIdentity(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	tasks := &taskAccessFixture{sessions: []*models.TaskSession{externalSessionFixture("inc-a")}}
	api := NewService(tasks, nil, nil, nil, nil)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")

	sessions, err := api.ListSessions(externalContext(identity), caller, "ws-a", "task-a")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0].SessionIncarnationID != "inc-a" {
		t.Fatalf("sessions = %+v, want the current session incarnation", sessions)
	}
	encoded, err := json.Marshal(sessions[0])
	if err != nil {
		t.Fatalf("marshal public session: %v", err)
	}
	if strings.Contains(string(encoded), "secret-execution") || strings.Contains(string(encoded), "/private/worktree") {
		t.Fatalf("public session leaked native execution data: %s", encoded)
	}
}

func TestStopSessionRejectsReplacedIncarnationBeforeCancellation(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	tasks := &taskAccessFixture{session: externalSessionFixture("inc-current")}
	control := &sessionControlFixture{}
	api := NewService(tasks, nil, control, nil, nil)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")

	err := api.StopSession(externalContext(identity), caller, "ws-a", "task-a", "session-a", "inc-old", "turn-a")
	if !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("stop stale incarnation error = %v, want not found", err)
	}
	if control.cancelCalls != 0 {
		t.Fatalf("cancel calls = %d, want stale session rejected before cancellation", control.cancelCalls)
	}
}

func TestSendFollowUpUsesNativeDurableAdmissionIdentity(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	control := &sessionControlFixture{followUpResult: &orchestrator.ExternalUserFollowUpResult{
		QueueEntryID: "queue-accepted", Replayed: true,
	}}
	tasks := &taskAccessFixture{session: externalSessionFixture("inc-a")}
	api := NewService(tasks, nil, control, nil, nil)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")
	request := FollowUpRequest{
		ClientMessageID: "b9ca38b2-7f6f-4f3a-a16f-407441a98308",
		Content:         "  continue the task  ",
	}

	result, err := api.SendFollowUp(externalContext(identity), caller, "ws-a", "task-a", "session-a", "inc-a", request)
	if err != nil {
		t.Fatalf("send follow-up: %v", err)
	}
	wantIdentity := messagequeue.QueueSessionIdentity{TaskID: "task-a", SessionID: "session-a", SessionIncarnationID: "inc-a"}
	if control.followUpRequest.Identity != wantIdentity || control.followUpRequest.UserID != identity.UserID {
		t.Fatalf("native follow-up identity = %+v, user=%q", control.followUpRequest.Identity, control.followUpRequest.UserID)
	}
	if control.followUpRequest.Content != "continue the task" || !result.Replayed || result.QueueEntryID != "queue-accepted" {
		t.Fatalf("admission = %+v, native request content = %q", result, control.followUpRequest.Content)
	}
	wantQueueID := externalQueueAdmissionID(identity.UserID, wantIdentity, request.ClientMessageID)
	if control.followUpRequest.QueueID != wantQueueID {
		t.Fatalf("queue admission ID = %q, want stable caller receipt ID %q", control.followUpRequest.QueueID, wantQueueID)
	}
	if control.followUpRequest.QueueID != "mcp-ext:8bf9fdb763913e581cf7ba74154d4a6a848823dbf8f04679641bd6d1618dbf1f" {
		t.Fatalf("queue admission ID = %q, want the native MCP shared receipt namespace", control.followUpRequest.QueueID)
	}
}

func TestSendFollowUpInterruptRequiresSessionControl(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	control := &sessionControlFixture{}
	tasks := &taskAccessFixture{session: externalSessionFixture("inc-a"), controlErr: taskservice.ErrForbidden}
	api := NewService(tasks, nil, control, nil, nil)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")

	for _, mode := range []string{
		orchestrator.ExternalFollowUpDeliveryInterrupt,
		" " + orchestrator.ExternalFollowUpDeliveryInterrupt + " ",
	} {
		request := FollowUpRequest{
			ClientMessageID: "b9ca38b2-7f6f-4f3a-a16f-407441a98308",
			Content:         "Follow-up",
			DeliveryMode:    mode,
			ExpectedTurnID:  "turn-a",
		}
		_, err := api.SendFollowUp(externalContext(identity), caller, "ws-a", "task-a", "session-a", "inc-a", request)
		if !errors.Is(err, taskservice.ErrForbidden) || control.followUpRequest.Identity.SessionID != "" {
			t.Fatalf("delivery_mode %q: want session control required before admission, got %v", mode, err)
		}
	}
}

func TestGetFollowUpReceiptUsesSameCallerAndSessionIdentity(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	control := &sessionControlFixture{receipt: &orchestrator.ExternalFollowUpStatus{
		Found: true, QueueEntryID: "queue-recorded",
	}}
	tasks := &taskAccessFixture{session: externalSessionFixture("inc-a")}
	api := NewService(tasks, nil, control, nil, nil)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")
	clientMessageID := "b9ca38b2-7f6f-4f3a-a16f-407441a98308"

	receipt, err := api.GetFollowUpReceipt(externalContext(identity), caller,
		"ws-a", "task-a", "session-a", "inc-a", clientMessageID)
	if err != nil {
		t.Fatalf("get follow-up receipt: %v", err)
	}
	if receipt.Status != "accepted" || receipt.QueueEntryID != "queue-recorded" || receipt.ClientMessageID != clientMessageID {
		t.Fatalf("receipt = %+v, want the existing durable admission", receipt)
	}
	wantIdentity := messagequeue.QueueSessionIdentity{TaskID: "task-a", SessionID: "session-a", SessionIncarnationID: "inc-a"}
	if control.receiptIdentity != wantIdentity || control.receiptQueueID != "mcp-ext:8bf9fdb763913e581cf7ba74154d4a6a848823dbf8f04679641bd6d1618dbf1f" {
		t.Fatalf("receipt lookup = identity %+v, queue ID %q, want the shared durable receipt identity", control.receiptIdentity, control.receiptQueueID)
	}
}

func TestStartSessionUsesOrchestratorAdmissionAndPromptScope(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	tasks := &taskAccessFixture{session: externalSessionFixture("inc-a")}
	launcher := &launchFixture{response: &orchestrator.LaunchSessionResponse{
		Success: true, TaskID: "task-a", SessionID: "session-a", State: "RUNNING",
	}}
	api := NewService(tasks, launcher, nil, nil, nil)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")

	result, err := api.StartSession(externalContext(identity), caller, "ws-a", "task-a", "initial prompt")
	if err != nil {
		t.Fatalf("start session: %v", err)
	}
	if launcher.request == nil || launcher.request.Intent != orchestrator.IntentStart || launcher.request.Prompt != "initial prompt" {
		t.Fatalf("launch request = %+v, want normal start intent and prompt", launcher.request)
	}
	if !result.Success || result.Session == nil || result.Session.SessionIncarnationID != "inc-a" {
		t.Fatalf("start result = %+v, want projected session identity", result)
	}
	foundPromptScope := false
	for _, scope := range tasks.workspaceScopes {
		if scope == authz.ScopeSessionPrompt {
			foundPromptScope = true
		}
	}
	if !foundPromptScope {
		t.Fatalf("workspace scopes = %v, want session.prompt before launch", tasks.workspaceScopes)
	}
}

func TestResumeSessionUsesExactIncarnationAndNormalLaunchIntent(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	tasks := &taskAccessFixture{session: externalSessionFixture("inc-a")}
	launcher := &launchFixture{response: &orchestrator.LaunchSessionResponse{
		Success: true, TaskID: "task-a", SessionID: "session-a", State: "RUNNING",
	}}
	api := NewService(tasks, launcher, nil, nil, nil)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")

	_, err := api.ResumeSession(externalContext(identity), caller, "ws-a", "task-a", "session-a", "inc-a")
	if err != nil {
		t.Fatalf("resume session: %v", err)
	}
	if launcher.request == nil || launcher.request.Intent != orchestrator.IntentResume || launcher.request.SessionID != "session-a" {
		t.Fatalf("launch request = %+v, want resume for admitted session", launcher.request)
	}
}

func TestRespondQuestionChecksStoredOwnershipBeforeGrantAndPrompt(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	resolver := &bundleResolverFixture{taskID: "stored-task", sessionID: "stored-session"}
	tasks := &taskAccessFixture{pairErr: repoerrors.ErrTaskNotFound}
	api := NewService(tasks, nil, nil, nil, resolver)
	caller := externalCaller(identity, []string{"ws-a"})

	_, claimed, err := api.RespondQuestion(externalContext(identity), caller, "ws-a", "pending-a", clarification.Outcome{})
	if claimed {
		t.Fatal("wrong stored task/session pairing reported a claimed question")
	}
	if !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("stored ownership error = %v, want not found before grant denial", err)
	}
	if tasks.lastAuthorizedTaskID != "stored-task" || tasks.lastAuthorizedSession != "stored-session" {
		t.Fatalf("authorizer saw route identity (%q, %q), want stored identity", tasks.lastAuthorizedTaskID, tasks.lastAuthorizedSession)
	}
	if tasks.promptCalls != 0 {
		t.Fatalf("prompt checks = %d, want no prompt check for a mismatched bundle", tasks.promptCalls)
	}
}

func TestRespondQuestionUsesCurrentPromptPermissionInResolverAdmission(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	resolver := &bundleResolverFixture{taskID: "stored-task", sessionID: "stored-session"}
	tasks := &taskAccessFixture{promptErr: taskservice.ErrForbidden}
	api := NewService(tasks, nil, nil, nil, resolver)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")

	_, claimed, err := api.RespondQuestion(externalContext(identity), caller, "ws-a", "pending-a", clarification.Outcome{})
	if claimed {
		t.Fatal("prompt-denied response reported a claimed question")
	}
	if !errors.Is(err, taskservice.ErrForbidden) || tasks.promptCalls != 1 {
		t.Fatalf("resolver admission error = %v, prompt checks=%d, want current prompt denial", err, tasks.promptCalls)
	}
}

func TestListQuestionsFiltersWorkspaceReachBeforePaging(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	createdAt := time.Unix(1_700_000_000, 0).UTC()
	query := &questionBundlesFixture{
		page: &models.ClarificationBundlePage{
			Bundles: []models.ClarificationBundleSummary{
				{PendingID: "pending-missing-task", TaskID: "deleted-task", SessionID: "session-a", CreatedAt: createdAt},
				{PendingID: "pending-a", TaskID: "task-a", SessionID: "session-a", CreatedAt: createdAt},
				{PendingID: "pending-missing-session", TaskID: "task-a", SessionID: "deleted-session", CreatedAt: createdAt},
			},
			HasMore: true,
		},
		messages: map[string][]*models.Message{"pending-a": {{Metadata: map[string]any{
			"context": "task context", "question_id": "q1", "status": "pending",
			"question": map[string]any{"id": "q1", "prompt": "Continue?", "options": []any{
				map[string]any{"option_id": "yes", "label": "Yes"},
			}},
		}}}},
	}
	tasks := &taskAccessFixture{
		task:       &models.Task{ID: "task-a", WorkspaceID: "ws-a"},
		session:    externalSessionFixture("inc-a"),
		workspaces: []*models.Workspace{{ID: "ws-a"}, {ID: "ws-b"}},
		promptErr:  taskservice.ErrForbidden,
	}
	api := NewService(tasks, nil, nil, query, nil)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")
	cursor := encodeQuestionCursor(createdAt, "pending-before")

	page, err := api.ListQuestions(externalContext(identity), caller, "", 3, cursor)
	if err != nil {
		t.Fatalf("list questions: %v", err)
	}
	if query.opts.Unscoped || len(query.opts.VisibleWorkspaceIDs) != 1 || query.opts.VisibleWorkspaceIDs[0] != "ws-a" {
		t.Fatalf("query visibility = %+v, want only current account and token intersection", query.opts)
	}
	if query.opts.Limit != 3 || query.opts.CursorPendingID != "pending-before" || !query.opts.CursorCreatedAt.Equal(createdAt) {
		t.Fatalf("query cursor/page = %+v, want cursor applied after workspace filter", query.opts)
	}
	if len(page.Bundles) != 1 || page.Bundles[0].WorkspaceID != "ws-a" || page.Bundles[0].CanAnswer {
		t.Fatalf("question projection = %+v, want visible question with can_answer=false", page.Bundles)
	}
	if page.NextCursor != encodeQuestionCursor(createdAt, "pending-missing-session") {
		t.Fatal("question cursor must advance past the last scanned row")
	}
}

func TestListQuestionsDistinguishesMovedBundlesFromUnavailableAccess(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	createdAt := time.Unix(1_700_000_000, 0).UTC()
	query := &questionBundlesFixture{page: &models.ClarificationBundlePage{
		Bundles: []models.ClarificationBundleSummary{
			{PendingID: "pending-a", TaskID: "task-a", SessionID: "session-a", CreatedAt: createdAt},
		},
		HasMore: true,
	}}
	tasks := &taskAccessFixture{
		task:       &models.Task{ID: "task-a", WorkspaceID: "ws-b"},
		session:    externalSessionFixture("inc-a"),
		workspaces: []*models.Workspace{{ID: "ws-a"}},
	}
	api := NewService(tasks, nil, nil, query, nil)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")
	ctx := externalContext(identity)

	page, err := api.ListQuestions(ctx, caller, "", 1, "")
	if err != nil || len(page.Bundles) != 0 || page.NextCursor != encodeQuestionCursor(createdAt, "pending-a") {
		t.Fatalf("list after transfer: want an empty page with cursor, got %+v and %v", page, err)
	}
	tasks.task.WorkspaceID = "ws-a"
	tasks.promptErr = errors.Join(repoerrors.ErrWorkspaceNotFound, taskservice.ErrWorkspaceAccessLookupUnavailable)
	_, err = api.ListQuestions(ctx, caller, "", 1, "")
	if !errors.Is(err, taskservice.ErrWorkspaceAccessLookupUnavailable) {
		t.Fatalf("list with unavailable access: want the lookup error, got %v", err)
	}
}

func TestListQuestionsSkipsRepositoryWhenNoWorkspaceIsAuthorized(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	query := &questionBundlesFixture{}
	tasks := &taskAccessFixture{workspaces: []*models.Workspace{}}
	api := NewService(tasks, nil, nil, query, nil)
	caller := externalCaller(identity, []string{"ws-a"}, "sessions")

	page, err := api.ListQuestions(externalContext(identity), caller, "", 0, "")
	if err != nil {
		t.Fatalf("list questions without visible workspaces: %v", err)
	}
	if query.listCalls != 0 {
		t.Fatalf("bundle queries = %d, want empty authorization set to short-circuit", query.listCalls)
	}
	if page == nil || page.Bundles == nil || len(page.Bundles) != 0 {
		t.Fatalf("empty question page = %+v, want a non-nil empty bundle list", page)
	}
}

func TestListQuestionsRequiresGrantBeforeBundleQuery(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	query := &questionBundlesFixture{}
	tasks := &taskAccessFixture{workspaces: []*models.Workspace{{ID: "ws-a"}}}
	api := NewService(tasks, nil, nil, query, nil)
	caller := externalCaller(identity, []string{"ws-a"})

	_, err := api.ListQuestions(externalContext(identity), caller, "", 1, "")
	if !errors.Is(err, taskservice.ErrForbidden) {
		t.Fatalf("list questions error = %v, want missing sessions grant denial", err)
	}
	if query.listCalls != 0 {
		t.Fatalf("bundle queries = %d, want no query before grant admission", query.listCalls)
	}
}
