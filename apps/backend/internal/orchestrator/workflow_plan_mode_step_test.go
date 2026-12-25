package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// A step entry that turns plan mode on records the step, so the chat can show
// plan mode a one-off move enabled on a step without enable_plan_mode.
// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2
func TestDispatchOnEnterActions_RecordsPlanModeStep(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-plan", "session-plan", "step-build")
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	session, err := repo.GetTaskSession(ctx, "session-plan")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	step := &wfmodels.WorkflowStep{
		ID:     "step-build",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterEnablePlanMode}}},
	}

	svc.dispatchOnEnterActions(ctx, "task-plan", session, step, false, true)
	assertPlanModeStep(t, repo, true, "step-build")

	svc.clearSessionPlanMode(ctx, session)
	assertPlanModeStep(t, repo, false, "")
}

func assertPlanModeStep(t *testing.T, repo *sqliterepo.Repository, wantEnabled bool, wantStep string) {
	t.Helper()
	session, err := repo.GetTaskSession(t.Context(), "session-plan")
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	enabled, _ := session.Metadata["plan_mode"].(bool)
	step, _ := session.Metadata[models.SessionMetaKeyPlanModeStepID].(string)
	if enabled != wantEnabled || step != wantStep {
		t.Fatalf("plan mode = %v on step %q, want %v on step %q", enabled, step, wantEnabled, wantStep)
	}
}

// A first start that a move put in plan mode records the step it entered.
// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2
func TestHandleTaskMovedNoSession_PlanModeOverrideRecordsStep(t *testing.T) {
	svc, launched := sessionlessMoveFixture(t, "t-plan-start", &workflowmove.EntryOptions{
		AutoStart: boolPtrForTest(true), PlanMode: boolPtrForTest(true),
	})

	svc.handleTaskMovedNoSession(context.Background(), watcher.TaskMovedEventData{TaskID: "t-plan-start", ToStepID: "step2"})

	sessionID := awaitSessionlessLaunch(t, launched).ID
	deadline := time.Now().Add(2 * time.Second)
	for {
		session, err := svc.repo.GetTaskSession(context.Background(), sessionID)
		if err != nil {
			t.Fatalf("reload session: %v", err)
		}
		if step, _ := session.Metadata[models.SessionMetaKeyPlanModeStepID].(string); step == "step2" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("plan mode step = %v, want step2", session.Metadata[models.SessionMetaKeyPlanModeStepID])
		}
		time.Sleep(10 * time.Millisecond)
	}
}
