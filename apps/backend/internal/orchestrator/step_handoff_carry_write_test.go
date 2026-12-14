package orchestrator

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/workflow/engine"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
)

func carryToken(t *testing.T, repo interface {
	GetTask(ctx context.Context, id string) (*models.Task, error)
}, taskID string) (models.StepHandoffCarryToken, bool) {
	t.Helper()
	task, err := repo.GetTask(context.Background(), taskID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	raw, present := task.Metadata[models.MetaKeyStepHandoffCarry]
	if !present {
		return models.StepHandoffCarryToken{}, false
	}
	bytes, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal carry token: %v", err)
	}
	var token models.StepHandoffCarryToken
	if err := json.Unmarshal(bytes, &token); err != nil {
		t.Fatalf("unmarshal carry token: %v", err)
	}
	return token, true
}

// TestExecuteStepTransition_WritesHandoffCarryToken covers AC-001.2 on the
// legacy funnel: a consumed signal carrying a non-blank handoff is written as
// a carry token addressed to the destination step.
func TestExecuteStepTransition_WritesHandoffCarryToken(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	sg := twoStepGetter()
	svc := createTestService(repo, sg, newMockTaskRepo())
	svc.stepHistoryRecorder = &fakeStepHistoryRecorder{}

	signal := models.PendingStepCompletionSignal{
		StepID:  "step1",
		Source:  models.StepCompletionSourceAgent,
		Summary: "did the work",
		Handoff: "watch out for X",
	}
	signal.WorkflowStepTransitionID = signalEntryForSession(t, repo, "s1")
	if err := repo.SetSessionMetadataKey(ctx, "s1", models.SessionMetaKeyPendingStepCompletion, signal); err != nil {
		t.Fatalf("seed pending signal: %v", err)
	}

	svc.executeStepTransition(ctx, "t1", "s1", sg.steps["step1"], "step2", true)

	token, present := carryToken(t, repo, "t1")
	if !present {
		t.Fatal("expected a carry token to be written")
	}
	if token.Handoff != "watch out for X" || token.StepID != "step2" || token.Stamp == "" {
		t.Fatalf("token = %+v, want handoff for step2 with a stamp", token)
	}
}

// TestExecuteStepTransition_BlankHandoffRemovesToken covers AC-001.2's other
// half: a consumed signal with no handoff text removes any existing token
// rather than writing a blank one.
func TestExecuteStepTransition_BlankHandoffRemovesToken(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	if err := repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyStepHandoffCarry, models.StepHandoffCarryToken{
		Handoff: "stale", StepID: "step2", Stamp: "stale-stamp",
	}); err != nil {
		t.Fatalf("seed stale token: %v", err)
	}
	sg := twoStepGetter()
	svc := createTestService(repo, sg, newMockTaskRepo())
	svc.stepHistoryRecorder = &fakeStepHistoryRecorder{}

	signal := models.PendingStepCompletionSignal{StepID: "step1", Source: models.StepCompletionSourceAgent, Summary: "done"}
	signal.WorkflowStepTransitionID = signalEntryForSession(t, repo, "s1")
	if err := repo.SetSessionMetadataKey(ctx, "s1", models.SessionMetaKeyPendingStepCompletion, signal); err != nil {
		t.Fatalf("seed pending signal: %v", err)
	}

	svc.executeStepTransition(ctx, "t1", "s1", sg.steps["step1"], "step2", true)

	if _, present := carryToken(t, repo, "t1"); present {
		t.Fatal("expected the stale token to be removed when the consumed signal has no handoff")
	}
}

// TestExecuteStepTransition_OnTurnStartDoesNotTouchToken covers AC-001.2a: a
// non-consuming (on_turn_start) transition must not write or remove the
// token, since only the consuming transition may act on it.
func TestExecuteStepTransition_OnTurnStartDoesNotTouchToken(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	if err := repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyStepHandoffCarry, models.StepHandoffCarryToken{
		Handoff: "keep me", StepID: "step3", Stamp: "kept-stamp",
	}); err != nil {
		t.Fatalf("seed existing token: %v", err)
	}
	sg := twoStepGetter()
	svc := createTestService(repo, sg, newMockTaskRepo())
	svc.stepHistoryRecorder = &fakeStepHistoryRecorder{}

	signal := models.PendingStepCompletionSignal{StepID: "step1", Source: models.StepCompletionSourceAgent, Summary: "premature"}
	signal.WorkflowStepTransitionID = signalEntryForSession(t, repo, "s1")
	if err := repo.SetSessionMetadataKey(ctx, "s1", models.SessionMetaKeyPendingStepCompletion, signal); err != nil {
		t.Fatalf("seed pending signal: %v", err)
	}

	svc.executeStepTransition(ctx, "t1", "s1", sg.steps["step1"], "step2", false)

	token, present := carryToken(t, repo, "t1")
	if !present || token.StepID != "step3" || token.Handoff != "keep me" {
		t.Fatalf("on_turn_start transition must leave the existing token untouched, got present=%v token=%+v", present, token)
	}
}

// TestExecuteStepTransition_QueuedTransitionStillWritesHandoffCarryToken
// covers AC-001.11's legacy-funnel half: a transition that lands the task in
// a WIP-full queued state still commits — the task's step already changed,
// only dispatch is deferred until a queue promotion admits it. The carry
// token (and the audit metadata) must be captured at commit time, because
// StartSessionForWorkflowStep claims the token at promotion and has no other
// way to learn one was ever written.
func TestExecuteStepTransition_QueuedTransitionStillWritesHandoffCarryToken(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	if err := repo.CreateTask(ctx, &models.Task{
		ID:             "occupant",
		WorkspaceID:    "ws1",
		WorkflowID:     "wf1",
		WorkflowStepID: "step2",
		Title:          "Occupant",
		State:          "TODO",
		Priority:       "medium",
	}); err != nil {
		t.Fatalf("create occupant: %v", err)
	}

	steps := newMockStepGetter()
	fromStep := &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1", Name: "Source"}
	steps.steps["step2"] = &wfmodels.WorkflowStep{
		ID: "step2", WorkflowID: "wf1", Name: "Limited", WIPLimit: 1,
	}
	svc := createTestService(repo, steps, newMockTaskRepo())
	recorder := &fakeStepHistoryRecorder{}
	svc.stepHistoryRecorder = recorder

	signal := models.PendingStepCompletionSignal{
		StepID:  "step1",
		Source:  models.StepCompletionSourceAgent,
		Summary: "did the work",
		Handoff: "watch out for X",
	}
	signal.WorkflowStepTransitionID = signalEntryForSession(t, repo, "s1")
	if err := repo.SetSessionMetadataKey(ctx, "s1", models.SessionMetaKeyPendingStepCompletion, signal); err != nil {
		t.Fatalf("seed pending signal: %v", err)
	}

	svc.executeStepTransition(ctx, "t1", "s1", fromStep, "step2", true)

	task, err := repo.GetTask(ctx, "t1")
	if err != nil {
		t.Fatalf("load task: %v", err)
	}
	if task.WorkflowStepID != "step2" || task.WIPAdmitted || task.QueuedForStepID != "step2" {
		t.Fatalf("queued task placement: step=%q admitted=%t queue=%q", task.WorkflowStepID, task.WIPAdmitted, task.QueuedForStepID)
	}

	token, present := carryToken(t, repo, "t1")
	if !present {
		t.Fatal("a queued transition must still write the carry token so a later queue promotion can claim it")
	}
	if token.Handoff != "watch out for X" || token.StepID != "step2" {
		t.Fatalf("token = %+v, want handoff for step2", token)
	}

	calls := recorder.Calls()
	if len(calls) != 1 {
		t.Fatalf("expected 1 recorded transition even though dispatch is deferred, got %d", len(calls))
	}
	if calls[0].metadata["signal_handoff"] != "watch out for X" {
		t.Errorf("metadata[signal_handoff] = %v, want 'watch out for X'", calls[0].metadata["signal_handoff"])
	}

	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	if _, has := models.LoadPendingStepSignal(session.Metadata); has {
		t.Fatal("the consumed signal bag must be cleared even when the transition's dispatch is deferred by the queue")
	}
}

// TestApplyEngineTransition_WritesHandoffCarryToken covers AC-001.2 on the
// engine funnel, proving both consuming-transition sites carry the token.
func TestApplyEngineTransition_WritesHandoffCarryToken(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	sg := twoStepGetter()
	svc := createTestService(repo, sg, newMockTaskRepo())
	svc.SetWorkflowStepGetter(sg)
	svc.stepHistoryRecorder = &fakeStepHistoryRecorder{}
	onEnterDone := make(chan struct{})
	svc.onProcessOnEnterComplete = func() { close(onEnterDone) }

	signal := models.PendingStepCompletionSignal{
		StepID:  "step1",
		Source:  models.StepCompletionSourceAgent,
		Summary: "engine path done",
		Handoff: "engine handoff text",
	}
	signal.WorkflowStepTransitionID = signalEntryForSession(t, repo, "s1")
	if err := repo.SetSessionMetadataKey(ctx, "s1", models.SessionMetaKeyPendingStepCompletion, signal); err != nil {
		t.Fatalf("seed pending signal: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}

	result := engine.HandleResult{Transitioned: true, FromStepID: "step1", ToStepID: "step2"}
	transitioned := svc.applyEngineTransition(ctx, "t1", session, result, engine.TriggerOnTurnComplete, "desc", true)
	if !transitioned {
		t.Fatalf("expected transition to apply")
	}
	<-onEnterDone

	token, present := carryToken(t, repo, "t1")
	if !present {
		t.Fatal("expected a carry token to be written by the engine funnel")
	}
	if token.StepID != "step2" {
		// The dispatch side may have already claimed it as part of on_enter
		// processing once wired; either the token is still addressed to
		// step2 or it has already been claimed (removed). Both are
		// acceptable outcomes here — what must NOT happen is a token
		// addressed to any other step.
		t.Fatalf("token = %+v, want step2", token)
	}
}

// TestApplyEngineTransition_QueuedTransitionWritesHandoffCarryTokenAtAdmission
// covers the engine funnel's queue boundary: the carry token must be part of
// the same admission write as the queued destination, so promotion cannot
// start before the token exists.
func TestApplyEngineTransition_QueuedTransitionWritesHandoffCarryTokenAtAdmission(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	if err := repo.CreateTask(ctx, &models.Task{
		ID:             "occupant-engine",
		WorkspaceID:    "ws1",
		WorkflowID:     "wf1",
		WorkflowStepID: "step2",
		Title:          "Occupant",
		State:          "TODO",
		Priority:       "medium",
	}); err != nil {
		t.Fatalf("create occupant: %v", err)
	}

	steps := newMockStepGetter()
	steps.steps["step1"] = &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1", Name: "Source", Position: 0}
	steps.steps["step2"] = &wfmodels.WorkflowStep{ID: "step2", WorkflowID: "wf1", Name: "Limited", Position: 1, WIPLimit: 1}
	svc := createTestService(repo, steps, newMockTaskRepo())
	svc.SetWorkflowStepGetter(steps)
	svc.stepHistoryRecorder = &fakeStepHistoryRecorder{}

	signal := models.PendingStepCompletionSignal{
		StepID:  "step1",
		Source:  models.StepCompletionSourceAgent,
		Summary: "engine queued work",
		Handoff: "carry before promotion",
	}
	signal.WorkflowStepTransitionID = signalEntryForSession(t, repo, "s1")
	if err := repo.SetSessionMetadataKey(ctx, "s1", models.SessionMetaKeyPendingStepCompletion, signal); err != nil {
		t.Fatalf("seed pending signal: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}

	result := engine.HandleResult{Transitioned: true, FromStepID: "step1", ToStepID: "step2"}
	if !svc.applyEngineTransition(ctx, "t1", session, result, engine.TriggerOnTurnComplete, "desc", true) {
		t.Fatal("expected queued transition to apply")
	}

	task, err := repo.GetTask(ctx, "t1")
	if err != nil {
		t.Fatalf("load queued task: %v", err)
	}
	if task.WIPAdmitted || task.QueuedForStepID != "step2" {
		t.Fatalf("expected task queued for step2, got admitted=%t queue=%q", task.WIPAdmitted, task.QueuedForStepID)
	}
	token, present := carryToken(t, repo, "t1")
	if !present || token.Handoff != signal.Handoff || token.StepID != "step2" {
		t.Fatalf("queued engine token = present=%v token=%+v, want step2 handoff", present, token)
	}
}

// TestApplyEngineTransition_OnTurnStartDoesNotTouchToken covers AC-001.2a on
// the engine funnel: a non-consuming trigger must not touch the token.
func TestApplyEngineTransition_OnTurnStartDoesNotTouchToken(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	if err := repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyStepHandoffCarry, models.StepHandoffCarryToken{
		Handoff: "keep me", StepID: "step3", Stamp: "kept-stamp",
	}); err != nil {
		t.Fatalf("seed existing token: %v", err)
	}
	sg := twoStepGetter()
	svc := createTestService(repo, sg, newMockTaskRepo())
	svc.SetWorkflowStepGetter(sg)
	svc.stepHistoryRecorder = &fakeStepHistoryRecorder{}

	signal := models.PendingStepCompletionSignal{StepID: "step1", Source: models.StepCompletionSourceAgent, Summary: "premature"}
	signal.WorkflowStepTransitionID = signalEntryForSession(t, repo, "s1")
	if err := repo.SetSessionMetadataKey(ctx, "s1", models.SessionMetaKeyPendingStepCompletion, signal); err != nil {
		t.Fatalf("seed pending signal: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}

	result := engine.HandleResult{Transitioned: true, FromStepID: "step1", ToStepID: "step2"}
	transitioned := svc.applyEngineTransition(ctx, "t1", session, result, engine.TriggerOnTurnStart, "desc", false)
	if !transitioned {
		t.Fatalf("expected transition to apply")
	}

	token, present := carryToken(t, repo, "t1")
	if !present || token.StepID != "step3" || token.Handoff != "keep me" {
		t.Fatalf("on_turn_start transition must leave the existing token untouched, got present=%v token=%+v", present, token)
	}
}

// TestApplyEngineTransition_GuardedDecisionDoesNotTouchToken is the F15
// guarded-decision carve-out: a quorum/approval decision carries
// TriggerOnTurnComplete too, with no turn having ended, so a trigger-only
// gate would wipe an unclaimed token the instant a reviewer approves. Only
// the compound `sessionLifecycle && trigger == TriggerOnTurnComplete` gate
// must apply.
func TestApplyEngineTransition_GuardedDecisionDoesNotTouchToken(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	if err := repo.SetTaskMetadataKey(ctx, "t1", models.MetaKeyStepHandoffCarry, models.StepHandoffCarryToken{
		Handoff: "unclaimed", StepID: "step3", Stamp: "unclaimed-stamp",
	}); err != nil {
		t.Fatalf("seed existing token: %v", err)
	}
	sg := twoStepGetter()
	svc := createTestService(repo, sg, newMockTaskRepo())
	svc.SetWorkflowStepGetter(sg)
	svc.stepHistoryRecorder = &fakeStepHistoryRecorder{}

	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}

	result := engine.HandleResult{Transitioned: true, FromStepID: "step1", ToStepID: "step2"}
	applied := svc.applyEngineTransitionWithCommitMode(
		ctx, "t1", session, result, engine.TriggerOnTurnComplete, "desc",
		transitionLifecycleGuardedDecision,
		func(commitCtx context.Context) (bool, error) { return true, nil },
	)
	if !applied {
		t.Fatalf("expected guarded decision transition to apply")
	}

	token, present := carryToken(t, repo, "t1")
	if !present || token.StepID != "step3" || token.Handoff != "unclaimed" {
		t.Fatalf("guarded decision must leave the unclaimed token untouched, got present=%v token=%+v", present, token)
	}
}
