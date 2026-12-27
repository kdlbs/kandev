package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	dynamic "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// readySessionWithQueue returns a waiting session with a live, prompt-ready
// runtime and two queued prompts.
func (f attemptFixture) readySessionWithQueue(t *testing.T, id string, autoRun bool) *models.TaskSession {
	t.Helper()
	ctx := context.Background()
	session := seedWaitSession(t, f.repo, id, models.TaskSessionStateWaitingForInput, "")
	session.AgentExecutionID = "execution-" + id
	require.NoError(t, f.repo.UpdateTaskSession(ctx, session))
	require.NoError(t, f.repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: session.ID, SessionID: session.ID, TaskID: session.TaskID,
		AgentExecutionID: session.AgentExecutionID, Status: "ready",
		Metadata: map[string]interface{}{lifecycle.MetadataKeyResourceCircuitIdentity: map[string]interface{}{
			"execution_id": session.AgentExecutionID, "profile_id": waitProfileID,
			"key": dynamic.ResourceKey(dynamic.ScopeProfile, waitProfileID),
		}},
	}))
	markTargetPromptReady(t, f.svc, session.TaskID, session.ID, session.AgentExecutionID)
	identity, err := f.svc.messageQueue.ResolveSessionIdentity(ctx, session.TaskID, session.ID)
	require.NoError(t, err)
	require.NoError(t, f.svc.messageQueue.SetAutoRunForSession(ctx, identity, autoRun))
	// Different senders keep the queue from folding the two prompts into one.
	for sender, content := range []string{"first of " + id, "second of " + id} {
		_, err = f.svc.messageQueue.QueueMessage(ctx, session.ID, session.TaskID, content, "",
			[]string{messagequeue.QueuedByUser, messagequeue.QueuedByAgent}[sender], false, nil)
		require.NoError(t, err)
	}
	require.True(t, f.svc.queueDrainBlockedByFixedProfile(ctx, session.ID))
	return loadWaitSession(t, f.repo, session.ID)
}

func TestFixedProfileAttemptDeliversOneQueuedPrompt(t *testing.T) {
	ctx := context.Background()
	f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
	manager := f.svc.agentManager.(*countingCapacityManager)
	manager.promptDone = make(chan struct{})
	first := f.readySessionWithQueue(t, "one", true)
	second := f.readySessionWithQueue(t, "two", true)

	_, err := f.retry(first.ID)
	require.NoError(t, err)
	waitForCapacityPrompt(t, manager.mockAgentManager)
	_, _ = f.retry(first.ID)
	f.svc.resumeFixedProfileWaits(ctx)
	f.svc.drainQueuedMessageForPromptableSession(ctx, first.ID)

	require.Never(t, func() bool {
		manager.mu.Lock()
		defer manager.mu.Unlock()
		return len(manager.capturedPrompts) != 1
	}, 200*time.Millisecond, 20*time.Millisecond)
	assert.Contains(t, manager.capturedPrompts[0], "first of one")
	assert.Equal(t, 1, f.svc.messageQueue.GetStatus(ctx, first.ID).Count)
	assert.Equal(t, 2, f.svc.messageQueue.GetStatus(ctx, second.ID).Count)
}

func TestFixedProfileAttemptKeepsQueueWhenAutoRunOff(t *testing.T) {
	ctx := context.Background()
	f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
	manager := f.svc.agentManager.(*countingCapacityManager)
	session := f.readySessionWithQueue(t, "paused", false)

	_, err := f.retry(session.ID)
	require.NoError(t, err)

	assert.Nil(t, loadWaitSession(t, f.repo, session.ID).Metadata[fixedProfileWaitMetadataKey])
	assert.Equal(t, 2, f.svc.messageQueue.GetStatus(ctx, session.ID).Count)
	manager.mu.Lock()
	defer manager.mu.Unlock()
	assert.Empty(t, manager.capturedPrompts)
	assert.NoError(t, f.admit(t, session.ID), "the next prompt the user sends uses the permit")
}

func TestFixedProfileAttemptRequiresExplicitAction(t *testing.T) {
	ctx := context.Background()
	for name, manual := range map[string]bool{"user recovery": true, "automatic recovery": false} {
		t.Run(name, func(t *testing.T) {
			f := newAttemptFixture(t, routingerr.CodeQuotaLimited)
			session := seedWaitSession(t, f.repo, "failed", models.TaskSessionStateFailed, "limit reached")
			seedCapacityTaskRepo(t, f.svc, session.TaskID)
			var permitAtLaunch, launched bool
			manager := f.svc.agentManager.(*countingCapacityManager)
			manager.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
				launched = true
				_, permitAtLaunch = f.svc.fixedAttempts.get(session.ID)
				return nil, errors.New("launch failed")
			}

			_, err := f.svc.RecoverSessionWithOptions(ctx, session.TaskID, session.ID, "fresh_start",
				RecoverSessionOptions{ManualAttempt: manual})

			require.Error(t, err)
			require.True(t, launched, "recovery must reach the launch: %v", err)
			assert.Equal(t, manual, permitAtLaunch)
			_, granted := f.svc.fixedAttempts.get(session.ID)
			assert.False(t, granted, "a failed recovery keeps no permit")
		})
	}
}
