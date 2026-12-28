package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/automation"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8

// A resume detaches from the request that asked for it, also when that request
// already holds the task.
func TestResumeAttemptOutlivesTheHoldOfItsCaller(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 'task1'`)
	require.NoError(t, err)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	session, err := repo.GetTaskSession(context.Background(), "session1")
	require.NoError(t, err)

	request, cancelRequest := context.WithCancel(context.Background())
	held, releaseOuter, err := svc.executor.HoldTaskForSession(request, session)
	require.NoError(t, err)
	attempt, started := svc.resumeAttemptStore().begin(held, "task1", "session1")
	require.True(t, started)
	inner, releaseInner, err := svc.executor.HoldTaskForSession(attempt.ctx, session)
	require.NoError(t, err)
	agentStart := executor.UnheldContext(inner)
	releaseInner()
	releaseOuter()
	cancelRequest()
	require.NoError(t, attempt.ctx.Err())
	require.NoError(t, agentStart.Err(), "agent start after the request ended")
	attempt.cancel()
	require.Error(t, agentStart.Err(), "agent start after its attempt was canceled")
}

// A start can name a step that was requested before the task moved.
func TestStartsRefuseAStepOfAnotherWorkflow(t *testing.T) {
	start := func(step string) func(*Service) error {
		return func(svc *Service) error {
			_, err := svc.StartTask(context.Background(), "t1", "profile-1", "", "", "", "go", step, false, false, nil)
			return err
		}
	}
	prepare := func(step string) func(*Service) error {
		return func(svc *Service) error {
			_, err := svc.PrepareTaskSession(context.Background(), "t1", "profile-1", "", "", step, false)
			return err
		}
	}
	for name, tc := range map[string]struct {
		start func(*Service) error
		want  error
	}{
		"start":                         {start("foreign"), executor.ErrTaskMovedBeforeLaunch},
		"prepare":                       {prepare("foreign"), executor.ErrTaskMovedBeforeLaunch},
		"start in a deleted step":       {start("deleted"), wfmodels.ErrWorkflowStepNotFound},
		"preparation of a deleted step": {prepare("deleted"), wfmodels.ErrWorkflowStepNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			repo := setupTestRepo(t)
			seedSession(t, repo, "t1", "s1", "step1")
			steps := newMockStepGetter()
			steps.steps["foreign"] = &wfmodels.WorkflowStep{ID: "foreign", WorkflowID: "wf-source"}
			steps.getStepFunc = func(_ context.Context, id string) (*wfmodels.WorkflowStep, error) {
				if step := steps.steps[id]; step != nil {
					return step, nil
				}
				return nil, wfmodels.ErrWorkflowStepNotFound
			}
			tasks := newMockTaskRepo()
			seedMockTaskState(tasks, "t1", "IN_PROGRESS")
			svc := createTestServiceWithScheduler(repo, steps, tasks, &mockAgentManager{})
			require.ErrorIs(t, tc.start(svc), tc.want)
			task, err := repo.GetTask(context.Background(), "t1")
			require.NoError(t, err)
			require.Equal(t, "step1", task.WorkflowStepID)
			sessions, err := repo.ListTaskSessions(context.Background(), "t1")
			require.NoError(t, err)
			require.Len(t, sessions, 1)
		})
	}
}

func TestAutomationHoldsOnlyTasksOfItsWorkspace(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 'task1'`)
	require.NoError(t, err)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	// Only a task with a repository can use the wrong workspace's authority.
	_, err = repo.DB().Exec(`UPDATE task_sessions SET repository_id = 'repo-1' WHERE id = 'session1'`)
	require.NoError(t, err)
	selected, err := repo.GetTask(context.Background(), "task1")
	require.NoError(t, err)

	_, _, err = svc.holdAutomationTask(context.Background(), &automation.Automation{ID: "a", WorkspaceID: "ws-source"}, selected)
	require.ErrorIs(t, err, executor.ErrTaskMovedBeforeLaunch)
	source := &automation.Automation{ID: "a", WorkspaceID: "ws1"}
	_, release, err := svc.holdAutomationTask(context.Background(), source, selected)
	require.NoError(t, err)
	release()
	_, err = repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws-destination' WHERE id = 'task1'`)
	require.NoError(t, err)
	_, _, err = svc.holdAutomationTask(context.Background(), source, selected)
	require.Error(t, err, "task that moved after it was selected")
}

// The agent asks whether its first prompt may still go out after the start that
// configured it has returned.
func TestInitialPromptAdmissionOutlivesTheHoldOfItsStart(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateCreated)
	_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 'task1'`)
	require.NoError(t, err)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	session, err := repo.GetTaskSession(context.Background(), "session1")
	require.NoError(t, err)
	ctx := context.WithValue(context.Background(), autoStartStepPromptAdmissionKey{}, &autoStartStepPromptAdmission{
		check: func(ctx context.Context) error { return ctx.Err() }, restore: func() {},
	})
	held, release, err := svc.executor.HoldTaskForSession(ctx, session)
	require.NoError(t, err)
	var launch executor.LaunchOptions
	require.NoError(t, svc.configureInitialPromptDispatch(held, "task1", session, "", false, "go", nil, startCreatedSessionOptions{}, &launch))
	release()
	require.Error(t, held.Err())
	require.NoError(t, launch.BeforeInitialPromptDispatch(context.Background(), "execution", "go", nil))
}

// Claiming a deferred launch removes the record that keeps the task in place.
func TestDeferredLaunchHoldsItsTaskWhileItClaims(t *testing.T) {
	ctx := context.Background()
	for name, moved := range map[string]bool{"in place": false, "moved": true} {
		t.Run(name, func(t *testing.T) {
			repo := setupTestRepo(t)
			seedChainStepTask(t, repo, deferredChainTaskID)
			task, err := repo.GetTask(ctx, deferredChainTaskID)
			require.NoError(t, err)
			_, err = repo.DB().Exec(`CREATE TABLE claims (held INTEGER);
				CREATE TRIGGER claim AFTER UPDATE OF metadata ON tasks
				WHEN json_type(OLD.metadata, '$.deferred_launch') IS NOT NULL AND json_type(NEW.metadata, '$.deferred_launch') IS NULL
				BEGIN INSERT INTO claims SELECT COUNT(*) FROM task_runtime_creations WHERE task_id = NEW.id; END`)
			require.NoError(t, err)
			if moved {
				require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-destination", Name: "Destination"}))
				require.NoError(t, repo.CreateRepository(ctx, &models.Repository{ID: "repo", WorkspaceID: "ws-destination", Name: "repo"}))
				_, err = repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws-destination' WHERE id = ?`, deferredChainTaskID)
				require.NoError(t, err)
				require.NoError(t, repo.CreateTaskRepository(ctx, &models.TaskRepository{TaskID: deferredChainTaskID, RepositoryID: "repo", BaseBranch: "main"}))
			}
			launches := newLaunchCounter()
			svc := newDeferredLaunchTestService(t, repo, launches)
			require.True(t, svc.launchDeferredTask(ctx, task, "test.deferred_launch", false))
			require.Equal(t, !moved, launches.awaitLaunch(0))
			var claims []int
			rows, err := repo.DB().Query(`SELECT held FROM claims`)
			require.NoError(t, err)
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var held int
				require.NoError(t, rows.Scan(&held))
				claims = append(claims, held)
			}
			require.NoError(t, rows.Err())
			if moved {
				require.Empty(t, claims)
				return
			}
			require.Equal(t, []int{1}, claims)
			awaitLaunchedSession(t, repo, deferredChainTaskID)
		})
	}
}

// An Office session is stored without the hold of the generic preparation.
func TestPreparationHoldsTheTaskWhileItStoresTheSession(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 't1';
		CREATE TABLE holds (held INTEGER);
		CREATE TRIGGER stored AFTER INSERT ON task_sessions
		BEGIN INSERT INTO holds SELECT COUNT(*) FROM task_runtime_creations WHERE task_id = NEW.task_id; END`)
	require.NoError(t, err)
	tasks := newMockTaskRepo()
	seedMockTaskState(tasks, "t1", "IN_PROGRESS")
	tasks.tasks["t1"].WorkspaceID = "ws1"
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), tasks, &mockAgentManager{})
	_, err = svc.PrepareTaskSession(context.Background(), "t1", "profile-1", "", "", "", false)
	require.NoError(t, err)
	var held, left int
	require.NoError(t, repo.DB().QueryRow(`SELECT held FROM holds`).Scan(&held))
	require.Equal(t, 2, held, "holds of the preparation and of the generic session")
	require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_runtime_creations`).Scan(&left))
	require.Zero(t, left)
}

// Both the check and the work after it see a valid task when it moves in between.
func TestRequestsKeepTheWorkspaceTheyWereAuthorizedFor(t *testing.T) {
	ctx := context.Background()
	launch := func(svc *Service, req LaunchSessionRequest) error {
		req.TaskID = "t1"
		_, err := svc.LaunchSession(ctx, &req)
		return err
	}
	for name, request := range map[string]func(*Service) error{
		"prepare": func(svc *Service) error {
			return launch(svc, LaunchSessionRequest{Intent: IntentPrepare, AgentProfileID: "profile-1"})
		},
		"start created": func(svc *Service) error {
			return launch(svc, LaunchSessionRequest{Intent: IntentStartCreated, SessionID: "s1", Prompt: "go"})
		},
		"restore workspace": func(svc *Service) error {
			return launch(svc, LaunchSessionRequest{Intent: IntentRestoreWorkspace, SessionID: "s1"})
		},
		"fresh start": func(svc *Service) error {
			_, err := svc.RecoverSessionWithOptions(ctx, "t1", "s1", "fresh_start", RecoverSessionOptions{})
			return err
		},
		"launch recovery": func(svc *Service) error {
			_, err := svc.RecoverTaskLaunch(ctx, &TaskLaunchRecoveryRequest{
				TaskID: "t1", TaskRepositoryID: "attachment", Action: models.RecoveryActionRetryDefault, ErrorStamp: "stamp"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo := setupTestRepo(t)
			seedSession(t, repo, "t1", "s1", "step1")
			seedExecutorRunning(t, repo, "s1", "t1", "execution-1")
			_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 't1';
				UPDATE task_sessions SET repository_id = 'repo-1' WHERE id = 's1';
				UPDATE executors_running SET resume_token = 'conversation' WHERE session_id = 's1'`)
			require.NoError(t, err)
			tasks := newMockTaskRepo()
			seedMockTaskState(tasks, "t1", "IN_PROGRESS")
			svc := createTestServiceWithScheduler(repo, newMockStepGetter(), tasks, &mockAgentManager{})
			svc.taskLaunchRecoveryRepo, svc.taskLaunchRecoveryTasks = repo, &taskLaunchRecoveryServiceFake{}
			svc.taskLaunchRecoveryWorktree = taskLaunchRecoveryWorktreeFake{branch: "trunk"}
			allow := func(context.Context, string) error { return nil }
			svc.SetTaskPromptChecker(allow)
			svc.SetSessionPromptChecker(allow)
			svc.SetTaskAccessChecker(func(context.Context, string) error {
				_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws-destination' WHERE id = 't1'`)
				return err
			})
			before, err := repo.GetTaskSession(ctx, "s1")
			require.NoError(t, err)
			require.ErrorIs(t, request(svc), executor.ErrTaskMovedBeforeLaunch)
			sessions, err := repo.ListTaskSessions(ctx, "t1")
			require.NoError(t, err)
			require.Len(t, sessions, 1)
			require.Equal(t, before, sessions[0])
			var token string
			require.NoError(t, repo.DB().QueryRow(`SELECT resume_token FROM executors_running WHERE session_id = 's1'`).Scan(&token))
			require.Equal(t, "conversation", token)
		})
	}
}

type unreadableTaskRepo struct{ sessionExecutorStore }

func (unreadableTaskRepo) GetTask(context.Context, string) (*models.Task, error) {
	return nil, errors.New("database is locked")
}

func TestLaunchNeedsTheTaskItHolds(t *testing.T) {
	svc := &Service{repo: unreadableTaskRepo{}}
	_, err := svc.LaunchSession(context.Background(), &LaunchSessionRequest{TaskID: "t1", Intent: IntentPrepare})
	require.ErrorContains(t, err, "database is locked")
}

// Admission reloads the session after it has changed its metadata. A move in
// between must not pass as the placement that was admitted.
func TestResumeRefusesASessionThatMovedDuringItsAdmission(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedExecutorRunning(t, repo, "s1", "t1", "execution-1")
	_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 't1';
		UPDATE task_sessions SET repository_id = 'repo-source' WHERE id = 's1';
		CREATE TRIGGER moved AFTER UPDATE OF metadata ON task_sessions
		BEGIN UPDATE task_sessions SET repository_id = 'repo-destination' WHERE id = NEW.id; END`)
	require.NoError(t, err)
	session, err := repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	require.True(t, models.SessionStartingConfigCapturePending(session.Metadata))
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	_, err = svc.ResumeTaskSessionWithOptions(ctx, "t1", "s1", executor.ResumeOptions{})
	require.ErrorIs(t, err, executor.ErrTaskMovedBeforeLaunch)
}

// The workspace launch of a prepared session runs after the preparation returned.
func TestPreparedWorkspaceLaunchHoldsItsTask(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 't1'`)
	require.NoError(t, err)
	tasks := newMockTaskRepo()
	seedMockTaskState(tasks, "t1", "IN_PROGRESS")
	tasks.tasks["t1"].WorkspaceID = "ws1"
	held := make(chan int, 1)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), tasks, &mockAgentManager{
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			var count int
			_ = repo.DB().QueryRow(`SELECT COUNT(*) FROM task_runtime_creations WHERE session_id = ''`).Scan(&count)
			held <- count
			return &executor.LaunchAgentResponse{AgentExecutionID: "execution"}, nil
		},
	})
	_, err = svc.PrepareTaskSession(context.Background(), "t1", "profile-1", "", "", "", true)
	require.NoError(t, err)
	select {
	case count := <-held:
		require.GreaterOrEqual(t, count, 1)
	case <-time.After(5 * time.Second):
		t.Fatal("the workspace was not launched")
	}
	require.Eventually(t, func() bool {
		var left int
		return repo.DB().QueryRow(`SELECT COUNT(*) FROM task_runtime_creations`).Scan(&left) == nil && left == 0
	}, 5*time.Second, 10*time.Millisecond)
}

type holdObservingRecoveryService struct {
	*taskLaunchRecoveryServiceFake
	observe func()
}

func (f *holdObservingRecoveryService) UpdateRepositoryBaseBranchFromSystem(
	ctx context.Context, req taskservice.UpdateRepositoryBaseBranchRequest,
) (*models.TaskRepository, error) {
	f.observe()
	return f.taskLaunchRecoveryServiceFake.UpdateRepositoryBaseBranchFromSystem(ctx, req)
}

// Recovery resolves a branch for the source repository, stores it and starts the
// task in its source step.
func TestLaunchRecoveryHoldsTheTaskFromBranchToRelaunch(t *testing.T) {
	const taskID, attachment = "task-held-recovery", "attachment"
	repo := setupTestRepo(t)
	seedTaskLaunchRecoveryFixture(t, repo, taskID, attachment, models.RecoveryActionRetryDefault)
	tasks := newMockTaskRepo()
	seedMockTaskState(tasks, taskID, "FAILED")
	tasks.tasks[taskID].WorkspaceID = "ws-recovery"
	_, err := repo.DB().Exec(`UPDATE tasks SET metadata = json_set(metadata, '$.agent_profile_id', 'profile-1') WHERE id = ?`, taskID)
	require.NoError(t, err)
	held := -1
	fake := &holdObservingRecoveryService{taskLaunchRecoveryServiceFake: &taskLaunchRecoveryServiceFake{}, observe: func() {
		require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_runtime_creations WHERE task_id = ?`, taskID).Scan(&held))
	}}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), tasks, &mockAgentManager{})
	svc.taskLaunchRecoveryRepo, svc.taskLaunchRecoveryTasks = repo, fake
	svc.taskLaunchRecoveryWorktree = taskLaunchRecoveryWorktreeFake{branch: "trunk"}
	_, err = svc.RecoverTaskLaunch(context.Background(), &TaskLaunchRecoveryRequest{
		TaskID: taskID, TaskRepositoryID: attachment, Action: models.RecoveryActionRetryDefault, ErrorStamp: "recovery-stamp",
	})
	require.NoError(t, err)
	require.Equal(t, 1, held)
	var left int
	require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_runtime_creations`).Scan(&left))
	require.Zero(t, left)
}

// Without the task there is nothing to hold, now or in the background launch.
func TestPreparationReportsATaskItCannotRead(t *testing.T) {
	tasks := newMockTaskRepo()
	seedMockTaskState(tasks, "t1", "IN_PROGRESS")
	svc := createTestServiceWithScheduler(setupTestRepo(t), newMockStepGetter(), tasks, &mockAgentManager{})
	_, err := svc.PrepareTaskSession(context.Background(), "t1", "profile-1", "", "", "", true)
	require.Error(t, err)
	_, release, err := svc.executor.HoldTask(context.Background(), nil)
	require.NoError(t, err)
	release()
}

// A foreground start can overtake the background launch of a prepared session.
func TestPreparedLaunchWithoutAReservationKeepsAStartedSession(t *testing.T) {
	for started, want := range map[bool]models.TaskSessionState{true: models.TaskSessionStateRunning, false: models.TaskSessionStateFailed} {
		t.Run(fmt.Sprintf("started=%t", started), func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedSession(t, repo, "t1", "s1", "step1")
			state := models.TaskSessionStateCreated
			if started {
				state = models.TaskSessionStateRunning
			}
			_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 't1';
				CREATE TRIGGER refuse BEFORE INSERT ON task_runtime_creations
				WHEN (SELECT COUNT(*) FROM task_sessions WHERE task_id = NEW.task_id) > 1
				BEGIN SELECT RAISE(ABORT, 'reservation unavailable'); END;
				CREATE TRIGGER started AFTER INSERT ON task_sessions
				BEGIN UPDATE task_sessions SET state = '` + string(state) + `' WHERE id = NEW.id; END`)
			require.NoError(t, err)
			tasks := newMockTaskRepo()
			seedMockTaskState(tasks, "t1", "IN_PROGRESS")
			tasks.tasks["t1"].WorkspaceID = "ws1"
			svc := createTestServiceWithScheduler(repo, newMockStepGetter(), tasks, &mockAgentManager{})
			sessionID, err := svc.PrepareTaskSession(ctx, "t1", "profile-1", "", "", "", true)
			require.NoError(t, err)
			current := func() models.TaskSessionState {
				session, err := repo.GetTaskSession(ctx, sessionID)
				require.NoError(t, err)
				return session.State
			}
			if started {
				require.Never(t, func() bool { return current() != want }, time.Second, 20*time.Millisecond)
				return
			}
			require.Eventually(t, func() bool { return current() == want }, 5*time.Second, 20*time.Millisecond)
		})
	}
}
