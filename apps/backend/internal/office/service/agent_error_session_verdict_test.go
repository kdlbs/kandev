package service_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/service"
	runmodels "github.com/kandev/kandev/internal/runs/models"
	"github.com/stretchr/testify/require"
)

type verdictFixture struct {
	svc     *service.Service
	eb      bus.EventBus
	starter *mockTaskStarter
}

const (
	verdictAgentID   = "agent-verdict"
	verdictTaskID    = "task-verdict"
	verdictSessionID = "session-verdict"
	verdictRunID     = "run-verdict"
)

func newVerdictFixture(t *testing.T, sessionState string) verdictFixture {
	t.Helper()
	starter := &mockTaskStarter{}
	svc := newTestService(t, service.ServiceOptions{TaskStarter: starter})
	svc.RepoForTest().ReaderDB().SetMaxOpenConns(1)
	svc.SetSyncHandlers(true)
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := svc.RegisterEventSubscribers(eb); err != nil {
		t.Fatalf("register subscribers: %v", err)
	}
	agent := &models.AgentInstance{
		ID: verdictAgentID, WorkspaceID: "ws-1", Name: "researcher",
		Role: models.AgentRoleWorker, Status: models.AgentStatusIdle,
	}
	if err := svc.CreateAgentInstance(context.Background(), agent); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	svc.ExecSQL(t, `INSERT INTO tasks (id, workspace_id, title, created_at, updated_at)
		VALUES (?, 'ws-1', 'Research', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, verdictTaskID)
	svc.ExecSQL(t, `INSERT INTO task_sessions (id, task_id, agent_profile_id, state, started_at, updated_at)
		VALUES (?, ?, ?, ?, datetime('now'), datetime('now'))`,
		verdictSessionID, verdictTaskID, verdictAgentID, sessionState)
	claimedAt := time.Now().UTC().Add(-time.Minute)
	svc.ExecSQL(t, `
		INSERT INTO runs (
			id, agent_profile_id, reason, payload, status, coalesced_count,
			context_snapshot, requested_at, claimed_at, session_id
		) VALUES (?, ?, 'task_assigned', '{"task_id":"task-verdict"}', 'claimed', 1, '{}', ?, ?, ?)
	`, verdictRunID, verdictAgentID, claimedAt, claimedAt, verdictSessionID)
	return verdictFixture{svc: svc, eb: eb, starter: starter}
}

func (f verdictFixture) publish(t *testing.T, subject string, data map[string]interface{}) {
	t.Helper()
	if err := f.eb.Publish(context.Background(), subject, bus.NewEvent(subject, "test", data)); err != nil {
		t.Fatalf("publish %s: %v", subject, err)
	}
}

func (f verdictFixture) failExecution(t *testing.T) {
	t.Helper()
	f.publish(t, events.AgentFailed, map[string]interface{}{
		"task_id":          verdictTaskID,
		"session_id":       verdictSessionID,
		"agent_profile_id": verdictAgentID,
		"error_message":    "AI_APICallError: Go usage limit exceeded",
	})
}

func (f verdictFixture) sessionState(t *testing.T, oldState, newState, errorMessage string) {
	f.sessionStateWithUpdatedAt(t, oldState, newState, errorMessage, "")
}

func (f verdictFixture) sessionStateWithUpdatedAt(
	t *testing.T, oldState, newState, errorMessage, updatedAt string,
) {
	t.Helper()
	data := map[string]interface{}{
		"task_id":          verdictTaskID,
		"session_id":       verdictSessionID,
		"old_state":        oldState,
		"new_state":        newState,
		"error_message":    errorMessage,
		"agent_profile_id": verdictAgentID,
	}
	if updatedAt != "" {
		data["updated_at"] = updatedAt
	}
	f.publish(t, events.TaskSessionStateChanged, data)
}

func (f verdictFixture) runStatus(t *testing.T) runmodels.RunStatus {
	t.Helper()
	run, err := f.svc.GetRun(context.Background(), verdictRunID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	return run.Status
}

// Shared dynamic routing can answer a provider failure by launching a
// successor in the same session. Office must not declare the run failed (and
// queue an on_agent_error replacement) before the session's verdict exists.
func TestAgentErrorSessionVerdict_SuccessorKeepsRunClaimed(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")

	f.failExecution(t)
	if got := f.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after AgentFailed = %q, want claimed while the session verdict is pending", got)
	}

	f.sessionState(t, "RUNNING", "STARTING", "")
	if got := f.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after successor launch = %q, want claimed", got)
	}

	f.sessionState(t, "STARTING", "RUNNING", "")
	f.sessionState(t, "RUNNING", "WAITING_FOR_INPUT", "")
	if got := f.runStatus(t); got != service.RunStatusFinished {
		t.Fatalf("run status after successor turn = %q, want finished by the successor", got)
	}
}

func TestAgentErrorSessionVerdict_DelayedStartingDoesNotConsumeFailure(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.failExecution(t)

	f.sessionStateWithUpdatedAt(t, "RUNNING", "STARTING", "",
		time.Now().UTC().Add(-time.Minute).Format(time.RFC3339Nano))
	f.sessionState(t, "STARTING", "FAILED", "provider failed")

	if got := f.runStatus(t); got != service.RunStatusFailed {
		t.Fatalf("run status = %q, want failed when the matching failure verdict arrives", got)
	}
}

func TestAgentErrorSessionVerdict_FailureVerdictFailsRun(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")

	f.failExecution(t)
	f.sessionState(t, "RUNNING", "FAILED", "AI_APICallError: Go usage limit exceeded")

	if got := f.runStatus(t); got != service.RunStatusFailed {
		t.Fatalf("run status = %q, want failed once the session recorded the failure", got)
	}
}

func TestAgentErrorSessionVerdict_RecordedVerdictFailsRunAtOnce(t *testing.T) {
	f := newVerdictFixture(t, "FAILED")

	f.failExecution(t)

	if got := f.runStatus(t); got != service.RunStatusFailed {
		t.Fatalf("run status = %q, want failed when the session verdict already exists", got)
	}
}

// A failure verdict written without a state event (or one missed while the
// failure was parked) is still applied by the bounded re-check.
func TestAgentErrorSessionVerdict_RecheckAppliesMissedFailureVerdict(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.svc.SetAgentErrorVerdictTimeout(20 * time.Millisecond)

	f.failExecution(t)
	f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)

	f.waitRunStatus(t, service.RunStatusFailed, time.Second)
}

// A re-check that cannot read the session is not a verdict. The parked failure
// must stay with its run and be re-checked, not applied to a session that may
// already belong to a successor.
func TestAgentErrorSessionVerdict_RecheckReadErrorKeepsPendingFailure(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.svc.SetAgentErrorVerdictTimeout(time.Hour)

	f.failExecution(t)
	f.svc.ExecSQL(t, `ALTER TABLE task_sessions RENAME TO task_sessions_unreadable`)

	f.svc.RecheckPendingAgentFailureForTest(context.Background(), verdictSessionID)
	if got := f.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after re-check read errors = %q, want claimed", got)
	}

	f.svc.ExecSQL(t, `UPDATE task_sessions_unreadable SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)
	f.svc.ExecSQL(t, `ALTER TABLE task_sessions_unreadable RENAME TO task_sessions`)

	f.svc.RecheckPendingAgentFailureForTest(context.Background(), verdictSessionID)
	if got := f.runStatus(t); got != service.RunStatusFailed {
		t.Fatalf("run status after the recorded verdict = %q, want failed", got)
	}
}

func TestAgentErrorSessionVerdict_DuplicateEventsRacingTimeoutDispatchOnce(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	disp := &fakeDispatcher{}
	f.svc.SetWorkflowEngineDispatcher(disp)
	// Drive the bounded re-check explicitly so it starts at the same barrier
	// as the duplicate events instead of racing a wall-clock timer.
	f.svc.SetAgentErrorVerdictTimeout(time.Hour)

	f.failExecution(t)
	f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'FAILED', error_message = 'provider failed' WHERE id = ?`, verdictSessionID)
	data := map[string]interface{}{
		"task_id":          verdictTaskID,
		"session_id":       verdictSessionID,
		"old_state":        "RUNNING",
		"new_state":        "FAILED",
		"error_message":    "provider failed",
		"agent_profile_id": verdictAgentID,
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- f.eb.Publish(context.Background(), events.TaskSessionStateChanged,
				bus.NewEvent(events.TaskSessionStateChanged, "test", data))
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		f.svc.RecheckPendingAgentFailureForTest(context.Background(), verdictSessionID)
	}()
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("publish state: %v", err)
		}
	}

	if got := f.runStatus(t); got != service.RunStatusFailed {
		t.Fatalf("run status = %q, want failed", got)
	}
	if calls := disp.Calls(); len(calls) != 1 {
		t.Fatalf("replacement dispatches = %d, want at most one: %#v", len(calls), calls)
	}
}

func TestAgentErrorSessionVerdict_RestartReconcilesPersistedFailure(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.failExecution(t)
	if got := f.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after deferral = %q, want claimed", got)
	}
	f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)

	restarted := service.NewService(service.ServiceOptions{
		Repo: f.svc.RepoForTest(), Logger: logger.Default(),
	})
	restarted.SetSyncHandlers(true)
	disp := &fakeDispatcher{}
	restarted.SetWorkflowEngineDispatcher(disp)
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := restarted.RegisterEventSubscribers(eb); err != nil {
		t.Fatalf("register restarted subscribers: %v", err)
	}
	if err := restarted.ReconcileAgentErrorSessionVerdicts(context.Background()); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	run, err := restarted.GetRun(context.Background(), verdictRunID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if run.Status != service.RunStatusFailed {
		t.Fatalf("run status after restart reconciliation = %q, want failed", run.Status)
	}
	if calls := disp.Calls(); len(calls) != 1 {
		t.Fatalf("replacement dispatches after restart = %d, want 1: %#v", len(calls), calls)
	}
	// Reconciliation is idempotent after the conditional terminal transition.
	if err := restarted.ReconcileAgentErrorSessionVerdicts(context.Background()); err != nil {
		t.Fatalf("second reconcile: %v", err)
	}
	if calls := disp.Calls(); len(calls) != 1 {
		t.Fatalf("replacement dispatches after second reconciliation = %d, want 1", len(calls))
	}
}

func TestAgentErrorSessionVerdict_RestartSuccessorKeepsClaim(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.failExecution(t)
	f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'RUNNING', error_message = '' WHERE id = ?`, verdictSessionID)

	restarted := service.NewService(service.ServiceOptions{
		Repo: f.svc.RepoForTest(), Logger: logger.Default(),
	})
	restarted.SetSyncHandlers(true)
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := restarted.RegisterEventSubscribers(eb); err != nil {
		t.Fatalf("register restarted subscribers: %v", err)
	}
	if err := restarted.ReconcileAgentErrorSessionVerdicts(context.Background()); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	run, err := restarted.GetRun(context.Background(), verdictRunID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if run.Status != service.RunStatusClaimed {
		t.Fatalf("run status after restart with successor = %q, want claimed", run.Status)
	}
}

func (f verdictFixture) waitRunStatus(t *testing.T, want runmodels.RunStatus, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if f.runStatus(t) == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("run status = %q, want %q within %s", f.runStatus(t), want, within)
}

func TestAgentErrorSessionVerdict_FailureReadErrorKeepsPendingForRetry(t *testing.T) {
	t.Run("restores to failure verdict", func(t *testing.T) {
		f := newVerdictFixture(t, "RUNNING")
		f.svc.SetAgentErrorVerdictTimeout(20 * time.Millisecond)
		f.svc.ExecSQL(t, `ALTER TABLE task_sessions RENAME TO task_sessions_unreadable`)

		f.failExecution(t)
		if got := f.runStatus(t); got != service.RunStatusClaimed {
			t.Fatalf("run status after failure with unreadable session = %q, want claimed", got)
		}

		f.svc.ExecSQL(t, `UPDATE task_sessions_unreadable SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)
		f.svc.ExecSQL(t, `ALTER TABLE task_sessions_unreadable RENAME TO task_sessions`)
		f.waitRunStatus(t, service.RunStatusFailed, 500*time.Millisecond)
	})

	t.Run("restores to successor state", func(t *testing.T) {
		f := newVerdictFixture(t, "RUNNING")
		f.svc.SetAgentErrorVerdictTimeout(20 * time.Millisecond)
		f.svc.ExecSQL(t, `ALTER TABLE task_sessions RENAME TO task_sessions_unreadable`)

		f.failExecution(t)
		if got := f.runStatus(t); got != service.RunStatusClaimed {
			t.Fatalf("run status after failure with unreadable session = %q, want claimed", got)
		}

		f.svc.ExecSQL(t, `UPDATE task_sessions_unreadable SET state = 'STARTING', error_message = '' WHERE id = ?`, verdictSessionID)
		f.svc.ExecSQL(t, `ALTER TABLE task_sessions_unreadable RENAME TO task_sessions`)
		time.Sleep(150 * time.Millisecond)
		if got := f.runStatus(t); got != service.RunStatusClaimed {
			t.Fatalf("run status after reading a successor state = %q, want claimed", got)
		}
	})
}

func TestAgentErrorSessionVerdict_LateFailureEventWithoutPendingDoesNotRaceFallback(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)

	f.sessionState(t, "RUNNING", "FAILED", "quota")
	if got := f.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after unrelated terminal session event = %q, want claimed until AgentFailed handles it", got)
	}
	// The ordinary AgentFailed fallback still resolves the already-failed
	// session immediately.
	f.failExecution(t)
	if got := f.runStatus(t); got != service.RunStatusFailed {
		t.Fatalf("run status after AgentFailed = %q, want failed", got)
	}
}

func TestAgentErrorSessionVerdict_ClaimReadErrorKeepsPendingForRetry(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	disp := &fakeDispatcher{}
	f.svc.SetWorkflowEngineDispatcher(disp)
	f.svc.SetAgentErrorVerdictTimeout(time.Hour)

	f.failExecution(t)
	f.svc.ExecSQL(t, `ALTER TABLE runs RENAME TO runs_unreadable`)
	f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'FAILED', error_message = 'provider failed' WHERE id = ?`, verdictSessionID)
	f.sessionState(t, "RUNNING", "FAILED", "provider failed")
	f.svc.ExecSQL(t, `ALTER TABLE runs_unreadable RENAME TO runs`)

	if got := f.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after claim read error = %q, want claimed", got)
	}
	// The run becomes terminal before dispatch, so wait for the full retry to return.
	f.svc.RecheckPendingAgentFailureForTest(context.Background(), verdictSessionID)
	if got := f.runStatus(t); got != service.RunStatusFailed {
		t.Fatalf("run status after retry = %q, want failed", got)
	}
	if calls := disp.Calls(); len(calls) != 1 {
		t.Fatalf("replacement dispatches = %d, want 1: %#v", len(calls), calls)
	}
}

func TestAgentErrorSessionVerdict_RestartWhilePendingSettlesMissedEvent(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.failExecution(t)
	if got := f.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after deferral = %q, want claimed", got)
	}

	restarted := newRestartedVerdictService(t, f)
	restarted.svc.SetAgentErrorVerdictTimeout(time.Hour)
	if err := restarted.svc.ReconcileAgentErrorSessionVerdicts(context.Background()); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if got := restarted.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after restart while still pending = %q, want claimed", got)
	}
	// Record the failure verdict without publishing the state event; the
	// bounded retry must still converge after restart.
	f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)
	restarted.svc.RecheckPendingAgentFailureForTest(context.Background(), verdictSessionID)
	restarted.waitRunStatus(t, service.RunStatusFailed, time.Second)
}

func TestAgentErrorSessionVerdict_RestartAfterFailureReadErrorConverges(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.svc.SetAgentErrorVerdictTimeout(5 * time.Second)
	f.svc.ExecSQL(t, `ALTER TABLE task_sessions RENAME TO task_sessions_unreadable`)
	f.failExecution(t)
	if got := f.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after failure read error = %q, want claimed", got)
	}

	restarted := newRestartedVerdictService(t, f)
	restarted.svc.SetAgentErrorVerdictTimeout(20 * time.Millisecond)
	if err := restarted.svc.ReconcileAgentErrorSessionVerdicts(context.Background()); err != nil {
		t.Fatalf("reconcile while session unreadable: %v", err)
	}
	if got := restarted.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after restart while unreadable = %q, want claimed", got)
	}
	f.svc.ExecSQL(t, `UPDATE task_sessions_unreadable SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)
	f.svc.ExecSQL(t, `ALTER TABLE task_sessions_unreadable RENAME TO task_sessions`)
	restarted.waitRunStatus(t, service.RunStatusFailed, time.Second)
}

func TestAgentErrorSessionVerdict_RestartLateFailureEventSettlesMarkedPendingRun(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.failExecution(t)
	restarted := newRestartedVerdictService(t, f)
	disp := &fakeDispatcher{}
	restarted.svc.SetWorkflowEngineDispatcher(disp)
	restarted.svc.SetAgentErrorVerdictTimeout(5 * time.Second)

	f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)
	data := map[string]interface{}{
		"task_id":          verdictTaskID,
		"session_id":       verdictSessionID,
		"old_state":        "RUNNING",
		"new_state":        "FAILED",
		"error_message":    "quota",
		"agent_profile_id": verdictAgentID,
	}
	if err := restarted.eb.Publish(context.Background(), events.TaskSessionStateChanged,
		bus.NewEvent(events.TaskSessionStateChanged, "test", data)); err != nil {
		t.Fatalf("publish late state: %v", err)
	}
	if got := restarted.runStatus(t); got != service.RunStatusFailed {
		t.Fatalf("run status after late failure event = %q, want failed", got)
	}
	if calls := disp.Calls(); len(calls) != 1 {
		t.Fatalf("replacement dispatches = %d, want 1: %#v", len(calls), calls)
	}
	if err := restarted.eb.Publish(context.Background(), events.TaskSessionStateChanged,
		bus.NewEvent(events.TaskSessionStateChanged, "test", data)); err != nil {
		t.Fatalf("publish duplicate late state: %v", err)
	}
	if calls := disp.Calls(); len(calls) != 1 {
		t.Fatalf("replacement dispatches after duplicate = %d, want 1", len(calls))
	}
}

func TestAgentErrorSessionVerdict_DeferredMarkerWriteFailureRetries(t *testing.T) {
	for _, tc := range []struct {
		name      string
		readError bool
	}{
		{name: "ordinary pending deferral"},
		{name: "session read error deferral", readError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newVerdictFixture(t, "RUNNING")
			disp := &fakeDispatcher{}
			f.svc.SetWorkflowEngineDispatcher(disp)
			f.svc.SetAgentErrorVerdictTimeout(20 * time.Millisecond)
			f.svc.ExecSQL(t, `CREATE TRIGGER fail_deferred_marker
				BEFORE INSERT ON run_events
				WHEN NEW.event_type = 'agent_error.deferred'
				BEGIN SELECT RAISE(FAIL, 'injected marker failure'); END`)
			if tc.readError {
				f.svc.ExecSQL(t, `ALTER TABLE task_sessions RENAME TO task_sessions_unreadable`)
			}

			f.failExecution(t)
			if tc.readError {
				f.svc.ExecSQL(t, `UPDATE task_sessions_unreadable SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)
			} else {
				f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)
			}
			time.Sleep(100 * time.Millisecond)
			if got := f.runStatus(t); got != service.RunStatusClaimed {
				t.Fatalf("run status while marker write keeps failing = %q, want claimed", got)
			}
			events, err := f.svc.ListRunEventsForTest(context.Background(), verdictRunID)
			if err != nil {
				t.Fatalf("list run events: %v", err)
			}
			for _, event := range events {
				if string(event.EventType) == "agent_error.deferred" {
					t.Fatalf("deferred marker persisted despite injected failure: %+v", events)
				}
			}

			f.svc.ExecSQL(t, `DROP TRIGGER fail_deferred_marker`)
			if tc.readError {
				f.svc.ExecSQL(t, `ALTER TABLE task_sessions_unreadable RENAME TO task_sessions`)
			}
			f.waitRunStatus(t, service.RunStatusFailed, time.Second)
			events, err = f.svc.ListRunEventsForTest(context.Background(), verdictRunID)
			if err != nil {
				t.Fatalf("list run events after retry: %v", err)
			}
			deferredCount := 0
			for _, event := range events {
				if string(event.EventType) == "agent_error.deferred" {
					deferredCount++
				}
			}
			if deferredCount != 1 {
				t.Fatalf("deferred marker count after retry = %d, want 1: %+v", deferredCount, events)
			}
			// The re-check timer commits the terminal run status before it
			// dispatches the replacement trigger in the same callback.
			deadline := time.Now().Add(time.Second)
			for len(disp.Calls()) != 1 && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			if calls := disp.Calls(); len(calls) != 1 {
				t.Fatalf("replacement dispatches = %d, want 1: %#v", len(calls), calls)
			}
		})
	}
}

func TestAgentErrorSessionVerdict_ReconcileApplyFailureReturnsErrorAndRetries(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.failExecution(t)
	restarted := newRestartedVerdictService(t, f)
	disp := &fakeDispatcher{}
	restarted.svc.SetWorkflowEngineDispatcher(disp)
	f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)
	f.svc.ExecSQL(t, `CREATE TRIGGER fail_run_terminal
		BEFORE UPDATE ON runs
		WHEN OLD.status = 'claimed' AND NEW.status = 'failed'
		BEGIN SELECT RAISE(FAIL, 'injected terminal failure'); END`)

	err := restarted.svc.ReconcileAgentErrorSessionVerdicts(context.Background())
	if err == nil {
		t.Fatal("reconciliation succeeded despite terminal transition failure")
	}
	if got := restarted.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after failed terminal transition = %q, want claimed", got)
	}

	f.svc.ExecSQL(t, `DROP TRIGGER fail_run_terminal`)
	if err := restarted.svc.ReconcileAgentErrorSessionVerdicts(context.Background()); err != nil {
		t.Fatalf("reconcile after restore: %v", err)
	}
	restarted.waitRunStatus(t, service.RunStatusFailed, time.Second)
	if calls := disp.Calls(); len(calls) != 1 {
		t.Fatalf("replacement dispatches = %d, want 1: %#v", len(calls), calls)
	}
}

func TestAgentErrorSessionVerdict_RestartMarkerReadErrorFailsThenRecovers(t *testing.T) {
	f := newVerdictFixture(t, "RUNNING")
	f.failExecution(t)
	restarted := newRestartedVerdictService(t, f)
	restarted.svc.SetAgentErrorVerdictTimeout(50 * time.Millisecond)
	disp := &fakeDispatcher{}
	restarted.svc.SetWorkflowEngineDispatcher(disp)

	f.svc.ExecSQL(t, `UPDATE task_sessions SET state = 'FAILED', error_message = 'quota' WHERE id = ?`, verdictSessionID)
	f.svc.ExecSQL(t, `ALTER TABLE run_events RENAME TO run_events_unreadable`)
	err := restarted.svc.ReconcileAgentErrorSessionVerdicts(context.Background())
	if err == nil {
		t.Fatal("reconciliation succeeded while pending marker was unreadable")
	}
	if got := restarted.runStatus(t); got != service.RunStatusClaimed {
		t.Fatalf("run status after marker read error = %q, want claimed", got)
	}

	// Restoring the event log lets the next reconciliation settle the run
	// without a new session-state event.
	f.svc.ExecSQL(t, `ALTER TABLE run_events_unreadable RENAME TO run_events`)
	if err := restarted.svc.ReconcileAgentErrorSessionVerdicts(context.Background()); err != nil {
		t.Fatalf("reconcile after marker restore: %v", err)
	}
	restarted.waitRunStatus(t, service.RunStatusFailed, time.Second)
	if calls := disp.Calls(); len(calls) != 1 {
		t.Fatalf("replacement dispatches = %d, want 1: %#v", len(calls), calls)
	}
}

type restartedVerdictFixture struct {
	svc *service.Service
	eb  bus.EventBus
}

func (f restartedVerdictFixture) runStatus(t *testing.T) runmodels.RunStatus {
	t.Helper()
	run, err := f.svc.GetRun(context.Background(), verdictRunID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	return run.Status
}

func (f restartedVerdictFixture) waitRunStatus(t *testing.T, want runmodels.RunStatus, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if f.runStatus(t) == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("run status = %q, want %q within %s", f.runStatus(t), want, within)
}

func newRestartedVerdictService(t *testing.T, f verdictFixture) restartedVerdictFixture {
	t.Helper()
	restarted := service.NewService(service.ServiceOptions{
		Repo: f.svc.RepoForTest(), Logger: logger.Default(),
	})
	restarted.SetSyncHandlers(true)
	restarted.SetWorkflowEngineDispatcher(&fakeDispatcher{})
	eb := bus.NewMemoryEventBus(logger.Default())
	if err := restarted.RegisterEventSubscribers(eb); err != nil {
		t.Fatalf("register restarted subscribers: %v", err)
	}
	return restartedVerdictFixture{svc: restarted, eb: eb}
}

func TestOfficeWakeAdmissionFailureSettlement(t *testing.T) {
	const reason = "persist initial durable submission: agent delivery submission conflict"
	for _, state := range []string{"RUNNING", "FAILED"} {
		t.Run(state, func(t *testing.T) {
			ctx := t.Context()
			f := newVerdictFixture(t, state)
			ensureTaskSessionMessagesTable(t, f.svc)
			setTestTaskAssignee(t, f.svc, verdictTaskID, verdictAgentID)
			agent, err := f.svc.GetAgentInstance(ctx, verdictAgentID)
			require.NoError(t, err)
			agent.ExecutorPreference = `{"type":"worktree"}`
			require.NoError(t, f.svc.UpdateAgentInstance(ctx, agent))
			f.svc.ExecSQL(t, `INSERT INTO task_session_messages (id, task_session_id, type, author_type, content, created_at)
                VALUES ('prior', ?, 'message', 'agent', 'prior reply', CURRENT_TIMESTAMP)`, verdictSessionID)
			failure := map[string]any{"task_id": verdictTaskID, "session_id": verdictSessionID, "agent_profile_id": verdictAgentID,
				"causing_run_id": verdictRunID, "terminal_causing_run_id": verdictRunID, "error_message": reason}
			f.publish(t, events.AgentFailed, failure)
			if state == "RUNNING" {
				require.Equal(t, runmodels.RunStatusClaimed, f.runStatus(t))
				f.svc.ExecSQL(t, `UPDATE task_sessions SET state='FAILED',error_message=? WHERE id=?`, reason, verdictSessionID)
				f.sessionState(t, state, "FAILED", reason)
			}
			run, err := f.svc.GetRun(ctx, verdictRunID)
			require.NoError(t, err)
			require.Equal(t, runmodels.RunStatusFailed, run.Status)
			require.Contains(t, run.ErrorMessage, reason)
			require.NoError(t, f.svc.MarkAgentRunFailedFixed(ctx, "user-1", verdictRunID))
			service.RunSchedulerTick(f.svc, ctx)
			require.Equal(t, 1, f.starter.callCount())
			call := f.starter.lastCall()
			require.Equal(t, verdictTaskID, call.TaskID)
			require.Contains(t, call.Prompt, service.RunReasonManualResumeAfterFailure)
			require.Contains(t, call.Prompt, "Task scope: "+verdictTaskID)
			runs, err := f.svc.ListRuns(ctx, "ws-1")
			require.NoError(t, err)
			require.Len(t, runs, 2)
			retry := runs[0]
			if retry.ID == verdictRunID {
				retry = runs[1]
			}
			require.NotEqual(t, verdictRunID, retry.ID)
			require.Contains(t, call.Prompt, "Run ID: "+retry.ID)
			require.Equal(t, verdictTaskID, taskIDFromPayload(t, retry.Payload))
			f.svc.ExecSQL(t, `UPDATE runs SET session_id=? WHERE id=?`, verdictSessionID, retry.ID)
			f.publish(t, events.AgentFailed, failure)
			current, err := f.svc.GetRun(ctx, retry.ID)
			require.NoError(t, err)
			require.Equal(t, runmodels.RunStatusClaimed, current.Status)
			history, err := f.svc.RepoForTest().GetFinalAgentMessage(ctx, verdictSessionID, time.Time{})
			require.NoError(t, err)
			require.Equal(t, "prior reply", history)
		})
	}
}
