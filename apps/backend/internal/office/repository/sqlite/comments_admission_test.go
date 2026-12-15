package sqlite_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
)

func seedAdmissionTask(t *testing.T, repo *officesqlite.Repository, taskID, agentID string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	if _, err := repo.ExecRaw(ctx, `INSERT INTO tasks
		(id, workspace_id, workflow_step_id, title, created_at, updated_at)
		VALUES (?, 'ws-1', 'step-1', 'Admission', ?, ?)`, taskID, now, now); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	if _, err := repo.ExecRaw(ctx, `INSERT INTO workflow_step_participants
		(id, step_id, task_id, role, agent_profile_id, decision_required, position, created_at)
		VALUES (?, 'step-1', ?, 'runner', ?, 0, 0, ?)`, "participant-"+taskID, taskID, agentID, now); err != nil {
		t.Fatalf("seed runner: %v", err)
	}
}

func insertAdmissionSession(t *testing.T, repo *officesqlite.Repository, sessionID, taskID, agentID string) {
	t.Helper()
	now := time.Now().UTC()
	if _, err := repo.ExecRaw(context.Background(), `INSERT INTO task_sessions
		(id, task_id, agent_profile_id, state, started_at, updated_at)
		VALUES (?, ?, ?, 'IDLE', ?, ?)`, sessionID, taskID, agentID, now, now); err != nil {
		t.Fatalf("seed session: %v", err)
	}
}

func TestCreateTaskCommentIfAdmittedRejectsReassignment(t *testing.T) {
	repo, _ := newTestRepoWithTaskSchema(t)
	ctx := context.Background()
	seedAdmissionTask(t, repo, "task-admission-reassign", "agent-a")
	if _, err := repo.UpdateTaskAssignee(ctx, "task-admission-reassign", "agent-b"); err != nil {
		t.Fatalf("reassign: %v", err)
	}
	comment := &models.TaskComment{
		ID:                   "comment-reassigned",
		TaskID:               "task-admission-reassign",
		AuthorType:           "user",
		AuthorID:             "user",
		Body:                 "hello",
		TargetAgentProfileID: "agent-a",
	}
	created, existing, err := repo.CreateTaskCommentIfAdmitted(ctx, comment)
	if !errors.Is(err, officesqlite.ErrCommentAdmissionConflict) {
		t.Fatalf("err = %v, want ErrCommentAdmissionConflict", err)
	}
	if created || existing != nil {
		t.Fatalf("created=%v existing=%v, want no admitted row", created, existing)
	}
	var count int
	if err := repo.ReaderDB().GetContext(ctx, &count,
		`SELECT COUNT(*) FROM task_comments WHERE id = ?`, comment.ID); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatalf("comment rows = %d, want 0", count)
	}
}

func TestCreateTaskCommentIfAdmittedKeepsExactSessionOfSameAgent(t *testing.T) {
	repo, _ := newTestRepoWithTaskSchema(t)
	ctx := context.Background()
	seedAdmissionTask(t, repo, "task-admission-session", "agent-a")
	insertAdmissionSession(t, repo, "session-primary", "task-admission-session", "agent-a")
	insertAdmissionSession(t, repo, "session-selected", "task-admission-session", "agent-a")
	comment := &models.TaskComment{
		ID:                   "comment-session",
		TaskID:               "task-admission-session",
		AuthorType:           "user",
		AuthorID:             "user",
		Body:                 "hello",
		TargetAgentProfileID: "agent-a",
		TargetSessionID:      "session-selected",
	}
	created, existing, err := repo.CreateTaskCommentIfAdmitted(ctx, comment)
	if err != nil {
		t.Fatalf("admit: %v", err)
	}
	if !created || existing != nil {
		t.Fatalf("created=%v existing=%v, want inserted", created, existing)
	}
	stored, err := repo.GetTaskComment(ctx, comment.ID)
	if err != nil {
		t.Fatalf("get comment: %v", err)
	}
	if stored.TargetSessionID != "session-selected" || stored.TargetAgentProfileID != "agent-a" {
		t.Fatalf("stored target = (%q,%q), want selected session and agent",
			stored.TargetAgentProfileID, stored.TargetSessionID)
	}
}
