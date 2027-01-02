package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertHomeCardPrompt(t *testing.T, prompt string) {
	t.Helper()
	assert.Contains(t, prompt, "HOME CARDS:")
	assert.Contains(t, prompt, "list_home_cards_kandev")
	assert.Contains(t, prompt, "create_home_card_kandev")
	assert.Contains(t, prompt, "apply_home_card_kandev")
}

func TestWrapCreatedSessionPrompt_HomeCardGuidanceFollowsCapability(t *testing.T) {
	session := &models.TaskSession{ID: "session"}
	task := &models.Task{ID: "task"}

	without := (&Service{}).wrapCreatedSessionPrompt(
		context.Background(), "make a card on my Home", "task", "session", session, task,
		false, false, false, false, false, nil, "",
	)
	assert.NotContains(t, without, "list_home_cards_kandev")

	with := (&Service{}).wrapCreatedSessionPrompt(
		context.Background(), "make a card on my Home", "task", "session", session, task,
		false, false, false, false, true, nil, "",
	)
	assertHomeCardPrompt(t, with)
	assert.NotContains(t, with, "create_canvas_kandev")
}

func TestApplyLaunchPromptContext_HomeCardGuidanceFollowsCapability(t *testing.T) {
	without := (&Service{}).applyLaunchPromptContext(context.Background(), launchPromptContext{
		prompt:    "make a card on my Home",
		taskID:    "task",
		sessionID: "session",
	})
	assert.NotContains(t, without, "list_home_cards_kandev")

	with := (&Service{}).applyLaunchPromptContext(context.Background(), launchPromptContext{
		prompt:                  "make a card on my Home",
		taskID:                  "task",
		sessionID:               "session",
		includeHomeCardGuidance: true,
	})
	assertHomeCardPrompt(t, with)
	assert.NotContains(t, with, "create_canvas_kandev")
}

func TestTaskSessionHomeCardGuidanceEnabledRejectsMismatchedPair(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-a", "session-a", models.TaskSessionStateCreated)
	seedTaskAndSession(t, repo, "task-b", "session-b", models.TaskSessionStateCreated)

	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	svc.SetPluginAuthoring(func(context.Context, string, string) bool { return true })
	_, err := svc.TaskSessionHomeCardGuidanceEnabled(context.Background(), "task-a", "session-b")
	require.ErrorIs(t, err, ErrTaskSessionPairMismatch)
}

func TestTaskSessionHomeCardGuidanceEnabledSkipsIOWhenAdmissionAbsent(t *testing.T) {
	repo := setupTestRepo(t)
	// Do not seed task-a/session-b so any authorizeTaskSessionPair / GetTaskSession
	// / ResolveTaskSessionMCPProfile IO would return an error.
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	enabled, err := svc.TaskSessionHomeCardGuidanceEnabled(context.Background(), "task-a", "session-b")
	require.NoError(t, err)
	assert.False(t, enabled)
}

func TestStartCreatedSession_UsesResolvedHomeCardCapabilityForRecordedPrompt(t *testing.T) {
	for _, tt := range []struct {
		name     string
		enabled  bool
		wantCard bool
	}{
		{name: "Home card tools offered", enabled: true, wantCard: true},
		{name: "Home card tools not offered", enabled: false, wantCard: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, "task", "session", models.TaskSessionStateCreated)
			seedExecutorRunning(t, repo, "session", "task", "exec-1")

			taskRepo := newMockTaskRepo()
			taskRepo.tasks["task"] = &v1.Task{
				ID: "task", Title: "Make a Home card", Description: "Make a card on my Home",
				State: v1.TaskStateInProgress,
			}
			agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
			svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
			svc.SetPluginAuthoring(func(context.Context, string, string) bool { return tt.enabled })
			messages := &mockMessageCreator{}
			svc.messageCreator = messages

			_, err := svc.StartCreatedSession(
				ctx, "task", "session", "profile-1", "Make a card on my Home",
				false, false, false, nil, nil,
			)
			require.NoError(t, err)
			require.Len(t, messages.userMessages, 1)
			agentMgr.mu.Lock()
			descriptions := append([]promptCall(nil), agentMgr.setExecutionDescriptionCalls...)
			agentMgr.mu.Unlock()
			require.Len(t, descriptions, 1)
			if tt.wantCard {
				assertHomeCardPrompt(t, messages.userMessages[0].content)
				assertHomeCardPrompt(t, descriptions[0].Prompt)
			} else {
				assert.NotContains(t, messages.userMessages[0].content, "list_home_cards_kandev")
				assert.NotContains(t, descriptions[0].Prompt, "list_home_cards_kandev")
			}
		})
	}
}

func TestStartTask_UsesResolvedHomeCardCapabilityForRecordedAndDispatchedPrompt(t *testing.T) {
	for _, tt := range []struct {
		name     string
		enabled  bool
		wantCard bool
	}{
		{name: "Home card tools offered", enabled: true, wantCard: true},
		{name: "Home card tools not offered", enabled: false, wantCard: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, "task", "completed-session", models.TaskSessionStateCompleted)

			taskRepo := newMockTaskRepo()
			taskRepo.tasks["task"] = &v1.Task{
				ID: "task", Title: "Make a Home card", Description: "Make a card on my Home",
				State: v1.TaskStateInProgress,
			}
			var dispatchedPrompt string
			agentMgr := &mockAgentManager{
				launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
					dispatchedPrompt = req.TaskDescription
					return &executor.LaunchAgentResponse{AgentExecutionID: "exec-1"}, nil
				},
			}
			svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
			svc.SetPluginAuthoring(func(context.Context, string, string) bool { return tt.enabled })
			messages := &mockMessageCreator{}
			svc.messageCreator = messages

			_, err := svc.StartTask(
				ctx, "task", "profile-1", "", "", "", "Make a card on my Home",
				"", false, false, nil,
			)
			require.NoError(t, err)
			require.Len(t, messages.userMessages, 1)
			if tt.wantCard {
				assertHomeCardPrompt(t, messages.userMessages[0].content)
				assertHomeCardPrompt(t, dispatchedPrompt)
			} else {
				assert.NotContains(t, messages.userMessages[0].content, "list_home_cards_kandev")
				assert.NotContains(t, dispatchedPrompt, "list_home_cards_kandev")
			}
			assert.Contains(t, messages.userMessages[0].content, "Make a card on my Home")
			assert.Contains(t, dispatchedPrompt, "Make a card on my Home")
		})
	}
}
