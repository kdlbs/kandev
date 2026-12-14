package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

func newRaceTestService(t *testing.T, ready func() bool, stops *atomic.Int32) *Service {
	t.Helper()
	oldTimeout, oldInterval := agentPromptReadyTimeout, agentPromptReadyInterval
	agentPromptReadyTimeout = 20 * time.Millisecond
	agentPromptReadyInterval = time.Millisecond
	t.Cleanup(func() {
		agentPromptReadyTimeout, agentPromptReadyInterval = oldTimeout, oldInterval
	})

	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-race", "session-race", models.TaskSessionStateWaitingForInput)
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentRunningFn:       func(context.Context, string) bool { return true },
		isAgentReadyFn:         func(context.Context, string) bool { return ready() },
		stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
			stops.Add(1)
			return nil
		},
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task-race"] = &v1.Task{ID: "task-race", Title: "race", State: v1.TaskStateInProgress}
	return createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
}

func TestAwaitRacedResume_TimeoutIsRetryableAndNeverReaps(t *testing.T) {
	var stops atomic.Int32
	svc := newRaceTestService(t, func() bool { return false }, &stops)

	err := svc.awaitRacedResume(context.Background(), "session-race")

	if !errors.Is(err, ErrSessionRuntimeUnavailable) {
		t.Fatalf("err = %v, want it to wrap ErrSessionRuntimeUnavailable", err)
	}
	if !errors.Is(err, ErrAgentNotReadyForPrompt) {
		t.Fatalf("err = %v, want it to wrap ErrAgentNotReadyForPrompt", err)
	}
	if isRetryableSessionRecoveryGuardError(err) {
		t.Fatalf("err = %v, must not impersonate a startup recovery guard error", err)
	}
	if got := stops.Load(); got != 0 {
		t.Fatalf("stop calls = %d, want 0: the raced execution is not ours to reap", got)
	}
}

func TestAwaitRacedResume_ReadyExecutionSucceeds(t *testing.T) {
	var stops atomic.Int32
	svc := newRaceTestService(t, func() bool { return true }, &stops)

	if err := svc.awaitRacedResume(context.Background(), "session-race"); err != nil {
		t.Fatalf("awaitRacedResume() = %v, want nil", err)
	}
	if got := stops.Load(); got != 0 {
		t.Fatalf("stop calls = %d, want 0", got)
	}
}
