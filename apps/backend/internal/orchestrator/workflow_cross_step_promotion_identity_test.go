package orchestrator

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	feederPromotionSourceStep      = "step-feeder-source"
	feederPromotionDestinationStep = "step-feeder-destination"
	feederPromotionFollowingStep   = "step-feeder-following"
)

type feederPromotionWaitFixture struct {
	ctx        context.Context
	repo       *sqliterepo.Repository
	steps      *mockStepGetter
	counter    *launchCounter
	svc        *Service
	event      watcher.TaskMovedEventData
	descriptor interface{}
	deferred   interface{}
}

func newFeederPromotionWaitFixture(
	t *testing.T, dependencies TaskDependencyReader,
) *feederPromotionWaitFixture {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedChainStepTask(t, repo, deferredChainTaskID)
	task, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)
	task.WorkflowStepID = feederPromotionDestinationStep
	task.WIPAdmitted = true
	task.QueuedForStepID = ""
	require.NoError(t, repo.UpdateTask(ctx, task))
	entryID, err := repo.GetLatestTaskStepTransitionID(ctx, deferredChainTaskID)
	require.NoError(t, err)
	require.Positive(t, entryID)
	require.NoError(t, repo.SetTaskMetadataKey(ctx, deferredChainTaskID,
		models.MetaKeyQueuePromotionPending, map[string]interface{}{
			"from_step_id": feederPromotionSourceStep,
			models.QueuePromotionEntryTransitionIDKey: strconv.FormatInt(entryID, 10),
		}))
	stored, err := repo.GetTask(ctx, deferredChainTaskID)
	require.NoError(t, err)

	steps := newMockStepGetter()
	steps.steps[feederPromotionSourceStep] = &wfmodels.WorkflowStep{
		ID: feederPromotionSourceStep, WorkflowID: "wf1", Name: "Feeder", Position: 0,
	}
	steps.steps[feederPromotionDestinationStep] = &wfmodels.WorkflowStep{
		ID: feederPromotionDestinationStep, WorkflowID: "wf1", Name: "Work", Position: 1,
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}
	steps.steps[feederPromotionFollowingStep] = &wfmodels.WorkflowStep{
		ID: feederPromotionFollowingStep, WorkflowID: "wf1", Name: "Next", Position: 2,
	}
	counter := newLaunchCounter()
	svc := newDeferredLaunchTestService(t, repo, counter)
	svc.SetWorkflowStepGetter(steps)
	svc.SetTaskDependencyReader(dependencies)

	return &feederPromotionWaitFixture{
		ctx:     ctx,
		repo:    repo,
		steps:   steps,
		counter: counter,
		svc:     svc,
		event: watcher.TaskMovedEventData{
			TaskID:           deferredChainTaskID,
			FromStepID:       feederPromotionSourceStep,
			ToStepID:         feederPromotionDestinationStep,
			WorkflowID:       "wf1",
			WIPAdmitted:      true,
			QueuePromotion:   true,
			StepTransitionID: entryID,
		},
		descriptor: stored.Metadata[models.MetaKeyQueuePromotionPending],
		deferred:   stored.Metadata[models.MetaKeyDeferredLaunch],
	}
}

func (f *feederPromotionWaitFixture) assertPromotionWaited(t *testing.T) {
	t.Helper()
	stored, err := f.repo.GetTask(f.ctx, deferredChainTaskID)
	require.NoError(t, err)
	require.True(t, stored.WIPAdmitted, "blocked promotion must keep WIP admission")
	require.Empty(t, stored.QueuedForStepID)
	require.Equal(t, f.descriptor, stored.Metadata[models.MetaKeyQueuePromotionPending],
		"blocked promotion must keep its descriptor intact")
	require.Equal(t, f.deferred, stored.Metadata[models.MetaKeyDeferredLaunch],
		"blocked promotion must keep its deferred launch request intact")
	descriptor, ok := stored.Metadata[models.MetaKeyQueuePromotionPending].(map[string]interface{})
	require.True(t, ok, "promotion descriptor missing or wrong shape: %#v",
		stored.Metadata[models.MetaKeyQueuePromotionPending])
	require.Equal(t, feederPromotionSourceStep, descriptor["from_step_id"])
	require.Equal(t, strconv.FormatInt(f.event.StepTransitionID, 10),
		descriptor[models.QueuePromotionEntryTransitionIDKey])
	require.Equal(t, 0, sessionCount(t, f.repo, deferredChainTaskID))
	require.Zero(t, f.counter.count(), "blocked promotion must not call the agent")
}

func newFeederPromotionTestService(
	t *testing.T,
	repo *sqliterepo.Repository,
	steps *mockStepGetter,
	mgr *mockAgentManager,
	dependencies TaskDependencyReader,
) *Service {
	t.Helper()
	taskRepo := newMockTaskRepo()
	taskRepo.tasks[deferredChainTaskID] = &v1.Task{
		ID: deferredChainTaskID, WorkspaceID: "ws1", WorkflowID: "wf1",
		Title: "Chain step", Description: "desc", State: v1.TaskStateCreated,
	}
	svc := createTestServiceWithScheduler(repo, steps, taskRepo, mgr)
	svc.SetTaskDependencyReader(dependencies)
	return svc
}

type feederPromotionPreparedFixture struct {
	ctx        context.Context
	repo       *sqliterepo.Repository
	steps      *mockStepGetter
	mgr        *mockAgentManager
	svc        *Service
	event      watcher.TaskMovedEventData
	descriptor interface{}
	deferred   interface{}
	prepared   <-chan struct{}
	started    <-chan struct{}
	starts     *atomic.Int32
}

func newFeederPromotionPreparedFixture(
	t *testing.T, dependencies TaskDependencyReader,
) *feederPromotionPreparedFixture {
	t.Helper()
	base := newFeederPromotionWaitFixture(t, dependencies)
	workspace, err := base.repo.GetWorkspace(base.ctx, "ws1")
	require.NoError(t, err)
	defaultExecutor := models.ExecutorIDWorktree
	workspace.DefaultExecutorID = &defaultExecutor
	require.NoError(t, base.repo.UpdateWorkspace(base.ctx, workspace))

	task, err := base.repo.GetTask(base.ctx, deferredChainTaskID)
	require.NoError(t, err)
	launch, ok := task.Metadata[models.MetaKeyDeferredLaunch].(map[string]interface{})
	require.True(t, ok)
	launch["executor_id"] = defaultExecutor
	require.NoError(t, base.repo.SetTaskMetadataKey(base.ctx, deferredChainTaskID,
		models.MetaKeyAgentProfileID, "profile1"))
	require.NoError(t, base.repo.SetTaskMetadataKey(base.ctx, deferredChainTaskID,
		models.MetaKeyDeferredLaunch, launch))
	stored, err := base.repo.GetTask(base.ctx, deferredChainTaskID)
	require.NoError(t, err)

	prepared := make(chan struct{})
	started := make(chan struct{}, 4)
	var starts atomic.Int32
	var prepareOnce sync.Once
	workspacePath := t.TempDir()
	mgr := &mockAgentManager{
		repoForExecutionLookup: base.repo,
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			if req.StartAgent {
				starts.Add(1)
				started <- struct{}{}
				return &executor.LaunchAgentResponse{
					AgentExecutionID: "exec-stale-agent", Status: v1.AgentStatusStarting,
					WorkspacePath: workspacePath,
				}, nil
			}
			prepareOnce.Do(func() {
				seedExecutorRunning(t, base.repo, req.SessionID, deferredChainTaskID, "exec-prepared")
				close(prepared)
			})
			return &executor.LaunchAgentResponse{
				AgentExecutionID: "exec-prepared", Status: v1.AgentStatusStarting,
				WorkspacePath: workspacePath,
			}, nil
		},
		startAgentProcessFunc: func(context.Context, string) error {
			starts.Add(1)
			started <- struct{}{}
			return nil
		},
	}
	svc := newFeederPromotionTestService(t, base.repo, base.steps, mgr, dependencies)
	return &feederPromotionPreparedFixture{
		ctx: base.ctx, repo: base.repo, steps: base.steps, mgr: mgr, svc: svc,
		event: base.event, descriptor: stored.Metadata[models.MetaKeyQueuePromotionPending],
		deferred: stored.Metadata[models.MetaKeyDeferredLaunch],
		prepared: prepared, started: started, starts: &starts,
	}
}

type promotionEntryReplacementRepo struct {
	Repository *sqliterepo.Repository
	once       sync.Once
	replace    func(context.Context) error
	err        error
}

func (r *promotionEntryReplacementRepo) GetActiveTaskSessionByTaskID(
	ctx context.Context, taskID string,
) (*models.TaskSession, error) {
	r.once.Do(func() { r.err = r.replace(ctx) })
	return r.Repository.GetActiveTaskSessionByTaskID(ctx, taskID)
}

// @covers AC-TASKS-TASK-DEPENDENCIES-001.1
func TestHandleTaskMovedFeederPromotionWaitsForDependencies(t *testing.T) {
	t.Run("blocked resolution resumes pending promotion once", func(t *testing.T) {
		dependencies := &launchDependencyReader{blocked: true}
		f := newFeederPromotionWaitFixture(t, dependencies)

		f.svc.handleTaskMoved(f.ctx, f.event)
		f.assertPromotionWaited(t)

		fresh := newDeferredLaunchTestService(t, f.repo, f.counter)
		fresh.SetWorkflowStepGetter(f.steps)
		fresh.handleTaskDependenciesForTerminalState(f.ctx, deferredPredecessorID, v1.TaskStateCompleted)
		require.True(t, f.counter.awaitLaunch(0), "resolved dependency did not launch the promoted task")
		awaitLaunchedSession(t, f.repo, deferredChainTaskID)

		started, err := f.repo.GetTask(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		_, promotionPending := started.Metadata[models.MetaKeyQueuePromotionPending]
		require.False(t, promotionPending, "resolved promotion left its descriptor behind")
		_, launchPending := started.Metadata[models.MetaKeyDeferredLaunch]
		require.False(t, launchPending, "resolved promotion left its deferred launch request behind")
		require.Equal(t, 1, sessionCount(t, f.repo, deferredChainTaskID))
		require.Equal(t, 1, f.counter.count())

		fresh.handleTaskMoved(f.ctx, f.event)
		require.Equal(t, 1, f.counter.count(), "replayed promotion launched a second agent")
		require.Equal(t, 1, sessionCount(t, f.repo, deferredChainTaskID),
			"replayed promotion created a second session")
	})

	t.Run("dependency lookup error retries with the current entry", func(t *testing.T) {
		dependencies := &launchDependencyReader{err: errors.New("dependency store unavailable")}
		f := newFeederPromotionWaitFixture(t, dependencies)

		f.svc.handleTaskMoved(f.ctx, f.event)
		f.assertPromotionWaited(t)

		dependencies.err = nil
		f.svc.handleTaskMoved(f.ctx, f.event)
		require.True(t, f.counter.awaitLaunch(0), "clear retry did not launch the promoted task")
		awaitLaunchedSession(t, f.repo, deferredChainTaskID)

		started, err := f.repo.GetTask(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		_, promotionPending := started.Metadata[models.MetaKeyQueuePromotionPending]
		require.False(t, promotionPending, "ready retry left its promotion descriptor behind")
		_, launchPending := started.Metadata[models.MetaKeyDeferredLaunch]
		require.False(t, launchPending, "ready retry left its deferred launch request behind")
		require.Equal(t, 1, sessionCount(t, f.repo, deferredChainTaskID))
		require.Equal(t, 1, f.counter.count())
	})

	t.Run("prepared workspace primary waits then reuses saved launch", func(t *testing.T) {
		dependencies := &launchDependencyReader{blocked: true}
		f := newFeederPromotionPreparedFixture(t, dependencies)

		f.svc.handleTaskMoved(f.ctx, f.event)
		resp, err := f.svc.EnsureSession(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		require.True(t, resp.NewlyCreated)
		require.Equal(t, string(models.TaskSessionStateCreated), resp.State)
		select {
		case <-f.prepared:
		case <-time.After(2 * time.Second):
			t.Fatal("prepared workspace session did not launch workspace-only")
		}

		require.True(t, f.svc.recoverTaskLifecycleAttempt(f.ctx, deferredChainTaskID),
			"blocked deferred promotion must remain retryable")
		stored, err := f.repo.GetTask(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		require.True(t, stored.WIPAdmitted, "blocked recovery must keep WIP admission")
		require.Equal(t, f.descriptor, stored.Metadata[models.MetaKeyQueuePromotionPending],
			"blocked recovery must keep its promotion descriptor intact")
		require.Equal(t, f.deferred, stored.Metadata[models.MetaKeyDeferredLaunch],
			"blocked recovery must keep its deferred launch request intact")
		require.Equal(t, int32(0), f.starts.Load(), "blocked recovery must not start the agent")
		sessions, err := f.repo.ListTaskSessions(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		require.Len(t, sessions, 1)
		require.Equal(t, resp.SessionID, sessions[0].ID)
		require.Equal(t, models.TaskSessionStateCreated, sessions[0].State)
		turns, err := f.repo.ListTurnsBySession(f.ctx, resp.SessionID)
		require.NoError(t, err)
		require.Empty(t, turns, "blocked recovery must not create a turn")
		messages, err := f.repo.ListMessages(f.ctx, resp.SessionID)
		require.NoError(t, err)
		require.Empty(t, messages, "blocked recovery must not record a turn message")

		fresh := newFeederPromotionTestService(t, f.repo, f.steps, f.mgr,
			&resolvedDependencyReader{dependents: []string{deferredChainTaskID}})
		fresh.handleTaskDependenciesForTerminalState(f.ctx, deferredPredecessorID, v1.TaskStateCompleted)
		select {
		case <-f.started:
		case <-time.After(2 * time.Second):
			t.Fatal("resolved dependency did not start the prepared primary")
		}

		started, err := f.repo.GetTask(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		_, promotionPending := started.Metadata[models.MetaKeyQueuePromotionPending]
		require.False(t, promotionPending, "resolved promotion left its promotion descriptor behind")
		_, launchPending := started.Metadata[models.MetaKeyDeferredLaunch]
		require.False(t, launchPending, "resolved promotion left its deferred launch request behind")
		sessions, err = f.repo.ListTaskSessions(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		require.Len(t, sessions, 1, "prepared primary must be reused")
		require.Equal(t, resp.SessionID, sessions[0].ID)
		require.Contains(t, []models.TaskSessionState{
			models.TaskSessionStateStarting, models.TaskSessionStateRunning,
		}, sessions[0].State)
		require.Equal(t, int32(1), f.starts.Load(), "resolved dependency must start exactly once")
		f.mgr.mu.Lock()
		descriptions := append([]promptCall(nil), f.mgr.setExecutionDescriptionCalls...)
		f.mgr.mu.Unlock()
		require.NotEmpty(t, descriptions)
		require.Contains(t, descriptions[0].Prompt, deferredStalePrompt,
			"resolved launch must use the saved deferred prompt")
	})

	t.Run("prepared workspace primary on feeder event waits then reuses saved launch", func(t *testing.T) {
		dependencies := &launchDependencyReader{blocked: true}
		f := newFeederPromotionPreparedFixture(t, dependencies)

		resp, err := f.svc.EnsureSession(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		require.True(t, resp.NewlyCreated)
		require.Equal(t, string(models.TaskSessionStateCreated), resp.State)
		select {
		case <-f.prepared:
		case <-time.After(2 * time.Second):
			t.Fatal("prepared workspace session did not launch workspace-only")
		}
		f.event.SessionID = resp.SessionID

		f.svc.handleTaskMoved(f.ctx, f.event)
		stored, err := f.repo.GetTask(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		require.True(t, stored.WIPAdmitted)
		require.Equal(t, f.descriptor, stored.Metadata[models.MetaKeyQueuePromotionPending],
			"blocked feeder event must keep its promotion descriptor intact")
		require.Equal(t, f.deferred, stored.Metadata[models.MetaKeyDeferredLaunch],
			"blocked feeder event must keep its deferred launch request intact")
		require.Equal(t, int32(0), f.starts.Load(), "blocked feeder event must not start the agent")
		sessions, err := f.repo.ListTaskSessions(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		require.Len(t, sessions, 1)
		require.Equal(t, resp.SessionID, sessions[0].ID)
		require.Equal(t, models.TaskSessionStateCreated, sessions[0].State)
		turns, err := f.repo.ListTurnsBySession(f.ctx, resp.SessionID)
		require.NoError(t, err)
		require.Empty(t, turns)
		messages, err := f.repo.ListMessages(f.ctx, resp.SessionID)
		require.NoError(t, err)
		require.Empty(t, messages)

		dependencies.blocked = false
		f.svc.handleTaskMoved(f.ctx, f.event)
		select {
		case <-f.started:
		case <-time.After(2 * time.Second):
			t.Fatal("clear feeder event did not start the prepared primary")
		}
		started, err := f.repo.GetTask(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		_, promotionPending := started.Metadata[models.MetaKeyQueuePromotionPending]
		require.False(t, promotionPending)
		_, launchPending := started.Metadata[models.MetaKeyDeferredLaunch]
		require.False(t, launchPending)
		sessions, err = f.repo.ListTaskSessions(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		require.Len(t, sessions, 1, "prepared primary must be reused")
		require.Equal(t, resp.SessionID, sessions[0].ID)
		require.Equal(t, int32(1), f.starts.Load(), "clear feeder event must start exactly once")
		f.mgr.mu.Lock()
		descriptions := append([]promptCall(nil), f.mgr.setExecutionDescriptionCalls...)
		f.mgr.mu.Unlock()
		require.NotEmpty(t, descriptions)
		require.Contains(t, descriptions[0].Prompt, deferredStalePrompt,
			"clear feeder event must use the saved deferred prompt")
	})

	t.Run("blocked promotion without saved request settles without launching", func(t *testing.T) {
		dependencies := &launchDependencyReader{blocked: true}
		f := newFeederPromotionWaitFixture(t, dependencies)
		removed, err := f.repo.RemoveTaskMetadataKey(f.ctx, deferredChainTaskID,
			models.MetaKeyDeferredLaunch)
		require.NoError(t, err)
		require.True(t, removed)
		require.NoError(t, f.repo.SetTaskMetadataKey(f.ctx, deferredChainTaskID,
			models.MetaKeyWorkflowMovePending,
			encodeMoveMarker(t, feederPromotionSourceStep, "move-settled", nil)))

		f.svc.handleTaskMoved(f.ctx, f.event)
		stored, err := f.repo.GetTask(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		require.True(t, stored.WIPAdmitted)
		_, promotionPending := stored.Metadata[models.MetaKeyQueuePromotionPending]
		require.False(t, promotionPending,
			"real block without a saved launch request must settle the promotion entry")
		_, launchPending := stored.Metadata[models.MetaKeyDeferredLaunch]
		require.False(t, launchPending)
		_, movePending := stored.Metadata[models.MetaKeyWorkflowMovePending]
		require.False(t, movePending,
			"settled promotion must clear one-shot move options")
		require.Equal(t, 0, sessionCount(t, f.repo, deferredChainTaskID))
		require.Zero(t, f.counter.count())

		require.NoError(t, f.repo.SetTaskMetadataKey(f.ctx, deferredChainTaskID,
			models.MetaKeyQueuePromotionPending, f.descriptor))
		require.NoError(t, f.repo.SetTaskMetadataKey(f.ctx, deferredChainTaskID,
			models.MetaKeyWorkflowMovePending,
			encodeMoveMarker(t, feederPromotionSourceStep, "move-recovery", nil)))
		recovery := newDeferredLaunchTestService(t, f.repo, f.counter)
		recovery.SetWorkflowStepGetter(f.steps)
		recovery.SetTaskDependencyReader(dependencies)
		require.False(t, recovery.recoverTaskLifecycleAttempt(f.ctx, deferredChainTaskID))
		stored, err = f.repo.GetTask(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		_, promotionPending = stored.Metadata[models.MetaKeyQueuePromotionPending]
		require.False(t, promotionPending,
			"blocked recovery without a saved launch request must settle the promotion entry")
		_, movePending = stored.Metadata[models.MetaKeyWorkflowMovePending]
		require.False(t, movePending,
			"blocked recovery settlement must clear one-shot move options")
		require.Zero(t, f.counter.count())

		resolved := newDeferredLaunchTestService(t, f.repo, f.counter)
		resolved.SetWorkflowStepGetter(f.steps)
		resolved.handleTaskDependenciesForTerminalState(f.ctx, deferredPredecessorID, v1.TaskStateCompleted)
		require.Zero(t, f.counter.count(), "predecessor completion must not start a task without intent")
		require.Equal(t, 0, sessionCount(t, f.repo, deferredChainTaskID))
		require.False(t, resolved.recoverTaskLifecycleAttempt(f.ctx, deferredChainTaskID))
		require.Zero(t, f.counter.count())
		require.Equal(t, 0, sessionCount(t, f.repo, deferredChainTaskID))
	})

	t.Run("stale feeder replay preserves a newer promotion entry", func(t *testing.T) {
		f := newFeederPromotionWaitFixture(t, &resolvedDependencyReader{})
		const newerDestinationStep = "step-feeder-newer-destination"
		f.steps.steps[newerDestinationStep] = &wfmodels.WorkflowStep{
			ID: newerDestinationStep, WorkflowID: "wf1", Name: "Newer", Position: 3,
			Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
		}
		guard := &promotionEntryReplacementRepo{Repository: f.repo}
		var newerDescriptor interface{}
		guard.replace = func(ctx context.Context) error {
			task, err := f.repo.GetTask(ctx, deferredChainTaskID)
			if err != nil {
				return err
			}
			task.WorkflowStepID = newerDestinationStep
			task.WIPAdmitted = true
			task.QueuedForStepID = ""
			if err := f.repo.UpdateTask(ctx, task); err != nil {
				return err
			}
			newerEntryID, err := f.repo.GetLatestTaskStepTransitionID(ctx, deferredChainTaskID)
			if err != nil {
				return err
			}
			require.Greater(t, newerEntryID, f.event.StepTransitionID)
			newerDescriptor = map[string]interface{}{
				"from_step_id": feederPromotionDestinationStep,
				models.QueuePromotionEntryTransitionIDKey: strconv.FormatInt(newerEntryID, 10),
			}
			return f.repo.SetTaskMetadataKey(ctx, deferredChainTaskID,
				models.MetaKeyQueuePromotionPending, newerDescriptor)
		}
		f.svc.repo = newRepoDouble(guard)

		require.True(t, f.svc.recoverTaskLifecycleAttempt(f.ctx, deferredChainTaskID))
		require.NoError(t, guard.err)
		stored, err := f.repo.GetTask(f.ctx, deferredChainTaskID)
		require.NoError(t, err)
		require.Equal(t, newerDestinationStep, stored.WorkflowStepID,
			"stale recovery must not move the task")
		require.Equal(t, newerDescriptor, stored.Metadata[models.MetaKeyQueuePromotionPending],
			"newer promotion marker must survive stale recovery")
		require.Zero(t, f.counter.count(), "stale recovery must not launch an agent")
		require.Equal(t, 0, sessionCount(t, f.repo, deferredChainTaskID))
	})
}

func TestPublishTaskMovedRoundTripsPromotionEntryID(t *testing.T) {
	for _, entryID := range []int64{1<<53 + 1, 0} {
		t.Run(map[bool]string{true: "positive", false: "legacy zero"}[entryID > 0], func(t *testing.T) {
			ctx := context.Background()
			eventBus := bus.NewMemoryEventBus(testLogger())
			t.Cleanup(eventBus.Close)

			received := make(chan watcher.TaskMovedEventData, 1)
			eventWatcher := watcher.NewWatcher(eventBus, watcher.EventHandlers{
				OnTaskMoved: func(_ context.Context, data watcher.TaskMovedEventData) {
					received <- data
				},
			}, "promotion-entry-test", testLogger())
			require.NoError(t, eventWatcher.Start(ctx))
			t.Cleanup(func() { require.NoError(t, eventWatcher.Stop()) })

			service := &Service{eventBus: eventBus, logger: testLogger()}
			service.publishTaskMoved(ctx, &models.Task{
				ID: "task-promotion-entry", WorkflowID: "workflow-promotion-entry",
				WorkflowStepTransitionID: entryID,
				Metadata: map[string]interface{}{
					models.MetaKeyQueuePromotionPending: true,
				},
			}, "workflow-source", "step-source", "step-target", "session-promotion-entry")

			select {
			case data := <-received:
				require.True(t, data.QueuePromotion)
				require.Equal(t, entryID, data.StepTransitionID)
			case <-time.After(time.Second):
				t.Fatal("task.moved was not decoded by the watcher")
			}
		})
	}
}

func TestClaimMovedPromotionUsesLegacyZeroIDFallback(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-promotion-legacy", "session-promotion-legacy", "step-target")
	require.NoError(t, repo.SetTaskMetadataKey(ctx, "task-promotion-legacy", models.MetaKeyQueuePromotionPending,
		map[string]interface{}{"from_step_id": "step-source"}))

	service := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	task, err := repo.GetTask(ctx, "task-promotion-legacy")
	require.NoError(t, err)
	require.True(t, service.claimMovedPromotion(ctx, task, 0))

	claimedTask, err := repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.False(t, service.claimMovedPromotion(ctx, claimedTask, 0))
}

func TestClaimMovedPromotionLegacyZeroIDPreservesPinnedEntry(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-promotion-pinned", "session-promotion-pinned", "step-target")
	entryID, err := repo.GetLatestTaskStepTransitionID(ctx, "task-promotion-pinned")
	require.NoError(t, err)
	require.NoError(t, repo.SetTaskMetadataKey(ctx, "task-promotion-pinned", models.MetaKeyQueuePromotionPending,
		map[string]interface{}{
			"from_step_id": "step-source",
			models.QueuePromotionEntryTransitionIDKey: strconv.FormatInt(entryID, 10),
		}))

	service := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	task, err := repo.GetTask(ctx, "task-promotion-pinned")
	require.NoError(t, err)
	require.False(t, service.claimMovedPromotion(ctx, task, 0))

	unchanged, err := repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	_, markerPresent := unchanged.Metadata[models.MetaKeyQueuePromotionPending]
	require.True(t, markerPresent, "a legacy delivery cannot consume an identity-pinned promotion")
}

func TestHandleTaskMovedCrossStepPromotionReplacesPreviousRoute(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyNew, models.WorkflowProfileSessionEndPolicyPark)
	fixture.stepGetter.steps["step-a"] = &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", Position: 0,
		AgentProfileID:          "profile-a",
		ProfileSessionEndPolicy: models.WorkflowProfileSessionEndPolicyPark,
	}
	fixture.stepGetter.steps["step-b"] = &wfmodels.WorkflowStep{
		ID: "step-b", WorkflowID: "wf1", Position: 1,
		AgentProfileID:            "profile-b",
		ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyNew,
	}
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute,
		models.WorkflowSessionRoute{
			OperationID:       "route-step-a",
			DestinationStepID: "step-a",
			EntryIdentity:     fixture.svc.workflowEntryIdentity(ctx, "t1"),
			TargetKind:        workflowSessionRouteTargetProfile,
			AgentProfileID:    "profile-a",
			DestinationID:     fixture.current.ID,
			Phase:             workflowSessionRouteCommitted,
		}))

	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	task.WorkflowStepID = "step-b"
	task.WIPAdmitted = true
	task.QueuedForStepID = ""
	task.Metadata[models.MetaKeyQueuePromotionPending] = map[string]interface{}{"from_step_id": "step-a"}
	require.NoError(t, fixture.repo.UpdateTask(ctx, task))
	entryID, err := fixture.repo.GetLatestTaskStepTransitionID(ctx, task.ID)
	require.NoError(t, err)
	require.Positive(t, entryID)

	fixture.svc.handleTaskMoved(ctx, watcher.TaskMovedEventData{
		TaskID: "t1", FromStepID: "step-a", ToStepID: "step-b", SessionID: fixture.current.ID,
		WorkflowID: "wf1", TaskDescription: "Test", WIPAdmitted: true,
		QueuePromotion: true, StepTransitionID: entryID,
	})

	promoted, err := fixture.repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	_, markerPresent := promoted.Metadata[models.MetaKeyQueuePromotionPending]
	require.False(t, markerPresent, "the current promotion event should claim its pending marker")
	require.Eventually(t, func() bool {
		updated, getErr := fixture.repo.GetTask(ctx, task.ID)
		if getErr != nil {
			return false
		}
		route, ok := models.LoadWorkflowSessionRoute(updated.Metadata)
		return ok && route.DestinationStepID == "step-b" &&
			route.EntryIdentity == workflowEntryIdentityForID(entryID) &&
			route.DestinationID != fixture.current.ID
	}, 2*time.Second, 10*time.Millisecond, "the destination route must use the promoted entry identity")
}
