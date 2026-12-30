package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/gitcredentials"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

type workflowTargetTestCredentialIssuer struct{}

func (workflowTargetTestCredentialIssuer) Issue(context.Context, gitcredentials.Scope) (gitcredentials.Lease, error) {
	return gitcredentials.Lease{Token: "opaque-test-lease"}, nil
}

type failWorkflowRouteMetadataRepo struct {
	repoStore
	fail bool
}

type revisitedWorkflowBindingBarrierRepo struct {
	repoStore
	bindingStore workflowSessionBindingStore
	firstReady   chan struct{}
	releaseFirst chan struct{}
	firstOnce    sync.Once
}

func (r *revisitedWorkflowBindingBarrierRepo) UpsertWorkflowSessionBinding(
	ctx context.Context,
	binding *models.WorkflowSessionBinding,
) (bool, error) {
	if binding.OperationID == "workflow-step-entry-v2:entry:00000000000000000041" {
		r.firstOnce.Do(func() { close(r.firstReady) })
		<-r.releaseFirst
	}
	return r.bindingStore.UpsertWorkflowSessionBinding(ctx, binding)
}

func (r *revisitedWorkflowBindingBarrierRepo) GetWorkflowSessionBinding(
	ctx context.Context,
	taskID, targetKey string,
) (*models.WorkflowSessionBinding, error) {
	return r.bindingStore.GetWorkflowSessionBinding(ctx, taskID, targetKey)
}

func (r *failWorkflowRouteMetadataRepo) SetTaskMetadataKey(ctx context.Context, taskID, key string, value interface{}) error {
	if r.fail && key == models.MetaKeyWorkflowSessionRoute {
		return errors.New("workflow route metadata write failed")
	}
	return r.repoStore.SetTaskMetadataKey(ctx, taskID, key, value)
}

func TestValidateWorkflowSessionTargetSource(t *testing.T) {
	tests := []struct {
		name    string
		dest    *wfmodels.WorkflowStep
		source  *wfmodels.WorkflowStep
		wantErr string
	}{
		{
			name: "valid earlier direct profile",
			dest: &wfmodels.WorkflowStep{ID: "review", WorkflowID: "workflow", Position: 2},
			source: &wfmodels.WorkflowStep{
				ID: "implement", WorkflowID: "workflow", Position: 1, AgentProfileID: "profile-a",
			},
		},
		{
			name:    "foreign workflow",
			dest:    &wfmodels.WorkflowStep{ID: "review", WorkflowID: "workflow", Position: 2},
			source:  &wfmodels.WorkflowStep{ID: "implement", WorkflowID: "other", Position: 1, AgentProfileID: "profile-a"},
			wantErr: "belongs to another workflow",
		},
		{
			name:    "later source",
			dest:    &wfmodels.WorkflowStep{ID: "review", WorkflowID: "workflow", Position: 1},
			source:  &wfmodels.WorkflowStep{ID: "implement", WorkflowID: "workflow", Position: 2, AgentProfileID: "profile-a"},
			wantErr: "not earlier",
		},
		{
			name:    "source without direct profile",
			dest:    &wfmodels.WorkflowStep{ID: "review", WorkflowID: "workflow", Position: 2},
			source:  &wfmodels.WorkflowStep{ID: "implement", WorkflowID: "workflow", Position: 1},
			wantErr: "must use a direct agent profile",
		},
		{
			name: "indirect source",
			dest: &wfmodels.WorkflowStep{ID: "review", WorkflowID: "workflow", Position: 2},
			source: &wfmodels.WorkflowStep{
				ID: "implement", WorkflowID: "workflow", Position: 1, AgentProfileID: "profile-a",
				SessionTarget: &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial},
			},
			wantErr: "must use a direct agent profile",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateWorkflowSessionTargetSource(tt.dest, tt.source)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestSelectExplicitWorkflowStartSessionFallsBackFromTerminalTarget(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	terminal := fixture.current
	terminal.State = models.TaskSessionStateCompleted
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, terminal))

	step := &wfmodels.WorkflowStep{
		ID: "step-review", WorkflowID: "wf1", Position: 1,
		SessionTarget:             &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial},
		ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyReuse,
	}
	selected, profileID, err := fixture.svc.selectExplicitWorkflowStartSession(ctx, "t1", step)

	require.NoError(t, err)
	require.Nil(t, selected)
	require.Equal(t, "profile-a", profileID)
}

func TestCandidatePreflightIgnoresTerminalStepBinding(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	overrides, err := models.NewWorkflowAgentOverrides("wf1", []models.WorkflowAgentOverrideBinding{{
		StepID: "implement", SourceProfileID: "profile-a", ReplacementProfileID: "profile-b",
	}})
	require.NoError(t, err)
	source := &wfmodels.WorkflowStep{ID: "implement", WorkflowID: "wf1", Position: 0, AgentProfileID: "profile-a"}
	target := &wfmodels.WorkflowStep{
		ID: "pr", WorkflowID: "wf1", Position: 1,
		ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyReuse,
		SessionTarget:             &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetStep, StepID: source.ID},
	}
	fixture.stepGetter.steps[source.ID] = source
	fixture.stepGetter.steps[target.ID] = target

	require.NoError(t, fixture.repo.CreateExecutor(ctx, &models.Executor{
		ID: "exec-ssh", Name: "SSH", Type: models.ExecutorTypeSSH,
	}))
	require.NoError(t, fixture.repo.CreateExecutorProfile(ctx, &models.ExecutorProfile{
		ID: "executor-profile-a", ExecutorID: "exec-ssh", Name: "A with GitHub token",
		Config: map[string]string{"remote_auth_secrets": `{"gh_cli_env":"test-token"}`},
	}))
	require.NoError(t, fixture.repo.CreateExecutorProfile(ctx, &models.ExecutorProfile{
		ID: "executor-profile-b", ExecutorID: "exec-ssh", Name: "B without GitHub token",
	}))
	fixture.current.ExecutorID = "exec-ssh"
	fixture.current.ExecutorProfileID = "executor-profile-a"
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, fixture.current))
	terminal := &models.TaskSession{
		ID: "terminal-profile-b", TaskID: task.ID, AgentProfileID: "profile-b",
		ExecutorID: "exec-ssh", ExecutorProfileID: "executor-profile-b",
		State: models.TaskSessionStateCompleted,
	}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, terminal))
	_, err = fixture.repo.UpsertWorkflowSessionBinding(ctx, &models.WorkflowSessionBinding{
		TaskID: task.ID, TargetKey: workflowSessionBindingTargetKey(source.ID),
		WorkflowID: "wf1", AgentProfileID: "profile-b", SessionID: terminal.ID,
		OperationID: "candidate-terminal-binding", UpdatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	require.NoError(t, fixture.repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-invalid-github", WorkspaceID: "ws1", Name: "Invalid GitHub remote",
		SourceType: "local", Provider: "github", RemoteURL: "https://forge.example/acme/repo.git",
	}))
	require.NoError(t, fixture.repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: "task-repo-invalid-github", TaskID: task.ID, RepositoryID: "repo-invalid-github",
	}))
	fixture.svc.executor.SetGitHubCredentialBroker(
		workflowTargetTestCredentialIssuer{}, "https://kandev.example/api/v1/github/credentials/resolve",
	)
	candidate := *task
	candidate.WorkflowAgentOverrides = overrides

	require.NoError(t, fixture.svc.PreflightWorkflowStepChange(ctx, &candidate, fixture.current, target),
		"the terminal binding is not reused; preflight must use the current session's executor profile")
}

func TestRecordWorkflowSourceBindingIgnoresDelayedEntryAfterTaskMoves(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	source := &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", AgentProfileID: "profile-a",
	}
	require.NoError(t, fixture.svc.recordWorkflowSourceBinding(ctx, "t1", source, fixture.current))

	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	task.WorkflowStepID = "step-b"
	require.NoError(t, fixture.repo.UpdateTask(ctx, task))

	stale := &models.TaskSession{ID: "stale-session", TaskID: "t1", AgentProfileID: "profile-a"}
	require.NoError(t, fixture.svc.recordWorkflowSourceBinding(ctx, "t1", source, stale))

	binding, err := fixture.repo.GetWorkflowSessionBinding(ctx, "t1", workflowSessionBindingTargetKey(source.ID))
	require.NoError(t, err)
	require.Equal(t, fixture.current.ID, binding.SessionID)
}

func TestWorkflowSessionTargetUsesTaskEffectiveSourceProfile(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	overrides, err := models.NewWorkflowAgentOverrides("wf1", []models.WorkflowAgentOverrideBinding{
		{StepID: "step-a", SourceProfileID: "profile-a", ReplacementProfileID: "profile-b"},
	})
	require.NoError(t, err)
	encodedOverrides, err := models.EncodeWorkflowAgentOverrides(overrides)
	require.NoError(t, err)
	_, err = fixture.repo.DB().ExecContext(ctx, `UPDATE tasks SET workflow_agent_overrides = ? WHERE id = ?`, encodedOverrides, "t1")
	require.NoError(t, err)

	source := &wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", Position: 0, AgentProfileID: "profile-a"}
	target := &wfmodels.WorkflowStep{
		ID: "step-review", WorkflowID: "wf1", Position: 1,
		SessionTarget: &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetStep, StepID: source.ID},
	}
	fixture.stepGetter.steps[source.ID] = source
	session := &models.TaskSession{ID: "session-b", TaskID: "t1", AgentProfileID: "profile-b"}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, session))
	require.NoError(t, fixture.svc.recordWorkflowSourceBinding(ctx, "t1", source, session))

	resolution, err := fixture.svc.resolveWorkflowSessionTarget(ctx, "t1", target)
	require.NoError(t, err)
	require.Equal(t, session.ID, resolution.session.ID)
	require.Equal(t, "profile-b", resolution.profileID)
}

func TestWorkflowChangeCredentialPreflightUsesCandidateBoundSession(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	now := time.Now().UTC()
	require.NoError(t, fixture.repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "wf-destination", WorkspaceID: "ws1", Name: "Destination", CreatedAt: now, UpdatedAt: now,
	}))
	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	candidateOverrides, err := models.NewWorkflowAgentOverrides("wf-destination", []models.WorkflowAgentOverrideBinding{{
		StepID: "implement", SourceProfileID: "profile-a", ReplacementProfileID: "profile-b",
	}})
	require.NoError(t, err)
	source := &wfmodels.WorkflowStep{
		ID: "implement", WorkflowID: "wf-destination", Position: 0, AgentProfileID: "profile-a",
	}
	target := &wfmodels.WorkflowStep{
		ID: "pr", WorkflowID: "wf-destination", Position: 1,
		ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyReuse,
		SessionTarget:             &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetStep, StepID: source.ID},
	}
	fixture.stepGetter.steps[source.ID] = source
	fixture.stepGetter.steps[target.ID] = target

	require.NoError(t, fixture.repo.CreateExecutor(ctx, &models.Executor{
		ID: "exec-ssh", Name: "SSH", Type: models.ExecutorTypeSSH,
	}))
	require.NoError(t, fixture.repo.CreateExecutorProfile(ctx, &models.ExecutorProfile{
		ID: "executor-profile-a", ExecutorID: "exec-ssh", Name: "A without GitHub token",
	}))
	require.NoError(t, fixture.repo.CreateExecutorProfile(ctx, &models.ExecutorProfile{
		ID: "executor-profile-b", ExecutorID: "exec-ssh", Name: "B with GitHub token",
		Config: map[string]string{"remote_auth_secrets": `{"gh_cli_env":"test-token"}`},
	}))
	fixture.current.ExecutorID = "exec-ssh"
	fixture.current.ExecutorProfileID = "executor-profile-a"
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, fixture.current))
	bound := &models.TaskSession{
		ID: "session-profile-b", TaskID: task.ID, AgentProfileID: "profile-b",
		ExecutorID: "exec-ssh", ExecutorProfileID: "executor-profile-b",
		State: models.TaskSessionStateWaitingForInput,
	}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, bound))
	_, err = fixture.repo.UpsertWorkflowSessionBinding(ctx, &models.WorkflowSessionBinding{
		TaskID: task.ID, TargetKey: workflowSessionBindingTargetKey(source.ID),
		WorkflowID: "wf-destination", AgentProfileID: "profile-b", SessionID: bound.ID,
		OperationID: "preflight-candidate-binding", UpdatedAt: now,
	})
	require.NoError(t, err)
	require.NoError(t, fixture.repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-invalid-github", WorkspaceID: "ws1", Name: "Invalid GitHub remote",
		SourceType: "local", Provider: "github", RemoteURL: "https://forge.example/acme/repo.git",
	}))
	require.NoError(t, fixture.repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: "task-repo-invalid-github", TaskID: task.ID, RepositoryID: "repo-invalid-github",
	}))
	fixture.svc.executor.SetGitHubCredentialBroker(
		workflowTargetTestCredentialIssuer{}, "https://kandev.example/api/v1/github/credentials/resolve",
	)
	candidate := *task
	candidate.WorkflowID = "wf-destination"
	candidate.WorkflowAgentOverrides = candidateOverrides

	err = fixture.svc.PreflightWorkflowStepChange(ctx, &candidate, fixture.current, target)
	require.NoError(t, err, "candidate binding B supplies its own remote Git credential profile")
}

func TestRecordWorkflowSourceBindingDoesNotOverwriteRevisitedSourceEntry(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	source := &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", AgentProfileID: "profile-a",
	}
	second := &models.TaskSession{ID: "session-a-revisit", TaskID: "t1", AgentProfileID: "profile-a"}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, second))

	require.NoError(t, fixture.svc.recordWorkflowSourceBinding(ctx, "t1", source, fixture.current, 41))
	require.NoError(t, fixture.svc.recordWorkflowSourceBinding(ctx, "t1", source, second, 42))
	// E1 resumes after E2 has already committed while the task is back on the
	// same source step. Its current-step guard alone is insufficient; the
	// immutable entry operation must lose the conditional write.
	require.NoError(t, fixture.svc.recordWorkflowSourceBinding(ctx, "t1", source, fixture.current, 41))

	binding, err := fixture.repo.GetWorkflowSessionBinding(ctx, "t1", workflowSessionBindingTargetKey(source.ID))
	require.NoError(t, err)
	require.Equal(t, second.ID, binding.SessionID)
	require.Equal(t, "workflow-step-entry-v2:entry:00000000000000000042", binding.OperationID)
}

func TestRevisitedSourceBindingBarrierPreservesLaterTargetSelection(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	source := &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", Position: 0, AgentProfileID: "profile-a",
	}
	target := &wfmodels.WorkflowStep{
		ID: "step-review", WorkflowID: "wf1", Position: 1,
		SessionTarget: &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetStep, StepID: source.ID},
	}
	fixture.stepGetter.steps[source.ID] = source
	second := &models.TaskSession{ID: "session-a-revisit-barrier", TaskID: "t1", AgentProfileID: "profile-a"}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, second))

	barrierRepo := &revisitedWorkflowBindingBarrierRepo{
		repoStore:    fixture.repo,
		bindingStore: fixture.repo,
		firstReady:   make(chan struct{}),
		releaseFirst: make(chan struct{}),
	}
	fixture.svc.repo = barrierRepo
	firstErr := make(chan error, 1)
	go func() {
		firstErr <- fixture.svc.recordWorkflowSourceBinding(ctx, "t1", source, fixture.current, 41)
	}()
	<-barrierRepo.firstReady
	secondErr := fixture.svc.recordWorkflowSourceBinding(ctx, "t1", source, second, 42)
	close(barrierRepo.releaseFirst)
	require.NoError(t, secondErr)
	require.NoError(t, <-firstErr)

	resolution, err := fixture.svc.resolveWorkflowSessionTarget(ctx, "t1", target)
	require.NoError(t, err)
	require.Equal(t, second.ID, resolution.session.ID)
}

func TestLoadRecordedWorkflowSessionRouteReturnsCommittedDestination(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	target := &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetStep, StepID: "step-a"}
	step := &wfmodels.WorkflowStep{
		ID: "step-review", WorkflowID: "wf1", Position: 1, SessionTarget: target,
	}
	operationID := workflowSessionRouteID("t1", step.ID, "", target, models.WorkflowProfileSessionStartPolicyReuse)
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
		OperationID:       operationID,
		DestinationStepID: step.ID,
		TargetKind:        string(target.Kind),
		TargetStepID:      target.StepID,
		AgentProfileID:    "profile-a",
		DestinationID:     fixture.current.ID,
		Phase:             workflowSessionRouteCommitted,
	}))

	route, session, err := fixture.svc.loadRecordedWorkflowSessionRoute(ctx, "t1", operationID, step, "profile-a")

	require.NoError(t, err)
	require.NotNil(t, route)
	require.Equal(t, workflowSessionRouteCommitted, route.Phase)
	require.NotNil(t, session)
	require.Equal(t, fixture.current.ID, session.ID)
}

func TestLoadRecordedWorkflowSessionRouteAllowsFreshFallbackFromDeletedDestination(t *testing.T) {
	for _, phase := range []string{workflowSessionRoutePrepared, workflowSessionRouteCommitted} {
		t.Run(phase, func(t *testing.T) {
			ctx := context.Background()
			fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
			target := &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial}
			step := &wfmodels.WorkflowStep{ID: "step-review", WorkflowID: "wf1", Position: 1, SessionTarget: target}
			operationID := workflowSessionRouteID("t1", step.ID, "entry:00000000000000000007", target, models.WorkflowProfileSessionStartPolicyReuse)
			require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
				OperationID:       operationID,
				DestinationStepID: step.ID,
				TargetKind:        string(target.Kind),
				AgentProfileID:    "profile-a",
				DestinationID:     "deleted-destination",
				Phase:             phase,
			}))

			route, session, err := fixture.svc.loadRecordedWorkflowSessionRoute(ctx, "t1", operationID, step, "profile-a")
			require.NoError(t, err, "a deleted destination must not block every start in this step entry")
			require.NotNil(t, route)
			require.Nil(t, session, "the caller allocates the target profile's fresh session")
		})
	}
}

func TestPrepareExplicitWorkflowSessionReplacesDeletedRouteDestinationOnce(t *testing.T) {
	for _, phase := range []string{workflowSessionRoutePrepared, workflowSessionRouteCommitted} {
		t.Run(phase, func(t *testing.T) {
			ctx := context.Background()
			startPolicy := models.WorkflowProfileSessionStartPolicyNew
			fixture := newProfileSwitchFixture(t, startPolicy, models.WorkflowProfileSessionEndPolicyPark)
			target := &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial}
			step := &wfmodels.WorkflowStep{
				ID: "step-review", WorkflowID: "wf1", Position: 1,
				SessionTarget: target, ProfileSessionStartPolicy: startPolicy,
			}
			source := &wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", AgentProfileID: "profile-a"}
			entryID, err := fixture.repo.GetLatestTaskStepTransitionID(ctx, "t1")
			require.NoError(t, err)
			entry := fixture.svc.workflowEntryIdentity(ctx, "t1", entryID)
			require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
				OperationID:       workflowSessionRouteID("t1", step.ID, entry, target, startPolicy),
				DestinationStepID: step.ID,
				EntryIdentity:     entry,
				TargetKind:        string(target.Kind),
				AgentProfileID:    "profile-a",
				SourceSessionID:   fixture.current.ID,
				DestinationID:     "deleted-destination",
				Phase:             phase,
			}))

			replacement, switched, err := fixture.svc.prepareExplicitWorkflowSession(ctx, "t1", fixture.current, step, source, entryID)
			require.NoError(t, err)
			require.True(t, switched)
			require.NotNil(t, replacement)
			require.NotEqual(t, fixture.current.ID, replacement.ID)
			task, err := fixture.repo.GetTask(ctx, "t1")
			require.NoError(t, err)
			route, ok := models.LoadWorkflowSessionRoute(task.Metadata)
			require.True(t, ok)
			require.Equal(t, replacement.ID, route.DestinationID, "the route records the replacement")

			// A retry of the same entry reuses the replacement instead of
			// allocating another session.
			retried, _, err := fixture.svc.prepareExplicitWorkflowSession(ctx, "t1", replacement, step, source, entryID)
			require.NoError(t, err)
			require.NotNil(t, retried)
			require.Equal(t, replacement.ID, retried.ID)
			sessions, err := fixture.repo.ListTaskSessions(ctx, "t1")
			require.NoError(t, err)
			require.Len(t, sessions, 2)
		})
	}
}

type failingWorkflowDestinationRepo struct {
	sessionExecutorStore
	err error
}

func (r failingWorkflowDestinationRepo) GetTaskSession(context.Context, string) (*models.TaskSession, error) {
	return nil, r.err
}

func TestLoadRecordedWorkflowSessionRouteKeepsDestinationLoadFailureFatal(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	target := &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial}
	step := &wfmodels.WorkflowStep{ID: "step-review", WorkflowID: "wf1", Position: 1, SessionTarget: target}
	operationID := workflowSessionRouteID("t1", step.ID, "entry:00000000000000000011", target, models.WorkflowProfileSessionStartPolicyReuse)
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
		OperationID:       operationID,
		DestinationStepID: step.ID,
		TargetKind:        string(target.Kind),
		AgentProfileID:    "profile-a",
		DestinationID:     fixture.current.ID,
		Phase:             workflowSessionRoutePrepared,
	}))
	fixture.svc.repo = failingWorkflowDestinationRepo{sessionExecutorStore: fixture.svc.repo, err: errors.New("session store unavailable")}

	_, _, err := fixture.svc.loadRecordedWorkflowSessionRoute(ctx, "t1", operationID, step, "profile-a")
	require.ErrorContains(t, err, "load recorded workflow session route destination")
}

func TestLoadRecordedWorkflowSessionRouteAllowsFreshFallbackFromTerminalDestination(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	fixture.current.State = models.TaskSessionStateCompleted
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, fixture.current))
	target := &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial}
	step := &wfmodels.WorkflowStep{ID: "step-review", WorkflowID: "wf1", Position: 1, SessionTarget: target}
	operationID := workflowSessionRouteID("t1", step.ID, "entry:00000000000000000008", target, models.WorkflowProfileSessionStartPolicyReuse)
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
		OperationID:       operationID,
		DestinationStepID: step.ID,
		TargetKind:        string(target.Kind),
		AgentProfileID:    "profile-a",
		DestinationID:     fixture.current.ID,
		Phase:             workflowSessionRouteCommitted,
	}))

	route, session, err := fixture.svc.loadRecordedWorkflowSessionRoute(ctx, "t1", operationID, step, "profile-a")
	require.NoError(t, err)
	require.NotNil(t, route)
	require.Nil(t, session)
}

func TestCreateTaskSessionWithWorkflowRoutePersistsPreparedDestinationAtomically(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	route := &models.WorkflowSessionRoute{
		OperationID:       "workflow-session:t1:step-review:entry:00000000000000000009:initial:",
		DestinationStepID: "step-review",
		TargetKind:        string(wfmodels.WorkflowSessionTargetInitial),
		AgentProfileID:    "profile-a",
		Phase:             workflowSessionRoutePrepared,
	}
	destination := &models.TaskSession{
		ID:             "workflow-route-destination",
		TaskID:         "t1",
		AgentProfileID: "profile-a",
		State:          models.TaskSessionStateCreated,
	}
	require.NoError(t, fixture.repo.CreateTaskSessionWithWorkflowSessionRoute(ctx, destination, route))

	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	recorded, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	require.True(t, ok)
	require.Equal(t, destination.ID, recorded.DestinationID)
	require.Equal(t, workflowSessionRoutePrepared, recorded.Phase)
}

func TestReusePreparedWorkflowRouteCommitsWhenDestinationIsAlreadyPrimary(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	target := &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial}
	step := &wfmodels.WorkflowStep{ID: "step-review", WorkflowID: "wf1", Position: 1, SessionTarget: target}
	entryIdentity := fixture.svc.workflowEntryIdentity(ctx, "t1")
	route := models.WorkflowSessionRoute{
		OperationID:       workflowSessionRouteID("t1", step.ID, entryIdentity, target, models.WorkflowProfileSessionStartPolicyReuse),
		DestinationStepID: step.ID,
		EntryIdentity:     entryIdentity,
		TargetKind:        string(target.Kind),
		AgentProfileID:    "profile-a",
		DestinationID:     fixture.current.ID,
		Phase:             workflowSessionRoutePrepared,
	}
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute, route))

	reused, switched, err := fixture.svc.reuseRecordedWorkflowSession(ctx, "t1", fixture.current, &route, fixture.current, models.WorkflowProfileSessionEndPolicyPark)
	require.NoError(t, err)
	require.False(t, switched)
	require.Equal(t, fixture.current.ID, reused.ID)

	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	committed, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	require.True(t, ok)
	require.Equal(t, workflowSessionRouteCommitted, committed.Phase)
}

func TestReuseCommittedWorkflowRouteClearsDestinationParkingOnly(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	target := &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial}
	entryIdentity := fixture.svc.workflowEntryIdentity(ctx, "t1")
	destination := &models.TaskSession{
		ID:             "workflow-committed-destination",
		TaskID:         "t1",
		AgentProfileID: "profile-a",
		State:          models.TaskSessionStateWaitingForInput,
	}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, destination))
	parking := models.WorkflowParking{
		Stamp:           "committed-destination-parking",
		ParkedAt:        time.Now().UTC(),
		SourceSessionID: fixture.current.ID,
	}
	require.NoError(t, fixture.repo.SetSessionMetadataKey(
		ctx, destination.ID, models.SessionMetaKeyWorkflowParking, parking,
	))
	stopIntent := models.WorkflowProfileSwitchStopIntent{
		ExecutionID: "committed-destination-execution",
		Stamp:       parking.Stamp,
	}
	require.NoError(t, fixture.repo.SetSessionMetadataKey(
		ctx, destination.ID, models.SessionMetaKeyWorkflowProfileSwitchStopIntent, stopIntent,
	))

	route := &models.WorkflowSessionRoute{
		OperationID:       workflowSessionRouteID("t1", "step-review", entryIdentity, target, models.WorkflowProfileSessionStartPolicyReuse),
		DestinationStepID: "step-review",
		EntryIdentity:     entryIdentity,
		TargetKind:        string(target.Kind),
		AgentProfileID:    "profile-a",
		DestinationID:     destination.ID,
		Phase:             workflowSessionRouteCommitted,
	}
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute, *route))
	reused, switched, err := fixture.svc.reuseRecordedWorkflowSession(
		ctx, "t1", fixture.current, route, destination, models.WorkflowProfileSessionEndPolicyPark,
	)
	require.NoError(t, err)
	require.True(t, switched)
	require.Equal(t, destination.ID, reused.ID)

	updated, err := fixture.repo.GetTaskSession(ctx, destination.ID)
	require.NoError(t, err)
	_, stillParked := models.LoadWorkflowParking(updated.Metadata)
	require.False(t, stillParked, "reusing a committed destination must clear its current parking marker")
	gotIntent, intentPresent := workflowProfileSwitchStopIntentFromMetadata(updated.Metadata)
	require.True(t, intentPresent, "reusing a parked destination must retain the stop-intent tombstone")
	require.Equal(t, stopIntent.ExecutionID, gotIntent.ExecutionID)
	require.Equal(t, stopIntent.Stamp, gotIntent.Stamp)
}

func TestWorkflowRouteRetryRecoversAfterLegacyCommitMetadataFailure(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	destination := &models.TaskSession{
		ID:             "workflow-route-retry-destination",
		TaskID:         "t1",
		AgentProfileID: "profile-a",
		State:          models.TaskSessionStateCreated,
	}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, destination))
	target := &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial}
	entryIdentity := fixture.svc.workflowEntryIdentity(ctx, "t1")
	route := models.WorkflowSessionRoute{
		OperationID:       workflowSessionRouteID("t1", "step-review", entryIdentity, target, models.WorkflowProfileSessionStartPolicyReuse),
		DestinationStepID: "step-review",
		EntryIdentity:     entryIdentity,
		TargetKind:        string(target.Kind),
		AgentProfileID:    "profile-a",
		DestinationID:     destination.ID,
		Phase:             workflowSessionRoutePrepared,
	}
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute, route))

	failedRepo := &failWorkflowRouteMetadataRepo{repoStore: fixture.repo, fail: true}
	fixture.svc.repo = failedRepo
	_, err := fixture.svc.promoteWorkflowSessionRoute(ctx, "t1", destination, &route)
	require.ErrorContains(t, err, "workflow route metadata write failed")

	promoted, err := fixture.repo.GetTaskSession(ctx, destination.ID)
	require.NoError(t, err)
	require.True(t, promoted.IsPrimary)
	require.Equal(t, models.TaskSessionStateRunning, fixtureSessionState(t, fixture.repo, fixture.current.ID))

	// A retry after reloading the primary must use the prepared destination,
	// commit the existing route, and never allocate another session.
	fixture.svc.repo = fixture.repo
	recordedTask, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	recordedRoute, ok := models.LoadWorkflowSessionRoute(recordedTask.Metadata)
	require.True(t, ok)
	reused, switched, err := fixture.svc.reuseRecordedWorkflowSession(
		ctx, "t1", fixture.current, &recordedRoute, promoted, models.WorkflowProfileSessionEndPolicyPark,
	)
	require.NoError(t, err)
	require.True(t, switched)
	require.Equal(t, destination.ID, reused.ID)

	sessions, err := fixture.repo.ListTaskSessions(ctx, "t1")
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	reloadedTask, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	committed, ok := models.LoadWorkflowSessionRoute(reloadedTask.Metadata)
	require.True(t, ok)
	require.Equal(t, workflowSessionRouteCommitted, committed.Phase)
}

func TestPromoteWorkflowSessionRouteUsesNonterminalGuardOnLegacyRepositories(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	destination := &models.TaskSession{
		ID:             "workflow-terminal-destination",
		TaskID:         "t1",
		AgentProfileID: "profile-a",
		State:          models.TaskSessionStateCompleted,
	}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, destination))
	route := models.WorkflowSessionRoute{
		OperationID:       "workflow-route-terminal-destination",
		DestinationStepID: "step-review",
		EntryIdentity:     "entry:00000000000000000031",
		TargetKind:        string(wfmodels.WorkflowSessionTargetInitial),
		AgentProfileID:    "profile-a",
		DestinationID:     destination.ID,
		Phase:             workflowSessionRoutePrepared,
	}
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute, route))

	fixture.svc.repo = &failWorkflowRouteMetadataRepo{repoStore: fixture.repo}
	promoted, err := fixture.svc.promoteWorkflowSessionRoute(ctx, "t1", destination, &route)
	require.NoError(t, err)
	require.False(t, promoted)

	updatedDestination, err := fixture.repo.GetTaskSession(ctx, destination.ID)
	require.NoError(t, err)
	require.False(t, updatedDestination.IsPrimary)
	updatedTask, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	updatedRoute, ok := models.LoadWorkflowSessionRoute(updatedTask.Metadata)
	require.True(t, ok)
	require.Equal(t, workflowSessionRoutePrepared, updatedRoute.Phase)
}

func TestPromoteWorkflowSessionRouteClearsSelectedDestinationParkingOnly(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	destination := &models.TaskSession{
		ID:             "workflow-selected-destination",
		TaskID:         "t1",
		AgentProfileID: "profile-a",
		State:          models.TaskSessionStateCreated,
	}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, destination))

	destinationParking := models.WorkflowParking{
		Stamp:           "destination-parking",
		ParkedAt:        time.Now().UTC(),
		SourceSessionID: destination.ID,
	}
	require.NoError(t, fixture.repo.SetSessionMetadataKey(
		ctx, destination.ID, models.SessionMetaKeyWorkflowParking, destinationParking,
	))
	require.NoError(t, fixture.repo.SetSessionMetadataKey(
		ctx, destination.ID, models.SessionMetaKeyWorkflowProfileSwitchStopIntent,
		models.WorkflowProfileSwitchStopIntent{ExecutionID: "destination-execution", Stamp: destinationParking.Stamp},
	))
	sourceParking := models.WorkflowParking{
		Stamp:           "source-parking",
		ParkedAt:        time.Now().UTC(),
		SourceSessionID: fixture.current.ID,
	}
	require.NoError(t, fixture.repo.SetSessionMetadataKey(
		ctx, fixture.current.ID, models.SessionMetaKeyWorkflowParking, sourceParking,
	))

	target := &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial}
	entryIdentity := fixture.svc.workflowEntryIdentity(ctx, "t1")
	route := models.WorkflowSessionRoute{
		OperationID:       workflowSessionRouteID("t1", "step-review", entryIdentity, target, models.WorkflowProfileSessionStartPolicyReuse),
		DestinationStepID: "step-review",
		EntryIdentity:     entryIdentity,
		TargetKind:        string(target.Kind),
		AgentProfileID:    "profile-a",
		DestinationID:     destination.ID,
		Phase:             workflowSessionRoutePrepared,
	}
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowSessionRoute, route))
	promoted, err := fixture.svc.promoteWorkflowSessionRoute(ctx, "t1", destination, &route)
	require.NoError(t, err)
	require.True(t, promoted)

	selected, err := fixture.repo.GetTaskSession(ctx, destination.ID)
	require.NoError(t, err)
	_, selectedStillParked := models.LoadWorkflowParking(selected.Metadata)
	require.False(t, selectedStillParked, "selected destination parking marker was not cleared")
	_, stopIntentStillPresent := workflowProfileSwitchStopIntentFromMetadata(selected.Metadata)
	require.True(t, stopIntentStillPresent, "selected destination stop tombstone was cleared with parking")

	source, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	parking, sourceStillParked := models.LoadWorkflowParking(source.Metadata)
	require.True(t, sourceStillParked)
	require.Equal(t, sourceParking.Stamp, parking.Stamp, "promotion cleared the source marker instead of destination")
}

func TestReuseResolvedWorkflowSessionCommitsRouteForCurrentSession(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	target := &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial}
	entryIdentity := fixture.svc.workflowEntryIdentity(ctx, "t1")
	route := &models.WorkflowSessionRoute{
		OperationID:       workflowSessionRouteID("t1", "step-review", entryIdentity, target, models.WorkflowProfileSessionStartPolicyReuse),
		DestinationStepID: "step-review",
		EntryIdentity:     entryIdentity,
		TargetKind:        string(target.Kind),
		AgentProfileID:    fixture.current.AgentProfileID,
	}

	reused, switched, err := fixture.svc.reuseResolvedWorkflowSession(
		ctx,
		"t1",
		fixture.current,
		fixture.current,
		route,
		models.WorkflowProfileSessionEndPolicyPark,
	)
	require.NoError(t, err)
	require.False(t, switched)
	require.Equal(t, fixture.current.ID, reused.ID)

	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	committed, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	require.True(t, ok)
	require.Equal(t, workflowSessionRouteCommitted, committed.Phase)
	require.Equal(t, fixture.current.ID, committed.DestinationID)
}

func fixtureSessionState(t *testing.T, repo interface {
	GetTaskSession(context.Context, string) (*models.TaskSession, error)
}, sessionID string) models.TaskSessionState {
	t.Helper()
	session, err := repo.GetTaskSession(context.Background(), sessionID)
	require.NoError(t, err)
	return session.State
}

func TestWorkflowEntryIdentity_FallsBackToTaskRowOnTransitionReadFailure(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "entry-read-fallback", "entry-read-fallback-session", models.TaskSessionStateCreated)
	task, err := repo.GetTask(ctx, "entry-read-fallback")
	require.NoError(t, err)

	healthy := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	expected := healthy.workflowEntryIdentity(ctx, task.ID)
	require.NotEqual(t, legacyWorkflowEntryIdentity, expected, "the task row must supply a usable identity")
	require.Equal(t, "created:"+task.CreatedAt.UTC().Format(time.RFC3339Nano), expected)

	failing := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	failing.repo = newRepoDouble(&workflowStartPromptTransitionReadFailureRepository{Repository: repo, err: errors.New("transition ledger unavailable")})
	require.Equal(t, expected, failing.workflowEntryIdentity(ctx, task.ID),
		"a transient transition read failure must keep the task row's usable identity instead of collapsing to the legacy sentinel")
}
