package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

// spawnSourceStep registers the direct-profile source step targeted by the later
// workflow entry, and returns its binding key.
func spawnSourceStep(t *testing.T, fixture *profileSwitchFixture) (*wfmodels.WorkflowStep, string) {
	t.Helper()
	source := &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", Position: 0, AgentProfileID: "profile-a",
	}
	fixture.stepGetter.steps[source.ID] = source
	return source, workflowSessionBindingTargetKey(source.ID)
}

func spawnLaunchRequest() *LaunchSessionRequest {
	return &LaunchSessionRequest{
		TaskID:                        "t1",
		Intent:                        IntentStart,
		AgentProfileID:                "profile-a",
		ProfileExplicit:               true,
		ExecutorID:                    "exec-local",
		ExecutorProfileID:             "ep1",
		Prompt:                        "prepare the helper work",
		PreserveWorkflowSourceBinding: true,
	}
}

// spawnBindingFixture is the shared precondition for the source-binding
// regressions. The saved binding carries the same workflow entry operation the
// launch resolves, and its timestamp is deliberately older than the task row so
// every real SQL scheduling write is deterministically newer. That makes the
// overwrite path reachable without a wall-clock sleep; the positive control in
// TestLaunchSpawnPreservesWorkflowSourceBinding proves the condition is real.
type spawnBindingFixture struct {
	*profileSwitchFixture
	source        *wfmodels.WorkflowStep
	targetKey     string
	bindingBefore *models.WorkflowSessionBinding
	entryIdentity string
	taskBefore    *models.Task
}

func newSpawnBindingFixture(t *testing.T) *spawnBindingFixture {
	t.Helper()
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	source, targetKey := spawnSourceStep(t, fixture)

	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	require.NotNil(t, task)
	entryIdentity := fixture.svc.workflowEntryIdentity(ctx, "t1")
	_, err = fixture.repo.UpsertWorkflowSessionBinding(ctx, &models.WorkflowSessionBinding{
		TaskID:         "t1",
		TargetKey:      targetKey,
		WorkflowID:     source.WorkflowID,
		AgentProfileID: source.AgentProfileID,
		SessionID:      fixture.current.ID,
		OperationID:    workflowSourceBindingOperationID(entryIdentity),
		UpdatedAt:      task.UpdatedAt.Add(-time.Hour),
	})
	require.NoError(t, err)
	bindingBefore, err := fixture.repo.GetWorkflowSessionBinding(ctx, "t1", targetKey)
	require.NoError(t, err)
	require.NotNil(t, bindingBefore)
	require.True(t, task.UpdatedAt.After(bindingBefore.UpdatedAt))

	// beginTaskScheduling and finishTaskScheduling must reach the real SQL task
	// row, not only the in-memory mock, or the timestamp condition is unproven.
	fixture.svc.taskRepo = orphanSQLTaskStates{
		mockTaskRepo: fixture.svc.taskRepo.(*mockTaskRepo),
		repo:         fixture.repo,
	}
	return &spawnBindingFixture{
		profileSwitchFixture: fixture,
		source:               source,
		targetKey:            targetKey,
		bindingBefore:        bindingBefore,
		entryIdentity:        entryIdentity,
		taskBefore:           task,
	}
}

// requireLaunchPrecondition proves the launch or replay performed a real SQL
// task write that is newer than the saved binding while staying in the same
// workflow entry. Without it an equal-timestamp write could reject the rebind on
// its own and the preservation assertion would pass vacuously.
func (f *spawnBindingFixture) requireLaunchPrecondition(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	taskAfter, err := f.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	require.True(t, taskAfter.UpdatedAt.After(f.taskBefore.UpdatedAt),
		"the launch must perform a newer SQL task write")
	require.True(t, taskAfter.UpdatedAt.After(f.bindingBefore.UpdatedAt),
		"the task timestamp used by the launch must be newer than the saved binding")

	entryIdentityAfter := f.svc.workflowEntryIdentity(ctx, "t1")
	require.Equal(t, f.entryIdentity, entryIdentityAfter,
		"a preservation claim requires the same workflow entry")
	require.Equal(t, workflowSourceBindingOperationID(f.entryIdentity), f.bindingBefore.OperationID)
}

func (f *spawnBindingFixture) requireBindingUnchanged(t *testing.T) {
	t.Helper()
	after, err := f.repo.GetWorkflowSessionBinding(context.Background(), "t1", f.targetKey)
	require.NoError(t, err)
	require.NotNil(t, after)
	require.Equal(t, *f.bindingBefore, *after,
		"spawn must not rebind the source step to the helper session")
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.4, AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.8
func TestLaunchSpawnPreservesWorkflowSourceBinding(t *testing.T) {
	ctx := context.Background()
	fixture := newSpawnBindingFixture(t)

	response, err := fixture.svc.LaunchSession(ctx, spawnLaunchRequest())
	require.NoError(t, err)
	require.NotEmpty(t, response.SessionID)
	require.NotEqual(t, fixture.current.ID, response.SessionID)

	fixture.requireLaunchPrecondition(t)
	fixture.requireBindingUnchanged(t)

	// Positive control: with the same timestamp and entry setup, an ordinary
	// start with the policy off must reach and replace the saved binding. If
	// the timestamp condition above ever stopped holding, this control would
	// fail instead of letting the preservation assertion pass vacuously.
	t.Run("control: ordinary start rebinds the source step", func(t *testing.T) {
		control := newSpawnBindingFixture(t)
		request := spawnLaunchRequest()
		request.PreserveWorkflowSourceBinding = false
		controlResponse, err := control.svc.LaunchSession(ctx, request)
		require.NoError(t, err)
		require.NotEmpty(t, controlResponse.SessionID)

		control.requireLaunchPrecondition(t)
		after, err := control.repo.GetWorkflowSessionBinding(ctx, "t1", control.targetKey)
		require.NoError(t, err)
		require.NotNil(t, after)
		require.Equal(t, controlResponse.SessionID, after.SessionID,
			"the control must prove the overwrite path is reachable under this timestamp setup")
		require.True(t, after.UpdatedAt.After(control.bindingBefore.UpdatedAt))
	})
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.6
func TestLaunchSpawnDoesNotCreateWorkflowSourceBinding(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	source, targetKey := spawnSourceStep(t, fixture)

	response, err := fixture.svc.LaunchSession(ctx, spawnLaunchRequest())
	require.NoError(t, err)
	require.NotEmpty(t, response.SessionID)

	binding, err := fixture.repo.GetWorkflowSessionBinding(ctx, "t1", targetKey)
	require.NoError(t, err)
	require.Nil(t, binding, "a helper session must not create a source-step binding")

	target := &wfmodels.WorkflowStep{
		ID: "step-review", WorkflowID: "wf1", Position: 1,
		SessionTarget:             &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetStep, StepID: source.ID},
		ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyReuse,
	}
	helper, err := fixture.repo.GetTaskSession(ctx, response.SessionID)
	require.NoError(t, err)
	fallback, _, err := fixture.svc.prepareExplicitWorkflowSession(ctx, "t1", helper, target, source)
	require.NoError(t, err)
	require.NotNil(t, fallback)
	require.NotEqual(t, helper.ID, fallback.ID,
		"an absent source binding must use a fresh fallback conversation, not the helper")
	require.NotEqual(t, fixture.current.ID, fallback.ID)
	require.Equal(t, "profile-a", fallback.AgentProfileID)
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.4
func TestManualInitialStartRecordsWorkflowSourceBinding(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	_, targetKey := spawnSourceStep(t, fixture)

	request := spawnLaunchRequest()
	request.PreserveWorkflowSourceBinding = false
	response, err := fixture.svc.LaunchSession(ctx, request)
	require.NoError(t, err)
	require.NotEmpty(t, response.SessionID)

	binding, err := fixture.repo.GetWorkflowSessionBinding(ctx, "t1", targetKey)
	require.NoError(t, err)
	require.NotNil(t, binding)
	require.Equal(t, response.SessionID, binding.SessionID,
		"an ordinary start without a supplied step still records its recipient")
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.4
func TestSpawnThenEnterSourceTargetUsesBoundSession(t *testing.T) {
	ctx := context.Background()
	fixture := newSpawnBindingFixture(t)
	source := fixture.source
	const marker = "later source target marker"
	target := &wfmodels.WorkflowStep{
		ID: "step-review", WorkflowID: "wf1", Position: 1, AgentProfileID: "profile-a",
		Prompt:                    marker,
		SessionTarget:             &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetStep, StepID: source.ID},
		ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyReuse,
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{
			Type: wfmodels.OnEnterAutoStartAgent,
		}}},
	}
	fixture.stepGetter.steps[target.ID] = target

	response, err := fixture.svc.LaunchSession(ctx, spawnLaunchRequest())
	require.NoError(t, err)
	require.NotEmpty(t, response.SessionID)
	helper, err := fixture.repo.GetTaskSession(ctx, response.SessionID)
	require.NoError(t, err)
	require.NotEqual(t, fixture.current.ID, helper.ID)
	seedExecutorRunning(t, fixture.repo, helper.ID, "t1", "execution-helper")

	fixture.requireLaunchPrecondition(t)
	fixture.requireBindingUnchanged(t)

	// Both same-profile conversations are idle when the later entry runs, so
	// the entry dispatches its prompt instead of queueing it.
	for _, session := range []*models.TaskSession{fixture.current, helper} {
		session.State = models.TaskSessionStateWaitingForInput
		require.NoError(t, fixture.repo.UpdateTaskSession(ctx, session))
	}

	delivered := make(chan promptCall, 1)
	fixture.agentMgr.isAgentReadyFn = func(context.Context, string) bool { return true }
	fixture.agentMgr.isAgentRunning = true
	fixture.agentMgr.promptAgentFunc = func(
		_ context.Context, executionID, prompt string, _ []v1.MessageAttachment, _ bool,
	) (*executor.PromptResult, error) {
		if strings.Contains(prompt, marker) {
			select {
			case delivered <- promptCall{ExecutionID: executionID, Prompt: prompt}:
			default:
			}
		}
		return &executor.PromptResult{}, nil
	}

	resolution, err := fixture.svc.resolveWorkflowSessionTarget(ctx, "t1", target)
	require.NoError(t, err)
	require.NotNil(t, resolution.session)
	require.Equal(t, fixture.current.ID, resolution.session.ID,
		"the live same-profile helper must not replace the source conversation")

	fixture.svc.processOnEnter(ctx, "t1", fixture.current, target, "task description", 0, source)

	select {
	case call := <-delivered:
		require.Equal(t, "execution-a", call.ExecutionID,
			"the later explicit target must send its prompt to the original source conversation")
	case <-time.After(2 * time.Second):
		t.Fatal("later explicit source target did not deliver a prompt")
	}

	fixture.requireBindingUnchanged(t)
}

func adHocPeer(t *testing.T, f *spawnBindingFixture) *models.TaskSession {
	t.Helper()
	helper := &models.TaskSession{ID: "aux", TaskID: "t1", AgentProfileID: "profile-a", State: models.TaskSessionStateWaitingForInput, Metadata: map[string]any{models.SessionMetaKeyAdHoc: true}, StartedAt: time.Now(), UpdatedAt: time.Now()}
	require.NoError(t, f.repo.CreateTaskSession(t.Context(), helper))
	return helper
}

func managedPromptDelivery(t *testing.T, f *spawnBindingFixture) <-chan promptCall {
	t.Helper()
	f.current.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, f.repo.UpdateTaskSession(t.Context(), f.current))
	f.stepGetter.steps["step-b"] = &wfmodels.WorkflowStep{
		ID: "step-b", WorkflowID: "wf1", AgentProfileID: "profile-a", Position: 1, Prompt: "managed step prompt",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}
	delivered := make(chan promptCall, 2)
	f.agentMgr.isAgentReadyFn = func(context.Context, string) bool { return true }
	f.agentMgr.isAgentRunning = true
	f.agentMgr.promptAgentFunc = func(_ context.Context, id, prompt string, _ []v1.MessageAttachment, _ bool) (*executor.PromptResult, error) {
		delivered <- promptCall{ExecutionID: id, Prompt: prompt}
		return &executor.PromptResult{}, nil
	}
	return delivered
}

func requireManagedPrompt(t *testing.T, delivered <-chan promptCall) {
	t.Helper()
	call := requireManagedPromptCall(t, delivered)
	require.Contains(t, call.Prompt, "managed step prompt")
	require.Empty(t, delivered)
}

func requireManagedPromptCall(t *testing.T, delivered <-chan promptCall) promptCall {
	t.Helper()
	select {
	case call := <-delivered:
		require.Equal(t, "execution-a", call.ExecutionID)
		return call
	case <-time.After(4 * time.Second):
		t.Fatal("missing managed prompt")
		return promptCall{}
	}
}

func TestAdHocCompletion(t *testing.T) {
	for _, engine := range []bool{false, true} {
		for _, gated := range []bool{false, true} {
			f := newSpawnBindingFixture(t)
			helper := adHocPeer(t, f)
			ctx := t.Context()
			f.source.AgentProfileID = ""
			f.source.AutoAdvanceRequiresSignal = gated
			f.source.Events.OnTurnComplete = []wfmodels.OnTurnCompleteAction{{Type: wfmodels.OnTurnCompleteMoveToNext}}
			delivered := managedPromptDelivery(t, f)
			if gated {
				signal := models.PendingStepCompletionSignal{StepID: f.source.ID, Source: models.StepCompletionSourceAgent, Summary: "done", SignaledAt: time.Now().UTC(), WorkflowStepTransitionID: signalEntryForSession(t, f.repo, helper.ID)}
				require.NoError(t, f.repo.SetSessionMetadataKey(ctx, helper.ID, models.SessionMetaKeyPendingStepCompletion, signal))
				var err error
				helper, err = f.repo.GetTaskSession(ctx, helper.ID)
				require.NoError(t, err)
			}
			if engine {
				f.svc.SetWorkflowStepGetter(f.stepGetter)
				require.True(t, f.svc.processOnTurnCompleteViaEngine(ctx, "t1", helper))
			} else {
				f.svc.workflowEngine = nil
				require.True(t, f.svc.processOnTurnComplete(ctx, f.taskBefore, helper))
			}
			requireManagedPrompt(t, delivered)
			require.Eventually(t, func() bool {
				task, err := f.repo.GetTask(ctx, "t1")
				if err != nil {
					return false
				}
				route, ok := models.LoadWorkflowSessionRoute(task.Metadata)
				return task.WorkflowStepID == "step-b" && ok && route.DestinationID == f.current.ID
			}, 3*time.Second, 10*time.Millisecond, "engine=%v gated=%v", engine, gated)
		}
	}
}

func TestAdHocOwnerGuard(t *testing.T) {
	f := newSpawnBindingFixture(t)
	helper := adHocPeer(t, f)
	f.source.AgentProfileID = ""
	task := f.taskBefore
	_, ok := f.svc.withWorkflowSessionOwnerGuardForCompletion(t.Context(), task, helper, f.source)
	require.True(t, ok)
	task.Metadata = map[string]any{models.MetaKeyWorkflowSessionRoute: models.WorkflowSessionRoute{OperationID: "review", DestinationStepID: f.source.ID, DestinationID: f.current.ID, TargetKind: "profile", Phase: "committed", OwnerEpoch: 1, OwnerEntryIDSet: true}}
	_, ok = f.svc.withWorkflowSessionOwnerGuardForCompletion(t.Context(), task, helper, f.source)
	require.False(t, ok)
}

func TestAdHocControls(t *testing.T) {
	f := newSpawnBindingFixture(t)
	resp, err := f.svc.LaunchSession(t.Context(), spawnLaunchRequest())
	require.NoError(t, err)
	session, err := f.repo.GetTaskSession(t.Context(), resp.SessionID)
	require.NoError(t, err)
	require.True(t, session.IsAdHoc())
	f.requireBindingUnchanged(t)
}

func TestAdHocOfficeLaunchRejectsBeforeReusingSession(t *testing.T) {
	for _, tc := range []struct {
		name            string
		intent          SessionIntent
		adHoc           bool
		preserveBinding bool
	}{
		{name: "new session start", intent: IntentStart, adHoc: true},
		{name: "new session prepare", intent: IntentPrepare, adHoc: true},
		{name: "spawned helper", intent: IntentStart, preserveBinding: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSpawnBindingFixture(t)
			task, err := f.repo.GetTask(t.Context(), "t1")
			require.NoError(t, err)
			task.ProjectID = "project-office"
			require.NoError(t, f.repo.UpdateTask(t.Context(), task))
			task, err = f.repo.GetTask(t.Context(), task.ID)
			require.NoError(t, err)
			require.True(t, task.IsFromOffice)

			before, err := f.repo.ListTaskSessions(t.Context(), task.ID)
			require.NoError(t, err)
			require.Len(t, before, 1)
			require.False(t, before[0].IsAdHoc())

			req := spawnLaunchRequest()
			req.Intent = tc.intent
			req.AdHoc = tc.adHoc
			req.PreserveWorkflowSourceBinding = tc.preserveBinding
			if tc.intent == IntentPrepare {
				req.Prompt = ""
			}
			_, err = f.svc.LaunchSession(t.Context(), req)
			require.ErrorContains(t, err, "ad hoc sessions are not supported for Office tasks")

			after, err := f.repo.ListTaskSessions(t.Context(), task.ID)
			require.NoError(t, err)
			require.Equal(t, before, after)
		})
	}
}

// A step entry that sends no prompt must not move primary away from the
// conversation the user chose.
func TestAdHocPrimarySurvivesPromptlessStepEntry(t *testing.T) {
	f := newSpawnBindingFixture(t)
	source, _ := spawnSourceStep(t, f.profileSwitchFixture)
	helper := adHocPeer(t, f)
	require.NoError(t, f.repo.SetSessionPrimary(t.Context(), helper.ID))
	target := &wfmodels.WorkflowStep{ID: "step-b", WorkflowID: "wf1", AgentProfileID: "profile-a", Position: 1}
	f.stepGetter.steps[target.ID] = target
	task, err := f.repo.GetTask(t.Context(), "t1")
	require.NoError(t, err)
	task.WorkflowStepID = target.ID
	require.NoError(t, f.repo.UpdateTask(t.Context(), task))
	current, err := f.repo.GetTaskSession(t.Context(), f.current.ID)
	require.NoError(t, err)

	f.svc.processOnEnter(t.Context(), "t1", current, target, "task description", 0, source)

	primary, err := f.repo.GetPrimarySessionByTaskID(t.Context(), "t1")
	require.NoError(t, err)
	require.Equal(t, helper.ID, primary.ID)

	// The managed session still owns the entry, so it can complete the step.
	task, err = f.repo.GetTask(t.Context(), "t1")
	require.NoError(t, err)
	route, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	require.True(t, ok)
	require.Equal(t, workflowSessionRouteCommitted, route.Phase)
	require.Equal(t, f.current.ID, route.DestinationID)
	require.True(t, route.OwnerEntryIDSet)
	require.Positive(t, route.OwnerEpoch)
}
