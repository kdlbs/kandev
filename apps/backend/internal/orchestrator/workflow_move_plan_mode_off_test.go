package orchestrator

import (
	"context"
	"testing"

	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2
func TestProcessOnEnter_PlanModeOffClearsInheritedPlanMode(t *testing.T) {
	cases := map[string]*wfmodels.WorkflowStep{
		"step without actions": {ID: "step-plain", WorkflowID: "wf1", Name: "Plain"},
		"step with actions": {ID: "step-mode", WorkflowID: "wf1", Name: "Mode", Events: wfmodels.StepEvents{
			OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterSetSessionMode, Config: map[string]interface{}{"mode": "default"}}},
		}},
	}
	for name, durable := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo, svc, _, _, session := seedConfigureSessionTest(t, "task-plan-off", "session-plan-off", "codex")
			svc.setSessionPlanMode(ctx, session, true)
			step := workflowmove.OverlayStep(durable, &workflowmove.EntryOptions{PlanMode: boolPtrForTest(false)})

			svc.processOnEnter(ctx, "task-plan-off", session, step, "", 0, nil)

			updated, err := repo.GetTaskSession(ctx, session.ID)
			if err != nil {
				t.Fatalf("reload session: %v", err)
			}
			if enabled, _ := updated.Metadata["plan_mode"].(bool); enabled {
				t.Fatalf("plan_mode = %v, want plan mode turned off by the move", updated.Metadata["plan_mode"])
			}
		})
	}
}
