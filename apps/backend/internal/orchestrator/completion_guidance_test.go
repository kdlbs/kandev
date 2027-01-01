package orchestrator

import (
	"testing"

	wf "github.com/kandev/kandev/internal/workflow/models"
)

func TestCompletionGuidanceManual(t *testing.T) {
	g := newMockStepGetter()
	g.steps["analysis"] = &wf.WorkflowStep{ID: "analysis", Name: "Analysis", WorkflowID: "feature", AutoAdvanceRequiresSignal: true}
	s := &Service{workflowStepGetter: g}
	if s.WorkflowStepRequiresCompletionSignal(t.Context(), "analysis") {
		t.Fatal("manual Analysis asks for a signal")
	}
}

func TestCompletionGuidanceBoundaries(t *testing.T) {
	g := newMockStepGetter()
	step := &wf.WorkflowStep{ID: "a", WorkflowID: "feature", AutoAdvanceRequiresSignal: true}
	g.steps["a"] = step
	s := &Service{workflowStepGetter: g}
	for _, a := range []wf.OnTurnCompleteAction{
		{Type: wf.OnTurnCompleteMoveToNext},
		{Type: wf.OnTurnCompleteMoveToPrevious},
		{Type: wf.OnTurnCompleteMoveToStep, Config: map[string]any{"step_id": "a"}},
		{Type: wf.OnTurnCompleteMoveToStep, Config: map[string]any{"step_id": "b", "requires_approval": true}},
	} {
		step.Events.OnTurnComplete = []wf.OnTurnCompleteAction{a}
		if s.WorkflowStepRequiresCompletionSignal(t.Context(), "a") {
			t.Fatalf("unreachable move %+v", a)
		}
	}
}

func TestCompletionGuidanceGuardedNeighbors(t *testing.T) {
	for _, move := range []wf.OnTurnCompleteActionType{wf.OnTurnCompleteMoveToNext, wf.OnTurnCompleteMoveToPrevious} {
		g := newMockStepGetter()
		step := &wf.WorkflowStep{ID: "a", WorkflowID: "feature", AutoAdvanceRequiresSignal: true}
		g.steps["a"] = step
		g.steps["b"] = &wf.WorkflowStep{ID: "b", WorkflowID: "feature", Position: 0}
		step.Events.OnTurnComplete = []wf.OnTurnCompleteAction{{Type: move, Config: map[string]any{"wait_for_quorum": map[string]any{"role": "review", "threshold": "all"}}}, {Type: wf.OnTurnCompleteMoveToStep, Config: map[string]any{"step_id": "b"}}}
		s := &Service{workflowStepGetter: g}
		if !s.WorkflowStepRequiresCompletionSignal(t.Context(), "a") {
			t.Fatal(move)
		}
	}
}

func TestCompletionGuidancePreservesActionGate(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	g := newMockStepGetter()
	step := &wf.WorkflowStep{ID: "step1", WorkflowID: "wf1", AutoAdvanceRequiresSignal: true}
	g.steps["step1"] = step
	svc := createEngineService(t, repo, g, &mockAgentManager{})
	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	task, err := repo.GetTask(ctx, "t1")
	if err != nil {
		t.Fatal(err)
	}
	step.Events.OnTurnComplete = []wf.OnTurnCompleteAction{{Type: wf.OnTurnCompleteDisablePlanMode}}
	if svc.allowEngineSignalCompletion(ctx, "t1", task, session, step, turnCompletionCauseAgentTurn) {
		t.Fatal("plan mode cleanup ran before signal")
	}
}
