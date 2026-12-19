package orchestrator

import (
	"context"
	"errors"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"testing"
	"time"
)

func TestResumeTaskSession_CleanupAdmissionReturnsArchivedConflict(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	taskRepo := newMockTaskRepo()
	agentMgr := &mockAgentManager{
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return nil, lifecycle.ErrTaskCleanupActive
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	now := time.Now().UTC()
	seedTaskAndSession(t, repo, "task-cleanup-conflict", "session-cleanup-conflict", models.TaskSessionStateWaitingForInput)
	session, err := repo.GetTaskSession(ctx, "session-cleanup-conflict")
	if err != nil {
		t.Fatal(err)
	}
	session.AgentProfileID = "profile-1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "er-cleanup-conflict", SessionID: session.ID, TaskID: session.TaskID,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	_, err = svc.ResumeTaskSession(ctx, session.TaskID, session.ID)
	if !errors.Is(err, executor.ErrTaskArchived) {
		t.Fatalf("cleanup admission error = %v, want the archived task conflict", err)
	}
	current, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session state after cleanup conflict = %q, want the pre-resume state", current.State)
	}
	if _, found := models.LoadLastAgentError(current.Metadata); found {
		t.Fatalf("cleanup admission conflict was recorded as an agent failure: %+v", current.Metadata)
	}
	if _, updated := taskRepo.updatedStates[session.TaskID]; updated {
		t.Fatal("cleanup admission conflict wrote task failure state")
	}
}

func TestFailureToastSuppressionMatchesRequestAndExecution(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-toast-suppression", "session-toast-suppression", "step1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	recorded := &recordingEventBus{}
	svc.eventBus = recorded

	const sessionID = "session-toast-suppression"
	suppression := sessionFailureToastSuppression{attemptID: "resume-1", agentExecutionID: "execution-1"}
	svc.suppressToast.Store(sessionID, suppression)
	publish := func(state models.TaskSessionState, attemptID, executionID string) {
		t.Helper()
		session := &models.TaskSession{
			ID: sessionID, TaskID: "task-toast-suppression",
			Metadata: map[string]interface{}{
				models.SessionMetaKeyLastAgentError: models.LastAgentError{
					Message: "startup failed", AttemptID: attemptID, AgentExecutionID: executionID,
				},
			},
		}
		svc.publishTaskSessionStateChanged(
			ctx, session.TaskID, session.ID, models.TaskSessionStateStarting, state, "startup failed", nil, session,
		)
	}
	payload := func(index int) map[string]interface{} {
		t.Helper()
		data, ok := recorded.events[index].event.Data.(map[string]interface{})
		if !ok {
			t.Fatalf("event data type = %T, want map", recorded.events[index].event.Data)
		}
		return data
	}
	lastStatePayload := func() map[string]interface{} {
		t.Helper()
		for index := len(recorded.events) - 1; index >= 0; index-- {
			if recorded.events[index].subject == events.TaskSessionStateChanged {
				return payload(index)
			}
		}
		t.Fatal("no task session state event was published")
		return nil
	}

	publish(models.TaskSessionStateCancelled, "resume-1", "execution-1")
	if _, ok := payload(0)["suppress_toast"]; ok {
		t.Fatal("CANCELLED transition must not consume or use failure-toast suppression")
	}
	if _, ok := svc.suppressToast.Load(sessionID); !ok {
		t.Fatal("CANCELLED transition consumed suppression for a later FAILED event")
	}

	publish(models.TaskSessionStateFailed, "resume-2", "execution-2")
	if _, ok := payload(1)["suppress_toast"]; ok {
		t.Fatal("a different resume request and execution must not inherit suppression")
	}
	if _, ok := svc.suppressToast.Load(sessionID); !ok {
		t.Fatal("unrelated FAILED event consumed suppression for another generation")
	}

	attemptCtx := executor.WithResumeAttemptID(ctx, suppression.attemptID)
	if handled := svc.handleAgentStartFailed(attemptCtx, "task-toast-suppression", sessionID,
		suppression.agentExecutionID, errors.New("startup failed"), true); handled {
		t.Fatal("ordinary resume bootstrap failure should leave the default FAILED transition in control")
	}
	if got, ok := svc.suppressToast.Load(sessionID); !ok || got != suppression {
		t.Fatalf("failure handler stored suppression = %#v, %v; want %#v", got, ok, suppression)
	}
	if err := svc.persistLastAgentError(ctx, watcher.AgentEventData{
		TaskID: "task-toast-suppression", SessionID: sessionID,
		AgentExecutionID: suppression.agentExecutionID, AttemptID: suppression.attemptID,
		ErrorMessage: "startup failed", Phase: models.LaunchErrorPhaseBootstrap,
	}); err != nil {
		t.Fatalf("persist resume startup failure metadata: %v", err)
	}
	failedSession, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("reload session with persisted failure metadata: %v", err)
	}
	lastError, found := models.LoadLastAgentError(failedSession.Metadata)
	if !found || lastError.AttemptID != suppression.attemptID || lastError.AgentExecutionID != suppression.agentExecutionID {
		t.Fatalf("persisted failure identity = %+v, %v; want attempt=%s execution=%s",
			lastError, found, suppression.attemptID, suppression.agentExecutionID)
	}
	svc.publishTaskSessionStateChanged(ctx, failedSession.TaskID, sessionID,
		models.TaskSessionStateStarting, models.TaskSessionStateFailed, "startup failed", nil, failedSession)
	if got := lastStatePayload()["suppress_toast"]; got != true {
		t.Fatalf("matching FAILED event suppress_toast = %v, want true", got)
	}
	if _, ok := svc.suppressToast.Load(sessionID); ok {
		t.Fatal("matching FAILED event did not consume its suppression")
	}

	newer := sessionFailureToastSuppression{attemptID: "resume-2", agentExecutionID: "execution-2"}
	svc.suppressToast.Store(sessionID, newer)
	svc.clearSessionFailureToastSuppression(sessionID, suppression.attemptID)
	if got, ok := svc.suppressToast.Load(sessionID); !ok || got != newer {
		t.Fatalf("stale attempt cleanup changed newer suppression = %#v, %v; want %#v", got, ok, newer)
	}
	svc.clearSessionFailureToastSuppression(sessionID, newer.attemptID)
	if _, ok := svc.suppressToast.Load(sessionID); ok {
		t.Fatal("current attempt cleanup did not remove its exact suppression value")
	}
}
