package orchestrator

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// setMockTaskState updates only the runtime state of an already seeded mock
// task so its workflow and workspace identity stay available to the switch.
func setMockTaskState(t *testing.T, repo *mockTaskRepo, taskID string, state v1.TaskState) {
	t.Helper()
	repo.mu.Lock()
	defer repo.mu.Unlock()
	task, ok := repo.tasks[taskID]
	require.True(t, ok, "mock task %q is not seeded", taskID)
	task.State = state
}

func completingStepFixture(
	t *testing.T,
	startPolicy models.WorkflowProfileSessionStartPolicy,
) *profileSwitchFixture {
	t.Helper()
	fixture := newProfileSwitchFixture(t, startPolicy, models.WorkflowProfileSessionEndPolicyPark)
	fixture.stepGetter.workflowAgentProfileID = "profile-b"
	return fixture
}

func registerCompletingStepLifecycle(
	t *testing.T, fixture *profileSwitchFixture,
) (source, done *wfmodels.WorkflowStep) {
	t.Helper()
	source = &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", Position: 0, AgentProfileID: "profile-a",
	}
	done = &wfmodels.WorkflowStep{
		ID: "step-done", WorkflowID: "wf1", Position: 1, Name: "Done", CompleteTaskOnEnter: true,
	}
	fixture.stepGetter.steps[source.ID] = source
	fixture.stepGetter.steps[done.ID] = done
	return source, done
}

// nextStepLookupErrorGetter fails the completing-step finality lookup while
// delegating every other workflow step read to the fixture.
type nextStepLookupErrorGetter struct {
	*mockStepGetter
	err error
}

func (g nextStepLookupErrorGetter) GetNextStepByPosition(
	context.Context, string, int,
) (*wfmodels.WorkflowStep, error) {
	return nil, g.err
}

// @covers AC-TASKS-COMPLETION-001.2
// @covers AC-TASKS-COMPLETION-001.12
// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.20
func TestProcessOnEnter_CompletingStepKeepsSessionAndCompletion(t *testing.T) {
	ctx := context.Background()
	fixture := completingStepFixture(t, models.WorkflowProfileSessionStartPolicyReuse)
	source := &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", Position: 0, AgentProfileID: "profile-a",
	}
	done := &wfmodels.WorkflowStep{
		ID: "step-done", WorkflowID: "wf1", Position: 1, Name: "Done", CompleteTaskOnEnter: true,
	}
	fixture.stepGetter.steps[source.ID] = source
	fixture.stepGetter.steps[done.ID] = done

	// The terminal transition commits the destination step before on-enter
	// processing starts, then marks the task completed.
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE tasks SET workflow_step_id = ? WHERE id = ?`, done.ID, "t1")
	require.NoError(t, err)
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, fixture.current.ID, models.TaskSessionStateWaitingForInput, ""))
	fixture.current.State = models.TaskSessionStateWaitingForInput
	fixture.svc.markTaskCompletedForTerminalStep(ctx, "t1", done.ID)

	completed, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCompleted, completed.State)
	mockRepo := fixture.svc.taskRepo.(*mockTaskRepo)
	setMockTaskState(t, mockRepo, "t1", v1.TaskStateCompleted)

	fixture.svc.processOnEnter(ctx, "t1", fixture.current, done, "Test", 0, source)

	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCompleted, task.State, "completing entry must keep the task completed")
	require.Equal(t, v1.TaskStateCompleted, mockRepo.tasks["t1"].State,
		"completing entry must not write a preparing state")
	require.Zero(t, mockRepo.unconditionalWrites["t1"],
		"completing entry must not write SCHEDULING")

	sessions, err := fixture.repo.ListTaskSessions(ctx, "t1")
	require.NoError(t, err)
	require.Len(t, sessions, 1, "completing entry must not create a session")
	kept := sessions[0]
	require.Equal(t, fixture.current.ID, kept.ID, "completing entry must keep the same session")
	require.True(t, kept.IsPrimary, "the kept session must stay primary")
	require.NotEqual(t, models.TaskSessionStateCompleted, kept.State,
		"the kept session must not be retired")
	require.NotEqual(t, models.TaskSessionStateFailed, kept.State)
	require.NotEqual(t, models.TaskSessionStateCancelled, kept.State)

	fixture.agentMgr.mu.Lock()
	defer fixture.agentMgr.mu.Unlock()
	require.Empty(t, fixture.agentMgr.stopAgentArgs, "completing entry must not stop the source session")
}

// @covers AC-TASKS-COMPLETION-001.12
// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.20
func TestHandleTaskMoved_CompletingStepKeepsSessionAndCompletion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		fixture := completingStepFixture(t, models.WorkflowProfileSessionStartPolicyReuse)
		source, done := registerCompletingStepLifecycle(t, fixture)
		commitProfileSwitchEntry(t, fixture, done.ID)
		mockRepo := fixture.svc.taskRepo.(*mockTaskRepo)
		setMockTaskState(t, mockRepo, "t1", v1.TaskStateCompleted)

		fixture.svc.handleTaskMoved(ctx, watcher.TaskMovedEventData{
			TaskID:          "t1",
			SessionID:       fixture.current.ID,
			FromStepID:      source.ID,
			ToStepID:        done.ID,
			TaskDescription: "Test",
		})
		synctest.Wait()

		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, v1.TaskStateCompleted, task.State,
			"manual completing entry must keep the task completed")
		require.Equal(t, v1.TaskStateCompleted, mockRepo.tasks["t1"].State,
			"manual completing entry must not write a preparing state")

		sessions, err := fixture.repo.ListTaskSessions(ctx, "t1")
		require.NoError(t, err)
		require.Len(t, sessions, 1, "manual completing entry must not create a session")
		require.Equal(t, fixture.current.ID, sessions[0].ID)
		require.True(t, sessions[0].IsPrimary)

		fixture.agentMgr.mu.Lock()
		defer fixture.agentMgr.mu.Unlock()
		require.Empty(t, fixture.agentMgr.stopAgentArgs,
			"manual completing entry must not stop the source session")
	})
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.20
func TestPrepareWorkflowStepSession_CompletingStepRoutingBoundaries(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name      string
		step      *wfmodels.WorkflowStep
		configure func(t *testing.T, fixture *profileSwitchFixture)
	}{
		{
			name: "explicit step profile still switches",
			step: &wfmodels.WorkflowStep{
				ID: "step-done", WorkflowID: "wf1", Position: 1, CompleteTaskOnEnter: true,
				AgentProfileID: "profile-b",
			},
		},
		{
			name: "on-enter action still switches",
			step: &wfmodels.WorkflowStep{
				ID: "step-done", WorkflowID: "wf1", Position: 1, CompleteTaskOnEnter: true,
				Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{
					Type: wfmodels.OnEnterAutoStartAgent,
				}}},
			},
		},
		{
			name: "task replacement still switches",
			step: &wfmodels.WorkflowStep{
				ID: "step-done", WorkflowID: "wf1", Position: 1, CompleteTaskOnEnter: true,
			},
			configure: func(t *testing.T, fixture *profileSwitchFixture) {
				t.Helper()
				overrides, err := models.NewWorkflowAgentOverrides("wf1", []models.WorkflowAgentOverrideBinding{{
					StepID: "step-done", SourceProfileID: "profile-a", ReplacementProfileID: "profile-b",
				}})
				require.NoError(t, err)
				encoded, err := models.EncodeWorkflowAgentOverrides(overrides)
				require.NoError(t, err)
				_, err = fixture.repo.DB().ExecContext(ctx, `UPDATE tasks SET workflow_agent_overrides = ? WHERE id = ?`, encoded, "t1")
				require.NoError(t, err)
			},
		},
		{
			name: "non-completing final step still switches",
			step: &wfmodels.WorkflowStep{
				ID: "step-done", WorkflowID: "wf1", Position: 1,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixture := completingStepFixture(t, models.WorkflowProfileSessionStartPolicyReuse)
			fixture.stepGetter.steps[tc.step.ID] = tc.step
			if tc.configure != nil {
				tc.configure(t, fixture)
			}
			source := &wfmodels.WorkflowStep{
				ID: "step-a", WorkflowID: "wf1", Position: 0, AgentProfileID: "profile-a",
			}
			commitProfileSwitchEntry(t, fixture, tc.step.ID)

			selected, switched, err := fixture.svc.prepareWorkflowStepSession(
				ctx, "t1", fixture.current, tc.step, source)
			require.NoError(t, err)
			require.True(t, switched, "step must still switch to its own resolved profile")
			require.NotNil(t, selected)
			require.NotEqual(t, fixture.current.ID, selected.ID)
			require.Equal(t, "profile-b", selected.AgentProfileID)
		})
	}
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.20
func TestPrepareWorkflowStepSession_CompletingStepLookupFailureAbortsEntry(t *testing.T) {
	ctx := context.Background()
	fixture := completingStepFixture(t, models.WorkflowProfileSessionStartPolicyReuse)
	source, done := registerCompletingStepLifecycle(t, fixture)
	commitProfileSwitchEntry(t, fixture, done.ID)
	lookupErr := errors.New("next step lookup failed")
	fixture.svc.workflowStepGetter = nextStepLookupErrorGetter{
		mockStepGetter: fixture.stepGetter,
		err:            lookupErr,
	}

	_, switched, err := fixture.svc.prepareWorkflowStepSession(
		ctx, "t1", fixture.current, done, source)
	require.ErrorIs(t, err, lookupErr,
		"an unknown completing-step finality must abort the entry instead of switching")
	require.False(t, switched)

	sessions, err := fixture.repo.ListTaskSessions(ctx, "t1")
	require.NoError(t, err)
	require.Len(t, sessions, 1, "a failed completing-step lookup must not create a session")
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.21
// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.16
func TestSwitchSessionForStep_TerminalTaskStateUnchanged(t *testing.T) {
	ctx := context.Background()
	for _, state := range []v1.TaskState{
		v1.TaskStateCompleted, v1.TaskStateFailed, v1.TaskStateCancelled,
	} {
		t.Run(string(state), func(t *testing.T) {
			fixture := newProfileSwitchFixture(t,
				models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
			require.NoError(t, fixture.repo.UpdateTaskState(ctx, "t1", state))
			mockRepo := fixture.svc.taskRepo.(*mockTaskRepo)
			setMockTaskState(t, mockRepo, "t1", state)

			_, err := fixture.svc.switchSessionForStepWithPoliciesAndCandidateAndRoute(
				ctx, "t1", fixture.current, "profile-b",
				models.WorkflowProfileSessionStartPolicyReuse,
				models.WorkflowProfileSessionEndPolicyPark, nil, nil)
			require.NoError(t, err)

			persisted, err := fixture.repo.GetTask(ctx, "t1")
			require.NoError(t, err)
			require.Equal(t, state, persisted.State, "a switch must not change a terminal task state")
			require.Equal(t, state, mockRepo.tasks["t1"].State)
			require.Zero(t, mockRepo.unconditionalWrites["t1"],
				"a switch on a terminal task must not write SCHEDULING")
		})
	}

	t.Run("nonterminal task prepares", func(t *testing.T) {
		fixture := newProfileSwitchFixture(t,
			models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		mockRepo := fixture.svc.taskRepo.(*mockTaskRepo)
		setMockTaskState(t, mockRepo, "t1", v1.TaskStateInProgress)

		_, err := fixture.svc.switchSessionForStepWithPoliciesAndCandidateAndRoute(
			ctx, "t1", fixture.current, "profile-b",
			models.WorkflowProfileSessionStartPolicyReuse,
			models.WorkflowProfileSessionEndPolicyPark, nil, nil)
		require.NoError(t, err)
		require.Equal(t, v1.TaskStateScheduling, mockRepo.updatedStates["t1"])
	})

	t.Run("nonterminal failure restores prior state", func(t *testing.T) {
		fixture := newProfileSwitchFixture(t,
			models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		mockRepo := fixture.svc.taskRepo.(*mockTaskRepo)
		setMockTaskState(t, mockRepo, "t1", v1.TaskStateInProgress)
		promotionErr := errors.New("destination promotion failed")
		fixture.svc.repo = failProfileSwitchPromotionRepo{repoStore: fixture.repo, err: promotionErr}

		_, err := fixture.svc.switchSessionForStepWithPoliciesAndCandidateAndRoute(
			ctx, "t1", fixture.current, "profile-b",
			models.WorkflowProfileSessionStartPolicyReuse,
			models.WorkflowProfileSessionEndPolicyPark, nil, nil)
		require.ErrorIs(t, err, promotionErr)

		mockRepo.mu.Lock()
		defer mockRepo.mu.Unlock()
		require.Equal(t, []v1.TaskState{v1.TaskStateScheduling, v1.TaskStateInProgress},
			mockRepo.stateHistory["t1"])
		require.Equal(t, v1.TaskStateInProgress, mockRepo.tasks["t1"].State)
	})

	t.Run("completion during preflight is not overwritten", func(t *testing.T) {
		fixture := newProfileSwitchFixture(t,
			models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		mockRepo := fixture.svc.taskRepo.(*mockTaskRepo)
		// The state read used by the switch is stale IN_PROGRESS, while the
		// task row has already completed during preflight.
		setMockTaskState(t, mockRepo, "t1", v1.TaskStateCompleted)

		_, err := fixture.svc.switchSessionForStepWithPoliciesAndCandidateAndRoute(
			ctx, "t1", fixture.current, "profile-b",
			models.WorkflowProfileSessionStartPolicyReuse,
			models.WorkflowProfileSessionEndPolicyPark, nil, nil)
		require.NoError(t, err)

		mockRepo.mu.Lock()
		defer mockRepo.mu.Unlock()
		require.Equal(t, v1.TaskStateCompleted, mockRepo.tasks["t1"].State,
			"a completion committed during preflight must not be overwritten")
		require.NotContains(t, mockRepo.stateHistory["t1"], v1.TaskStateScheduling)
	})
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.20
func TestEffectiveWorkflowProfileForTask_CompletingStepKeepsNoConstraint(t *testing.T) {
	ctx := context.Background()
	fixture := completingStepFixture(t, models.WorkflowProfileSessionStartPolicyReuse)
	done := &wfmodels.WorkflowStep{
		ID: "step-done", WorkflowID: "wf1", Position: 1, Name: "Done", CompleteTaskOnEnter: true,
	}
	fixture.stepGetter.steps[done.ID] = done
	_, err := fixture.repo.DB().ExecContext(ctx,
		`UPDATE tasks SET workflow_step_id = ? WHERE id = ?`, done.ID, "t1")
	require.NoError(t, err)
	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	require.Empty(t, fixture.svc.effectiveWorkflowProfileForTask(ctx, task),
		"a completing step without agent work must not expect the workflow default profile")

	now := time.Now().UTC()
	staleDefault := &models.TaskSession{
		ID: "session-stale-default", TaskID: "t1", AgentProfileID: "profile-b",
		ExecutorID: "exec-local", ExecutorProfileID: "ep1", TaskEnvironmentID: "env-1",
		State: models.TaskSessionStateWaitingForInput, StartedAt: now, UpdatedAt: now,
	}
	expectedRecipient := &models.TaskSession{
		ID: "session-expected", TaskID: "t1", AgentProfileID: "profile-a",
		ExecutorID: "exec-local", ExecutorProfileID: "ep1", TaskEnvironmentID: "env-1",
		State: models.TaskSessionStateRunning, StartedAt: now, UpdatedAt: now,
	}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, staleDefault))
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, expectedRecipient))

	candidate := fixture.svc.bestPrimarySessionCandidate(
		ctx, "t1", []*models.TaskSession{staleDefault, expectedRecipient},
		fixture.current.ID, map[primaryCandidateAttemptKey]struct{}{}, false, false)
	require.Equal(t, expectedRecipient.ID, candidate.sessionID,
		"a completing step must not rank a stale default-profile session above the kept profile")
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.20
func TestPreflightWorkflowStepCredentials_CompletingStepIgnoresDefaultProfile(t *testing.T) {
	ctx := context.Background()
	fixture := newWorkflowExecutorAdmissionFixture(t, v1.TaskStateInProgress, models.TaskSessionStateWaitingForInput)
	getter := fixture.service.workflowStepGetter.(*mockStepGetter)
	getter.workflowAgentProfileID = "profile-default"
	done := &wfmodels.WorkflowStep{
		ID: "step-done", WorkflowID: "wf-1", Position: 1, Name: "Done", CompleteTaskOnEnter: true,
	}
	getter.steps[done.ID] = done
	fixture.executor.SetExecutorAdmission(func(ctx context.Context, _, _, _ string) (context.Context, error) {
		fixture.admissionCalls++
		return ctx, repoerrors.ErrExecutorProfileNotFound
	})

	err := fixture.service.PreflightWorkflowStepMove(ctx, "task-1", fixture.session, done)
	require.NoError(t, err, "a completing step without agent work must not preflight the default profile")
	require.Zero(t, fixture.admissionCalls)

	withAction := *done
	withAction.Events = wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{
		Type: wfmodels.OnEnterAutoStartAgent,
	}}}
	getter.steps[withAction.ID] = &withAction
	err = fixture.service.PreflightWorkflowStepMove(ctx, "task-1", fixture.session, &withAction)
	require.ErrorIs(t, err, repoerrors.ErrExecutorProfileNotFound,
		"a completing step with agent work must still preflight its destination")
	require.Equal(t, 1, fixture.admissionCalls)
}
