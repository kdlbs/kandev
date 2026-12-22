package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestFocusTaskSessionDoesNotResumeWorkflowParkedSession(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-focus-parked", "session-focus-parked", models.TaskSessionStateWaitingForInput)
	parking := models.WorkflowParking{Stamp: "workflow-parking-1", ParkedAt: time.Now().UTC(), SourceSessionID: "session-focus-parked"}
	if err := repo.SetSessionMetadataKey(ctx, "session-focus-parked", models.SessionMetaKeyWorkflowParking, parking); err != nil {
		t.Fatalf("set workflow parking marker: %v", err)
	}

	svc := &Service{repo: repo}
	_, session, resumed, err := svc.focusTaskSession(ctx, "task-focus-parked", "session-focus-parked")
	if err != nil {
		t.Fatalf("focusTaskSession: %v", err)
	}
	if resumed || session == nil {
		t.Fatalf("workflow parked focus result = resumed:%v session:%v", resumed, session != nil)
	}
	updated, err := repo.GetTaskSession(ctx, "session-focus-parked")
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if _, stillParked := models.LoadWorkflowParking(updated.Metadata); !stillParked {
		t.Fatal("explicit task focus cleared workflow ownership metadata")
	}
}

// @covers AC-TASKS-BOUNDED-QUEUE-ADMISSION-001.10
func TestIdleSuspensionResumeShortcutRejectsWorkflowParkedSession(t *testing.T) {
	ctx := context.Background()
	svc, _, row := newIdleParkingFixture(t, true, 1, "claude-acp")
	if err := svc.repo.SetSessionMetadataKey(ctx, row.SessionID, models.SessionMetaKeyWorkflowParking, models.WorkflowParking{
		Stamp: "workflow-parking-1", ParkedAt: time.Now().UTC(), SourceSessionID: row.SessionID,
	}); err != nil {
		t.Fatal(err)
	}
	row.IdleSuspensionState = models.ExecutorIdleSuspensionSuspended
	if err := svc.repo.UpsertExecutorRunning(ctx, row); err != nil {
		t.Fatal(err)
	}
	session, err := svc.repo.GetTaskSession(ctx, row.SessionID)
	if err != nil {
		t.Fatal(err)
	}

	execution, err := svc.idleSuspensionResumeShortcut(ctx, row.TaskID, row.SessionID, session, row)
	if execution != nil || err != ErrIdleSuspensionProvenanceRequired {
		t.Fatalf("workflow-parked resume shortcut = (%v, %v), want provenance-required error", execution, err)
	}
}

func TestFocusTaskSessionDoesNotWakeManuallyStoppedSession(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-focus-manual-stop", "session-focus-manual-stop", models.TaskSessionStateWaitingForInput)
	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "session-focus-manual-stop", SessionID: "session-focus-manual-stop", TaskID: "task-focus-manual-stop",
		AgentExecutionID: "execution-focus-manual-stop", Status: models.ExecutorRunningStatusStopped,
		Resumable: true, ResumeToken: "manual-stop-token", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("upsert manually stopped runtime: %v", err)
	}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.turnService = &inactiveTurnService{}

	execution, _, resumed, err := svc.focusTaskSession(ctx, "task-focus-manual-stop", "session-focus-manual-stop")
	if err != nil {
		t.Fatalf("focusTaskSession: %v", err)
	}
	if resumed || execution != nil {
		t.Fatalf("manual stop focus returned execution:%v resumed:%v", execution != nil, resumed)
	}
	running, err := repo.GetExecutorRunningBySessionID(ctx, "session-focus-manual-stop")
	if err != nil {
		t.Fatal(err)
	}
	if running.Status != models.ExecutorRunningStatusStopped || running.IdleSuspensionState != models.ExecutorIdleSuspensionNone {
		t.Fatalf("focus changed manual stop: status=%q provenance=%q", running.Status, running.IdleSuspensionState)
	}
}

func TestFocusTaskSessionResumesIdleSuspensionWithNewLSPLease(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-focus-idle-suspended", "session-focus-idle-suspended", models.TaskSessionStateWaitingForInput)
	session, err := repo.GetTaskSession(ctx, "session-focus-idle-suspended")
	if err != nil {
		t.Fatal(err)
	}
	session.AgentProfileID = "claude-acp"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "session-focus-idle-suspended", SessionID: "session-focus-idle-suspended", TaskID: "task-focus-idle-suspended",
		AgentExecutionID: "execution-focus-idle-suspended", Status: models.ExecutorRunningStatusStopped,
		IdleSuspensionState: models.ExecutorIdleSuspensionSuspended,
		ExecutorID:          "executor-local", Resumable: true, ResumeToken: "same-conversation-token", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("upsert idle-suspended runtime: %v", err)
	}

	launchCalls := 0
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentReadyFn:         func(context.Context, string) bool { return true },
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launchCalls++
			if req.ACPSessionID != "same-conversation-token" {
				t.Errorf("resume token = %q, want preserved conversation token", req.ACPSessionID)
			}
			updated, getErr := repo.GetTaskSession(ctx, req.SessionID)
			if getErr != nil {
				return nil, getErr
			}
			updated.State = models.TaskSessionStateWaitingForInput
			updated.UpdatedAt = time.Now().UTC()
			if updateErr := repo.UpdateTaskSession(ctx, updated); updateErr != nil {
				return nil, updateErr
			}
			return &executor.LaunchAgentResponse{AgentExecutionID: "execution-focus-resumed"}, nil
		},
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task-focus-idle-suspended"] = &v1.Task{ID: "task-focus-idle-suspended", State: v1.TaskStateInProgress}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.turnService = &inactiveTurnService{}
	svc.SetLSPLeaseLifecycle(&activeLSPLeaseForTest{sessionID: "session-focus-idle-suspended"})

	execution, _, resumed, err := svc.focusTaskSession(ctx, "task-focus-idle-suspended", "session-focus-idle-suspended")
	if err != nil {
		t.Fatalf("focusTaskSession: %v", err)
	}
	if !resumed || execution == nil {
		t.Fatalf("idle-suspended focus returned execution:%v resumed:%v", execution != nil, resumed)
	}
	if launchCalls != 1 {
		t.Fatalf("resume launch calls = %d, want 1", launchCalls)
	}
	if len(agentMgr.capturedPrompts) != 0 {
		t.Fatalf("focus dispatched %d prompts, want none", len(agentMgr.capturedPrompts))
	}
	focusedAt := time.Now().UTC()
	key := idleParkingCandidateKey{
		workspaceID: "workspace-focus-idle-suspended", sessionID: "session-focus-idle-suspended",
		executionID: "execution-focus-resumed", idleSince: focusedAt.Add(-time.Hour).UnixNano(),
		policyUpdated: focusedAt.Add(-2 * time.Hour).UnixNano(),
	}
	if svc.idleParkingCandidateDue(key, focusedAt.Add(30*time.Second), time.Minute) {
		t.Fatal("focus recovery should start a fresh idle-suspension interval")
	}
	if !svc.idleParkingCandidateDue(key, focusedAt.Add(time.Minute), time.Minute) {
		t.Fatal("focused session should be eligible after the new idle interval")
	}
}

func TestSpriteFocusGuards(t *testing.T) {
	session := &models.TaskSession{ID: "s", TaskID: "task", State: models.TaskSessionStateWaitingForInput}
	row := models.ExecutorRunning{TaskID: "task", SessionID: "s", Runtime: "sprites", Status: models.ExecutorRunningStatusReady, AgentExecutionID: "exec", ResumeToken: "saved", Resumable: true}
	if !eligibleSpriteFocus(session, &row) {
		t.Fatal("retained idle Sprite must be eligible")
	}
	for name, change := range map[string]func(*models.ExecutorRunning){
		"manual stop":       func(r *models.ExecutorRunning) { r.Status = models.ExecutorRunningStatusStopped },
		"other session":     func(r *models.ExecutorRunning) { r.SessionID = "other" },
		"other provider":    func(r *models.ExecutorRunning) { r.Runtime = "ssh" },
		"missing history":   func(r *models.ExecutorRunning) { r.ResumeToken = "" },
		"missing execution": func(r *models.ExecutorRunning) { r.AgentExecutionID = "" },
		"parked":            func(r *models.ExecutorRunning) { r.IdleSuspensionState = models.ExecutorIdleSuspensionSuspended },
	} {
		changed := row
		change(&changed)
		if eligibleSpriteFocus(session, &changed) {
			t.Errorf("%s unexpectedly admitted", name)
		}
	}
	for _, state := range []models.TaskSessionState{models.TaskSessionStateRunning, models.TaskSessionStateCancelled, models.TaskSessionStateCompleted, models.TaskSessionStateFailed} {
		session.State = state
		if eligibleSpriteFocus(session, &row) {
			t.Errorf("%s unexpectedly admitted", state)
		}
	}
}

func TestSpriteFocusRequiresProviderIdentity(t *testing.T) {
	row := &models.ExecutorRunning{Metadata: map[string]interface{}{"sprite_name": "saved"}}
	for _, state := range []string{"running", "warm", "cold", "unknown", "stopped", ""} {
		status := &executor.RemoteRuntimeStatus{RuntimeName: "sprites", RemoteName: "saved", State: state}
		want := state == "running" || state == "warm" || state == "cold"
		if spriteStatusAllowsFocus(status, row) != want {
			t.Errorf("wrong focus decision for %q", state)
		}
		status.ErrorMessage = "unavailable"
		if spriteStatusAllowsFocus(status, row) {
			t.Fatal("failed provider check must not wake")
		}
		status.ErrorMessage = ""
		status.RemoteName = "other"
		if spriteStatusAllowsFocus(status, row) {
			t.Fatal("different Sprite must not wake")
		}
	}
}
