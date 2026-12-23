package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestModelSwitchDeliveryPromptTask(t *testing.T) {
	attachments := []v1.MessageAttachment{
		{Type: "image", AttachmentID: "image-1", Name: "screen.png", MimeType: "image/png", SizeBytes: 12, DeliveryMode: "prompt"},
		{Type: "resource", AttachmentID: "file-1", Name: "notes.txt", MimeType: "text/plain", SizeBytes: 6, DeliveryMode: "path"},
	}
	tests := []struct {
		name   string
		prompt string
		run    func(*testing.T, []v1.MessageAttachment) *executor.LaunchAgentRequest
	}{
		{
			name:   "direct message",
			prompt: "direct model-switch prompt",
			run:    runDirectModelSwitchPrompt,
		},
		{
			name:   "queued message",
			prompt: "queued model-switch prompt",
			run:    runQueuedModelSwitchPrompt,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			launched := test.run(t, attachments)
			if launched == nil {
				t.Fatal("model-switch fallback did not launch")
			}
			if launched.TaskDescription != test.prompt {
				t.Fatalf("TaskDescription = %q, want %q", launched.TaskDescription, test.prompt)
			}
			if len(launched.Attachments) != len(attachments) {
				t.Fatalf("Attachments = %#v, want %d ordered descriptors", launched.Attachments, len(attachments))
			}
			for i, want := range attachments {
				if got := launched.Attachments[i]; got != want {
					t.Fatalf("Attachments[%d] = %#v, want %#v", i, got, want)
				}
			}
		})
	}
}

func TestModelSwitchDeliveryInPlacePromptTask(t *testing.T) {
	fixture := newModelSwitchDeliveryFixture(t)
	fixture.manager.setSessionModelSupported = true
	attachments := []v1.MessageAttachment{
		{Type: "image", AttachmentID: "image-1", Name: "screen.png", DeliveryMode: "prompt"},
		{Type: "resource", AttachmentID: "file-1", Name: "notes.txt", DeliveryMode: "path"},
	}
	var gotPrompt string
	var gotAttachments []v1.MessageAttachment
	fixture.manager.promptAgentFunc = func(
		_ context.Context,
		_ string,
		prompt string,
		promptAttachments []v1.MessageAttachment,
		_ bool,
	) (*executor.PromptResult, error) {
		gotPrompt = prompt
		gotAttachments = append([]v1.MessageAttachment(nil), promptAttachments...)
		return &executor.PromptResult{}, nil
	}

	_, err := fixture.svc.promptTask(
		context.Background(), fixture.taskID, fixture.sessionID, "in-place model-switch prompt", "new-model", false,
		attachments, false, launchOriginManual, promptTaskOptions{},
	)
	if err != nil {
		t.Fatalf("in-place model-switch promptTask: %v", err)
	}
	if gotPrompt != "in-place model-switch prompt" {
		t.Fatalf("PromptAgent text = %q, want in-place model-switch prompt", gotPrompt)
	}
	if len(gotAttachments) != len(attachments) {
		t.Fatalf("PromptAgent attachments = %#v, want %d ordered descriptors", gotAttachments, len(attachments))
	}
	for i, want := range attachments {
		if got := gotAttachments[i]; got != want {
			t.Fatalf("PromptAgent attachments[%d] = %#v, want %#v", i, got, want)
		}
	}
	if got := len(fixture.manager.capturedPromptCalls); got != 1 {
		t.Fatalf("PromptAgent calls = %d, want one", got)
	}
}

type modelSwitchDeliveryFixture struct {
	svc       *Service
	manager   *mockAgentManager
	taskID    string
	sessionID string
}

func newModelSwitchDeliveryFixture(t *testing.T) *modelSwitchDeliveryFixture {
	t.Helper()
	ctx := context.Background()
	const taskID, sessionID = "task-model-switch-delivery", "session-model-switch-delivery"
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	session.AgentProfileSnapshot = map[string]interface{}{"model": "old-model"}
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session model: %v", err)
	}
	seedExecutorRunning(t, repo, sessionID, taskID, "old-execution")
	manager := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			if err := repo.UpsertExecutorRunning(context.Background(), &models.ExecutorRunning{
				ID: sessionID, SessionID: sessionID, TaskID: taskID,
				AgentExecutionID: "replacement-execution", Status: "starting",
			}); err != nil {
				return nil, err
			}
			return &executor.LaunchAgentResponse{AgentExecutionID: "replacement-execution"}, nil
		},
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks[taskID] = &v1.Task{ID: taskID, State: v1.TaskStateInProgress}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	svc.turnService = &repoTurnService{repo: repo}
	return &modelSwitchDeliveryFixture{svc: svc, manager: manager, taskID: taskID, sessionID: sessionID}
}

func runDirectModelSwitchPrompt(
	t *testing.T,
	attachments []v1.MessageAttachment,
) *executor.LaunchAgentRequest {
	t.Helper()
	fixture := newModelSwitchDeliveryFixture(t)
	var launched *executor.LaunchAgentRequest
	launch := fixture.manager.launchAgentFunc
	fixture.manager.launchAgentFunc = func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		launched = req
		return launch(context.Background(), req)
	}
	_, err := fixture.svc.promptTask(
		context.Background(), fixture.taskID, fixture.sessionID, "direct model-switch prompt", "new-model", false,
		attachments, false, launchOriginManual, promptTaskOptions{},
	)
	if err != nil {
		t.Fatalf("direct promptTask: %v", err)
	}
	return launched
}

func runQueuedModelSwitchPrompt(
	t *testing.T,
	attachments []v1.MessageAttachment,
) *executor.LaunchAgentRequest {
	t.Helper()
	queued := newQueuedModelSwitchPauseFixture(t, false, nil, nil, attachments)
	var launched *executor.LaunchAgentRequest
	launch := queued.manager.launchAgentFunc
	queued.manager.launchAgentFunc = func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		launched = req
		return launch(context.Background(), req)
	}
	if err := queued.promptTask(context.Background()); err != nil {
		t.Fatalf("queued promptTask: %v", err)
	}
	return launched
}
