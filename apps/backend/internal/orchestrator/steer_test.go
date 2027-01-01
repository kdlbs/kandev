package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func newRunningClaudeQueueFixture(t *testing.T, name string) (*Service, *mockAgentManager, *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	taskID := "task-running-claude-" + name
	sessionID := "session-running-claude-" + name
	seedSession(t, repo, taskID, sessionID, "step-1")
	seedExecutorRunning(t, repo, sessionID, taskID, "exec-"+name)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateRunning
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	manager := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step-1"), newMockTaskRepo(), manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	svc.messageCreator = &mockMessageCreator{}
	svc.turnService = &repoTurnService{repo: repo}
	svc.messageQueue.SetAutoMergeEnabled(false)
	setSessionAgentNameForTest(t, svc, sessionID, "claude-acp")
	advertisePromptQueueingForTest(t, svc, sessionID)
	svc.registerBackgroundTask(sessionID, "bg-"+name)
	svc.markForegroundIdle(sessionID)
	return svc, manager, session
}

// TestRunningClaudeQueuesInput pins the withdrawn concurrent-input contract:
// even a running, advertised Claude session reports only the coarse generating
// activity tier and queues ordinary input FIFO through the real user-prompt
// admission path. Queued input drains once the session becomes promptable.
func TestRunningClaudeQueuesInput(t *testing.T) {
	t.Run("admission preserves FIFO and attachments until completion", func(t *testing.T) {
		ctx := context.Background()
		svc, manager, session := newRunningClaudeQueueFixture(t, "drain")

		if got := svc.ForegroundActivity(session.ID); got != v1.ForegroundActivityGenerating {
			t.Fatalf("foreground activity = %q, want generating", got)
		}
		if err := svc.checkSessionPromptable(session.TaskID, session.ID, models.TaskSessionStateRunning); err == nil {
			t.Fatal("running session must reject a concurrent prompt")
		}

		attachment := v1.MessageAttachment{Type: "resource", Name: "note.txt", Data: "bm90ZQ==", MimeType: "text/plain"}
		require.NoError(t, svc.QueueUserPrompt(
			ctx, session.TaskID, session.ID, "queued first", "", false,
			[]v1.MessageAttachment{attachment}, nil, true,
		))
		require.NoError(t, svc.QueueUserPrompt(
			ctx, session.TaskID, session.ID, "queued second", "", false, nil, nil, true,
		))

		status := svc.messageQueue.GetStatus(ctx, session.ID)
		require.NotNil(t, status)
		require.Equal(t, 2, status.Count)
		require.Equal(t, "queued first", status.Entries[0].Content)
		require.Equal(t, "queued second", status.Entries[1].Content)
		require.Len(t, status.Entries[0].Attachments, 1)
		require.Equal(t, "note.txt", status.Entries[0].Attachments[0].Name)
		require.Empty(t, manager.capturedPrompts, "running Claude must not receive a concurrent prompt")
		require.Empty(t, manager.capturedSteerCalls, "steering is withdrawn even when promptQueueing is advertised")

		// Completion makes the session promptable. The real drain path delivers
		// the queued entries once, FIFO, with the attachment intact.
		delivered := make(chan string, 2)
		deliveredAttachments := make(chan int, 2)
		manager.mu.Lock()
		manager.promptAgentFunc = func(ctx context.Context, _ string, prompt string, attachments []v1.MessageAttachment, _ bool) (*executor.PromptResult, error) {
			current, err := svc.repo.GetTaskSession(ctx, session.ID)
			if err != nil {
				return nil, err
			}
			current.State = models.TaskSessionStateWaitingForInput
			if err := svc.repo.UpdateTaskSession(ctx, current); err != nil {
				return nil, err
			}
			delivered <- prompt
			deliveredAttachments <- len(attachments)
			return &executor.PromptResult{}, nil
		}
		manager.mu.Unlock()
		current, err := svc.repo.GetTaskSession(ctx, session.ID)
		require.NoError(t, err)
		current.State = models.TaskSessionStateWaitingForInput
		require.NoError(t, svc.repo.UpdateTaskSession(ctx, current))
		require.True(t, svc.drainQueuedMessageForPromptableSession(ctx, session.ID))

		var prompts []string
		var attachmentCounts []int
		for i := 0; i < 2; i++ {
			select {
			case prompt := <-delivered:
				prompts = append(prompts, prompt)
			case <-time.After(5 * time.Second):
				t.Fatalf("timed out waiting for queued prompt %d: delivered=%q", i+1, prompts)
			}
			select {
			case count := <-deliveredAttachments:
				attachmentCounts = append(attachmentCounts, count)
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for delivered attachment count")
			}
		}
		require.Equal(t, []string{"queued first", "queued second"}, prompts)
		require.Equal(t, []int{1, 0}, attachmentCounts)
		require.Eventually(t, func() bool {
			return svc.messageQueue.GetStatus(ctx, session.ID).Count == 0
		}, 3*time.Second, 10*time.Millisecond)
		manager.mu.Lock()
		defer manager.mu.Unlock()
		require.Len(t, manager.capturedPrompts, 2)
		require.Empty(t, manager.capturedSteerCalls)
	})

	t.Run("Stop pauses queued input without a stale drain", func(t *testing.T) {
		ctx := context.Background()
		svc, manager, session := newRunningClaudeQueueFixture(t, "stop")

		require.NoError(t, svc.QueueUserPrompt(ctx, session.TaskID, session.ID, "queued first", "", false, nil, nil, true))
		require.NoError(t, svc.QueueUserPrompt(ctx, session.TaskID, session.ID, "queued second", "", false, nil, nil, true))
		require.NoError(t, svc.CancelAgent(ctx, session.ID))

		status := svc.messageQueue.GetStatus(ctx, session.ID)
		require.NotNil(t, status)
		require.False(t, status.AutoRun)
		require.Equal(t, 2, status.Count)
		require.Equal(t, "queued first", status.Entries[0].Content)
		require.Equal(t, "queued second", status.Entries[1].Content)

		current, err := svc.repo.GetTaskSession(ctx, session.ID)
		require.NoError(t, err)
		current.State = models.TaskSessionStateWaitingForInput
		require.NoError(t, svc.repo.UpdateTaskSession(ctx, current))
		dispatched, err := svc.DrainQueuedMessageIfAutoRun(ctx, session.ID)
		require.NoError(t, err)
		require.False(t, dispatched, "Stop must suppress an automatic stale drain")
		require.Equal(t, 2, svc.messageQueue.GetStatus(ctx, session.ID).Count)
		require.Empty(t, manager.capturedPrompts)
		require.Empty(t, manager.capturedSteerCalls)
	})
}
