package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.2
func TestSessionShutdownDeleteOnce(t *testing.T) {
	ctx := context.Background()

	t.Run("delayed cleanup removes only the target once", func(t *testing.T) {
		const (
			taskID      = "task-delete-once"
			targetID    = "session-delete-target"
			siblingID   = "session-delete-sibling"
			executionID = "execution-delete-target"
		)
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, taskID, targetID, models.TaskSessionStateWaitingForInput)
		now := time.Now().UTC()
		if err := repo.CreateTaskSession(ctx, &models.TaskSession{
			ID: siblingID, TaskID: taskID, State: models.TaskSessionStateWaitingForInput,
			AgentProfileID: "profile-1", StartedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("create sibling session: %v", err)
		}
		workspaceDir := filepath.Join(t.TempDir(), "shared-workspace")
		if err := os.MkdirAll(workspaceDir, 0o755); err != nil {
			t.Fatal(err)
		}
		dirtyFile := filepath.Join(workspaceDir, "dirty.txt")
		if err := os.WriteFile(dirtyFile, []byte("uncommitted work"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := repo.CreateRepository(ctx, &models.Repository{
			ID: "repo-delete-once", WorkspaceID: "ws1", Name: "repo", CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("CreateRepository: %v", err)
		}
		if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
			ID: "env-delete-once", TaskID: taskID, ExecutorType: "worktree",
			WorkspacePath: workspaceDir, Status: models.TaskEnvironmentStatusReady,
			Repos: []*models.TaskEnvironmentRepo{{
				ID: "env-repo-delete-once", RepositoryID: "repo-delete-once",
				WorktreeID: "wt-delete-once", WorktreePath: workspaceDir,
				WorktreeBranch: "feature/x", Status: "active",
			}},
		}); err != nil {
			t.Fatalf("CreateTaskEnvironment: %v", err)
		}
		session, err := repo.GetTaskSession(ctx, targetID)
		if err != nil {
			t.Fatal(err)
		}
		session.TaskEnvironmentID = "env-delete-once"
		if err := repo.UpdateTaskSession(ctx, session); err != nil {
			t.Fatal(err)
		}

		entered := make(chan struct{}, 1)
		release := make(chan struct{})
		var calls atomic.Int32
		manager := &mockAgentManager{
			getExecutionIDForSessionFunc: func(_ context.Context, id string) (string, error) {
				if id == targetID {
					return executionID, nil
				}
				return "", fmt.Errorf("%w: %s", lifecycle.ErrNoExecutionForSession, id)
			},
			stopAgentWithReasonFunc: func(_ context.Context, execution string, reason string, force bool) error {
				calls.Add(1)
				if execution != executionID || reason != lifecycle.StopReasonSessionRemoved || !force {
					t.Errorf("stop call = (%q, %q, %v)", execution, reason, force)
				}
				entered <- struct{}{}
				<-release
				return nil
			},
		}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
		svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
		eventBus := bus.NewMemoryEventBus(testLogger())
		t.Cleanup(eventBus.Close)
		svc.eventBus = eventBus
		var removed []string
		if _, err := eventBus.Subscribe(events.SessionRemoved, func(_ context.Context, event *bus.Event) error {
			data, _ := event.Data.(map[string]interface{})
			if id, _ := data["session_id"].(string); id != "" {
				removed = append(removed, id)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.messageQueue.QueueMessage(ctx, targetID, taskID, "target queued", "", messagequeue.QueuedByUser, false, nil); err != nil {
			t.Fatalf("queue target: %v", err)
		}
		if _, err := svc.messageQueue.QueueMessage(ctx, siblingID, taskID, "sibling queued", "", messagequeue.QueuedByUser, false, nil); err != nil {
			t.Fatalf("queue sibling: %v", err)
		}

		done := make(chan error, 1)
		go func() { done <- svc.DeleteSession(ctx, targetID) }()
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("deletion did not wait for target cleanup")
		}
		if _, err := repo.GetTaskSession(ctx, targetID); err != nil {
			t.Fatal("session row disappeared before cleanup completed")
		}
		close(release)
		if err := <-done; err != nil {
			t.Fatalf("DeleteSession: %v", err)
		}
		if _, err := repo.GetTaskSession(ctx, targetID); err == nil {
			t.Fatal("target session row remained after delete")
		}
		if _, err := repo.GetTaskSession(ctx, siblingID); err != nil {
			t.Fatalf("sibling session was affected: %v", err)
		}
		env, err := repo.GetTaskEnvironment(ctx, "env-delete-once")
		if err != nil {
			t.Fatalf("GetTaskEnvironment: %v", err)
		}
		if len(env.Repos) != 1 || env.Repos[0].WorktreeID != "wt-delete-once" || env.Repos[0].Status != "active" {
			t.Fatalf("task workspace ownership changed: %+v", env)
		}
		if content, err := os.ReadFile(dirtyFile); err != nil || string(content) != "uncommitted work" {
			t.Fatalf("workspace file changed: %q, %v", content, err)
		}
		if calls.Load() != 1 {
			t.Fatalf("stop calls = %d, want 1", calls.Load())
		}
		if len(removed) != 1 || removed[0] != targetID {
			t.Fatalf("removed events = %v, want only %s", removed, targetID)
		}
		if got := svc.messageQueue.GetStatus(ctx, targetID).Count; got != 0 {
			t.Fatalf("target queue count = %d, want 0", got)
		}
		if got := svc.messageQueue.GetStatus(ctx, siblingID).Count; got != 1 {
			t.Fatalf("sibling queue count = %d, want 1", got)
		}
	})

	t.Run("already confirmed absent deletes without stopping", func(t *testing.T) {
		const taskID, sessionID = "task-delete-absent", "session-delete-absent"
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateCompleted)
		manager := &mockAgentManager{}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
		svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
		if err := svc.DeleteSession(ctx, sessionID); err != nil {
			t.Fatalf("DeleteSession: %v", err)
		}
		manager.mu.Lock()
		stopCalls := len(manager.stopAgentWithReasonArgs)
		manager.mu.Unlock()
		if stopCalls != 0 {
			t.Fatalf("already absent session still issued %d stop calls", stopCalls)
		}
		if _, err := repo.GetTaskSession(ctx, sessionID); !errors.Is(err, models.ErrTaskSessionNotFound) {
			t.Fatalf("session lookup after delete = %v, want not found", err)
		}
	})
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3
func TestSessionShutdownLaunchRace(t *testing.T) {
	ctx := context.Background()

	t.Run("deletion claim excludes identity, launch, queue and recovery races", func(t *testing.T) {
		const (
			taskID      = "task-delete-race"
			sessionID   = "session-delete-race"
			executionID = "execution-delete-race"
		)
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
		var stopCalls atomic.Int32
		var launchCalls atomic.Int32
		var startCalls atomic.Int32
		manager := &mockAgentManager{
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return executionID, nil
			},
			stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
				stopCalls.Add(1)
				return nil
			},
			launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
				launchCalls.Add(1)
				return &executor.LaunchAgentResponse{AgentExecutionID: "replacement"}, nil
			},
			startAgentProcessFunc: func(context.Context, string) error {
				startCalls.Add(1)
				return nil
			},
		}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
		svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
		eventBus := bus.NewMemoryEventBus(testLogger())
		t.Cleanup(eventBus.Close)
		svc.eventBus = eventBus
		var removed atomic.Int32
		if _, err := eventBus.Subscribe(events.SessionRemoved, func(context.Context, *bus.Event) error {
			removed.Add(1)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.messageQueue.QueueMessage(ctx, sessionID, taskID, "queued during delete", "", messagequeue.QueuedByUser, false, nil); err != nil {
			t.Fatalf("queue message: %v", err)
		}
		identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, taskID, sessionID)
		if err != nil {
			t.Fatal(err)
		}
		queued, ok, _, err := svc.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
		if err != nil || !ok {
			t.Fatalf("reserve queued: ok=%v err=%v", ok, err)
		}

		repoGate := &shutdownRaceRepo{
			Repository:         repo,
			pauseGetEntered:    make(chan struct{}),
			pauseGetRelease:    make(chan struct{}),
			pauseDeleteEntered: make(chan struct{}),
			pauseDeleteRelease: make(chan struct{}),
		}
		svc.repo = newRepoDouble(repoGate)
		done := make(chan error, 1)
		go func() { done <- svc.DeleteSession(ctx, sessionID) }()
		select {
		case <-repoGate.pauseGetEntered:
		case <-time.After(time.Second):
			t.Fatal("deletion did not pause at admission")
		}

		if err := svc.DeleteSession(ctx, sessionID); !errors.Is(err, ErrSessionOperationBusy) {
			t.Fatalf("duplicate deletion error = %v, want busy", err)
		}
		if _, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
			TaskID: taskID, SessionID: sessionID, Intent: IntentResume,
		}); !errors.Is(err, ErrSessionOperationBusy) {
			t.Fatalf("manual resume error = %v, want busy", err)
		}
		session, err := repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.ensureSessionRunning(ctx, sessionID, session, launchOriginAutomatic); !errors.Is(err, ErrSessionOperationBusy) {
			t.Fatalf("automatic recovery resume error = %v, want busy", err)
		}
		svc.executeQueuedMessageWithReservation(sessionID, queued, nil)
		if stopCalls.Load() != 0 {
			t.Fatalf("refused race started cleanup: stop calls=%d", stopCalls.Load())
		}
		if launchCalls.Load() != 0 || startCalls.Load() != 0 {
			t.Fatalf("launch race reached runtime: launch=%d start=%d", launchCalls.Load(), startCalls.Load())
		}
		close(repoGate.pauseGetRelease)

		select {
		case <-repoGate.pauseDeleteEntered:
		case <-time.After(time.Second):
			t.Fatal("deletion did not pause before commit")
		}
		if err := svc.DeleteSession(ctx, sessionID); !errors.Is(err, ErrSessionOperationBusy) {
			t.Fatalf("duplicate deletion before commit error = %v, want busy", err)
		}
		if _, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
			TaskID: taskID, SessionID: sessionID, Intent: IntentResume,
		}); !errors.Is(err, ErrSessionOperationBusy) {
			t.Fatalf("resume before commit error = %v, want busy", err)
		}
		if stopCalls.Load() != 1 {
			t.Fatalf("stop calls before commit = %d, want 1", stopCalls.Load())
		}
		close(repoGate.pauseDeleteRelease)
		if err := <-done; err != nil {
			t.Fatalf("DeleteSession: %v", err)
		}
		if removed.Load() != 1 {
			t.Fatalf("removed events = %d, want 1", removed.Load())
		}
		if launchCalls.Load() != 0 || startCalls.Load() != 0 {
			t.Fatalf("deletion race revived session: launch=%d start=%d", launchCalls.Load(), startCalls.Load())
		}
		if _, err := repo.GetTaskSession(ctx, sessionID); !errors.Is(err, models.ErrTaskSessionNotFound) {
			t.Fatalf("session lookup after delete = %v, want not found", err)
		}
	})

	t.Run("stale stop completion cannot settle a replacement incarnation", func(t *testing.T) {
		const (
			taskID        = "task-replacement"
			sessionID     = "session-replacement"
			oldExecution  = "execution-old"
			newExecution  = "execution-new"
			newIncarnaton = "replacement-incarnation"
		)
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateRunning)
		var stopCalls atomic.Int32
		manager := &mockAgentManager{
			getExecutionIDForSessionFunc: func(_ context.Context, id string) (string, error) {
				if id == sessionID {
					return oldExecution, nil
				}
				return "", fmt.Errorf("%w: %s", lifecycle.ErrNoExecutionForSession, id)
			},
			stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
				stopCalls.Add(1)
				return nil
			},
		}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
		svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
		session, err := repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := svc.executor.PrepareSessionStop(ctx, sessionID, "old stop", false)
		if err != nil {
			t.Fatalf("PrepareSessionStop: %v", err)
		}
		if err := svc.DeleteSession(ctx, sessionID); err != nil {
			t.Fatalf("DeleteSession old session: %v", err)
		}
		if _, err := repo.DB().ExecContext(ctx,
			`DELETE FROM agent_delivery_cleanup_jobs WHERE session_id = ?`, sessionID,
		); err != nil {
			t.Fatalf("complete delivery retirement before replacement: %v", err)
		}
		now := time.Now().UTC()
		if err := repo.CreateTaskSession(ctx, &models.TaskSession{
			ID: sessionID, TaskID: taskID, State: models.TaskSessionStateWaitingForInput,
			AgentProfileID: "profile-1", QueueIncarnationID: newIncarnaton,
			StartedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("create replacement session: %v", err)
		}
		svc.registerBackgroundWork(sessionID, "replacement-tool", newExecution, "replacement-work")
		beforeStops := stopCalls.Load()
		svc.settleConfirmedSessionStop(ctx, plan, sessionID, nil)
		if !svc.hasBackgroundTask(sessionID, "replacement-tool", newExecution) {
			t.Fatal("stale completion settled replacement session background work")
		}
		if stopCalls.Load() != beforeStops {
			t.Fatal("stale completion stopped or repeated work for the replacement")
		}
		replacement, err := repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			t.Fatal(err)
		}
		if replacement.QueueIncarnationID != newIncarnaton || replacement.State != models.TaskSessionStateWaitingForInput {
			t.Fatalf("replacement session was mutated: %+v", replacement)
		}
		if session.QueueIncarnationID == replacement.QueueIncarnationID {
			t.Fatal("test fixture did not replace the session incarnation")
		}
	})
}

type shutdownRaceRepo struct {
	Repository         *sqliterepo.Repository
	pauseGetEntered    chan struct{}
	pauseGetRelease    chan struct{}
	pauseDeleteEntered chan struct{}
	pauseDeleteRelease chan struct{}
	getPaused          atomic.Bool
	deletePaused       atomic.Bool
}

func (r *shutdownRaceRepo) pauseGet() {
	if r.pauseGetEntered != nil && r.getPaused.CompareAndSwap(false, true) {
		close(r.pauseGetEntered)
		<-r.pauseGetRelease
	}
}

func (r *shutdownRaceRepo) pauseDelete() {
	if r.pauseDeleteEntered != nil && r.deletePaused.CompareAndSwap(false, true) {
		close(r.pauseDeleteEntered)
		<-r.pauseDeleteRelease
	}
}

func (r *shutdownRaceRepo) GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error) {
	r.pauseGet()
	return r.Repository.GetTaskSession(ctx, id)
}

func (r *shutdownRaceRepo) DeleteTaskSession(ctx context.Context, session *models.TaskSession) error {
	r.pauseDelete()
	return r.Repository.DeleteTaskSession(ctx, session)
}

func (r *shutdownRaceRepo) DeleteTaskSessionWithAttachments(
	ctx context.Context,
	session *models.TaskSession,
) ([]*models.TaskMessageAttachment, error) {
	r.pauseDelete()
	return r.Repository.DeleteTaskSessionWithAttachments(ctx, session)
}
