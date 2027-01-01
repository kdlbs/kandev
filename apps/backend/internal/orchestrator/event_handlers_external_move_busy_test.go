package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/workflow/engine"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// These cover a parent that an external trigger moves to an auto_start_agent
// step while its agent is still in a turn.

type busyMoveFixture struct {
	repo      *sqliterepo.Repository
	svc       *Service
	agentMgr  *mockAgentManager
	report    *wfmodels.WorkflowStep
	onEntered chan struct{}
}

func newBusyMoveFixture(t *testing.T) *busyMoveFixture {
	t.Helper()
	repo, svc, agentMgr := setupBusyParentChildrenCompleted(t)
	steps := newMockStepGetter()
	steps.steps["step_coordinate"] = &wfmodels.WorkflowStep{
		ID: "step_coordinate", WorkflowID: "wf1", Name: "Coordinate", Position: 0,
		Events: wfmodels.StepEvents{OnChildrenCompleted: []wfmodels.GenericAction{{
			Type: wfmodels.GenericActionMoveToStep, Config: map[string]any{"step_id": "step_report"},
		}}},
	}
	report := &wfmodels.WorkflowStep{
		ID: "step_report", WorkflowID: "wf1", Name: "Report", Position: 1, Prompt: busyParentStepPrompt,
		Events: wfmodels.StepEvents{
			OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}},
			OnTurnComplete: []wfmodels.OnTurnCompleteAction{{
				Type: wfmodels.OnTurnCompleteMoveToStep, Config: map[string]any{"step_id": "step_done"},
			}},
		},
	}
	steps.steps["step_report"] = report
	steps.steps["step_done"] = &wfmodels.WorkflowStep{ID: "step_done", WorkflowID: "wf1", Name: "Done", Position: 2}
	svc.SetWorkflowStepGetter(steps)
	svc.turnService = &repoTurnService{repo: repo}
	turn := &models.Turn{TaskID: busyParentID, TaskSessionID: busyParentSessionID}
	_, err := repo.CreateTurnWithStepStamp(context.Background(), turn)
	require.NoError(t, err)
	svc.activeTurns.Store(busyParentSessionID, turn.ID)
	onEntered := make(chan struct{}, 4)
	svc.onProcessOnEnterComplete = func() { onEntered <- struct{}{} }
	return &busyMoveFixture{repo: repo, svc: svc, agentMgr: agentMgr, report: report, onEntered: onEntered}
}

func (f *busyMoveFixture) move(t *testing.T, trigger engine.Trigger) {
	t.Helper()
	session, err := f.repo.GetTaskSession(context.Background(), busyParentSessionID)
	require.NoError(t, err)
	require.True(t, f.svc.applyEngineTransitionWithMode(context.Background(), busyParentID, session,
		engine.HandleResult{Transitioned: true, FromStepID: "step_coordinate", ToStepID: "step_report"},
		trigger, "", transitionLifecycleWithOnEnter))
}

func (f *busyMoveFixture) waitEntered(t *testing.T) {
	t.Helper()
	select {
	case <-f.onEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for on_enter")
	}
}

func (f *busyMoveFixture) requireSession(t *testing.T, state models.TaskSessionState, queued int) {
	t.Helper()
	session, err := f.repo.GetTaskSession(context.Background(), busyParentSessionID)
	require.NoError(t, err)
	require.Equal(t, state, session.State)
	entries, _, err := f.svc.messageQueue.SnapshotSession(context.Background(), busyParentSessionID)
	require.NoError(t, err)
	require.Len(t, entries, queued)
}

// @covers AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.1
// @covers AC-TASKS-WORKFLOW-PR-EVENTS-001.10
func TestExternalTriggerMove_KeepsActiveTurnAndQueuesPrompt(t *testing.T) {
	for _, trigger := range []engine.Trigger{
		engine.TriggerOnChildrenCompleted, engine.TriggerOnPRMerged, engine.TriggerOnPRClosed,
	} {
		t.Run(string(trigger), func(t *testing.T) {
			f := newBusyMoveFixture(t)
			f.move(t, trigger)
			f.waitEntered(t)
			f.requireSession(t, models.TaskSessionStateRunning, 1)
			require.Empty(t, f.agentMgr.capturedPrompts)
			require.Empty(t, f.agentMgr.stopAgentWithReasonArgs)
		})
	}
}

// @covers AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.2
func TestChildrenCompletedMove_DeliversPromptOnceAfterTurn(t *testing.T) {
	ctx := context.Background()
	f := newBusyMoveFixture(t)
	require.True(t, f.svc.processOnChildrenCompleted(ctx, busyParentID))
	f.waitEntered(t)
	require.False(t, f.svc.processOnChildrenCompleted(ctx, busyParentID))
	require.Empty(t, f.agentMgr.capturedPrompts)

	done := make(chan struct{})
	f.svc.onQueuedMessageExecutionComplete = func() { close(done) }
	f.svc.handleAgentReady(ctx, watcher.AgentEventData{
		TaskID: busyParentID, SessionID: busyParentSessionID, AgentExecutionID: "exec-parent",
	})
	waitForBusyParentWake(t, done)
	requireSingleBusyParentWake(t, f.agentMgr)
	task, err := f.repo.GetTask(ctx, busyParentID)
	require.NoError(t, err)
	require.Equal(t, "step_report", task.WorkflowStepID, "the earlier turn must not complete Report")
}

// @covers AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.2
func TestChildrenCompletedMove_DeliversPromptWhenTurnEndsWhileQueueing(t *testing.T) {
	ctx := context.Background()
	f := newBusyMoveFixture(t)
	// The turn ends after on_enter has read the session as running and before
	// the prompt is queued, so that turn's drain cannot see it.
	f.svc.afterBusyAutoStartSessionRead = func() {
		f.svc.activeTurns.Delete(busyParentSessionID)
		require.NoError(t, f.repo.UpdateTaskSessionState(
			ctx, busyParentSessionID, models.TaskSessionStateWaitingForInput, ""))
	}
	done := make(chan struct{})
	f.svc.onQueuedMessageExecutionComplete = func() { close(done) }

	require.True(t, f.svc.processOnChildrenCompleted(ctx, busyParentID))
	waitForBusyParentWake(t, done)
	requireSingleBusyParentWake(t, f.agentMgr)
	entries, _, err := f.svc.messageQueue.SnapshotSession(ctx, busyParentSessionID)
	require.NoError(t, err)
	require.Empty(t, entries)
}

// @covers AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.3
func TestChildrenCompletedMove_StaleRunningPromptsDirectly(t *testing.T) {
	f := newBusyMoveFixture(t)
	f.svc.activeTurns.Delete(busyParentSessionID)
	require.True(t, f.svc.processOnChildrenCompleted(context.Background(), busyParentID))
	f.waitEntered(t)
	require.Len(t, f.agentMgr.capturedPrompts, 1)
	entries, _, err := f.svc.messageQueue.SnapshotSession(context.Background(), busyParentSessionID)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestExternalTriggerMove_SettlesSessionWhenNothingIsQueued(t *testing.T) {
	t.Run("destination has no auto start", func(t *testing.T) {
		f := newBusyMoveFixture(t)
		f.report.Events.OnEnter = nil
		f.move(t, engine.TriggerOnChildrenCompleted)
		f.waitEntered(t)
		f.requireSession(t, models.TaskSessionStateWaitingForInput, 0)
	})
	t.Run("destination is over its WIP limit", func(t *testing.T) {
		ctx := context.Background()
		f := newBusyMoveFixture(t)
		f.report.WIPLimit = 1
		now := time.Now().UTC()
		requireCreateTask(t, f.repo, &models.Task{
			ID: "occupant", WorkflowID: "wf1", WorkflowStepID: "step_report", Title: "Occupant",
			State: v1.TaskStateInProgress, CreatedAt: now, UpdatedAt: now,
		})
		f.move(t, engine.TriggerOnChildrenCompleted)
		task, err := f.repo.GetTask(ctx, busyParentID)
		require.NoError(t, err)
		require.Equal(t, "step_report", task.QueuedForStepID)
		f.requireSession(t, models.TaskSessionStateWaitingForInput, 0)
	})
	t.Run("passthrough session", func(t *testing.T) {
		f := newBusyMoveFixture(t)
		f.agentMgr.isPassthrough = true
		f.move(t, engine.TriggerOnChildrenCompleted)
		f.waitEntered(t)
		f.requireSession(t, models.TaskSessionStateWaitingForInput, 0)
	})
}

// @covers AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.4
func TestExternalTriggerMove_EarlierTurnDoesNotCompleteDestinationStep(t *testing.T) {
	tests := map[string]func(*testing.T, *busyMoveFixture){
		"turn ends before on_enter runs": func(t *testing.T, f *busyMoveFixture) {
			f.svc.beforeProcessOnEnter = func() { f.endTurn(t) }
			f.move(t, engine.TriggerOnChildrenCompleted)
			f.waitEntered(t)
		},
		"turn ends while the prompt is queued": func(t *testing.T, f *busyMoveFixture) {
			f.svc.afterBusyAutoStartSessionRead = func() { f.endTurn(t) }
			queuedDone := make(chan struct{}, 1)
			f.svc.onQueuedMessageExecutionComplete = func() {
				select {
				case queuedDone <- struct{}{}:
				default:
				}
			}
			f.move(t, engine.TriggerOnChildrenCompleted)
			f.waitEntered(t)
			select {
			case <-queuedDone:
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for queued prompt dispatch to settle")
			}
		},
		"queue auto-run is off": func(t *testing.T, f *busyMoveFixture) {
			require.NoError(t, f.svc.messageQueue.SetAutoRun(context.Background(), busyParentSessionID, false))
			f.move(t, engine.TriggerOnChildrenCompleted)
			f.waitEntered(t)
			f.endTurn(t)
		},
	}
	for name, run := range tests {
		t.Run(name, func(t *testing.T) {
			f := newBusyMoveFixture(t)
			run(t, f)
			task, err := f.repo.GetTask(context.Background(), busyParentID)
			require.NoError(t, err)
			require.Equal(t, "step_report", task.WorkflowStepID)

			// A turn that starts on Report owns it and completes it.
			for {
				open, err := f.svc.turnService.GetActiveTurn(context.Background(), busyParentSessionID)
				require.NoError(t, err)
				if open == nil {
					break
				}
				require.NoError(t, f.svc.turnService.CompleteTurn(context.Background(), open.ID))
			}
			session, err := f.repo.GetTaskSession(context.Background(), busyParentSessionID)
			require.NoError(t, err)
			next := &models.Turn{TaskID: busyParentID, TaskSessionID: busyParentSessionID}
			_, err = f.repo.CreateTurnWithStepStamp(context.Background(), next)
			require.NoError(t, err)
			f.svc.activeTurns.Store(busyParentSessionID, next.ID)
			session.State = models.TaskSessionStateRunning
			require.NoError(t, f.repo.UpdateTaskSessionState(
				context.Background(), session.ID, session.State, ""))
			require.NoError(t, f.svc.messageQueue.SetAutoRun(context.Background(), session.ID, false))
			f.endTurn(t)
			task, err = f.repo.GetTask(context.Background(), busyParentID)
			require.NoError(t, err)
			require.Equal(t, "step_done", task.WorkflowStepID)
		})
	}
}

func (f *busyMoveFixture) endTurn(t *testing.T) {
	t.Helper()
	f.svc.handleAgentReady(context.Background(), watcher.AgentEventData{
		TaskID: busyParentID, SessionID: busyParentSessionID, AgentExecutionID: "exec-parent",
	})
}
