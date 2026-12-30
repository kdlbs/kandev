package orchestrator

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestSessionTargetContinuesStepWithoutFixedProfile(t *testing.T) {
	for _, test := range []struct {
		name        string
		bind        bool
		state       models.TaskSessionState
		wantSession string
		wantProfile string
	}{
		{name: "conversation the step used", bind: true, state: models.TaskSessionStateWaitingForInput, wantSession: "implement", wantProfile: "profile-b"},
		{name: "finished conversation keeps its agent", bind: true, state: models.TaskSessionStateCompleted, wantProfile: "profile-b"},
		{name: "step was skipped", state: models.TaskSessionStateWaitingForInput, wantSession: "first", wantProfile: "profile-a"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
			source := &wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", Position: 0}
			target := &wfmodels.WorkflowStep{
				ID: "step-review", WorkflowID: "wf1", Position: 1,
				SessionTarget: &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetStep, StepID: source.ID},
			}
			fixture.stepGetter.steps[source.ID] = source
			fixture.stepGetter.workflowAgentProfileID = ""
			session := &models.TaskSession{ID: "implement", TaskID: "t1", AgentProfileID: "profile-b", State: test.state}
			if test.bind {
				require.NoError(t, fixture.repo.CreateTaskSession(ctx, session))
				require.NoError(t, fixture.svc.recordWorkflowSourceBinding(ctx, "t1", source, session))
			}
			if test.wantSession == "first" {
				test.wantSession = fixture.current.ID
			}
			task, err := fixture.repo.GetTask(ctx, "t1")
			require.NoError(t, err)

			resolution, err := fixture.svc.resolveWorkflowSessionTarget(ctx, "t1", target)
			require.NoError(t, err)
			previewed, previewProfile, err := fixture.svc.resolvePreviewWorkflowSessionTarget(ctx, "t1", task, target)
			require.NoError(t, err)

			for _, got := range []*models.TaskSession{resolution.session, previewed} {
				if test.wantSession == "" {
					require.Nil(t, got)
					continue
				}
				require.NotNil(t, got)
				require.Equal(t, test.wantSession, got.ID)
			}
			require.Equal(t, test.wantProfile, resolution.profileID)
			require.Equal(t, test.wantProfile, previewProfile)
		})
	}
}
