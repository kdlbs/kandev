package orchestrator

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

func TestColdResumeSession_CeilingRefusalKeepsStartupAttemptOwnership(t *testing.T) {
	ctx := context.Background()
	svc, repo := newServiceWithCeiling(t, 1)
	seedTaskAndSession(t, repo, "task-cold-refused", "session-cold-refused", models.TaskSessionStateWaitingForInput)
	session, err := repo.GetTaskSession(ctx, "session-cold-refused")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}

	decision := svc.sessionCeiling.admit(ctx, admissionRequest{
		taskID: "task-held", sessionID: "session-held", origin: launchOriginAutomatic, seam: "test",
	})
	if !decision.admitted {
		t.Fatal("failed to occupy the only session-ceiling slot")
	}

	startupAttempt, owner, err := svc.beginResumeAttempt(ctx, session.TaskID, session.ID)
	if err != nil || !owner || startupAttempt == nil {
		t.Fatalf("begin resume attempt: attempt=%v owner=%t err=%v", startupAttempt, owner, err)
	}
	t.Cleanup(func() { startupAttempt.finish(svc.resumeAttemptStore()) })

	got, err := svc.coldResumeSession(ctx, session.ID, session, false, startupAttempt, launchOriginAutomatic)
	if _, ok := isSeam3Refusal(err); !ok {
		t.Fatalf("cold resume error = %v, want a seam-3 refusal", err)
	}
	if got != startupAttempt {
		t.Fatalf("cold resume returned attempt %p, want the registered attempt %p", got, startupAttempt)
	}
	if current, ok := svc.resumeAttemptStore().current(session.ID); !ok || current != startupAttempt {
		t.Fatal("the startup attempt was lost after a ceiling refusal")
	}
}

// TestEnsureSessionRunning_ColdResumeReapsAndRetriesOnPromptReadyTimeout pins
// down a self-healing gap specific to the "kandev restart" cold-resume path:
// when the backend restarts, the in-memory execution store is empty even
// though a resumable executors_running row survives in the DB. The very
// first ensureSessionRunning call for such a session (the task-open
// auto-resume in session_ensure.go's tryEnsureExecution, which has no
// external retry — failures are only logged) takes the "no execution
// tracked yet" branch: it calls ResumeSession once and waits once for
// prompt-readiness.
//
// The sibling branch just above it (an execution IS already tracked but
// isn't prompt-ready) self-heals on the same timeout by reaping the stuck
// execution and relaunching — see reapPromptUnreadyExecution's call site a
// few lines up. The cold-resume branch had no equivalent: a launch that
// hangs past agentPromptReadyTimeout on its first attempt returned the bare
// timeout error with no reap-and-retry, even though the exact same recovery
// this test drives (stop the wedged execution, relaunch, wait again) is
// already proven safe elsewhere (TestResumeTaskSession_ReapsPromptDeadExecutionAndRelaunches).
func TestEnsureSessionRunning_ColdResumeReapsAndRetriesOnPromptReadyTimeout(t *testing.T) {
	oldReadyTimeout := agentPromptReadyTimeout
	oldReadyInterval := agentPromptReadyInterval
	agentPromptReadyTimeout = 20 * time.Millisecond
	agentPromptReadyInterval = time.Millisecond
	t.Cleanup(func() {
		agentPromptReadyTimeout = oldReadyTimeout
		agentPromptReadyInterval = oldReadyInterval
	})

	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	// Surviving executors_running row, no in-memory execution — the shape
	// left behind by a backend restart.
	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               "er1",
		SessionID:        "session1",
		TaskID:           "task1",
		AgentExecutionID: "exec-wedged",
		Status:           "running",
		Resumable:        true,
		ResumeToken:      "resume-token-123",
		CreatedAt:        now,
		UpdatedAt:        now,
	}); err != nil {
		t.Fatalf("failed to seed executor running: %v", err)
	}

	// Both launch attempts flip the session's DB state to WAITING_FOR_INPUT
	// promptly (so waitForSessionReady never falls back to the 6-minute
	// constants.AgentLaunchTimeout in this test) — only agent-level
	// prompt-readiness (isAgentReadyFn) distinguishes the wedged first
	// attempt from the healthy replacement.
	//
	// The launch goroutines below are bound to the test lifetime via
	// launchCtx/launchWG: without that, a goroutine can still be polling
	// (and calling into the test repo) after setupTestRepo's own t.Cleanup
	// closes the database, which panics or logs after test completion.
	// t.Cleanup runs LIFO, so this cancel-and-wait cleanup (registered after
	// setupTestRepo's) drains every goroutine before the repo closes.
	var launchCalls atomic.Int32
	launchCtx, cancelLaunches := context.WithCancel(ctx)
	var launchWG sync.WaitGroup
	t.Cleanup(func() {
		cancelLaunches()
		launchWG.Wait()
	})
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentRunningFn: func(_ context.Context, _ string) bool {
			return false
		},
		isAgentReadyFn: func(_ context.Context, _ string) bool {
			// Only the reap-and-retry relaunch (attempt 2+) ever reports ready.
			return launchCalls.Load() >= 2
		},
		stopAgentWithReasonFunc: func(_ context.Context, _ string, _ string, _ bool) error {
			return nil
		},
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			n := launchCalls.Add(1)
			launchWG.Add(1)
			go func(sessID string) {
				defer launchWG.Done()
				tick := time.NewTicker(time.Millisecond)
				defer tick.Stop()
				timeout := time.After(5 * time.Second)
				for {
					select {
					case <-launchCtx.Done():
						return
					case <-tick.C:
						sess, err := repo.GetTaskSession(launchCtx, sessID)
						if err == nil && sess != nil && sess.State == models.TaskSessionStateStarting {
							sess.State = models.TaskSessionStateWaitingForInput
							sess.UpdatedAt = time.Now().UTC()
							_ = repo.UpdateTaskSession(launchCtx, sess)
							return
						}
					case <-timeout:
						return
					}
				}
			}(req.SessionID)
			if n == 1 {
				// First attempt: session state flips fine, but the agent
				// process never reports prompt-ready — the wedged-resume
				// shape this test targets.
				return &executor.LaunchAgentResponse{AgentExecutionID: "exec-wedged-relaunch"}, nil
			}
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-replacement"}, nil
		},
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{
		ID:    "task1",
		Title: "Test Task",
		State: v1.TaskStateInProgress,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestExecutorActor(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	session, err = repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("reload: %v", err)
	}

	if err := svc.ensureSessionRunning(ctx, "session1", session, launchOriginManual); err != nil {
		t.Fatalf("expected cold resume to reap the wedged launch and retry, got: %v", err)
	}
	if got := launchCalls.Load(); got != 2 {
		t.Fatalf("expected a reap-and-retry relaunch (2 LaunchAgent calls), got %d", got)
	}
}
