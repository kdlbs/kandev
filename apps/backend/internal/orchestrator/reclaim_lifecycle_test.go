package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

// inactiveTurnService reports no active turn for any session, satisfying the
// idle-reclaim precondition that no in-flight turn is bound to the session.
// Only GetActiveTurn is exercised by the reclaim primitive; other methods
// panic so a test that grows new behavior fails loudly.
type inactiveTurnService struct{}

func (*inactiveTurnService) GetActiveTurn(_ context.Context, _ string) (*models.Turn, error) {
	return nil, nil
}
func (*inactiveTurnService) StartTurn(context.Context, string) (*models.Turn, error) {
	panic("inactiveTurnService: StartTurn should not be called by reclaim tests")
}
func (*inactiveTurnService) ReserveTurn(context.Context, string, *models.PromptDispatchRecovery) (*models.Turn, error) {
	panic("inactiveTurnService: ReserveTurn should not be called by reclaim tests")
}
func (*inactiveTurnService) MarkReservedTurnDispatchAttempted(context.Context, *models.Turn) error {
	panic("inactiveTurnService: MarkReservedTurnDispatchAttempted should not be called by reclaim tests")
}
func (*inactiveTurnService) PublishReservedTurn(context.Context, *models.Turn) error {
	panic("inactiveTurnService: PublishReservedTurn should not be called by reclaim tests")
}
func (*inactiveTurnService) RollbackReservedTurn(context.Context, string, string) (bool, error) {
	panic("inactiveTurnService: RollbackReservedTurn should not be called by reclaim tests")
}
func (*inactiveTurnService) ReconcileUnpublishedPromptTurns(context.Context) (int, error) {
	return 0, nil
}
func (*inactiveTurnService) CompleteTurn(context.Context, string) error {
	panic("inactiveTurnService: CompleteTurn should not be called by reclaim tests")
}
func (*inactiveTurnService) GetTurn(context.Context, string) (*models.Turn, error) {
	panic("inactiveTurnService: GetTurn should not be called by reclaim tests")
}
func (*inactiveTurnService) UpdateTurn(context.Context, *models.Turn) error {
	panic("inactiveTurnService: UpdateTurn should not be called by reclaim tests")
}
func (*inactiveTurnService) PatchTurnMetadata(context.Context, string, string, map[string]interface{}) error {
	panic("inactiveTurnService: PatchTurnMetadata should not be called by reclaim tests")
}
func (*inactiveTurnService) AbandonOpenTurns(context.Context, string) error {
	return nil
}

type activeLSPLeaseForTest struct {
	mu               sync.Mutex
	sessionID        string
	executionID      string
	checks           int
	executionChecks  int
	executionCheck   chan struct{}
	stoppedExecution []string
}

func (lease *activeLSPLeaseForTest) HasActiveLSPLease(sessionID string) bool {
	lease.mu.Lock()
	lease.checks++
	lease.mu.Unlock()
	return sessionID == lease.sessionID
}
func (lease *activeLSPLeaseForTest) HasActiveLSPLeaseForExecution(executionID string) bool {
	lease.mu.Lock()
	lease.executionChecks++
	lease.mu.Unlock()
	if lease.executionCheck != nil {
		select {
		case lease.executionCheck <- struct{}{}:
		default:
		}
	}
	return executionID == lease.executionID
}
func (*activeLSPLeaseForTest) StopLSPLeasesForSession(string) {}
func (*activeLSPLeaseForTest) StopLSPLeasesForTask(string)    {}
func (lease *activeLSPLeaseForTest) StopLSPLeasesForExecution(executionID string) {
	lease.mu.Lock()
	lease.stoppedExecution = append(lease.stoppedExecution, executionID)
	lease.mu.Unlock()
}

// TestClassifyIdleReclaimDisposition is the single decision-matrix test for
// the idle-reclaim predicate. Each case names the (state, runtime-live,
// active-turn, resume-token, row-status) tuple the primitive sees and the
// disposition it must return; a case holds a resume token unless
// noResumeToken is set. Fail-closed means every uncertain input is a
// Skipped* disposition.
func TestClassifyIdleReclaimDisposition(t *testing.T) {
	tests := []struct {
		name          string
		state         models.TaskSessionState
		agentRunning  bool
		hasActiveTurn bool
		noResumeToken bool
		rowStatus     string
		want          idleReclaimDisposition
	}{
		{
			name:          "waiting_for_input, no live runtime, no active turn reclaims",
			state:         models.TaskSessionStateWaitingForInput,
			agentRunning:  false,
			hasActiveTurn: false,
			want:          idleReclaimDispositionReclaimed,
		},
		{
			name:          "idle office state, no live runtime, no active turn reclaims",
			state:         models.TaskSessionStateIdle,
			agentRunning:  false,
			hasActiveTurn: false,
			want:          idleReclaimDispositionReclaimed,
		},
		{
			name:          "running session is never reclaimed",
			state:         models.TaskSessionStateRunning,
			agentRunning:  false,
			hasActiveTurn: false,
			want:          idleReclaimDispositionSkippedState,
		},
		{
			name:          "starting session is never reclaimed",
			state:         models.TaskSessionStateStarting,
			agentRunning:  false,
			hasActiveTurn: false,
			want:          idleReclaimDispositionSkippedState,
		},
		{
			name:          "completed session with no live runtime reclaims",
			state:         models.TaskSessionStateCompleted,
			agentRunning:  false,
			hasActiveTurn: false,
			want:          idleReclaimDispositionReclaimed,
		},
		{
			name:          "failed session without an active turn reclaims",
			state:         models.TaskSessionStateFailed,
			agentRunning:  false,
			hasActiveTurn: false,
			want:          idleReclaimDispositionReclaimed,
		},
		{
			name:          "live runtime blocks reclaim",
			state:         models.TaskSessionStateWaitingForInput,
			agentRunning:  true,
			hasActiveTurn: false,
			want:          idleReclaimDispositionSkippedLive,
		},
		{
			name:          "active turn blocks reclaim",
			state:         models.TaskSessionStateWaitingForInput,
			agentRunning:  false,
			hasActiveTurn: true,
			want:          idleReclaimDispositionSkippedTurn,
		},
		{
			name:          "prepared waiting_for_input row without resume token is never reclaimed",
			state:         models.TaskSessionStateWaitingForInput,
			noResumeToken: true,
			rowStatus:     models.ExecutorRunningStatusPrepared,
			want:          idleReclaimDispositionSkippedNoToken,
		},
		{
			name:          "ready idle office row without resume token is never reclaimed",
			state:         models.TaskSessionStateIdle,
			noResumeToken: true,
			rowStatus:     models.ExecutorRunningStatusReady,
			want:          idleReclaimDispositionSkippedNoToken,
		},
		{
			name:          "running waiting_for_input row without resume token reclaims",
			state:         models.TaskSessionStateWaitingForInput,
			noResumeToken: true,
			rowStatus:     models.ExecutorRunningStatusRunning,
			want:          idleReclaimDispositionReclaimed,
		},
		{
			name:          "completed session without resume token reclaims",
			state:         models.TaskSessionStateCompleted,
			noResumeToken: true,
			rowStatus:     models.ExecutorRunningStatusReady,
			want:          idleReclaimDispositionReclaimed,
		},
		{
			name:          "live runtime is reported before a missing resume token",
			state:         models.TaskSessionStateWaitingForInput,
			agentRunning:  true,
			noResumeToken: true,
			rowStatus:     models.ExecutorRunningStatusPrepared,
			want:          idleReclaimDispositionSkippedLive,
		},
		{
			name:          "running session without resume token is skipped by state",
			state:         models.TaskSessionStateRunning,
			noResumeToken: true,
			rowStatus:     models.ExecutorRunningStatusRunning,
			want:          idleReclaimDispositionSkippedState,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyIdleReclaim(tt.state, tt.agentRunning, tt.hasActiveTurn, !tt.noResumeToken, tt.rowStatus)
			if got != tt.want {
				t.Fatalf("disposition = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestReclaimIdleSessionReleasesRuntimeAndPreservesRow asserts the happy
// path: an idle-yet-resumable session with no live runtime and no active
// turn gets its provider runtime released and its executors_running row
// repaired (status=stopped, local_pid=0) while the resume_token and
// worktree_path are preserved verbatim.
func TestReclaimIdleSessionReleasesRuntimeAndPreservesRow(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()
	seedTaskAndSession(t, repo, "taskIdle", "sessionIdle", models.TaskSessionStateWaitingForInput)
	const token = "resume-token-keep"
	const worktree = "/worktrees/keep"
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               "sessionIdle",
		SessionID:        "sessionIdle",
		TaskID:           "taskIdle",
		AgentExecutionID: "exec-idle",
		ResumeToken:      token,
		WorktreePath:     worktree,
		Runtime:          agentruntime.RuntimeStandalone,
		Status:           models.ExecutorRunningStatusRunning,
		LocalPID:         4242,
		CreatedAt:        now,
		UpdatedAt:        now,
	}); err != nil {
		t.Fatalf("upsert idle row: %v", err)
	}

	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{
		isAgentRunning: false,
		rowLivenessFn: func(*models.ExecutorRunning) models.ProcessLiveness {
			return models.ProcessLivenessDead
		},
	})
	svc.turnService = &inactiveTurnService{}

	if err := svc.reclaimIdleSession(ctx, "sessionIdle"); err != nil {
		t.Fatalf("reclaimIdleSession: %v", err)
	}

	row, err := repo.GetExecutorRunningBySessionID(ctx, "sessionIdle")
	if err != nil {
		t.Fatalf("row missing after reclaim: %v", err)
	}
	if row.Status != models.ExecutorRunningStatusStopped {
		t.Fatalf("status = %q, want %q", row.Status, models.ExecutorRunningStatusStopped)
	}
	if row.LocalPID != 0 {
		t.Fatalf("LocalPID = %d, want 0", row.LocalPID)
	}
	if row.ResumeToken != token {
		t.Fatalf("ResumeToken lost during reclaim: got %q, want %q", row.ResumeToken, token)
	}
	if row.WorktreePath != worktree {
		t.Fatalf("WorktreePath lost during reclaim: got %q, want %q", row.WorktreePath, worktree)
	}
}

func TestReclaimIdleSessionKeepsExecutionWithActiveLSPLease(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()
	seedTaskAndSession(t, repo, "taskLSP", "sessionLSP", models.TaskSessionStateWaitingForInput)
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "sessionLSP", SessionID: "sessionLSP", TaskID: "taskLSP",
		AgentExecutionID: "exec-lsp", ResumeToken: "resume-keep",
		Runtime: agentruntime.RuntimeStandalone, Status: models.ExecutorRunningStatusRunning,
		LocalPID: 4242, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("upsert LSP-pinned row: %v", err)
	}
	manager := newReclaimTrackingAgentManager(&mockAgentManager{
		isAgentRunning: false,
		rowLivenessFn: func(*models.ExecutorRunning) models.ProcessLiveness {
			return models.ProcessLivenessDead
		},
	})
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.turnService = &inactiveTurnService{}
	pin := &activeLSPLeaseForTest{sessionID: "sessionLSP"}
	svc.SetLSPLeaseLifecycle(pin)

	if err := svc.reclaimIdleSession(ctx, "sessionLSP"); err != nil {
		t.Fatalf("reclaimIdleSession: %v", err)
	}
	if pin.checks != 1 {
		t.Fatalf("lease liveness checks = %d, want early skip after one check", pin.checks)
	}
	if manager.callCount() != 0 {
		t.Fatalf("stale execution cleanup calls = %v, want none while lease is active", manager.callsSnapshot())
	}
	row, err := repo.GetExecutorRunningBySessionID(ctx, "sessionLSP")
	if err != nil {
		t.Fatalf("load execution row: %v", err)
	}
	if row.Status != models.ExecutorRunningStatusRunning || row.LocalPID != 4242 {
		t.Fatalf("active LSP lease changed execution row: status=%q pid=%d", row.Status, row.LocalPID)
	}
}

// TestReclaimIdleSessionRefusesLiveRuntime proves the fail-closed guard:
// a session whose IsAgentRunningForSession returns true is never touched
// even when the session is in an idle state. The row keeps its running
// status and LocalPID; nothing is killed.
func TestReclaimIdleSessionRefusesLiveRuntime(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()
	seedTaskAndSession(t, repo, "taskLive", "sessionLive", models.TaskSessionStateWaitingForInput)
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "sessionLive", SessionID: "sessionLive", TaskID: "taskLive",
		AgentExecutionID: "exec-live", ResumeToken: "rt-keep",
		Runtime: agentruntime.RuntimeStandalone, Status: models.ExecutorRunningStatusRunning,
		LocalPID: 7777, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("upsert live row: %v", err)
	}

	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{
		isAgentRunning: true, // critical: the agent is still alive
		rowLivenessFn: func(*models.ExecutorRunning) models.ProcessLiveness {
			return models.ProcessLivenessAlive
		},
	})
	svc.turnService = &inactiveTurnService{}

	if err := svc.reclaimIdleSession(ctx, "sessionLive"); err != nil {
		t.Fatalf("reclaimIdleSession: %v", err)
	}

	row, err := repo.GetExecutorRunningBySessionID(ctx, "sessionLive")
	if err != nil {
		t.Fatalf("row missing after reclaim: %v", err)
	}
	if row.Status != models.ExecutorRunningStatusRunning {
		t.Fatalf("live session must not be stopped; status = %q", row.Status)
	}
	if row.LocalPID != 7777 {
		t.Fatalf("live session must not lose its PID; LocalPID = %d", row.LocalPID)
	}
}

type failingAgentLivenessProbe struct {
	*mockAgentManager
}

func (m *failingAgentLivenessProbe) ProbeAgentRunningForSession(context.Context, string) (bool, error) {
	return false, errors.New("agent status unavailable")
}

func TestReclaimIdleSessionFailsClosedOnLivenessProbeError(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()
	seedTaskAndSession(t, repo, "task-probe", "session-probe", models.TaskSessionStateWaitingForInput)
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "session-probe", SessionID: "session-probe", TaskID: "task-probe",
		AgentExecutionID: "exec-probe", Runtime: agentruntime.RuntimeStandalone,
		Status: models.ExecutorRunningStatusRunning, LocalPID: 99,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("upsert probe row: %v", err)
	}

	base := &mockAgentManager{isAgentRunning: false}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &failingAgentLivenessProbe{mockAgentManager: base})
	svc.turnService = &inactiveTurnService{}

	if err := svc.reclaimIdleSession(ctx, "session-probe"); err != nil {
		t.Fatalf("reclaimIdleSession: %v", err)
	}
	row, err := repo.GetExecutorRunningBySessionID(ctx, "session-probe")
	if err != nil {
		t.Fatalf("row missing after uncertain probe: %v", err)
	}
	if row.Status != models.ExecutorRunningStatusRunning || row.LocalPID != 99 {
		t.Fatalf("uncertain liveness must leave row untouched, got status=%q pid=%d", row.Status, row.LocalPID)
	}
}

// TestReclaimIdleSessionRefusesWrongState proves active RUNNING and STARTING
// sessions wait for explicit completion. Failed and Cancelled sessions use
// the terminal reclaim path, which also checks for pending session work.
func TestReclaimIdleSessionRefusesWrongState(t *testing.T) {
	tests := []struct {
		name  string
		state models.TaskSessionState
	}{
		{name: "running", state: models.TaskSessionStateRunning},
		{name: "starting", state: models.TaskSessionStateStarting},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupTestRepo(t)
			ctx := context.Background()
			now := time.Now().UTC()
			sessionID := "s-" + tt.name
			seedTaskAndSession(t, repo, "task-"+tt.name, sessionID, tt.state)
			if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
				ID: sessionID, SessionID: sessionID, TaskID: "task-" + tt.name,
				AgentExecutionID: "exec-" + tt.name,
				Runtime:          agentruntime.RuntimeStandalone,
				Status:           models.ExecutorRunningStatusRunning,
				LocalPID:         1234,
				CreatedAt:        now, UpdatedAt: now,
			}); err != nil {
				t.Fatalf("upsert: %v", err)
			}

			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{
				isAgentRunning: false,
			})
			svc.turnService = &inactiveTurnService{}

			if err := svc.reclaimIdleSession(ctx, sessionID); err != nil &&
				!errors.Is(err, context.Canceled) {
				t.Fatalf("reclaimIdleSession: %v", err)
			}

			row, err := repo.GetExecutorRunningBySessionID(ctx, sessionID)
			if err != nil {
				t.Fatalf("row missing after reclaim: %v", err)
			}
			if row.Status != models.ExecutorRunningStatusRunning {
				t.Fatalf("%s session must not be reclaimed; status = %q", tt.state, row.Status)
			}
		})
	}
}

// TestReclaimIdleSessionMissingRowIsNoOp ensures the primitive is
// idempotent and safe to call when the executor row has already been
// pruned (e.g. by startup reconciliation).
func TestReclaimIdleSessionMissingRowIsNoOp(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	seedTaskAndSession(t, repo, "taskGone", "sessionGone", models.TaskSessionStateWaitingForInput)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{
		isAgentRunning: false,
	})
	svc.turnService = &inactiveTurnService{}

	if err := svc.reclaimIdleSession(ctx, "sessionGone"); err != nil {
		t.Fatalf("reclaimIdleSession with missing row: %v", err)
	}
}

// TestReclaimIdleSessionEmptySessionID is the trivial early return: an
// empty session ID never touches the database or the runtime.
type pendingRemoteReclaimManager struct {
	*mockAgentManager
	cleanupCalls int
	cleanup      func(sessionID, executionID string) (bool, error)
}

func (m *pendingRemoteReclaimManager) CleanupStaleExecutionBySessionIDIfCurrent(
	ctx context.Context,
	sessionID, expectedExecutionID string,
	updatedAt time.Time,
) error {
	_, err := m.CleanupStaleExecutionBySessionIDIfCurrentResult(ctx, sessionID, expectedExecutionID, updatedAt)
	return err
}

func (m *pendingRemoteReclaimManager) CleanupStaleExecutionBySessionIDIfCurrentResult(
	_ context.Context,
	sessionID, expectedExecutionID string,
	_ time.Time,
) (bool, error) {
	m.cleanupCalls++
	if m.cleanup != nil {
		return m.cleanup(sessionID, expectedExecutionID)
	}
	return true, nil
}

func TestRemotePendingReclaim(t *testing.T) {
	for _, tc := range []struct {
		name       string
		checker    func(call int) bool
		wantProbe  int
		wantClean  int
		wantStatus string
	}{
		{
			name: "pending exact owner skips probe and cleanup",
			checker: func(int) bool {
				return true
			},
			wantStatus: models.ExecutorRunningStatusRunning,
		},
		{
			name: "pending appears before conditional cleanup write",
			checker: func(call int) bool {
				return call >= 2
			},
			wantProbe:  1,
			wantStatus: models.ExecutorRunningStatusRunning,
		},
		{
			name: "pending appears after cleanup prevents row repair and settlement",
			checker: func(call int) bool {
				return call >= 3
			},
			wantProbe:  1,
			wantClean:  1,
			wantStatus: models.ExecutorRunningStatusRunning,
		},
		{
			name: "cleared owner reclaims normally",
			checker: func(int) bool {
				return false
			},
			wantProbe:  1,
			wantClean:  1,
			wantStatus: models.ExecutorRunningStatusStopped,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := setupTestRepo(t)
			ctx := context.Background()
			now := time.Now().UTC()
			seedTaskAndSession(t, repo, "task-remote-reclaim", "session-remote-reclaim", models.TaskSessionStateWaitingForInput)
			if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
				ID: "session-remote-reclaim", SessionID: "session-remote-reclaim", TaskID: "task-remote-reclaim",
				AgentExecutionID: "exec-remote-reclaim", ResumeToken: "keep-remote-token",
				WorktreePath: "/worktrees/remote-keep", Runtime: agentruntime.RuntimeSSH,
				Status: models.ExecutorRunningStatusRunning, CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatalf("upsert remote row: %v", err)
			}
			probes := 0
			manager := &pendingRemoteReclaimManager{
				mockAgentManager: &mockAgentManager{
					isAgentRunningFn: func(context.Context, string) bool {
						probes++
						return false
					},
					rowLivenessFn: func(*models.ExecutorRunning) models.ProcessLiveness {
						return models.ProcessLivenessDead
					},
				},
			}
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
			svc.turnService = &inactiveTurnService{}
			checks := 0
			svc.SetPendingRemoteRecoveryChecker(func(sessionID, executionID string) bool {
				checks++
				if sessionID != "session-remote-reclaim" || executionID != "exec-remote-reclaim" {
					t.Errorf("pending owner check = %q/%q, want exact owner", sessionID, executionID)
				}
				return tc.checker(checks)
			})

			if err := svc.reclaimIdleSession(ctx, "session-remote-reclaim"); err != nil {
				t.Fatalf("reclaimIdleSession: %v", err)
			}
			if probes != tc.wantProbe {
				t.Fatalf("liveness probes = %d, want %d", probes, tc.wantProbe)
			}
			if manager.cleanupCalls != tc.wantClean {
				t.Fatalf("cleanup calls = %d, want %d", manager.cleanupCalls, tc.wantClean)
			}
			row, err := repo.GetExecutorRunningBySessionID(ctx, "session-remote-reclaim")
			if err != nil {
				t.Fatalf("load row after reclaim: %v", err)
			}
			if row.Status != tc.wantStatus {
				t.Fatalf("row status = %q, want %q", row.Status, tc.wantStatus)
			}
			if row.ResumeToken != "keep-remote-token" || row.WorktreePath != "/worktrees/remote-keep" {
				t.Fatalf("row lost retained identity: token=%q worktree=%q", row.ResumeToken, row.WorktreePath)
			}
			if row.AgentExecutionID != "exec-remote-reclaim" {
				t.Fatalf("row execution identity changed to %q", row.AgentExecutionID)
			}
		})
	}
}

func TestReclaimIdleSessionEmptySessionID(t *testing.T) {
	repo := setupTestRepo(t)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	if err := svc.reclaimIdleSession(context.Background(), ""); err != nil {
		t.Fatalf("reclaimIdleSession with empty id: %v", err)
	}
}
