package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

var ErrChatProjectDenied = errors.New("chat run or selected project is no longer active")

// A retry must keep the original project, even if it has since been archived.
func bindChatMessageProject(ctx context.Context, tx *sqlx.Tx, workspaceID, messageID, projectID string, created bool) error {
	if !created {
		var original string
		if err := tx.GetContext(ctx, &original, tx.Rebind("SELECT COALESCE((SELECT project_id FROM office_agent_chat_message_projects WHERE comment_id=?),'')"), messageID); err != nil {
			return err
		}
		if original != projectID {
			return ErrChatMessageConflict
		}
		return nil
	}
	if projectID == "" {
		return nil
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO office_agent_chat_message_projects (comment_id,project_id)
 SELECT ?,id FROM office_projects WHERE id=? AND workspace_id=? AND status!='archived'`), messageID, projectID, workspaceID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrInvalidChatProject
	}
	return err
}

// Only an active run for the original manager-authored chat message gets its
// project context. A project ID in a prompt or a scheduler payload grants nothing.
func (r *Repository) AgentChatRunProject(ctx context.Context, runID, agentID, workspaceID, chatID string) (string, error) {
	q := `SELECT CASE WHEN r.status='claimed' AND p.status!='archived' THEN p.id ELSE '' END FROM runs r
 JOIN office_agent_chats a ON a.agent_profile_id=r.agent_profile_id AND a.workspace_id=r.workspace_id
 JOIN task_comments m ON m.task_id=a.task_id AND m.author_type='user' AND m.source='office_agent_chat'
 AND m.author_id=r.actor_id AND (r.idempotency_key=('task_comment:' || m.id) OR EXISTS (
 SELECT 1 FROM runs paused WHERE r.idempotency_key=('task_comment:' || m.id || ':retry:' || paused.id)
 AND paused.agent_profile_id=r.agent_profile_id AND paused.workspace_id=r.workspace_id
 AND paused.actor_kind='user' AND paused.actor_id=r.actor_id AND paused.reason='task_comment'
 AND paused.status='finished' AND paused.outcome='workspace_paused'
 AND (paused.idempotency_key=('task_comment:' || m.id) OR
      substr(paused.idempotency_key,1,length('task_comment:' || m.id || ':retry:'))=('task_comment:' || m.id || ':retry:'))))
 JOIN office_agent_chat_message_projects c ON c.comment_id=m.id
 LEFT JOIN office_projects p ON p.id=c.project_id AND p.workspace_id=a.workspace_id
 WHERE r.id=? AND a.agent_profile_id=? AND a.workspace_id=? AND a.task_id=?
 AND r.reason='task_comment' AND r.actor_kind='user'`
	var id string
	err := r.ro.GetContext(ctx, &id, r.ro.Rebind(q), runID, agentID, workspaceID, chatID)
	if errors.Is(err, sql.ErrNoRows) {
		return r.chatHandoffRunProject(ctx, runID, agentID, workspaceID, chatID)
	}
	if err == nil && id == "" {
		return "", ErrChatProjectDenied
	}
	return id, err
}

const agentChatOpenTask = "t.state NOT IN ('COMPLETED','FAILED','CANCELLED')"

func (r *Repository) AgentChatProjectRunnerTasks(ctx context.Context, workspaceID, projectID, agentID string, limit int) ([]string, error) {
	var ids []string
	err := r.ro.SelectContext(ctx, &ids, r.ro.Rebind(`SELECT t.id FROM tasks t
 WHERE t.workspace_id=? AND t.project_id=? AND t.archived_at IS NULL AND `+agentChatOpenTask+`
 AND `+RunnerProjection("t")+`=?`+andNotAutomationOriginT+" ORDER BY t.updated_at DESC, t.id DESC LIMIT ?"), workspaceID, projectID, agentID, limit)
	return ids, err
}

func (r *Repository) AgentChatProjectCanRunTask(ctx context.Context, workspaceID, projectID, agentID, taskID string) (bool, error) {
	var allowed bool
	err := r.ro.GetContext(ctx, &allowed, r.ro.Rebind(`SELECT EXISTS(
 SELECT 1 FROM tasks t JOIN office_projects p ON p.id=t.project_id AND p.workspace_id=t.workspace_id
 WHERE t.id=? AND t.workspace_id=? AND t.project_id=? AND p.status!='archived'
 AND t.archived_at IS NULL AND `+agentChatOpenTask+`
 AND `+RunnerProjection("t")+`=?`+andNotAutomationOriginT+`
)`), taskID, workspaceID, projectID, agentID)
	return allowed, err
}
