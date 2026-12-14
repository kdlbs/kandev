package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// seedOfficeSession creates a task tagged as office (project_id set) with a
// session that carries the agent_profile_id pair. Used by handleOfficeTurnComplete
// tests below. When agentExecutionID is non-empty, an executors_running row is
// also seeded — agent_execution_id no longer lives on task_sessions; runtime
// reads it from the executors_running JOIN.
func seedOfficeSession(t *testing.T, repo officeSeedRepo, taskID, sessionID, agentExecutionID string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-office", Name: "Office", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-office", WorkspaceID: "ws-office", Name: "Office WF", CreatedAt: now, UpdatedAt: now}); err != nil {
		_ = err
	}
	// ADR 0005 Wave F — assignee is now a runner participant keyed by
	// (workflow_step_id, task_id). Seed a step so the runner write
	// during CreateTask lands.
	stepID := "wfs-" + taskID
	if err := seedWorkflowStep(t, repo, stepID); err != nil {
		t.Fatalf("seed workflow step: %v", err)
	}
	task := &models.Task{
		ID:                     taskID,
		WorkspaceID:            "ws-office",
		WorkflowID:             "wf-office",
		WorkflowStepID:         stepID,
		Title:                  "Office task",
		State:                  v1.TaskStateInProgress,
		ProjectID:              "project-office",
		AssigneeAgentProfileID: "agent-1", // selects the per-(task, agent) session
		CreatedAt:              now,
		UpdatedAt:              now,
	}
	if err := repo.CreateTask(ctx, task); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	session := &models.TaskSession{
		ID:               sessionID,
		TaskID:           taskID,
		AgentProfileID:   "agent-1",
		AgentExecutionID: agentExecutionID,
		State:            models.TaskSessionStateRunning,
		StartedAt:        now,
		UpdatedAt:        now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if agentExecutionID != "" {
		if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
			ID:               sessionID,
			SessionID:        sessionID,
			TaskID:           taskID,
			AgentExecutionID: agentExecutionID,
			Status:           "ready",
		}); err != nil {
			t.Fatalf("seed executors_running: %v", err)
		}
	}
}

func TestHandleOfficeTurnCompleteUsesCanonicalOfficeProjection(t *testing.T) {
	tests := []struct {
		name         string
		isFromOffice bool
		assignee     string
		wantHandled  bool
	}{
		{name: "unassigned Office task", isFromOffice: true, wantHandled: true},
		{name: "assigned Kanban task", assignee: "assigned-agent", wantHandled: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedOfficeSession(t, repo, "t1", "s1", "")
			mgr := &mockAgentManager{}
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), mgr)
			svc.repo = ownershipOverrideRepo{
				sessionExecutorStore: repo,
				tasks: map[string]*models.Task{"t1": {
					ID: "t1", IsFromOffice: tt.isFromOffice, AssigneeAgentProfileID: tt.assignee,
				}},
			}
			session, err := repo.GetTaskSession(ctx, "s1")
			if err != nil {
				t.Fatalf("get session: %v", err)
			}

			handled := svc.handleOfficeTurnComplete(ctx, "t1", "s1", session, "", "")
			if handled != tt.wantHandled {
				t.Fatalf("handled = %v, want %v", handled, tt.wantHandled)
			}
		})
	}
}

// officeSeedRepo is the minimal subset of repo methods seedOfficeSession needs.
// Implemented by *sqliterepo.Repository (via setupTestRepo) without requiring
// the whole sessionExecutorStore.
type officeSeedRepo interface {
	CreateWorkspace(ctx context.Context, ws *models.Workspace) error
	CreateWorkflow(ctx context.Context, wf *models.Workflow) error
	CreateTask(ctx context.Context, t *models.Task) error
	CreateTaskSession(ctx context.Context, s *models.TaskSession) error
	UpsertExecutorRunning(ctx context.Context, er *models.ExecutorRunning) error
	DB() *sql.DB
}

// seedWorkflowStep inserts a stub workflow_steps row so a CreateTask
// call can attach a runner participant keyed by (step_id, task_id).
// ADR 0005 Wave F: assignee lives in workflow_step_participants and
// requires a real step row to satisfy the natural key.
func seedWorkflowStep(_ *testing.T, repo officeSeedRepo, stepID string) error {
	_, err := repo.DB().Exec(`INSERT INTO workflow_steps (id, workflow_id, name, position, agent_profile_id, created_at, updated_at)
		VALUES (?, '', '', 0, '', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, stepID)
	return err
}

func TestHandleOfficeTurnComplete_SetsIdleAndStopsAgent(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedOfficeSession(t, repo, "t-office", "s-office", "exec-42")
	mgr := &mockAgentManager{}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), mgr)
	eb := &mockEventBus{}
	svc.eventBus = eb
	mgr.stopAgentFunc = func(context.Context, string, bool) error {
		assertOfficeTurnSettlementCount(t, eb, 0)
		return nil
	}

	session, err := repo.GetTaskSession(ctx, "s-office")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	handled := svc.handleOfficeTurnComplete(ctx, "t-office", "s-office", session, "", "")
	if !handled {
		t.Fatal("expected office turn complete to claim the event")
	}

	got, err := repo.GetTaskSession(ctx, "s-office")
	if err != nil {
		t.Fatalf("re-read session: %v", err)
	}
	if got.State != models.TaskSessionStateIdle {
		t.Errorf("state: got %q want IDLE", got.State)
	}

	if len(mgr.stopAgentArgs) != 1 {
		t.Fatalf("expected 1 StopAgent call, got %d", len(mgr.stopAgentArgs))
	}
	if mgr.stopAgentArgs[0].ExecutionID != "exec-42" {
		t.Errorf("StopAgent execution_id: got %q want exec-42", mgr.stopAgentArgs[0].ExecutionID)
	}
	assertOfficeTurnSettlementCount(t, eb, 1)
}

// TestHandleOfficeTurnComplete_KanbanFallthrough verifies kanban / quick-chat
// sessions (no agent_profile_id) are NOT claimed and StopAgent is not called.
func TestHandleOfficeTurnComplete_KanbanFallthrough(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-kanban", "sess-kanban", "step1")
	mgr := &mockAgentManager{}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), mgr)

	session, _ := repo.GetTaskSession(ctx, "sess-kanban")
	handled := svc.handleOfficeTurnComplete(ctx, "task-kanban", "sess-kanban", session, "", "")
	if handled {
		t.Error("kanban session should not be claimed by office turn-complete")
	}
	if len(mgr.stopAgentArgs) != 0 {
		t.Errorf("expected no StopAgent calls, got %d", len(mgr.stopAgentArgs))
	}
}

// TestHandleOfficeTurnComplete_StopAgentFailureStillIdle confirms a StopAgent
// error doesn't propagate or block the IDLE state flip.
func TestHandleOfficeTurnComplete_StopAgentFailureStillIdle(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedOfficeSession(t, repo, "t-stop-fail", "s-stop-fail", "exec-99")
	mgr := &mockAgentManager{stopAgentErr: errors.New("teardown failed")}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), mgr)
	eb := &mockEventBus{}
	svc.eventBus = eb

	session, _ := repo.GetTaskSession(ctx, "s-stop-fail")
	if !svc.handleOfficeTurnComplete(ctx, "t-stop-fail", "s-stop-fail", session, "", "") {
		t.Fatal("expected handler to claim the event")
	}

	got, _ := repo.GetTaskSession(ctx, "s-stop-fail")
	if got.State != models.TaskSessionStateIdle {
		t.Errorf("state still expected IDLE despite StopAgent failure, got %q", got.State)
	}
	if len(mgr.stopAgentArgs) != 1 {
		t.Errorf("StopAgent should have been called once, got %d", len(mgr.stopAgentArgs))
	}
	assertOfficeTurnSettlementCount(t, eb, 0)
}

// TestHandleOfficeTurnComplete_NoExecutionStillIdle ensures that an office
// session with no AgentExecutionID (e.g. crash-recovered row) still goes IDLE
// without panicking — StopAgent is simply skipped.
func TestHandleOfficeTurnComplete_NoExecutionStillIdle(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedOfficeSession(t, repo, "t-no-exec", "s-no-exec", "" /* no exec id */)
	mgr := &mockAgentManager{}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), mgr)
	eb := &mockEventBus{}
	svc.eventBus = eb

	session, _ := repo.GetTaskSession(ctx, "s-no-exec")
	svc.handleOfficeTurnComplete(ctx, "t-no-exec", "s-no-exec", session, "", "")

	got, _ := repo.GetTaskSession(ctx, "s-no-exec")
	if got.State != models.TaskSessionStateIdle {
		t.Errorf("state: got %q want IDLE", got.State)
	}
	if len(mgr.stopAgentArgs) != 0 {
		t.Errorf("expected no StopAgent (no execution_id), got %d", len(mgr.stopAgentArgs))
	}
	assertOfficeTurnSettlementCount(t, eb, 1)
}

// Pins the cancel-on-office fix: handler returns false on stop_reason="cancelled" and skips StopAgent.
func TestHandleOfficeTurnComplete_CancelStopReasonSkipsIdleAndTeardown(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedOfficeSession(t, repo, "t-cancel", "s-cancel", "exec-cancel")
	mgr := &mockAgentManager{}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), mgr)
	eb := &mockEventBus{}
	svc.eventBus = eb

	session, err := repo.GetTaskSession(ctx, "s-cancel")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}

	handled := svc.handleOfficeTurnComplete(ctx, "t-cancel", "s-cancel", session, "cancelled", "")
	if handled {
		t.Fatal("cancelled office turn must NOT be claimed; caller has to fall through to setSessionWaitingForInput")
	}

	got, err := repo.GetTaskSession(ctx, "s-cancel")
	if err != nil {
		t.Fatalf("re-read session: %v", err)
	}
	if got.State != models.TaskSessionStateRunning {
		t.Errorf("state must remain as seeded (RUNNING) when handler bails out; got %q", got.State)
	}
	if len(mgr.stopAgentArgs) != 0 {
		t.Errorf("StopAgent must not be called on cancelled office turn; got %d calls", len(mgr.stopAgentArgs))
	}
	assertOfficeTurnSettlementCount(t, eb, 1)
}

// Only the literal "cancelled" triggers the skip branch; all other stop_reasons still IDLE + StopAgent.
func TestHandleOfficeTurnComplete_OtherStopReasonsStillIdle(t *testing.T) {
	cases := []struct {
		name       string
		stopReason string
	}{
		{"empty", ""},
		{"end_turn", "end_turn"},
		{"error", "error"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			taskID := "t-" + tc.name
			sessionID := "s-" + tc.name
			seedOfficeSession(t, repo, taskID, sessionID, "exec-"+tc.name)
			mgr := &mockAgentManager{}
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), mgr)

			session, err := repo.GetTaskSession(ctx, sessionID)
			if err != nil {
				t.Fatalf("get session: %v", err)
			}

			if !svc.handleOfficeTurnComplete(ctx, taskID, sessionID, session, tc.stopReason, "") {
				t.Fatalf("stop_reason %q: handler must still claim non-cancelled office turn", tc.stopReason)
			}

			got, _ := repo.GetTaskSession(ctx, sessionID)
			if got.State != models.TaskSessionStateIdle {
				t.Errorf("stop_reason %q: state got %q, want IDLE", tc.stopReason, got.State)
			}
			if len(mgr.stopAgentArgs) != 1 {
				t.Errorf("stop_reason %q: expected 1 StopAgent call, got %d", tc.stopReason, len(mgr.stopAgentArgs))
			}
		})
	}
}

// A late Office teardown (it runs after the synchronous git-status capture)
// must not stop a session that was relaunched for the next run in the
// meantime: the next run reuses the live execution, and stopping it fails
// that run with "has no agentctl client". A relaunch that reuses the same live
// execution keeps the execution id and can leave the session RUNNING, so the
// completing turn id is the signal that the session moved on.
func TestHandleOfficeTurnComplete_SkipsTeardownAfterRelaunch(t *testing.T) {
	cases := []struct {
		name             string
		snapshotState    models.TaskSessionState
		currentState     models.TaskSessionState
		currentExecID    string
		completionTurnID string
		activeTurnID     string
	}{
		{"relaunched to RUNNING after the park", models.TaskSessionStateWaitingForInput, models.TaskSessionStateRunning, "exec-late", "", ""},
		{"relaunch STARTING", models.TaskSessionStateRunning, models.TaskSessionStateStarting, "exec-late", "", ""},
		{"execution replaced", models.TaskSessionStateRunning, models.TaskSessionStateWaitingForInput, "exec-next", "", ""},
		{"same execution, RUNNING snapshot, new turn", models.TaskSessionStateRunning, models.TaskSessionStateRunning, "exec-late", "turn-prev", "turn-next"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedOfficeSession(t, repo, "t-late", "s-late", "exec-late")
			mgr := &mockAgentManager{}
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), mgr)

			snapshot, err := repo.GetTaskSession(ctx, "s-late")
			if err != nil {
				t.Fatalf("get session: %v", err)
			}
			snapshot.State = tc.snapshotState

			if _, err := repo.DB().Exec(`UPDATE task_sessions SET state = ? WHERE id = ?`, string(tc.currentState), "s-late"); err != nil {
				t.Fatalf("relaunch session: %v", err)
			}
			if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
				ID: "s-late", SessionID: "s-late", TaskID: "t-late",
				AgentExecutionID: tc.currentExecID, Status: "ready",
			}); err != nil {
				t.Fatalf("update executors_running: %v", err)
			}
			if tc.activeTurnID != "" {
				svc.activeTurns.Store("s-late", tc.activeTurnID)
			}

			if !svc.handleOfficeTurnComplete(ctx, "t-late", "s-late", snapshot, "", tc.completionTurnID) {
				t.Fatal("an Office completion must stay claimed even when its teardown is skipped")
			}
			if len(mgr.stopAgentArgs) != 0 {
				t.Fatalf("late teardown stopped the relaunched execution: %+v", mgr.stopAgentArgs)
			}
			got, err := repo.GetTaskSession(ctx, "s-late")
			if err != nil {
				t.Fatalf("re-read session: %v", err)
			}
			if got.State != tc.currentState {
				t.Fatalf("state = %q, want %q (late teardown must not flip it to IDLE)", got.State, tc.currentState)
			}
		})
	}
}

func assertOfficeTurnSettlementCount(t *testing.T, eb *mockEventBus, want int) {
	t.Helper()
	count := 0
	for _, event := range eb.published() {
		if event.Subject == events.OfficeTurnSettled {
			count++
		}
	}
	if count != want {
		t.Fatalf("Office turn settlements = %d, want %d", count, want)
	}
}
