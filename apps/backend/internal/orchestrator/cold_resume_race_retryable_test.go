package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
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

	manager := &restoredExecutionManager{mockAgentManager: svc.agentManager.(*mockAgentManager)}
	svc.agentManager = manager
	registry := svc.resumeAttemptStore()
	attempt, owner := registry.begin(context.Background(), "task-race", "session-race")
	if !owner {
		t.Fatal("expected to own the cold resume")
	}
	defer attempt.finish(registry)
	if err := svc.awaitRacedResume(cancellableResumeContext(attempt), "session-race"); err != nil {
		t.Fatalf("awaitRacedResume() = %v, want nil", err)
	}
	if manager.boundAttempt != attempt.identity() || !svc.resumeAttemptAllowsExecution("session-race", "restored", manager.boundAttempt) {
		t.Fatalf("restored execution callbacks need %q, got %q", attempt.identity(), manager.boundAttempt)
	}
	if got := stops.Load(); got != 0 {
		t.Fatalf("stop calls = %d, want 0", got)
	}
}
