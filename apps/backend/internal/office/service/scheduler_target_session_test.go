package service_test

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/service"
)

func TestSchedulerIntegration_CommentWakeUsesAdmittedTargetSession(t *testing.T) {
	mock := &mockTaskStarterWithSession{
		mockTaskStarter: &mockTaskStarter{},
		sessionID:       "session-selected",
	}
	svc := newTestService(t, service.ServiceOptions{TaskStarter: mock})
	ctx := context.Background()
	agent := makeAgent("worker-target-session", models.AgentRoleWorker)
	agent.ExecutorPreference = `{"type":"local_pc"}`
	if err := svc.CreateAgentInstance(ctx, agent); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	svc.ExecSQL(t, `INSERT INTO tasks
		(id, workspace_id, workflow_step_id, title, created_at, updated_at)
		VALUES ('task-target-session', 'ws-1', 'step-1', 'Target session',
		        CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	for _, sessionID := range []string{"session-primary", "session-selected"} {
		svc.ExecSQL(t, `INSERT INTO task_sessions
			(id, task_id, agent_profile_id, state, started_at, updated_at)
			VALUES (?, 'task-target-session', ?, 'IDLE', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			sessionID, agent.ID)
	}
	if _, err := svc.QueueRun(ctx, agent.ID, service.RunReasonTaskComment,
		`{"task_id":"task-target-session","target_session_id":"session-selected"}`, ""); err != nil {
		t.Fatalf("queue run: %v", err)
	}

	service.RunSchedulerTick(svc, ctx)

	if mock.callCount() != 1 {
		t.Fatalf("StartTask calls = %d, want 1", mock.callCount())
	}
	if mock.launch.TargetSessionID != "session-selected" {
		t.Fatalf("launch target session = %q, want session-selected", mock.launch.TargetSessionID)
	}
}

func TestSchedulerIntegration_CancelsRunWhoseTargetSessionMoved(t *testing.T) {
	mock := &mockTaskStarter{}
	svc := newTestService(t, service.ServiceOptions{TaskStarter: mock})
	ctx := context.Background()
	agent := makeAgent("worker-stale-target", models.AgentRoleWorker)
	agent.ExecutorPreference = `{"type":"local_pc"}`
	if err := svc.CreateAgentInstance(ctx, agent); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	svc.ExecSQL(t, `INSERT INTO tasks
		(id, workspace_id, workflow_step_id, title, created_at, updated_at)
		VALUES ('task-stale-target', 'ws-1', 'step-1', 'Stale target',
		        CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	svc.ExecSQL(t, `INSERT INTO task_sessions
		(id, task_id, agent_profile_id, state, started_at, updated_at)
		VALUES ('session-reassigned', 'other-task', ?, 'IDLE', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		agent.ID)
	if _, err := svc.QueueRun(ctx, agent.ID, service.RunReasonTaskComment,
		`{"task_id":"task-stale-target","target_session_id":"session-reassigned"}`, ""); err != nil {
		t.Fatalf("queue run: %v", err)
	}

	service.RunSchedulerTick(svc, ctx)

	if mock.callCount() != 0 {
		t.Fatalf("StartTask calls = %d, want 0 for a stale target session", mock.callCount())
	}
	runs, err := svc.ListRuns(ctx, "ws-1")
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs) != 1 || runs[0].Status != service.RunStatusCancelled {
		t.Fatalf("runs = %#v, want one cancelled run", runs)
	}
}
