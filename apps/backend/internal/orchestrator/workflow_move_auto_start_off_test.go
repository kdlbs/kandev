package orchestrator

import (
	"context"
	"testing"
	"time"

	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// launchAfterSwitch enters a profile-switched session with the given move
// options and returns the prompts the agent received.
func launchAfterSwitch(t *testing.T, opts *workflowmove.EntryOptions) []string {
	t.Helper()
	fixture := newInitialPromptDedupFixture(t, true, false)
	durable := &wfmodels.WorkflowStep{
		ID: fixture.step.ID, WorkflowID: "wf1", Name: "Review", Prompt: "Review the change.",
	}
	step := workflowmove.OverlayStep(durable, opts)
	done := make(chan struct{})
	fixture.svc.launchAfterOnEnterDispatchWithCompletion(
		context.Background(), fixture.taskID, fixture.session, step, fixture.taskDescription,
		false, step.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent), true,
		func(bool) { close(done) },
	)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the step entry to complete")
	}
	return fixture.agent.capturedPrompts
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3
func TestLaunchAfterOnEnterDispatch_ProfileSwitchLaunchesStepPrompt(t *testing.T) {
	if prompts := launchAfterSwitch(t, &workflowmove.EntryOptions{AgentProfileID: "profile-b"}); len(prompts) != 1 {
		t.Fatalf("prompts = %#v, want the step prompt after a profile switch", prompts)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3
func TestLaunchAfterOnEnterDispatch_AutoStartOffSuppressesSwitchLaunch(t *testing.T) {
	off := false
	prompts := launchAfterSwitch(t, &workflowmove.EntryOptions{AgentProfileID: "profile-b", AutoStart: &off})
	if len(prompts) != 0 {
		t.Fatalf("prompts = %#v, want no step prompt when Start agent is off", prompts)
	}
}
