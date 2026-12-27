package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	agentctlapi "github.com/kandev/kandev/internal/agentctl/server/api"
	agentctlconfig "github.com/kandev/kandev/internal/agentctl/server/config"
	agentctlprocess "github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/mcp/handlers"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	mcpscope "github.com/kandev/kandev/internal/mcp/scope"
	mcpserver "github.com/kandev/kandev/internal/mcp/server"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	taskhandlers "github.com/kandev/kandev/internal/task/handlers"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"
)

type principalMCPBackend struct {
	client    *mcpserver.DispatcherBackendClient
	principal mcpscope.Principal
}

func (b *principalMCPBackend) RequestPayload(ctx context.Context, action string, payload, result interface{}) error {
	return b.client.RequestPayload(mcpscope.WithPrincipal(ctx, b.principal), action, payload, result)
}

type publicJourneyFixture struct {
	handlers     *handlers.Handlers
	harness      bootStateTestHarness
	log          *logger.Logger
	task         *models.Task
	source       *models.TaskSession
	reviewer     *models.TaskSession
	dispatcher   *ws.Dispatcher
	orch         *orchestrator.Service
	messageQ     *messagequeue.Service
	lifecycleMgr *lifecycle.Manager
}

func newPublicJourneyFixture(t *testing.T, suffix string) *publicJourneyFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	harness := newBootStateTestHarness(t)
	ctx := context.Background()
	now := time.Now().UTC()
	workspace := &models.Workspace{ID: "ws-public-" + suffix, Name: "Public journey", CreatedAt: now, UpdatedAt: now}
	require.NoError(t, harness.taskRepo.CreateWorkspace(ctx, workspace))
	workflow := &models.Workflow{ID: "wf-public-" + suffix, WorkspaceID: workspace.ID, Name: "Public journey", CreatedAt: now, UpdatedAt: now}
	require.NoError(t, harness.taskRepo.CreateWorkflow(ctx, workflow))
	require.NoError(t, harness.workflowSvc.CreateStep(ctx, &wfmodels.WorkflowStep{
		ID: "step-public-" + suffix, WorkflowID: workflow.ID, Name: "Work", Position: 0, IsStartStep: true,
	}))
	task := &models.Task{
		ID: "task-public-" + suffix, WorkspaceID: workspace.ID, WorkflowID: workflow.ID,
		WorkflowStepID: "step-public-" + suffix, Title: "Public journey task",
		State: v1.TaskStateInProgress, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, harness.taskRepo.CreateTask(ctx, task))
	source := &models.TaskSession{
		ID: "session-source-" + suffix, TaskID: task.ID, State: models.TaskSessionStateRunning,
		IsPrimary: true, StartedAt: now, UpdatedAt: now,
	}
	reviewer := &models.TaskSession{
		ID: "session-reviewer-" + suffix, TaskID: task.ID, State: models.TaskSessionStateRunning,
		IsPrimary: false, StartedAt: now, UpdatedAt: now,
	}
	require.NoError(t, harness.taskRepo.CreateTaskSession(ctx, source))
	require.NoError(t, harness.taskRepo.CreateTaskSession(ctx, reviewer))

	log := newTestLogger()
	t.Cleanup(func() { harness.eventBus.Close() })
	queueRepo, err := messagequeue.NewSQLiteRepository(harness.db, harness.db)
	require.NoError(t, err)
	messageQ := messagequeue.NewService(queueRepo, messagequeue.DefaultMaxPerSession, log)
	lifecycleMgr := lifecycle.NewManager(nil, harness.eventBus, nil, nil, nil, nil,
		lifecycle.ExecutorFallbackDeny, t.TempDir(), log)
	orch := orchestrator.NewService(
		orchestrator.DefaultServiceConfig(), harness.eventBus,
		newLifecycleAdapter(lifecycleMgr, nil, log),
		&taskRepositoryAdapter{repo: harness.taskRepo, svc: harness.taskSvc},
		harness.taskRepo, nil, nil, messageQ, log,
	)
	orch.SetWorkflowCompletionStateStore(harness.taskRepo)
	orch.SetWorkflowProcessObserver(lifecycleMgr)
	orch.SetTurnService(newTurnServiceAdapter(harness.taskSvc))

	dispatcher := ws.NewDispatcher()
	journey := &publicJourneyFixture{
		harness: harness, log: log, task: task, source: source, reviewer: reviewer,
		dispatcher: dispatcher, orch: orch, messageQ: messageQ, lifecycleMgr: lifecycleMgr,
	}
	journey.registerMCPHandlers(t)
	return journey
}

func (f *publicJourneyFixture) registerMCPHandlers(t *testing.T) {
	t.Helper()
	mcpHandlers := handlers.NewHandlers(
		f.harness.taskSvc, nil, nil, nil, nil, f.harness.taskRepo, f.harness.taskRepo,
		f.harness.eventBus, nil, nil, f.orch, f.messageQ, f.log,
	)
	mcpHandlers.SetWorkflowCompletionGateReader(f.harness.taskRepo)
	mcpHandlers.SetWorkflowProcessObserver(f.lifecycleMgr)
	mcpHandlers.SetSendOperationStore(f.harness.taskRepo)
	f.handlers = mcpHandlers
	mcpHandlers.RegisterHandlers(f.dispatcher)
}

func (f *publicJourneyFixture) startMCPClient(
	t *testing.T,
	session *models.TaskSession,
) (*mcpclient.Client, string) {
	t.Helper()
	principal := mcpscope.Principal{
		WorkspaceID: f.task.WorkspaceID, CallerTaskID: f.task.ID, CallerSessionID: session.ID,
		Surface: mcpprofile.SurfaceKanbanTask,
	}
	backend := &principalMCPBackend{
		client:    mcpserver.NewDispatcherBackendClient(f.dispatcher, f.log),
		principal: principal,
	}
	server := mcpserver.New(backend, session.ID, f.task.ID, 0, f.log, "", false, mcpserver.ModeTask)
	router := gin.New()
	server.RegisterRoutes(router)
	httpServer := httptest.NewServer(router)
	t.Cleanup(httpServer.Close)
	t.Cleanup(func() { _ = server.Close(context.Background()) })

	turnID := "turn-public-wait"
	token, err := server.RegisterWorkflowInvocation(turnID)
	require.NoError(t, err)
	client, err := mcpclient.NewStreamableHttpClient(httpServer.URL + "/mcp?workflow_invocation_token=" + url.QueryEscape(token))
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() { _ = client.Close() })
	_, err = client.Initialize(ctx, mcplib.InitializeRequest{Params: mcplib.InitializeParams{
		ProtocolVersion: mcplib.LATEST_PROTOCOL_VERSION,
		ClientInfo:      mcplib.Implementation{Name: "public-journey", Version: "1"},
	}})
	require.NoError(t, err)
	return client, turnID
}

func callPublicJourneyTool(
	t *testing.T,
	ctx context.Context,
	client *mcpclient.Client,
	name string,
	args map[string]any,
) (map[string]any, error) {
	t.Helper()
	result, err := client.CallTool(ctx, mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name: name, Arguments: args,
	}})
	if err != nil {
		return nil, err
	}
	if len(result.Content) == 0 {
		return nil, errors.New("tool result has no content")
	}
	text, ok := result.Content[0].(mcplib.TextContent)
	if !ok {
		return nil, errors.New("tool result is not text")
	}
	if result.IsError {
		return nil, errors.New(text.Text)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(text.Text), &payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func (f *publicJourneyFixture) createOpenTurn(t *testing.T, sessionID, turnID string) {
	t.Helper()
	now := time.Now().UTC()
	turn := &models.Turn{ID: turnID, TaskID: f.task.ID, TaskSessionID: sessionID, StartedAt: now, CreatedAt: now, UpdatedAt: now}
	stamped, err := f.harness.taskRepo.CreateTurnWithStepStamp(context.Background(), turn)
	require.NoError(t, err)
	require.True(t, stamped)
}

type publicJourneyLauncher struct {
	queue *messagequeue.Service
}

func (l *publicJourneyLauncher) LaunchSession(context.Context, *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
	return nil, errors.New("not used")
}
func (l *publicJourneyLauncher) PromptTask(context.Context, string, string, string, string, bool, []v1.MessageAttachment, bool) (*orchestrator.PromptResult, error) {
	return &orchestrator.PromptResult{}, nil
}
func (l *publicJourneyLauncher) StartCreatedSession(context.Context, string, string, string, string, bool, bool, bool, []v1.MessageAttachment, []v1.EntityReference) (*executor.TaskExecution, error) {
	return &executor.TaskExecution{}, nil
}
func (l *publicJourneyLauncher) StartCreatedSessionForPeerMessage(context.Context, messagequeue.QueueSessionIdentity, string, string, bool, bool, bool, []v1.MessageAttachment, []v1.EntityReference) (*executor.TaskExecution, error) {
	return &executor.TaskExecution{}, nil
}
func (l *publicJourneyLauncher) ResumeTaskSession(context.Context, string, string) (*executor.TaskExecution, error) {
	return &executor.TaskExecution{}, nil
}
func (l *publicJourneyLauncher) ProcessOnTurnStart(context.Context, string, string) (orchestrator.ProcessOnTurnStartResult, error) {
	return orchestrator.ProcessOnTurnStartResult{}, nil
}
func (l *publicJourneyLauncher) QueueUserPrompt(context.Context, string, string, string, string, bool, []v1.MessageAttachment, map[string]interface{}, bool) error {
	return nil
}
func (l *publicJourneyLauncher) QueueUserPromptWithReceipt(context.Context, string, string, string, string, bool, []v1.MessageAttachment, map[string]interface{}, bool) (string, error) {
	return uuid.NewString(), nil
}
func (l *publicJourneyLauncher) GetMessageQueue() *messagequeue.Service { return l.queue }
func (l *publicJourneyLauncher) CheckQueueAdmissionReadiness(context.Context, messagequeue.QueueSessionIdentity) {
}
func (l *publicJourneyLauncher) QueueAndInterruptForPeerMessage(context.Context, messagequeue.QueueSessionIdentity, string, map[string]interface{}) (*messagequeue.QueuedMessage, bool, error) {
	return nil, false, errors.New("not used")
}
func (l *publicJourneyLauncher) RenameSession(context.Context, string, string) error { return nil }

var _ interface {
	GetMessageQueue() *messagequeue.Service
} = (*publicJourneyLauncher)(nil)

func addPublicJourneyLifecycleExecution(t *testing.T, mgr *lifecycle.Manager, execution *lifecycle.AgentExecution) {
	t.Helper()
	value := reflect.ValueOf(mgr).Elem().FieldByName("executionStore")
	if !value.IsValid() {
		t.Fatal("executionStore field not found")
	}
	value = reflect.NewAt(value.Type(), unsafe.Pointer(value.UnsafeAddr())).Elem()
	store, ok := value.Interface().(*lifecycle.ExecutionStore)
	if !ok {
		t.Fatal("executionStore is not *lifecycle.ExecutionStore")
	}
	require.NoError(t, store.Add(execution))
}

func newPublicJourneyAgentctlClient(t *testing.T, serverURL string, log *logger.Logger, instanceID string) *agentctlclient.Client {
	t.Helper()
	parsed, err := url.Parse(serverURL)
	require.NoError(t, err)
	port, err := strconv.Atoi(parsed.Port())
	require.NoError(t, err)
	return agentctlclient.NewClient(parsed.Hostname(), port, log, agentctlclient.WithExecutionID(instanceID))
}

func publicJourneyProcessRouter(fixture *publicJourneyFixture) *gin.Engine {
	router := gin.New()
	taskhandlers.RegisterProcessRoutes(router, fixture.harness.taskSvc, fixture.lifecycleMgr, fixture.log)
	return router
}

func publicJourneyHTTP(t *testing.T, router http.Handler, method, path, body string) (int, []byte) {
	t.Helper()
	request := httptest.NewRequest(method, path, nil)
	if body != "" {
		request = httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder.Code, recorder.Body.Bytes()
}

type publicWaitPR struct{ reads int }

func (p *publicWaitPR) ListTaskPRsByTaskIDs(_ context.Context, ids []string) (map[string][]handlers.TaskPRInfo, error) {
	p.reads++
	pr := &github.TaskPR{ID: "candidate", PRNumber: 42, HeadSHA: "same-head", State: "open", ChecksState: "pending"}
	// The run completes between source validation and the registration read.
	if p.reads >= 3 {
		pr.ChecksState = "success"
	}
	return map[string][]handlers.TaskPRInfo{ids[0]: {{CandidateID: pr.ID, Number: pr.PRNumber, State: pr.State, HeadSHA: pr.HeadSHA, WorkflowWaitCI: github.TaskPRWorkflowWaitObservation(pr)}}}, nil
}

func TestWorkflowCompletionPublicTools(t *testing.T) {
	// @covers AC-TASKS-STEP-AUTHORITY-006.1
	t.Run("CI result during registration has one server receipt", func(t *testing.T) {
		f := newPublicJourneyFixture(t, "ci")
		f.handlers.SetTaskPRLister(&publicWaitPR{})
		f.createOpenTurn(t, f.source.ID, "turn-public-wait")
		client, _ := f.startMCPClient(t, f.source)
		ctx := t.Context()
		discovered, err := callPublicJourneyTool(t, ctx, client, "wait_for_event_kandev", map[string]any{"operation": "discover", "kind": "ci"})
		require.NoError(t, err)
		require.Equal(t, "discovered", discovered["status"])
		source := discovered["sources"].([]any)[0].(map[string]any)
		registered, err := callPublicJourneyTool(t, ctx, client, "wait_for_event_kandev", map[string]any{
			"operation": "register", "operation_id": uuid.NewString(), "kind": "ci", "source_ref": source["source_ref"], "cursor": source["cursor"],
			"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
		})
		require.NoError(t, err)
		require.Equal(t, "already_settled", registered["status"])
		f.orch.RequestWorkflowWaitDispatch(ctx, f.source.ID)
		f.orch.RequestWorkflowWaitDispatch(ctx, f.source.ID)
		entries, err := f.messageQ.ListEntries(ctx, f.source.ID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		stored, err := f.harness.taskRepo.GetWorkflowWait(ctx, f.task.ID, registered["wait_id"].(string))
		require.NoError(t, err)
		require.Equal(t, "ci:updated:success", stored.ResultRef)
		require.Equal(t, messagequeue.QueuedByServer, entries[0].QueuedBy)
		require.Equal(t, stored.QueueMessageID, entries[0].ID)
		require.Equal(t, stored.SettlementID, entries[0].Metadata["workflow_wait_settlement_id"])
		require.Equal(t, "ci", entries[0].Metadata["workflow_wait_kind"])
		creator := messageCreatorAdapter{svc: f.harness.taskSvc, logger: f.log}
		delivery := models.WithWorkflowWaitDelivery(ctx, stored.QueueMessageID)
		id := models.QueuedTranscriptMessageID(f.task.ID, f.source.ID, []string{stored.QueueMessageID})
		for range 2 {
			require.NoError(t, creator.CreateUserMessageIdempotent(delivery, id, f.task.ID, entries[0].Content, f.source.ID, "turn-public-wait", entries[0].Metadata))
		}
		messages, err := f.harness.taskRepo.ListMessages(ctx, f.source.ID)
		require.NoError(t, err)
		require.Len(t, messages, 1)
		require.Equal(t, stored.WaitID, messages[0].Metadata["workflow_wait_id"])
		stored, err = f.harness.taskRepo.GetWorkflowWait(ctx, f.task.ID, stored.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDelivered, stored.State)
		require.Equal(t, "ci:updated:success", stored.ResultRef)
	})

	t.Run("public-wait-verification-discover-register-and-wake", func(t *testing.T) {
		fixture := newPublicJourneyFixture(t, "verification")
		fixture.createOpenTurn(t, fixture.source.ID, "turn-public-wait")
		snapshot, err := fixture.harness.taskRepo.SetTaskCompletionCriteria(context.Background(), models.TaskCompletionCriteriaChange{
			TaskID: fixture.task.ID, WorkspaceID: fixture.task.WorkspaceID, ExpectedRevision: 0,
			ActorKind: "system", ActorID: "system",
			Criteria: []models.TaskCompletionCriterion{{
				ID:              "criterion-public",
				Description:     "External artifact signed",
				EvidenceSubject: models.TaskCompletionEvidenceSubject{Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-public"},
			}},
		})
		require.NoError(t, err)
		require.Equal(t, int64(1), snapshot.Revision)

		client, _ := fixture.startMCPClient(t, fixture.source)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		discovered, err := callPublicJourneyTool(t, ctx, client, "wait_for_event_kandev", map[string]any{
			"operation": "discover", "kind": "verification",
		})
		require.NoError(t, err)
		require.Equal(t, "discovered", discovered["status"])
		sources, ok := discovered["sources"].([]any)
		require.True(t, ok)
		require.Len(t, sources, 1)
		source := sources[0].(map[string]any)
		require.Equal(t, "verification", source["kind"])
		require.Contains(t, source["label"], "External artifact signed")
		require.NotEmpty(t, source["source_ref"])
		require.NotEmpty(t, source["cursor"])

		registered, err := callPublicJourneyTool(t, ctx, client, "wait_for_event_kandev", map[string]any{
			"operation": "register", "operation_id": uuid.NewString(), "kind": "verification",
			"source_ref": source["source_ref"], "cursor": source["cursor"],
			"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
		})
		require.NoError(t, err)
		require.Equal(t, "registered", registered["status"])
		waitID := registered["wait_id"].(string)
		require.NotEmpty(t, waitID)

		require.NoError(t, fixture.orch.Start(ctx))
		t.Cleanup(func() { _ = fixture.orch.Stop() })
		// Event subscription must be live before the authenticated evidence write.
		_, err = fixture.harness.taskRepo.VerifyTaskCompletionCriterion(ctx, models.TaskCompletionEvidenceChange{
			TaskID: fixture.task.ID, WorkspaceID: fixture.task.WorkspaceID, ExpectedRevision: snapshot.Revision,
			CriterionID: "criterion-public", ActorKind: "plugin", ActorID: "trusted-verifier",
			Evidence: models.TaskCompletionEvidence{
				Subject: models.TaskCompletionEvidenceSubject{
					Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-public", Revision: "artifact-rev-1",
				},
				Summary: "trusted verification passed", Reference: "artifact://public/1",
			},
		})
		require.NoError(t, err)
		require.NoError(t, fixture.harness.eventBus.Publish(ctx, events.WorkflowVerificationUpdated,
			bus.NewEvent(events.WorkflowVerificationUpdated, "test", map[string]string{"task_id": fixture.task.ID})))
		require.Eventually(t, func() bool {
			entries, listErr := fixture.messageQ.ListEntries(ctx, fixture.source.ID)
			return listErr == nil && len(entries) == 1
		}, 5*time.Second, 10*time.Millisecond)
		entries, err := fixture.messageQ.ListEntries(ctx, fixture.source.ID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Contains(t, entries[0].Content, "Verification for External artifact signed")
		require.Contains(t, entries[0].Content, "does not complete the workflow step")
		task, err := fixture.harness.taskRepo.GetTask(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, fixture.task.WorkflowStepID, task.WorkflowStepID)

		// Burst provider hints cannot wake twice.
		for i := 0; i < 3; i++ {
			require.NoError(t, fixture.harness.eventBus.Publish(ctx, events.WorkflowVerificationUpdated,
				bus.NewEvent(events.WorkflowVerificationUpdated, "test", map[string]string{"task_id": fixture.task.ID})))
		}
		require.Eventually(t, func() bool {
			entries, listErr := fixture.messageQ.ListEntries(ctx, fixture.source.ID)
			return listErr == nil && len(entries) == 1
		}, time.Second, 10*time.Millisecond)
	})

	t.Run("public-wait-verification-registration-after-verification-settles", func(t *testing.T) {
		fixture := newPublicJourneyFixture(t, "verification-already-settled")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		fixture.createOpenTurn(t, fixture.source.ID, "turn-public-wait")
		snapshot, err := fixture.harness.taskRepo.SetTaskCompletionCriteria(ctx, models.TaskCompletionCriteriaChange{
			TaskID: fixture.task.ID, WorkspaceID: fixture.task.WorkspaceID, ExpectedRevision: 0,
			ActorKind: "system", ActorID: "system",
			Criteria: []models.TaskCompletionCriterion{{
				ID:              "criterion-already-settled",
				Description:     "Already verified artifact",
				EvidenceSubject: models.TaskCompletionEvidenceSubject{Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-settled"},
			}},
		})
		require.NoError(t, err)
		_, err = fixture.harness.taskRepo.VerifyTaskCompletionCriterion(ctx, models.TaskCompletionEvidenceChange{
			TaskID: fixture.task.ID, WorkspaceID: fixture.task.WorkspaceID, ExpectedRevision: snapshot.Revision,
			CriterionID: "criterion-already-settled", ActorKind: "plugin", ActorID: "trusted-verifier",
			Evidence: models.TaskCompletionEvidence{
				Subject: models.TaskCompletionEvidenceSubject{
					Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-settled", Revision: "artifact-rev-1",
				},
				Summary: "trusted verification passed", Reference: "artifact://settled/1",
			},
		})
		require.NoError(t, err)
		mcpClient, _ := fixture.startMCPClient(t, fixture.source)
		discovered, err := callPublicJourneyTool(t, ctx, mcpClient, "wait_for_event_kandev", map[string]any{
			"operation": "discover", "kind": "verification",
		})
		require.NoError(t, err)
		source := discovered["sources"].([]any)[0].(map[string]any)
		registered, err := callPublicJourneyTool(t, ctx, mcpClient, "wait_for_event_kandev", map[string]any{
			"operation": "register", "operation_id": uuid.NewString(), "kind": "verification",
			"source_ref": source["source_ref"], "cursor": source["cursor"],
			"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
		})
		require.NoError(t, err)
		require.Equal(t, "already_settled", registered["status"])
		require.Equal(t, "verified", registered["result"])
		require.NotEmpty(t, registered["wait_id"])
	})

	t.Run("public-wait-verification-restart-recovers-missed-event-once", func(t *testing.T) {
		fixture := newPublicJourneyFixture(t, "verification-restart")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		fixture.createOpenTurn(t, fixture.source.ID, "turn-public-wait")
		snapshot, err := fixture.harness.taskRepo.SetTaskCompletionCriteria(ctx, models.TaskCompletionCriteriaChange{
			TaskID: fixture.task.ID, WorkspaceID: fixture.task.WorkspaceID, ExpectedRevision: 0,
			ActorKind: "system", ActorID: "system",
			Criteria: []models.TaskCompletionCriterion{{
				ID:              "criterion-restart",
				Description:     "External verification after restart",
				EvidenceSubject: models.TaskCompletionEvidenceSubject{Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-restart"},
			}},
		})
		require.NoError(t, err)
		mcpClient, _ := fixture.startMCPClient(t, fixture.source)
		discovered, err := callPublicJourneyTool(t, ctx, mcpClient, "wait_for_event_kandev", map[string]any{
			"operation": "discover", "kind": "verification",
		})
		require.NoError(t, err)
		source := discovered["sources"].([]any)[0].(map[string]any)
		registered, err := callPublicJourneyTool(t, ctx, mcpClient, "wait_for_event_kandev", map[string]any{
			"operation": "register", "operation_id": uuid.NewString(), "kind": "verification",
			"source_ref": source["source_ref"], "cursor": source["cursor"],
			"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
		})
		require.NoError(t, err)
		require.Equal(t, "registered", registered["status"])
		_, err = fixture.harness.taskRepo.VerifyTaskCompletionCriterion(ctx, models.TaskCompletionEvidenceChange{
			TaskID: fixture.task.ID, WorkspaceID: fixture.task.WorkspaceID, ExpectedRevision: snapshot.Revision,
			CriterionID: "criterion-restart", ActorKind: "plugin", ActorID: "trusted-verifier",
			Evidence: models.TaskCompletionEvidence{
				Subject: models.TaskCompletionEvidenceSubject{
					Kind: models.TaskCompletionEvidenceArtifact, ID: "artifact-restart", Revision: "artifact-rev-9",
				},
				Summary: "verified before restart", Reference: "artifact://restart/9",
			},
		})
		require.NoError(t, err)

		// The event was missed while the backend was down; startup recovery
		// observes the already-committed evidence and wakes once.
		restarted := orchestrator.NewService(
			orchestrator.DefaultServiceConfig(), fixture.harness.eventBus,
			newLifecycleAdapter(fixture.lifecycleMgr, nil, fixture.log),
			&taskRepositoryAdapter{repo: fixture.harness.taskRepo, svc: fixture.harness.taskSvc},
			fixture.harness.taskRepo, nil, nil, fixture.messageQ, fixture.log,
		)
		restarted.SetWorkflowCompletionStateStore(fixture.harness.taskRepo)
		restarted.SetTurnService(newTurnServiceAdapter(fixture.harness.taskSvc))
		require.NoError(t, restarted.Start(ctx))
		t.Cleanup(func() { _ = restarted.Stop() })
		require.Eventually(t, func() bool {
			entries, listErr := fixture.messageQ.ListEntries(ctx, fixture.source.ID)
			return listErr == nil && len(entries) == 1
		}, 5*time.Second, 10*time.Millisecond)
		entries, err := fixture.messageQ.ListEntries(ctx, fixture.source.ID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Contains(t, entries[0].Content, "Verification for External verification after restart")
		require.Contains(t, entries[0].Content, "does not complete the workflow step")
		for i := 0; i < 3; i++ {
			require.NoError(t, fixture.harness.eventBus.Publish(ctx, events.WorkflowVerificationUpdated,
				bus.NewEvent(events.WorkflowVerificationUpdated, "test", map[string]string{"task_id": fixture.task.ID})))
		}
		require.Eventually(t, func() bool {
			entries, listErr := fixture.messageQ.ListEntries(ctx, fixture.source.ID)
			return listErr == nil && len(entries) == 1
		}, time.Second, 10*time.Millisecond)
	})

	t.Run("public-process-discover-register-restart-exit-wake", func(t *testing.T) {
		fixture := newPublicJourneyFixture(t, "process")
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		workDir := t.TempDir()
		releaseMarker := filepath.Join(workDir, "release.job")
		repository := &models.Repository{
			ID: "repo-public-process", WorkspaceID: fixture.task.WorkspaceID, Name: "Public journey repo",
			SourceType: "local", LocalPath: workDir, DefaultBranch: "main",
			DevScript: fmt.Sprintf(`while [ ! -f %q ]; do sleep 0.05; done; printf 'managed-exit-marker\n'; exit 0`, releaseMarker),
		}
		require.NoError(t, fixture.harness.taskRepo.CreateRepository(ctx, repository))
		require.NoError(t, fixture.harness.taskRepo.CreateTaskRepository(ctx, &models.TaskRepository{
			TaskID: fixture.task.ID, RepositoryID: repository.ID, Position: 0,
		}))

		instanceID := "instance-public-process"
		cfg := &agentctlconfig.InstanceConfig{Port: 0, WorkDir: workDir, InstanceID: instanceID}
		processMgr := agentctlprocess.NewManager(cfg, fixture.log)
		apiServer := agentctlapi.NewServer(cfg, processMgr, nil, nil, fixture.log)
		agentHTTPServer := httptest.NewServer(apiServer.Router())
		t.Cleanup(agentHTTPServer.Close)
		client := newPublicJourneyAgentctlClient(t, agentHTTPServer.URL, fixture.log, instanceID)
		execution := (&lifecycle.ExecutorInstance{
			InstanceID: instanceID, TaskID: fixture.task.ID, SessionID: fixture.source.ID, Client: client,
		}).ToAgentExecution(&lifecycle.ExecutorCreateRequest{
			InstanceID: instanceID, TaskID: fixture.task.ID, SessionID: fixture.source.ID,
			AgentProfileID: "profile-1", WorkspacePath: workDir, WorkspaceID: fixture.task.WorkspaceID,
		})
		execution.Status = v1.AgentStatusReady
		addPublicJourneyLifecycleExecution(t, fixture.lifecycleMgr, execution)

		router := publicJourneyProcessRouter(fixture)
		status, body := publicJourneyHTTP(t, router, http.MethodPost,
			"/api/v1/task-sessions/"+fixture.source.ID+"/processes/start", `{"kind":"dev"}`)
		require.Equal(t, http.StatusOK, status, string(body))
		var started struct {
			Process struct {
				ID         string `json:"id"`
				InstanceID string `json:"instance_id"`
				ScriptName string `json:"script_name"`
			} `json:"process"`
		}
		require.NoError(t, json.Unmarshal(body, &started))
		require.NotEmpty(t, started.Process.ID)
		require.Equal(t, instanceID, started.Process.InstanceID)

		fixture.createOpenTurn(t, fixture.source.ID, "turn-public-wait")
		mcpClient, _ := fixture.startMCPClient(t, fixture.source)
		discovered, err := callPublicJourneyTool(t, ctx, mcpClient, "wait_for_event_kandev", map[string]any{
			"operation": "discover", "kind": "process",
		})
		require.NoError(t, err)
		sources, ok := discovered["sources"].([]any)
		require.True(t, ok)
		var source map[string]any
		for _, raw := range sources {
			candidate := raw.(map[string]any)
			if candidate["kind"] == "process" {
				source = candidate
				break
			}
		}
		require.NotNil(t, source, "public discovery must expose the real managed process source: %#v", discovered)
		require.NotContains(t, source, "candidate_ref")
		require.NotContains(t, source, "source_generation")
		registered, err := callPublicJourneyTool(t, ctx, mcpClient, "wait_for_event_kandev", map[string]any{
			"operation": "register", "operation_id": uuid.NewString(), "kind": "process",
			"source_ref": source["source_ref"], "cursor": source["cursor"],
			"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
		})
		require.NoError(t, err)
		require.Equal(t, "registered", registered["status"])

		// Reconnect a fresh backend lifecycle client to the same real agentctl
		// instance, release the job, and verify the exact observed exit.
		reconnectedMgr := lifecycle.NewManager(nil, fixture.harness.eventBus, nil, nil, nil, nil,
			lifecycle.ExecutorFallbackDeny, t.TempDir(), fixture.log)
		reconnectedClient := newPublicJourneyAgentctlClient(t, agentHTTPServer.URL, fixture.log, instanceID)
		reconnectedExecution := (&lifecycle.ExecutorInstance{
			InstanceID: instanceID, TaskID: fixture.task.ID, SessionID: fixture.source.ID, Client: reconnectedClient,
		}).ToAgentExecution(&lifecycle.ExecutorCreateRequest{
			InstanceID: instanceID, TaskID: fixture.task.ID, SessionID: fixture.source.ID,
			AgentProfileID: "profile-1", WorkspacePath: workDir, WorkspaceID: fixture.task.WorkspaceID,
		})
		reconnectedExecution.Status = v1.AgentStatusReady
		addPublicJourneyLifecycleExecution(t, reconnectedMgr, reconnectedExecution)
		reconnectedFixture := *fixture
		reconnectedFixture.lifecycleMgr = reconnectedMgr
		reconnectedRouter := publicJourneyProcessRouter(&reconnectedFixture)

		require.NoError(t, os.WriteFile(releaseMarker, []byte("release"), 0o600))
		var observed agentctlclient.ProcessInfo
		require.Eventually(t, func() bool {
			status, body := publicJourneyHTTP(t, reconnectedRouter, http.MethodGet,
				"/api/v1/task-sessions/"+fixture.source.ID+"/processes/"+started.Process.ID+"?include_output=true", "")
			if status != http.StatusOK {
				return false
			}
			if err := json.Unmarshal(body, &observed); err != nil {
				return false
			}
			return observed.Status == "exited" && observed.ExitCode != nil && *observed.ExitCode == 0
		}, 10*time.Second, 25*time.Millisecond)
		require.Equal(t, instanceID, observed.InstanceID)
		require.Equal(t, "process:"+started.Process.ID, observed.LogRef)
		var output string
		for _, chunk := range observed.Output {
			output += chunk.Data
		}
		require.Contains(t, output, "managed-exit-marker")

		// Restart the orchestrator worker over the same durable repository and
		// queue; its startup recovery observes the real exit once and wakes.
		restarted := orchestrator.NewService(
			orchestrator.DefaultServiceConfig(), fixture.harness.eventBus,
			newLifecycleAdapter(reconnectedMgr, nil, fixture.log),
			&taskRepositoryAdapter{repo: fixture.harness.taskRepo, svc: fixture.harness.taskSvc},
			fixture.harness.taskRepo, nil, nil, fixture.messageQ, fixture.log,
		)
		restarted.SetWorkflowProcessObserver(reconnectedMgr)
		restarted.SetWorkflowCompletionStateStore(fixture.harness.taskRepo)
		restarted.SetTurnService(newTurnServiceAdapter(fixture.harness.taskSvc))
		require.NoError(t, restarted.Start(ctx))
		t.Cleanup(func() { _ = restarted.Stop() })
		require.Eventually(t, func() bool {
			entries, listErr := fixture.messageQ.ListEntries(ctx, fixture.source.ID)
			return listErr == nil && len(entries) == 1
		}, 5*time.Second, 10*time.Millisecond)
		entries, err := fixture.messageQ.ListEntries(ctx, fixture.source.ID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Contains(t, entries[0].Content, "finished with result: exited (exit code 0)")
		require.Contains(t, entries[0].Content, "log reference process:"+started.Process.ID)
		require.Contains(t, entries[0].Content, "does not complete the workflow step")

		// Duplicate exit notifications and another recovery pass stay coalesced.
		for i := 0; i < 3; i++ {
			require.NoError(t, fixture.harness.eventBus.Publish(ctx, events.BuildProcessStatusSubject(fixture.source.ID),
				bus.NewEvent(events.ProcessStatus, "test", map[string]any{
					"session_id": fixture.source.ID, "process_id": started.Process.ID,
					"instance_id": instanceID, "status": "exited", "exit_code": 0,
				})))
		}
		require.Eventually(t, func() bool {
			entries, listErr := fixture.messageQ.ListEntries(ctx, fixture.source.ID)
			return listErr == nil && len(entries) == 1
		}, time.Second, 10*time.Millisecond)
		currentTask, err := fixture.harness.taskRepo.GetTask(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, fixture.task.WorkflowStepID, currentTask.WorkflowStepID)
	})

	t.Run("public-process-unsupported-observation-fallback", func(t *testing.T) {
		fixture := newPublicJourneyFixture(t, "process-unsupported")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		agentHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/identity" {
				_ = json.NewEncoder(w).Encode(map[string]any{"capabilities": []string{}})
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		t.Cleanup(agentHTTP.Close)
		instanceID := "instance-unsupported-process"
		client := newPublicJourneyAgentctlClient(t, agentHTTP.URL, fixture.log, instanceID)
		execution := (&lifecycle.ExecutorInstance{
			InstanceID: instanceID, TaskID: fixture.task.ID, SessionID: fixture.source.ID, Client: client,
		}).ToAgentExecution(&lifecycle.ExecutorCreateRequest{
			InstanceID: instanceID, TaskID: fixture.task.ID, SessionID: fixture.source.ID,
			AgentProfileID: "profile-1", WorkspacePath: t.TempDir(), WorkspaceID: fixture.task.WorkspaceID,
		})
		execution.Status = v1.AgentStatusReady
		addPublicJourneyLifecycleExecution(t, fixture.lifecycleMgr, execution)
		fixture.createOpenTurn(t, fixture.source.ID, "turn-public-wait")
		mcpClient, _ := fixture.startMCPClient(t, fixture.source)
		fallback, err := callPublicJourneyTool(t, ctx, mcpClient, "wait_for_event_kandev", map[string]any{
			"operation": "discover", "kind": "process",
		})
		require.NoError(t, err)
		require.Equal(t, "unsupported", fallback["status"])
		require.Contains(t, fallback["reason"], "process observation is unavailable")
		require.Contains(t, fallback["next_action"], "inspect the process manually")
	})

	t.Run("owner can signal with an outstanding review request", func(t *testing.T) {
		f := newPublicJourneyFixture(t, "advisory")
		ctx := t.Context()
		repo := f.harness.taskRepo
		candidate, inserted, err := repo.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
			TaskID: f.task.ID, WorkspaceID: f.task.WorkspaceID, WorkflowID: f.task.WorkflowID,
			SourceStepID: "previous", DestinationStepID: f.task.WorkflowStepID, SourceSessionID: f.reviewer.ID, ReviewerSessionID: f.source.ID,
			ReviewState: models.WorkflowReviewStateRequested,
		})
		require.NoError(t, err)
		require.True(t, inserted)
		f.createOpenTurn(t, f.source.ID, "turn-public-wait")
		client, _ := f.startMCPClient(t, f.source)
		_, err = callPublicJourneyTool(t, ctx, client, "step_complete_kandev", map[string]any{"summary": "Review complete"})
		require.NoError(t, err)
		session, err := repo.GetTaskSession(ctx, f.source.ID)
		require.NoError(t, err)
		signal, ok := models.LoadPendingStepSignal(session.Metadata)
		require.True(t, ok)
		require.Equal(t, "Review complete", signal.Summary)
		stored, err := repo.GetWorkflowReviewCandidate(ctx, candidate.CandidateRef)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateRequested, stored.ReviewState)
	})

	t.Run("public-message-tool-records-review-reply-and-verdict", func(t *testing.T) {
		fixture := newPublicJourneyFixture(t, "review")
		repo := fixture.harness.taskRepo
		candidate, inserted, err := repo.CreateWorkflowReviewCandidate(context.Background(), &models.WorkflowReviewCandidate{
			TaskID: fixture.task.ID, WorkspaceID: fixture.task.WorkspaceID, WorkflowID: fixture.task.WorkflowID,
			SourceStepID: fixture.task.WorkflowStepID, DestinationStepID: fixture.task.WorkflowStepID,
			SourceSessionID: fixture.source.ID, ReviewerSessionID: fixture.reviewer.ID,
			LineageID: "lineage-public-" + uuid.NewString(), SourceSignalID: "signal-public-" + uuid.NewString(),
			ReviewState: models.WorkflowReviewStateRequested, InputDigest: "digest-public",
		})
		require.NoError(t, err)
		require.True(t, inserted)

		fixture.createOpenTurn(t, fixture.source.ID, "turn-public-wait")
		sourceClient, _ := fixture.startMCPClient(t, fixture.source)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		reviewSources, err := callPublicJourneyTool(t, ctx, sourceClient, "wait_for_event_kandev", map[string]any{
			"operation": "discover", "kind": "reviewer_reply",
		})
		require.NoError(t, err)
		var reviewSource map[string]any
		for _, raw := range reviewSources["sources"].([]any) {
			source := raw.(map[string]any)
			if source["kind"] == "reviewer_reply" && source["candidate_ref"] == candidate.CandidateRef {
				reviewSource = source
				break
			}
		}
		require.NotNil(t, reviewSource, "public discovery must expose the reviewer reply source: %#v", reviewSources)
		registeredReviewWait, err := callPublicJourneyTool(t, ctx, sourceClient, "wait_for_event_kandev", map[string]any{
			"operation": "register", "operation_id": uuid.NewString(), "kind": "reviewer_reply",
			"source_ref": reviewSource["source_ref"], "cursor": reviewSource["cursor"],
			"deadline": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano),
		})
		require.NoError(t, err)
		require.Equal(t, "registered", registeredReviewWait["status"])

		client, _ := fixture.startMCPClient(t, fixture.reviewer)
		for _, step := range []struct {
			kind        string
			disposition string
			wantState   string
		}{
			{kind: models.WorkflowReviewKindReply, wantState: models.WorkflowReviewStateRequested},
			{kind: models.WorkflowReviewKindVerdict, disposition: models.WorkflowReviewDispositionPass, wantState: models.WorkflowReviewStateApproved},
		} {
			workflowMessage := map[string]any{
				"version": 1, "kind": step.kind, "request_id": candidate.RequestID,
				"candidate_ref": candidate.CandidateRef,
			}
			if step.disposition != "" {
				workflowMessage["disposition"] = step.disposition
			}
			payload, err := callPublicJourneyTool(t, ctx, client, "message_task_kandev", map[string]any{
				"task_id": fixture.task.ID, "session_id": fixture.source.ID,
				"prompt": "review " + step.kind, "operation_id": uuid.NewString(),
				"workflow_message": workflowMessage,
			})
			require.NoError(t, err)
			review, ok := payload["workflow_message"].(map[string]any)
			require.True(t, ok, "payload: %#v", payload)
			require.Equal(t, step.wantState, review["review_state"])
			require.Equal(t, false, review["advances_step"])
		}
		stored, err := repo.GetWorkflowReviewCandidate(context.Background(), candidate.CandidateRef)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, stored.ReviewState)
		require.Equal(t, models.WorkflowReviewDispositionPass, stored.Disposition)
		entries, err := fixture.messageQ.ListEntries(ctx, fixture.source.ID)
		require.NoError(t, err)
		require.Len(t, entries, 2)
	})
}
