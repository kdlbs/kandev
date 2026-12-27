package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

func newHeldQueueFixture(t *testing.T) *Service {
	t.Helper()
	repo := setupTestRepo(t)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	seedTaskAndSession(t, repo, "task-held", "session-held", models.TaskSessionStateWaitingForInput)
	setTestWakeupHold(t, svc, "stop-1", models.WakeupHoldStateHeld)
	return svc
}

func setTestWakeupHold(t *testing.T, svc *Service, revision string, state models.WakeupHoldState) {
	t.Helper()
	require.NoError(t, svc.repo.SetSessionMetadataKey(t.Context(), "session-held", models.SessionMetaKeyWakeupHold,
		&models.WakeupHold{Revision: revision, State: state}))
}

func testWakeupHoldRevision(t *testing.T, svc *Service) string {
	t.Helper()
	session, err := svc.repo.GetTaskSession(t.Context(), "session-held")
	require.NoError(t, err)
	return wakeupHoldRevision(session)
}

func admitHeldUserMessage(t *testing.T, svc *Service, beforeInsert func()) {
	t.Helper()
	require.NoError(t, svc.WithUserQueueAdmission(t.Context(), "session-held", func() (bool, error) {
		if beforeInsert != nil {
			beforeInsert()
		}
		_, err := svc.messageQueue.QueueMessage(context.Background(), "session-held", "task-held", "continue", "",
			messagequeue.QueuedByUser, false, nil)
		return err == nil, err
	}))
}

// @covers AC-AGENTS-WAKEUP-HOLD-001.3
// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
func TestUserQueueAdmissionEndsWakeupHold(t *testing.T) {
	svc := newHeldQueueFixture(t)
	admitHeldUserMessage(t, svc, nil)
	require.Empty(t, testWakeupHoldRevision(t, svc), "the hold would block the accepted message from draining")
}

// @covers AC-AGENTS-WAKEUP-HOLD-001.3
// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
func TestUserQueueAdmissionKeepsWakeupHold(t *testing.T) {
	t.Run("newer Stop", func(t *testing.T) {
		svc := newHeldQueueFixture(t)
		admitHeldUserMessage(t, svc, func() { setTestWakeupHold(t, svc, "stop-2", models.WakeupHoldStateHeld) })
		require.Equal(t, "stop-2", testWakeupHoldRevision(t, svc))
	})
	t.Run("Stop still settling", func(t *testing.T) {
		svc := newHeldQueueFixture(t)
		setTestWakeupHold(t, svc, "stop-1", models.WakeupHoldStateArming)
		admitHeldUserMessage(t, svc, nil)
		require.Equal(t, "stop-1", testWakeupHoldRevision(t, svc))
	})
	t.Run("Auto-run OFF", func(t *testing.T) {
		svc := newHeldQueueFixture(t)
		require.NoError(t, svc.messageQueue.SetAutoRun(t.Context(), "session-held", false))
		admitHeldUserMessage(t, svc, nil)
		require.Equal(t, "stop-1", testWakeupHoldRevision(t, svc))
	})
	t.Run("message without user provenance", func(t *testing.T) {
		svc := newHeldQueueFixture(t)
		require.NoError(t, svc.QueueUserPrompt(t.Context(), "task-held", "session-held", "peer", "", false, nil, nil, false))
		require.Equal(t, "stop-1", testWakeupHoldRevision(t, svc))
	})
}

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
func TestQueueComposerPromptEndsStopPauseAndHold(t *testing.T) {
	ctx := t.Context()
	svc := newHeldQueueFixture(t)
	_, err := svc.messageQueue.QueueMessage(ctx, "session-held", "task-held", "parked", "",
		messagequeue.QueuedByAgent, false, nil)
	require.NoError(t, err)
	paused, err := svc.messageQueue.PauseAutoRunForStop(ctx, "session-held", true)
	require.NoError(t, err)
	require.True(t, paused)

	resume := svc.CaptureUserQueueResume(ctx, "session-held")
	require.Equal(t, "stop-1", resume.WakeupHoldRevision)
	require.NoError(t, svc.QueueComposerPrompt(ctx, "task-held", "session-held", "continue", "", false, nil, nil, true, resume))

	require.True(t, svc.messageQueue.GetStatus(ctx, "session-held").AutoRun)
	require.Empty(t, testWakeupHoldRevision(t, svc))
}

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
func TestSteerUsesStopIDFromMessageArrival(t *testing.T) {
	const taskID, sessionID = "task-steer-stop", "session-steer-stop"
	for _, queued := range []bool{true, false} {
		for _, newerStop := range []bool{true, false} {
			name := map[bool]string{true: "queued", false: "direct"}[queued] +
				map[bool]string{true: " after newer Stop", false: ""}[newerStop]
			t.Run(name, func(t *testing.T) {
				svc, _ := steerDispatchService(t, taskID, sessionID)
				if queued {
					_, err := svc.messageQueue.QueueMessage(t.Context(), sessionID, taskID, "parked", "",
						messagequeue.QueuedByAgent, false, nil)
					require.NoError(t, err)
				}
				_, err := svc.messageQueue.PauseAutoRunForStop(t.Context(), sessionID, false)
				require.NoError(t, err)
				arrival := svc.CaptureUserQueueResume(t.Context(), sessionID)
				if newerStop {
					_, err = svc.messageQueue.PauseAutoRunForStop(t.Context(), sessionID, false)
					require.NoError(t, err)
				}

				_, err = svc.SteerTask(messagequeue.WithResumeStopID(t.Context(), arrival.StopID),
					taskID, sessionID, "steer", "", false, nil)
				require.NoError(t, err)
				require.Equal(t, !newerStop, svc.messageQueue.GetStatus(t.Context(), sessionID).AutoRun)
			})
		}
	}
}
