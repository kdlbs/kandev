package backendapp

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/registry"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator"
	orchestratorexecutor "github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqlitetaskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestModelSwitchDeliveryStartup(t *testing.T) {
	tests := []struct {
		name        string
		prompt      string
		attachments []v1.MessageAttachment
	}{
		{
			name: "text and ordered attachments", prompt: "continue with the new model",
			attachments: []v1.MessageAttachment{
				{Type: "image", Data: "aW1hZ2U=", Name: "screen.png", MimeType: "image/png", DeliveryMode: "prompt"},
				{Type: "resource", Data: "bm90ZXM=", Name: "notes.txt", MimeType: "text/plain", DeliveryMode: "path"},
			},
		},
		{name: "text only", prompt: "text without an attachment"},
		{
			name: "attachment only",
			attachments: []v1.MessageAttachment{{
				Type: "resource", Data: "YXR0YWNobWVudA==", Name: "context.txt", MimeType: "text/plain", DeliveryMode: "path",
			}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newModelSwitchDeliveryBackendAppFixture(t, nil)
			response, err := fixture.adapter.LaunchAgent(context.Background(), fixture.launchRequest(test.prompt, test.attachments))
			require.NoError(t, err)
			require.NotNil(t, response)
			accepted := make(chan struct{}, 1)
			failed := make(chan struct{}, 1)
			require.NoError(t, fixture.adapter.RegisterInitialPromptDispatchCallbacks(
				response.AgentExecutionID,
				func() { accepted <- struct{}{} },
				func() { failed <- struct{}{} },
			))
			require.NoError(t, fixture.adapter.StartAgentProcess(context.Background(), response.AgentExecutionID))
			select {
			case <-accepted:
			case <-failed:
				t.Fatal("model-switch startup prompt failed before agentctl acceptance")
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for model-switch startup prompt acceptance")
			}

			prompts := fixture.server.PromptMessages()
			require.Len(t, prompts, 1)
			require.Equal(t, test.prompt, prompts[0].Text)
			require.Equal(t, test.attachments, prompts[0].Attachments)
			require.Contains(t, fixture.server.LoadedTokens(), "provider-session-switch")
			snapshot, found := fixture.backend.SnapshotForSession(fixture.sessionID)
			require.True(t, found)
			require.NotContains(t, snapshot.metadata, "task_description")
			require.NotContains(t, snapshot.metadata, "attachments")
		})
	}
}

func TestModelSwitchDeliveryFailure(t *testing.T) {
	const prompt = "continue with the new model"
	attachments := []v1.MessageAttachment{
		{Type: "resource", AttachmentID: "readable-sibling", Name: "sibling.txt", MimeType: "text/plain", DeliveryMode: "path"},
		{Type: "resource", AttachmentID: "unreadable-file", Name: "context.zip", MimeType: "application/zip", DeliveryMode: "path"},
	}
	fixture := newModelSwitchDeliveryBackendAppFixture(t, modelSwitchDeliveryAttachmentReader{failedID: "unreadable-file"})
	response, err := fixture.adapter.LaunchAgent(context.Background(), fixture.launchRequest(prompt, attachments))
	require.NoError(t, err)
	require.NotNil(t, response)
	failed := make(chan struct{}, 1)
	require.NoError(t, fixture.adapter.RegisterInitialPromptDispatchCallbacks(
		response.AgentExecutionID, nil, func() { failed <- struct{}{} },
	))
	failedEvent := make(chan string, 1)
	for _, eventType := range []string{events.AgentTurnFailed, events.AgentFailed} {
		_, err := fixture.eventBus.Subscribe(eventType, func(_ context.Context, event *bus.Event) error {
			select {
			case failedEvent <- event.Type:
			default:
			}
			return nil
		})
		require.NoError(t, err)
	}
	require.NoError(t, fixture.adapter.StartAgentProcess(context.Background(), response.AgentExecutionID))
	select {
	case <-failed:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for model-switch attachment failure")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		session, readErr := fixture.repo.GetTaskSession(context.Background(), fixture.sessionID)
		if readErr == nil && session != nil &&
			session.State != models.TaskSessionStateStarting && session.State != models.TaskSessionStateRunning {
			if failure, ok := models.LoadLastAgentError(session.Metadata); ok && strings.Contains(failure.Message, "unreadable-file") {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	session, readErr := fixture.repo.GetTaskSession(context.Background(), fixture.sessionID)
	require.NoError(t, readErr)
	require.NotNil(t, session)
	failure, hasFailure := models.LoadLastAgentError(session.Metadata)
	if !hasFailure || !strings.Contains(failure.Message, "unreadable-file") {
		execution, _ := fixture.manager.GetExecutionBySessionID(fixture.sessionID)
		select {
		case eventType := <-failedEvent:
			t.Fatalf("lifecycle published %s but session error was not persisted: state=%s metadata=%#v execution=%#v", eventType, session.State, session.Metadata, execution)
		default:
			t.Fatalf("failed initial delivery was not persisted on task session: state=%s error=%q metadata=%#v execution-status=%v execution-error=%q", session.State, session.ErrorMessage, session.Metadata, execution.Status, execution.ErrorMessage)
		}
	}
	require.Empty(t, fixture.server.PromptMessages(), "no partial text may reach agentctl")
	require.Len(t, fixture.server.MaterializedAttachments(), 1, "the valid sibling must have been prepared before the later failure")
	require.NotEqual(t, models.TaskSessionStateStarting, session.State, "failed delivery must not leave the session starting")
	require.NotEqual(t, models.TaskSessionStateRunning, session.State, "failed delivery must not claim an active agent turn")

	healthyReader := modelSwitchDeliveryAttachmentReader{}
	fixture.manager.SetAttachmentReader(healthyReader)
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, exists := fixture.manager.GetExecutionBySessionID(fixture.sessionID); !exists {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if execution, exists := fixture.manager.GetExecutionBySessionID(fixture.sessionID); exists {
		t.Fatalf("failed delivery execution was not retired before retry: status=%s error=%q", execution.Status, execution.ErrorMessage)
	}
	resubmission := fixture
	resubmitted, err := resubmission.adapter.LaunchAgent(
		context.Background(), resubmission.launchRequest(prompt, attachments),
	)
	require.NoError(t, err, "an explicit resubmission must be accepted after the failed execution retires")
	accepted := make(chan struct{}, 1)
	require.NoError(t, resubmission.adapter.RegisterInitialPromptDispatchCallbacks(
		resubmitted.AgentExecutionID, func() { accepted <- struct{}{} }, nil,
	))
	require.NoError(t, resubmission.adapter.StartAgentProcess(context.Background(), resubmitted.AgentExecutionID))
	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the explicitly resubmitted message")
	}
	deliveries := resubmission.server.PromptMessages()
	require.Len(t, deliveries, 1)
	require.Equal(t, prompt, deliveries[0].Text)
	require.Len(t, deliveries[0].Attachments, len(attachments))
	for index := range attachments {
		require.Equal(t, attachments[index].AttachmentID, deliveries[0].Attachments[index].AttachmentID)
	}
	materialized := resubmission.server.MaterializedAttachments()
	require.Len(t, materialized, 1+len(attachments), "the original failed attempt left its valid sibling materialized")
	materialized = materialized[1:]
	for index, attachment := range attachments {
		require.Equal(t, attachment.AttachmentID, materialized[index].AttachmentID)
		require.Equal(t, "bytes for "+attachment.AttachmentID, materialized[index].Content)
	}
}

type modelSwitchDeliveryBackendAppFixture struct {
	adapter   *lifecycleAdapter
	manager   *lifecycle.Manager
	backend   *managedGoCacheExecutorBackend
	server    *managedGoCacheAgentCtlServer
	eventBus  *bus.MemoryEventBus
	repo      *sqlitetaskrepo.Repository
	task      *models.Task
	sessionID string
	workspace string
}

func newModelSwitchDeliveryBackendAppFixture(
	t *testing.T,
	attachmentReader lifecycle.AttachmentReader,
) *modelSwitchDeliveryBackendAppFixture {
	t.Helper()
	ctx := context.Background()
	log := newTestLogger()
	harness := newBootStateTestHarness(t)
	eventBus := bus.NewMemoryEventBus(log)
	t.Cleanup(eventBus.Close)
	server := newManagedGoCacheAgentCtlServer(t)
	backend := &managedGoCacheExecutorBackend{serverURL: server.URL(), log: log}
	executorRegistry := lifecycle.NewExecutorRegistry(log)
	executorRegistry.Register(backend)
	agentRegistry := registry.NewRegistry(log)
	agent := agents.NewMockAgentWithID("mock-agent", "Mock", "Mock")
	agent.SetEnabled(true)
	agent.SetSupportsMCP(false)
	require.NoError(t, agentRegistry.Register(agent))
	manager := lifecycle.NewManager(
		agentRegistry, eventBus, executorRegistry, nil, managedGoCacheProfileResolver{},
		nil, lifecycle.ExecutorFallbackWarn, t.TempDir(), log,
	)
	manager.SetExecutorProfileReader(harness.taskRepo)
	manager.SetExecutorRunningWriter(harness.taskRepo)
	manager.SetWorkspaceInfoProvider(harness.taskSvc)
	if attachmentReader != nil {
		manager.SetAttachmentReader(attachmentReader)
	}
	adapter := newLifecycleAdapter(manager, agentRegistry, log)
	repoAdapter := &taskRepositoryAdapter{repo: harness.taskRepo, svc: harness.taskSvc}
	orchestratorService := orchestrator.NewService(
		orchestrator.DefaultServiceConfig(), eventBus, adapter,
		repoAdapter, harness.taskRepo, nil, nil, nil, log,
	)
	orchestratorService.SetTurnService(newTurnServiceAdapter(harness.taskSvc))
	orchestratorService.SetTaskEventPublisher(harness.taskSvc)
	require.NoError(t, orchestratorService.Start(ctx))
	t.Cleanup(func() {
		require.NoError(t, manager.StopAllAgents(context.Background()))
		require.NoError(t, orchestratorService.Stop())
		require.NoError(t, manager.Stop())
	})

	workspaces, err := harness.taskSvc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, workspaces)
	workspace := t.TempDir()
	require.NoError(t, harness.taskRepo.CreateExecutor(ctx, &models.Executor{
		ID: "managed-cache-local", Name: "Local", Type: models.ExecutorTypeLocal,
		Status: models.ExecutorStatusActive,
	}))
	require.NoError(t, harness.taskRepo.CreateExecutorProfile(ctx, &models.ExecutorProfile{
		ID: "managed-cache-profile", ExecutorID: "managed-cache-local", Name: "Local profile",
	}))
	task := &models.Task{
		ID: "model-switch-delivery-task", WorkspaceID: workspaces[0].ID,
		Title: "Model switch delivery", State: v1.TaskStateInProgress,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	require.NoError(t, harness.taskRepo.CreateTask(ctx, task))
	const sessionID = "model-switch-delivery-session"
	createManagedGoCacheSession(
		t, harness.taskRepo, task.ID, sessionID, workspace, models.TaskSessionStateRunning, "",
	)
	previousExecutionID := "previous-" + sessionID
	require.NoError(t, harness.taskRepo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "running-" + sessionID, SessionID: sessionID, TaskID: task.ID,
		ExecutionProfileID: "mock-profile", ExecutorID: "managed-cache-local",
		Runtime: agentruntime.RuntimeStandalone, Status: models.ExecutorRunningStatusRunning,
		Resumable: true, ResumeToken: "provider-session-switch", AgentExecutionID: previousExecutionID,
	}))
	return &modelSwitchDeliveryBackendAppFixture{
		adapter: adapter, manager: manager, backend: backend, server: server,
		eventBus: eventBus, repo: harness.taskRepo, task: task, sessionID: sessionID, workspace: workspace,
	}
}

func (f *modelSwitchDeliveryBackendAppFixture) launchRequest(
	prompt string,
	attachments []v1.MessageAttachment,
) *orchestratorexecutor.LaunchAgentRequest {
	return &orchestratorexecutor.LaunchAgentRequest{
		TaskID: f.task.ID, WorkspaceID: f.task.WorkspaceID, SessionID: f.sessionID,
		AgentProfileID: "mock-profile", ExecutorType: string(models.ExecutorTypeLocal),
		WorkspacePath: f.workspace, PreviousExecutionID: "previous-" + f.sessionID,
		ACPSessionID: "provider-session-switch", TaskDescription: prompt,
		Attachments: attachments, ModelSwitchInput: true, StartAgent: true,
		Metadata: map[string]interface{}{
			lifecycle.MetadataKeyExecutorProfileID: "managed-cache-profile",
			"executor_id":                          "managed-cache-local",
		},
	}
}

type modelSwitchDeliveryAttachmentReader struct {
	failedID string
}

func (reader modelSwitchDeliveryAttachmentReader) OpenClaimed(
	_ context.Context, attachmentID, _, _ string,
) (io.ReadCloser, string, string, int64, error) {
	if attachmentID == reader.failedID {
		return nil, "", "", 0, errors.New("unreadable-file: storage unavailable")
	}
	name := attachmentID + ".txt"
	content := "bytes for " + attachmentID
	return io.NopCloser(strings.NewReader(content)), name, "text/plain", int64(len(content)), nil
}
