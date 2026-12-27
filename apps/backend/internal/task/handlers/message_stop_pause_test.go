package handlers

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type composerStopPauseOrchestrator struct {
	OrchestratorService
	queueCalls    int
	composerCalls int
	lastStopID    string
	queue         *messagequeue.Service
}

func (o *composerStopPauseOrchestrator) QueueUserPrompt(
	ctx context.Context, taskID, sessionID, prompt, model string, planMode bool,
	attachments []v1.MessageAttachment, metadata map[string]interface{}, _ bool,
) error {
	o.queueCalls++
	_, err := o.queue.QueueMessageWithMetadata(ctx, sessionID, taskID, prompt, model, messagequeue.QueuedByUser, planMode, nil, metadata)
	return err
}

func (o *composerStopPauseOrchestrator) QueueComposerPrompt(
	ctx context.Context, taskID, sessionID, prompt, model string, planMode bool,
	attachments []v1.MessageAttachment, metadata map[string]interface{}, _ bool, resume orchestrator.UserQueueResume,
) error {
	o.composerCalls++
	o.lastStopID = resume.StopID
	_, err := o.queue.QueueMessageWithMetadata(
		messagequeue.WithResumeStopID(ctx, resume.StopID),
		sessionID, taskID, prompt, model, messagequeue.QueuedByUser, planMode, nil, metadata,
	)
	return err
}

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
func TestQueueComposerPrompt_ResumesStopPauseWhilePeerQueueDoesNot(t *testing.T) {
	ctx := context.Background()
	repo := messagequeue.NewMemoryRepository()
	queue := messagequeue.NewService(repo, messagequeue.DefaultMaxPerSession, logger.Default())
	_, err := queue.QueueMessage(ctx, "s1", "t1", "parked", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)
	paused, err := queue.PauseAutoRunForStop(ctx, "s1", true)
	require.NoError(t, err)
	require.True(t, paused)
	stopID, err := queue.GetAutoRunStopID(ctx, "s1")
	require.NoError(t, err)
	require.NotEmpty(t, stopID)

	orch := &composerStopPauseOrchestrator{queue: queue}
	h := &MessageHandlers{}

	// Non-composer queue call omits stopID and leaves queue paused.
	require.NoError(t, orch.QueueUserPrompt(ctx, "t1", "s1", "peer", "", false, nil, nil, false))
	assert.False(t, queue.GetStatus(ctx, "s1").AutoRun)

	// Composer queue helper threads stopID and resumes the queue atomically.
	h.orchestrator = orch
	require.NoError(t, h.queueComposerPrompt(ctx, "t1", "s1", "user", "", false, nil, nil, true, orchestrator.UserQueueResume{StopID: stopID}))
	assert.Equal(t, 1, orch.composerCalls)
	assert.Equal(t, stopID, orch.lastStopID)
	assert.True(t, queue.GetStatus(ctx, "s1").AutoRun)
}

func (o *readySessionPromptCapture) CaptureUserQueueResume(context.Context, string) orchestrator.UserQueueResume {
	return o.queueResume
}

func (o *readySessionPromptCapture) FinishUserQueueAdmission(context.Context, string, orchestrator.UserQueueResume) {
}
