package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/workflow/engine"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// encodeMoveMarker builds a workflow_move_pending marker map carrying the given
// one-shot options, in the shape the orchestrator reader (workflowMovePendingOptions)
// and the task/service writer both use.
func encodeMoveMarker(t *testing.T, fromStepID, moveID string, opts *workflowmove.EntryOptions) map[string]interface{} {
	t.Helper()
	encoded, err := workflowmove.EncodeEntryOptionsJSON(opts)
	if err != nil {
		t.Fatalf("encode entry options: %v", err)
	}
	return map[string]interface{}{
		"from_step_id": fromStepID,
		"move_id":      moveID,
		"options":      string(encoded),
	}
}

// waitForRestartCall polls the mock agent manager until at least one
// RestartAgentProcess call is recorded, tolerating whether the on-enter reset
// runs synchronously or on a nested goroutine.
func waitForRestartCall(t *testing.T, agentMgr *mockAgentManager) []string {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		agentMgr.mu.Lock()
		calls := append([]string(nil), agentMgr.restartProcessCalls...)
		agentMgr.mu.Unlock()
		if len(calls) > 0 {
			return calls
		}
		select {
		case <-deadline:
			t.Fatal("timed out waiting for reset_context overlay to restart the agent process")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// TestQueuePromotionExistingSessionAppliesAndClearsMoveMarker proves finding B:
// when a WIP-queued optioned move's destination is admitted while the task still
// has an active session, the promotion path must apply the one-shot options
// (here reset_context, observed as the on-enter agent-process restart) and clear
// the marker so it cannot strand and reject a later optioned move.
func TestQueuePromotionExistingSessionAppliesAndClearsMoveMarker(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "promote-session", "promote-session-s1", "destination-step")

	session, err := repo.GetTaskSession(ctx, "promote-session-s1")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	session.AgentExecutionID = "exec-promote"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session: %v", err)
	}
	seedExecutorRunning(t, repo, session.ID, session.TaskID, "exec-promote")

	task, err := repo.GetTask(ctx, "promote-session")
	if err != nil {
		t.Fatalf("load task: %v", err)
	}
	task.WIPAdmitted = true
	task.QueuedForStepID = ""
	task.Metadata = map[string]interface{}{
		models.MetaKeyQueuePromotionPending: true,
		models.MetaKeyWorkflowMovePending:   encodeMoveMarker(t, "source-step", "move-1", &workflowmove.EntryOptions{ResetContext: true}),
	}
	if err := repo.UpdateTask(ctx, task); err != nil {
		t.Fatalf("persist task: %v", err)
	}

	steps := newMockStepGetter()
	// The durable destination step carries NO reset action; only the marker's
	// reset_context option should introduce it via the overlay.
	steps.steps["destination-step"] = &wfmodels.WorkflowStep{
		ID: "destination-step", WorkflowID: "wf1", Name: "Destination",
	}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, steps, newMockTaskRepo(), agentMgr)
	entryCompleted := make(chan struct{})
	svc.onTaskQueuePromotionEntryComplete = func() { close(entryCompleted) }

	svc.handleTaskQueuePromoted(ctx, watcher.TaskEventData{TaskID: "promote-session"})

	select {
	case <-entryCompleted:
	case <-time.After(2 * time.Second):
		t.Fatal("destination entry did not complete")
	}

	restartCalls := waitForRestartCall(t, agentMgr)
	if len(restartCalls) != 1 || restartCalls[0] != "exec-promote" {
		t.Fatalf("expected reset_context overlay to restart exec-promote once, got %v", restartCalls)
	}

	stored, err := repo.GetTask(ctx, "promote-session")
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if _, pending := stored.Metadata[models.MetaKeyWorkflowMovePending]; pending {
		t.Fatal("workflow move marker must be cleared after the existing-session promotion entry")
	}
}

// seedOfficeTaskWithMarker creates an Office task (ProjectID makes IsFromOffice
// true) carrying a pending move marker with the given options.
func seedOfficeTaskWithMarker(t *testing.T, repo interface {
	CreateWorkspace(context.Context, *models.Workspace) error
	CreateWorkflow(context.Context, *models.Workflow) error
	CreateTask(context.Context, *models.Task) error
}, taskID string, opts *workflowmove.EntryOptions) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	requireNoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws1", Name: "Test", CreatedAt: now, UpdatedAt: now}))
	requireNoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf1", WorkspaceID: "ws1", Name: "WF", CreatedAt: now, UpdatedAt: now}))
	requireNoError(t, repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: "ws1", WorkflowID: "wf1", WorkflowStepID: "step1",
		ProjectID: "proj1", Title: "Office", Description: "prompt", State: v1.TaskStateCreated,
		AssigneeAgentProfileID: "assignee-profile", CreatedAt: now, UpdatedAt: now,
		Metadata: map[string]interface{}{
			models.MetaKeyWorkflowMovePending: encodeMoveMarker(t, "step1", "move-1", opts),
		},
	}))
}

func officeAutoStartStep() *mockStepGetter {
	steps := newMockStepGetter()
	steps.steps["step2"] = &wfmodels.WorkflowStep{
		ID: "step2", WorkflowID: "wf1", Name: "Work", Position: 1,
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}
	return steps
}

// TestOfficeAutoStartThreadsMoveInstructionsAndClearsMarker proves finding C:
// a move's one-shot instructions ride on the office run payload, and the marker
// is consumed (cleared) rather than stranded for an Office auto-start.
func TestOfficeAutoStartThreadsMoveInstructionsAndClearsMarker(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedOfficeTaskWithMarker(t, repo, "t-office-instr", &workflowmove.EntryOptions{Instructions: "focus on the auth bug"})

	svc := createTestServiceWithAgent(repo, officeAutoStartStep(), newMockTaskRepo(), failIfLaunched(t))
	queued := &fakeRunQueueAdapter{calls: make(chan engine.QueueRunRequest, 1)}
	svc.engineRunQueue = queued
	svc.enginePrimary = &fakePrimaryAgentResolver{agentProfileID: "resolved-primary"}

	svc.handleTaskMovedNoSession(ctx, watcher.TaskMovedEventData{TaskID: "t-office-instr", ToStepID: "step2", StepTransitionID: 7})

	select {
	case req := <-queued.calls:
		got, _ := req.Payload["one_time_instructions"].(string)
		if got != "focus on the auth bug" {
			t.Fatalf("office run payload one_time_instructions = %q, want the move instructions", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for office QueueRun")
	}

	stored, err := repo.GetTask(ctx, "t-office-instr")
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if _, pending := stored.Metadata[models.MetaKeyWorkflowMovePending]; pending {
		t.Fatal("office auto-start must clear the move marker")
	}
}

// TestOfficeAutoStartSuppressesSkipPromptNoInstructions proves the office side
// of the skip_step_prompt-with-no-instructions suppression: no run is queued and
// the marker is still consumed. Suppression is synchronous (it returns before
// the office branch), so a default select safely asserts no queued run.
func TestOfficeAutoStartSuppressesSkipPromptNoInstructions(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedOfficeTaskWithMarker(t, repo, "t-office-skip", &workflowmove.EntryOptions{SkipStepPrompt: true})

	svc := createTestServiceWithAgent(repo, officeAutoStartStep(), newMockTaskRepo(), failIfLaunched(t))
	queued := &fakeRunQueueAdapter{calls: make(chan engine.QueueRunRequest, 1)}
	svc.engineRunQueue = queued
	svc.enginePrimary = &fakePrimaryAgentResolver{agentProfileID: "resolved-primary"}

	svc.handleTaskMovedNoSession(ctx, watcher.TaskMovedEventData{TaskID: "t-office-skip", ToStepID: "step2", StepTransitionID: 8})

	select {
	case <-queued.calls:
		t.Fatal("skip_step_prompt with no instructions must not queue an office run")
	default:
	}

	stored, err := repo.GetTask(ctx, "t-office-skip")
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if _, pending := stored.Metadata[models.MetaKeyWorkflowMovePending]; pending {
		t.Fatal("suppressed office auto-start must still clear the move marker")
	}
}

// seedDeferredTaskWithIdleMove creates a non-office task with the two
// independent pieces of entry intent this test needs: a deferred launch that
// predates the move, and a move marker asking for no agent start.
func seedDeferredTaskWithIdleMove(t *testing.T, repo *sqliterepo.Repository, taskID string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	requireNoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws1", Name: "Test", CreatedAt: now, UpdatedAt: now}))
	requireNoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf1", WorkspaceID: "ws1", Name: "WF", CreatedAt: now, UpdatedAt: now}))
	requireNoError(t, repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: "ws1", WorkflowID: "wf1", WorkflowStepID: "step1",
		Title: "Idle move", Description: "prompt", State: v1.TaskStateCreated,
		CreatedAt: now, UpdatedAt: now,
		Metadata: map[string]interface{}{
			models.MetaKeyWorkflowMovePending: encodeMoveMarker(t, "step1", "move-idle", &workflowmove.EntryOptions{SkipStepPrompt: true}),
		},
	}))
	// CreateTask drops WIP-owned deferred intents, so seed the pre-existing
	// deferred launch after the task row exists.
	requireNoError(t, repo.SetTaskMetadataKey(ctx, taskID, models.MetaKeyDeferredLaunch, map[string]interface{}{
		"intent": "start", "agent_profile_id": "profile-deferred",
	}))
}

func idleAutoStartStep() *mockStepGetter {
	steps := newMockStepGetter()
	steps.steps["step2"] = &wfmodels.WorkflowStep{
		ID: "step2", WorkflowID: "wf1", Name: "Work", Position: 1,
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}},
	}
	return steps
}

// TestIdleWorkflowChangeBeforeDeferredLaunch proves that an idle move wins
// over a pre-existing deferred launch: the deferred intent is retained for a
// later eligible entry, the move marker is consumed once, and no session or
// run is created for the suppressed entry.
func TestIdleWorkflowChangeBeforeDeferredLaunch(t *testing.T) {
	for _, eventName := range []string{events.TaskMoved, "task.queue_promoted"} {
		t.Run(eventName, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedDeferredTaskWithIdleMove(t, repo, "t-idle-"+eventName)
			steps := idleAutoStartStep()
			svc := createTestServiceWithAgent(repo, steps, newMockTaskRepo(), failIfLaunched(t))

			task, err := repo.GetTask(ctx, "t-idle-"+eventName)
			if err != nil {
				t.Fatalf("load task: %v", err)
			}
			svc.autoStartTaskForLoadedStep(ctx, task, steps.steps["step2"], eventName, false, 0, false)

			sessions, err := repo.ListTaskSessions(ctx, task.ID)
			if err != nil {
				t.Fatalf("list sessions: %v", err)
			}
			if len(sessions) != 0 {
				t.Fatalf("suppressed entry created %d session(s)", len(sessions))
			}
			stored, err := repo.GetTask(ctx, task.ID)
			if err != nil {
				t.Fatalf("reload task: %v", err)
			}
			if _, pending := stored.Metadata[models.MetaKeyWorkflowMovePending]; pending {
				t.Fatal("suppressed entry must consume the move marker")
			}
			if _, deferred := stored.Metadata[models.MetaKeyDeferredLaunch]; !deferred {
				t.Fatal("suppressed entry must preserve deferred launch intent for a later entry")
			}
		})
	}
}

// TestIdleWorkflowChangeSurvivesTargetStepReadFailure covers the failure path
// in autoStartTaskForStep: the destination step cannot be loaded, but an idle
// move marker is still enough to suppress the deferred launch without losing
// the deferred intent.
func TestIdleWorkflowChangeSurvivesTargetStepReadFailure(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedDeferredTaskWithIdleMove(t, repo, "t-idle-read-failure")
	steps := newMockStepGetter()
	steps.getStepFunc = func(context.Context, string) (*wfmodels.WorkflowStep, error) {
		return nil, errors.New("step read failed")
	}
	svc := createTestServiceWithAgent(repo, steps, newMockTaskRepo(), failIfLaunched(t))

	svc.autoStartTaskForStep(ctx, "t-idle-read-failure", "step2", events.TaskMoved, 0, false)

	sessions, err := repo.ListTaskSessions(ctx, "t-idle-read-failure")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("failed step read created %d session(s)", len(sessions))
	}
	stored, err := repo.GetTask(ctx, "t-idle-read-failure")
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if _, pending := stored.Metadata[models.MetaKeyWorkflowMovePending]; pending {
		t.Fatal("suppressed failed-read entry must consume the move marker")
	}
	if _, deferred := stored.Metadata[models.MetaKeyDeferredLaunch]; !deferred {
		t.Fatal("suppressed failed-read entry must preserve deferred intent")
	}
}
