package dashboard_test

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/office/dashboard"
	"github.com/kandev/kandev/internal/office/models"
)

func TestCreateComment_ReactivityCarriesAdmittedRecipientAndSession(t *testing.T) {
	deps := newTestDeps(t)
	recorder := &recordingReactivity{result: &dashboard.TaskReactivityResult{}}
	deps.svc.SetReactivityApplier(recorder)
	insertTestTask(t, deps.db, "task-reactivity-target", "ws-1", "Reactivity", "todo", 1)
	if _, err := deps.repo.UpdateTaskAssignee(context.Background(), "task-reactivity-target", "agent-a"); err != nil {
		t.Fatalf("assign: %v", err)
	}
	createTaskSessionsTable(t, deps)
	if _, err := deps.db.Exec(`INSERT INTO task_sessions (id, task_id, agent_profile_id, state, started_at, updated_at)
		VALUES ('session-reactivity', 'task-reactivity-target', 'agent-a', 'IDLE', datetime('now'), datetime('now'))`); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	comment := &models.TaskComment{
		ID:                   "comment-reactivity",
		TaskID:               "task-reactivity-target",
		AuthorType:           "user",
		AuthorID:             "user",
		Body:                 "hello",
		TargetAgentProfileID: "agent-a",
		TargetSessionID:      "session-reactivity",
	}
	if _, created, err := deps.svc.CreateCommentIdempotent(context.Background(), comment); err != nil || !created {
		t.Fatalf("create comment: created=%v err=%v", created, err)
	}
	if len(recorder.calls) != 1 || recorder.calls[0].Comment == nil {
		t.Fatalf("reactivity calls = %#v, want one comment mutation", recorder.calls)
	}
	got := recorder.calls[0].Comment
	if got.TargetAgentProfileID != "agent-a" || got.TargetSessionID != "session-reactivity" {
		t.Fatalf("reactivity target = (%q,%q), want admitted recipient and session",
			got.TargetAgentProfileID, got.TargetSessionID)
	}
}
