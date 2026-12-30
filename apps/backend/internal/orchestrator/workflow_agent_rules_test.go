package orchestrator

import (
	"context"
	"testing"
	"time"

	settings "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestAgentRuleRouting(t *testing.T) {
	s := &Service{}
	initial := map[string]any{"agent_name": "codex", "workflow_step_id": "start"}
	task := &models.Task{WorkflowID: "w", Metadata: map[string]any{models.MetaKeyWorkflowInitialAgent: initial}}
	step := &wfmodels.WorkflowStep{ID: "review", WorkflowID: "w", AgentProfileID: "default", Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: "select_agent_profile", Config: map[string]any{"rules": []any{
		map[string]any{"initial_agent_name": "codex", "agent_profile_id": "claude-review"},
		map[string]any{"initial_agent_name": "claude", "agent_profile_id": "codex-review"},
	}}}}}}
	for _, tc := range []struct{ step, family, want string }{{"review", "codex", "claude-review"}, {"review", "claude", "codex-review"}, {"review", "other", "default"}, {"start", "codex", "default"}, {"review", "", "default"}} {
		step.ID = tc.step
		initial["agent_name"] = tc.family
		got, err := s.resolveWorkflowStepProfileForTask(t.Context(), task, step)
		if err != nil || got != tc.want {
			t.Errorf("%v got %q %v", tc, got, err)
		}
	}
	initial["agent_name"] = "codex"
	delete(initial, "workflow_step_id")
	got, err := s.resolveWorkflowStepProfileForTask(t.Context(), task, step)
	require.NoError(t, err)
	require.Equal(t, "default", got)
}

func TestAgentRuleReadersAndReplacement(t *testing.T) {
	f := newProfileSwitchFixture(t, "reuse", "park")
	ctx := t.Context()
	task, err := f.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	step := &wfmodels.WorkflowStep{ID: "review", WorkflowID: "wf1", AgentProfileID: "default", Events: agentRuleEvents("codex", "winner")}
	f.stepGetter.steps[step.ID] = step
	task.WorkflowStepID = step.ID
	task.WorkflowAgentOverrides, err = models.NewWorkflowAgentOverrides("wf1", []models.WorkflowAgentOverrideBinding{{StepID: "review", SourceProfileID: "default", ReplacementProfileID: "replacement"}})
	require.NoError(t, err)
	task.Metadata[models.MetaKeyWorkflowInitialAgent] = map[string]any{"agent_name": "codex", "workflow_step_id": "step-a"}
	id, _, err := f.svc.resolveTaskAgentProfile(ctx, task)
	require.NoError(t, err)
	require.Equal(t, "winner", id)
	require.Equal(t, id, f.svc.effectiveWorkflowProfileForTask(ctx, task))
	preview, err := f.svc.previewStepAgentProfile(ctx, step, task, false)
	require.NoError(t, err)
	require.Equal(t, id, preview)
	step.Events = agentRuleEvents("other", "winner")
	resolved, err := f.svc.resolveStepAgentProfileForTask(ctx, task, step)
	require.NoError(t, err)
	require.Equal(t, "replacement", resolved)
}

type ruleProfiles map[string]*settings.AgentProfile

func (p ruleProfiles) GetAgentProfile(_ context.Context, id string) (*settings.AgentProfile, error) {
	return p[id], nil
}

func agentRuleEvents(family, profile string) wfmodels.StepEvents {
	return wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterSelectAgentProfile, Config: map[string]any{"rules": []wfmodels.AgentRule{{InitialAgentName: family, AgentProfileID: profile}}}}}}
}

func TestAgentRuleEligibilityAndCompletion(t *testing.T) {
	f := completingStepFixture(t, models.WorkflowProfileSessionStartPolicyReuse)
	_, step := registerCompletingStepLifecycle(t, f)
	step.Events = agentRuleEvents("codex", "profile-c")
	ctx := t.Context()
	task, err := f.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	for _, family := range []string{"", "other", "codex"} {
		task.Metadata[models.MetaKeyWorkflowInitialAgent] = map[string]any{"agent_name": family, "workflow_step_id": "step-a"}
		got, err := f.svc.resolveWorkflowStepProfileForTask(ctx, task, step)
		require.NoError(t, err)
		preview, err := f.svc.previewStepAgentProfile(ctx, step, task, false)
		require.NoError(t, err)
		require.Equal(t, got, preview)
		if family == "codex" {
			require.Equal(t, "profile-c", got)
		} else {
			require.Empty(t, got)
		}
	}
	now := time.Now()
	for _, tc := range []struct {
		profile           *settings.AgentProfile
		reuse, newSession bool
	}{
		{nil, false, false}, {&settings.AgentProfile{DeletedAt: &now}, false, false}, {&settings.AgentProfile{WorkspaceID: "foreign", Enabled: true}, false, false}, {&settings.AgentProfile{}, true, false}, {&settings.AgentProfile{Enabled: true}, true, true},
	} {
		f.svc.SetWorkflowRuleProfiles(ruleProfiles{"profile-c": tc.profile})
		require.Equal(t, tc.reuse, f.svc.checkRuleProfile(ctx, task, step, true) == nil)
		require.Equal(t, tc.newSession, f.svc.checkRuleProfile(ctx, task, step, false) == nil)
	}
	f.svc.agentFamilyResolver = previewAgentFamilyResolver{"codex": {"one", "two"}}
	_, err = f.svc.ruleProfile(task, step)
	require.Error(t, err)
}

func TestAgentRulePreviewMatchesMove(t *testing.T) {
	for _, start := range []models.WorkflowProfileSessionStartPolicy{"reuse", "new"} {
		for _, end := range []models.WorkflowProfileSessionEndPolicy{"park", "complete"} {
			t.Run(string(start)+"/"+string(end), func(t *testing.T) {
				ctx := t.Context()
				f := newProfileSwitchFixture(t, start, end)
				f.svc.SetWorkflowRuleProfiles(ruleProfiles{"profile-b": {Enabled: true}})
				source, target := registerCompletingStepLifecycle(t, f)
				source.ProfileSessionEndPolicy = end
				target.CompleteTaskOnEnter = false
				target.ProfileSessionStartPolicy = start
				target.AgentProfileID = "fallback"
				target.Events = agentRuleEvents("codex", "profile-b")
				require.NoError(t, f.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowInitialAgent, models.WorkflowInitialAgent{AgentName: "codex", WorkflowStepID: source.ID}))
				for i, id := range []string{"old", "recent"} {
					now := time.Now().UTC().Add(time.Duration(i-2) * time.Minute)
					require.NoError(t, f.repo.CreateTaskSession(ctx, &models.TaskSession{ID: id, TaskID: "t1", AgentProfileID: "profile-b", ExecutorID: "exec-local", ExecutorProfileID: "ep1", State: models.TaskSessionStateWaitingForInput, StartedAt: now, UpdatedAt: now}))
				}
				task, err := f.repo.GetTask(ctx, "t1")
				require.NoError(t, err)
				profile, err := f.svc.previewStepAgentProfile(ctx, target, task, false)
				require.NoError(t, err)
				require.Equal(t, "profile-b", profile)
				sessions, err := f.repo.ListTaskSessions(ctx, "t1")
				require.NoError(t, err)
				predicted, _ := previewProfileRecipient(workflowMovePreviewInput{TargetProfileID: profile, SourceSession: f.current, Sessions: sessions, StartPolicy: start})
				require.NoError(t, f.svc.PreflightWorkflowStepMove(ctx, "t1", f.current, target))
				commitProfileSwitchEntry(t, f, target.ID)
				selected, _, err := f.svc.prepareWorkflowStepSession(ctx, "t1", f.current, target, source)
				require.NoError(t, err)
				require.Equal(t, profile, selected.AgentProfileID)
				if predicted != nil {
					require.Equal(t, predicted.ID, selected.ID)
				} else {
					require.NotContains(t, []string{"old", "recent"}, selected.ID)
				}
				original, err := f.repo.GetTaskSession(ctx, f.current.ID)
				require.NoError(t, err)
				require.Equal(t, end == models.WorkflowProfileSessionEndPolicyComplete, original.State == models.TaskSessionStateCompleted)
			})
		}
	}
}

func TestAgentRuleExistingSessionDisabledProfile(t *testing.T) {
	ctx := t.Context()
	f := newProfileSwitchFixture(t, "reuse", "park")
	f.svc.SetWorkflowRuleProfiles(ruleProfiles{"profile-b": {Enabled: false}})
	source, target := registerCompletingStepLifecycle(t, f)
	target.CompleteTaskOnEnter = false
	target.Events = agentRuleEvents("codex", "profile-b")
	require.NoError(t, f.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowInitialAgent,
		models.WorkflowInitialAgent{AgentName: "codex", WorkflowStepID: source.ID}))
	for _, existing := range []string{"", "profile-a"} {
		_, err := f.svc.resolveEffectiveAgentProfile(ctx, "t1", target.ID, "profile-b", existing)
		require.ErrorContains(t, err, "unavailable")
	}
	got, err := f.svc.resolveEffectiveAgentProfile(ctx, "t1", target.ID, "profile-b", "profile-b")
	require.NoError(t, err)
	require.Equal(t, "profile-b", got)
}

func TestAgentRuleEntryAdmission(t *testing.T) {
	for _, recipient := range []string{"current", "parked", "new"} {
		t.Run(recipient, func(t *testing.T) {
			ctx := t.Context()
			f := newProfileSwitchFixture(t, "reuse", "complete")
			source, target := registerCompletingStepLifecycle(t, f)
			target.CompleteTaskOnEnter = false
			target.ProfileSessionStartPolicy = "reuse"
			id := "profile-b"
			if recipient == "current" {
				id = f.current.AgentProfileID
			}
			target.Events = agentRuleEvents("codex", id)
			require.NoError(t, f.repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyWorkflowInitialAgent,
				models.WorkflowInitialAgent{AgentName: "codex", WorkflowStepID: source.ID}))
			now := time.Now().UTC()
			if recipient == "parked" {
				require.NoError(t, f.repo.CreateTaskSession(ctx, &models.TaskSession{
					ID: "parked", TaskID: "t1", AgentProfileID: id, ExecutorID: "exec-local", ExecutorProfileID: "ep1",
					State: models.TaskSessionStateWaitingForInput, StartedAt: now, UpdatedAt: now,
				}))
			}
			before, err := f.repo.ListTaskSessions(ctx, "t1")
			require.NoError(t, err)
			for _, profile := range []*settings.AgentProfile{{DeletedAt: &now}, {WorkspaceID: "foreign", Enabled: true}, nil} {
				f.svc.SetWorkflowRuleProfiles(ruleProfiles{id: profile})
				require.ErrorContains(t, f.svc.PreflightWorkflowStepMove(ctx, "t1", f.current, target), "unavailable")
				_, _, err = f.svc.prepareWorkflowStepSession(ctx, "t1", f.current, target, source)
				require.ErrorContains(t, err, "unavailable")
			}
			after, err := f.repo.ListTaskSessions(ctx, "t1")
			require.NoError(t, err)
			require.ElementsMatch(t, before, after)
			task, err := f.repo.GetTask(ctx, "t1")
			require.NoError(t, err)
			require.Equal(t, source.ID, task.WorkflowStepID)
			f.svc.SetWorkflowRuleProfiles(ruleProfiles{id: {Enabled: false}})
			err = f.svc.PreflightWorkflowStepMove(ctx, "t1", f.current, target)
			if recipient == "new" {
				require.ErrorContains(t, err, "unavailable")
				return
			}
			require.NoError(t, err)
			commitProfileSwitchEntry(t, f, target.ID)
			selected, _, err := f.svc.prepareWorkflowStepSession(ctx, "t1", f.current, target, source)
			require.NoError(t, err)
			require.Equal(t, id, selected.AgentProfileID)
		})
	}
}
