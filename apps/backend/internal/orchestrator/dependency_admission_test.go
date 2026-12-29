package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	admissionFeeder = "step-todo"
	admissionTarget = "step-build"
	admissionDone   = "step-done"
)

// listingStepGetter adds the step listing that the task service needs to find
// the steps that pull from a feeder.
type listingStepGetter struct {
	*mockStepGetter
	mu      sync.Mutex
	nextErr error
}

func (g *listingStepGetter) ListStepsByWorkflow(_ context.Context, workflowID string) ([]*wfmodels.WorkflowStep, error) {
	g.mu.Lock()
	if g.nextErr != nil {
		err := g.nextErr
		g.nextErr = nil
		g.mu.Unlock()
		return nil, err
	}
	g.mu.Unlock()
	var steps []*wfmodels.WorkflowStep
	for _, step := range g.steps {
		if step.WorkflowID == workflowID {
			steps = append(steps, step)
		}
	}
	return steps, nil
}

// dependencyAdmissionFixture runs the real task service, dependency store and
// orchestrator on one event bus. Only the agent runtime is replaced.
type dependencyAdmissionFixture struct {
	ctx      context.Context
	repo     *sqliterepo.Repository
	blockers *officesqlite.Repository
	tasks    *taskservice.Service
	taskRepo *mockTaskRepo
	steps    *mockStepGetter
	stepList *listingStepGetter
	svc      *Service
	launches *launchCounter
}

func newDependencyAdmissionFixture(t *testing.T) *dependencyAdmissionFixture {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws1", Name: "Test", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf1", WorkspaceID: "ws1", Name: "WF", CreatedAt: now, UpdatedAt: now}))
	blockers, err := officesqlite.NewWithDB(repo.DBX(), repo.DBX(), nil)
	require.NoError(t, err)

	steps := newMockStepGetter()
	steps.steps[admissionFeeder] = &wfmodels.WorkflowStep{ID: admissionFeeder, WorkflowID: "wf1", Name: "Todo", Position: 0}
	steps.steps[admissionTarget] = &wfmodels.WorkflowStep{
		ID: admissionTarget, WorkflowID: "wf1", Name: "Build", Position: 1,
		WIPLimit: 1, PullFromStepID: admissionFeeder, Events: autoStartEvents(),
	}
	steps.steps[admissionDone] = &wfmodels.WorkflowStep{ID: admissionDone, WorkflowID: "wf1", Name: "Done", Position: 2}
	stepList := &listingStepGetter{mockStepGetter: steps}

	log := testLogger()
	eventBus := bus.NewMemoryEventBus(log)
	tasks := taskservice.NewService(taskservice.Repos{
		Tasks: repo, TaskRepos: repo, Workspaces: repo, Workflows: repo, Messages: repo,
		Turns: repo, Sessions: repo, Executors: repo, TaskEnvironments: repo,
	}, eventBus, log, taskservice.RepositoryDiscoveryConfig{})
	tasks.SetWorkflowStepGetter(stepList)
	tasks.SetBlockerRepository(blockers)

	launches := newLaunchCounter()
	taskRepo := newMockTaskRepo()
	svc := createTestServiceWithScheduler(repo, steps, taskRepo, &mockAgentManager{
		repoForExecutionLookup: repo,
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launches.record()
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-1"}, nil
		},
	})
	svc.dependencyLaunchSweeper = newDependencyLaunchSweeper()
	svc.eventBus = eventBus
	svc.SetTaskDependencyReader(tasks)
	svc.SetFeederPullReconciler(tasks)
	svc.SetWorkflowStepGetter(steps)
	watch := watcher.NewWatcher(eventBus, watcher.EventHandlers{
		OnTaskStateChanged:  svc.handleTaskStateChanged,
		OnTaskMoved:         svc.handleTaskMoved,
		OnTaskQueuePromoted: svc.handleTaskQueuePromoted,
	}, "", log)
	require.NoError(t, watch.Start(ctx))
	t.Cleanup(func() { require.NoError(t, watch.Stop()) })

	return &dependencyAdmissionFixture{
		ctx: ctx, repo: repo, blockers: blockers, tasks: tasks, taskRepo: taskRepo,
		steps: steps, stepList: stepList, svc: svc, launches: launches,
	}
}

func autoStartEvents() wfmodels.StepEvents {
	return wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}}
}

func startWhenUnblocked() map[string]interface{} {
	return map[string]interface{}{
		models.MetaKeyDeferredLaunch: map[string]interface{}{
			"intent": "start", "agent_profile_id": "profile1", "prompt": "do the work",
			models.DeferredLaunchStartWhenUnblockedKey: true,
		},
	}
}

func (f *dependencyAdmissionFixture) addTask(
	t *testing.T, id, stepID string, position int, metadata map[string]interface{}, dependsOn ...string,
) {
	t.Helper()
	task := &models.Task{
		ID: id, WorkspaceID: "ws1", WorkflowID: "wf1", WorkflowStepID: stepID, Title: id, Description: "desc",
		State: v1.TaskStateTODO, WIPAdmitted: true, Metadata: metadata,
	}
	require.NoError(t, f.repo.CreateTask(f.ctx, task))
	task.Position = position
	require.NoError(t, f.repo.UpdateTaskWithExplicitPosition(f.ctx, task))
	f.taskRepo.tasks[id] = &v1.Task{ID: id, WorkspaceID: "ws1", WorkflowID: "wf1", Title: id, Description: "desc", State: v1.TaskStateTODO}
	for _, predecessor := range dependsOn {
		require.NoError(t, f.blockers.CreateTaskBlocker(f.ctx, &officemodels.TaskBlocker{TaskID: id, BlockerTaskID: predecessor}))
	}
}

func (f *dependencyAdmissionFixture) finish(t *testing.T, id string, state v1.TaskState) {
	t.Helper()
	_, err := f.tasks.UpdateTaskState(f.ctx, id, state)
	require.NoError(t, err)
}

func (f *dependencyAdmissionFixture) requireStep(t *testing.T, id, stepID string) {
	t.Helper()
	task, err := f.repo.GetTask(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, stepID, task.WorkflowStepID, "step of %s", id)
	require.Empty(t, task.QueuedForStepID)
}

// requireStartedOnce waits for the detached launch and then proves that no
// second session follows it.
func (f *dependencyAdmissionFixture) requireStartedOnce(t *testing.T, id string) {
	t.Helper()
	require.True(t, f.launches.awaitLaunch(0), "%s was not started", id)
	awaitLaunchedSession(t, f.repo, id)
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, 1, sessionCount(t, f.repo, id))
	require.Equal(t, 1, f.launches.count())
}

func (f *dependencyAdmissionFixture) requireNotStarted(t *testing.T, id string) {
	t.Helper()
	time.Sleep(50 * time.Millisecond)
	require.Zero(t, sessionCount(t, f.repo, id), "%s must not have a session", id)
	require.Zero(t, f.launches.count())
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.12
func TestVacancyPullSkipsBlockedTasks(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.steps.steps[admissionTarget].Events = wfmodels.StepEvents{}
	f.addTask(t, "predecessor", admissionDone, 0, nil)
	f.addTask(t, "blocked", admissionFeeder, 0, nil, "predecessor")

	f.svc.workflowStore.pullNextTaskOnVacate(f.ctx, admissionTarget, "")
	f.requireStep(t, "blocked", admissionFeeder)

	f.addTask(t, "ready", admissionFeeder, 1, nil)
	f.svc.workflowStore.pullNextTaskOnVacate(f.ctx, admissionTarget, "")
	f.requireStep(t, "blocked", admissionFeeder)
	f.requireStep(t, "ready", admissionTarget)
}

// A, B and C form a chain and wait in the order C, B, A for one slot.
//
// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.12
// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13
func TestChainRunsThroughOneSlotAgainstBoardOrder(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.steps.steps[admissionTarget].Events = wfmodels.StepEvents{}
	f.addTask(t, "a", admissionFeeder, 2, nil)
	f.addTask(t, "b", admissionFeeder, 1, nil, "a")
	f.addTask(t, "c", admissionFeeder, 0, nil, "b")

	f.tasks.ReconcileVacatedStep(f.ctx, admissionTarget)
	f.requireStep(t, "a", admissionTarget)
	f.requireStep(t, "b", admissionFeeder)
	f.requireStep(t, "c", admissionFeeder)

	// The slot opens before the state change resolves the dependency.
	_, err := f.tasks.MoveTask(f.ctx, "a", "wf1", admissionDone, 0)
	require.NoError(t, err)
	f.requireStep(t, "b", admissionFeeder)
	f.finish(t, "a", v1.TaskStateCompleted)
	f.requireStep(t, "b", admissionTarget)
	f.requireStep(t, "c", admissionFeeder)

	// The dependency resolves before the slot opens.
	f.finish(t, "b", v1.TaskStateCompleted)
	f.requireStep(t, "c", admissionFeeder)
	_, err = f.tasks.MoveTask(f.ctx, "b", "wf1", admissionDone, 0)
	require.NoError(t, err)
	f.requireStep(t, "c", admissionTarget)
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13
func TestStartWhenUnblockedStartsOnceAfterAdmission(t *testing.T) {
	for name, events := range map[string]wfmodels.StepEvents{
		"step starts agents":             autoStartEvents(),
		"step leaves starts to the task": {},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDependencyAdmissionFixture(t)
			f.steps.steps[admissionTarget].Events = events
			f.addTask(t, "predecessor", admissionDone, 0, nil)
			f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "predecessor")

			f.finish(t, "predecessor", v1.TaskStateCompleted)

			f.requireStep(t, "dependent", admissionTarget)
			f.requireStartedOnce(t, "dependent")
		})
	}
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13
func TestStartWhenUnblockedWaitsForTheSlotInsteadOfStartingInTheFeeder(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.addTask(t, "predecessor", admissionTarget, 0, nil)
	f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "predecessor")

	f.finish(t, "predecessor", v1.TaskStateCompleted)
	f.requireStep(t, "dependent", admissionFeeder)
	f.requireNotStarted(t, "dependent")

	_, err := f.tasks.MoveTask(f.ctx, "predecessor", "wf1", admissionDone, 0)
	require.NoError(t, err)
	f.requireStep(t, "dependent", admissionTarget)
	f.requireStartedOnce(t, "dependent")
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13
func TestConcurrentResolutionsAdmitAndStartTheTaskOnce(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	predecessors := []string{"predecessor-1", "predecessor-2"}
	for i, id := range predecessors {
		f.addTask(t, id, admissionDone, i, nil)
		require.NoError(t, f.repo.UpdateTaskState(f.ctx, id, v1.TaskStateCompleted))
	}
	f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), predecessors...)
	f.addTask(t, "next", admissionFeeder, 1, nil)

	start := make(chan struct{})
	var handlers sync.WaitGroup
	for _, id := range predecessors {
		handlers.Add(1)
		go func() {
			defer handlers.Done()
			<-start
			f.svc.handleTaskDependenciesForTerminalState(f.ctx, id, v1.TaskStateCompleted)
		}()
	}
	handlers.Add(1)
	go func() {
		defer handlers.Done()
		<-start
		f.svc.workflowStore.pullNextTaskOnVacate(f.ctx, admissionTarget, "")
	}()
	close(start)
	handlers.Wait()

	f.requireStep(t, "dependent", admissionTarget)
	f.requireStep(t, "next", admissionFeeder)
	f.requireStartedOnce(t, "dependent")
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13
func TestStartupAdmitsTaskUnblockedWhileDown(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.addTask(t, "predecessor", admissionDone, 0, nil)
	require.NoError(t, f.repo.UpdateTaskState(f.ctx, "predecessor", v1.TaskStateCompleted))
	f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "predecessor")

	f.svc.reconcilePendingDependencyLaunches(f.ctx)

	f.requireStep(t, "dependent", admissionTarget)
	f.requireStartedOnce(t, "dependent")
}

// A task whose own step starts agents does its work there before it is pulled.
func TestStartWhenUnblockedRunsInAFeederThatStartsAgents(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.steps.steps[admissionFeeder].Events = autoStartEvents()
	f.addTask(t, "predecessor", admissionDone, 0, nil)
	f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "predecessor")

	f.finish(t, "predecessor", v1.TaskStateCompleted)

	f.requireStartedOnce(t, "dependent")
	f.requireStep(t, "dependent", admissionFeeder)
}

func TestAnotherDependencyResolutionDoesNotPullFeederStartIntent(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.steps.steps[admissionFeeder].Events = autoStartEvents()
	f.steps.steps[admissionTarget].Events = wfmodels.StepEvents{}
	f.addTask(t, "predecessor", admissionDone, 0, nil)
	f.addTask(t, "a-no-start", admissionFeeder, 1, nil, "predecessor")
	f.addTask(t, "b-start-in-feeder", admissionFeeder, 0, startWhenUnblocked(), "predecessor")

	f.finish(t, "predecessor", v1.TaskStateCompleted)

	f.requireStep(t, "b-start-in-feeder", admissionFeeder)
	f.requireStep(t, "a-no-start", admissionTarget)
	f.requireStartedOnce(t, "b-start-in-feeder")
}

func TestDependencyResolutionDoesNotPullUnrelatedBlockedTasksIntoUnlimitedStep(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.steps.steps[admissionTarget].WIPLimit = 0
	f.steps.steps[admissionTarget].Events = wfmodels.StepEvents{}
	f.addTask(t, "predecessor", admissionDone, 0, nil)
	f.addTask(t, "other-predecessor", admissionDone, 1, nil)
	f.addTask(t, "resolved-dependent", admissionFeeder, 0, nil, "predecessor")
	f.addTask(t, "unrelated-blocked", admissionFeeder, 1, nil, "other-predecessor")

	f.finish(t, "predecessor", v1.TaskStateCompleted)

	f.requireStep(t, "resolved-dependent", admissionTarget)
	f.requireStep(t, "unrelated-blocked", admissionFeeder)
}

func TestWorkflowStorePullKeepsStartIntentInAutoStartFeeder(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.steps.steps[admissionFeeder].Events = autoStartEvents()
	f.steps.steps[admissionTarget].Events = wfmodels.StepEvents{}
	f.addTask(t, "predecessor", admissionDone, 0, nil)
	require.NoError(t, f.repo.UpdateTaskState(f.ctx, "predecessor", v1.TaskStateCompleted))
	f.addTask(t, "a-no-start", admissionFeeder, 1, nil, "predecessor")
	f.addTask(t, "b-start-in-feeder", admissionFeeder, 0, startWhenUnblocked(), "predecessor")

	f.svc.workflowStore.pullNextTaskOnVacate(f.ctx, admissionTarget, "")
	f.requireStep(t, "b-start-in-feeder", admissionFeeder)
	f.requireStep(t, "a-no-start", admissionTarget)
	f.svc.startUnblockedTask(f.ctx, "b-start-in-feeder", events.TaskDependenciesResolved)
	f.requireStartedOnce(t, "b-start-in-feeder")
}

func TestDependencyAdmissionRetriesStepListFailure(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.addTask(t, "predecessor", admissionDone, 0, nil)
	require.NoError(t, f.repo.UpdateTaskState(f.ctx, "predecessor", v1.TaskStateCompleted))
	f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "predecessor")
	f.stepList.mu.Lock()
	f.stepList.nextErr = errors.New("temporary step listing failure")
	f.stepList.mu.Unlock()

	f.svc.startUnblockedTask(f.ctx, "dependent", events.TaskDependenciesResolved)
	f.requireStep(t, "dependent", admissionFeeder)

	f.svc.dependencyLaunchSweeper.interval = time.Millisecond
	f.svc.startDependencyLaunchSweeper(f.ctx)
	t.Cleanup(f.svc.stopDependencyLaunchSweeper)

	f.requireStartedOnce(t, "dependent")
	f.requireStep(t, "dependent", admissionTarget)
}

// Todo feeds a full Build and a free Triage step that does not start agents.
//
// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13
func TestStartWhenUnblockedStartsInTheStepThatTookTheTask(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.steps.steps["step-triage"] = &wfmodels.WorkflowStep{
		ID: "step-triage", WorkflowID: "wf1", Name: "Triage", Position: 3,
		WIPLimit: 1, PullFromStepID: admissionFeeder,
	}
	f.addTask(t, "holder", admissionTarget, 0, nil)
	f.addTask(t, "predecessor", admissionDone, 0, nil)
	f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "predecessor")

	f.finish(t, "predecessor", v1.TaskStateCompleted)

	f.requireStep(t, "dependent", "step-triage")
	f.requireStartedOnce(t, "dependent")
}

func TestDependencyRetrySkipsFailedLaunch(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.svc.agentManager.(*mockAgentManager).launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		f.launches.record()
		return nil, errors.New("repository not found")
	}
	f.addTask(t, "done", admissionDone, 0, nil)
	require.NoError(t, f.repo.UpdateTaskState(f.ctx, "done", v1.TaskStateCompleted))
	f.addTask(t, "dependent", admissionTarget, 0, startWhenUnblocked(), "done")
	f.svc.startUnblockedTask(f.ctx, "dependent", events.TaskDependenciesResolved)
	require.True(t, f.launches.awaitLaunch(0))
	require.Eventually(t, func() bool {
		task, err := f.repo.GetTask(f.ctx, "dependent")
		return err == nil && models.HasStartWhenUnblockedIntent(task)
	}, 3*time.Second, time.Millisecond)

	f.svc.reconcilePendingDependencyLaunches(f.ctx)
	f.svc.dependencyLaunchSweeper.enqueue("dependent")
	for range 10 {
		f.svc.retryDependencyChecks(f.ctx)
	}
	time.Sleep(150 * time.Millisecond)
	require.Equal(t, 1, sessionCount(t, f.repo, "dependent"))
}

func TestDependencyRetrySkipsDeletedPredecessor(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.addTask(t, "done", admissionDone, 0, nil)
	require.NoError(t, f.repo.UpdateTaskState(f.ctx, "done", v1.TaskStateCompleted))
	f.addTask(t, "pending", admissionDone, 1, nil)
	f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "done", "pending")
	f.svc.dependencyLaunchSweeper.enqueue("dependent")
	require.NoError(t, f.tasks.DeleteTask(f.ctx, "pending"))
	f.svc.retryDependencyChecks(f.ctx)
	f.svc.reconcilePendingDependencyLaunches(f.ctx)
	f.requireStep(t, "dependent", admissionFeeder)
}

func TestDependencyRetryAfterEdgeRemoval(t *testing.T) {
	for _, stillBlocked := range []bool{false, true} {
		t.Run(map[bool]string{true: "another pending predecessor", false: "only completed predecessors"}[stillBlocked], func(t *testing.T) {
			f := newDependencyAdmissionFixture(t)
			f.addTask(t, "keep", admissionDone, 0, nil)
			f.addTask(t, "remove", admissionDone, 1, nil)
			f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "keep", "remove")
			if !stillBlocked {
				require.NoError(t, f.repo.UpdateTaskState(f.ctx, "keep", v1.TaskStateCompleted))
			}
			require.NoError(t, f.tasks.RemoveDependency(f.ctx, "dependent", "remove"))
			if stillBlocked {
				require.NoError(t, f.repo.UpdateTaskState(f.ctx, "keep", v1.TaskStateCompleted))
			}
			f.svc.reconcilePendingDependencyLaunches(f.ctx)
			if stillBlocked {
				f.requireStartedOnce(t, "dependent")
			} else {
				f.requireStep(t, "dependent", admissionFeeder)
			}
		})
	}
}

func TestStartWhenUnblockedFullPassiveDestination(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.steps.steps[admissionTarget].Events = wfmodels.StepEvents{}
	f.addTask(t, "predecessor", admissionTarget, 0, nil)
	f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "predecessor")
	f.finish(t, "predecessor", v1.TaskStateCompleted)
	f.requireStep(t, "dependent", admissionFeeder)
	f.requireStartedOnce(t, "dependent")
}

// failingBlockedRead fails the first read of blocked pull candidates.
type failingBlockedRead struct {
	*officesqlite.Repository
	failed bool
}

func (b *failingBlockedRead) ListBlockedTaskIDsInSteps(ctx context.Context, stepIDs []string) ([]string, error) {
	if !b.failed {
		b.failed = true
		return nil, errors.New("temporary dependency read failure")
	}
	return b.Repository.ListBlockedTaskIDsInSteps(ctx, stepIDs)
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13
func TestDependencyRetryAfterPullReadFailure(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.addTask(t, "predecessor", admissionDone, 0, nil)
	require.NoError(t, f.repo.UpdateTaskState(f.ctx, "predecessor", v1.TaskStateCompleted))
	f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "predecessor")
	f.tasks.SetBlockerRepository(&failingBlockedRead{Repository: f.blockers})

	f.svc.startUnblockedTask(f.ctx, "dependent", events.TaskDependenciesResolved)
	f.requireStep(t, "dependent", admissionFeeder)
	f.requireNotStarted(t, "dependent")

	f.svc.retryDependencyChecks(f.ctx)
	f.requireStep(t, "dependent", admissionTarget)
	f.requireStartedOnce(t, "dependent")
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13
func TestDependencyRetryAdmitsTaskWithoutSavedStart(t *testing.T) {
	f := newDependencyAdmissionFixture(t)
	f.steps.steps[admissionTarget].Events = wfmodels.StepEvents{}
	f.addTask(t, "predecessor", admissionDone, 0, nil)
	require.NoError(t, f.repo.UpdateTaskState(f.ctx, "predecessor", v1.TaskStateCompleted))
	f.addTask(t, "dependent", admissionFeeder, 0, nil, "predecessor")
	f.stepList.mu.Lock()
	f.stepList.nextErr = errors.New("temporary step listing failure")
	f.stepList.mu.Unlock()

	f.svc.startUnblockedTask(f.ctx, "dependent", events.TaskDependenciesResolved)
	f.requireStep(t, "dependent", admissionFeeder)

	f.svc.retryDependencyChecks(f.ctx)
	f.requireStep(t, "dependent", admissionTarget)
	f.requireNotStarted(t, "dependent")
}

func TestManuallyUnblockedTaskLeavesAutoStartFeeder(t *testing.T) {
	for name, pull := range map[string]func(*dependencyAdmissionFixture){
		"task service": func(f *dependencyAdmissionFixture) {
			f.tasks.ReconcileVacatedStep(f.ctx, admissionTarget)
		},
		"workflow store": func(f *dependencyAdmissionFixture) {
			f.svc.workflowStore.pullNextTaskOnVacate(f.ctx, admissionTarget, "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDependencyAdmissionFixture(t)
			f.steps.steps[admissionFeeder].Events = autoStartEvents()
			f.addTask(t, "predecessor", admissionDone, 0, nil)
			f.addTask(t, "dependent", admissionFeeder, 0, startWhenUnblocked(), "predecessor")
			require.NoError(t, f.tasks.RemoveDependency(f.ctx, "dependent", "predecessor"))

			pull(f)

			f.requireStep(t, "dependent", admissionTarget)
			f.requireStartedOnce(t, "dependent")
		})
	}
}
