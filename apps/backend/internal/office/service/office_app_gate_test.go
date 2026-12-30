package service_test

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/office/service"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type offWorkspaces []string

func (o offWorkspaces) OfficeApp(_ context.Context, id string) (taskmodels.OfficeApp, error) {
	for _, off := range o {
		if off == id {
			return taskmodels.OfficeApp{Off: true}, nil
		}
	}
	return taskmodels.OfficeApp{}, nil
}

func (o offWorkspaces) OfficeOffWorkspaceIDs(context.Context) ([]string, error) { return o, nil }

func TestOfficeOff_ParentWakeSweepOnlyWakesOtherWorkspaces(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	dispatcher := &fakeDispatcher{}
	svc.SetWorkflowEngineDispatcher(dispatcher)
	// Off parents sort first and outnumber the per-tick limit.
	adoptOffice(t, svc, "ws-off")
	for _, id := range []string{"a1", "a2", "a3", "a4", "a5", "a6"} {
		seedStuckParent(t, svc, "ws-off", "parent-"+id, "worker-"+id)
	}
	seedStuckParent(t, svc, "ws-on", "parent-z", "worker-z")
	svc.SetOfficeAppGate(offWorkspaces{"ws-off"})

	handler := service.NewParentWakeReconciler(service.NewSchedulerIntegration(svc, 0))
	if err := handler.Tick(ctx); err != nil {
		t.Fatalf("tick: %v", err)
	}

	calls := dispatcher.Calls()
	if len(calls) != 1 || calls[0].taskID != "parent-z" {
		t.Fatalf("engine dispatches = %#v, want only parent-z", calls)
	}
}

func TestOfficeOff_RecoveryStartsNothingAndKeepsDeferredWork(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	for _, ws := range []string{"ws-off", "ws-on"} {
		svc.ExecSQL(t, `INSERT INTO workspaces (id) VALUES (?)`, ws)
		adoptOffice(t, svc, ws)
		createTestAgent(t, svc, ws, "agent-"+ws)
		insertTestTask(t, svc, "task-"+ws, ws)
		svc.ExecSQL(t, `UPDATE tasks SET project_id = 'office-project', state = 'TODO',
			assignment_generation = 1, created_at = CURRENT_TIMESTAMP WHERE id = ?`, "task-"+ws)
		setTestTaskAssignee(t, svc, "task-"+ws, "agent-"+ws)
	}
	svc.ExecSQL(t, `INSERT INTO office_deferred_assignments
		(task_id, workspace_id, agent_profile_id, assignment_generation, pause_id, created_at)
		VALUES ('task-ws-off', 'ws-off', 'agent-ws-off', 1, 'p', CURRENT_TIMESTAMP)`)
	svc.SetOfficeAppGate(offWorkspaces{"ws-off"})

	handler := service.NewOfficeRecoveryHandler(service.NewSchedulerIntegration(svc, 0))
	if err := handler.Tick(ctx); err != nil {
		t.Fatalf("tick: %v", err)
	}
	if err := svc.ReplayDeferredAssignments(ctx, "ws-off"); err != nil {
		t.Fatalf("replay: %v", err)
	}

	if got := countQueuedRuns(t, svc, "agent-ws-off", service.RunReasonTaskAssigned); got != 0 {
		t.Fatalf("off workspace queued %d runs, want 0", got)
	}
	if got := countQueuedRuns(t, svc, "agent-ws-on", service.RunReasonTaskAssigned); got != 1 {
		t.Fatalf("on workspace queued %d runs, want 1", got)
	}
	if outcome := deferredAssignmentOutcome(t, svc, "task-ws-off"); outcome != "" {
		t.Fatalf("deferred assignment outcome = %q, want it left pending", outcome)
	}
}
