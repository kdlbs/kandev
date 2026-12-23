package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12
func TestGetTaskSessionStatusDoesNotRequestResumeDuringActiveAttempt(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session: %v", err)
	}
	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:                  "runtime1",
		SessionID:           session.ID,
		TaskID:              session.TaskID,
		Status:              "ready",
		Resumable:           true,
		ResumeToken:         "provider-session",
		IdleSuspensionState: models.ExecutorIdleSuspensionSuspended,
		CreatedAt:           now,
		UpdatedAt:           now,
	}); err != nil {
		t.Fatalf("upsert suspended runtime: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateInProgress}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	attempt, owner, err := svc.beginResumeAttempt(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("begin resume attempt: %v", err)
	}
	if !owner {
		t.Fatal("begin resume attempt did not acquire ownership")
	}

	status, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus: %v", err)
	}
	if status.NeedsResume || status.IsIdleSuspended {
		t.Fatalf("active launch exposed passive resume: %+v", status)
	}
	if status.IsAgentRunning {
		t.Fatalf("active launch claimed the agent is already running: %+v", status)
	}
	if !status.IsResumable {
		t.Fatalf("active launch cleared resumability metadata: %+v", status)
	}
	if status.ResumeReason != resumeReasonLaunchInProgress {
		t.Fatalf("ResumeReason = %q, want %q", status.ResumeReason, "launch_in_progress")
	}

	attempt.finish(svc.resumeAttemptStore())
	after, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus after attempt: %v", err)
	}
	if !after.NeedsResume || !after.IsIdleSuspended {
		t.Fatalf("settled idle session did not return to resumable status: %+v", after)
	}
}

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12
func TestGetTaskSessionStatusDoesNotHealStartingDuringActiveAttempt(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateStarting)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session: %v", err)
	}
	staleUpdatedAt := time.Now().UTC().Add(-(executor.AgentStartupGracePeriod + time.Second))
	if _, err := repo.DB().ExecContext(ctx,
		`UPDATE task_sessions SET updated_at = ? WHERE id = ?`, staleUpdatedAt, session.ID,
	); err != nil {
		t.Fatalf("set session startup age: %v", err)
	}
	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:          "runtime1",
		SessionID:   session.ID,
		TaskID:      session.TaskID,
		Status:      "ready",
		Resumable:   true,
		ResumeToken: "provider-session",
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("upsert ready runtime: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateInProgress}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	attempt, owner, err := svc.beginResumeAttempt(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("begin resume attempt: %v", err)
	}
	if !owner {
		t.Fatal("begin resume attempt did not acquire ownership")
	}
	t.Cleanup(func() { attempt.finish(svc.resumeAttemptStore()) })

	status, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus: %v", err)
	}
	if status.State != string(models.TaskSessionStateStarting) {
		t.Fatalf("State = %q, want %q", status.State, models.TaskSessionStateStarting)
	}
	if status.NeedsResume || status.IsIdleSuspended || status.IsAgentRunning {
		t.Fatalf("active launch exposed wrong flags: %+v", status)
	}
	if status.ResumeReason != resumeReasonLaunchInProgress {
		t.Fatalf("ResumeReason = %q, want %q", status.ResumeReason, resumeReasonLaunchInProgress)
	}

	persisted, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if persisted.State != models.TaskSessionStateStarting {
		t.Fatalf("persisted State = %q, want %q", persisted.State, models.TaskSessionStateStarting)
	}
	if state, updated := taskRepo.updatedStates["task1"]; updated {
		t.Fatalf("task state changed to %q during active resume attempt", state)
	}
}

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12
func TestGetTaskSessionStatusCancelledAttemptAllowsResume(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session: %v", err)
	}
	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:                  "runtime1",
		SessionID:           session.ID,
		TaskID:              session.TaskID,
		Status:              "ready",
		Resumable:           true,
		ResumeToken:         "provider-session",
		IdleSuspensionState: models.ExecutorIdleSuspensionSuspended,
		CreatedAt:           now,
		UpdatedAt:           now,
	}); err != nil {
		t.Fatalf("upsert suspended runtime: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateInProgress}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	attempt, owner, err := svc.beginResumeAttempt(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("begin resume attempt: %v", err)
	}
	if !owner {
		t.Fatal("begin resume attempt did not acquire ownership")
	}
	t.Cleanup(func() { attempt.finish(svc.resumeAttemptStore()) })

	if !svc.resumeAttemptStore().invalidate("session1") {
		t.Fatal("invalidate did not cancel active resume attempt")
	}

	status, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus: %v", err)
	}
	if !status.NeedsResume || !status.IsIdleSuspended {
		t.Fatalf("cancelled attempt suppressed resume eligibility: %+v", status)
	}
	if status.ResumeReason == resumeReasonLaunchInProgress {
		t.Fatalf("cancelled attempt still reported %q", resumeReasonLaunchInProgress)
	}
}
