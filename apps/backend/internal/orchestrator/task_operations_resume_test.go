package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestGetTaskSessionStatus_NoAutoResumeOnErrorRecovery(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	// Set ErrorMessage to simulate error-recovery state (set by handleRecoverableFailure)
	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.ErrorMessage = "Agent encountered an error: context deadline exceeded"
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:        "er1",
		SessionID: "session1",
		TaskID:    "task1",
		Status:    "ready",
		Resumable: true,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if resp.NeedsResume {
		t.Fatal("expected NeedsResume=false for error-recovery session")
	}
	if !resp.IsResumable {
		t.Fatal("expected IsResumable=true so manual resume buttons still work")
	}
	if resp.ResumeReason != resumeReasonErrorRecovery {
		t.Fatalf("expected ResumeReason=%q, got %q", resumeReasonErrorRecovery, resp.ResumeReason)
	}
}

func TestGetTaskSessionStatus_AutoResumesNormalWaitingSession(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	// No ErrorMessage — normal idle session
	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:        "er1",
		SessionID: "session1",
		TaskID:    "task1",
		Status:    "ready",
		Resumable: true,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateInProgress}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if !resp.NeedsResume {
		t.Fatal("expected NeedsResume=true for normal waiting session")
	}
	if !resp.IsResumable {
		t.Fatal("expected IsResumable=true")
	}
	if resp.ResumeReason != "agent_not_running_fresh_start" {
		t.Fatalf("expected ResumeReason=%q, got %q", "agent_not_running_fresh_start", resp.ResumeReason)
	}
}

func TestGetTaskSessionStatus_ReportsIdleSuspensionWithoutResuming(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-idle-suspended", "session-idle-suspended", models.TaskSessionStateWaitingForInput)
	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "session-idle-suspended", SessionID: "session-idle-suspended", TaskID: "task-idle-suspended",
		AgentExecutionID: "execution-idle-suspended", Status: models.ExecutorRunningStatusStopped,
		IdleSuspensionState: models.ExecutorIdleSuspensionSuspended,
		Resumable:           true, ResumeToken: "same-conversation-token", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("upsert suspended runtime: %v", err)
	}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task-idle-suspended", "session-idle-suspended")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus: %v", err)
	}
	if !resp.IsIdleSuspended || !resp.NeedsResume || !resp.IsResumable || resp.ResumeReason != "idle_suspension" {
		t.Fatalf("idle suspension status = %+v", resp)
	}
	running, err := repo.GetExecutorRunningBySessionID(ctx, "session-idle-suspended")
	if err != nil {
		t.Fatalf("load suspended runtime: %v", err)
	}
	if running.IdleSuspensionState != models.ExecutorIdleSuspensionSuspended || running.ResumeToken != "same-conversation-token" {
		t.Fatalf("status inspection changed recovery ownership: state=%q token=%q", running.IdleSuspensionState, running.ResumeToken)
	}
}

func TestGetTaskSessionStatus_RecoversSweptSessionWithoutExecutorRow(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	if err := repo.SetSessionMetadataKey(ctx, "session1", models.SessionMetaKeyInterruptedRecoveryPending, "recovery-token"); err != nil {
		t.Fatalf("set interrupted recovery marker: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session: %v", err)
	}

	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus: %v", err)
	}
	if !resp.NeedsResume || !resp.IsResumable {
		t.Fatalf("status = %+v, want resumable lazy recovery", resp)
	}
}

func TestAutoResumeEligibilityPreservesDeferredLaunchOwnership(t *testing.T) {
	queuedRecord := models.CeilingRecordKeys(models.CeilingDeferral{
		Kind: models.CeilingLaunchStartCreated,
		Payload: map[string]interface{}{
			metaKeySessionID: "queued-session",
		},
		QueuedAt: time.Date(2026, 9, 16, 20, 0, 0, 0, time.UTC),
	})
	legacyRoute := models.WorkflowSessionRoute{
		OperationID:       "route-1",
		DestinationStepID: "step-2",
		TargetKind:        "profile",
		SourceSessionID:   "parked-session",
		DestinationID:     "queued-session",
		Phase:             "committed",
	}

	tests := []struct {
		name          string
		taskOrigin    string
		taskMetadata  map[string]interface{}
		sessionID     string
		sessionMeta   map[string]interface{}
		primary       bool
		wantAllowed   bool
		wantBlockCode string
	}{
		{
			name:        "ordinary session is eligible",
			sessionID:   "ordinary-session",
			wantAllowed: true,
		},
		{
			name:          "coordinator conversation task is message-only",
			taskOrigin:    models.TaskOriginCoordinator,
			sessionID:     "ordinary-session",
			wantBlockCode: autoResumeBlockedCoordinatorMessageOnly,
		},
		{
			name:      "durable parking does not block source session",
			sessionID: "parked-session",
			sessionMeta: map[string]interface{}{models.SessionMetaKeyWorkflowParking: models.WorkflowParking{
				Stamp:           "parking-1",
				ParkedAt:        time.Date(2026, 9, 16, 20, 0, 0, 0, time.UTC),
				SourceSessionID: "parked-session",
			}},
			wantAllowed: true,
		},
		{
			name:        "malformed parking does not block recovery",
			sessionID:   "parked-session",
			sessionMeta: map[string]interface{}{models.SessionMetaKeyWorkflowParking: map[string]interface{}{"stamp": "parking-1"}},
			wantAllowed: true,
		},
		{
			name:          "queued destination is not passively resumed",
			taskMetadata:  map[string]interface{}{models.MetaKeyDeferredLaunch: queuedRecord},
			sessionID:     "queued-session",
			wantBlockCode: autoResumeBlockedLaunchQueued,
		},
		{
			name: "sessionless workflow start protects its routed destination",
			taskMetadata: map[string]interface{}{
				models.MetaKeyDeferredLaunch: models.CeilingRecordKeys(models.CeilingDeferral{
					Kind:    models.CeilingLaunchStart,
					Payload: map[string]interface{}{metaKeyPrompt: "workflow prompt"},
				}),
				models.MetaKeyWorkflowSessionRoute: legacyRoute,
			},
			sessionID:     "queued-session",
			wantBlockCode: autoResumeBlockedLaunchQueued,
		},
		{
			name: "sessionless workflow start with no routed destination fails closed",
			taskMetadata: map[string]interface{}{
				models.MetaKeyDeferredLaunch: models.CeilingRecordKeys(models.CeilingDeferral{
					Kind:    models.CeilingLaunchStart,
					Payload: map[string]interface{}{metaKeyPrompt: "workflow prompt"},
				}),
			},
			sessionID:     "ordinary-session",
			wantBlockCode: autoResumeBlockedOwnershipUnavailable,
		},
		{
			name:         "sibling remains eligible while another destination is queued",
			taskMetadata: map[string]interface{}{models.MetaKeyDeferredLaunch: queuedRecord},
			sessionID:    "sibling-session",
			wantAllowed:  true,
		},
		{
			name:          "malformed deferred launch blocks conservatively",
			taskMetadata:  map[string]interface{}{models.MetaKeyDeferredLaunch: "not-a-record"},
			sessionID:     "ordinary-session",
			wantBlockCode: autoResumeBlockedOwnershipUnavailable,
		},
		{
			name:         "exact legacy route does not block parked source",
			taskMetadata: map[string]interface{}{models.MetaKeyWorkflowSessionRoute: legacyRoute},
			sessionID:    "parked-session",
			sessionMeta: map[string]interface{}{models.SessionMetaKeyWorkflowProfileSwitchStopIntent: models.WorkflowProfileSwitchStopIntent{
				ExecutionID: "execution-1",
				Stamp:       "legacy-1",
			}},
			wantAllowed: true,
		},
		{
			name:         "legacy stop without exact route does not block recovery",
			taskMetadata: map[string]interface{}{models.MetaKeyWorkflowSessionRoute: legacyRoute},
			sessionID:    "other-session",
			sessionMeta: map[string]interface{}{models.SessionMetaKeyWorkflowProfileSwitchStopIntent: models.WorkflowProfileSwitchStopIntent{
				ExecutionID: "execution-1",
				Stamp:       "legacy-1",
			}},
			wantAllowed: true,
		},
	}

	service := &Service{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := &models.Task{Origin: tt.taskOrigin, Metadata: tt.taskMetadata}
			session := &models.TaskSession{
				ID:        tt.sessionID,
				Metadata:  tt.sessionMeta,
				IsPrimary: tt.primary,
			}
			allowed, reason := service.autoResumeEligibility(context.Background(), task, session)
			if allowed != tt.wantAllowed {
				t.Fatalf("allowed = %t, want %t (reason %q)", allowed, tt.wantAllowed, reason)
			}
			if reason != tt.wantBlockCode {
				t.Fatalf("reason = %q, want %q", reason, tt.wantBlockCode)
			}
		})
	}
}

// TestGetTaskSessionStatus_AutoResumesFailedSessionWithResumeToken verifies the
// failed-but-recoverable path: a FAILED session that still has a resumable
// runtime + resume token reports NeedsResume=true so the frontend retries
// transparently instead of showing the historical error to the user.
func TestGetTaskSessionStatus_AutoResumesFailedSessionWithResumeToken(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateFailed)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	session.ErrorMessage = "execution already running"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:          "er1",
		SessionID:   "session1",
		TaskID:      "task1",
		Status:      "ready",
		Resumable:   true,
		ResumeToken: "acp-session-123",
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if !resp.NeedsResume {
		t.Fatal("expected NeedsResume=true so frontend auto-resumes a failed session")
	}
	if !resp.IsResumable {
		t.Fatal("expected IsResumable=true for failed session with resumable runtime")
	}
	if resp.NeedsWorkspaceRestore {
		t.Fatal("expected NeedsWorkspaceRestore=false when auto-resuming")
	}
	if resp.ResumeReason != resumeReasonFailedSessionResumable {
		t.Fatalf("expected ResumeReason=%q for FAILED auto-resume, got %q",
			resumeReasonFailedSessionResumable, resp.ResumeReason)
	}
}

// TestGetTaskSessionStatus_FailedSessionWithoutResumableFlagFallsBack verifies
// that a FAILED session whose runtime is NOT resumable still goes through the
// workspace-restore path (no auto-resume attempt to avoid certain failure).
func TestGetTaskSessionStatus_FailedSessionWithoutResumableFlagFallsBack(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateFailed)

	// Seed a worktree so canRestoreWorkspace returns true.
	now := time.Now().UTC()
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env1", TaskID: "task1", ExecutorType: "worktree",
		WorkspacePath: "/tmp", Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	if err := repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
		ID:                "wt1",
		TaskEnvironmentID: "env1",
		WorktreeID:        "wid1",
		RepositoryID:      "repo1",
		WorktreePath:      "/tmp/worktrees/session1",
		WorktreeBranch:    "feature/test",
		CreatedAt:         now,
	}); err != nil {
		t.Fatalf("failed to create worktree: %v", err)
	}

	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:          "er1",
		SessionID:   "session1",
		TaskID:      "task1",
		Status:      "ready",
		Resumable:   false,
		ResumeToken: "acp-session-123",
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if resp.NeedsResume {
		t.Fatal("expected NeedsResume=false when runtime is not Resumable")
	}
	if !resp.NeedsWorkspaceRestore {
		t.Fatal("expected NeedsWorkspaceRestore=true as fallback")
	}
}

// TestGetTaskSessionStatus_CancelledSessionStaysWorkspaceRestore verifies that
// CANCELLED sessions are NOT auto-resumed (the user explicitly stopped them).
func TestGetTaskSessionStatus_CancelledSessionStaysWorkspaceRestore(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateCancelled)

	now := time.Now().UTC()
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env1", TaskID: "task1", ExecutorType: "worktree",
		WorkspacePath: "/tmp", Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	if err := repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
		ID:                "wt1",
		TaskEnvironmentID: "env1",
		WorktreeID:        "wid1",
		RepositoryID:      "repo1",
		WorktreePath:      "/tmp/worktrees/session1",
		WorktreeBranch:    "feature/test",
		CreatedAt:         now,
	}); err != nil {
		t.Fatalf("failed to create worktree: %v", err)
	}

	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:          "er1",
		SessionID:   "session1",
		TaskID:      "task1",
		Status:      "ready",
		Resumable:   true,
		ResumeToken: "acp-session-123",
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if resp.NeedsResume {
		t.Fatal("expected NeedsResume=false for CANCELLED — user stopped intentionally")
	}
	if !resp.NeedsWorkspaceRestore {
		t.Fatal("expected NeedsWorkspaceRestore=true for CANCELLED with worktree")
	}
}

func TestGetTaskSessionStatus_CompletedSpriteRetainsWorkspaceRestore(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateCompleted)

	now := time.Now().UTC()
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env1", TaskID: "task1", ExecutorType: "worktree",
		WorkspacePath: "/tmp", Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	if err := repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
		ID:                "wt1",
		TaskEnvironmentID: "env1",
		WorktreeID:        "wid1",
		RepositoryID:      "repo1",
		WorktreePath:      "/tmp/worktrees/session1",
		WorktreeBranch:    "feature/test",
		CreatedAt:         now,
	}); err != nil {
		t.Fatalf("failed to create worktree: %v", err)
	}

	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:          "er1",
		SessionID:   "session1",
		TaskID:      "task1",
		Status:      "ready",
		Runtime:     "sprites",
		Resumable:   true,
		ResumeToken: "acp-session-123",
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if resp.NeedsResume || resp.IsResumable {
		t.Fatal("expected NeedsResume=false for COMPLETED")
	}
	if !resp.NeedsWorkspaceRestore {
		t.Fatal("expected NeedsWorkspaceRestore=true for COMPLETED with a retained Sprite worktree")
	}
}

// TestGetTaskSessionStatus_ArchiveCancelledSessionWithTokenAutoResumes covers
// the "Can't resume this un-archived task" bug: a session cancelled by an
// archive (not an explicit user stop) must report NeedsResume=true once its
// ExecutorRunning row is still present and resumable, exactly like a FAILED
// session — even though its TaskSession.State is CANCELLED.
func TestGetTaskSessionStatus_ArchiveCancelledSessionWithTokenAutoResumes(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateCancelled)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	session.ErrorMessage = models.SessionArchiveCancelReason
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:          "er1",
		SessionID:   "session1",
		TaskID:      "task1",
		Status:      "ready",
		Resumable:   true,
		ResumeToken: "acp-session-123",
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if !resp.NeedsResume {
		t.Fatal("expected NeedsResume=true for archive-cancelled session with resumable runtime")
	}
	if !resp.IsResumable {
		t.Fatal("expected IsResumable=true for archive-cancelled session with resumable runtime")
	}
	if resp.NeedsWorkspaceRestore {
		t.Fatal("expected NeedsWorkspaceRestore=false when auto-resuming")
	}
	if resp.ResumeReason != resumeReasonArchiveCancelledResumable {
		t.Fatalf("expected ResumeReason=%q, got %q", resumeReasonArchiveCancelledResumable, resp.ResumeReason)
	}
}

// TestGetTaskSessionStatus_OrphanCancelledSessionAutoResumes verifies that a
// session cancelled by the orphan reconciliation sweep remains recoverable in
// the same conversation. The cancellation reason is exact so an explicit user
// stop cannot accidentally enter this path.
func TestGetTaskSessionStatus_OrphanCancelledSessionAutoResumes(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateCancelled)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	session.ErrorMessage = models.SessionOrphanedCancelReason
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:          "er1",
		SessionID:   "session1",
		TaskID:      "task1",
		Status:      "ready",
		Resumable:   true,
		ResumeToken: "acp-session-123",
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if !resp.NeedsResume {
		t.Fatal("expected NeedsResume=true for orphan-cancelled session")
	}
	if !resp.IsResumable {
		t.Fatal("expected IsResumable=true for orphan-cancelled session")
	}
	if resp.NeedsWorkspaceRestore {
		t.Fatal("expected NeedsWorkspaceRestore=false when auto-resuming")
	}
	if resp.ResumeReason != resumeReasonOrphanCancelledResumable {
		t.Fatalf("expected ResumeReason=%q, got %q", resumeReasonOrphanCancelledResumable, resp.ResumeReason)
	}
}

// TestGetTaskSessionStatus_ArchiveCancelledSessionWithNonResumableTokenFreshStarts
// covers the CodeRabbit-flagged gap: an archive-cancelled session can carry a
// resume token whose ExecutorRunning row has Resumable=false (the runtime
// doesn't support resuming that specific token). Routing this through
// validateResumeEligibility — as the with-token branch used to do
// unconditionally — never sets IsResumable, so the response would come back
// NeedsResume=true / IsResumable=false: a combination the frontend's
// auto-resume gate (needs_resume && is_resumable) can never satisfy, silently
// stranding the session on read-only workspace restore. It must instead get
// the same consistent fresh-start result (IsResumable=true) as the
// no-running-row case.
func TestGetTaskSessionStatus_ArchiveCancelledSessionWithNonResumableTokenFreshStarts(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateCancelled)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	session.ErrorMessage = models.SessionArchiveCancelReason
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:          "er1",
		SessionID:   "session1",
		TaskID:      "task1",
		Status:      "ready",
		Resumable:   false,
		ResumeToken: "acp-session-123",
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if !resp.NeedsResume {
		t.Fatal("expected NeedsResume=true for archive-cancelled session with a non-resumable token")
	}
	if !resp.IsResumable {
		t.Fatal("expected IsResumable=true for archive-cancelled session with a non-resumable token " +
			"(fresh-start path), not the inconsistent validateResumeEligibility result")
	}
	if resp.NeedsWorkspaceRestore {
		t.Fatal("expected NeedsWorkspaceRestore=false when fresh-start resumable")
	}
	if resp.ResumeReason != resumeReasonArchiveCancelledResumable {
		t.Fatalf("expected ResumeReason=%q, got %q", resumeReasonArchiveCancelledResumable, resp.ResumeReason)
	}
}

// TestGetTaskSessionStatus_ArchiveCancelledSessionWithoutRunningRowResumes
// covers the common real-world shape of the bug: the archive cleanup already
// deleted the ExecutorRunning row (no resume token), which is exactly the
// state an unarchive-then-open observes. The session must still come back as
// fresh-start resumable instead of falling through to read-only workspace
// restore.
func TestGetTaskSessionStatus_ArchiveCancelledSessionWithoutRunningRowResumes(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateCancelled)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	session.ErrorMessage = models.SessionArchiveTreeCancelReason
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	if _, err := repo.GetExecutorRunningBySessionID(ctx, "session1"); !errors.Is(err, models.ErrExecutorRunningNotFound) {
		t.Fatalf("precondition: expected no executors_running row, got err=%v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if !resp.NeedsResume {
		t.Fatal("expected NeedsResume=true for archive-cancelled session even without an ExecutorRunning row")
	}
	if !resp.IsResumable {
		t.Fatal("expected IsResumable=true for archive-cancelled session even without an ExecutorRunning row")
	}
	if resp.NeedsWorkspaceRestore {
		t.Fatal("expected NeedsWorkspaceRestore=false when fresh-start resumable")
	}
	if resp.ResumeReason != resumeReasonArchiveCancelledResumable {
		t.Fatalf("expected ResumeReason=%q, got %q", resumeReasonArchiveCancelledResumable, resp.ResumeReason)
	}
}

// TestGetTaskSessionStatus_PlainCancelledSessionWithoutRunningRowStaysStopped
// is the negative-case guard: a session the user explicitly stopped (no
// archive-cancel reason, no ExecutorRunning row) must NOT be treated as
// resumable just because it's CANCELLED.
func TestGetTaskSessionStatus_PlainCancelledSessionWithoutRunningRowStaysStopped(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateCancelled)

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if resp.NeedsResume {
		t.Fatal("expected NeedsResume=false for a user-cancelled session")
	}
	if resp.IsResumable {
		t.Fatal("expected IsResumable=false for a user-cancelled session")
	}
}

func TestGetTaskSessionStatus_NoAutoResumeWithResumeTokenOnError(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	// Set ErrorMessage and a resume token
	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.ErrorMessage = "Agent encountered an error: context deadline exceeded"
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:          "er1",
		SessionID:   "session1",
		TaskID:      "task1",
		Status:      "ready",
		Resumable:   true,
		ResumeToken: "acp-session-123",
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("failed to upsert executor running: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("GetTaskSessionStatus returned error: %v", err)
	}
	if resp.NeedsResume {
		t.Fatal("expected NeedsResume=false for error-recovery session with resume token")
	}
	if !resp.IsResumable {
		t.Fatal("expected IsResumable=true so manual resume buttons still work")
	}
	if resp.ResumeReason != resumeReasonErrorRecovery {
		t.Fatalf("expected ResumeReason=%q, got %q", resumeReasonErrorRecovery, resp.ResumeReason)
	}
}

func TestResumeTaskSession_WaitsForPromptReady(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentExecutionID = "exec-old-1"
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}
	seedExecutorRunning(t, repo, session.ID, session.TaskID, "exec-old-1")

	ready := make(chan struct{})
	checked := make(chan struct{}, 1)
	agentMgr := &mockAgentManager{
		isAgentRunning:         false,
		repoForExecutionLookup: repo,
		isAgentReadyFn: func(_ context.Context, _ string) bool {
			select {
			case checked <- struct{}{}:
			default:
			}
			select {
			case <-ready:
				return true
			default:
				return false
			}
		},
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			go func(sessID string) {
				tick := time.NewTicker(5 * time.Millisecond)
				defer tick.Stop()
				timeout := time.After(5 * time.Second)
				for {
					select {
					case <-tick.C:
						sess, err := repo.GetTaskSession(context.Background(), sessID)
						if err == nil && sess != nil && sess.State == models.TaskSessionStateStarting {
							sess.State = models.TaskSessionStateWaitingForInput
							sess.UpdatedAt = time.Now().UTC()
							_ = repo.UpdateTaskSession(context.Background(), sess)
							return
						}
					case <-timeout:
						return
					}
				}
			}(req.SessionID)
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-resumed-1"}, nil
		},
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{
		ID:    "task1",
		Title: "Test Task",
		State: v1.TaskStateInProgress,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	done := make(chan struct {
		exec *executor.TaskExecution
		err  error
	}, 1)
	go func() {
		exec, err := svc.ResumeTaskSession(ctx, "task1", "session1")
		done <- struct {
			exec *executor.TaskExecution
			err  error
		}{exec: exec, err: err}
	}()

	select {
	case <-checked:
	case <-time.After(3 * time.Second):
		t.Fatal("expected ResumeTaskSession to check prompt readiness")
	}

	select {
	case result := <-done:
		t.Fatalf("ResumeTaskSession returned before prompt readiness: %v", result.err)
	default:
	}

	close(ready)

	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("ResumeTaskSession failed after prompt readiness: %v", result.err)
		}
		if result.exec == nil {
			t.Fatal("ResumeTaskSession returned nil execution")
		}
		if result.exec.SessionState != v1.TaskSessionStateWaitingForInput {
			t.Fatalf("expected WAITING_FOR_INPUT response state, got %s", result.exec.SessionState)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ResumeTaskSession did not return after prompt readiness")
	}
}

func TestResumeTaskSession_RecoversSweptSessionWithoutExecutorRow(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateRunning)
	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session: %v", err)
	}
	// Use the same guarded transition as the active/restart sweep. This
	// intentionally has no executors_running row.
	recovered, err := repo.RecoverTaskSessionByCandidate(ctx, models.ActiveSessionRecoveryCandidate{
		TaskID: session.TaskID, SessionID: session.ID, ExpectedState: session.State,
		ExpectedUpdatedAt: session.UpdatedAt, ExpectedLastEventAt: session.UpdatedAt,
	}, time.Time{})
	if err != nil || recovered == nil {
		t.Fatalf("recover swept session = %+v, err=%v", recovered, err)
	}

	ready := make(chan struct{})
	checked := make(chan struct{}, 1)
	pollCtx, cancelPoll := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancelPoll)
	agentMgr := &mockAgentManager{
		isAgentRunning:         false,
		repoForExecutionLookup: repo,
		isAgentReadyFn: func(_ context.Context, _ string) bool {
			select {
			case checked <- struct{}{}:
			default:
			}
			select {
			case <-ready:
				return true
			default:
				return false
			}
		},
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			go func(sessionID string) {
				for {
					select {
					case <-pollCtx.Done():
						return
					default:
					}
					sess, getErr := repo.GetTaskSession(context.Background(), sessionID)
					if getErr == nil && sess != nil && sess.State == models.TaskSessionStateStarting {
						sess.State = models.TaskSessionStateWaitingForInput
						sess.UpdatedAt = time.Now().UTC()
						_ = repo.UpdateTaskSession(context.Background(), sess)
						return
					}
					time.Sleep(time.Millisecond)
				}
			}(req.SessionID)
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-swept-resume"}, nil
		},
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateInProgress}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	status, err := svc.GetTaskSessionStatus(ctx, "task1", "session1")
	if err != nil || !status.NeedsResume || !status.IsResumable {
		t.Fatalf("status after sweep = %+v, err=%v, want focus recovery", status, err)
	}
	done := make(chan error, 1)
	go func() {
		_, resumeErr := svc.ResumeTaskSession(ctx, "task1", "session1")
		done <- resumeErr
	}()
	select {
	case <-checked:
	case <-time.After(3 * time.Second):
		t.Fatal("ResumeTaskSession did not reach prompt readiness")
	}
	close(ready)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ResumeTaskSession after sweep: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ResumeTaskSession did not complete")
	}
}

func TestResumeTaskSession_ReapsPromptDeadExecutionAndRelaunches(t *testing.T) {
	oldReadyTimeout := agentPromptReadyTimeout
	oldReadyInterval := agentPromptReadyInterval
	agentPromptReadyTimeout = 20 * time.Millisecond
	agentPromptReadyInterval = time.Millisecond
	t.Cleanup(func() {
		agentPromptReadyTimeout = oldReadyTimeout
		agentPromptReadyInterval = oldReadyInterval
	})

	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               "er1",
		SessionID:        "session1",
		TaskID:           "task1",
		AgentExecutionID: "exec-zombie",
		Status:           "running",
		Resumable:        true,
		ResumeToken:      "resume-token-123",
		CreatedAt:        now,
		UpdatedAt:        now,
	}); err != nil {
		t.Fatalf("failed to seed executor running: %v", err)
	}

	var zombieRunning atomic.Bool
	zombieRunning.Store(true)
	var replacementReady atomic.Bool
	var launchCalls atomic.Int32
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentRunningFn: func(_ context.Context, _ string) bool {
			return zombieRunning.Load()
		},
		isAgentReadyFn: func(_ context.Context, _ string) bool {
			return replacementReady.Load()
		},
		stopAgentWithReasonFunc: func(_ context.Context, _ string, _ string, _ bool) error {
			zombieRunning.Store(false)
			return nil
		},
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launchCalls.Add(1)
			if req.ACPSessionID != "resume-token-123" {
				t.Errorf("expected preserved resume token, got %q", req.ACPSessionID)
			}
			go func(sessID string) {
				tick := time.NewTicker(5 * time.Millisecond)
				defer tick.Stop()
				timeout := time.After(5 * time.Second)
				for {
					select {
					case <-tick.C:
						sess, err := repo.GetTaskSession(context.Background(), sessID)
						if err == nil && sess != nil && sess.State == models.TaskSessionStateStarting {
							sess.State = models.TaskSessionStateWaitingForInput
							sess.UpdatedAt = time.Now().UTC()
							_ = repo.UpdateTaskSession(context.Background(), sess)
							replacementReady.Store(true)
							return
						}
					case <-timeout:
						return
					}
				}
			}(req.SessionID)
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-replacement"}, nil
		},
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{
		ID:    "task1",
		Title: "Test Task",
		State: v1.TaskStateInProgress,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	exec, err := svc.ResumeTaskSession(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("expected prompt-dead execution to be reaped and relaunched, got: %v", err)
	}
	if exec == nil {
		t.Fatal("expected replacement execution")
	}
	if exec.AgentExecutionID != "exec-replacement" {
		t.Fatalf("expected replacement execution id, got %q", exec.AgentExecutionID)
	}
	if got := launchCalls.Load(); got != 1 {
		t.Fatalf("expected one replacement launch, got %d", got)
	}

	agentMgr.mu.Lock()
	stopCalls := append([]stopAgentCall(nil), agentMgr.stopAgentWithReasonArgs...)
	agentMgr.mu.Unlock()
	if len(stopCalls) != 1 {
		t.Fatalf("expected one zombie stop call, got %d", len(stopCalls))
	}
	if stopCalls[0].ExecutionID != "exec-zombie" || !stopCalls[0].Force {
		t.Fatalf("unexpected zombie stop call: %#v", stopCalls[0])
	}

	running, err := repo.GetExecutorRunningBySessionID(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to reload executor running row: %v", err)
	}
	if running.ResumeToken != "resume-token-123" {
		t.Fatalf("expected resume token to be preserved, got %q", running.ResumeToken)
	}
}

func TestResumeTaskSession_ReapStopFailureDoesNotFailTask(t *testing.T) {
	oldReadyTimeout := agentPromptReadyTimeout
	oldReadyInterval := agentPromptReadyInterval
	agentPromptReadyTimeout = 20 * time.Millisecond
	agentPromptReadyInterval = time.Millisecond
	t.Cleanup(func() {
		agentPromptReadyTimeout = oldReadyTimeout
		agentPromptReadyInterval = oldReadyInterval
	})

	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	now := time.Now().UTC()
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               "er1",
		SessionID:        "session1",
		TaskID:           "task1",
		AgentExecutionID: "exec-zombie",
		Status:           "running",
		Resumable:        true,
		ResumeToken:      "resume-token-123",
		CreatedAt:        now,
		UpdatedAt:        now,
	}); err != nil {
		t.Fatalf("failed to seed executor running: %v", err)
	}

	var launchCalls atomic.Int32
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentRunningFn: func(_ context.Context, _ string) bool {
			return true
		},
		isAgentReadyFn: func(_ context.Context, _ string) bool {
			return false
		},
		stopAgentWithReasonErr: errors.New("stop timeout"),
		launchAgentFunc: func(_ context.Context, _ *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launchCalls.Add(1)
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-replacement"}, nil
		},
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{
		ID:    "task1",
		Title: "Test Task",
		State: v1.TaskStateInProgress,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	exec, err := svc.ResumeTaskSession(ctx, "task1", "session1")
	if err == nil {
		t.Fatal("expected stop failure to be returned")
	}
	if exec != nil {
		t.Fatalf("expected no execution on stop failure, got %#v", exec)
	}
	if !errors.Is(err, ErrAgentNotReadyForPrompt) {
		t.Fatalf("expected prompt-not-ready error, got: %v", err)
	}
	if got := launchCalls.Load(); got != 0 {
		t.Fatalf("expected no replacement launch after failed stop, got %d", got)
	}

	refreshed, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to reload session: %v", err)
	}
	if refreshed.State == models.TaskSessionStateFailed {
		t.Fatalf("expected session to remain retryable, got state %s", refreshed.State)
	}
	if got := taskRepo.updatedStates["task1"]; got == v1.TaskStateFailed {
		t.Fatal("expected task state not to be marked failed on transient stop failure")
	}
	if got := taskRepo.stateWrites["task1"]; got != 0 {
		t.Fatalf("expected no task state writes on transient stop failure, got %d", got)
	}
}

func TestResumeTaskSession_SurvivesCallerContextCancellationDuringReadyWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentExecutionID = "exec-old-1"
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}
	seedExecutorRunning(t, repo, session.ID, session.TaskID, "exec-old-1")

	agentMgr := &mockAgentManager{
		isAgentRunning:         false,
		repoForExecutionLookup: repo,
		isAgentReadyFn: func(_ context.Context, _ string) bool {
			return true
		},
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			cancel()
			go func(sessID string) {
				tick := time.NewTicker(5 * time.Millisecond)
				defer tick.Stop()
				timeout := time.After(5 * time.Second)
				for {
					select {
					case <-tick.C:
						sess, err := repo.GetTaskSession(context.Background(), sessID)
						if err == nil && sess != nil && sess.State == models.TaskSessionStateStarting {
							sess.State = models.TaskSessionStateWaitingForInput
							sess.UpdatedAt = time.Now().UTC()
							_ = repo.UpdateTaskSession(context.Background(), sess)
							return
						}
					case <-timeout:
						return
					}
				}
			}(req.SessionID)
			return &executor.LaunchAgentResponse{AgentExecutionID: "exec-resumed-1"}, nil
		},
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{
		ID:    "task1",
		Title: "Test Task",
		State: v1.TaskStateInProgress,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	exec, err := svc.ResumeTaskSession(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("ResumeTaskSession must survive caller context cancellation mid-resume: %v", err)
	}
	if exec == nil {
		t.Fatal("ResumeTaskSession returned nil execution")
	}
	if ctx.Err() == nil {
		t.Fatal("test did not cancel the caller context")
	}
	if exec.SessionState != v1.TaskSessionStateWaitingForInput {
		t.Fatalf("expected WAITING_FOR_INPUT response state, got %s", exec.SessionState)
	}
}

func TestResumeTaskSession_AlreadyRunningReadyWaitSurvivesCancelledCallerContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)

	session, err := repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	session.AgentExecutionID = "exec-old-1"
	session.AgentProfileID = "profile1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}
	seedExecutorRunning(t, repo, session.ID, session.TaskID, "exec-old-1")

	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentRunningFn: func(_ context.Context, _ string) bool {
			cancel()
			return true
		},
		isAgentReadyFn: func(_ context.Context, _ string) bool {
			return true
		},
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{
		ID:    "task1",
		Title: "Test Task",
		State: v1.TaskStateInProgress,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	exec, err := svc.ResumeTaskSession(ctx, "task1", "session1")
	if err != nil {
		t.Fatalf("already-running resume must survive caller context cancellation: %v", err)
	}
	if exec == nil {
		t.Fatal("ResumeTaskSession returned nil execution")
	}
	if ctx.Err() == nil {
		t.Fatal("test did not cancel the caller context")
	}
	if exec.SessionState != v1.TaskSessionStateWaitingForInput {
		t.Fatalf("expected WAITING_FOR_INPUT response state, got %s", exec.SessionState)
	}
}

func TestStartupRoundRetainedExecution(t *testing.T) {
	for _, native := range []string{"original", "different", ""} {
		t.Run("live-"+native, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
			session, err := repo.GetTaskSession(ctx, "session1")
			if err != nil {
				t.Fatal(err)
			}
			session.AgentProfileID = "profile1"
			session.AgentExecutionID = "exec-old-1"
			if err := repo.UpdateTaskSession(ctx, session); err != nil {
				t.Fatal(err)
			}
			seedExecutorRunning(t, repo, "session1", "task1", "exec-old-1")
			mgr := &mockAgentManager{
				repoForExecutionLookup:        repo,
				isAgentRunningFn:              func(context.Context, string) bool { return true },
				isAgentReadyFn:                func(context.Context, string) bool { return true },
				getACPSessionIDForSessionFunc: func(string) (string, bool) { return native, native != "" },
				launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
					t.Fatal("launched a second agent")
					return nil, nil
				},
			}
			taskRepo := newMockTaskRepo()
			taskRepo.tasks["task1"] = &v1.Task{ID: "task1", Title: "Test Task", State: v1.TaskStateInProgress}
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, mgr)
			svc.executor = withTestCapabilities(executor.NewExecutor(mgr, repo, testLogger(), executor.ExecutorConfig{}))
			round := &startupRecoveryRound{taskID: "task1", sessionID: "session1", nativeID: "original"}
			round.ordinal.Add(1)
			ctx = context.WithValue(ctx, startupRoundKey{}, round)
			exec, err := svc.ResumeTaskSessionWithOptions(ctx, "task1", "session1", executor.ResumeOptions{
				RequiredNativeConversationID:   round.nativeID,
				NoInitialPrompt:                true,
				SuppressInitialMessageBackfill: true,
			})
			if native != "original" {
				if !errors.Is(err, executor.ErrExecutionAlreadyRunning) || exec != nil {
					t.Fatalf("unverified execution adopted: %+v, %v", exec, err)
				}
				return
			}
			if err != nil || exec == nil || exec.SessionState != v1.TaskSessionStateWaitingForInput {
				t.Fatalf("retained execution was not reused: %+v, %v", exec, err)
			}
		})
	}
}
